// Package server exposes all REST APIs, the SSE chatbot, and the embedded SPA. Built on Fiber.
package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"runtime/debug"

	"github.com/ProjAnvil/knot/backend"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/projanvil/langchain-golang/core/language"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"sentia/internal/chatbot"
	"sentia/internal/codeprofile"
	"sentia/internal/ddl"
	"sentia/internal/embed"
	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/graph"
	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/probe"
	"sentia/internal/scvembed"
	"sentia/internal/scvrun"
	"sentia/internal/secrets"
	"sentia/internal/sense"
	"sentia/internal/store"
	"sentia/internal/webui"
	"sentia/internal/workflow"
)

type Server struct {
	St            *store.Store
	Vault         *secrets.Vault
	Engine        *workflow.Engine
	Bot           *chatbot.Bot
	LLM           llm.Provider
	Addr          string
	DataDir       string
	G             *graph.Graph
	ProbeDisabled []string
	scv           *scvrun.Runner       // SCV engine exec handle (nil = engine not installed; scan chain degrades to the native sense path)
	scvEmbed      scvEmbedRunner       // in-process agent-mode SCV path (structure + AI docs via the injected host agent; nil-safe like scv)
	Knot          *knot.Knot           // embedded API management engine (one per process; chatbot/workflow call Import/Export directly)
	mcpSrv        *mcpserver.MCPServer // cached embedded MCP server instance (buildMCPServer is idempotent; reused in-process by the Task 9 perception agent)
	// agentExecutorsMounted marks executor registration done (mountAgentRoutes; avoids duplicate
	// RegisterExecutor when Handler() is called repeatedly).
	agentExecutorsMounted bool
	// scanProg is the per-repo scan-progress slot served by GET
	// /repos/:id/scan/progress (spec 1.2): running entries during a scan,
	// the terminal state of the last completed scan kept until the next
	// scan of that repo starts (a poller whose POST dropped mid-scan can
	// still learn the outcome). scanMu guards the map and every field of
	// its entries; GET copies under the lock so a poll never blocks a
	// scan.
	scanMu   sync.Mutex
	scanProg map[int64]*scanProgress
	// graphPath is the materials.vg snapshot path under the effective storage root (D7):
	// derived at New and re-derived by reloadGraph only — the vg path is read at open/reload
	// time, so a storage.dataDir change alone never swaps the open graph (unlike the per-use
	// repos/scv consumers). graphMu guards graphPath and the reload swap.
	graphMu   sync.Mutex
	graphPath string
	// migrateSlot is the storage-subtree migration slot (D7, storagemigrate.go):
	// the in-memory state of the background move started by POST
	// /settings/storage/migrate and served by GET /settings/storage/migration
	// (scanProgress precedent — one slot per process, terminal states kept
	// until the next accepted POST). migrateMu guards the pointer and every
	// field; the GET handler serves a copy, never a pointer into the slot.
	migrateMu   sync.Mutex
	migrateSlot *storageMigrationSlot
	// embedModelSlot is the rembed model download slot (D9, modeldownload.go):
	// the in-memory state of the background download+load started by an
	// llm.embed_provider/llm.embed_model PUT and served by GET
	// /settings/embed-model (storageMigrationSlot precedent). embedModelMu
	// guards the pointer and every field; the GET handler serves a copy.
	// embedModelLoad is the loader seam (scvembed startRunField precedent):
	// nil -> the production download+load; tests swap in a scripted loader.
	// It is read per attempt and must be installed before serving.
	embedModelMu   sync.Mutex
	embedModelSlot *modelDownloadSlot
	embedModelLoad embedModelLoader
}

func New(st *store.Store, vault *secrets.Vault, e *workflow.Engine, b *chatbot.Bot, p llm.Provider, addr, dataDir string, g *graph.Graph) (*Server, error) {
	// The Knot engine is created once per process (table prefix is process-global); failure aborts startup instead of running degraded.
	k, err := knotapi.New(st.DB())
	if err != nil {
		return nil, fmt.Errorf("knot engine init failed: %w", err)
	}
	// Migrate legacy homegrown A3 data (apis table) into Knot tables: idempotent; failure only warns, never blocks startup.
	if err := knotapi.MigrateLegacyAPIs(st.DB()); err != nil {
		logx.L().Error(fmt.Sprintf("server: legacy API data migration failed (rolled back, will retry next start): %v", err))
	}
	// Backfill repo_groups associations (ADR 0003: one-time promotion of legacy same-name weak links into association rows; idempotent).
	if err := knotapi.BackfillRepoGroups(st.DB()); err != nil {
		logx.L().Error(fmt.Sprintf("server: repo group association backfill failed: %v", err))
	}
	s := &Server{St: st, Vault: vault, Engine: e, Bot: b, LLM: p, Addr: addr, DataDir: dataDir, G: g, Knot: k, scv: scvrun.Detect(dataDir),
		scvEmbed: scvembed.New(scvembed.Deps{
			Root: context.Background(), // runs derive from the scan caller's ctx; the root only anchors supervisor-owned unwind
			Home: filepath.Join(dataDir, "scv"),
			// NewModel reuses the perception settings reader (llm.base/model/key):
			// settings-page changes take effect on the next scan, no restart.
			NewModel: func() (language.ChatModel, error) { return perception.NewChatModel(st) },
		})}
	// D7: the Server owns the materials.vg path. cmd/sentia opens the initial graph with
	// MaterialsGraphPath so both sides resolve identically (storage.dataDir wins over the
	// startup DataDir); reloadGraph re-derives it after the storage migration moves the file.
	s.graphPath = MaterialsGraphPath(st, dataDir)
	// Superpowers document generation (template-mgmt spec 2026-11-20 §D6): the server owns
	// the agent-plugin wiring, so it injects the generator into the workflow engine here.
	e.DocGen = &superpowersDocGen{st: st, dataDir: dataDir}
	// Default SDD plugin (2026-11-19 ruling): best-effort superpowers install at boot (offline = warn + retry next start).
	go s.ensureDefaultSDDPlugin()
	// Sentinel-to-code binding (error-code spec §4.3/§4.4, 5 entries): store/sense exported sentinels
	// are kept as-is and only bound to registry codes here — exits without an explicit code
	// still resolve to one via Respond's second-level decoding. Idempotent: re-registering the same sentinel is a no-op.
	errcode.RegisterSentinel(store.ErrNotFound, errcode.NOT_FOUND)
	errcode.RegisterSentinel(store.ErrPerceptionRunning, errcode.PERCEPTION_RUNNING)
	errcode.RegisterSentinel(sense.ErrTraversal, errcode.REPO_FILE_PATH_TRAVERSAL)
	errcode.RegisterSentinel(sense.ErrBinary, errcode.REPO_FILE_BINARY)
	errcode.RegisterSentinel(sense.ErrTooLarge, errcode.REPO_FILE_TOO_LARGE)
	// T7 state-machine guard sentinels (spec §8-P1.2, §3.2 rows landing in
	// store/agent.go, store/workflow.go and store/entities.go): plain store
	// errors bound to their domain codes so guards surface coded exits.
	errcode.RegisterSentinel(store.ErrPipelineStateInvalid, errcode.PIPELINE_STATE_INVALID)
	errcode.RegisterSentinel(store.ErrSpecVersionNotFound, errcode.SPEC_VERSION_NOT_FOUND)
	errcode.RegisterSentinel(store.ErrSpecNotFrozen, errcode.SPEC_NOT_FROZEN)
	errcode.RegisterSentinel(store.ErrRunStateInvalid, errcode.RUN_STATE_INVALID)
	errcode.RegisterSentinel(store.ErrGateNotWaiting, errcode.GATE_NOT_WAITING)
	errcode.RegisterSentinel(store.ErrGateReasonRequired, errcode.GATE_REASON_REQUIRED)
	errcode.RegisterSentinel(store.ErrFeatureStateInvalid, errcode.FEATURE_STATE_INVALID)
	// T9 defect state-machine guard sentinel (sidebar IA spec §11, store/defects.go):
	// illegal defect transitions surface as coded 409 exits.
	errcode.RegisterSentinel(store.ErrDefectStateInvalid, errcode.DEFECT_STATE_INVALID)
	// SCV engine integration sentinels (scvrun exec + codeprofile read
	// side): typed subprocess outcomes promote to the SCV_ code family.
	errcode.RegisterSentinel(scvrun.ErrLocked, errcode.SCV_RUN_LOCKED)
	errcode.RegisterSentinel(scvrun.ErrEnvIncomplete, errcode.SCV_ENV_INCOMPLETE)
	errcode.RegisterSentinel(scvrun.ErrVersionIncompatible, errcode.SCV_VERSION_INCOMPATIBLE)
	errcode.RegisterSentinel(scvrun.ErrCancelled, errcode.SCV_CANCELLED)
	errcode.RegisterSentinel(scvrun.ErrTimeout, errcode.SCV_TIMED_OUT)
	errcode.RegisterSentinel(scvrun.ErrRunFailed, errcode.SCV_RUN_FAILED)
	// Agent-mode docgen sentinels (scvembed, 2026-11-15): the two failure
	// shapes with no subprocess counterpart; every other agent-mode failure
	// wraps the scvrun family bound above.
	errcode.RegisterSentinel(scvembed.ErrDocGenFailed, errcode.SCV_DOCGEN_FAILED)
	errcode.RegisterSentinel(scvembed.ErrStageTimeout, errcode.SCV_STAGE_TIMEOUT)
	errcode.RegisterSentinel(codeprofile.ErrNotBuilt, errcode.SCV_GRAPH_NOT_FOUND)
	// Gate-wait notifications: audit + CI webhook (the confirmer receives them via a subscribed bot).
	e.OnGateWait = func(featureID int64, nodeID, title string) {
		s.St.Audit(0, "system", "gate.pending", "workflow", featureID, fmt.Sprintf("%s %s 等待确认", nodeID, title))
		s.notifyGateWebhook(featureID, nodeID, title)
	}
	return s, nil
}

// notifyGateWebhook pushes a gate.pending event to the ci.webhook setting (skipped when
// unset). The setting is the only source at runtime: a legacy SENTIA_CI_WEBHOOK env is
// migrated onto it once at boot (cmd/sentia migrateEnvSetting), never read here.
func (s *Server) notifyGateWebhook(featureID int64, nodeID, title string) {
	url := s.St.GetSetting("ci.webhook")
	if url == "" {
		return
	}
	feat, err := s.St.GetFeature(featureID)
	featTitle := ""
	if err == nil {
		featTitle = feat.Title
	}
	body, _ := json.Marshal(map[string]any{
		"event": "gate.pending", "node": nodeID, "node_title": title,
		"feature_id": featureID, "feature_title": featTitle,
		"message": fmt.Sprintf("功能「%s」的 %s %s 已就绪，等待 gate 确认", featTitle, nodeID, title),
	})
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

// probeDisabled reads the runtime setting (configurable in the web UI); the env var is the fallback.
func (s *Server) probeDisabled() []string {
	v := s.St.GetSetting("probe.disabled")
	if v == "" {
		v = os.Getenv("SENTIA_PROBE_DISABLE")
	}
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

// touchGraph schedules a debounced graph rebuild after material changes (G1).
func (s *Server) touchGraph() {
	if s.G != nil {
		s.G.RefreshDebounced()
	}
}

// userOf returns the current logged-in user.
func userOf(c *fiber.Ctx) *model.User {
	u, _ := c.Locals("user").(*model.User)
	return u
}

// require checks RBAC; on denial it records an audit entry and returns a fiber error (rendered uniformly by the ErrorHandler, avoiding duplicate response writes).
func (s *Server) require(c *fiber.Ctx, action string) (*model.User, error) {
	u := userOf(c)
	if err := s.St.Require(u, action); err != nil {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, action+" "+c.Method()+" "+c.Path())
		return nil, errcode.New(errcode.PERM_DENIED, action)
	}
	return u, nil
}

// requireProject is the RBAC v2 project-dimension check (spec DR2/DR5): global matrix allows OR project
// overlay allows (projectID is resolved by the caller from body/query/resource lookup). Denial audits carry the project id.
func (s *Server) requireProject(c *fiber.Ctx, action string, projectID int64) (*model.User, error) {
	u := userOf(c)
	if !s.St.AllowedWithProject(u, action, projectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			fmt.Sprintf("%s %s %s project=%d", action, c.Method(), c.Path(), projectID))
		return nil, errcode.New(errcode.PERM_DENIED, action)
	}
	return u, nil
}

// scopeProjectList narrows list scope (DR4): sysadmins keep project_id as-is (0=all, all=true);
// regular users: 0 -> union of member projects; a named non-member project -> empty set (return an empty list, not 403, to avoid probing).
func (s *Server) scopeProjectList(c *fiber.Ctx, q int64) (ids []int64, all bool) {
	u := userOf(c)
	if u == nil || s.St.IsSysAdmin(u) {
		return nil, true
	}
	members := s.St.MemberProjectIDs(u.ID)
	if q > 0 {
		for _, id := range members {
			if id == q {
				return []int64{q}, false
			}
		}
		return []int64{}, false
	}
	return members, false
}

// bodyErr is the unified 400 exit: it attaches VALIDATION_INVALID_BODY and passes the parse
// error through as the template {err} parameter (all bodyErr call sites get the code via this one function).
func bodyErr(c *fiber.Ctx, err error) error {
	return errcode.Fail(c, errcode.VALIDATION_INVALID_BODY, err)
}

func idParam(c *fiber.Ctx, name string) (int64, error) {
	return strconv.ParseInt(c.Params(name), 10, 64)
}

// ---------- Routing ----------

func (s *Server) Handler() *fiber.App {
	app := fiber.New(fiber.Config{
		BodyLimit: 32 << 20, // OpenAPI imports and PRD uploads
		// Unified error exit (error-code spec §4.2/§4.3): after four-level decoding always emit
		// {"error": "<EN>", "code": "<CODE>"} plus a structured log.
		ErrorHandler: func(c *fiber.Ctx, err error) error { return errcode.Respond(c, err) },
	})

	// Request-id correlation (ADR 0006): registered first so the id is on
	// every response — success, coded error and router error alike.
	app.Use(requestIDMiddleware)

	// Auth
	app.Use(recover.New(recover.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c *fiber.Ctx, e any) {
			fmt.Printf("[panic] %s %s: %v\n%s", c.Method(), c.Path(), e, debug.Stack())
		},
	}))

	// Uniform response envelope (user ruling 2026-11-17, supersedes ADR 0006
	// §1's no-envelope verdict): registered BEFORE the first /api route
	// (login/logout below, registered directly on the app) so those are
	// covered too, and BEFORE the /api group and the Knot Mount — Fiber
	// middleware prefix-matches only routes registered after it, and the
	// Knot engine's /api/knot surface is additionally carved out by path
	// inside the middleware (see envelope.go). Runs after request-id so the
	// wrapped body reuses the same correlation id.
	app.Use(apiEnvelopeMiddleware)

	app.Post("/api/auth/login", s.handleLogin)
	app.Post("/api/auth/logout", s.handleLogout)

	api := app.Group("/api", s.authMiddleware)
	// Read-side RBAC (A7): every GET requires feature:read; the whitelist covers login/onboarding/chat-own data.
	api.Use(func(c *fiber.Ctx) error {
		if c.Method() != fiber.MethodGet {
			return c.Next()
		}
		p := c.Path()
		if p == "/api/auth/me" || p == "/api/onboarding" || strings.HasPrefix(p, "/api/chat") {
			return c.Next()
		}
		// Paths like /apis accidentally caught by the group prefix match have no user injected; let them through to the SPA.
		u := userOf(c)
		if u == nil {
			return c.Next()
		}
		// Sidebar IA §3/D4: /api/menus is per-user permission-filtered navigation metadata (VisibleMenus
		// decides the rows), and the materials list pages read the projects/repos/databases collections.
		// The materials-only project_admin role (material:write, no feature:read) must pass the read gate
		// on exactly these paths — otherwise its whole domain 403s, menus included, and the sidebar
		// silently falls back to the static array without the materials group.
		// /api/groups joins the OR-pattern (S6 rider from the S5 review): Projects.vue loads it together
		// with /api/projects for the owning-group dropdown — without it padmin's /materials/projects 403s
		// mid-page and the project list never renders.
		// /api/matrix joins too (2026-11-19 read-only visibility ruling): it is read-only permission
		// metadata feeding the frontend can() affordances — without it padmin's can(material:write) is
		// false and its OWN materials pages render as read-only (write buttons disabled).
		if p == "/api/menus" || p == "/api/projects" || p == "/api/repos" || p == "/api/databases" || p == "/api/groups" || p == "/api/matrix" {
			if s.St.Allowed(u, "feature:read") || s.St.Allowed(u, "material:write") {
				return c.Next()
			}
		}
		_, err := s.require(c, "feature:read")
		if err != nil {
			return err
		}
		return c.Next()
	})
	api.Get("/auth/me", s.handleMe)
	api.Get("/menus", s.handleMenus)
	api.Get("/stats/dashboard", s.handleDashboard)

	// Layer C: organizations and permissions
	api.Get("/users", s.handleUsers)
	api.Post("/users", s.handleCreateUser)
	// Credential endpoints (onboarding spec §6.2); me/credentials registered before
	// the :id wildcard routes so the static segment wins.
	api.Post("/users/me/credentials", s.handleMeCredentials)
	api.Get("/users/:id/initial-password", s.handleGetInitialPassword)
	api.Put("/users/:id", s.handleUpdateUser)
	api.Delete("/users/:id", s.handleDeleteUser)
	api.Post("/users/:id/password", s.handleSetPassword)
	api.Post("/users/:id/groups", s.handleSetUserGroup)
	api.Get("/groups", s.handleGroups)
	api.Get("/groups/:name/members", s.handleGroupMembers)
	api.Get("/matrix", s.handleMatrix)
	api.Put("/matrix", s.handleSetMatrix)
	// Menu-visibility deny-only overlay (sidebar IA spec §12): Org.vue third tab. Reads mirror GET /matrix
	// (open to logged-in users; the tab still gates affordances on matrix:write), writes require matrix:write.
	api.Get("/menu-visibility", s.handleMenuVisibility)
	api.Put("/menu-visibility", s.handleSetMenuVisibility)
	api.Delete("/menu-visibility/:role/:menu_key", s.handleClearMenuVisibility)
	api.Post("/menu-visibility/reset", s.handleResetMenuVisibility)

	// A1 Projects
	api.Get("/projects", s.handleProjects)
	api.Post("/projects", s.handleCreateProject)
	api.Put("/projects/:id", s.handleUpdateProject)
	api.Delete("/projects/:id", s.handleDeleteProject)
	api.Get("/projects/:id/members", s.handleProjectMembers)
	api.Post("/projects/:id/members", s.handleAddProjectMember)
	api.Delete("/projects/:id/members/:uid", s.handleRemoveProjectMember)
	// Per-project function-lead designation (2026-11-20 ruling): owner/sysadmin only.
	api.Put("/projects/:id/members/:uid/lead", s.handleSetMemberLead)

	// A2 Repositories
	api.Get("/repos", s.handleRepos)
	api.Post("/repos", s.handleCreateRepo)
	// Scan onboarding (RepoScan P0): read-only directory probe preview, nothing persisted; import reuses POST /repos
	api.Post("/repos/scan-disk", s.handleScanDisk)
	// Directory browser (Browse button): lists first-level subdirectories for the FolderPicker (server-side view)
	api.Get("/fs/browse", s.handleFSBrowse)
	// Batch group-attach write (platform hardening §4): one transaction looping the per-repo
	// PUT /repos/:id/groups semantics. Registered BEFORE the /repos/:id wildcard — fiber
	// matches in registration order, so a later slot would shadow the static segment.
	api.Put("/repos/groups-batch", s.handleSetRepoGroupsBatch)
	api.Put("/repos/:id", s.handleUpdateRepo)
	api.Delete("/repos/:id", s.handleDeleteRepo)
	api.Post("/repos/:id/scan", s.handleScanRepo)
	// Scan progress read side (scan-frontend spec 1.2): pollable state of the synchronous
	// POST /scan above; always 200 so the frontend errcode interceptor stays quiet.
	api.Get("/repos/:id/scan/progress", s.handleScanProgress)
	// Structure-graph read side (scan-frontend spec 1.4/D-3): the D-2 list
	// field's drill-down — full node/edge dump of the engine-built snapshot.
	api.Get("/repos/:id/structure", s.handleRepoStructure)
	api.Post("/repos/:id/perceive", s.handlePerceiveRepo)
	// Perception-task read side (Task 10 UI polling): latest task status/result.
	api.Get("/repos/:id/perception/latest", s.handleLatestPerception)
	// Batch perception dispatch + aggregate status (design-auto-perception spec §4.2, Task 12):
	// POST /perceive-batch fans one perception task per repo into a batch (append-retry when
	// batch_id is set); GET /perception/batch/:id is the polling aggregate for the design pages.
	api.Post("/perceive-batch", s.handlePerceiveBatch)
	api.Get("/perception/batch/:id", s.handlePerceptionBatchView)
	api.Get("/repos/:id/files", s.handleRepoFiles)
	// Single-file content read (UI file viewer): read side; login + read-side RBAC suffice
	api.Get("/repos/:id/file", s.handleRepoFile)
	api.Get("/repos/:id/kb", s.handleKBDocs)
	api.Post("/repos/:id/kb", s.handleGenKB)
	// KB management (kb-management spec §6.2): manual upsert/delete of the four-piece docs behind
	// kb:write (+ project overlay). FILE_INDEX stays creatable only by POST regeneration (D-KB1).
	api.Put("/repos/:id/kb/:kind", s.handlePutKBDoc)
	api.Delete("/repos/:id/kb/:kind", s.handleDeleteKBDoc)
	// Knowledge-base aggregate (sidebar IA spec §5): repos × kb_docs grouped for the /knowledge-base
	// page — one round trip instead of a frontend fan-out over /repos + N× /repos/:id/kb.
	api.Get("/kb", s.handleKBAggregate)
	// repo <-> Knot group associations (ADR 0003, maintained by Sentia). NOTE: deliberately still entity:write
	// (+ project overlay) — the sidebar IA task S1 switched only the projects/repos/databases CRUD guards to
	// material:write (spec §3/D4); this association surface keeps its historical overlay-writable behavior.
	api.Get("/repos/:id/groups", s.handleRepoGroups)
	api.Put("/repos/:id/groups", s.handleSetRepoGroups)
	// Full attachment mapping (read side): settings page resolves groupId->repos
	api.Get("/repo-groups", s.handleRepoGroupLinks)

	// A3 API endpoints: the data plane is fully on the embedded Knot engine; CRUD/import/export all go through
	// /api/knot/* (see the Mount below); the old /api/apis and /api/repos/:id/openapi are deleted.

	// A4 Databases / caches
	api.Get("/databases", s.handleDatabases)
	api.Post("/databases", s.handleCreateDatabase)
	api.Delete("/databases/:id", s.handleDeleteDatabase)
	api.Post("/databases/:id/snapshot", s.handleSnapshot)
	api.Get("/databases/:id/snapshots", s.handleSnapshots)
	api.Get("/databases/:id/diffs", s.handleDiffs)
	// Cache design family (platform hardening spec §3, user ruling 11-17: cutover complete, no
	// legacy mount): the endpoint must not leak the "redis keys" implementation noun.
	// The confirm/reject pair keeps the spec D5 §4.4, Task 10 semantics: draft->confirmed /
	// hard delete plus the vector-index side effects.
	s.mountCacheRoutes(api, "/design/cache")
	// Design materials v2 (Task 6): enum / database design CRUD + confirm/reject.
	// One handler set dispatches to two tables via the kind parameter.
	s.mountDesignRoutes(api, "/design/enum", store.DesignKindEnum)
	s.mountDesignRoutes(api, "/design/db", store.DesignKindDatabase)
	// Batch design confirmation (spec D2, Task 13): explicit id list grouped by kind, one
	// transaction across the three design tables, idempotent draft->confirmed transitions.
	api.Post("/designs/confirm-batch", s.handleConfirmDesignBatch)

	// A5 Test cases
	api.Get("/test-cases", s.handleTestCases)
	// Global spec/plan version lists (sidebar IA 2026-11-19, dev module): read-side feature:read.
	api.Get("/specs", s.handleSpecsPage)
	api.Get("/plans", s.handlePlansPage)
	api.Post("/test-cases", s.handleCreateTestCase)
	api.Put("/test-cases/:id", s.handleUpdateTestCase)
	api.Delete("/test-cases/:id", s.handleDeleteTestCase)

	// A6 Templates
	api.Get("/templates", s.handleTemplates)
	api.Post("/templates", s.handleCreateTemplate)
	// Generation engines (template-mgmt spec 2026-11-20 §D4): spec/plan superpowers toggles.
	// Registered BEFORE /templates/:id — "engines" must not be parsed as an id param.
	api.Get("/templates/engines", s.handleGetTemplateEngines)
	api.Put("/templates/engines", s.handlePutTemplateEngines)
	api.Get("/templates/:id", s.handleGetTemplate)
	api.Put("/templates/:id", s.handleUpdateTemplate)

	// A8 Sprints
	api.Get("/sprints", s.handleSprints)
	api.Post("/sprints", s.handleCreateSprint)
	api.Delete("/sprints/:id", s.handleDeleteSprint)
	// sprint x microservice derivation aggregate (spec §9.1: derived via the feature cascade, not persisted)
	api.Get("/sprints/:id/services", s.handleSprintServices)

	// A9 feature
	api.Get("/features", s.handleFeatures)
	api.Post("/features", s.handleCreateFeature)
	api.Get("/features/:id", s.handleGetFeature)
	api.Put("/features/:id", s.handleUpdateFeature)
	api.Delete("/features/:id", s.handleDeleteFeature)
	api.Post("/features/:id/advance", s.handleAdvanceFeature)
	api.Post("/features/:id/prd", s.handleUploadPRD)
	api.Get("/features/:id/prd", s.handleListPRDDocs)         // list = transcription polling endpoint (spec §7)
	api.Get("/features/:id/prd/:docId", s.handleGetPRDDoc)    // detail incl. parsed_markdown
	api.Get("/features/:id/prd/:docId/file", s.handleGetPRDFile) // original binary, envelope-transparent
	api.Delete("/features/:id/prd/:docId", s.handleDeletePRDDoc)
	api.Put("/features/:id/spec", s.handleSaveSpec)
	api.Put("/features/:id/plan", s.handleSavePlan)
	api.Get("/features/:id/specs", s.handleListSpecs)
	api.Get("/features/:id/plans", s.handleListPlans)
	// Knowledge archive read side (knowledge-archive spec §3.3): the feature's delivery-archive
	// timeline plus the read-only full-text detail. No own guard — both ride the group GET
	// feature:read gate like the other feature GETs.
	api.Get("/features/:id/records", s.handleFeatureRecords)
	api.Get("/features/:id/records/:recordId", s.handleFeatureRecordDetail)

	// Material linkage v2 (spec §9.2): PRD<->repo one-hop declarations (coexists with B-layer item attachments)
	api.Get("/features/:id/repos", s.handleFeatureRepos)
	api.Put("/features/:id/repos", s.handleSetFeatureRepos)
	// System requirement entities (spec §9.3): microservice-level requirement units of feature x repo
	// Global list (sidebar IA §3/§5): the /system-requirements page reads feature×repo projections.
	api.Get("/system-requirements", s.handleSystemRequirementsGlobal)
	api.Get("/features/:id/system-requirements", s.handleSystemRequirements)
	api.Post("/features/:id/system-requirements", s.handleCreateSystemRequirement)
	api.Post("/features/:id/system-requirements/generate-defaults", s.handleGenerateDefaultSysReqs)
	api.Put("/system-requirements/:id", s.handleUpdateSystemRequirement)
	api.Delete("/system-requirements/:id", s.handleDeleteSystemRequirement)
	// Implementation page (dev module, 2026-11-19): assigned shards + one-click dispatch.
	api.Get("/implementation", s.handleImplementationList)
	api.Put("/system-requirements/:id/assign", s.handleAssignShard)
	// Shard revision (2026-11-19): manual md-editor save + agent-chat revision with tools.
	api.Put("/system-requirements/:id/content", s.handleSaveShardContent)
	api.Post("/system-requirements/:id/revise", s.handleReviseShard)

	// Group kanban boards (flagship, 2026-11-19): read-only role-perspective projections.
	api.Get("/kanban", s.handleKanban)

	// Defect management (sidebar IA spec §11): CRUD + state machine + status history.
	// Reads ride the group feature:read gate; writes are defect:write (testing/development/admin).
	api.Get("/defects", s.handleDefects)
	api.Post("/defects", s.handleCreateDefect)
	api.Get("/defects/:id", s.handleGetDefect)
	api.Put("/defects/:id", s.handleUpdateDefect)
	api.Post("/defects/:id/transition", s.handleTransitionDefect)
	api.Get("/defects/:id/events", s.handleDefectEvents)
	// 2026-11-19 lifecycle: assignment, developer rejection (mandatory reason), collaboration
	// comments with image attachments (multipart), comment edit, attachment serving.
	api.Put("/defects/:id/assign", s.handleAssignDefect)
	api.Post("/defects/:id/reject", s.handleRejectDefect)
	api.Get("/defects/:id/comments", s.handleDefectComments)
	api.Post("/defects/:id/comments", s.handleCreateDefectComment)
	api.Put("/defect-comments/:id", s.handleEditDefectComment)
	api.Get("/defect-files/:name", s.handleDefectFile)

	// G1 Material graph
	api.Get("/graph/impact", s.handleGraphImpact)

	// A10 Release records
	api.Get("/releases", s.handleReleases)
	// Shareable release detail (URL-addressable panel, 2026-11-20 ruling): the row
	// payload carries the feature/project key chain for cross-entity links.
	api.Get("/releases/:id", s.handleGetRelease)
	api.Put("/releases/:id", s.handleUpdateRelease)
	api.Post("/releases/:id/archive", s.handleArchiveRelease)
	api.Post("/releases/:id/resend-webhook", s.handleResendWebhook)

	// A11 Environment probing
	api.Get("/probes", s.handleProbes)
	api.Post("/probes/refresh", s.handleRefreshProbes)

	// Layer B: workflow
	api.Get("/features/:id/requirements", s.handleRequirements)
	api.Put("/requirements/:id", s.handleUpdateRequirement)
	api.Delete("/requirements/:id", s.handleDeleteRequirement)
	api.Put("/requirements/:id/repos", s.handleSetReqRepos)
	api.Post("/features/:id/runs", s.handleStartRun)
	api.Get("/features/:id/runs", s.handleListRuns)
	// Workflows page (2026-11-15): global run list. No own require guard — it
	// rides the api-group feature:read GET gate exactly like GET /runs/:id.
	api.Get("/runs", s.handleListAllRuns)
	api.Get("/runs/:id", s.handleGetRun)
	api.Get("/runs/:id/nodes", s.handleRunNodes)
	api.Post("/runs/:id/nodes/:node/approve", s.handleGateApprove)
	api.Post("/runs/:id/nodes/:node/reject", s.handleGateReject)
	api.Post("/runs/:id/nodes/:node/assign", s.handleNodeAssign)
	api.Post("/runs/:id/nodes/:node/branch", s.handleBranch)
	api.Post("/runs/:id/pause", s.handlePause)
	api.Post("/runs/:id/resume", s.handleResume)
	api.Get("/gates/pending", s.handleGatesPending)
	api.Post("/runs/:id/nodes/:node/rerun", s.handleRerunNode)
	api.Get("/features/:id/artifacts", s.handleArtifacts)

	// Layer D: chatbot
	api.Get("/chat/sessions", s.handleChatSessions)
	api.Post("/chat/sessions", s.handleNewChatSession)
	api.Get("/chat/sessions/:id/messages", s.handleChatMessages)
	api.Post("/chat", s.handleChat)

	// Platform settings (web-configurable)
	api.Get("/settings", s.handleListSettings)
	api.Put("/settings", s.handlePutSetting)
	api.Post("/settings/test-llm", s.handleTestLLM)
	// Storage-subtree migration (D7, storagemigrate.go): POST prechecks the
	// storage.dataDir target (400 STORAGE_DATADIR_INVALID) and starts the
	// background slot (202); GET is the always-200 poll (idle synthesized when
	// no migration has run, handleScanProgress precedent).
	api.Post("/settings/storage/migrate", s.handleStorageMigrate)
	api.Get("/settings/storage/migration", s.handleStorageMigration)
	// Rembed model download (D9, modeldownload.go): GET is the always-200
	// poll of the background download+load slot started by an embed settings
	// PUT (idle synthesized when no download has run).
	api.Get("/settings/embed-model", s.handleEmbedModelProgress)

	// First-use onboarding
	api.Get("/onboarding", s.handleOnboarding)

	// Audit
	api.Get("/audit", s.handleAudit)

	// Layer E: agent execution (pipelines/plugins/executors, SPEC-AE T9)
	s.mountAgentRoutes(api)

	// Knot API management (A3 enhancement side): routes mounted at /api/knot, reusing the authMiddleware
	// and GET read-side RBAC of the /api group above (Fiber middleware prefix-matches in registration order, so Mount must come after them).
	// Mount is idempotent per engine; repeated Handler() calls do not double-register routes.
	if s.Knot != nil {
		s.Knot.Mount(app)
	}

	// Embedded MCP server (Task 2): the /mcp StreamableHTTP surface, chained with authMiddleware first
	// (401 when unauthorized) then an adaptor into the mark3labs handler; see mcpserver.go.
	s.mountMCP(app)

	// Embedded SPA
	dist, err := fs.Sub(webui.FS, "dist")
	if err != nil {
		dist = webui.FS
	}
	app.Get("/*", func(c *fiber.Ctx) error {
		// API paths skip the SPA fallback: deleted routes (e.g. /api/apis) must 404, not return HTML.
		if strings.HasPrefix(c.Path(), "/api/") {
			return errcode.Fail(c, errcode.NOT_FOUND)
		}
		p := strings.TrimPrefix(c.Path(), "/")
		if p == "" {
			p = "index.html"
		}
		f, err := dist.Open(p)
		if err != nil {
			// SPA fallback
			p = "index.html"
			f, err = dist.Open(p)
			if err != nil {
				return c.Status(fiber.StatusNotFound).SendString("not found")
			}
		}
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			f.Close()
			p = "index.html"
			f, err = dist.Open(p)
			if err != nil {
				return c.Status(fiber.StatusNotFound).SendString("not found")
			}
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).SendString("read error")
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".html":
			c.Set("Content-Type", "text/html; charset=utf-8")
		case ".js":
			c.Set("Content-Type", "application/javascript; charset=utf-8")
		case ".css":
			c.Set("Content-Type", "text/css; charset=utf-8")
		case ".svg":
			c.Set("Content-Type", "image/svg+xml")
		default:
			c.Set("Content-Type", "application/octet-stream")
		}
		return c.Send(data)
	})
	return app
}

