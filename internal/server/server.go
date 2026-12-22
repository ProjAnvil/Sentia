// Package server exposes all REST APIs, the SSE chatbot, and the embedded SPA. Built on Fiber.
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"runtime/debug"

	knot "github.com/ProjAnvil/knot/backend"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/agenttools"
	"sentia/internal/auth"
	"sentia/internal/chatbot"
	"sentia/internal/codeprofile"
	"sentia/internal/errcode"
	"sentia/internal/execgov"
	"sentia/internal/graph"
	"sentia/internal/kb"
	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/perception"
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
	KB            kb.StatusService      // KB status/sync/rebuild service; nil in tests that do not use KB endpoints
	KBModels      KBModelService        // kbcli model provisioning; nil in tests that do not download models
	KBRemote      KBRemoteReconfigurer  // kbcli v0.7.0 remote model reconfiguration; nil in tests
	KBSearch      agenttools.KBSearcher // retrieval seam shared by MCP and chat turns; nil when no engine is wired
	Vault         *secrets.Vault
	Auth          *auth.Manager // nil in legacy tests: authMiddleware falls back to store sessions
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
	// repo consumers). graphMu guards graphPath and the reload swap.
	graphMu   sync.Mutex
	graphPath string
	// bgWG tracks fire-and-forget jobs (e.g. post-registration auto-perception) that keep
	// writing under DataDir after the HTTP response. Tests call WaitBackground from t.Cleanup
	// so those jobs finish before t.TempDir removes the directory.
	bgWG sync.WaitGroup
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
	// kbModelMu guards the kbcli v0.6 provisioning slot. One job per process;
	// the slot carries its model kind so GET can poll either kind while a
	// different kind's status comes from the engine's shared state file.
	kbModelMu   sync.Mutex
	kbModelSlot *modelDownloadSlot
	// kbModelEnsure is the provisioning seam. nil means the engine's own
	// kind-aware EnsureModel; tests swap a scripted function so no network is used.
	kbModelEnsure modelEnsureFunc
	// pluginJobs tracks in-flight background catalog fetches and plugin
	// installs. Keys are "registry:<id>" / "plugin:<id>"; one job per target.
	// The DB status is the durable truth; this map only prevents duplicate
	// workers in the same process. The two seams are swapped by tests.
	pluginJobsMu         sync.Mutex
	pluginJobs           map[string]struct{}
	registryCatalogFetch registryCatalogFetcher
	pluginRevResolver    pluginRevResolver
}