// requestIDMiddleware stamps every request with a short correlation id
// (ADR 0006): echoed on the X-Request-Id response header of ALL responses
// and stashed in Locals so errcode.Respond folds the same value into error
// bodies and log lines. The id is always generated server-side — an inbound
// X-Request-Id header is never trusted (spoofing / log-injection).
func requestIDMiddleware(c *fiber.Ctx) error {
	id := newRequestID()
	c.Set(errcode.RequestIDHeader, id)
	c.Locals(errcode.RequestIDLocal, id)
	return c.Next()
}

// newRequestID returns a fresh 8-char hex id (4 bytes of crypto/rand). The
// time-derived fallback only fires if crypto/rand ever fails, so the header
// is populated regardless.
func newRequestID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err == nil {
		return hex.EncodeToString(b)
	}
	return fmt.Sprintf("%08x", time.Now().UnixNano())
}

// authMiddleware validates the Bearer token or cookie and injects the current user.
// It covers the /api and /api/ prefixes plus the embedded MCP /mcp (Task 2); frontend routes like /apis pass through to the SPA.
func (s *Server) authMiddleware(c *fiber.Ctx) error {
	p := c.Path()
	if p != "/api" && !strings.HasPrefix(p, "/api/") && p != "/mcp" && !strings.HasPrefix(p, "/mcp/") {
		return c.Next()
	}
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	if token == "" {
		token = c.Cookies("sentia_token")
	}
	u, err := s.St.UserBySession(token)
	if err != nil {
		return errcode.Fail(c, errcode.AUTH_UNAUTHENTICATED)
	}
	c.Locals("user", u)
	return c.Next()
}

// ---------- Auth ----------

func (s *Server) handleLogin(c *fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	u, err := s.St.GetUserByEmail(body.Email)
	if err != nil || s.St.CheckPassword(u, body.Password) != nil {
		if err == nil {
			s.St.Audit(u.ID, u.Name, "auth.login.failed", "user", u.ID, "")
		}
		return errcode.Fail(c, errcode.AUTH_INVALID_CREDENTIALS)
	}
	token, err := s.St.CreateSession(u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "auth.login", "user", u.ID, "")
	// first_run: no non-admin member exists yet — the /onboard wizard gate (spec §4.1)
	firstRun := false
	if has, err := s.St.HasNonAdminUser(); err == nil {
		firstRun = !has
	}
	return c.JSON(fiber.Map{"token": token, "user": u, "first_run": firstRun})
}

func (s *Server) handleLogout(c *fiber.Ctx) error {
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	_ = s.St.DeleteSession(token)
	c.ClearCookie("sentia_token")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleMe(c *fiber.Ctx) error {
	u := userOf(c)
	groups, _ := s.St.GroupsOf(u.ID)
	firstRun := false
	if has, err := s.St.HasNonAdminUser(); err == nil {
		firstRun = !has
	}
	return c.JSON(fiber.Map{
		"user": u, "groups": groups, "llm_available": s.LLM.Available(), "first_run": firstRun,
		"granted_actions": s.St.EffectiveActions(u),
	})
}

// handleMenus returns the menus visible to the current user (RBAC v2 DR1: global uses only the
// global matrix, project allows overlays). The frontend fetches it at login, caches it, and treats it as the sole source for the sidebar and settings sections.
func (s *Server) handleMenus(c *fiber.Ctx) error {
	menus, err := s.St.VisibleMenus(userOf(c))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(menus)
}

func (s *Server) handleDashboard(c *fiber.Ctx) error {
	feats, err := s.St.ListFeatures(0)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	byState := map[string]int{}
	for _, f := range feats {
		byState[f.State]++
	}
	cycle, _ := s.St.FeatureCycleStats()
	repos, _ := s.St.ListRepos(0)
	apiCount, _ := knotapi.CountAPIs(s.St.DB())
	probes, _ := s.St.ListProbes()
	process := s.St.ProcessStats()
	return c.JSON(fiber.Map{
		"features_by_state": byState, "feature_total": len(feats),
		"cycle": cycle, "repo_count": len(repos), "api_count": apiCount,
		"probe_count": len(probes), "process": process,
	})
}

// ---------- Layer C ----------

func (s *Server) handleUsers(c *fiber.Ctx) error {
	users, err := s.St.ListUsers()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(users)
}

func (s *Server) handleCreateUser(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	var body struct {
		Email            string   `json:"email"`
		Name             string   `json:"name"`
		Password         string   `json:"password"`
		GeneratePassword bool     `json:"generate_password"`
		IsAdmin          bool     `json:"is_admin"`
		Groups           []string `json:"groups"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Onboarding spec §5.2/§6.2: the backend is the only generation path; a manual
	// password (invite modal advanced option) must satisfy the user-chosen policy.
	pw, generated, code := resolveCreatePassword(body.Password, body.GeneratePassword)
	if code != "" {
		return errcode.Fail(c, code)
	}
	nu, err := s.St.CreateUser(body.Email, body.Name, pw, body.IsAdmin, body.Groups, model.CredentialStateInit)
	if err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "user.create", "user", nu.ID, body.Email)
	// The plaintext is returned exactly once, on this creation response (spec §6.2).
	resp := struct {
		model.User
		InitialPassword string `json:"initial_password,omitempty"`
	}{User: *nu}
	if generated {
		resp.InitialPassword = pw
	}
	return c.JSON(resp)
}

func (s *Server) handleUpdateUser(c *fiber.Ctx) error {
	me := userOf(c)
	id, _ := idParam(c, "id")
	if me.ID != id && !me.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "only self or admin")
	}
	var body struct {
		Name        string `json:"name"`
		IsAdmin     bool   `json:"is_admin"`
		ActiveGroup string `json:"active_group"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Anti-privilege-escalation: is_admin is admin-writable only; a regular user editing themselves is forced to false
	if !me.IsAdmin {
		body.IsAdmin = false
	}
	if err := s.St.UpdateUser(id, body.Name, body.IsAdmin, body.ActiveGroup); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(me.ID, me.Name, "user.update", "user", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteUser(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if id == u.ID {
		return bodyErr(c, errors.New("cannot delete yourself"))
	}
	if err := s.St.DeleteUser(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "user.delete", "user", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleSetPassword upgrades the legacy reset into "reissue an initial
// password" (onboarding spec §6.2) with a permission split (review M2a):
// an admin reissues for anyone (plaintext stashed, member back to init —
// generate_password mints and echoes a fresh mnemonic); a non-admin may reset
// only their OWN password, verified against the old one, which lands as their
// private secret (normal state, stash wiped); anything else is denied.
func (s *Server) handleSetPassword(c *fiber.Ctx) error {
	me := userOf(c)
	id, _ := idParam(c, "id")
	switch resolveResetPath(me.ID, me.IsAdmin, id) {
	case "denied":
		return errcode.Fail(c, errcode.PERM_DENIED, "only self or admin")
	}
	var body struct {
		Password         string `json:"password"`
		GeneratePassword bool   `json:"generate_password"`
		OldPassword      string `json:"old_password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if !me.IsAdmin {
		// Self path: old password proof + policy; never stashed, state normal.
		if bcrypt.CompareHashAndPassword([]byte(me.PasswordHash), []byte(body.OldPassword)) != nil {
			return errcode.Fail(c, errcode.AUTH_INVALID_CREDENTIALS)
		}
		if !store.PasswordMeetsPolicy(body.Password) {
			return errcode.Fail(c, errcode.USER_PASSWORD_TOO_WEAK)
		}
		if err := s.St.SetPasswordSelf(id, body.Password); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		s.St.Audit(me.ID, me.Name, "user.password.self_reset", "user", id, "")
		return c.JSON(fiber.Map{"ok": true})
	}
	pw, generated, code := resolveCreatePassword(body.Password, body.GeneratePassword)
	if code != "" {
		return errcode.Fail(c, code)
	}
	if err := s.St.SetPasswordAsInitial(id, pw); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.Fail(c, errcode.NOT_FOUND) // NOT_FOUND's template is argless
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(me.ID, me.Name, "user.password.reset", "user", id, "")
	resp := fiber.Map{"ok": true}
	if generated {
		resp["initial_password"] = pw
	}
	return c.JSON(resp)
}

// handleGetInitialPassword serves the members-page view/copy affordance
// (onboarding spec §6.2): org:write only, init state with a non-empty stash
// only, every view audited.
func (s *Server) handleGetInitialPassword(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	target, err := s.St.GetUser(id)
	if err != nil {
		return errcode.Fail(c, errcode.NOT_FOUND, "user")
	}
	if target.CredentialState != model.CredentialStateInit || target.InitialPassword == "" {
		return errcode.Fail(c, errcode.USER_INITIAL_PASSWORD_UNAVAILABLE)
	}
	s.St.Audit(u.ID, u.Name, "user.initial_password.view", "user", id, target.Email)
	return c.JSON(fiber.Map{"password": target.InitialPassword, "credential_state": target.CredentialState})
}

// handleMeCredentials is the first-login self-setup and (P1) self-service
// change endpoint (onboarding spec §6.2): display name + new password; the
// old password is waived in the init state and required once normal.
func (s *Server) handleMeCredentials(c *fiber.Ctx) error {
	me := userOf(c)
	var body struct {
		Name        string `json:"name"`
		NewPassword string `json:"new_password"`
		OldPassword string `json:"old_password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(body.Name) == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "name")
	}
	if code := evaluateCredentialUpdate(me.CredentialState, me.InitialPassword, me.PasswordHash, body.OldPassword, body.NewPassword); code != "" {
		return errcode.Fail(c, code)
	}
	if err := s.St.CompleteFirstLogin(me.ID, body.Name, body.NewPassword); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(me.ID, me.Name, "user.credentials.self_update", "user", me.ID, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetUserGroup(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	var body struct {
		Group  string `json:"group"`
		Member bool   `json:"member"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetUserGroup(id, body.Group, body.Member); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "user.group", "user", id, fmt.Sprintf("%s=%v", body.Group, body.Member))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleGroups(c *fiber.Ctx) error {
	groups, err := s.St.ListGroups()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(groups)
}

func (s *Server) handleGroupMembers(c *fiber.Ctx) error {
	members, err := s.St.GroupMembers(c.Params("name"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(members)
}

func (s *Server) handleMatrix(c *fiber.Ctx) error {
	m, err := s.St.ListMatrix()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(m)
}

func (s *Server) handleSetMatrix(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	var body model.RoleMatrixEntry
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetMatrix(body.Role, body.Action, body.Allowed); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "matrix.update", "role_matrix", 0, fmt.Sprintf("%s %s=%v", body.Role, body.Action, body.Allowed))
	return c.JSON(fiber.Map{"ok": true})
}

// handleMenuVisibility returns the Org.vue third-tab snapshot (spec §12): enabled registry rows (the
// client groups them into separator rows), the role-universe columns, deny-only overrides, and derived
// per-cell visibility for the three-state checkbox semantics.
func (s *Server) handleMenuVisibility(c *fiber.Ctx) error {
	snap, err := s.St.MenuVisibilityMatrix()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(snap)
}

// handleSetMenuVisibility upserts one deny-only cell (PUT /menu-visibility {role, menu_key, hidden}).
// Guard clauses (spec §12): role=admin is rejected — is_admin bypasses the overlay entirely, so admin rows are dead
// data and the org menu stays manageable (anti-lockout); unknown roles and unknown menu keys are rejected to avoid
// dead rows (S11 review main: role must exist in the builtin+groups_+matrix universe).
// hidden=false clears the cell, keeping the table strictly deny-only.
func (s *Server) handleSetMenuVisibility(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	var body model.MenuVisibility
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Role == "" || body.MenuKey == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("role and menu_key are required"))
	}
	if body.Role == "admin" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("admin is exempt from menu hiding"))
	}
	if !s.St.RoleExists(body.Role) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("unknown role %q", body.Role))
	}
	if !s.St.MenuKeyExists(body.MenuKey) {
		// NOT_FOUND's template carries no placeholder, so no interpolated arg is passed.
		return errcode.Fail(c, errcode.NOT_FOUND)
	}
	if body.Hidden {
		err = s.St.SetMenuHidden(body.Role, body.MenuKey, true)
	} else {
		err = s.St.ClearMenuHidden(body.Role, body.MenuKey)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "menuvis.update", "menu_visibility", 0,
		fmt.Sprintf("%s %s hidden=%v", body.Role, body.MenuKey, body.Hidden))
	return c.JSON(fiber.Map{"ok": true})
}

// handleClearMenuVisibility removes one cell's override (un-hide → derived visibility again).
func (s *Server) handleClearMenuVisibility(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	role, key := c.Params("role"), c.Params("menu_key")
	if role == "" || key == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("role and menu_key are required"))
	}
	if err := s.St.ClearMenuHidden(role, key); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "menuvis.update", "menu_visibility", 0, fmt.Sprintf("%s %s cleared", role, key))
	return c.JSON(fiber.Map{"ok": true})
}

// handleResetMenuVisibility wipes the whole overlay table (the "restore all defaults" action, spec §12).
func (s *Server) handleResetMenuVisibility(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	if err := s.St.ClearAllMenuVisibility(); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "menuvis.reset", "menu_visibility", 0, "all")
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A1 Projects ----------

func (s *Server) handleProjects(c *fiber.Ctx) error {
	list, err := s.St.ListProjects()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// Per-viewer membership annotations (2026-11-20): the frontend gates per-project
	// edit (owner) and lead-designation affordances on these two fields.
	u := userOf(c)
	var pms []model.ProjectMember
	if !u.IsAdmin {
		_ = s.St.DB().Select("project_id", "role", "lead_group").Where("user_id = ?", u.ID).Find(&pms).Error
	}
	byPID := map[int64]model.ProjectMember{}
	for _, pm := range pms {
		byPID[pm.ProjectID] = pm
	}
	for i := range list {
		if u.IsAdmin {
			list[i].MyRole = "owner" // the admin bypass reads as ownership in the UI
			continue
		}
		if pm, ok := byPID[list[i].ID]; ok {
			list[i].MyRole, list[i].MyLead = pm.Role, pm.LeadGroup
		}
	}
	return c.JSON(list)
}

func (s *Server) handleCreateProject(c *fiber.Ctx) error {
	// Materials domain (sidebar IA spec §3/D4): project CRUD guards moved org:write/feature:write -> material:write
	// (admin + project_admin; development loses this write path by design, spec D4).
	u, err := s.require(c, "material:write")
	if err != nil {
		return err
	}
	var p model.Project
	if err := c.BodyParser(&p); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(p.Name) == "" {
		return bodyErr(c, errors.New("project name must not be empty"))
	}
	if err := s.St.CreateProject(&p); err != nil {
		return bodyErr(c, err)
	}
	// The creator is the project owner (2026-11-20 ruling): project content/config
	// edits and lead designations belong to the owner from the first minute.
	if err := s.St.SetProjectMember(p.ID, u.ID, "owner"); err != nil {
		logx.L().Warn(fmt.Sprintf("project create: owner membership for user %d failed: %v", u.ID, err))
	}
	s.St.Audit(u.ID, u.Name, "project.create", "project", p.ID, p.Name)
	s.touchGraph()
	s.St.IndexEntity(store.ChunkSource{EntityType: "project", EntityID: p.ID, Title: "项目 " + p.Name, Text: p.Name + "\n" + p.Description})
	return c.JSON(p)
}

func (s *Server) handleUpdateProject(c *fiber.Ctx) error {
	// Project-owner ruling (2026-11-20): project content/config is owner(+sysadmin)-only —
	// material:write keeps CREATE/DELETE in the materials domain, the content edit moved.
	id, ierr := idParam(c, "id")
	if ierr != nil {
		return bodyErr(c, ierr)
	}
	u, err := s.requireProjectOwner(c, id)
	if err != nil {
		return err
	}
	var p model.Project
	if err := c.BodyParser(&p); err != nil {
		return bodyErr(c, err)
	}
	p.ID = id
	if err := s.St.UpdateProject(&p); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.update", "project", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteProject(c *fiber.Ctx) error {
	u, err := s.require(c, "material:write") // materials domain (spec §3/D4): was feature:write
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.DeleteProject(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.delete", "project", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleProjectMembers(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListProjectMembers(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleAddProjectMember(c *fiber.Ctx) error {
	pid, _ := idParam(c, "id")
	// DR10: this project's owner/maintainer may manage project members via the project overlay of org:write
	u, err := s.requireProject(c, "org:write", pid)
	if err != nil {
		return err
	}
	var body struct {
		UserID int64  `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetProjectMember(pid, body.UserID, body.Role); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member", "project", pid, fmt.Sprintf("user=%d role=%s", body.UserID, body.Role))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleRemoveProjectMember(c *fiber.Ctx) error {
	pid, _ := idParam(c, "id")
	uid, _ := idParam(c, "uid")
	u, err := s.requireProject(c, "org:write", pid) // DR10: in-project member management
	if err != nil {
		return err
	}
	if err := s.St.RemoveProjectMember(pid, uid); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member.remove", "project", pid, fmt.Sprintf("user=%d", uid))
	return c.JSON(fiber.Map{"ok": true})
}

// handleSetMemberLead designates/clears one member's function lead in the project
// (2026-11-20 ruling): the LeadGroup grant rides the project overlay (template:write
// via the implicit "lead" role); owner/sysadmin only.
func (s *Server) handleSetMemberLead(c *fiber.Ctx) error {
	pid, perr := idParam(c, "id")
	if perr != nil {
		return bodyErr(c, perr)
	}
	uid, uerr := idParam(c, "uid")
	if uerr != nil {
		return bodyErr(c, uerr)
	}
	u, err := s.requireProjectOwner(c, pid)
	if err != nil {
		return err
	}
	var body struct {
		LeadGroup string `json:"lead_group"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetProjectMemberLead(pid, uid, strings.TrimSpace(body.LeadGroup)); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member.lead", "project", pid, fmt.Sprintf("user=%d lead=%s", uid, body.LeadGroup))
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A2 Repositories ----------

// handleRepos lists repos; ?project_id= filters by project (spec §4.1: 0/absent = all).
// Each row carries the D-2 structure_status field (scan-frontend spec 1.4):
// "unavailable" when the engine is absent (install-state normal, not an
// error — the badge depends on it, so every state is filled, never
// omitted), otherwise the pure-disk derivation via codeprofile.Status.
// Cost per row is one stat plus a small JSON read (<1ms), so no batching.
//
// Scale-readiness spec D1/§3 progressive envelope: with none of
// page/size/q/structure_status the response keeps the legacy bare-array
// shape (existing callers — Repos.vue, useDesignPerceive, MCP
// context_overview — send at most project_id today); any one of them
// switches to the {items,total,page,size} envelope handled below.
// project_id stays a pure filter either way and alone never flips the shape.
func (s *Server) handleRepos(c *fiber.Ctx) error {
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	paged := c.Query("page") != "" || c.Query("size") != "" ||
		c.Query("q") != "" || c.Query("structure_status") != ""
	if !paged {
		out := []model.Repo{}
		if all {
			l, err := s.St.ListRepos(q)
			if err != nil {
				return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
			}
			out = l
		} else {
			for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
				l, _ := s.St.ListRepos(id)
				out = append(out, l...)
			}
		}
		s.fillStructureStatus(out)
		return c.JSON(out)
	}
	return s.handleReposPage(c, all, ids, q)
}

// reposPageResp is the /repos progressive envelope (scale-readiness spec §3):
// {items: [...RepoView], total, page, size} — total counts the filtered set
// (for the structure_status window variant: within the window, see below).
type reposPageResp struct {
	Items []model.Repo `json:"items"`
	Total int64        `json:"total"`
	Page  int          `json:"page"`
	Size  int          `json:"size"`
}

// handleReposPage serves the envelope shape. q and project_id narrow in SQL
// (store.ListReposPage); structure_status is disk-derived (not a SQL column),
// so per spec §6.2 it filters a candidate window of at most 5x size rows
// walked from the top of the same q/project_id query, with the total counted
// inside the window — the documented P0 cap.
func (s *Server) handleReposPage(c *fiber.Ctx, all bool, ids []int64, projectID int64) error {
	page, _ := strconv.Atoi(c.Query("page")) // parse errors fall through to the defaults
	size, _ := strconv.Atoi(c.Query("size"))
	pq := store.PageQuery{Page: page, Size: size}.Normalize()

	structStatus := c.Query("structure_status")
	switch structStatus {
	case "", codeprofile.StatusFresh, codeprofile.StatusStale, codeprofile.StatusNone, codeprofile.StatusUnavailable:
	default:
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("structure_status must be one of fresh|stale|none|unavailable, got %q", structStatus))
	}

	search := c.Query("q")
	fetch := func(p store.PageQuery) ([]model.Repo, int64, error) {
		if all {
			return s.St.ListReposPage(projectID, search, p.Page, p.Size)
		}
		return s.St.ListReposPageScoped(ids, search, p.Page, p.Size)
	}
	// Count-free traversal for the window walk below (platform hardening §4, window
	// COUNT fix): the window response total is derived from the walked candidates,
	// so the per-page COUNT of the counting fetch is pure waste there.
	fetchRows := func(p store.PageQuery) ([]model.Repo, error) {
		if all {
			return s.St.ListReposPageNoCount(projectID, search, p.Page, p.Size)
		}
		return s.St.ListReposPageScopedNoCount(ids, search, p.Page, p.Size)
	}

	if structStatus == "" {
		rows, total, err := fetch(pq)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		s.fillStructureStatus(rows)
		return c.JSON(reposPageResp{Items: rows, Total: total, Page: pq.Page, Size: pq.Size})
	}

	// §6.2 candidate window: walk up to 5x size candidate rows of the SAME
	// q/project_id query, derive each row's status with the one list
	// derivation, keep the matches, then slice them by the requested page.
	const windowFactor = 5
	limit := windowFactor * pq.Size
	var candidates []model.Repo
	for p := 1; len(candidates) < limit; p++ {
		rows, err := fetchRows(store.PageQuery{Page: p, Size: pq.Size})
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		if len(rows) == 0 {
			break
		}
		candidates = append(candidates, rows...)
		if len(rows) < pq.Size { // short page = the filtered list ended
			break
		}
	}
	s.fillStructureStatus(candidates)
	matches := make([]model.Repo, 0, len(candidates))
	for _, r := range candidates {
		if r.StructureStatus == structStatus {
			matches = append(matches, r)
		}
	}

	items := []model.Repo{}
	start := (int64(pq.Page) - 1) * int64(pq.Size)
	if start < int64(len(matches)) {
		end := start + int64(pq.Size)
		if end > int64(len(matches)) {
			end = int64(len(matches))
		}
		items = matches[start:end]
	}
	return c.JSON(reposPageResp{Items: items, Total: int64(len(matches)), Page: pq.Page, Size: pq.Size})
}

// fillStructureStatus derives the D-2 list field for every row with the one
// list derivation: "unavailable" when the engine is absent, otherwise the
// pure-disk codeprofile.Status. The §6.2 window filter reuses exactly this
// so the filter and the emitted field can never disagree.
func (s *Server) fillStructureStatus(rows []model.Repo) {
	scvHome, scvUp := s.scvStructureHome()
	for i := range rows {
		if !scvUp {
			rows[i].StructureStatus = codeprofile.StatusUnavailable
			continue
		}
		rows[i].StructureStatus = codeprofile.Status(scvHome, rows[i].ID, rows[i].LastHead)
	}
}

// scvStructureHome resolves the codeprofile root for the structure read
// side. The home is usable in every engine state — a snapshot built while
// the engine was installed stays readable after the binary disappears
// (reading is pure disk); only up (engine Available) differs, and it gates
// the list field's "unavailable" override, never the read endpoint.
func (s *Server) scvStructureHome() (home string, up bool) {
	if s.scv != nil && s.scv.Home != "" {
		return s.scv.Home, s.scv.Available()
	}
	return s.scvHome(), false
}

// senseSem caps the concurrency of post-registration async perception (avoids clone/index IO storms when batch-registering via scan onboarding).
var senseSem = make(chan struct{}, 3)

func (s *Server) handleCreateRepo(c *fiber.Ctx) error {
	// Materials domain (sidebar IA spec §3/D4): repo CRUD was entity:write (+project overlay) — now
	// material:write, global decision (admin + project_admin); the development narrowing is intentional (spec D4).
	u, err := s.require(c, "material:write")
	if err != nil {
		return err
	}
	var body struct {
		model.Repo
		Token string `json:"token"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// (Overlay fallback removed with the material:write switch, same as handleCreateDatabase — spec §3/D4:
	// the materials domain is one global decision; owner/maintainer overlays carry no material:write rows,
	// so a project_admin registering a repo attached to a project must not be re-checked against entity:write.)
	tokenEnc, err := s.Vault.Encrypt(body.Token)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// D6 registration is synchronous: the repo row must not survive a failed materialization.
	// The target dir is <storageRoot>/repos/<id> (repoDir) and GORM assigns the ID on insert, so the guarded
	// flow is insert -> materialize -> delete-on-failure — from the API's viewpoint the row never
	// existed (a DeleteRepo failure is logged, not fatal: the orphaned row keeps the repoLocalPath
	// backfill channel as its safety net).
	if err := s.St.CreateRepo(&body.Repo, tokenEnc); err != nil {
		return bodyErr(c, err)
	}
	if err := s.materializeRepoCopy(&body.Repo, body.Token); err != nil {
		if delErr := s.St.DeleteRepo(body.Repo.ID); delErr != nil {
			logx.L().Error(fmt.Sprintf("repo %d registration rollback failed (orphaned row remains, repoLocalPath backfill can still materialize it): %v", body.Repo.ID, delErr))
		}
		// Never leave this registration's dir behind; RemoveAll on a link unlinks only the link
		// (the linked original tree is untouched).
		if rmErr := os.RemoveAll(s.repoDir(body.Repo.ID)); rmErr != nil {
			logx.L().Error(fmt.Sprintf("repo %d registration dir cleanup failed: %v", body.Repo.ID, rmErr))
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return errcode.Fail(c, errcode.REPO_CLONE_TIMEOUT, body.Repo.URL)
		}
		if !gitutil.IsRemoteURL(body.Repo.URL) {
			// Link-side failure: the given local path cannot be linked (same family as the
			// directory guards of scan/FS browse).
			return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "repo path cannot be linked: "+err.Error())
		}
		// The remote answered with a definitive git-level refusal (not-found/auth), not a timeout.
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.create", "repo", body.Repo.ID, body.Repo.Name)
	// A2-2 auto-perception after registration: one async trigger (reuses the manual-scan SenseRepo logic;
	// cloning a large repo can take minutes, so it must not stretch the register response). The D6
	// synchronous materialization above already produced the local copy, so this finds it in place and
	// the CloneOrPull inside repoLocalPath degenerates to a fast pull. Failures are only logged; a manual scan can retry.
	go func(repoID int64) {
		senseSem <- struct{}{}
		defer func() { <-senseSem }()
		stats, err := s.SenseRepo(repoID, false, "")
		if err != nil {
			logx.L().Error(fmt.Sprintf("repo %d auto-perception after registration failed (manual scan can retry): %v", repoID, err))
			return
		}
		// SCV failures are partial success — logged here, never fatal (D-2 surfaces them later).
		LogScvStepFailure("register", repoID, stats)
		s.touchGraph()
	}(body.Repo.ID)
	return c.JSON(body.Repo)
}

// settingRepoCloneTimeout is the settings key bounding the synchronous registration clone
// (design-auto-perception D6); the stored value is seconds, default "300".
const settingRepoCloneTimeout = "repo.cloneTimeoutSeconds"

// defaultRepoCloneTimeout bounds a registration clone when the setting is unset/invalid.
const defaultRepoCloneTimeout = 300 * time.Second

// repoCloneTimeoutSeconds parses repo.cloneTimeoutSeconds; empty/invalid/non-positive values
// fall back to the 300s default (agent.max_budget_usd precedent: settings rows are free text,
// the parser owns the guard).
func repoCloneTimeoutSeconds(v string) time.Duration {
	if v == "" {
		return defaultRepoCloneTimeout
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return defaultRepoCloneTimeout
	}
	return time.Duration(n) * time.Second
}

// settingRepoSenseInterval is the settings key driving the periodic sense loop
// (design-auto-perception D9): minutes between unattended re-scans of every repo;
// default "0" = disabled. The setting is the only runtime source; the pre-branch
// repo.sense_interval setting and SENTIA_REPO_SENSE_INTERVAL env are migrated onto it
// once at boot (cmd/sentia migrateSenseIntervalSetting, final review C1 — that same
// ruling also retired main.go's duplicate scheduler, leaving this loop the only
// periodic scanner).
const settingRepoSenseInterval = "repo.senseIntervalMinutes"

// senseLoopDisabledPoll is the re-check cadence while repo.senseIntervalMinutes is
// disabled: the loop must not exit (a later settings change applies on the next
// check), so it parks for this fixed span and re-reads the setting.
const senseLoopDisabledPoll = time.Minute

// senseInterval hot-reads repo.senseIntervalMinutes (through the store on every call,
// never cached — a settings-page change is visible on the next loop round without a
// restart). "0"/unset/invalid/non-positive values disable the loop (0); a positive
// integer is minutes (repoCloneTimeoutSeconds precedent: settings rows are free text,
// the parser owns the guard — only the fallback differs, 0 vs the clone budget).
func senseInterval(st *store.Store) time.Duration {
	return parseSenseInterval(st.GetSetting(settingRepoSenseInterval))
}

// parseSenseInterval is senseInterval's pure value half.
func parseSenseInterval(v string) time.Duration {
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Minute
}

// senseLoopDeps carries the sense loop's injectable seams. Production wires the
// store-backed implementations (Server.senseLoopDeps); unit tests substitute all
// four so no real timer or store round trip is needed.
type senseLoopDeps struct {
	interval func() time.Duration                              // hot settings read, once per round
	repos    func() ([]model.Repo, error)                      // repo list source
	sense    func(repoID int64, force bool, lang string) error // one repo scan (SenseRepo shape)
	sleep    func(ctx context.Context, d time.Duration) bool   // ctx-aware park; false = ctx done
}

// senseLoopDeps wires the production seams over the server.
func (s *Server) senseLoopDeps() senseLoopDeps {
	return senseLoopDeps{
		interval: func() time.Duration { return senseInterval(s.St) },
		repos:    func() ([]model.Repo, error) { return s.St.ListRepos(0) },
		sense:    senseSeam(s.SenseRepo, LogScvStepFailure, s.touchGraph),
		sleep:    senseLoopSleep,
	}
}

// senseSeam adapts one SenseRepo call into the loop's sense seam (final review C1): on
// success the embedded SCV step failures are logged — SenseRepo reports them as partial
// success inside stats and the unattended loop must not swallow them (the register
// call-site precedent, LogScvStepFailure("register", ...)) — and the debounced graph
// rebuild is scheduled (material may have changed, handleScanRepo precedent). On error
// neither side effect fires; the error propagates and the loop logs and continues.
// scan/logger/touch are parameters so the success/failure branches are unit-testable
// without a repo fixture.
func senseSeam(
	scan func(repoID int64, force bool, lang string) (map[string]any, error),
	scvLog func(scope string, repoID int64, stats map[string]any),
	touch func(),
) func(repoID int64, force bool, lang string) error {
	return func(repoID int64, force bool, lang string) error {
		stats, err := scan(repoID, force, lang)
		if err == nil {
			scvLog("sense-loop", repoID, stats)
			touch()
		}
		return err
	}
}

// senseLoopSleep parks for d unless ctx is done first; false tells the loop to exit.
func senseLoopSleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// runSenseLoop is the periodic repo sense loop body (D9). Each round hot-reads the
// interval — 0 parks the loop at the fixed check cadence instead of exiting, so an
// interval configured later applies on the next check; when enabled, the loop first
// parks for the interval and then re-scans every repo sequentially via SenseRepo(id,
// false, "") — wait-then-scan is the retired main.go scheduler's time.After semantics
// (first scan one interval after boot, no boot-time scan storm), preserved because the
// migration default keeps legacy deployments always-on. The HEAD-unchanged skip inside
// SenseRepo keeps unchanged repos cheap, and force=false is what makes that path
// active. Scan failures are only logged and the round continues (the next round
// retries); repo scanning is deliberately sequential, no per-repo parallelism. ctx
// cancellation stops the loop promptly, including between two repos.
func runSenseLoop(ctx context.Context, d senseLoopDeps) {
	for ctx.Err() == nil {
		interval := d.interval()
		if interval <= 0 {
			if !d.sleep(ctx, senseLoopDisabledPoll) {
				return
			}
			continue
		}
		if !d.sleep(ctx, interval) {
			return
		}
		repos, err := d.repos()
		if err != nil {
			logx.L().Error(fmt.Sprintf("sense loop: repo list failed (next round retries): %v", err))
		}
		for _, r := range repos {
			if ctx.Err() != nil {
				return
			}
			if err := d.sense(r.ID, false, ""); err != nil {
				logx.L().Error(fmt.Sprintf("sense loop: repo %d scan failed (next round retries): %v", r.ID, err))
			}
		}
	}
}

// cloneRetryBackoff paces budget-bounded clone retries; it doubles per round up to
// cloneRetryBackoffMax so a long budget cannot spin the loop hot.
const (
	cloneRetryBackoff    = 100 * time.Millisecond
	cloneRetryBackoffMax = 5 * time.Second
)

// cloneRemoteWithBudget clones url into dir under a wall-clock budget (D6: registration is
// synchronous, so "did not complete within the budget" IS the timeout contract). A transfer
// still running at the deadline is aborted by the context and classified as such; an
// unreachable remote (connection refused answers in ~ms) is retried with backoff — the
// equivalent of git's own reconnect behavior — until the budget lapses, so the outcome is the
// same REPO_CLONE_TIMEOUT either way. A definitive git-level refusal (repository not found /
// auth rejected: the remote ANSWERED) fails fast instead of burning the budget. Every retry
// starts from a clean directory: a partial .git left by an aborted attempt breaks PlainOpen.
func cloneRemoteWithBudget(dir, url, token string, budget time.Duration) error {
	// A stale link at dir (ID reuse after a row delete) must never be cloned THROUGH into the
	// tree it points at; RemoveAll unlinks the link itself, its target stays untouched.
	if fi, err := os.Lstat(dir); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove stale link %s: %w", dir, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	backoff := cloneRetryBackoff
	for {
		err := gitutil.CloneOrPullCtx(ctx, dir, url, token)
		if err == nil {
			return nil
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return err // budget lapsed mid-transfer
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			// Budget lapsed in the instant between the failure and the check: chain the
			// deadline so the classification stays "timeout" (never a stray upstream 502).
			return fmt.Errorf("clone %s: %w (%v)", url, ctxErr, err)
		}
		if isDefinitiveCloneRefusal(err) {
			return err // the remote answered; retrying cannot change the answer
		}
		// Transient failure: drop the partial copy and retry within the budget.
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			return fmt.Errorf("remove partial clone %s: %w", dir, rmErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > cloneRetryBackoffMax {
			backoff = cloneRetryBackoffMax
		}
	}
}

// isDefinitiveCloneRefusal reports whether err is the remote git service itself refusing the
// operation (404 repository, 401/403 auth, empty repo) as opposed to the remote being
// unreachable — a definitive answer cannot change by retrying, so registration fails fast
// with the generic upstream code instead of timing out.
func isDefinitiveCloneRefusal(err error) bool {
	return errors.Is(err, transport.ErrRepositoryNotFound) ||
		errors.Is(err, transport.ErrEmptyRemoteRepository) ||
		errors.Is(err, transport.ErrAuthenticationRequired) ||
		errors.Is(err, transport.ErrAuthorizationFailed) ||
		errors.Is(err, transport.ErrInvalidAuthMethod)
}

// materializeRepoCopy materializes the repo's local copy at registration time (D6): a remote
// URL clones synchronously into <storageRoot>/repos/<id> (repoDir) under the clone budget; a local path is
// linked there through repoLocalPath (single source of the linking discipline: absolutized
// target, idempotent, empty path keeps the legacy no-link contract). The repo ID names the
// target dir and GORM assigns it on insert, so this runs after CreateRepo inside the guarded
// delete-on-failure flow of handleCreateRepo.
func (s *Server) materializeRepoCopy(repo *model.Repo, token string) error {
	dir := s.repoDir(repo.ID)
	if !gitutil.IsRemoteURL(repo.URL) {
		_, err := s.repoLocalPath(repo)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("create repos dir: %w", err)
	}
	budget := repoCloneTimeoutSeconds(s.St.GetSetting(settingRepoCloneTimeout))
	if err := cloneRemoteWithBudget(dir, repo.URL, token, budget); err != nil {
		return err
	}
	// Record the clone location like repoLocalPath's remote branch does, so the row is
	// self-describing even before the first perception touches it.
	return s.St.UpdateRepoLocalPath(repo.ID, dir)
}

// ---------- Scan onboarding (RepoScan P0) ----------

// scanDiskItem is a preview row: probe result + registration duplicate/name-conflict flags.
type scanDiskItem struct {
	gitutil.DiscoveredRepo
	Registered   bool  `json:"registered"`    // same URL or path as an already-registered repo
	RegisteredID int64 `json:"registered_id"` // the matched registered repo (for jump/hint UI)
	NameConflict bool  `json:"name_conflict"` // same name as a registered repo (no unique constraint; warning only, renaming is allowed)
	Duplicate    bool  `json:"duplicate"`     // duplicate within this result set (same URL/path)
}

// handleScanDisk probes directories: body {path, recursive}; read-only preview of the directory itself or of project
// directories among its children (.git or build markers such as go.mod/package.json/pom.xml/build.gradle/uv.lock;
// paths are server-side, ~ supported). recursive=true descends at most 3 levels (stops once a project is
// detected, skips node_modules etc.). Nothing is persisted; import reuses POST /repos.
func (s *Server) handleScanDisk(c *fiber.Ctx) error {
	if _, err := s.requireAnyProject(c, "entity:write"); err != nil {
		return err
	}
	var body struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	root, err := gitutil.ExpandPath(body.Path)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "directory path")
	}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "directory not found, check the path")
		}
		return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "directory not accessible: "+err.Error())
	}
	if !info.IsDir() {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "path is not a directory")
	}
	maxDepth := 1
	if body.Recursive {
		maxDepth = 3
	}
	found, err := gitutil.DiscoverRepos(root, maxDepth)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "directory not readable: "+err.Error())
	}
	items, err := s.markScanItems(found)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"root": root, "items": items})
}

// handleFSBrowse is the directory browser (Browse button): lists first-level subdirectories under path
// (directories only, no file contents exposed), letting the frontend FolderPicker pick a system-level directory. Empty path = user home,
// plus quick roots (home/Desktop/Documents/Downloads, only those that exist).
func (s *Server) handleFSBrowse(c *fiber.Ctx) error {
	if _, err := s.requireAnyProject(c, "entity:write"); err != nil {
		return err
	}
	raw := strings.TrimSpace(c.Query("path"))
	if raw == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		type fsRoot struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}
		roots := []fsRoot{{Name: "主目录", Path: home}}
		for _, n := range []string{"Desktop", "Documents", "Downloads"} {
			p := filepath.Join(home, n)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				roots = append(roots, fsRoot{Name: n, Path: p})
			}
		}
		return c.JSON(fiber.Map{"path": home, "parent": "", "dirs": listSubDirs(home), "home": home, "roots": roots})
	}
	root, err := gitutil.ExpandPath(raw)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "directory path")
	}
	info, err := os.Stat(root)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "directory not found or inaccessible")
	}
	if !info.IsDir() {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "path is not a directory")
	}
	parent := filepath.Dir(root)
	if parent == root { // no parent above the root
		parent = ""
	}
	return c.JSON(fiber.Map{"path": root, "parent": parent, "dirs": listSubDirs(root), "home": ""})
}

// listSubDirs lists first-level subdirectories (including symlinks to directories), sorted by name.
func listSubDirs(root string) []fiber.Map {
	entries, err := os.ReadDir(root)
	if err != nil {
		return []fiber.Map{}
	}
	dirs := []fiber.Map{}
	for _, e := range entries {
		if !e.IsDir() {
			// symlink to a directory: DirEntry.IsDir is false, so follow the link and re-check
			if e.Type()&os.ModeSymlink == 0 {
				continue
			}
			if st, err := os.Stat(filepath.Join(root, e.Name())); err != nil || !st.IsDir() {
				continue
			}
		}
		dirs = append(dirs, fiber.Map{"name": e.Name(), "path": filepath.Join(root, e.Name())})
	}
	return dirs
}