func New(st *store.Store, vault *secrets.Vault, e *workflow.Engine, b *chatbot.Bot, p llm.Provider, addr, dataDir string, g *graph.Graph) (*Server, error) {
	// The Knot engine is created once per process (table prefix is process-global); failure aborts startup instead of running degraded.
	k, err := knotapi.New(st.DB())
	if err != nil {
		return nil, fmt.Errorf("knot engine init failed: %w", err)
	}
	// Migrate legacy homegrown A3 data (apis table) into Knot tables: idempotent; failure only warns, never blocks startup.
	if err := knotapi.MigrateLegacyAPIs(st.DB()); err != nil {
		logx.Component(logx.ComponentMigration).Error(fmt.Sprintf("legacy API data migration failed (rolled back, will retry next start): %v", err))
	}
	// Backfill repo_groups associations (ADR 0003: one-time promotion of legacy same-name weak links into association rows; idempotent).
	if err := knotapi.BackfillRepoGroups(st.DB()); err != nil {
		logx.Component(logx.ComponentMigration).Error(fmt.Sprintf("repo group association backfill failed: %v", err))
	}
	execPolicies := execgov.NewSettingsProvider(st)
	scvRunner := scvrun.Detect(dataDir)
	if scvRunner != nil {
		scvRunner.Policies = execPolicies
	}
	s := &Server{St: st, Vault: vault, Engine: e, Bot: b, LLM: p, Addr: addr, DataDir: dataDir, G: g, Knot: k, scv: scvRunner,
		scvEmbed: scvembed.New(scvembed.Deps{
			Root:     context.Background(), // runs derive from the scan caller's ctx; the root only anchors supervisor-owned unwind
			Home:     scvrun.Home(dataDir),
			Policies: execPolicies,
			// NewModel resolves the perception provider on every scan, so registry
			// changes take effect without a restart.
			NewModel: func() (language.ChatModel, error) {
				return perception.NewChatModelForFeature(st, llm.FeaturePerception)
			},
		})}
	// JWT authentication component: shared signing key, live-token registry in
	// the database, and a TTL on every issued token.
	authMgr, err := auth.NewManager(st)
	if err != nil {
		return nil, fmt.Errorf("auth manager init failed: %w", err)
	}
	s.Auth = authMgr
	// D7: the Server owns the materials.vg path. cmd/sentia opens the initial graph with
	// MaterialsGraphPath so both sides resolve identically (storage.dataDir wins over the
	// startup DataDir); reloadGraph re-derives it after the storage migration moves the file.
	s.graphPath = MaterialsGraphPath(st, dataDir)
	// Superpowers document generation (template-mgmt spec 2026-11-20 §D6): the server owns
	// the agent-plugin wiring, so it injects the generator into the workflow engine here.
	e.DocGen = &superpowersDocGen{st: st, dataDir: dataDir}
	// Agent-tools batch (2026-11-21): the chat agent's workflow-start tool kicks the
	// engine through the server (chatbot stays workflow-agnostic; nil Bot in tests).
	if b != nil {
		b.KickRun = func(ctx context.Context, runID int64) error { return e.Resume(ctx, runID) }
	}
	// Default SDD plugin (2026-11-19 ruling): best-effort superpowers install at boot (offline = warn + retry next start).
	s.goBackground(s.ensureDefaultSDDPlugin)
	// Re-queue plugin work interrupted by a previous process shutdown.
	s.resumePluginJobs()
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
	errcode.RegisterSentinel(store.ErrSpecNotFinal, errcode.SPEC_NOT_FINAL)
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

// requireProject is the RBAC v2 project-dimension check (spec 2026-12-16-conformance-hardening D1):
// every non-sysadmin principal MUST be a member of the target project; only then the global matrix
// or the project overlay decides the action. Sysadmins keep the org-wide matrix decision.
// An unresolvable project id (0) fails closed. Denial audits carry the project id.
func (s *Server) requireProject(c *fiber.Ctx, action string, projectID int64) (*model.User, error) {
	u := userOf(c)
	if u != nil && !s.St.IsSysAdmin(u) && !s.St.IsProjectMember(u.ID, projectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			fmt.Sprintf("%s %s %s project=%d membership", action, c.Method(), c.Path(), projectID))
		return nil, errcode.New(errcode.PERM_DENIED, action)
	}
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

// goBackground runs a finite fire-and-forget job on a goroutine tracked by bgWG, so
// WaitBackground can drain it before a test closes the store and removes DataDir.
// Process-lifetime loops (runSenseLoop, the perception consumer) stay untracked: they
// stop only with the process ctx and would block Wait forever.
func (s *Server) goBackground(fn func()) {
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		fn()
	}()
}