// markScanItems flags duplicates against registered repos (two tracks: with a remote -> normalized-URL match;
// without -> normalized local-path match, comparing both URL and LocalPath of registered repos),
// and additionally flags name conflicts and in-result duplicates. Pure logic, easy to unit-test directly.
func (s *Server) markScanItems(found []gitutil.DiscoveredRepo) ([]scanDiskItem, error) {
	repos, err := s.St.ListRepos(0)
	if err != nil {
		return nil, err
	}
	urlMap := map[string]int64{}  // normalized remote URL -> repo id
	pathMap := map[string]int64{} // normalized local path -> repo id
	names := map[string]bool{}
	for _, r := range repos {
		if gitutil.IsRemoteURL(r.URL) {
			urlMap[gitutil.NormalizeRemote(r.URL)] = r.ID
		} else {
			pathMap[gitutil.NormalizeLocalPath(r.URL)] = r.ID
		}
		if r.LocalPath != "" {
			pathMap[gitutil.NormalizeLocalPath(r.LocalPath)] = r.ID
		}
		names[r.Name] = true
	}
	items := make([]scanDiskItem, 0, len(found))
	seenURL := map[string]bool{}
	seenPath := map[string]bool{}
	for _, f := range found {
		it := scanDiskItem{DiscoveredRepo: f}
		if f.RemoteURL != "" {
			if id, ok := urlMap[gitutil.NormalizeRemote(f.RemoteURL)]; ok {
				it.Registered, it.RegisteredID = true, id
			}
		}
		if !it.Registered {
			if id, ok := pathMap[gitutil.NormalizeLocalPath(f.Path)]; ok {
				it.Registered, it.RegisteredID = true, id
			}
		}
		if !it.Registered {
			it.Duplicate = seenPath[gitutil.NormalizeLocalPath(f.Path)]
			if f.RemoteURL != "" && seenURL[gitutil.NormalizeRemote(f.RemoteURL)] {
				it.Duplicate = true
			}
		}
		it.NameConflict = names[f.Name] && !it.Registered
		seenURL[gitutil.NormalizeRemote(f.RemoteURL)] = true
		seenPath[gitutil.NormalizeLocalPath(f.Path)] = true
		items = append(items, it)
	}
	return items, nil
}

func (s *Server) handleUpdateRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.require(c, "material:write") // materials domain (spec §3/D4): was entity:write via project overlay
	if err != nil {
		return err
	}
	var body struct {
		model.Repo
		Token string `json:"token"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	body.Repo.ID = id
	tokenEnc := ""
	if body.Token != "" {
		tokenEnc, err = s.Vault.Encrypt(body.Token)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	if err := s.St.UpdateRepo(&body.Repo, tokenEnc); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.update", "repo", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.require(c, "material:write") // materials domain (spec §3/D4): was entity:write via project overlay
	if err != nil {
		return err
	}
	if err := s.St.DeleteRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("repo", id)
	s.St.Audit(u.ID, u.Name, "repo.delete", "repo", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleRepoGroups lists the Knot group IDs attached to a repo (ADR 0003).
func (s *Server) handleRepoGroups(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	return c.JSON(fiber.Map{"groupIds": s.St.ListRepoGroups(id)})
}

// handleSetRepoGroups fully replaces the group associations of a repo (body {groupIds:[...]}; empty array clears;
// groups are validated to exist). Deliberately still entity:write + project overlay — repo CRUD moved to
// material:write with the sidebar IA task S1 (spec §3/D4), but this Knot-association surface keeps its
// historical overlay-writable behavior (same note as the route comment in Handler()).
func (s *Server) handleSetRepoGroups(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		GroupIDs []uint `json:"groupIds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	// Validate after dedup: every group ID must exist in knot_groups (a non-empty list is rejected outright when the knot tables are absent).
	uniq := dedupeUintSlice(body.GroupIDs)
	if n := knotapi.CountGroupsByIDs(s.St.DB(), uniq); len(uniq) > 0 && n != int64(len(uniq)) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown group ID")
	}
	if err := s.St.SetRepoGroups(id, uniq); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.groups.set", "repo", id, fmt.Sprintf("group_ids=%v", uniq))
	s.touchGraph() // association changes affect the graph PROVIDES/REFERENCES edges
	return c.JSON(fiber.Map{"ok": true})
}

// repoGroupsChangeBody is one element of the groups-batch payload: the same
// full-replacement write the per-repo PUT carries ({groupIds}), keyed by repo.
type repoGroupsChangeBody struct {
	RepoID   int64  `json:"repo_id"`
	GroupIDs []uint `json:"group_ids"`
}

// handleSetRepoGroupsBatch applies several repos' full group replacements in ONE
// transaction (platform hardening §4, review focus 5): per repo the EXISTING
// per-repo PUT semantics — same validation (repo exists, every group id exists,
// per-repo project overlay on entity:write), same store core (SetRepoGroupsTx
// via SetRepoGroupsBatch) and the same audit granularity (one repo.groups.set
// row per repo, byte-equal detail — the audit rows do NOT collapse into a
// single batch row). Validation runs for the whole request BEFORE the
// transaction opens; a rejected or failed batch writes nothing.
func (s *Server) handleSetRepoGroupsBatch(c *fiber.Ctx) error {
	var body struct {
		Changes []repoGroupsChangeBody `json:"changes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if len(body.Changes) == 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_BODY, errors.New("changes must not be empty"))
	}

	u := userOf(c)
	type prepared struct {
		repoID int64
		uniq   []uint
	}
	preps := make([]prepared, 0, len(body.Changes))
	seenRepo := make(map[int64]bool, len(body.Changes))
	for _, ch := range body.Changes {
		if ch.RepoID <= 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("repo_id must be a positive integer, got %d", ch.RepoID))
		}
		// One full-replacement write per repo: two changes for the same repo would
		// race inside the transaction with a winner decided by array order.
		if seenRepo[ch.RepoID] {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("duplicate repo_id %d in changes", ch.RepoID))
		}
		seenRepo[ch.RepoID] = true
		if _, err := s.St.GetRepo(ch.RepoID); err != nil {
			return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
		}
		uniq := dedupeUintSlice(ch.GroupIDs)
		if n := knotapi.CountGroupsByIDs(s.St.DB(), uniq); len(uniq) > 0 && n != int64(len(uniq)) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown group ID")
		}
		// Per-repo authorization, identical to the per-repo PUT (the overlay follows
		// each repo's project; a denial aborts the whole batch before any write).
		if _, err := s.requireProject(c, "entity:write", s.projectOfRepo(ch.RepoID)); err != nil {
			return err
		}
		preps = append(preps, prepared{repoID: ch.RepoID, uniq: uniq})
	}

	changes := make([]store.RepoGroupsChange, len(preps))
	for i, p := range preps {
		changes[i] = store.RepoGroupsChange{RepoID: p.repoID, GroupIDs: p.uniq}
	}
	if err := s.St.SetRepoGroupsBatch(changes); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// Audit after commit, one row per repo in change order — the exact action /
	// entity / detail the sequential per-repo PUTs produce (review focus 5).
	for _, p := range preps {
		s.St.Audit(u.ID, u.Name, "repo.groups.set", "repo", p.repoID, fmt.Sprintf("group_ids=%v", p.uniq))
	}
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true, "updated": len(preps)})
}

// dedupeUintSlice removes duplicates preserving first-appearance order (the
// per-repo PUT's group-id dedup, shared with the batch path).
func dedupeUintSlice(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	uniq := make([]uint, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	return uniq
}

// handleRepoGroupLinks returns the full attachment mapping (settings page resolves groupId->repos; read side,
// same api-group feature:read as handleRepoGroups — no require inside the handler).
func (s *Server) handleRepoGroupLinks(c *fiber.Ctx) error {
	links := s.St.ListRepoGroupLinks()
	// Pre-allocate a non-nil slice so an empty table serializes as [] instead of null
	out := make([]fiber.Map, 0, len(links))
	for _, l := range links {
		out = append(out, fiber.Map{"repo_id": l.RepoID, "group_id": l.GroupID})
	}
	return c.JSON(out)
}

// DefaultDataDir returns the default data directory, ~/.sentia, built with filepath.Join over
// os.UserHomeDir so it resolves on every platform — never a literal "~/" string (D8). When the home
// directory cannot be determined (degenerate environments) it falls back to the legacy "./data".
func DefaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "./data"
	}
	return filepath.Join(home, ".sentia")
}

// settingStorageDataDir is the settings key (D7) overriding the startup data directory for
// the path-joining storage consumers: a non-empty ABSOLUTE path wins, anything else falls
// back to the startup DataDir (empty = follow the startup root).
const settingStorageDataDir = "storage.dataDir"

// materialsVGFile is the material graph snapshot file name under the storage root.
const materialsVGFile = "materials.vg"

// resolveStorageRoot resolves the effective storage root (D7): the storage.dataDir setting
// wins while it is a non-empty ABSOLUTE path — a relative value would resolve against the
// process CWD (rejected per the filepath discipline, D8) — anything else falls back to the
// startup dataDir. Reads the store on every call so setting changes apply without a restart.
func resolveStorageRoot(st *store.Store, dataDir string) string {
	if v := st.GetSetting(settingStorageDataDir); v != "" && filepath.IsAbs(v) {
		return v
	}
	return dataDir
}

// storageRoot returns the effective storage root for the path-joining consumers (repos dir,
// scv home, materials.vg): the storage.dataDir setting (non-empty absolute) wins over the
// startup DataDir, re-read from the DB on every call — a settings change takes effect on the
// next use, no restart. NOT for the store/vault themselves (they live at the startup DataDir
// and never move at runtime) and not for the open graph (its vg path is read at open/reload
// time only, see reloadGraph).
func (s *Server) storageRoot() string {
	return resolveStorageRoot(s.St, s.DataDir)
}

// MaterialsGraphPath returns the materials.vg snapshot path under the effective storage root
// (D7). Exported so cmd/sentia opens the initial graph at the same path the Server later
// reloads to — main.go keeps constructing the graph, the path derivation lives server-side.
// The path is read at open/reload time only: changing storage.dataDir does not hot-swap the
// open graph (reloadGraph does, explicitly).
func MaterialsGraphPath(st *store.Store, dataDir string) string {
	return filepath.Join(resolveStorageRoot(st, dataDir), materialsVGFile)
}

// repoDir returns the local-copy dir of a repo, <storageRoot>/repos/<id> (D7): the single
// path assembler for the repos tree (T3 review flagged the join being repeated in ~3 places
// — registration rollback, materialization, and lazy resolution must not drift). Routed
// through storageRoot() so the storage.dataDir setting relocates every consumer at once;
// read per use (hot).
func (s *Server) repoDir(id int64) string {
	return filepath.Join(s.storageRoot(), "repos", fmt.Sprintf("%d", id))
}

// scvHome returns the SCV structure home, <storageRoot>/scv (D7): shared by the structure
// read side (scvStructureHome) and the agent-mode engine branch so snapshots always resolve
// under the effective root. Read per use (hot). (The scvembed Deps.Home and scvrun.Detect
// are bound at construction time — the exec-engine detection stays startup-pinned by design.)
func (s *Server) scvHome() string {
	return filepath.Join(s.storageRoot(), "scv")
}

// reloadGraph re-derives the materials.vg path from storageRoot() and reopens the graph
// there (D7): the old engine handle is closed WITHOUT saving to the old path (the T5
// storage migration moves the vg file before calling this; saving would recreate a stray
// copy at the old root) and the graph loads the snapshot at the new root, rebuilding from
// SQLite when it is not there yet. Explicit-only — a storage.dataDir change alone never
// hot-swaps the open graph (the vg path is read at open/reload time). The *graph.Graph
// handle is unchanged (Graph.Reopen swaps the engine graph under its own lock): every
// holder — the chatbot bot, cmd/sentia's deferred Close — keeps a valid, saving handle;
// replacing the instance would strand them on a closed graph.
func (s *Server) reloadGraph() {
	s.graphMu.Lock()
	defer s.graphMu.Unlock()
	if s.G == nil {
		return
	}
	s.graphPath = MaterialsGraphPath(s.St, s.DataDir)
	s.G.Reopen(s.graphPath)
}

// repoLocalPath resolves the local path of a repo (D6): a local-path repo (URL not remote, existing
// LocalPath wins as the link target, absolutized before linking) is linked into storageRoot()/repos/<id>
// (repoDir) via gitutil.EnsureLink and the link path is returned — legacy rows that predate linking are
// linked lazily on first touch (backfill), and the DB LocalPath keeps recording the ORIGINAL path (never
// the link) so repeated calls stay idempotent; a remote git URL ignores the DB LocalPath and always
// CloneOrPulls into repoDir
// then writes it back — short-circuiting on the first-cloned LocalPath would freeze the baseline of
// SenseRepo/dispatched perception forever (force semantics: every perception pulls the remote tip first).
func (s *Server) repoLocalPath(repo *model.Repo) (string, error) {
	dir := s.repoDir(repo.ID)
	if !gitutil.IsRemoteURL(repo.URL) {
		target := repo.LocalPath
		if target == "" {
			target = repo.URL
		}
		if target == "" {
			// Empty original path keeps the legacy contract: return an empty root so the
			// caller (senseRepo) fails the native chain with "repo path is empty" instead of
			// linking to "" (a dangling link would read as a successful empty scan).
			return "", nil
		}
		// Absolutize the target before linking: os.Symlink stores it verbatim, and a storable
		// relative URL/LocalPath would become a relative link resolved against the link's own
		// directory (<storageRoot>/repos, not the process CWD) — pointing reads at the wrong tree.
		abs, err := filepath.Abs(target)
		if err != nil {
			return "", fmt.Errorf("resolve repo path %q to absolute: %w", target, err)
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return "", fmt.Errorf("create repos dir: %w", err)
		}
		if err := gitutil.EnsureLink(dir, abs); err != nil {
			return "", err
		}
		return dir, nil
	}
	token, err := s.Vault.Decrypt(repo.TokenEnc)
	if err != nil {
		return "", err
	}
	if err := gitutil.CloneOrPull(dir, repo.URL, token); err != nil {
		return "", err
	}
	if err := s.St.UpdateRepoLocalPath(repo.ID, dir); err != nil {
		return "", err
	}
	return dir, nil
}

// repoRoot resolves the local working-copy root by repoID — the single entry point for MCP tools (mcpserver.go)
// and the file APIs, sharing the same repoLocalPath rules as SenseRepo (single source of truth:
// local repos are linked into storageRoot()/repos/<id>; remote repos CloneOrPull there), so call sites
// cannot drift by assembling DataDir paths themselves.
func (s *Server) repoRoot(repoID int64) (string, error) {
	repo, err := s.St.GetRepo(repoID)
	if err != nil {
		return "", err
	}
	return s.repoLocalPath(repo)
}

// repoSenseSkip decides whether this perception round can skip the native rebuild (A2-2 HEAD increments):
// no rebuild needed when the remote HEAD matches the local record and a file index already exists; force never
// skips. The skip covers the native chain only — SenseRepo still runs the SCV step (engine-side freshness
// check, spec 0). Pure function, easy to unit-test.
func repoSenseSkip(force bool, head, lastHead string, indexedFiles int) bool {
	return !force && head != "" && head == lastHead && indexedFiles > 0
}

// SenseRepo perceives one repository: ensure local copy -> file index (content hashes) -> the four KB artifacts -> vector index -> structure graph -> HEAD record.
// The outer skip (HEAD unchanged + index present) short-circuits the native chain only — the SCV step still runs; the HEAD write-back follows
// native-chain completion (a skipped round needs none: LastHead already equals head) and sits after the SCV step (spec 0).
// SCV failures are partial success (spec 1.1): embedded in the returned stats, never a returned error; only native-chain failures fail the call.
// Progress bookends (spec 1.2): the call opens the repo's progress slot as running/cloning and closes it with the terminal state (done/skipped/failed,
// native errors included); the terminal state stays served by GET /repos/:id/scan/progress until this repo's next scan starts.
func (s *Server) SenseRepo(repoID int64, force bool, lang string) (map[string]any, error) {
	s.scanStart(repoID, force)
	stats, err := s.senseRepo(repoID, force, lang)
	s.scanFinish(repoID, stats, err)
	return stats, err
}

// senseRepo is the SenseRepo body. The native segment reports its coarse
// synthetic stages into the progress slot (cloning -> indexing -> docs);
// the SCV segment passes the engine's own stage names through
// runScvStructure's onEvent wiring (spec 1.2: no jobs/events.jsonl reads).
func (s *Server) senseRepo(repoID int64, force bool, lang string) (map[string]any, error) {
	repo, err := s.St.GetRepo(repoID)
	if err != nil {
		return nil, err
	}
	root, err := s.repoLocalPath(repo)
	if err != nil {
		return nil, err
	}
	if root == "" {
		return nil, errors.New("repo path is empty")
	}
	// repoLocalPath hands back the storage LINK (<root>/repos/<id>) for local repos, and
	// the WalkDir below does not follow a symlinked root: it lstats the link itself and
	// indexes one bogus "." file the size of the target path. Resolve the link to the real
	// tree before indexing (file reads via repoRoot follow the link naturally; the walk
	// does not — regression pinned by the code-browser/knowledge-base e2e specs).
	if resolved, rerr := filepath.EvalSymlinks(root); rerr == nil {
		root = resolved
	}
	head, _ := gitutil.HeadHash(root)
	s.scanSetHead(repoID, head)
	// Outer skip (A2-2): HEAD unchanged + an existing index skips the native
	// chain only — the SCV step below still runs, because the engine's inner
	// --skip-unchanged is the authoritative freshness check for the structure
	// graph. Short-circuiting the whole function here (the P0 shape) combined
	// with HEAD-write-back-on-scv-success to deadlock graph rebuilds (spec 0).
	files := []model.RepoFile{}
	skipped := false
	if existing, _ := s.St.ListRepoFiles(repoID); repoSenseSkip(force, head, repo.LastHead, len(existing)) {
		files, skipped = existing, true
	} else {
		// Native synthetic stages (spec 1.2): local copy resolved above
		// (cloning), now the walk-and-hash file index, then the docs.
		s.scanStage(repoID, "indexing")
		err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				base := d.Name()
				if base == ".git" || base == "node_modules" || base == "vendor" || base == "dist" || strings.HasPrefix(base, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if len(files) >= 5000 {
				return io.EOF
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			h := sha256.New()
			if info.Size() < 2<<20 {
				if b, err := os.ReadFile(path); err == nil {
					h.Write(b)
				} else {
					h.Write([]byte(rel))
				}
			} else {
				h.Write([]byte(rel))
			}
			files = append(files, model.RepoFile{
				RepoID: repoID, Path: filepath.ToSlash(rel), Size: info.Size(),
				ContentHash: fmt.Sprintf("%x", h.Sum(nil)[:8]),
			})
			return nil
		})
		if err != nil && err != io.EOF {
			return nil, err
		}
		if err := s.St.ReplaceRepoFiles(repoID, files); err != nil {
			return nil, err
		}
		s.scanStage(repoID, "docs")
		// Four KB artifacts + vector index.
		kb := sense.KBDocs(repo, files)
		for kind, content := range kb {
			if err := s.St.SaveKBDoc(repoID, kind, content); err != nil {
				return nil, err
			}
			s.St.IndexEntity(store.ChunkSource{EntityType: "kb", EntityID: int64(fnvHash(repoID, kind)),
				Title: fmt.Sprintf("KB %s: %s", kind, repo.Name), Text: content})
		}
		var sb strings.Builder
		for i, f := range files {
			if i >= 200 {
				break
			}
			sb.WriteString(f.Path + "\n")
		}
		s.St.IndexEntity(store.ChunkSource{EntityType: "repo", EntityID: repoID,
			Title: "代码库 " + repo.Name,
			Text:  repo.Name + "\n" + repo.Description + "\n文件索引：\n" + sb.String()})
	}
	// SCV structure graph (engine v0.14.0, structure-only): built via the external
	// scv binary when engine + runtime are in place; an absent engine degrades
	// silently — the zero-configuration default, the native chain above already
	// produced the file index and four-piece set. A failed run is partial
	// success (spec 1.1): the {code, message} error rides inside the stats
	// map, SenseRepo never fails on the SCV step and the scan stays a 200.
	scvStats := s.runScvStructure(repoID, root, force, lang)
	// HEAD is recorded once the native chain has succeeded, regardless of
	// the SCV outcome (spec 0): gating the write-back on graph success made
	// every round a full native re-run after one SCV failure. The write
	// still sits after the SCV step, keeping the observable order
	// native persist -> scv -> HEAD record -> return.
	if head != "" && !skipped {
		_ = s.St.UpdateRepoHead(repoID, head)
	}
	return map[string]any{"files": len(files), "head": head, "incremental": repo.LastHead != "", "skipped": skipped, "scv": scvStats}, nil
}

// runScvStructure is the SCV step of SenseRepo: it execs `scv run` over the
// repo working copy (project r<repoID>, --skip-unchanged as the inner layer
// of the two-layer skip; force mirrors into --force) and returns a stats map.
// A failed run is partial success (spec 1.1), never a returned error: the map
// carries state "failed", the serializable {code, message} of scvErrorDetail
// (the SCV_ code of the failure), and whether a graph from an earlier round
// still exists on disk; an absent engine returns {"available": false}.
// The onEvent wiring feeds the progress slot (spec 1.2): engine stage_started
// events pass the stage name through (Stage + Stages), degraded events append
// their reason, and every event's job id lands in JobID — live progress for
// a poller while the subprocess streams.
//
// scvEmbedRunner is the narrow seam of the in-process agent-mode SCV
// path (spec 2026-11-15 ADR-1): *scvembed.Runner satisfies it; tests
// inject fakes to pin the path selection without an engine runtime.
type scvEmbedRunner interface {
	Active() bool
	Run(ctx context.Context, source, project string, force bool, lang string, onEvent func(scvrun.Event)) (*scvembed.Result, error)
}

// scanLang resolves the doc-asset language for the agent-mode SCV step
// from the request's Accept-Language: AcceptsLanguages prefix-matches
// (en-US -> en, zh-CN -> zh) and returns "" on no match, where the
// engine's zh default applies — the same zh-first posture as Sentia's
// i18n. (c.Accepts is NOT usable here: it falls back to the first
// provided option for every header, language or not.)
func scanLang(c *fiber.Ctx) string {
	if matched := c.AcceptsLanguages("zh", "en"); matched != "" {
		return matched
	}
	return "zh"
}

// runScvStructure is the SCV path selector of SenseRepo (spec 2026-11-15
// ADR-1): agent-mode in-process first (structure + four AI documents via
// the injected host agent — model configured and runtime present), then
// the subprocess structure-only path, then engine-absent. Exactly one SCV
// path runs per scan; mutual exclusion across the two paths is the
// engine's shared per-analysis-dir flock.
func (s *Server) runScvStructure(repoID int64, root string, force bool, lang string) map[string]any {
	if s.scvEmbed != nil && s.scvEmbed.Active() {
		return s.runScvAgent(repoID, root, force, lang)
	}
	r := s.scv
	if !r.Available() {
		return map[string]any{"available": false}
	}
	res, err := r.Run(context.Background(), root, fmt.Sprintf("r%d", repoID), force, func(ev scvrun.Event) {
		switch ev.Type {
		case "stage_started":
			s.scanStage(repoID, ev.Stage)
			s.scanJob(repoID, ev.ID)
		case "degraded":
			if reason, _ := ev.Detail["reason"].(string); reason != "" {
				s.scanDegraded(repoID, reason)
			}
		}
	})
	if err != nil {
		return map[string]any{
			"available": true, "state": "failed",
			"graph": codeprofile.Exists(r.Home, repoID),
			"error": scvErrorDetail(err),
		}
	}
	vg := codeprofile.Path(r.Home, repoID)
	stats := map[string]any{
		"available": true, "job": res.JobID, "state": res.State,
		"skipped": res.Skipped, "stages": res.Stages, "analysis_dir": res.AnalysisDir,
		"graph": codeprofile.Exists(r.Home, repoID), "graph_path": vg,
	}
	if res.Skipped {
		stats["skip_reason"] = res.SkippedReason
	}
	if len(res.Degraded) > 0 {
		stats["degraded"] = res.Degraded
	}
	return stats
}

// runScvAgent is the agent-mode branch of runScvStructure: one in-process
// engine run producing the structure graph AND the four AI documents via
// the injected host agent. The stats contract mirrors the subprocess
// branch (partial success, scvErrorDetail on failure, graph keys from the
// shared home) plus the agent-only keys: engine ("agent"), docs (the
// generated document paths), and lang. The progress wiring is identical —
// the engine's event vocabulary is the same over both paths.
func (s *Server) runScvAgent(repoID int64, root string, force bool, lang string) map[string]any {
	if lang == "" {
		lang = "zh"
	}
	home := s.scvHome()
	res, err := s.scvEmbed.Run(context.Background(), root, fmt.Sprintf("r%d", repoID), force, lang, func(ev scvrun.Event) {
		switch ev.Type {
		case "stage_started":
			s.scanStage(repoID, ev.Stage)
			s.scanJob(repoID, ev.ID)
		case "degraded":
			if reason, _ := ev.Detail["reason"].(string); reason != "" {
				s.scanDegraded(repoID, reason)
			}
		}
	})
	if err != nil {
		return map[string]any{
			"available": true, "engine": "agent", "state": "failed", "lang": lang,
			"graph": codeprofile.Exists(home, repoID),
			"error": scvErrorDetail(err),
		}
	}
	stats := map[string]any{
		"available": true, "engine": "agent", "job": res.JobID, "state": res.State,
		"skipped": res.Skipped, "stages": res.Stages, "analysis_dir": res.AnalysisDir,
		"graph": codeprofile.Exists(home, repoID), "graph_path": codeprofile.Path(home, repoID),
		"lang": lang,
	}
	if len(res.Docs) > 0 {
		stats["docs"] = res.Docs
	}
	if res.Skipped {
		stats["skip_reason"] = res.SkippedReason
	}
	if len(res.Degraded) > 0 {
		stats["degraded"] = res.Degraded
	}
	return stats
}

// scvErrorMsgCap bounds the flattened message of scvErrorDetail (runes).
const scvErrorMsgCap = 300

// scvErrorDetail renders a scvrun failure as the serializable {code, message}
// structure of the partial-success scan result (spec 1.1). The code comes
// from the errcode sentinel table — scvrun errors wrap registered sentinels
// of the SCV_ family, except the double-NAME_EXISTS retry path whose
// ErrNameExists wrap is deliberately unregistered (scvrun.Run folds the
// second failure itself), so the SCV_RUN_FAILED fallback guards a present
// gap, not merely future ones (the API must never ship an empty code).
// The message is err.Error() flattened onto one line (the engine's stderr
// tail carries multi-line repair hints) and capped at scvErrorMsgCap runes
// so diagnostic noise cannot bloat the JSON body.
func scvErrorDetail(err error) map[string]any {
	code := errcode.CodeOf(err)
	if code == "" {
		code = errcode.SCV_RUN_FAILED
	}
	return map[string]any{"code": string(code), "message": flattenErrMessage(err.Error())}
}

// flattenErrMessage collapses a message onto one line (multi-line stderr
// tails, repair hints) and caps it at scvErrorMsgCap runes so diagnostic
// noise cannot bloat a JSON body. Shared by the partial-success scv error
// and the progress endpoint's error rendering.
func flattenErrMessage(msg string) string {
	msg = strings.Join(strings.Fields(msg), " ")
	if r := []rune(msg); len(r) > scvErrorMsgCap {
		return string(r[:scvErrorMsgCap])
	}
	return msg
}

// scanErr is the serializable {code, message} pair of a failed scan step,
// served as the progress endpoint's error field (spec 1.2). The code is
// never empty: SCV_ codes for engine failures (mirroring the partial-
// success scv.error), an errcode code for native-chain failures.
type scanErr struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// scanProgress is the per-repo scan state served by GET
// /repos/:id/scan/progress (spec 1.2). State vocabulary: running | done |
// failed | skipped (idle is synthesized by the handler, never stored).
// Stage/Stages mix the native synthetic stages (cloning/indexing/docs)
// with the engine's own stage names passed through from the scv event
// stream. Guarded by Server.scanMu; handlers serve copies, never pointers
// into the map.
type scanProgress struct {
	State     string    `json:"state"`
	Stage     string    `json:"stage,omitempty"`
	Stages    []string  `json:"stages,omitempty"`
	StartedAt time.Time `json:"started_at,omitempty"`
	Force     bool      `json:"force,omitempty"`
	Head      string    `json:"head,omitempty"`
	JobID     string    `json:"job_id,omitempty"`
	Degraded  []string  `json:"degraded,omitempty"`
	Err       *scanErr  `json:"error,omitempty"`
}

// scanProgressOf returns a race-free copy of the repo's progress entry,
// or nil when no scan of that repo has run since process start.
func (s *Server) scanProgressOf(repoID int64) *scanProgress {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	p := s.scanProg[repoID]
	if p == nil {
		return nil
	}
	cp := *p
	cp.Stages = append([]string(nil), p.Stages...)
	cp.Degraded = append([]string(nil), p.Degraded...)
	return &cp
}

// scanStart opens the repo's progress slot for a new scan (spec 1.2): it
// both resets any prior terminal state — terminal states persist only
// until the next scan of that repo starts — and marks running at the
// first synthetic stage, cloning (local copy resolution).
func (s *Server) scanStart(repoID int64, force bool) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if s.scanProg == nil {
		s.scanProg = map[int64]*scanProgress{}
	}
	s.scanProg[repoID] = &scanProgress{
		State: "running", Stage: "cloning", Stages: []string{"cloning"},
		StartedAt: time.Now(), Force: force,
	}
}

// scanStage advances the running scan's stage (Stage set, Stages appended —
// started stages, so the frontend's i/n pills mark reached stages).
func (s *Server) scanStage(repoID int64, stage string) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if p := s.scanProg[repoID]; p != nil {
		p.Stage = stage
		p.Stages = append(p.Stages, stage)
	}
}

// scanDegraded appends an engine degraded reason to the running scan.
func (s *Server) scanDegraded(repoID int64, reason string) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if p := s.scanProg[repoID]; p != nil {
		p.Degraded = append(p.Degraded, reason)
	}
}

// scanJob records the engine job id on the running scan.
func (s *Server) scanJob(repoID int64, job string) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if p := s.scanProg[repoID]; p != nil && job != "" {
		p.JobID = job
	}
}

// scanSetHead records the working-copy HEAD on the running scan.
func (s *Server) scanSetHead(repoID int64, head string) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if p := s.scanProg[repoID]; p != nil {
		p.Head = head
	}
}

// scanFinish closes the progress slot with the terminal state derived from
// the SenseRepo outcome, mirroring how the POST /scan response composes
// (spec 1.1/1.2): a native error -> failed with the errcode of the error
// (INTERNAL_ERROR fallback — the code must never be empty); otherwise
// done/skipped (skipped when either the outer native skip or the engine's
// own skip hit, the spec's skipped-family union) with a partial-success
// scv error attached when the engine step failed, and the engine job id.
// Terminal states are deliberately kept — they represent the most recent
// completed scan until the next one starts.
func (s *Server) scanFinish(repoID int64, stats map[string]any, err error) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if s.scanProg == nil {
		s.scanProg = map[int64]*scanProgress{}
	}
	p := s.scanProg[repoID]
	if p == nil {
		p = &scanProgress{StartedAt: time.Now()}
		s.scanProg[repoID] = p
	}
	p.Stage = ""
	if err != nil {
		p.State = "failed"
		code := errcode.CodeOf(err)
		if code == "" {
			code = errcode.INTERNAL_ERROR
		}
		p.Err = &scanErr{Code: string(code), Message: flattenErrMessage(err.Error())}
		return
	}
	p.State = "done"
	if skipped, _ := stats["skipped"].(bool); skipped {
		p.State = "skipped"
	}
	if scv, _ := stats["scv"].(map[string]any); scv != nil {
		if job, _ := scv["job"].(string); job != "" {
			p.JobID = job
		}
		if sk, _ := scv["skipped"].(bool); sk {
			p.State = "skipped"
		}
		if esc, _ := scv["error"].(map[string]any); esc != nil {
			e := &scanErr{}
			e.Code, _ = esc["code"].(string)
			e.Message, _ = esc["message"].(string)
			if e.Code != "" {
				p.Err = e
			}
		}
	}
}

// handleScanProgress serves GET /repos/:id/scan/progress (spec 1.2): the
// pollable state of the synchronous POST /repos/:id/scan. Precedence: a
// live in-memory entry (running or the retained last terminal state); an
// orphan engine run detected by probing the per-analysis-dir flock
// (scvrun.LockHeld — a Sentia restart with the scv subprocess alive);
// otherwise idle. Authorization rides the api-group feature:read GET gate,
// same as /repos/:id/kb. Always 200 — a 404 would trip the frontend
// errcode interceptor, and "no task" is a normal answer, not an error.
func (s *Server) handleScanProgress(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if p := s.scanProgressOf(id); p != nil {
		return c.JSON(struct {
			RepoID int64 `json:"repo_id"`
			*scanProgress
		}{RepoID: id, scanProgress: p})
	}
	if s.scv.Available() && s.scv.LockHeld(fmt.Sprintf("r%d", id)) {
		return c.JSON(fiber.Map{"repo_id": id, "state": "running", "source": "engine"})
	}
	return c.JSON(fiber.Map{"repo_id": id, "state": "idle"})
}

// handleRepoStructure serves GET /repos/:id/structure (scan-frontend spec
// 1.4/D-3): the full node/edge dump of the engine-built structure graph.
// Read side only — authorization rides the api-group feature:read GET
// gate, same as /repos/:id/kb. Error contract: no snapshot -> the bound
// SCV_GRAPH_NOT_FOUND sentinel (404); present but unloadable (engine
// version skew) -> SCV_GRAPH_UNREADABLE (502 — conflating it with 404
// would steer users to "just scan" when a rescan is the actual remedy).
// ?label= is v1's only parameter and filters the edge list by label; the
// summary keeps the whole-graph counts, and stale follows the same rule
// as the D-2 derivation so list badge and drill-down always agree.
func (s *Server) handleRepoStructure(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	home, _ := s.scvStructureHome()
	dump, err := codeprofile.Dump(home, id)
	if err != nil {
		if errors.Is(err, codeprofile.ErrNotBuilt) {
			return errcode.Fail(c, errcode.SCV_GRAPH_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.SCV_GRAPH_UNREADABLE, err)
	}
	edges := dump.Edges
	if label := c.Query("label"); label != "" {
		edges = edges[:0:0]
		for _, e := range dump.Edges {
			if e.Label == label {
				edges = append(edges, e)
			}
		}
	}
	repo, err := s.St.GetRepo(id)
	head := ""
	if err == nil && repo != nil {
		head = repo.LastHead
	}
	// One sidecar read feeds both fields. Stale inlines Status's rule
	// (head != "" && commit != head) because Dump succeeding above already
	// proves the snapshot exists — the Exists check inside Status is
	// implied here — so calling it would only re-read the same metadata.
	analyzed := codeprofile.AnalyzedCommit(home, id)
	return c.JSON(struct {
		Summary        codeprofile.Summary    `json:"summary"`
		Stale          bool                   `json:"stale"`
		Head           string                 `json:"head"`
		AnalyzedCommit string                 `json:"analyzed_commit"`
		Nodes          []codeprofile.DumpNode `json:"nodes"`
		Edges          []codeprofile.DumpEdge `json:"edges"`
	}{
		Summary:        codeprofile.Summary{Nodes: len(dump.Nodes), Edges: len(dump.Edges)},
		Stale:          head != "" && analyzed != head,
		Head:           head,
		AnalyzedCommit: analyzed,
		Nodes:          dump.Nodes,
		Edges:          edges,
	})
}

// LogScvStepFailure logs the SCV error structure embedded in a SenseRepo
// stats map (partial success, spec 1.1) for background callers that would
// otherwise be silent until the D-2 status surface lands: the agent
// pipeline, registration auto-perception and the periodic sense loop all
// consume only head + the file snapshot, so a failed structure-graph build
// is worth exactly one log line. No-op when the step succeeded or the
// engine is unavailable. Exported for cmd/sentia's loop; scope prefixes
// the message ("agent", "register", "sense").
func LogScvStepFailure(scope string, repoID int64, stats map[string]any) {
	scv, _ := stats["scv"].(map[string]any)
	if scv == nil {
		return
	}
	esc, _ := scv["error"].(map[string]any)
	if esc == nil {
		return
	}
	logx.L().Error(fmt.Sprintf("%s: scv structure failed for repo %d: %v", scope, repoID, esc))
}

func fnvHash(a int64, b string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(fmt.Sprintf("%d:%s", a, b)))
	return int64(h.Sum64() % (1 << 62))
}

// handleScanRepo perceives a repository (A2 + M1: after registration, produces the file index and KB; incremental updates on HEAD changes).
func (s *Server) handleScanRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	var body struct {
		Force bool `json:"force"`
	}
	_ = c.BodyParser(&body)
	result, err := s.SenseRepo(id, body.Force, scanLang(c))
	if err != nil {
		// Only native-chain errors reach here — SCV step failures are
		// partial success inside result.scv (spec 1.1), so no SCV_ code
		// ever exits this handler and a completed native chain stays a 200.
		// Store sentinels still decode through their own codes; the untyped
		// remainder (clone failures) keeps the upstream mapping.
		if errcode.CodeOf(err) != "" {
			return errcode.Respond(c, err)
		}
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.scan", "repo", id, fmt.Sprintf("%v", result))
	s.touchGraph()
	return c.JSON(result)
}

// parsePerceptionKinds validates and dedupes the kinds payload shared by the single-repo and
// batch perception dispatch endpoints (design-auto-perception spec §4.2): a non-empty subset of
// enum/database/redis_key. The empty list and unknown values are error material; callers map
// both onto 400 VALIDATION_INVALID_PARAM.
func parsePerceptionKinds(raw []string) ([]string, error) {
	seen := make(map[string]bool, len(raw))
	kinds := make([]string, 0, len(raw))
	for _, k := range raw {
		switch k {
		case string(store.DesignKindEnum), string(store.DesignKindDatabase), string(store.DesignKindRedisKey):
		default:
			return nil, fmt.Errorf("unknown perception kind: %s", k)
		}
		if !seen[k] {
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		return nil, errors.New("kinds must not be empty")
	}
	return kinds, nil
}

// handlePerceiveRepo enqueues one AI perception run (Task 8): kinds must be non-empty and a deduped
// subset of enum/database/redis_key; a queued/running task on the same repo -> 409;
// success returns 202 {task_id}. Tasks are executed by the perception consumer wired up in Task 9.
func (s *Server) handlePerceiveRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	var body struct {
		Kinds []string `json:"kinds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_BODY, err)
	}
	kinds, err := parsePerceptionKinds(body.Kinds)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err)
	}
	taskID, err := s.St.EnqueuePerception(id, kinds)
	if err != nil {
		// Attach PERCEPTION_RUNNING (cause preserved); branch deletion awaits the P1 full migration.
		if errors.Is(err, store.ErrPerceptionRunning) {
			return errcode.FailWrap(c, err, errcode.PERCEPTION_RUNNING)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.perceive", "repo", id, fmt.Sprintf("task=%d kinds=%v", taskID, kinds))
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"task_id": taskID})
}

// batchSkipForbidden is the server-layer skip reason for repos the caller may not write (the
// per-repo entity:write + project-overlay precheck). The store's re-entry guard emits "running".
const batchSkipForbidden = "forbidden"

// handlePerceiveBatch dispatches a multi-repo AI perception batch (spec §4.2, Task 12).
// repo_ids XOR all selects the member set (all=true narrows by project_id; 0/absent = every
// instance repo; a negative project_id is a 400). Each repo passes the SAME entity:write +
// project-overlay gate as
// handlePerceiveRepo, but a denial becomes skipped[{reason:"forbidden"}] instead of a 403 so a
// mixed batch still dispatches (partial acceptance is the normal shape). batch_id > 0 appends
// the retry into that existing batch. Nothing accepted -> 400 PERCEPTION_BATCH_EMPTY (a fresh
// batch mints no id); an append-retry into a batch no task carries -> 404
// PERCEPTION_BATCH_NOT_FOUND. No disk precheck: a repo whose clone is still materializing
// queues normally — clone-on-demand belongs to the consumer (D6, Review Focus 5).
func (s *Server) handlePerceiveBatch(c *fiber.Ctx) error {
	var body struct {
		RepoIDs   []int64  `json:"repo_ids"`
		All       bool     `json:"all"`
		ProjectID int64    `json:"project_id"`
		Kinds     []string `json:"kinds"`
		BatchID   int64    `json:"batch_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if (len(body.RepoIDs) > 0) == body.All {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"exactly one of repo_ids or all=true must be set")
	}
	kinds, err := parsePerceptionKinds(body.Kinds)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err)
	}
	if body.BatchID < 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "batch_id must be a positive integer")
	}
	if body.ProjectID < 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id must be a positive integer")
	}
	// Member set + per-member project ids: all=true reuses the ListRepos rows (ProjectID rides
	// along, no per-id lookups); repo_ids resolves all projects in ONE WHERE id IN query. A
	// repo row deleted mid-flight reads as project 0 — the same miss semantics projectOfRepo
	// had (T12 review: no per-repo GetRepo fan-out).
	type member struct {
		repo    int64
		project int64
	}
	members := []member{}
	if body.All {
		repos, err := s.St.ListRepos(body.ProjectID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		for _, r := range repos {
			members = append(members, member{repo: r.ID, project: r.ProjectID})
		}
	} else {
		projects := s.St.ProjectsOfRepos(body.RepoIDs)
		for _, id := range body.RepoIDs {
			members = append(members, member{repo: id, project: projects[id]})
		}
	}
	// Permission precheck mirroring handlePerceiveRepo's gate, without the per-denial
	// rbac.denied audit rows a hard 403 would write — a large batch of foreign repos reports
	// one perception.batch audit entry instead. One hoisted global decision first: a globally
	// entity:write caller passes every member with zero further queries (AllowedWithProject
	// would otherwise re-run the group/matrix lookups per repo). Otherwise the overlay runs
	// once per DISTINCT project (memoized) — the decision depends only on (user, action,
	// project). Non-writers get the forbidden skip; a deleted repo under a global writer
	// enqueues a task the consumer fails on the missing repo (tolerated and retryable on the
	// read side, same family as Review Focus 5).
	u := userOf(c)
	skipped := []store.SkipReason{}
	allowed := make([]int64, 0, len(members))
	if s.St.Allowed(u, "entity:write") {
		for _, m := range members {
			allowed = append(allowed, m.repo)
		}
	} else {
		overlayOK := map[int64]bool{}
		for _, m := range members {
			ok, decided := overlayOK[m.project]
			if !decided {
				ok = s.St.AllowedWithProject(u, "entity:write", m.project)
				overlayOK[m.project] = ok
			}
			if !ok {
				skipped = append(skipped, store.SkipReason{RepoID: m.repo, Reason: batchSkipForbidden})
				continue
			}
			allowed = append(allowed, m.repo)
		}
	}
	if len(allowed) == 0 {
		return errcode.Fail(c, errcode.PERCEPTION_BATCH_EMPTY)
	}
	newBatchID, accepted, runningSkipped, err := s.St.EnqueuePerceptionBatch(allowed, kinds, body.BatchID)
	if err != nil {
		// Append-retry into a batch id no task carries (stale UI id): ErrNotFound by construction.
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.PERCEPTION_BATCH_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	skipped = append(skipped, runningSkipped...)
	if len(accepted) == 0 {
		// Every member hit the queued/running guard; a fresh batch accepted nothing, so no
		// batch id exists to poll.
		return errcode.Fail(c, errcode.PERCEPTION_BATCH_EMPTY)
	}
	s.St.Audit(u.ID, u.Name, "perception.batch", "perception_batch", newBatchID,
		fmt.Sprintf("batch=%d accepted=%d skipped=%d kinds=%v", newBatchID, len(accepted), len(skipped), kinds))
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"batch_id": newBatchID,
		"accepted": accepted,
		"skipped":  skipped,
	})
}

// perceptionRepoViewDTO serializes store.PerceptionRepoView for the wire with the T11-review
// contract: zero StartedAt/FinishedAt are omitted entirely (a queued member has neither) and
// Error renders as null until a member has actually failed.
type perceptionRepoViewDTO struct {
	RepoID     int64              `json:"repo_id"`
	Name       string             `json:"name"`
	Status     string             `json:"status"`
	TaskID     int64              `json:"task_id"`
	Drafts     map[string]int     `json:"drafts"`
	DraftIDs   map[string][]int64 `json:"draft_ids"`
	StartedAt  *time.Time         `json:"started_at,omitempty"`
	FinishedAt *time.Time         `json:"finished_at,omitempty"`
	Error      *string            `json:"error"`
}

// perceptionBatchViewDTO is the batch aggregate the design pages poll. Note: an in-flight retry
// legitimately flips state partial_failed -> running (latest-task basis) — intended, not a bug.
type perceptionBatchViewDTO struct {
	State   string                  `json:"state"`
	Total   int                     `json:"total"`
	ByState map[string]int          `json:"by_state"`
	Repos   []perceptionRepoViewDTO `json:"repos"`
}

// handlePerceptionBatchView serves GET /api/perception/batch/:id (login + the group read-side
// gate, like every other GET): the BatchView aggregate for UI polling. The id is validated
// positive explicitly (400 VALIDATION_INVALID_PARAM) before hitting the store — BatchView's
// ErrNotFound covers <= 0 by construction, but the caller deserves the validation code, not a
// 404 — and a genuinely missing batch maps to 404 PERCEPTION_BATCH_NOT_FOUND.
func (s *Server) handlePerceptionBatchView(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil || id <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "batch id must be a positive integer")
	}
	view, err := s.St.BatchView(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.PERCEPTION_BATCH_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(toPerceptionBatchDTO(view))
}

// toPerceptionBatchDTO maps the store view onto the wire DTO: zero times -> nil -> omitted;
// empty error -> nil -> null. Draft maps pass through (always non-nil objects from BatchView).
func toPerceptionBatchDTO(v *store.PerceptionBatchView) perceptionBatchViewDTO {
	out := perceptionBatchViewDTO{
		State:   v.State,
		Total:   v.Total,
		ByState: v.ByState,
		Repos:   make([]perceptionRepoViewDTO, 0, len(v.Repos)),
	}
	for _, r := range v.Repos {
		dto := perceptionRepoViewDTO{
			RepoID:   r.RepoID,
			Name:     r.Name,
			Status:   r.Status,
			TaskID:   r.TaskID,
			Drafts:   r.Drafts,
			DraftIDs: r.DraftIDs,
		}
		if !r.StartedAt.IsZero() {
			started := r.StartedAt
			dto.StartedAt = &started
		}
		if !r.FinishedAt.IsZero() {
			finished := r.FinishedAt
			dto.FinishedAt = &finished
		}
		if r.Error != "" {
			errText := r.Error
			dto.Error = &errText
		}
		out.Repos = append(out.Repos, dto)
	}
	return out
}

// handleLatestPerception read side (Task 9 routes / Task 10 UI polling): the most recent
// perception task of a repo; 404 when none exists.
func (s *Server) handleLatestPerception(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	task, err := s.St.LatestPerception(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PERCEPTION_NOT_FOUND)
	}
	return c.JSON(task)
}

func (s *Server) handleRepoFiles(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListRepoFiles(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleRepoFile reads a single file's content (UI file viewer): ?path= is a repo-relative path,
// full-file mode (zero LineWindow; 1MB-10MB files are truncated to the first 1MB with truncated set). Shares
// repoRoot + sense.ReadRepoFile with the MCP tool sentia_repo_read_file. Error mapping:
// traversal/missing repo -> 404, binary -> 415, over 10MB -> 413, missing path -> 400.
func (s *Server) handleRepoFile(c *fiber.Ctx) error {
	relPath := c.Query("path")
	if relPath == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "path")
	}
	id, _ := idParam(c, "id")
	root, err := s.repoRoot(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	fc, err := sense.ReadRepoFile(root, relPath, sense.LineWindow{})
	if err != nil {
		switch {
		case errors.Is(err, sense.ErrTraversal):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_PATH_TRAVERSAL)
		case errors.Is(err, sense.ErrBinary):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_BINARY)
		case errors.Is(err, sense.ErrTooLarge):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_TOO_LARGE)
		case os.IsNotExist(err):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_NOT_FOUND)
		default:
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	return c.JSON(fc)
}

func (s *Server) handleKBDocs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListKBDocs(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleKBAggregate serves GET /kb (sidebar IA spec §5): repo-grouped KB docs for the
// /knowledge-base page. ?project_id= narrows with /repos-list semantics (scopeProjectList:
// sysadmins keep 0=all, regular users narrow to their member projects, non-members get an
// empty list). Read side: the uniform feature:read GET gate of the /api group covers
// authorization, same as /repos/:id/kb.
func (s *Server) handleKBAggregate(c *fiber.Ctx) error {
	raw := c.Query("project_id")
	var q int64
	if raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id")
		}
		q = v
	}
	ids, all := s.scopeProjectList(c, q)
	list, err := s.St.ListKBAggregate(ids, all, q)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleGenKB re-runs the perception pipeline over the repo and returns the refreshed four-piece docs.
// Guard is kb:write (+ project overlay, kb-management spec §5.4): development previously reached this
// via entity:write=true — the switch is the intentional narrowing (regeneration triggers the costly
// perception pipeline; KB content is maintained by project management). projectOfRepo yields 0 for a
// repo attached to no project; AllowedWithProject then skips the overlay and decides by the global
// matrix alone — the intended semantics (an unattached repo is a global resource and owner/maintainer
// overlays are project-scoped, so there is nothing to widen), no fallback needed.
func (s *Server) handleGenKB(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "kb:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	result, err := s.SenseRepo(id, true, scanLang(c))
	if err != nil {
		// Same passthrough rule as handleScanRepo: only native-chain errors
		// reach here (SCV failures ride inside result.scv as partial
		// success); store sentinels keep their code, untyped stays upstream.
		if errcode.CodeOf(err) != "" {
			return errcode.Respond(c, err)
		}
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.sense", "repo", id, fmt.Sprintf("%v", result))
	list, _ := s.St.ListKBDocs(id)
	return c.JSON(list)
}

// handlePutKBDoc is the KB management upsert (kb-management spec §6.2): edit an existing doc or
// manually create a missing kind. FILE_INDEX is rejected (product ruling D-KB1: it is a machine
// artifact of the perception pipeline — manual edits would only be overwritten by the next
// regeneration, regenerate or delete instead); blank content is rejected. Same kb:write + project
// overlay guard and projectOfRepo(0)=global-matrix-only semantics as handleGenKB above.
func (s *Server) handlePutKBDoc(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "kb:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	kind := c.Params("kind")
	switch kind {
	case "README", "SUMMARY", "ARCHITECTURE":
	case "FILE_INDEX":
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind FILE_INDEX is machine-generated (regenerate instead)")
	default:
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind must be one of README/SUMMARY/ARCHITECTURE/FILE_INDEX")
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(body.Content) == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "content must not be empty")
	}
	if err := s.St.SaveKBDoc(id, kind, body.Content); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.kb.update", "repo", id, "kind="+kind)
	doc, err := s.St.GetKBDoc(id, kind)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(doc)
}

// handleDeleteKBDoc removes one of the four-piece docs (every kind deletable, FILE_INDEX included —
// D-KB1 bans manual editing, not deletion). Missing repo maps to REPO_NOT_FOUND, missing doc to
// KB_NOT_FOUND; the response envelope follows the project's {"ok":true} delete convention.
func (s *Server) handleDeleteKBDoc(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "kb:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	kind := c.Params("kind")
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	if _, err := s.St.GetKBDoc(id, kind); err != nil {
		return errcode.FailWrap(c, err, errcode.KB_NOT_FOUND)
	}
	if err := s.St.DeleteKBDoc(id, kind); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.kb.delete", "repo", id, "kind="+kind)
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A4 Databases ----------

func (s *Server) handleDatabases(c *fiber.Ctx) error {
	list, err := s.St.ListDatabases()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateDatabase(c *fiber.Ctx) error {
	// Materials domain (sidebar IA spec §3/D4): datasource CRUD was entity:write (+ project-overlay fallback for
	// repo-attached datasources) — now material:write, one global decision (admin + project_admin). The overlay
	// fallback is gone with the action: owner/maintainer overlays carry no material:write rows (spec D4 narrowing).
	u, err := s.require(c, "material:write")
	if err != nil {
		return err
	}
	var body struct {
		model.Database
		DSN string `json:"dsn"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(body.Name) == "" {
		return bodyErr(c, errors.New("database name must not be empty"))
	}
	if body.RepoID == 0 {
		return bodyErr(c, errors.New("must select an owning repo"))
	}
	dsnEnc, err := s.Vault.Encrypt(body.DSN)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.CreateDatabase(&body.Database, dsnEnc); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "database.create", "database", body.Database.ID, body.Name)
	s.touchGraph()
	// D4: databases are sensitive materials; search is limited to ops/arch/admin.
	s.St.IndexEntity(store.ChunkSource{
		EntityType: "database", EntityID: body.Database.ID,
		Title:        "数据库 " + body.Name,
		Text:         fmt.Sprintf("数据库 %s（%s），所属代码库 ID %d", body.Name, body.Database.DBType, body.RepoID),
		AllowedRoles: []string{"operations", "architect", "admin"},
	})
	return c.JSON(body.Database)
}