// WaitBackground blocks until every tracked background job has finished.
func (s *Server) WaitBackground() { s.bgWG.Wait() }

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
			logx.Component(logx.ComponentServer).Error("request panic recovered",
				"method", c.Method(), "path", c.Path(), "error", fmt.Sprint(e), "stack", string(debug.Stack()))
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

	// Unauthenticated liveness probe for deployment health checks. It sits outside
	// the /api group, so neither authMiddleware nor the envelope wraps it; the SPA
	// catch-all is registered later and cannot shadow it.
	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	api := app.Group("/api", s.authMiddleware)
	// Declarative authorization boundary: resolves action + project from the
	// matched route before any handler runs, and returns coded 401/403 errors
	// through the app's ErrorHandler. See authz_middleware.go.
	api.Use(s.authorizeMiddleware)
	// Read-side RBAC (A7): every GET requires feature:read; the whitelist covers login/onboarding/chat-own data.
	api.Use(func(c *fiber.Ctx) error {
		if c.Method() != fiber.MethodGet {
			return c.Next()
		}
		p := c.Path()
		// Execution governance endpoints own their read gate via execgov grants;
		// the generic feature:read gate must not hide the overview from a
		// dedicated viewer or a project admin.
		if p == "/api/auth/me" || p == "/api/onboarding" || strings.HasPrefix(p, "/api/chat") ||
			strings.HasPrefix(p, "/api/execgov/") || strings.HasPrefix(p, "/api/watch/") {
			return c.Next()
		}
		// Agent executor settings own their gates: any project member may read
		// the effective engine, only admins may change it. The generic
		// feature:read gate must not hide the settings card from a project_admin
		// that lacks feature:read (the materials-only role).
		if p == "/api/agent/executor" || p == "/api/agent/auto-review" ||
			(strings.HasPrefix(p, "/api/projects/") && strings.HasSuffix(p, "/agent-executor")) {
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
		// /api/org/tree joins (2026-11-21 org-menu ruling): the org chart is a standalone
		// material:write-visible page, so padmin must read the tree — writes stay org:write.
		if p == "/api/menus" || p == "/api/projects" || p == "/api/repos" || p == "/api/databases" || p == "/api/groups" || p == "/api/matrix" || p == "/api/org/tree" {
			if s.St.Allowed(u, "feature:read") || s.St.Allowed(u, "material:write") {
				return c.Next()
			}
			// Workflow followers/participants can lack feature:read. /api/menus only
			// returns VisibleMenus rows, so the watch menu entry needs this one hatch.
			if p == "/api/menus" && s.St.HasWorkflowWatchAccess(u.ID) {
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
	// Org tree (org-chart spec 2026-11-20): LDAP-shaped org structure — departments
	// and groups as tree nodes, membership edges with lead flags — stored locally,
	// strictly orthogonal to the RBAC groups_ role universe above. Reads ride the
	// feature:read GET gate; every write takes org:write.
	api.Get("/org/tree", s.handleOrgTree)
	api.Post("/org/nodes", s.handleOrgNodeCreate)
	api.Put("/org/nodes/:id", s.handleOrgNodeUpdate)
	api.Delete("/org/nodes/:id", s.handleOrgNodeDelete)
	api.Get("/org/nodes/:id/members", s.handleOrgNodeMembers)
	api.Put("/org/nodes/:id/members/:uid", s.handleOrgAttach)
	api.Delete("/org/nodes/:id/members/:uid", s.handleOrgDetach)
	api.Put("/org/nodes/:id/members/:uid/lead", s.handleOrgSetLead)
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
	// who-can: permission reverse query (agent-tools spec 2026-11-21 — approval guidance).
	api.Get("/projects/:id/who-can", s.handleWhoCan)
	api.Post("/projects/:id/members", s.handleAddProjectMember)
	api.Delete("/projects/:id/members/:uid", s.handleRemoveProjectMember)
	// Per-project function-lead designation (2026-11-20 ruling): owner/sysadmin only.
	api.Put("/projects/:id/members/:uid/lead", s.handleSetMemberLead)

	// A2 Repositories
	api.Get("/repos", s.handleRepos)
	api.Post("/repos", s.handleCreateRepo)
	// SCV discovery is read-only: it lists candidate directories and cloned
	// repos from ~/.scv and <DataDir>/scv. Registration and indexing stay
	// explicit user actions (spec §7.6).
	api.Get("/repos/scv", s.handleReposSCV)
	api.Get("/kb/discover", s.handleKBDiscover)
	// Settings screen: catalog-driven view of system defaults, project overrides
	// and host locks. Read-only (feature:read); no index work happens here.
	// kbcli model provisioning (Settings → Knowledge base → Models): GET is the
	// always-200 poll, POST starts one download behind kb:write.
	api.Get("/kb/models", s.handleKBModelProgress)
	api.Post("/kb/models", s.handleKBModelEnsure)
	// kbcli v0.7.0 remote embedding and rerank endpoints. GET is the
	// secret-free view; PUT and the connectivity probe are admin-only.
	api.Get("/kb/remote/models", s.handleKBRemoteModels)
	api.Put("/kb/remote/models", s.handleKBRemoteModels)
	api.Post("/kb/remote/probe", s.handleKBRemoteProbe)
	api.Get("/kb/config/schema", s.handleKBConfigSchema)
	// KB configuration writes live on their own gated surfaces: system kb.*
	// defaults are admin-only, project overrides require kb:write. The generic
	// /api/settings endpoint deliberately rejects kb.* keys.
	api.Get("/kb/config/defaults", s.handleKBConfigDefaults)
	api.Put("/kb/config/defaults", s.handleKBConfigDefaults)
	api.Get("/kb/config/overrides", s.handleKBConfigOverrides)
	api.Put("/kb/config/overrides", s.handleKBConfigOverrides)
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
	// Project knowledge bases (spec §7.4): adding accepts kb:add OR
	// material:write, removal keeps material:write, rebuild is manual and
	// requires kb:write plus an explicit kb_id.
	api.Get("/kb/bases", s.handleListKBBases)
	api.Post("/kb/bases", s.handleAddKBBase)
	api.Post("/kb/bases/create", s.handleCreateKBBase)
	api.Delete("/kb/bases/:id", s.handleDeleteKBBase)
	// Initial full build and manual rebuild share the single-writer queue but are
	// distinct UX actions (index = not-built base, rebuild = overwrite an index).
	api.Post("/kb/index", s.handleIndexKB)
	api.Post("/kb/rebuild", s.handleRebuildKB)
	api.Get("/kb/status", s.handleKBStatus)
	api.Post("/kb/sync", s.handleKBSync)
	api.Put("/kb/schedule", s.handleKBSchedule)
	api.Post("/kb/verify", s.handleKBVerify)
	api.Post("/kb/materialize", s.handleKBMaterialize)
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
	// Unified design identity + lifecycle status (all four kinds). Read plane is additive: the
	// DS key and status live in app_design_registry, content stays on the per-kind endpoints.
	s.mountDesignRegistryRoutes(api)
	// Batch design confirmation (spec D2, Task 13): explicit id list grouped by kind, one
	// transaction across the three design tables, idempotent draft->confirmed transitions.
	api.Post("/designs/confirm-batch", s.handleConfirmDesignBatch)

	// A5 Test cases
	api.Get("/test-cases", s.handleTestCases)
	// Tasks page (2026-11-20 concept unification): plan-document rows of every system requirement.
	api.Get("/tasks", s.handleTasksGlobal)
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

	// A9 feature
	api.Get("/features", s.handleFeatures)
	api.Post("/features", s.handleCreateFeature)
	api.Get("/features/:id", s.handleGetFeature)
	api.Put("/features/:id", s.handleUpdateFeature)
	api.Delete("/features/:id", s.handleDeleteFeature)
	api.Post("/features/:id/advance", s.handleAdvanceFeature)
	api.Post("/features/:id/prd", s.handleUploadPRD)
	api.Get("/features/:id/prd", s.handleListPRDDocs)            // list = transcription polling endpoint (spec §7)
	api.Get("/features/:id/prd/:docId", s.handleGetPRDDoc)       // detail incl. parsed_markdown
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
	api.Post("/system-requirements/:id/complete", s.handleCompleteSystemRequirement)
	// Shard revision (2026-11-19): manual md-editor save + agent-chat revision with tools.
	api.Put("/system-requirements/:id/content", s.handleSaveShardContent)
	api.Post("/system-requirements/:id/revise", s.handleReviseShard)
	// Doc finalize (2026-11-20): the human-only reviewing→final transition on one shard's document.
	api.Put("/system-requirements/:id/finalize", s.handleFinalizeDoc)
	// Doc assets (2026-11-20): folder-scoped images for the online markdown documents —
	// uploads (multipart) and pasted online images (JSON urls, downloaded + binary-verified).
	api.Post("/docs/:type/:id/assets", s.handleDocAssetUpload)
	api.Get("/docs/:type/:id/assets/:name", s.handleDocAsset)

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
	// Post-approval review defect drafts: the agent only writes drafts, a human confirms.
	api.Get("/defect-drafts", s.handleDefectDrafts)
	api.Post("/defect-drafts/:id/confirm", s.handleConfirmDefectDraft)
	api.Post("/defect-drafts/:id/reject", s.handleRejectDefectDraft)
	// Forum-style comment threads on feature/spec/plan details (2026-11-20): any member who
	// can read the entity may reply; images/documents ride the multipart files field.
	api.Get("/comments/:type/:id", s.handleDocComments)
	api.Post("/comments/:type/:id", s.handleCreateDocComment)
	api.Put("/comments/:id", s.handleEditDocComment)
	api.Get("/comment-files/:name", s.handleCommentFile)
	api.Put("/defect-comments/:id", s.handleEditDefectComment)
	api.Get("/defect-files/:name", s.handleDefectFile)
	// Context-scoped markdown assets (2026-11-21): image uploads for item-form editors
	// that have no document identity yet (defect/feature/testcase create forms). The
	// upload gate maps ctx → the entity's own write action; reads ride feature:read.
	api.Post("/md-assets", s.handleMDAssetUpload)
	api.Get("/md-files/:name", s.handleMDAsset)

	// G1 Material graph
	api.Get("/graph/impact", s.handleGraphImpact)

	// A10 Release records
	api.Get("/releases", s.handleReleases)
	// Shareable release detail (URL-addressable panel, 2026-11-20 ruling): the row
	// payload carries the feature/project key chain for cross-entity links.
	api.Get("/releases/:id", s.handleGetRelease)
	api.Put("/releases/:id", s.handleUpdateRelease)
	api.Post("/releases/:id/archive", s.handleArchiveRelease)
	api.Post("/releases/:id/production", s.handleConfirmProduction)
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
	api.Post("/runs/:id/acceptance", s.handleSubmitAcceptance)
	api.Post("/runs/:id/nodes/:node/reject", s.handleGateReject)
	api.Post("/runs/:id/nodes/:node/assign", s.handleNodeAssign)
	api.Post("/runs/:id/nodes/:node/branch", s.handleBranch)
	api.Post("/runs/:id/pause", s.handlePause)
	api.Post("/runs/:id/resume", s.handleResume)
	api.Get("/gates/pending", s.handleGatesPending)
	api.Get("/supervision/pending", s.handleSupervisionPending)
	api.Post("/runs/:id/nodes/:node/rerun", s.handleRerunNode)
	api.Get("/features/:id/artifacts", s.handleArtifacts)

	// Workflow followers: read-only change feed, follower management, node comments.
	api.Get("/watch/runs", s.handleWatchRuns)
	api.Get("/watch/runs/:id", s.handleWatchRunDetail)
	api.Get("/watch/runs/:id/candidates", s.handleWatchCandidates)
	api.Post("/watch/runs/:id/watchers", s.handleWatchAdd)
	api.Delete("/watch/runs/:id/watchers/:uid", s.handleWatchRemove)
	api.Get("/watch/runs/:id/nodes/:node/comments", s.handleWatchNodeComments)
	api.Post("/watch/runs/:id/nodes/:node/comments", s.handleWatchCreateNodeComment)

	// Layer D: chatbot
	api.Get("/chat/sessions", s.handleChatSessions)
	api.Post("/chat/sessions", s.handleNewChatSession)
	api.Get("/chat/sessions/:id/messages", s.handleChatMessages)
	api.Post("/chat", s.handleChat)
	// Agent-tools batch (2026-11-21): chat attachments (PRD upload inside chat)
	// + approval-assistance notifications (the PermissionCard's notify button).
	api.Post("/chat/attachments", s.handleChatAttachment)
	api.Post("/chat/notify", s.handleChatNotify)
	api.Get("/chat/tool-policies", s.handleToolPolicies)
	api.Put("/chat/tool-policies", s.handlePutToolPolicy)
	api.Get("/chat/notifications", s.handleChatNotifications)
	api.Post("/chat/notifications/:id/read", s.handleChatNotificationRead)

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
	// Document parsing policy (2026-12-05): per-format engine, image reading,
	// and the vision-capable model catalog derived from configured LLM models.
	api.Get("/parser-config", s.handleGetParserConfig)
	api.Put("/parser-config", s.handlePutParserConfig)
	// Execution governance (2026-12-06): frozen run policies, governed-run
	// list, and the incremental event stream for one run.
	api.Get("/execgov/policies", s.handleGetExecGovPolicies)
	api.Put("/execgov/policies", s.handlePutExecGovPolicies)
	api.Get("/execgov/runs", s.handleListExecGovRuns)
	api.Get("/execgov/runs/:id/events", s.handleListExecGovEvents)
	api.Post("/execgov/runs/:id/stop", s.handleStopExecGovRun)
	api.Get("/execgov/grants", s.handleListExecGovGrants)
	api.Put("/execgov/grants", s.handlePutExecGovGrants)
	// LLM provider registry (2026-12-05 spec §3.5): every route is admin-only
	// inside its handler. Static segments are registered before /:id slots.
	api.Get("/llm-providers", s.handleListLLMProviders)
	api.Post("/llm-providers", s.handleCreateLLMProvider)
	api.Post("/llm-providers/test", s.handleTestLLMProvider)
	api.Put("/llm-providers/bindings/:featureId", s.handleSetLLMProviderBinding)
	api.Delete("/llm-providers/bindings/:featureId", s.handleClearLLMProviderBinding)
	api.Put("/llm-providers/:id", s.handleUpdateLLMProvider)
	api.Delete("/llm-providers/:id", s.handleDeleteLLMProvider)
	api.Put("/llm-providers/:id/global", s.handleSetGlobalLLMProvider)
	api.Delete("/llm-providers/:id/global", s.handleClearGlobalLLMProvider)

	// First-use onboarding
	api.Get("/onboarding", s.handleOnboarding)

	// Audit
	api.Get("/audit", s.handleAudit)

	// Stage -> agent dispatch ledger (conformance spec D3).
	api.Get("/agent-dispatches", s.handleAgentDispatches)

	// Coding executor settings: system default plus per-project overrides.
	api.Get("/agent/auto-review", s.handleGetAgentAutoReview)
	api.Put("/agent/auto-review", s.handlePutAgentAutoReview)
	api.Get("/agent/executor", s.handleGetAgentExecutor)
	api.Put("/agent/executor", s.handlePutAgentExecutor)
	api.Get("/projects/:id/agent-executor", s.handleGetProjectAgentExecutor)
	api.Put("/projects/:id/agent-executor", s.handlePutProjectAgentExecutor)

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
		isAsset := strings.HasPrefix(p, "assets/")
		f, err := dist.Open(p)
		if err != nil {
			if isAsset {
				return c.Status(fiber.StatusNotFound).SendString("not found")
			}
			// SPA fallback for navigation routes only.
			p = "index.html"
			f, err = dist.Open(p)
			if err != nil {
				return c.Status(fiber.StatusNotFound).SendString("not found")
			}
		}
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			f.Close()
			if isAsset {
				return c.Status(fiber.StatusNotFound).SendString("not found")
			}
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
			c.Set("Cache-Control", "no-cache")
		case ".js":
			c.Set("Content-Type", "application/javascript; charset=utf-8")
			if isAsset {
				c.Set("Cache-Control", "public, max-age=31536000, immutable")
			}
		case ".css":
			c.Set("Content-Type", "text/css; charset=utf-8")
			if isAsset {
				c.Set("Cache-Control", "public, max-age=31536000, immutable")
			}
		case ".svg":
			c.Set("Content-Type", "image/svg+xml")
		case ".json":
			c.Set("Content-Type", "application/json")
		case ".wasm":
			c.Set("Content-Type", "application/wasm")
		case ".woff2":
			c.Set("Content-Type", "font/woff2")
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
// With the JWT manager installed it verifies signature, exp/iat/nbf and the
// live-token registry; the legacy store session path stays as a test fallback
// for Server values constructed without New().
func (s *Server) authMiddleware(c *fiber.Ctx) error {
	p := c.Path()
	if p != "/api" && !strings.HasPrefix(p, "/api/") && p != "/mcp" && !strings.HasPrefix(p, "/mcp/") {
		return c.Next()
	}
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	if token == "" {
		token = c.Cookies("sentia_token")
	}
	if s.Auth == nil {
		u, err := s.St.UserBySession(token)
		if err != nil {
			return errcode.New(errcode.AUTH_UNAUTHENTICATED)
		}
		c.Locals("user", u)
		return c.Next()
	}
	u, claims, err := s.Auth.Verify(token)
	if err != nil {
		if errors.Is(err, auth.ErrExpired) {
			return errcode.New(errcode.AUTH_TOKEN_EXPIRED)
		}
		return errcode.New(errcode.AUTH_TOKEN_INVALID)
	}
	c.Locals("user", u)
	c.Locals("authClaims", claims)
	return c.Next()
}

// ---------- Startup ----------

func (s *Server) Run() error {
	// Startup sweep (crash recovery): queued/running perception tasks left behind by a hard-crashed
	// previous process are marked failed — otherwise the running row never resolves and the re-entry-guard
	// NOT EXISTS of EnqueuePerception would 409 that repo forever. Runs before the consumer starts.
	if n, err := s.St.FailStalePerceptions(); err != nil {
		logx.Component(logx.ComponentPerception).Error(fmt.Sprintf("startup sweep failed: %v", err))
	} else if n > 0 {
		logx.Component(logx.ComponentPerception).Warn(fmt.Sprintf("startup sweep marked %d stale crashed tasks as failed (interrupted by process restart)", n))
	}
	// Governed counterparts of those crashed tasks have no supervisor after a
	// restart; close them so the Execution Overview never shows a permanent
	// "running" perception run for a task that is already failed.
	if n, err := s.St.FailStaleExecGovRuns(string(execgov.KindPerceptionRun), "interrupted",
		"interrupted by process restart"); err != nil {
		logx.Component(logx.ComponentPerception).Error(fmt.Sprintf("execgov startup sweep failed: %v", err))
	} else if n > 0 {
		logx.Component(logx.ComponentPerception).Warn(fmt.Sprintf("execgov startup sweep closed %d stale perception runs", n))
	}
	// Task 9: wire up the perception consumer. Each claimed task is wrapped as
	// one governed run (perception.run) by runPerceptionGoverned, so AI design
	// perception is a first-class runtime execution in the Execution Overview.
	// ctx follows the process lifetime; the model is constructed per task so
	// settings-page changes take effect immediately. Principal is the system
	// principal: write tools (entity:write, spec §5.1) are authorized accordingly.
	// Task 11 run contract: run returns (resultJSON, error); the consumer persists
	// the summary JSON (incl. attributed draft ids) into perception_tasks.result.
	consumerCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	perception.StartConsumer(consumerCtx, s.St, s.runPerceptionGoverned)
	// Periodic repo sense loop (design-auto-perception D9): re-scans every repo at the
	// repo.senseIntervalMinutes cadence (0 = parked at the re-check cadence, disabled).
	// Shares the consumer's process-lifetime ctx; the interval is hot-read each round,
	// so settings-page changes apply without a restart.
	// Process-lifetime loop: deliberately NOT tracked by bgWG (see goBackground).
	go runSenseLoop(consumerCtx, s.senseLoopDeps())
	// PRD transcription resume (PRD multiformat spec §4): a restart mid-batch continues
	// every document whose ImagesDone cursor is behind. The resume loop is finite; the
	// per-document jobs it spawns are tracked by bgWG through goBackground.
	s.goBackground(s.resumePRDTranscription)
	return s.Handler().Listen(s.Addr)
}

var _ = time.Now