func (s *Server) handleDeleteDatabase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.require(c, "material:write") // materials domain (spec §3/D4): was entity:write via project overlay
	if err != nil {
		return err
	}
	if err := s.St.DeleteDatabase(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "database.delete", "database", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSnapshot(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfDatabase(id))
	if err != nil {
		return err
	}
	dbType, err := s.St.DatabaseType(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.SNAPSHOT_NOT_FOUND)
	}
	dsnEnc, err := s.St.DatabaseDSNEnc(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.SNAPSHOT_NOT_FOUND)
	}
	dsn, err := s.Vault.Decrypt(dsnEnc)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	snap, err := ddl.SnapshotDB(dbType, dsn)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	ver, diffJSON, err := s.St.SaveSnapshot(id, snap)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "database.snapshot", "database", id, fmt.Sprintf("version=%d", ver))
	return c.JSON(fiber.Map{"version": ver, "diff": json.RawMessage(diffJSON)})
}

func (s *Server) handleSnapshots(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListSnapshots(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleDiffs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListDiffs(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleRedisKeys(c *fiber.Ctx) error {
	repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
	list, err := s.St.ListRedisKeys(repoID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateRedisKey(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var k model.RedisKeyDesign
	if err := c.BodyParser(&k); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.CreateRedisKey(&k); err != nil {
		return bodyErr(c, err)
	}
	s.indexRedisKey(&k)
	s.St.Audit(u.ID, u.Name, "rediskey.create", "redis_key", k.ID, k.KeyPattern)
	s.touchGraph()
	return c.JSON(k)
}

// indexRedisKey (re)writes the vector-index entry of a redis key design (delete-then-insert semantics
// live in IndexEntity). Shared by the legacy create and the Task-10 PUT so the index text format has
// exactly one source.
func (s *Server) indexRedisKey(k *model.RedisKeyDesign) {
	s.St.IndexEntity(store.ChunkSource{EntityType: "redis_key", EntityID: k.ID,
		Title: "Redis key " + k.KeyPattern,
		Text:  fmt.Sprintf("key=%s ttl=%s value=%s 序列化=%s 场景=%s feature_id=%d", k.KeyPattern, k.TTL, k.ValueStruct, k.Serialization, k.Scenario, k.FeatureID)})
}

// handleUpdateRedisKey full-replaces a redis key design's content fields (legacy-family PUT, spec
// D5 §4.4): same body as POST create, isomorphic to handleUpdateDesign — entity:write + project
// overlay judged against the current repo's project, repo ownership and the natural key
// (repo_id, key_pattern) immutable, status/source untouched (status transitions go through
// confirm/reject; a confirmed row stays editable, same as the generic designs). The vector index is
// re-synced to the persisted content after the update.
func (s *Server) handleUpdateRedisKey(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	cur := s.getDesignOr404(c, store.DesignKindRedisKey, id)
	if cur == nil {
		return nil
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
	if err != nil {
		return err
	}
	var k model.RedisKeyDesign
	if err := c.BodyParser(&k); err != nil {
		return bodyErr(c, err)
	}
	// Repo ownership must not change via PUT (same guard as handleUpdateDesign): authorization is
	// judged against the current repo's project, and a swap would land writes in an unauthorized project.
	if _, curRepoID := redisKeyRowRef(cur); k.RepoID != curRepoID {
		return bodyErr(c, errors.New("changing the owning repo is not allowed"))
	}
	k.ID = id
	if err := s.St.UpdateDesign(store.DesignKindRedisKey, &k); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	// Index sync off the persisted row: the update keeps the natural key, so the title/key segment
	// comes from the current row and the content fields from the submitted body.
	curKey, _ := redisKeyRowRef(cur)
	k.KeyPattern = curKey
	s.indexRedisKey(&k)
	s.St.Audit(u.ID, u.Name, "design.update", "redis_key", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleConfirmRedisKey finalizes a redis key draft (same shape as handleConfirmDesign, redis kind):
// status draft -> confirmed and the DEFINES(repo->redis_key) edge lands via the rebuild. Confirming
// an already-confirmed row rewrites the same status — an idempotent success, not an error.
func (s *Server) handleConfirmRedisKey(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	cur := s.getDesignOr404(c, store.DesignKindRedisKey, id)
	if cur == nil {
		return nil
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
	if err != nil {
		return err
	}
	if err := s.St.ConfirmDesign(store.DesignKindRedisKey, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	name, _ := redisKeyRowRef(cur)
	s.St.Audit(u.ID, u.Name, "design.confirm", "redis_key", id, name)
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleRejectRedisKey: rejection = hard delete (discard a draft or revert a confirmed entry, same
// as the generic handleRejectDesign) plus the legacy delete's index side effect — the vector-index
// entry is removed with RemoveIndex and the DEFINES edge disappears via the rebuild; missing -> 404.
func (s *Server) handleRejectRedisKey(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	cur := s.getDesignOr404(c, store.DesignKindRedisKey, id)
	if cur == nil {
		return nil
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
	if err != nil {
		return err
	}
	if err := s.St.DeleteDesign(store.DesignKindRedisKey, id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("redis_key", id)
	name, _ := redisKeyRowRef(cur)
	s.St.Audit(u.ID, u.Name, "design.reject", "redis_key", id, name)
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// redisKeyRowRef: (key_pattern, repo_id) digest of a redis-key design row — the redis analogue of
// designRowRef (zeros on a type mismatch; getDesignOr404 guarantees the type for this kind).
func redisKeyRowRef(row any) (name string, repoID int64) {
	if r, ok := row.(*model.RedisKeyDesign); ok {
		return r.KeyPattern, r.RepoID
	}
	return "", 0
}

func (s *Server) handleDeleteRedisKey(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.DeleteRedisKey(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("redis_key", id)
	s.St.Audit(u.ID, u.Name, "rediskey.delete", "redis_key", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- Design materials v2 (Task 6: enum / database design CRUD + confirm/reject) ----------

// mountCacheRoutes registers the cache design (redis key) handler set under the canonical
// /design/cache prefix: the list, CRUD and the confirm/reject pair (spec D5 §4.4 semantics).
// The legacy /redis-keys surface was removed outright (user ruling 2026-11-17: no dual-mount,
// no redirect — direct cutover).
func (s *Server) mountCacheRoutes(api fiber.Router, prefix string) {
	api.Get(prefix, s.handleRedisKeys)
	api.Post(prefix, s.handleCreateRedisKey)
	api.Put(prefix+"/:id", s.handleUpdateRedisKey)
	api.Delete(prefix+"/:id", s.handleDeleteRedisKey)
	api.Post(prefix+"/:id/confirm", s.handleConfirmRedisKey)
	api.Post(prefix+"/:id/reject", s.handleRejectRedisKey)
}

// mountDesignRoutes: one handler set dispatches to the two tables via the kind parameter.
func (s *Server) mountDesignRoutes(api fiber.Router, prefix string, kind store.DesignKind) {
	api.Get(prefix, s.handleListDesigns(kind))
	api.Post(prefix, s.handleCreateDesign(kind))
	api.Get(prefix+"/:id", s.handleGetDesign(kind))
	api.Put(prefix+"/:id", s.handleUpdateDesign(kind))
	api.Delete(prefix+"/:id", s.handleDeleteDesign(kind))
	api.Post(prefix+"/:id/confirm", s.handleConfirmDesign(kind))
	api.Post(prefix+"/:id/reject", s.handleRejectDesign(kind))
}

// parseDesignBody parses the create/update body per kind (enum/database shapes),
// returning the row pointer (store method input) plus repo ownership and the natural-key name (for validation/audit).
func parseDesignBody(kind store.DesignKind, c *fiber.Ctx) (row any, repoID int64, name string, err error) {
	switch kind {
	case store.DesignKindEnum:
		var r model.EnumDesign
		if err = c.BodyParser(&r); err != nil {
			return
		}
		row, repoID, name = &r, r.RepoID, r.Code
	case store.DesignKindDatabase:
		var r model.DatabaseDesign
		if err = c.BodyParser(&r); err != nil {
			return
		}
		row, repoID, name = &r, r.RepoID, r.Name
	default:
		err = fmt.Errorf("unknown design kind %q", string(kind))
	}
	return
}

// designRowRef is a row digest: name for audit detail + RepoID for write-path project lookup.
func designRowRef(row any) (name string, repoID int64) {
	switch r := row.(type) {
	case *model.EnumDesign:
		return r.Code, r.RepoID
	case *model.DatabaseDesign:
		return r.Name, r.RepoID
	}
	return "", 0
}

// designEntityType: audit/graph entity name (matches the table name).
func designEntityType(kind store.DesignKind) string {
	switch kind {
	case store.DesignKindEnum:
		return "enum_design"
	case store.DesignKindDatabase:
		return "database_design"
	}
	return string(kind)
}

// isUniqueViolation detects a SQLite unique-constraint violation (duplicate design natural key -> 409).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// getDesignOr404 fetches a design row by kind+id; on missing/DB error it writes the response and returns nil.
func (s *Server) getDesignOr404(c *fiber.Ctx, kind store.DesignKind, id int64) any {
	row, err := s.St.GetDesign(kind, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_ = errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		} else {
			_ = errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return nil
	}
	return row
}

// handleListDesigns: list (?repo_id= filter); read side needs only login + feature:read.
func (s *Server) handleListDesigns(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
		list, err := s.St.ListDesigns(kind, repoID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(list)
	}
}

// handleGetDesign: single design; 404 when missing.
func (s *Server) handleGetDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := idParam(c, "id")
		if err != nil {
			return bodyErr(c, err)
		}
		row := s.getDesignOr404(c, kind, id)
		if row == nil {
			return nil
		}
		return c.JSON(row)
	}
}

// handleCreateDesign creates a design manually (defaults confirmed/manual): global entity:write,
// or project-overlay authorization scoped to the repo's project; duplicate natural key -> 409.
func (s *Server) handleCreateDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		u, err := s.require(c, "entity:write")
		if err != nil {
			return err
		}
		row, repoID, name, err := parseDesignBody(kind, c)
		if err != nil {
			return bodyErr(c, err)
		}
		if repoID == 0 {
			return bodyErr(c, errors.New("must select an owning repo"))
		}
		if strings.TrimSpace(name) == "" {
			return bodyErr(c, errors.New("name must not be empty"))
		}
		// Same as datasource creation: overlay-granted authorization is scoped to the repo's project
		if !s.St.Allowed(u, "entity:write") {
			if _, err := s.requireProject(c, "entity:write", s.projectOfRepo(repoID)); err != nil {
				return err
			}
		}
		if err := s.St.CreateDesign(kind, row); err != nil {
			if isUniqueViolation(err) {
				return errcode.FailWrap(c, err, errcode.DESIGN_DUPLICATE_KEY)
			}
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "design.create", designEntityType(kind), designRowID(row), name)
		s.touchGraph() // manual entry is born confirmed: the DEFINES edge lands via the rebuild
		return c.JSON(row)
	}
}

// handleUpdateDesign updates content fields (status/source untouched; those go through confirm/reject).
func (s *Server) handleUpdateDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		row, newRepoID, _, err := parseDesignBody(kind, c)
		if err != nil {
			return bodyErr(c, err)
		}
		// Repo ownership must not change via PUT: authorization is judged against the current repo's project, and allowing
		// a swap would land writes in an unauthorized project (a project-overlay write moving the repo somewhere it has no rights). Same-value submits are unaffected.
		if _, curRepoID := designRowRef(cur); newRepoID != curRepoID {
			return bodyErr(c, errors.New("changing the owning repo is not allowed"))
		}
		switch r := row.(type) {
		case *model.EnumDesign:
			r.ID = id
		case *model.DatabaseDesign:
			r.ID = id
		}
		if err := s.St.UpdateDesign(kind, row); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
			}
			if isUniqueViolation(err) {
				return errcode.FailWrap(c, err, errcode.DESIGN_DUPLICATE_KEY)
			}
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "design.update", designEntityType(kind), id, "")
		s.touchGraph() // name changes propagate to graph node names
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleDeleteDesign deletes a design. Task-5 DeleteDesign silently returns nil for missing ids,
// so pre-check with GetDesign here: missing -> 404 (consistent with the other CRUD error mappings, and
// the project lookup needs the row anyway).
func (s *Server) handleDeleteDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.DeleteDesign(kind, id); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		s.St.Audit(u.ID, u.Name, "design.delete", designEntityType(kind), id, "")
		s.touchGraph() // the confirmed design's DEFINES edge is removed by the rebuild
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleConfirmDesign finalizes a draft: the DEFINES(repo->design) edge lands via the rebuild (idempotent).
func (s *Server) handleConfirmDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.ConfirmDesign(kind, id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
			}
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		name, _ := designRowRef(cur)
		s.St.Audit(u.ID, u.Name, "design.confirm", designEntityType(kind), id, name)
		s.touchGraph()
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleRejectDesign: rejection = row deletion (discard a draft or revert a confirmed design);
// the DEFINES edge is removed by the rebuild; missing -> 404.
func (s *Server) handleRejectDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.DeleteDesign(kind, id); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		name, _ := designRowRef(cur)
		s.St.Audit(u.ID, u.Name, "design.reject", designEntityType(kind), id, name)
		s.touchGraph()
		return c.JSON(fiber.Map{"ok": true})
	}
}

// Per-id design.confirm audit details of the batch endpoint: the outcome of the id inside the
// batch (the single-confirm family audits the design name; the batch summary row carries the
// aggregate instead).
const (
	confirmOutcomeConfirmed = "confirmed"
	confirmOutcomeSkipped   = "skipped"
)

// handleConfirmDesignBatch finalizes many design drafts in ONE transaction (spec D2, Task 13):
// POST /api/designs/confirm-batch {items:[{kind, ids}]}, kind ∈ enum|database|redis_key. Every id
// passes the SAME entity:write + project-overlay gate as the single confirms, resolved with
// batched lookups (one id+repo projection per kind, one ProjectsOfRepos, one memoized overlay
// decision per DISTINCT project; a globally entitled caller skips the lookups entirely). A denied
// id is excluded and reported in the forbidden breakdown instead of failing the request — the
// T12 perceive-batch family rule (partial acceptance, no per-denial rbac.denied rows): a 403
// mid-batch would abort legitimately confirmable rows, so forbidden ids are skipped with the
// breakdown carrying the detail. The store runs the idempotent bulk form — WHERE id IN (...)
// AND status='draft' — so already-confirmed/nonexistent ids come back skipped and a concurrent
// single confirm on the same id cannot double-transition (Review Focus 2). skipped counts every
// non-confirmed id (already-confirmed, nonexistent, forbidden); nothing eligible at all (empty
// items, all-empty id lists, every id denied) -> 400 DESIGN_CONFIRM_BATCH_EMPTY, the T12
// all-denied-is-empty behavior. After commit: one design.confirm audit row per eligible id
// (detail = outcome), one design.confirm_batch summary (counts + kinds), ONE touchGraph.
func (s *Server) handleConfirmDesignBatch(c *fiber.Ctx) error {
	var body struct {
		Items []struct {
			Kind string  `json:"kind"`
			IDs  []int64 `json:"ids"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Merge same-kind items and dedupe ids within a kind (duplicate submits count once); ids
	// under different kinds are different rows and stay separate. kindsOrder keeps the request's
	// first-appearance order so audits and the summary are deterministic.
	kindOf := map[string]store.DesignKind{
		string(store.DesignKindEnum):     store.DesignKindEnum,
		string(store.DesignKindDatabase): store.DesignKindDatabase,
		string(store.DesignKindRedisKey): store.DesignKindRedisKey,
	}
	requested := map[store.DesignKind][]int64{}
	seen := map[store.DesignKind]map[int64]bool{}
	kindsOrder := []store.DesignKind{}
	for _, it := range body.Items {
		kind, ok := kindOf[it.Kind]
		if !ok {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("unknown design kind %q", it.Kind))
		}
		if _, first := requested[kind]; !first {
			requested[kind] = []int64{}
			seen[kind] = map[int64]bool{}
			kindsOrder = append(kindsOrder, kind)
		}
		for _, id := range it.IDs {
			if id <= 0 {
				return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
					"design ids must be positive integers")
			}
			if seen[kind][id] {
				continue
			}
			seen[kind][id] = true
			requested[kind] = append(requested[kind], id)
		}
	}
	total := 0
	for _, ids := range requested {
		total += len(ids)
	}
	if total == 0 {
		return errcode.Fail(c, errcode.DESIGN_CONFIRM_BATCH_EMPTY)
	}
	// Per-item gate, T12 shape: one hoisted global decision (zero lookups for global writers),
	// else batched row lookups + one memoized overlay probe per DISTINCT project. A design row
	// deleted mid-flight reads as project 0 — the same miss semantics projectOfDesign had.
	u := userOf(c)
	allowed := map[store.DesignKind][]int64{}
	forbidden := []int64{}
	if s.St.Allowed(u, "entity:write") {
		for kind, ids := range requested {
			allowed[kind] = ids
		}
	} else {
		refs := map[store.DesignKind][]store.DesignRef{}
		repoIDs := []int64{}
		for _, kind := range kindsOrder {
			r, err := s.St.ListDesignRefs(kind, requested[kind])
			if err != nil {
				return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
			}
			refs[kind] = r
			for _, ref := range r {
				repoIDs = append(repoIDs, ref.RepoID)
			}
		}
		projects := s.St.ProjectsOfRepos(repoIDs)
		overlayOK := map[int64]bool{}
		for _, kind := range kindsOrder {
			repoOf := make(map[int64]int64, len(refs[kind])) // design id -> repo id
			for _, ref := range refs[kind] {
				repoOf[ref.ID] = ref.RepoID
			}
			for _, id := range requested[kind] {
				project := int64(0)
				if repoID, ok := repoOf[id]; ok {
					project = projects[repoID]
				}
				ok, decided := overlayOK[project]
				if !decided {
					ok = s.St.AllowedWithProject(u, "entity:write", project)
					overlayOK[project] = ok
				}
				if !ok {
					forbidden = append(forbidden, id)
					continue
				}
				allowed[kind] = append(allowed[kind], id)
			}
		}
	}
	eligible := 0
	for _, ids := range allowed {
		eligible += len(ids)
	}
	if eligible == 0 {
		// Every id was denied (T12 family: an all-denied batch is empty, not 403).
		return errcode.Fail(c, errcode.DESIGN_CONFIRM_BATCH_EMPTY)
	}
	confirmedSets, err := s.St.ConfirmDesignBatch(allowed)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// skipped covers every requested id that is not confirmed: already-confirmed, nonexistent,
	// and forbidden alike (the forbidden breakdown lists the denied subset).
	confirmed := 0
	for _, set := range confirmedSets {
		confirmed += len(set)
	}
	kinds := make([]string, 0, len(kindsOrder))
	for _, k := range kindsOrder {
		kinds = append(kinds, string(k))
	}
	for _, kind := range kindsOrder {
		ids := allowed[kind]
		if len(ids) == 0 {
			continue
		}
		confirmedSet := map[int64]bool{}
		for _, id := range confirmedSets[kind] {
			confirmedSet[id] = true
		}
		entityType := designEntityType(kind)
		for _, id := range ids {
			detail := confirmOutcomeSkipped
			if confirmedSet[id] {
				detail = confirmOutcomeConfirmed
			}
			s.St.Audit(u.ID, u.Name, "design.confirm", entityType, id, detail)
		}
	}
	s.St.Audit(u.ID, u.Name, "design.confirm_batch", "design_batch", 0,
		fmt.Sprintf("confirmed=%d skipped=%d forbidden=%d kinds=%v",
			confirmed, total-confirmed, len(forbidden), kinds))
	s.touchGraph() // ONE rebuild: every DEFINES edge of the batch lands together
	return c.JSON(fiber.Map{"confirmed": confirmed, "skipped": total - confirmed, "forbidden": forbidden})
}

// designRowID: row primary key (used as the audit entity_id).
func designRowID(row any) int64 {
	switch r := row.(type) {
	case *model.EnumDesign:
		return r.ID
	case *model.DatabaseDesign:
		return r.ID
	}
	return 0
}

// ---------- A5 Test cases ----------

// handleTestCases lists test cases; ?feature_id= / ?project_id= filters (spec §4.1).
func (s *Server) handleTestCases(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.TestCase{}
	if all {
		l, err := s.St.ListTestCases(featureID, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := s.St.ListTestCases(featureID, id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleCreateTestCase(c *fiber.Ctx) error {
	u, err := s.require(c, "testcase:write")
	if err != nil {
		return err
	}
	var tc model.TestCase
	if err := c.BodyParser(&tc); err != nil {
		return bodyErr(c, err)
	}
	// Test-case project check: with overlay-granted authorization, creation is limited to the project of the case's feature
	if !s.St.Allowed(u, "testcase:write") {
		if _, err := s.requireProject(c, "testcase:write", s.projectOfFeature(tc.FeatureID)); err != nil {
			return err
		}
	}
	if err := s.St.CreateTestCase(&tc); err != nil {
		return bodyErr(c, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "testcase", EntityID: tc.ID,
		Title: "用例: " + tc.Title, Text: tc.Preconditions + "\n" + tc.Steps + "\n" + tc.Expected})
	s.St.Audit(u.ID, u.Name, "testcase.create", "testcase", tc.ID, tc.Title)
	s.touchGraph()
	return c.JSON(tc)
}

func (s *Server) handleUpdateTestCase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "testcase:write", s.projectOfTestCase(id))
	if err != nil {
		return err
	}
	var tc model.TestCase
	if err := c.BodyParser(&tc); err != nil {
		return bodyErr(c, err)
	}
	tc.ID = id
	if err := s.St.UpdateTestCase(&tc); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "testcase.update", "testcase", id, fmt.Sprintf("result=%s", tc.Result))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteTestCase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "testcase:write", s.projectOfTestCase(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteTestCase(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("testcase", id)
	s.St.Audit(u.ID, u.Name, "testcase.delete", "testcase", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A6 Templates ----------

func (s *Server) handleTemplates(c *fiber.Ctx) error {
	list, err := s.St.ListTemplates(c.Query("kind"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateTemplate(c *fiber.Ctx) error {
	// Project-scoped management (2026-11-20 rework): admin globally OR project owner /
	// function lead via the any-project overlay — templates stay global entities, the
	// right to manage them is project-derived.
	u, err := s.requireAnyProject(c, "template:write")
	if err != nil {
		return err
	}
	var body struct {
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		Content   string `json:"content"`
		IsDefault bool   `json:"is_default"`
		Rollout   int    `json:"rollout"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Rollout == 0 {
		body.Rollout = 100
	}
	if err := s.St.CreateTemplate(body.Name, body.Kind, body.Content, body.IsDefault, body.Rollout); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "template.create", "template", 0, body.Name)
	return c.JSON(fiber.Map{"ok": true})
}

// handleGetTemplate fetches a single template version (A6-2 versioning: exact historical version by id).
func (s *Server) handleGetTemplate(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	t, err := s.St.GetTemplate(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.TEMPLATE_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(t)
}

// handleUpdateTemplate updates a template (A6-2, PUT): content changes produce a new version (historical
// versions are immutable and kept for traceability); unchanged content updates metadata only (name/is_default/rollout;
// metadata absent from the request keeps its current value). The response echoes the effective row (with the new version number on content change).
func (s *Server) handleUpdateTemplate(c *fiber.Ctx) error {
	u, err := s.requireAnyProject(c, "template:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	// is_default/rollout use pointers to tell "absent" from an explicit false/0 (0 = rollout disabled is a legal value).
	var body struct {
		Name      string `json:"name"`
		Content   string `json:"content"`
		IsDefault *bool  `json:"is_default"`
		Rollout   *int   `json:"rollout"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	t, err := s.St.UpdateTemplate(id, body.Name, body.Content, body.IsDefault, body.Rollout)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.TEMPLATE_NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	detail := fmt.Sprintf("%s(%s) v%d", t.Name, t.Kind, t.Version)
	if body.Content != "" {
		detail += " 内容变更→新版本"
	}
	s.St.Audit(u.ID, u.Name, "template.update", "template", t.ID, detail)
	return c.JSON(t)
}

// handleGetTemplateEngines returns the LIVE spec/plan generation engines (spec §D4).
// The read is auth-open like the template list: the values also matter to run forms
// (showing which engine a new run will use), not only to managers.
func (s *Server) handleGetTemplateEngines(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"spec": s.St.GenEngineSetting("spec"),
		"plan": s.St.GenEngineSetting("plan"),
	})
}

// handlePutTemplateEngines flips one generation engine (template:write; values
// whitelisted server-side too — the store read path never trusts free text).
func (s *Server) handlePutTemplateEngines(c *fiber.Ctx) error {
	u, err := s.requireAnyProject(c, "template:write")
	if err != nil {
		return err
	}
	var body struct {
		Spec string `json:"spec"`
		Plan string `json:"plan"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	for _, e := range []struct {
		kind, val string
	}{{"spec", body.Spec}, {"plan", body.Plan}} {
		if e.val == "" {
			continue // absent key = untouched
		}
		if e.val != store.GenEngineSuperpowers && e.val != store.GenEngineTemplate {
			return bodyErr(c, fmt.Errorf("engine for %s must be %s|%s", e.kind, store.GenEngineSuperpowers, store.GenEngineTemplate))
		}
		if err := s.St.SetGenEngineSetting(e.kind, e.val); err != nil {
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "template.engine", "setting", 0, fmt.Sprintf("%s=%s", e.kind, e.val))
	}
	return c.JSON(fiber.Map{"spec": s.St.GenEngineSetting("spec"), "plan": s.St.GenEngineSetting("plan")})
}

// ---------- A8 Sprints ----------

func (s *Server) handleSprints(c *fiber.Ctx) error {
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Sprint{}
	if all {
		l, err := s.St.ListSprints(q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := s.St.ListSprints(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleCreateSprint(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	var sp model.Sprint
	if err := c.BodyParser(&sp); err != nil {
		return bodyErr(c, err)
	}
	if !s.St.Allowed(u, "feature:write") {
		if _, err := s.requireProject(c, "feature:write", sp.ProjectID); err != nil {
			return err
		}
	}
	if err := s.St.CreateSprint(&sp); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "sprint.create", "sprint", sp.ID, sp.Name)
	s.touchGraph()
	return c.JSON(sp)
}

func (s *Server) handleDeleteSprint(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfSprint(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteSprint(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sprint.delete", "sprint", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A9 feature ----------

// handleFeatures lists features; ?project_id= scopes (DR4), ?sprint_id= switches to the
// sprint export list (Sprints.vue).
//
// Scale-readiness spec D1/§3 progressive envelope (Task 2): with none of
// page/size/q/status the response keeps the legacy bare-array shape — the
// existing callers (Features.vue, Sprints.vue, the feature-select dialogs)
// send at most project_id/sprint_id today, so those stay pure filters and
// NEVER flip the shape (an EMPTY-string trigger value counts as absent, the
// Task 1 ruling). Any one of page/size/q/status — all NEW params on this
// endpoint — switches to the {items,total,page,size} envelope.
func (s *Server) handleFeatures(c *fiber.Ctx) error {
	if sid, _ := strconv.ParseInt(c.Query("sprint_id"), 10, 64); sid > 0 {
		// Legacy sprint export list (small bounded table): always the bare array.
		list, err := s.St.ListFeaturesBySprint(sid)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(list)
	}
	projectID, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, projectID)
	if c.Query("page") != "" || c.Query("size") != "" || c.Query("q") != "" || c.Query("status") != "" {
		return s.handleFeaturesPage(c, all, ids, projectID)
	}
	out := []model.Feature{}
	if all {
		l, err := s.St.ListFeatures(projectID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of member projects
			l, _ := s.St.ListFeatures(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

// featuresPageResp is the /features progressive envelope (scale-readiness
// spec §3): {items: [...Feature], total, page, size} — total counts the
// filtered set under the same WHERE as the page.
type featuresPageResp struct {
	Items []model.Feature `json:"items"`
	Total int64           `json:"total"`
	Page  int             `json:"page"`
	Size  int             `json:"size"`
}

// handleFeaturesPage serves the envelope shape: q and the project scope narrow
// in SQL via store.ListFeaturesPage (ListFeaturesPageScoped for the DR4
// member-project union), fixed updated_at DESC ordering, page/size normalized
// through the shared PageQuery. The status filter maps onto the model's
// lifecycle `state` column (the query param keeps the cross-list "status"
// name per spec D1); an unknown value is a 400, never a silent match-nothing
// (the Task 1 structure_status ruling).
func (s *Server) handleFeaturesPage(c *fiber.Ctx, all bool, ids []int64, projectID int64) error {
	state := c.Query("status")
	if state != "" && !slices.Contains(model.FeatureStates, state) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("status must be one of %s, got %q", strings.Join(model.FeatureStates, "|"), state))
	}
	page, _ := strconv.Atoi(c.Query("page")) // parse errors fall through to the defaults
	size, _ := strconv.Atoi(c.Query("size"))
	pq := store.PageQuery{Page: page, Size: size}.Normalize()

	var (
		rows  []model.Feature
		total int64
		err   error
	)
	if all {
		rows, total, err = s.St.ListFeaturesPage(projectID, c.Query("q"), state, pq.Page, pq.Size)
	} else {
		rows, total, err = s.St.ListFeaturesPageScoped(ids, c.Query("q"), state, pq.Page, pq.Size)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(featuresPageResp{Items: rows, Total: total, Page: pq.Page, Size: pq.Size})
}

func (s *Server) handleGetFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	feat, err := s.St.GetFeature(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	return c.JSON(feat)
}

func (s *Server) handleCreateFeature(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	var f model.Feature
	if err := c.BodyParser(&f); err != nil {
		return bodyErr(c, err)
	}
	// Project ownership check: without global authorization (via overlay), creation is limited to one's own member projects
	if !s.St.Allowed(u, "feature:write") {
		if _, err := s.requireProject(c, "feature:write", f.ProjectID); err != nil {
			return err
		}
	}
	f.CreatedBy = u.Name
	if err := s.St.CreateFeature(&f); err != nil {
		return bodyErr(c, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID,
		Title: "Feature: " + f.Title, Text: f.Title + "\n" + f.Description})
	s.St.Audit(u.ID, u.Name, "feature.create", "feature", f.ID, f.Title)
	s.touchGraph()
	return c.JSON(f)
}

func (s *Server) handleUpdateFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	var f model.Feature
	if err := c.BodyParser(&f); err != nil {
		return bodyErr(c, err)
	}
	f.ID = id
	if err := s.St.UpdateFeature(&f); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID,
		Title: "Feature: " + f.Title, Text: f.Title + "\n" + f.Description})
	s.St.Audit(u.ID, u.Name, "feature.update", "feature", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("feature", id)
	s.deletePRDDocsOfFeature(id) // per-doc "prd" vectors + the prd-files/<id>/ directory (spec §2)
	s.St.Audit(u.ID, u.Name, "feature.delete", "feature", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleAdvanceFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	var body struct {
		To string `json:"to"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.AdvanceFeature(id, body.To, u.Name, u.ID); err != nil {
		// Coded exit (T7): illegal state transitions surface as 409
		// FEATURE_STATE_INVALID via the sentinel binding (spec 3.2,
		// store/entities.go guard); other errors keep the 400 body exit.
		if errors.Is(err, store.ErrFeatureStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A10 Releases ----------

// handleReleases lists release records; ?feature_id= / ?project_id= filters (spec §4.1).
func (s *Server) handleReleases(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Release{}
	if all {
		l, err := s.St.ListReleases(featureID, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := s.St.ListReleases(featureID, id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleArchiveRelease(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.ArchiveRelease(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "release.archive", "release", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// finalizeRelease archives the latest release record (A10), computes the code diff summary, and fires the CI webhook (M4).
func (s *Server) finalizeRelease(featureID int64) {
	rel, err := s.St.LatestRelease(featureID)
	if err != nil {
		return
	}
	// Code diff summary: the latest commit change of each attached repo.
	repoIDs, _ := s.St.FeatureRepoIDs(featureID)
	codeDiffs := []map[string]any{}
	for _, rid := range repoIDs {
		repo, err := s.St.GetRepo(rid)
		if err != nil {
			continue
		}
		root := repo.LocalPath
		if root == "" {
			if gitutil.IsRemoteURL(repo.URL) {
				root, _ = s.repoLocalPath(repo)
			} else {
				root = repo.URL
			}
		}
		if root == "" {
			continue
		}
		head, files, err := gitutil.LastCommitDiff(root)
		if err != nil {
			continue
		}
		codeDiffs = append(codeDiffs, map[string]any{
			"repo": repo.Name, "head": head, "files": files,
		})
	}
	var payload map[string]any
	_ = json.Unmarshal([]byte(rel.PayloadJSON), &payload)
	if payload == nil {
		payload = map[string]any{}
	}
	payload["code_diff"] = codeDiffs
	b, _ := json.Marshal(payload)
	_ = s.St.UpdateReleasePayload(rel.ID, string(b))
	_ = s.St.ArchiveRelease(rel.ID)
	s.fireWebhook(rel.ID)
}

// fireWebhook delivers the release event to the ci.webhook setting (async; delivery state
// persisted for retries). The setting is the only source at runtime: a legacy
// SENTIA_CI_WEBHOOK env is migrated onto it once at boot (cmd/sentia migrateEnvSetting),
// never read here.
func (s *Server) fireWebhook(releaseID int64) {
	url := s.St.GetSetting("ci.webhook")
	if url == "" {
		_ = s.St.SetReleaseWebhookStatus(releaseID, "未配置 CI Webhook（设置页配置）")
		return
	}
	var release model.Release
	if err := s.St.DB().First(&release, releaseID).Error; err != nil {
		return
	}
	body, _ := json.Marshal(map[string]any{
		"event":        "release",
		"release_id":   release.ID,
		"version":      release.Version,
		"feature_id":   release.FeatureID,
		"release_note": release.ReleaseNote,
		"payload":      json.RawMessage(release.PayloadJSON),
	})
	go func() {
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Post(url, "application/json", strings.NewReader(string(body)))
		if err != nil {
			_ = s.St.SetReleaseWebhookStatus(releaseID, "failed: "+err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			_ = s.St.SetReleaseWebhookStatus(releaseID, fmt.Sprintf("failed: status %d", resp.StatusCode))
			return
		}
		_ = s.St.SetReleaseWebhookStatus(releaseID, "delivered")
	}()
}

func (s *Server) handleResendWebhook(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	s.fireWebhook(id)
	s.St.Audit(u.ID, u.Name, "release.webhook.resend", "release", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A11 Probing ----------

func (s *Server) handleProbes(c *fiber.Ctx) error {
	list, err := s.St.ListProbes()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleRefreshProbes(c *fiber.Ctx) error {
	u := userOf(c)
	results := probe.RunAll(s.probeDisabled())
	if err := s.St.ReplaceProbes(results); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "probe.refresh", "probe", 0, fmt.Sprintf("count=%d", len(results)))
	return c.JSON(fiber.Map{"count": len(results), "results": results})
}

// ---------- Layer B ----------

func (s *Server) handleRequirements(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	list, err := s.St.ListRequirements(fid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleUpdateRequirement(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	// DR6: requirement-item edits belong to the PRD chain (prd:write), judged with the in-project overlay
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Ambiguity   string `json:"ambiguity"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.UpdateRequirement(id, body.Title, body.Description, body.Ambiguity); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.update", "requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteRequirement(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.delete", "requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetReqRepos(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id)) // attachment = PRD chain
	if err != nil {
		return err
	}
	var repos []model.RequirementRepo
	if err := c.BodyParser(&repos); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetRequirementRepos(id, repos); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.repos", "requirement", id, fmt.Sprintf("count=%d", len(repos)))
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- Material linkage v2 (spec §9.2/§9.3: feature_repos / system_requirements) ----------

// handleFeatureRepos lists the PRD-level declared microservice repo IDs of a feature (excluding item-level derivation).
func (s *Server) handleFeatureRepos(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	return c.JSON(fiber.Map{"repoIds": s.St.ListFeatureRepos(id)})
}

// handleSetFeatureRepos fully replaces the PRD-level declarations of a feature (body {repoIds:[...]};
// empty array clears; repos validated to exist; permission feature:write; graph rebuild debounced after the change).
// Idempotent: resubmitting the same set changes nothing.
func (s *Server) handleSetFeatureRepos(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // microservice declaration = PRD chain
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		RepoIDs []int64 `json:"repoIds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	// Validate after dedup: every repo ID must really exist (same rule as handleSetRepoGroups' group validation)
	seen := map[int64]bool{}
	uniq := make([]int64, 0, len(body.RepoIDs))
	for _, rid := range body.RepoIDs {
		if !seen[rid] {
			seen[rid] = true
			uniq = append(uniq, rid)
		}
	}
	if n := s.St.CountReposByIDs(uniq); len(uniq) > 0 && n != int64(len(uniq)) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown repo ID")
	}
	if err := s.St.SetFeatureRepos(id, uniq); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "feature.repos", "feature", id, fmt.Sprintf("repo_ids=%v", uniq))
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleSystemRequirementsGlobal lists system requirements across features for the new
// /system-requirements page (sidebar IA spec §3/§5): ?project_id= narrows like /features
// (scopeProjectList: sysadmins keep 0=all; regular users narrow to their member projects),
// ?view=executions keeps only shards with running pipelines. Read side: the uniform
// feature:read GET gate of the /api group covers authorization.
func (s *Server) handleSystemRequirementsGlobal(c *fiber.Ctx) error {
	raw := c.Query("project_id")
	var q int64
	if raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id")
		}
		q = v
	}
	view := c.Query("view")
	if view != "" && view != "all" && view != "executions" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "view")
	}
	ids, all := s.scopeProjectList(c, q)
	list, err := s.St.ListSystemRequirementsGlobal(ids, all, view == "executions")
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleImplementationList serves the dev-module implementation page (2026-11-19): assigned
// spec/plan shards with their latest pipeline + spec state. Visibility ruling: ordinary roles
// see only shards assigned to them; admins and the architect group (cross-cutting shard
// review) see all.
func (s *Server) handleImplementationList(c *fiber.Ctx) error {
	u := userOf(c)
	if u == nil {
		return errcode.Fail(c, errcode.AUTH_UNAUTHENTICATED, "authentication required")
	}
	ids, all := s.scopeProjectList(c, 0)
	list, err := s.St.ListSystemRequirementsGlobal(ids, all, false)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	seeAll := u.IsAdmin || s.groupOfUser(u, "architect")
	out := make([]store.SysReqListItem, 0, len(list))
	for _, it := range list {
		// Visibility keyed by user id (2026-11-19 ruling): display names carry no uniqueness.
		if seeAll || it.AssigneeID == u.ID {
			out = append(out, it)
		}
	}
	return c.JSON(out)
}

// handleAssignShard writes the implementation-owner marker (implementation page assignment):
// feature:write holders (architect/admin flow) assign a member by name; the marker locks nothing.
func (s *Server) handleAssignShard(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	// Project-scoped check (review 2026-11-19): the sibling shard endpoints all scope through
	// projectOfSystemRequirement — a global require would 403 overlay-granted users on their own
	// project's shards (DR2/DR5).
	u, err := s.requireProject(c, "feature:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		UserID int64 `json:"user_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.UserID < 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "user_id must be a non-negative integer")
	}
	if body.UserID > 0 {
		if _, uerr := s.St.GetUser(body.UserID); uerr != nil {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Sprintf("user %d not found", body.UserID))
		}
	}
	if err := s.St.SetShardAssignee(id, body.UserID); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "shard.assign", "system_requirement", id, fmt.Sprintf("user_id=%d", body.UserID))
	return c.JSON(fiber.Map{"ok": true})
}

// groupOfUser reports whether one of the user's groups equals g.
func (s *Server) groupOfUser(u *model.User, g string) bool {
	groups, err := s.St.GroupsOf(u.ID)
	if err != nil {
		return false
	}
	for _, x := range groups {
		if x == g {
			return true
		}
	}
	return false
}

// handleSystemRequirements lists the system requirements of a feature (with repo-name/item-title projections).
func (s *Server) handleSystemRequirements(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	list, err := s.St.ListSystemRequirements(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleCreateSystemRequirement creates a system requirement (feature from the path param, repo_id required).
func (s *Server) handleCreateSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6: shards belong to the spec chain
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var sr model.SystemRequirement
	if err := c.BodyParser(&sr); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	if sr.RepoID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "repo_id")
	}
	if _, err := s.St.GetRepo(sr.RepoID); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	sr.ID = 0
	sr.FeatureID = id
	sr.CreatedBy = u.Name
	if err := s.St.CreateSystemRequirement(&sr); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.create", "system_requirement", sr.ID, sr.Title)
	s.touchGraph()
	return c.JSON(sr)
}

// handleUpdateSystemRequirement updates a system requirement (attached repo / source item / title / description / ordering).
func (s *Server) handleUpdateSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var sr model.SystemRequirement
	if err := c.BodyParser(&sr); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetSystemRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
	}
	if sr.RepoID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "repo_id")
	}
	if _, err := s.St.GetRepo(sr.RepoID); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	sr.ID = id
	if err := s.St.UpdateSystemRequirement(&sr); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.update", "system_requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleDeleteSystemRequirement deletes a single system requirement.
func (s *Server) handleDeleteSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.DeleteSystemRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.delete", "system_requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleGenerateDefaultSysReqs is the one-click default split (spec §9.3): the feature's
// requirement_repos rows expand 1:1 into system requirements; idempotent, only fills in missing combinations.
func (s *Server) handleGenerateDefaultSysReqs(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	created, err := s.St.GenerateDefaultSystemRequirements(id, u.Name)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.defaults", "feature", id, fmt.Sprintf("created=%d", created))
	s.touchGraph()
	return c.JSON(fiber.Map{"created": created})
}

// handleSprintServices derives and aggregates the microservice roster of a sprint (spec §9.1: feature ->
// (feature_repos UNION requirement_repos) -> repo dedup, nothing persisted).
func (s *Server) handleSprintServices(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var cnt int64
	s.St.DB().Model(&model.Sprint{}).Where("id = ?", id).Count(&cnt)
	if cnt == 0 {
		return errcode.Fail(c, errcode.SPRINT_NOT_FOUND)
	}
	list, err := s.St.SprintServices(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// gateRoleAllowed checks that the confirmer belongs to the gate's role group (or is admin).
func (s *Server) gateRoleAllowed(u *model.User, role string) bool {
	if u.IsAdmin {
		return true
	}
	groups, _ := s.St.GroupsOf(u.ID)
	for _, g := range groups {
		if g == role {
			return true
		}
	}
	return false
}

func (s *Server) handleStartRun(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(fid))
	if err != nil {
		return err
	}
	var body struct {
		PRDText string `json:"prd_text"`
		// TemplateVersions explicitly pins the template version per kind (A6-4 workflow-pinned versions,
		// e.g. {"spec":{"name":"spec-default","version":1}}); kinds left unspecified keep
		// the current-default pin frozen by CreateRun. Versions must really exist.
		TemplateVersions map[string]model.TplPin `json:"template_versions"`
	}
	_ = c.BodyParser(&body)
	run, err := s.St.CreateRun(fid, 0, u.Name)
	if err != nil {
		return bodyErr(c, err)
	}
	if body.PRDText != "" {
		b, _ := json.Marshal(map[string]string{"prd_text": body.PRDText})
		_ = s.St.SetNodeInput(run.ID, "B1", string(b))
	}
	if len(body.TemplateVersions) > 0 {
		pins := s.St.RunTemplatePins(run.ID) // CreateRun already froze the default pins; explicitly pinned kinds are overridden here
		for kind, pin := range body.TemplateVersions {
			switch kind {
			case "spec", "plan", "testcase", "release", "requirement":
			default:
				return bodyErr(c, fmt.Errorf("template_versions kind %q invalid (must be spec|plan|testcase|release|requirement)", kind))
			}
			if strings.TrimSpace(pin.Name) == "" || pin.Version <= 0 {
				return bodyErr(c, fmt.Errorf("pin for kind %s must contain name and a positive integer version", kind))
			}
			if _, terr := s.St.TemplateByNameVersion(pin.Name, pin.Version); terr != nil {
				return bodyErr(c, fmt.Errorf("template %s@v%d not found (run created, default pin in effect)", pin.Name, pin.Version))
			}
			pins[kind] = pin
		}
		if terr := s.St.SetRunTemplatePins(run.ID, pins); terr != nil {
			return bodyErr(c, terr)
		}
	}
	pinDetail := ""
	if len(body.TemplateVersions) > 0 {
		b, _ := json.Marshal(body.TemplateVersions)
		pinDetail = " template_versions=" + string(b)
	}
	s.St.Audit(u.ID, u.Name, "workflow.start", "workflow_run", run.ID,
		fmt.Sprintf("feature=%d%s", fid, pinDetail))
	s.touchGraph()
	if err := s.Engine.Resume(context.Background(), run.ID); err != nil {
		return c.JSON(fiber.Map{"run_id": run.ID, "warning": err.Error()})
	}
	return c.JSON(fiber.Map{"run_id": run.ID})
}

func (s *Server) handleListRuns(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	list, err := s.St.ListRuns(fid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleGetRun(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	run, err := s.St.GetRun(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	return c.JSON(run)
}

func (s *Server) handleRunNodes(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListRunNodes(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleListAllRuns serves GET /runs (workflows page): every run with its
// current-node gate aggregate, ordered by run updated_at DESC. Only
// status=waiting_gate filters; any other value (or none) lists all runs.
// Authorization rides the api-group feature:read GET gate, like GET /runs/:id.
func (s *Server) handleListAllRuns(c *fiber.Ctx) error {
	list, err := s.St.ListAllRuns(c.Query("status"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleNodeAssign serves POST /runs/:id/nodes/:node/assign (workflows page):
// writes the gate ownership marker (node.Assignee = target user name). The
// caller needs gate:confirm; the target user must belong to the node's GateRole
// group (or be admin — gateRoleAllowed is reused unchanged, judged on the
// looked-up target). Assignment is an ownership marker only: it never gates
// approval, and a node outside waiting_gate is a coded 409 (the ErrGateNotWaiting
// sentinel path, same as approve).
func (s *Server) handleNodeAssign(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	var body struct {
		UserID int64 `json:"user_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.UserID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "user_id must be a positive integer")
	}
	target, err := s.St.GetUser(body.UserID)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Sprintf("user %d not found", body.UserID))
	}
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(target, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	if err := s.St.SetNodeAssignee(rid, node, target.ID); err != nil {
		// Coded exits: gate-state conflicts surface as 409 via the sentinel
		// binding (same as approve); a vanished node row keeps 404.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.Respond(c, err)
		}
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "gate.assign", "workflow_run", rid,
		fmt.Sprintf("%s assign to %s", node, target.Name))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleGateApprove(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(u, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	var body struct {
		Comment string `json:"comment"`
	}
	_ = c.BodyParser(&body)
	if err := s.Engine.ConfirmGate(context.Background(), rid, node, body.Comment, u.Name, u.ID); err != nil {
		// Coded exit (T7): gate-state conflicts surface as 409 via the
		// sentinel binding instead of a masked 400 body error.
		if errors.Is(err, store.ErrGateNotWaiting) || errors.Is(err, store.ErrFeatureStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	s.touchGraph()
	if node == "B8" {
		// M4: after ops confirms, archive the A10 release record and fire the CI webhook.
		if run, err := s.St.GetRun(rid); err == nil {
			s.finalizeRelease(run.FeatureID)
		}
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleGateReject(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(u, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	var body struct {
		Comment      string `json:"comment"`
		RejectTarget string `json:"reject_target"`
	}
	// Empty comment is NOT prechecked here (T8 rider, T7 review): it must flow
	// into RejectGate so the store.ErrGateReasonRequired sentinel path produces
	// the coded 400 (GATE_REASON_REQUIRED) below — a handler-level precheck
	// made that branch unreachable.
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Target-node validation: must be a B1-B8 node ordered earlier than the rejected node. Shard rejection uses the extended
	// encoding ("B4:SR123", spec §9.4 c: a B4 rejection re-runs the given system-requirement shard); the legacy encoding
	// (bare node, e.g. "B6") stays compatible.
	target := strings.TrimSpace(strings.ToUpper(body.RejectTarget))
	if target != "" {
		tgtNode, tgtSR := model.ParseRejectTarget(target)
		tn, err := s.St.GetNode(rid, tgtNode)
		if err != nil || tn.Step >= nodeRow.Step {
			return bodyErr(c, errors.New("reject target must be a workflow node before this node (e.g. B6; shard target e.g. B4:SR123)"))
		}
		if tgtSR > 0 {
			run, rerr := s.St.GetRun(rid)
			sr, serr := s.St.GetSystemRequirement(tgtSR)
			if rerr != nil || serr != nil || sr.FeatureID != run.FeatureID {
				return bodyErr(c, fmt.Errorf("reject shard target %s not found or not owned by this feature", target))
			}
		}
	}
	if err := s.Engine.RejectGate(rid, node, body.Comment, target, u.Name, u.ID); err != nil {
		// Coded exit (T7): gate-state conflicts surface as 409; a missing
		// rejection reason keeps 400 but carries GATE_REASON_REQUIRED.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.Respond(c, err)
		}
		if errors.Is(err, store.ErrGateReasonRequired) {
			return errcode.Fail(c, errcode.GATE_REASON_REQUIRED)
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleBranch(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	newID, err := s.St.BranchFromGate(rid, node, u.Name)
	if err != nil {
		// Coded exit (T7, ledger ③): fork guard semantics — a non-forkable
		// node state is a 409 GATE_NOT_WAITING conflict, not a body error.
		// Genuine body errors keep the 400 exit.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.FailWrap(c, err, errcode.GATE_NOT_WAITING, node)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "workflow.branch", "workflow_run", newID, fmt.Sprintf("from run=%d node=%s", rid, node))
	return c.JSON(fiber.Map{"run_id": newID})
}

func (s *Server) handleResume(c *fiber.Ctx) error {
	_, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	if err := s.Engine.Resume(context.Background(), rid); err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handlePause actively pauses a workflow run (B-12, symmetric with /resume): only
// running/waiting_gate runs may pause (guarded by a store conditional update; 400 on state mismatch); node states
// are untouched, and resume continues from the original gate/checkpoint. Backs the frontend Pause button.
func (s *Server) handlePause(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	if err := s.St.PauseRun(rid); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
		}
		// Coded exit (T7): pausing a non-pausable run is a 409
		// RUN_STATE_INVALID conflict per spec 3.2 (was a masked 400).
		if errors.Is(err, store.ErrRunStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "workflow.pause", "workflow_run", rid, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleGatesPending aggregates the pending-gate todo list (Dashboard): all status=waiting_gate
// nodes + feature / attached repos / wait duration. Visibility follows the existing permission model: only gates
// confirmable by the current user's groups are shown (gate_role matched against BuiltinGroups; admin sees all);
// gates of actively paused runs stay out of the todo list (filtered store-side).
func (s *Server) handleGatesPending(c *fiber.Ctx) error {
	u := userOf(c)
	rows, err := s.St.ListPendingGateNodes()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	repoNames := map[int64][]string{} // feature_id -> attached repo names (one lookup for many gates of the same feature)
	out := make([]fiber.Map, 0, len(rows))
	for _, g := range rows {
		if u == nil || !s.gateRoleAllowed(u, g.GateRole) {
			continue
		}
		names, ok := repoNames[g.FeatureID]
		if !ok {
			ids, _ := s.St.FeatureRepoIDs(g.FeatureID)
			names = make([]string, 0, len(ids))
			for _, rid := range ids {
				if r, rerr := s.St.GetRepo(rid); rerr == nil {
					names = append(names, r.Name)
				}
			}
			repoNames[g.FeatureID] = names
		}
		out = append(out, fiber.Map{
			"run_id": g.RunID, "run_key": g.RunKey, "node_id": g.NodeID, "step": g.Step, "title": g.Title,
			"gate_role":  g.GateRole,
			"feature_id": g.FeatureID, "feature_key": g.FeatureKey, "feature_title": g.FeatureTitle,
			"repos":           names,
			"waiting_seconds": int64(time.Since(g.UpdatedAt).Seconds()),
		})
	}
	return c.JSON(out)
}

func (s *Server) handleRerunNode(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	rid, _ := idParam(c, "id")
	node := c.Params("node")
	// Do not preset pending: LangGraph node functions execute idempotently by state
	// (done skipped / waiting_gate suspended / others re-run),
	// and rejected+reject_target must persist until the back-jump reset inside Resume.
	s.St.Audit(u.ID, u.Name, "workflow.rerun", "workflow_run", rid, node)
	if err := s.Engine.Resume(context.Background(), rid); err != nil {
		return c.JSON(fiber.Map{"ok": true, "warning": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleArtifacts aggregates all artifacts of a feature (spec/plan/reports/test cases/release records).
// spec/plan take the latest shard row.
func (s *Server) handleArtifacts(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	spec, specVer, specFrozen, _ := s.St.LatestSpec(fid, 0)
	plan, _ := s.St.LatestPlan(fid, 0)
	report, _ := s.St.LatestExplorationReport(fid)
	acceptance, _ := s.St.LatestAcceptanceReport(fid)
	cases, _ := s.St.ListTestCases(fid, 0)
	releases, _ := s.St.ListReleases(fid, 0)
	return c.JSON(fiber.Map{
		"spec": spec, "spec_version": specVer, "spec_frozen": specFrozen,
		"plan": plan, "exploration": report, "acceptance": acceptance, "test_cases": cases, "releases": releases,
	})
}

// ---------- Layer D: chatbot ----------

func (s *Server) handleChatSessions(c *fiber.Ctx) error {
	u := userOf(c)
	list, err := s.Bot.ListSessions(u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleNewChatSession(c *fiber.Ctx) error {
	u := userOf(c)
	var body struct {
		Title string `json:"title"`
	}
	_ = c.BodyParser(&body)
	id, err := s.Bot.NewSession(u.ID, body.Title)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) handleChatMessages(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.Bot.ListMessages(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleChat: SSE streaming Q&A (prep is non-streaming; the answer streams).
func (s *Server) handleChat(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	var body struct {
		SessionID int64  `json:"session_id"`
		Message   string `json:"message"`
	}
	if err := c.BodyParser(&body); err != nil || body.Message == "" {
		return bodyErr(c, errors.New("message must not be empty"))
	}
	if body.SessionID == 0 {
		id, err := s.Bot.NewSession(u.ID, truncateStr(body.Message, 20))
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		body.SessionID = id
	}
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	sessID := body.SessionID
	msg := body.Message
	ctx := context.Background()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		send := func(ev string, v any) {
			b, _ := json.Marshal(v)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev, b)
			_ = w.Flush()
		}
		send("session", fiber.Map{"session_id": sessID})
		ans, err := s.Bot.StreamAsk(ctx, u, sessID, msg, func(delta string) error {
			send("delta", fiber.Map{"text": delta})
			return nil
		}, func(citations []model.Citation, memorySummary string) {
			// Retrieval meta event (chat-redesign spec §3.2): the hits + session summary
			// are known right after prep — the retrieval drawer populates while the
			// answer still streams. Additive: older clients ignore unknown event names.
			send("citations", fiber.Map{"citations": citations, "memory": memorySummary})
		})
		if err != nil {
			// The error event gains a code field (additive, error-code spec red line 7): use the attached
			// code if present, fall back to INTERNAL_ERROR; the error text stays as-is.
			// Payload uses a plain map (JSON identical to the errcode.Respond
			// shape); it is an SSE event body, not an HTTP error exit, so it
			// must not go through Respond.
			sseCode := errcode.CodeOf(err)
			if sseCode == "" {
				sseCode = errcode.INTERNAL_ERROR
			}
			send("error", map[string]any{"error": err.Error(), "code": string(sseCode)})
			return
		}
		send("done", ans)
	})
	return nil
}

// ---------- Audit ----------

func (s *Server) handleAudit(c *fiber.Ctx) error {
	var eid, beforeID int64
	if v := c.Query("entity_id"); v != "" {
		eid, _ = strconv.ParseInt(v, 10, 64)
	}
	// before_id keyset pagination (progressive enhancement): fetch the batch of earlier ids, letting the
	// frontend's 300-item cap page backwards client-side; when absent, behavior is identical to the original endpoint.
	if v := c.Query("before_id"); v != "" {
		beforeID, _ = strconv.ParseInt(v, 10, 64)
	}
	// since/until time window (platform hardening §4): RFC3339 bounds, both optional,
	// applied as WHERE before the keyset filter. A malformed timestamp is a coded 400,
	// never a silently ignored parameter.
	var since, until time.Time
	for _, p := range []struct {
		name string
		val  string
		dest *time.Time
	}{
		{"since", c.Query("since"), &since},
		{"until", c.Query("until"), &until},
	} {
		if p.val == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, p.val)
		if err != nil {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("%s must be an RFC3339 timestamp, got %q", p.name, p.val))
		}
		// PH-T5 review round 1: rows persist ts as UTC RFC3339 text ("...Z"), so an
		// offset-form bound (e.g. +08:00) must be normalized to its UTC instant —
		// kept as-is, the bound text compares lexically against the Z rows and the
		// window is wrong (reviewer-reproduced 0-matches-should-be-1).
		*p.dest = t.UTC()
	}
	list, err := s.St.ListAudit(store.AuditFilter{
		EntityType: c.Query("entity_type"), EntityID: eid, BeforeID: beforeID, Limit: 300,
		Since: since, Until: until,
	})
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// ---------- Startup ----------

func (s *Server) Run() error {
	// Startup sweep (crash recovery): queued/running perception tasks left behind by a hard-crashed
	// previous process are marked failed — otherwise the running row never resolves and the re-entry-guard
	// NOT EXISTS of EnqueuePerception would 409 that repo forever. Runs before the consumer starts.
	if n, err := s.St.FailStalePerceptions(); err != nil {
		logx.L().Error(fmt.Sprintf("perception: startup sweep failed: %v", err))
	} else if n > 0 {
		logx.L().Warn(fmt.Sprintf("perception: startup sweep — %d stale crashed tasks set to failed (interrupted by process restart)", n))
	}
	// Task 9: wire up the perception consumer — run = RunPerception (InProcess shares the same MCP
	// instance; LLM unconfigured/constructor failure -> the task fails immediately, no degraded fallback). ctx follows the
	// process lifetime; the model is constructed per task so settings-page changes take effect immediately. Principal is the
	// system principal: write tools (entity:write, spec §5.1) are authorized accordingly in the tool ctx.
	// Task 11 run contract: run returns (resultJSON, error); the consumer persists the summary JSON
	// (incl. attributed draft ids) into perception_tasks.result.
	consumerCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	perception.StartConsumer(consumerCtx, s.St, func(ctx context.Context, task *model.PerceptionTask) (string, error) {
		return perception.RunPerception(ctx, task, perception.Deps{
			St:        s.St,
			MCPServer: s.MCPServer(),
			Principal: store.SystemPrincipal(),
			NewModel: func() (language.ChatModel, error) {
				return perception.NewChatModel(s.St)
			},
		})
	})
	// Periodic repo sense loop (design-auto-perception D9): re-scans every repo at the
	// repo.senseIntervalMinutes cadence (0 = parked at the re-check cadence, disabled).
	// Shares the consumer's process-lifetime ctx; the interval is hot-read each round,
	// so settings-page changes apply without a restart.
	go runSenseLoop(consumerCtx, s.senseLoopDeps())
	// PRD transcription resume (PRD multiformat spec §4): a restart mid-batch continues
	// every document whose ImagesDone cursor is behind — same process-lifetime ctx.
	go s.resumePRDTranscription()
	return s.Handler().Listen(s.Addr)
}

func truncateStr(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

var _ = time.Now

// ---------- Polish additions: PRD upload / spec·plan editing / graph impact ----------
// PRD upload/list/detail/file/delete live in prddocs_handlers.go (PRD multiformat
// upload spec §7); the vision transcription stage in prdtranscribe.go (§4).

// handleSaveSpec saves a manually revised spec as a new version (an edit channel besides B4-rejection re-runs).
// body.system_requirement_id>0 (required) writes that shard; version increments within the shard —
// specs hang on system-requirement shards only.
func (s *Server) handleSaveSpec(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6
	if err != nil {
		return err
	}
	var body struct {
		Content             string `json:"content"`
		SystemRequirementID int64  `json:"system_requirement_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.Content == "" {
		return bodyErr(c, errors.New("content must not be empty"))
	}
	if body.SystemRequirementID <= 0 {
		return bodyErr(c, errors.New("system_requirement_id is required (specs hang on system-requirement shards)"))
	}
	{
		sr, err := s.St.GetSystemRequirement(body.SystemRequirementID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
		}
		if sr.FeatureID != id {
			return bodyErr(c, fmt.Errorf("system requirement %d does not belong to feature %d", body.SystemRequirementID, id))
		}
	}
	ver, err := s.St.SaveSpec(id, body.SystemRequirementID, body.Content, false)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	title := fmt.Sprintf("Spec SR%d v%d", body.SystemRequirementID, ver)
	s.St.IndexEntity(store.ChunkSource{EntityType: "spec", EntityID: id,
		Title: title, Text: body.Content})
	s.St.Audit(u.ID, u.Name, "spec.update", "feature", id,
		fmt.Sprintf("version=%d system_requirement_id=%d", ver, body.SystemRequirementID))
	return c.JSON(fiber.Map{"version": ver})
}

// handleSavePlan saves a manually revised plan as a new version (B5 acceptance: developers may edit tasks and dependencies).
// body.system_requirement_id>0 (required) writes that shard's plan (symmetric with B5 shards, spec §9.4 g).
func (s *Server) handleSavePlan(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6
	if err != nil {
		return err
	}
	var body struct {
		Content             string `json:"content"`
		SystemRequirementID int64  `json:"system_requirement_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.Content == "" {
		return bodyErr(c, errors.New("content must not be empty"))
	}
	if body.SystemRequirementID <= 0 {
		return bodyErr(c, errors.New("system_requirement_id is required (plans hang on system-requirement shards)"))
	}
	{
		sr, err := s.St.GetSystemRequirement(body.SystemRequirementID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
		}
		if sr.FeatureID != id {
			return bodyErr(c, fmt.Errorf("system requirement %d does not belong to feature %d", body.SystemRequirementID, id))
		}
	}
	ver, err := s.St.SavePlan(id, body.SystemRequirementID, body.Content)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plan.update", "feature", id,
		fmt.Sprintf("version=%d system_requirement_id=%d", ver, body.SystemRequirementID))
	return c.JSON(fiber.Map{"version": ver})
}

// handleListSpecs lists spec versions (spec §9.4 b): ?system_requirement_id=N fetches only
// that shard; the default fetches all shards. Rows carry shard-dimension fields (system_requirement_id /
// repo_id / repo_name / title) so the frontend can group by shard (the response stays a flat list).
func (s *Server) handleListSpecs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	srID, _ := strconv.ParseInt(c.Query("system_requirement_id"), 10, 64)
	list, err := s.St.ListSpecs(id, srID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleListPlans lists a feature's plan versions with shard projections (workflows
// stage drawer §B5; mirrors handleListSpecs).
func (s *Server) handleListPlans(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListPlans(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleSpecsPage serves the global /specs list (sidebar IA 2026-11-19, dev module): every
// spec version across features with feature key/title + shard repo projections; DR4 narrows
// non-sysadmins to the union of member projects (handleTestCases pattern).
func (s *Server) handleSpecsPage(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
	projectID, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	// One query for the whole scope (review 2026-11-19): the per-project fan-out swallowed
	// per-project errors and returned partial lists as 200. nil = no narrowing (sysadmin).
	ids, all := s.scopeProjectList(c, projectID)
	scope := ids
	if all {
		scope = nil
	}
	out, err := s.St.ListSpecVersionsAll(featureID, repoID, scope)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(out)
}

// handlePlansPage serves the global /plans list, mirroring handleSpecsPage (no frozen flag).
func (s *Server) handlePlansPage(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
	projectID, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, projectID)
	scope := ids
	if all {
		scope = nil
	}
	out, err := s.St.ListPlanVersionsAll(featureID, repoID, scope)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(out)
}

// featureRecordRow is the list projection of a knowledge record (knowledge-archive spec §3.3):
// the timeline-card fields only — content is deliberately absent from the list and reachable
// solely through the detail endpoint.
type featureRecordRow struct {
	ID         int64      `json:"id"`
	SourceType string     `json:"source_type"`
	Title      string     `json:"title"`
	CreatedAt  time.Time  `json:"created_at"`
	IndexedAt  *time.Time `json:"indexed_at"`
}

// handleFeatureRecords serves GET /features/:id/records: one feature's archive timeline in the
// store's fixed created_at DESC / id DESC order (single-timeline contract, spec §5.1), unpaged
// and with no sort parameter (spec §3.3). A record-free feature answers 200 with an empty array;
// an unknown feature reuses FEATURE_NOT_FOUND.
func (s *Server) handleFeatureRecords(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	recs, err := s.St.ListKnowledgeRecords(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	rows := make([]featureRecordRow, 0, len(recs)) // make: empty features render [], not null
	for i := range recs {
		rows = append(rows, featureRecordRow{
			ID:         recs[i].ID,
			SourceType: recs[i].SourceType,
			Title:      recs[i].Title,
			CreatedAt:  recs[i].CreatedAt,
			IndexedAt:  recs[i].IndexedAt,
		})
	}
	return c.JSON(fiber.Map{"records": rows})
}

// handleFeatureRecordDetail serves GET /features/:id/records/:recordId: one record's full text
// for the read-only detail modal (US-2). A recordId that is non-numeric, unknown, or belonging
// to another feature reuses the generic NOT_FOUND; an unknown feature keeps FEATURE_NOT_FOUND.
func (s *Server) handleFeatureRecordDetail(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	recID, _ := idParam(c, "recordId") // non-numeric → 0, matches no row → NOT_FOUND
	recs, err := s.St.ListKnowledgeRecords(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	for i := range recs {
		// Ownership check: the list is already feature-scoped, but the row must explicitly
		// belong to this feature (spec §3.3 recordId contract) — never leak across features.
		if recs[i].ID == recID && recs[i].FeatureID == id {
			r := recs[i]
			return c.JSON(fiber.Map{
				"id":          r.ID,
				"source_type": r.SourceType,
				"title":       r.Title,
				"content":     r.Content,
				"created_at":  r.CreatedAt,
				"indexed_at":  r.IndexedAt,
			})
		}
	}
	return errcode.Fail(c, errcode.NOT_FOUND)
}

// handleGetRelease serves the URL-addressable release detail: the row plus the
// feature/project key chain so the panel can deep-link into the feature page.
func (s *Server) handleGetRelease(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	rel, featureKey, projectKey, gerr := s.St.GetReleaseDetail(id)
	if gerr != nil {
		return errcode.FailWrap(c, gerr, errcode.INTERNAL_ERROR, gerr)
	}
	return c.JSON(fiber.Map{"release": rel, "feature_key": featureKey, "project_key": projectKey})
}

func (s *Server) handleUpdateRelease(c *fiber.Ctx) error {
	u, err := s.require(c, "gate:confirm")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	var body struct {
		ReleaseNote  string `json:"release_note"`
		RollbackNote string `json:"rollback_note"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.UpdateRelease(id, body.ReleaseNote, body.RollbackNote); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "release.update", "release", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleGraphImpact: material impact surface (G1: graph query).
func (s *Server) handleGraphImpact(c *fiber.Ctx) error {
	if s.G == nil {
		return bodyErr(c, errors.New("graph not enabled"))
	}
	et := c.Query("entity_type")
	eid, _ := strconv.ParseInt(c.Query("entity_id"), 10, 64)
	depth, _ := strconv.Atoi(c.Query("depth"))
	items, err := s.G.Impact(et, eid, depth)
	if err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(items)
}

// ---------- Platform settings and onboarding ----------

// handleListSettings: all known settings (secrets masked), plus the derived
// storage.dataDirLocked flag. Readable by any logged-in user.
func (s *Server) handleListSettings(c *fiber.Ctx) error {
	rows := s.St.ListSettings()
	// D7: storage.dataDirLocked is a per-request derived flag, not a stored
	// setting — the startup DataDir was explicitly overridden (--data /
	// SENTIA_DATA away from DefaultDataDir()), so the General tab renders the
	// data-directory card read-only with an explanation instead of a Modify
	// button. It rides the list response as an extra row (additive: existing
	// key-filtered consumers ignore it) and is deliberately absent from
	// KnownSettings, so PUT /settings can never write it (SetSetting rejects
	// unknown keys).
	locked := s.DataDir != DefaultDataDir()
	rows = append(rows, store.SettingView{
		Key: "storage.dataDirLocked", Name: "Storage Data Directory Locked",
		Set: locked, Value: strconv.FormatBool(locked),
	})
	return c.JSON(rows)
}

// handlePutSetting writes a setting (admin only). An empty value deletes the item.
func (s *Server) handlePutSetting(c *fiber.Ctx) error {
	u := userOf(c)
	if !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	var body struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil || body.Key == "" {
		return bodyErr(c, errors.New("key must not be empty"))
	}
	// Embedding provider enum guard (rembed spec §7): llm.embed_provider accepts
	// only {local, rembed}; anything else is rejected before it reaches the store.
	// Empty stays legal (clears the key, downstream wiring falls back to local).
	// llm.embed_model is deliberately loose (free-text HF repo id, spec §7).
	if body.Key == "llm.embed_provider" && body.Value != "" &&
		body.Value != embed.ProviderLocal && body.Value != embed.ProviderRembed {
		return errcode.Fail(c, errcode.EMBED_PROVIDER_INVALID, body.Value)
	}
	// storage.dataDir is migration-flow-only (D7, final review I2): a direct PUT would
	// repoint the storage root without moving any data — every consumer then reads and
	// writes an empty tree while the real subtrees stay stranded at the old root. The
	// POST /settings/storage/migrate flow owns the key (it moves the subtrees before the
	// cutover), so any direct write — setting OR clearing — is rejected here.
	if body.Key == settingStorageDataDir {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"storage.dataDir cannot be written directly; use POST /api/settings/storage/migrate (it moves the data subtrees before repointing the root)")
	}
	if err := s.St.SetSetting(body.Key, body.Value); err != nil {
		return bodyErr(c, err)
	}
	if body.Value == "" {
		s.St.Audit(u.ID, u.Name, "settings.clear", "setting", 0, body.Key)
	} else {
		s.St.Audit(u.ID, u.Name, "settings.update", "setting", 0, body.Key)
	}
	// D9 (modeldownload.go): a provider switch to rembed or a model ref
	// change while rembed is active starts the background model download; a
	// switch away from rembed swaps the local embedder back in. The PUT only
	// persists the setting — the download outcome and the swap-in are read
	// via GET /settings/embed-model.
	if body.Key == "llm.embed_provider" || body.Key == "llm.embed_model" {
		s.maybeStartEmbedModelDownload()
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleTestLLM tests LLM connectivity against current settings (admin only).
func (s *Server) handleTestLLM(c *fiber.Ctx) error {
	u := userOf(c)
	if !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	d, ok := s.LLM.(*llm.Dynamic)
	if !ok {
		return bodyErr(c, errors.New("LLM provider does not support dynamic configuration"))
	}
	resp, err := d.TestConnection(context.Background())
	if err != nil {
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "settings.llm.test", "setting", 0, "ok")
	return c.JSON(fiber.Map{"response": resp})
}

// handleOnboarding: first-use onboarding checklist; returns per-step completion status and entry routes.
func (s *Server) handleOnboarding(c *fiber.Ctx) error {
	var projects, repos, users, features, files int64
	s.St.DB().Model(&model.Project{}).Count(&projects)
	s.St.DB().Model(&model.Repo{}).Count(&repos)
	s.St.DB().Model(&model.User{}).Where("is_admin = 0").Count(&users)
	s.St.DB().Model(&model.Feature{}).Count(&features)
	s.St.DB().Table("repo_files").Distinct("repo_id").Count(&files)
	llmSet := s.St.GetSetting("llm.base") != ""
	webhookSet := s.St.GetSetting("ci.webhook") != ""
	steps := []map[string]any{
		{"key": "llm", "label": "配置 LLM（不配则规则降级，随时可补）", "done": llmSet, "route": "/settings", "optional": true},
		{"key": "project", "label": "创建第一个项目", "done": projects > 0, "route": "/projects"},
		{"key": "repo", "label": "接入代码库并感知索引", "done": repos > 0 && files > 0, "route": "/repos"},
		{"key": "member", "label": "邀请团队成员并分组", "done": users > 0, "route": "/org"},
		{"key": "prd", "label": "上传 PRD 开工（或点「启动 Workflow」）", "done": features > 0, "route": "/features"},
		{"key": "ci", "label": "配置 CI 发布 Webhook", "done": webhookSet, "route": "/settings", "optional": true},
	}
	done := true
	for _, st := range steps {
		if opt, _ := st["optional"].(bool); !opt && !st["done"].(bool) {
			done = false
		}
	}
	return c.JSON(fiber.Map{"done": done, "steps": steps})
}
