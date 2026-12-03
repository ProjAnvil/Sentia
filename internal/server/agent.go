// agent.go implements the HTTP API of the agent execution layer (SPEC-AE T9): pipeline create/list/
// detail/logs/diff, review gate and actions, executor availability, plugin and registry management.
// Routes are mounted by mountAgentRoutes (called from Handler()); response conventions match
// server.go: entities returned unwrapped, writes return fiber.Map{"ok":true}, errors via bodyErr /
// fiber.NewError(404/409/502).
package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/agent"
	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

// pipelineStaleHeartbeat is the heartbeat timeout threshold: a running pipeline with no heartbeat
// for this long is considered stale (aligned with the runner-side 90s-no-heartbeat -> paused rule).
const pipelineStaleHeartbeat = 90 * time.Second

// pipelineRunningSet is the set of running statuses (same definition as store.pipelineRunningStatuses;
// the store side is private, so this is maintained independently to detect stale heartbeats).
var pipelineRunningSet = map[string]bool{
	"dispatching": true, "coding": true, "testing": true, "reporting": true,
}

// defaultPipelineBudgetUSD matches the ClaudeExecutor default budget (agent/claude.go).
const defaultPipelineBudgetUSD = 5.0

// mountAgentRoutes mounts the agent execution layer routes (layer E). GETs go through the api
// group's uniform feature:read read-side check; all writes require entity:write.
func (s *Server) mountAgentRoutes(api fiber.Router) {
	// Executor registration (idempotent): registers a claude instance that reads store settings. Executors()
	// falls back to a default instance on an empty registry (FindExecutor("claude") always hits), so it is not a valid
	// idempotency witness; a Server-level flag prevents duplicate registration when Handler() repeats.
	if !s.agentExecutorsMounted {
		agent.RegisterExecutor(agent.NewClaudeExecutor(s.St.GetSetting))
		s.agentExecutorsMounted = true
	}

	// Pipelines
	api.Get("/pipelines", s.handlePipelines)
	api.Post("/pipelines", s.handleCreatePipeline)
	api.Get("/pipelines/:id", s.handleGetPipeline)
	api.Get("/pipelines/:id/logs", s.handlePipelineLogs)
	api.Get("/pipelines/:id/diff", s.handlePipelineDiff)
	api.Get("/pipelines/:id/files", s.handlePipelineFiles)
	api.Get("/pipelines/:id/file", s.handlePipelineFile)
	api.Post("/pipelines/:id/actions", s.handlePipelineAction)
	api.Post("/pipelines/:id/review", s.handlePipelineReview)
	api.Post("/pipelines/:id/backfill", s.handlePipelineBackfill)

	// Executors / plugin registry / plugin inventory
	api.Get("/agent/executors", s.handleExecutors)
	api.Get("/plugin-registries", s.handlePluginRegistries)
	api.Post("/plugin-registries", s.handleCreatePluginRegistry)
	api.Delete("/plugin-registries/:id", s.handleDeletePluginRegistry)
	api.Post("/plugin-registries/:id/refresh", s.handleRefreshPluginRegistry)
	api.Get("/plugins", s.handlePlugins)
	api.Post("/plugins", s.handleInstallPlugin)
	api.Patch("/plugins/:id", s.handleTogglePlugin)
	api.Delete("/plugins/:id", s.handleDeletePlugin)
}

// ---------- Pipelines ----------

// sweepStalePipelines is the heartbeat-timeout sweep (piggybacked on read endpoints, threshold
// now-90s): it moves running pipelines whose heartbeats died with a crashed runner to paused,
// otherwise resume/retry guards (which only accept paused|failed) would leave them stuck running forever. Best-effort; failure never blocks the read path.
func (s *Server) sweepStalePipelines() {
	s.St.StalePausePipelines(time.Now().Add(-pipelineStaleHeartbeat))
}

// handlePipelines: pipeline list (id-descending) + kanban summary.
func (s *Server) handlePipelines(c *fiber.Ctx) error {
	s.sweepStalePipelines()
	limit, _ := strconv.Atoi(c.Query("limit"))
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	list := []model.AgentPipeline{}
	if all {
		l, err := s.St.ListPipelines(limit, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		list = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := s.St.ListPipelines(limit, id)
			list = append(list, l...)
		}
		if limit > 0 && len(list) > limit {
			list = list[:limit]
		}
	}
	running, waiting, failedToday, doneToday, err := s.St.PipelineSummaries()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{
		"pipelines": list,
		"summary": fiber.Map{
			"running":        running,
			"waiting_review": waiting,
			"failed_today":   failedToday,
			"done_today":     doneToday,
		},
	})
}

// pipelineDetail is the single-pipeline response: entity fields + the derived stale_heartbeat.
type pipelineDetail struct {
	model.AgentPipeline
	StaleHeartbeat bool `json:"stale_heartbeat"`
}

// handleGetPipeline: pipeline detail (adds stale_heartbeat: running and heartbeat > 90s).
// Also runs one heartbeat sweep here — the detail page's 5s polling is the main place stuck pipelines get noticed.
func (s *Server) handleGetPipeline(c *fiber.Ctx) error {
	s.sweepStalePipelines()
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	stale := pipelineRunningSet[p.Status] && time.Since(p.HeartbeatAt) > pipelineStaleHeartbeat
	return c.JSON(pipelineDetail{AgentPipeline: *p, StaleHeartbeat: stale})
}

// handlePipelineLogs: event stream (seq ascending, incremental after= fetch) + current status.
func (s *Server) handlePipelineLogs(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	after, _ := strconv.ParseInt(c.Query("after"), 10, 64)
	events, err := s.St.ListEventsAfter(id, after, 500)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"events": events, "status": p.Status})
}

// diffFile mirrors the DiffStat JSON written by the runner: [{path,add,del}].
type diffFile struct {
	Path string `json:"path"`
	Add  int    `json:"add"`
	Del  int    `json:"del"`
}

// handlePipelineDiff: change stats (DiffStat JSON parsed and returned as-is) + branch + pushed flag.
func (s *Server) handlePipelineDiff(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	files := make([]diffFile, 0)
	if p.DiffStat != "" {
		if err := json.Unmarshal([]byte(p.DiffStat), &files); err != nil {
			// Coded exit: diff_stat is runner-written data, a parse failure is internal.
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	return c.JSON(fiber.Map{"files": files, "branch": p.BranchName, "pushed": p.Pushed})
}

// pipelineFileMaxBytes caps each side (old/new) of the per-file payload; beyond it the
// content ships truncated with a flag, matching the KB file-reader convention.
const pipelineFileMaxBytes = 1 << 20

// handlePipelineFiles: the implementation workbench's file list — LIVE numstat from the
// retained worktree while it exists (authoritative, grows during coding), falling back
// to the persisted DiffStat once the worktree is archived (2026-11-22 workbench batch).
func (s *Server) handlePipelineFiles(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	files := make([]diffFile, 0)
	live := false
	if wt := agent.WorktreePath(s.storageRoot(), id); dirExists(wt) {
		if stats, statErr := agent.LiveNumstat(wt, p.BaseBranch); statErr == nil && stats != nil {
			live = true
			for _, fs := range stats {
				files = append(files, diffFile{Path: fs.Path, Add: fs.Add, Del: fs.Del})
			}
		}
	}
	if !live && p.DiffStat != "" {
		if err := json.Unmarshal([]byte(p.DiffStat), &files); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	return c.JSON(fiber.Map{"files": files, "live": live})
}

// pipelineFileBody is the per-file read response of the workbench viewer. status is
// A(dded)/M(odified)/D(eleted); unavailable marks an archived worktree (200, not an
// error — a graceful viewer state, not a failure); binary files omit content.
type pipelineFileBody struct {
	Path        string `json:"path"`
	Status      string `json:"status"`
	Old         string `json:"old"`
	New         string `json:"new"`
	Add         int    `json:"add"`
	Del         int    `json:"del"`
	Binary      bool   `json:"binary"`
	Truncated   bool   `json:"truncated"`
	Unavailable bool   `json:"unavailable"`
}

// handlePipelineFile: one file's old (base branch blob) + new (worktree) content for the
// line-level diff viewer. Path guards mirror the KB file reader: no traversal, stays
// inside the worktree root, binary detection, 1MB per side.
func (s *Server) handlePipelineFile(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	clean := cleanPipelineFilePath(c.Query("path"))
	if clean == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("invalid file path"))
	}
	wt := agent.WorktreePath(s.storageRoot(), id)
	if !dirExists(wt) {
		return c.JSON(pipelineFileBody{Path: clean, Unavailable: true})
	}

	body := pipelineFileBody{Path: clean}

	// new side: worktree working copy (absent → deletion candidate)
	newBytes, newErr := os.ReadFile(filepath.Join(wt, filepath.FromSlash(clean)))
	if newErr != nil && !os.IsNotExist(newErr) {
		return errcode.FailWrap(c, newErr, errcode.INTERNAL_ERROR, newErr)
	}

	// old side: the base branch blob via the worktree's shared object store
	oldStr, oldErr := agent.GitShow(wt, p.BaseBranch, clean)
	if oldErr != nil {
		oldStr = "" // absent at base → addition candidate
	}

	// live numstat row for +n/-m (best-effort; 0/0 when the file is not in the change set)
	if stats, statErr := agent.LiveNumstat(wt, p.BaseBranch); statErr == nil {
		for _, fs := range stats {
			if fs.Path == clean {
				body.Add, body.Del = fs.Add, fs.Del
			}
		}
	}

	switch {
	case oldErr != nil && newErr == nil:
		body.Status = "A"
	case oldErr == nil && newErr != nil:
		body.Status = "D"
	default:
		body.Status = "M"
	}

	// binary sniff on whichever side exists (same 512-byte prefix heuristic as net/http)
	if len(newBytes) > 0 && isBinary(newBytes) {
		return c.JSON(pipelineFileBody{Path: clean, Status: body.Status, Binary: true, Add: body.Add, Del: body.Del})
	}
	if oldStr != "" && isBinary([]byte(oldStr)) {
		return c.JSON(pipelineFileBody{Path: clean, Status: body.Status, Binary: true, Add: body.Add, Del: body.Del})
	}

	if len(newBytes) > pipelineFileMaxBytes {
		newBytes, body.Truncated = newBytes[:pipelineFileMaxBytes], true
	}
	if len(oldStr) > pipelineFileMaxBytes {
		oldStr, body.Truncated = oldStr[:pipelineFileMaxBytes], true
	}
	body.New = string(newBytes)
	body.Old = oldStr
	return c.JSON(body)
}

// cleanPipelineFilePath normalizes a repo-relative file path for the workbench reads:
// slash-separated, no leading "/", no traversal, no "" (returns "" = reject). Windows
// separators are normalized away so FromSlash joins stay inside the worktree root.
func cleanPipelineFilePath(raw string) string {
	if raw == "" || strings.ContainsRune(raw, '\\') || strings.ContainsRune(raw, 0) {
		return ""
	}
	clean := strings.TrimPrefix(filepath.Clean("/"+raw), "/")
	if clean == "" || clean != raw || strings.Contains(clean, "..") {
		return ""
	}
	// .git internals stay off-limits (in a linked worktree it is a gitdir pointer file,
	// still repo plumbing nobody should read through the workbench)
	for _, seg := range strings.Split(clean, "/") {
		if seg == ".git" {
			return ""
		}
	}
	return clean
}

// dirExists reports a plain directory presence (worktree liveness probe).
func dirExists(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}

// isBinary applies the content-sniff heuristic (null byte or non-text DetectContentType).
func isBinary(b []byte) bool {
	prefix := b
	if len(prefix) > 512 {
		prefix = prefix[:512]
	}
	if bytes.IndexByte(prefix, 0) >= 0 {
		return true
	}
	return !strings.HasPrefix(http.DetectContentType(prefix), "text/")
}

// handleCreatePipeline creates and queues a pipeline. Validation chain: spec frozen -> feature status
// in {planned,implementing} -> repo attached (B2) -> executor available; side effects: perceive repo
// for its HEAD -> freeze spec/plan/plugin snapshot -> CreatePipeline -> AdvanceFeature
// (planned->implementing, idempotent) -> audit pipeline.create.
// Shard era (spec §9.4 g): the spec/plan snapshot now references the frozen shard of a system
// requirement under that repo — body.system_requirement_id names it explicitly, or the repo's unique
// shard is auto-resolved; features without system requirements (legacy) keep the original feature-level full-spec path.
func (s *Server) handleCreatePipeline(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body struct {
		FeatureID           int64  `json:"feature_id"`
		SpecVersion         int    `json:"spec_version"`
		SystemRequirementID int64  `json:"system_requirement_id"`
		RepoID              int64  `json:"repo_id"`
		BaseBranch          string `json:"base_branch"`
		Executor            string `json:"executor"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// RBAC v2: overlay-granted dispatch is scoped to the feature's project
	if !s.St.Allowed(u, "entity:write") {
		if _, err := s.requireProject(c, "entity:write", s.projectOfFeature(body.FeatureID)); err != nil {
			return err
		}
	}
	if body.FeatureID <= 0 || body.RepoID <= 0 {
		return bodyErr(c, errors.New("feature_id and repo_id are required and must be positive integers"))
	}
	executorName := strings.TrimSpace(body.Executor)
	if executorName == "" {
		executorName = "claude"
	}

	// (0) System-requirement shard resolution (§9.4 g): shard reference + repo consistency checks.
	sr, err := s.resolvePipelineSystemRequirement(body.FeatureID, body.RepoID, body.SystemRequirementID)
	if err != nil {
		return bodyErr(c, err)
	}

	// (1) Spec finalized: only a final version can serve as the dispatch baseline (prevents spec drift mid-run).
	// With a shard reference spec_version may be omitted (latest final version of that shard); the legacy path requires it.
	var specContent string
	specVersion := body.SpecVersion
	if sr != nil {
		if specVersion > 0 {
			var status string
			specContent, status, err = s.St.GetSpecVersion(body.FeatureID, sr.ID, specVersion)
			if err != nil {
				return bodyErr(c, err)
			}
			if status != "final" {
				return bodyErr(c, fmt.Errorf("spec not finalized (feature %d system requirement %d version %d is %q), finalize it before dispatch",
					body.FeatureID, sr.ID, specVersion, status))
			}
		} else {
			specContent, specVersion, err = s.St.LatestFinalSpecShard(body.FeatureID, sr.ID)
			if err != nil {
				return bodyErr(c, fmt.Errorf("system requirement %d has no finalized spec (finalize it or pass the B4 gate first): %v", sr.ID, err))
			}
		}
	} else {
		if specVersion <= 0 {
			return bodyErr(c, errors.New("feature_id, spec_version and repo_id are required and must be positive integers"))
		}
		var status string
		specContent, status, err = s.St.GetSpecVersion(body.FeatureID, 0, specVersion)
		if err != nil {
			return bodyErr(c, err)
		}
		if status != "final" {
			return bodyErr(c, fmt.Errorf("spec not finalized (feature %d version %d is %q), finalize it before dispatch", body.FeatureID, specVersion, status))
		}
	}

	// (2) Feature status: only planned (first dispatch) / implementing (re-run) may create.
	feat, err := s.St.GetFeature(body.FeatureID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	if feat.State != "planned" && feat.State != "implementing" {
		return bodyErr(c, fmt.Errorf("feature state is %s, only planned/implementing can be dispatched", feat.State))
	}

	// Plan snapshot: the runner assembles execution prompts from it; a missing plan is rejected outright.
	// A shard reference takes that shard's plan; without one the feature's latest shard plan is used.
	var planContent string
	if sr != nil {
		planContent, err = s.St.LatestPlan(body.FeatureID, sr.ID)
	} else {
		planContent, err = s.St.LatestPlan(body.FeatureID, 0)
	}
	if err != nil {
		return bodyErr(c, err)
	}

	// (3) Repo attachment (B2): must be among the repos attached to the feature's requirement items.
	repo, err := s.St.GetRepo(body.RepoID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	repoIDs, err := s.St.FeatureRepoIDs(body.FeatureID)
	if err == nil && len(repoIDs) > 0 {
		linked := false
		for _, rid := range repoIDs {
			if rid == body.RepoID {
				linked = true
				break
			}
		}
		if !linked {
			return bodyErr(c, fmt.Errorf("repo %d is not attached to this feature (attached repos: %v)", body.RepoID, repoIDs))
		}
	}
	// TODO(B2): without attachment data only repo existence is checked; tighten once B2 makes attachment mandatory.

	// (3b) Per-repo mutual exclusion (SPEC-AE §4.1 "at most one running pipeline per repo at a
	// time"): 409 when a queued/running pipeline exists — double tabs / double clicks no longer
	// produce two concurrent pipelines (worktree/branch name collisions).
	if active, aerr := s.St.HasActivePipelineForRepo(body.RepoID, 0); aerr != nil {
		return errcode.FailWrap(c, aerr, errcode.INTERNAL_ERROR, aerr)
	} else if active != nil {
		// Coded exit: same-repo mutual exclusion, 409 carrying the active pipeline id.
		return errcode.Fail(c, errcode.PIPELINE_ALREADY_RUNNING, active.ID)
	}

	// (4) Executor availability: reject early when e.g. the CLI is missing, instead of failing right after queueing.
	ex, err := agent.FindExecutor(executorName)
	if err != nil {
		return bodyErr(c, err)
	}
	if ok, reason := ex.Available(); !ok {
		return bodyErr(c, fmt.Errorf("executor %s unavailable: %s", executorName, reason))
	}

	// Side-effect chain: perceive repo (ensure clone + get HEAD) -> freeze snapshots -> create pipeline.
	// No request locale here (bot/executor path): the engine's zh default applies.
	sensed, err := s.SenseRepo(body.RepoID, false, "")
	if err != nil {
		// Only native-chain errors surface here: store sentinels decode
		// through their own code; the untyped remainder (clone/walk
		// failures) stays on the spec 3.1 INTERNAL_ERROR landing. SCV
		// step failures no longer fail SenseRepo — partial success
		// (spec 1.1) embeds them in sensed["scv"] instead.
		if errcode.CodeOf(err) != "" {
			return errcode.Respond(c, err)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// A failed SCV step is invisible to this pipeline: it consumes only the
	// sensed head + the file snapshot, never the structure graph, so one log
	// line and continue. Hidden coupling (spec 1.1): any future stage that
	// consumes the graph MUST check the scv error structure first.
	LogScvStepFailure("agent", body.RepoID, sensed)
	head, _ := sensed["head"].(string)
	if head == "" {
		head = repo.LastHead
	}
	pluginSnapshot, err := s.buildPluginSnapshot()
	if err != nil {
		return bodyErr(c, err)
	}
	baseBranch := strings.TrimSpace(body.BaseBranch)
	if baseBranch == "" {
		baseBranch = repo.DefaultBranch
	}
	p := &model.AgentPipeline{
		FeatureID:           body.FeatureID,
		RepoID:              body.RepoID,
		SystemRequirementID: systemRequirementIDOf(sr),
		SpecVersion:         specVersion,
		SpecSnapshot:        specContent,
		PlanSnapshot:        planContent,
		PluginSnapshot:      pluginSnapshot,
		BaseBranch:          baseBranch,
		BranchName:          agent.BranchName(body.FeatureID),
		Executor:            executorName,
		RepoHead:            head,
		BudgetUSD:           budgetFromSettings(s.St.GetSetting(agent.SettingAgentMaxBudgetUSD)),
		CreatedBy:           u.Name,
	}
	if err := s.St.CreatePipeline(p); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// planned->implementing (idempotent: no-op when already implementing); failure does not roll back
	// the pipeline (the queue entry stays valid). Coded exit: compound success — the pipeline row is
	// already queued, so the advance failure is a server-side partial failure:
	// 500 PIPELINE_STAGE_ADVANCE_FAILED per spec 3.2 (was a bare 409).
	if err := s.St.AdvanceFeature(body.FeatureID, "implementing", u.Name, u.ID); err != nil {
		return errcode.FailWrap(c, err, errcode.PIPELINE_STAGE_ADVANCE_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "pipeline.create", "pipeline", p.ID,
		fmt.Sprintf("feature=%d repo=%d system_requirement=%d executor=%s branch=%s spec=v%d budget=%.2f",
			body.FeatureID, body.RepoID, p.SystemRequirementID, executorName, p.BranchName, p.SpecVersion, p.BudgetUSD))
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": p.ID, "system_requirement_id": p.SystemRequirementID})
}

// resolvePipelineSystemRequirement resolves the system-requirement shard a pipeline references (spec §9.4 g):
// explicit system_requirement_id > auto-resolve of the repo's unique shard; verifies the shard belongs to the feature
// and the repo matches (pipeline.RepoID == system_requirement.RepoID). A feature without system
// requirements returns (nil, nil) — the legacy feature-level full-spec path.
func (s *Server) resolvePipelineSystemRequirement(featureID, repoID, srID int64) (*model.SystemRequirement, error) {
	if srID > 0 {
		sr, err := s.St.GetSystemRequirement(srID)
		if err != nil {
			return nil, fmt.Errorf("system requirement %d not found", srID)
		}
		if sr.FeatureID != featureID {
			return nil, fmt.Errorf("system requirement %d does not belong to feature %d", srID, featureID)
		}
		if sr.RepoID != repoID {
			return nil, fmt.Errorf("repo consistency check failed: system requirement %d is attached to repo %d, which does not match dispatched repo %d",
				srID, sr.RepoID, repoID)
		}
		return sr, nil
	}
	srs, err := s.St.ListSystemRequirements(featureID)
	if err != nil || len(srs) == 0 {
		return nil, nil // legacy: feature has no system requirements, take the full-spec path
	}
	var hit *model.SystemRequirement
	n := 0
	for i := range srs {
		if srs[i].RepoID == repoID {
			hit = &srs[i]
			n++
		}
	}
	switch {
	case n == 0:
		return nil, fmt.Errorf("repo %d has no system requirement shard under feature %d (B4 generates spec per system requirement shard; add system requirements or re-run B4 first)", repoID, featureID)
	case n > 1:
		return nil, fmt.Errorf("repo %d has %d system requirement shards under feature %d, system_requirement_id must be specified explicitly", repoID, featureID, n)
	}
	return hit, nil
}

// systemRequirementIDOf extracts the shard ID (nil-safe; 0 for legacy).
func systemRequirementIDOf(sr *model.SystemRequirement) int64 {
	if sr == nil {
		return 0
	}
	return sr.ID
}

// budgetFromSettings parses agent.max_budget_usd; empty/invalid/non-positive falls back to the default 5
// (same definition as ClaudeExecutor.maxBudgetUSD).
func budgetFromSettings(v string) float64 {
	v = strings.TrimSpace(v)
	if v == "" {
		return defaultPipelineBudgetUSD
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return defaultPipelineBudgetUSD
	}
	return f
}

// pluginSnapshotItem is one entry of the PluginSnapshot JSON. Contract key names are fixed
// (name/source_type/rev/git_url, consumed by T7 runner.parsePluginSnapshot);
// model.PluginItem.GitURL carries json:"-", so the entity cannot be serialized directly — assemble explicitly.
type pluginSnapshotItem struct {
	Name       string `json:"name"`
	SourceType string `json:"source_type"`
	Rev        string `json:"rev"`
	GitURL     string `json:"git_url"`
}

// buildPluginSnapshot freezes a snapshot of enabled plugins: for market/git items the git_url is
// resolved from the registry via RegistryID; local items are local plugin directories (convention
// <DataDir>/agent/plugins/<name>, validated in place at materialization). Any unresolvable item is an error
// — better to fail the create than to dispatch a snapshot doomed to fail materialization in the coding stage.
func (s *Server) buildPluginSnapshot() (string, error) {
	items, err := s.St.EnabledPlugins()
	if err != nil {
		return "", fmt.Errorf("failed to read enabled plugins: %w", err)
	}
	regs, err := s.St.ListRegistries()
	if err != nil {
		return "", fmt.Errorf("failed to read plugin registry: %w", err)
	}
	regURL := make(map[int64]string, len(regs))
	for _, r := range regs {
		regURL[r.ID] = r.GitURL
	}
	out := make([]pluginSnapshotItem, 0, len(items)) // non-nil: an empty snapshot serializes as []
	for _, it := range items {
		url := ""
		switch it.SourceType {
		case "market", "git":
			url = regURL[it.RegistryID]
			if url == "" {
				return "", fmt.Errorf("registry(%d) of plugin %s is not registered or was deleted, cannot resolve git_url", it.RegistryID, it.Name)
			}
			if it.Rev == "" {
				return "", fmt.Errorf("plugin %s (%s entry) missing rev pin", it.Name, it.SourceType)
			}
		case "local":
			url = filepath.Join(s.DataDir, "agent", "plugins", it.Name)
		default:
			return "", fmt.Errorf("plugin %s source type %q unsupported (must be market|git|local)", it.Name, it.SourceType)
		}
		out = append(out, pluginSnapshotItem{
			Name: it.Name, SourceType: it.SourceType, Rev: it.Rev, GitURL: url,
		})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("failed to serialize plugin snapshot: %w", err)
	}
	return string(b), nil
}

// handlePipelineAction: run control: pause (running->paused) / resume (paused->queued,
// CLI session preserved) / retry (paused|failed->queued; a failed retry is a fresh execution with the session cleared) /
// cancel (non-terminal->cancelled). State mismatch (store conditional-update guard) -> 409.
func (s *Server) handlePipelineAction(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetPipeline(id); err != nil {
		return pipelineErr(c, err)
	}
	switch strings.TrimSpace(body.Action) {
	case "pause":
		if err := s.St.PausePipeline(id); err != nil {
			return s.conflictErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "pipeline.pause", "pipeline", id, "")
	case "resume", "retry":
		if err := s.St.ResumePipelineToQueued(id); err != nil {
			return s.conflictErr(c, err)
		}
		auditAction := "pipeline.resume"
		if body.Action == "retry" {
			auditAction = "pipeline.retry"
		}
		s.St.Audit(u.ID, u.Name, auditAction, "pipeline", id, body.Action)
	case "cancel":
		if err := s.St.CancelPipeline(id); err != nil {
			return s.conflictErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "pipeline.cancel", "pipeline", id, "")
	default:
		return bodyErr(c, fmt.Errorf("unsupported action %q (must be pause|resume|cancel|retry)", body.Action))
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handlePipelineReview: manual review gate: approve -> pipeline success + feature advances
// to in_test; reject -> pipeline terminal rejected (re-run = new pipeline, history kept).
//
// Ordering (Review before Advance): ReviewPipeline's guard (waiting_review
// only) is a strict conditional update, while AdvanceFeature is idempotent and lenient (no-op when
// already in_test) — commit the human verdict first, then advance the state; the remaining failure
// window is only "Review committed but feature not advanced", which a manual advance can fix; the
// reverse order could leave the feature in_test with an unapproved pipeline — a worse inconsistency.
func (s *Server) handlePipelineReview(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		Approve bool   `json:"approve"`
		Comment string `json:"comment"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if !body.Approve && strings.TrimSpace(body.Comment) == "" {
		return bodyErr(c, errors.New("rejection requires a comment"))
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	if err := s.St.ReviewPipeline(id, body.Approve, body.Comment, u.Name); err != nil {
		return s.conflictErr(c, err)
	}
	if body.Approve {
		if err := s.St.AdvanceFeature(p.FeatureID, "in_test", u.Name, u.ID); err != nil {
			// Coded exit: compound success — the review verdict is committed, only
			// the feature advance failed: 500 PIPELINE_STAGE_ADVANCE_FAILED per
			// spec 3.2 (was a bare 409).
			return errcode.FailWrap(c, err, errcode.PIPELINE_STAGE_ADVANCE_FAILED, err)
		}
	}
	verdict := "approve"
	if !body.Approve {
		verdict = "reject"
	}
	s.St.Audit(u.ID, u.Name, "pipeline.review", "pipeline", id, verdict+" "+body.Comment)
	return c.JSON(fiber.Map{"ok": true})
}

// handlePipelineBackfill backfills a pipeline test report into feature artifacts (key test_report,
// idempotent overwrite) for consumption by the B6 test/acceptance side.
func (s *Server) handlePipelineBackfill(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	if strings.TrimSpace(p.TestReport) == "" {
		return bodyErr(c, errors.New("pipeline has no test report yet, cannot backfill"))
	}
	if err := s.St.SetFeatureArtifact(p.FeatureID, "test_report", p.TestReport); err != nil {
		// Coded exit: spec 3.2 lands the artifact write failure here (500).
		return errcode.FailWrap(c, err, errcode.PIPELINE_STAGE_ADVANCE_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "pipeline.backfill", "pipeline", id,
		fmt.Sprintf("feature=%d test_report", p.FeatureID))
	return c.JSON(fiber.Map{"ok": true})
}

// pipelineErr maps pipeline read errors: not-found -> 404, anything else -> 500.
func pipelineErr(c *fiber.Ctx, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		// Coded exit: keep the errors.Is branch during migration (spec 4.4).
		return errcode.FailWrap(c, err, errcode.PIPELINE_NOT_FOUND)
	}
	return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
}

// conflictErr maps a conditional-update (state guard) failure to coded
// exits: not found → 404 PIPELINE_NOT_FOUND; a state mismatch arrives as a
// sentinel-wrapped store error (store.ErrPipelineStateInvalid carrying the
// live status and expected-set wording) and is decoded through the startup
// sentinel binding, so the 409 keeps the store guard's authoritative message;
// anything else falls back to INTERNAL_ERROR. The provisional caller-side
// expect literals were retired with the T7 sentinel upgrade (spec 8-P1.2).
func (s *Server) conflictErr(c *fiber.Ctx, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		// Coded exit: keep the errors.Is branch during migration (spec 4.4).
		return errcode.FailWrap(c, err, errcode.PIPELINE_NOT_FOUND)
	}
	if errors.Is(err, store.ErrPipelineStateInvalid) {
		// Sentinel decode: code/status from the registry binding, message
		// from the store guard's English wording.
		return errcode.Respond(c, err)
	}
	return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
}

// ---------- Executors ----------

// handleExecutors: executor list + availability probe. Note Available() actually probes the CLI
// (LookPath + --version, worst case ~10s per executor); this is a low-frequency admin endpoint.
func (s *Server) handleExecutors(c *fiber.Ctx) error {
	out := make([]fiber.Map, 0)
	for _, ex := range agent.Executors() {
		ok, reason := ex.Available()
		out = append(out, fiber.Map{"name": ex.Name(), "available": ok, "reason": reason})
	}
	return c.JSON(out)
}

// ---------- Plugin registry ----------

func (s *Server) handlePluginRegistries(c *fiber.Ctx) error {
	list, err := s.St.ListRegistries()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleCreatePluginRegistry registers a plugin source (marketplace/git whitelist entry).
func (s *Server) handleCreatePluginRegistry(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body struct {
		Name   string `json:"name"`
		GitURL string `json:"git_url"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	body.Name, body.GitURL = strings.TrimSpace(body.Name), strings.TrimSpace(body.GitURL)
	if body.Name == "" || body.GitURL == "" {
		return bodyErr(c, errors.New("name and git_url are required"))
	}
	r := &model.PluginRegistry{Name: body.Name, GitURL: body.GitURL, AddedBy: u.Name}
	if err := s.St.CreateRegistry(r); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "registry.add", "plugin_registry", r.ID, r.Name+" "+r.GitURL)
	return c.Status(fiber.StatusCreated).JSON(r)
}

func (s *Server) handleDeletePluginRegistry(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.findRegistry(id); err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_REGISTRY_NOT_FOUND)
	}
	if err := s.St.DeleteRegistry(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "registry.delete", "plugin_registry", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// cloneRegistryTemp clones a registry source into a throwaway temp dir and returns its path
// (the caller owns os.RemoveAll). The dir name comes from os.MkdirTemp — refresh previously used
// the fixed name <DataDir>/tmp/registry-<id>, and after install started reusing the same rev-resolution
// logic, concurrent triggers would collide; switched to a unique temp dir (also fixes the deferred minor from an earlier review).
func (s *Server) cloneRegistryTemp(reg *model.PluginRegistry) (string, error) {
	base := filepath.Join(s.DataDir, "tmp")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", fmt.Errorf("failed to create temp directory: %w", err)
	}
	tmp, err := os.MkdirTemp(base, fmt.Sprintf("registry-%d-", reg.ID))
	if err != nil {
		return "", fmt.Errorf("failed to create temp directory: %w", err)
	}
	// CloneOrPull treats "directory exists" as an existing clone and takes the Pull branch, so the
	// pre-created empty MkdirTemp dir would be misdetected; use MkdirTemp only for a unique name, then remove it and let a fresh clone run.
	_ = os.Remove(tmp)
	if err := gitutil.CloneOrPull(tmp, reg.GitURL, ""); err != nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("failed to clone registry source: %w", err)
	}
	return tmp, nil
}

// resolveRegistryHead clones a registry source and returns the commit hash of its current HEAD,
// so installs can resolve rev="HEAD"/empty into a reproducible pin. Failure handling matches the
// refresh clone (502 semantics, mapped by the caller).
func (s *Server) resolveRegistryHead(reg *model.PluginRegistry) (string, error) {
	tmp, err := s.cloneRegistryTemp(reg)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	hash, err := gitutil.HeadHash(tmp)
	if err != nil {
		return "", fmt.Errorf("failed to resolve registry HEAD: %w", err)
	}
	return hash, nil
}

// ensureDefaultSDDPlugin seeds the default SDD plugin (2026-11-19 ruling): obra/superpowers
// carries the spec→plan→implement workflow skills; every fresh instance ships it installed and
// enabled, so dispatch snapshots pin its rev and the executor runs the SDD methodology. Best-effort
// at boot — an offline host warns and retries on the next start (a present-but-disabled item is
// never re-enabled: disabling in the plugin center is a durable admin decision).
func (s *Server) ensureDefaultSDDPlugin() {
	const name = "superpowers"
	if existing, err := s.St.GetPluginByName(name); err == nil {
		if existing.Enabled {
			return // already installed and on
		}
		logx.Component(logx.ComponentServer).Info("default SDD plugin present but disabled; keeping the admin decision")
		return
	}
	// Find-or-create by name (review 2026-11-19): a name column without a unique index must not
	// accumulate one duplicate registry row per failed offline boot.
	reg := &model.PluginRegistry{Name: name, GitURL: "https://github.com/obra/" + name, AddedBy: "system"}
	created := false
	if existing, ferr := s.St.FindRegistryByName(name); ferr == nil && existing != nil {
		reg = existing
	} else if err := s.St.CreateRegistry(reg); err != nil {
		logx.Component(logx.ComponentServer).Warn(fmt.Sprintf("default SDD plugin registry seed failed (retry on next start): %v", err))
		return
	} else {
		created = true
	}
	_ = created
	rev, err := s.resolveRegistryHead(reg)
	if err != nil {
		logx.Component(logx.ComponentServer).Warn(fmt.Sprintf("default SDD plugin rev resolution failed (offline? retry on next start): %v", err))
		return
	}
	item := &model.PluginItem{Name: name, RegistryID: reg.ID, SourceType: "git", Rev: rev, Enabled: true, InstalledBy: "system"}
	if err := s.St.UpsertPlugin(item); err != nil {
		logx.Component(logx.ComponentServer).Warn(fmt.Sprintf("default SDD plugin install failed (retry on next start): %v", err))
		return
	}
	s.St.Audit(0, "system", "plugin.install", "plugin", item.ID, fmt.Sprintf("%s(git) rev=%s [default SDD seed]", name, rev))
	logx.Component(logx.ComponentServer).Info(fmt.Sprintf("default SDD plugin installed: %s@%s", name, rev))
}

// resolvePluginRev normalizes the rev pin of market/git plugins: empty or "HEAD" resolves to the
// real hash of the owning registry's current HEAD (storing "HEAD" verbatim would drift with upstream
// pushes, making the pin irreproducible); any other rev (hash/tag) is returned as-is.
func (s *Server) resolvePluginRev(reg *model.PluginRegistry, rev string) (string, error) {
	rev = strings.TrimSpace(rev)
	if rev != "" && rev != "HEAD" {
		return rev, nil
	}
	return s.resolveRegistryHead(reg)
}

// handleRefreshPluginRegistry clones the registry source and reads .claude-plugin/
// marketplace.json, returning the marketplace catalog (for browsing, nothing persisted). Clones into
// a throwaway temp dir deleted afterwards; clone/read failure -> 502 with cause.
func (s *Server) handleRefreshPluginRegistry(c *fiber.Ctx) error {
	// refresh is read-only browsing (no persistence, no audit); permission check only.
	if _, err := s.require(c, "entity:write"); err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	reg, err := s.findRegistry(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_REGISTRY_NOT_FOUND)
	}
	tmp, err := s.cloneRegistryTemp(reg)
	if err != nil {
		// Coded exit: registry clone is an upstream git dependency, 502 kept.
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	defer os.RemoveAll(tmp)
	data, err := os.ReadFile(filepath.Join(tmp, ".claude-plugin", "marketplace.json"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_MARKETPLACE_INVALID, err)
	}
	var manifest struct {
		Plugins []struct {
			Name        string `json:"name"`
			Version     string `json:"version"`
			Description string `json:"description"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_MARKETPLACE_INVALID, err)
	}
	plugins := make([]fiber.Map, 0, len(manifest.Plugins))
	for _, p := range manifest.Plugins {
		plugins = append(plugins, fiber.Map{
			"name": p.Name, "version": p.Version, "description": p.Description,
		})
	}
	return c.JSON(fiber.Map{"plugins": plugins})
}

// findRegistry locates a registry entry by id (no dedicated Get; matched within the list).
func (s *Server) findRegistry(id int64) (*model.PluginRegistry, error) {
	list, err := s.St.ListRegistries()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, store.ErrNotFound
}

// ---------- Plugin inventory ----------

func (s *Server) handlePlugins(c *fiber.Ctx) error {
	list, err := s.St.ListPlugins()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleInstallPlugin registers a plugin inventory item (idempotent: same name overwrites). market/git
// items need a registered registry_id + rev pin: when rev is empty or "HEAD", the registry is cloned and
// the real hash of its current HEAD is stored (storing "HEAD" verbatim drifts with upstream pushes,
// making the pin irreproducible; a rev that is not a tag name would also fail only at runtime checkout),
// any other rev (hash/tag) is stored as-is; the response echoes the resolved rev. The local-item
// directory convention is <DataDir>/agent/plugins/<name> (validated at materialization); registry_id is
// force-zeroed and rev keeps the caller-supplied semantics (no registry resolution).
func (s *Server) handleInstallPlugin(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body model.PluginItem // GitURL is a json:"-" runtime field, not injected from requests
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		return bodyErr(c, errors.New("name is required"))
	}
	switch body.SourceType {
	case "market", "git":
		if body.RegistryID <= 0 {
			return bodyErr(c, errors.New("market/git plugins must specify registry_id"))
		}
		reg, err := s.findRegistry(body.RegistryID)
		if err != nil {
			return bodyErr(c, fmt.Errorf("registry %d not found", body.RegistryID))
		}
		rev, err := s.resolvePluginRev(reg, body.Rev)
		if err != nil {
			// Coded exit: rev resolution clones the registry, upstream git dep, 502 kept.
			return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
		}
		body.Rev = rev
	case "local":
		body.RegistryID = 0
	default:
		return bodyErr(c, fmt.Errorf("source_type %q unsupported (must be market|git|local)", body.SourceType))
	}
	body.Enabled = true // installed = enabled; disabling goes through PATCH
	body.InstalledBy = u.Name
	// Decide create/update in place (same name = update, same locating rule as UpsertPlugin's name key):
	// 201 for create, 200 for overwrite-update. Install semantics locate by name and ignore any id in the request.
	body.ID = 0
	_, lookupErr := s.St.GetPluginByName(body.Name)
	if lookupErr != nil && !errors.Is(lookupErr, store.ErrNotFound) {
		return errcode.FailWrap(c, lookupErr, errcode.INTERNAL_ERROR, lookupErr)
	}
	if err := s.St.UpsertPlugin(&body); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plugin.install", "plugin", body.ID,
		fmt.Sprintf("%s(%s) rev=%s", body.Name, body.SourceType, body.Rev))
	status := fiber.StatusCreated
	if lookupErr == nil {
		status = fiber.StatusOK // overwrite-update of an existing plugin
	}
	return c.Status(status).JSON(body)
}

// handleTogglePlugin enables/disables a plugin (affects the next pipeline's plugin snapshot).
func (s *Server) handleTogglePlugin(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Existence pre-check: store.Toggle silently succeeds on a missing id (0 rows affected);
	// return an explicit 404 here, consistent with the registry delete semantics.
	if _, err := s.St.GetPlugin(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Coded exit: keep the errors.Is branch during migration (spec 4.4).
			return errcode.FailWrap(c, err, errcode.PLUGIN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.TogglePlugin(id, body.Enabled); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plugin.toggle", "plugin", id,
		fmt.Sprintf("enabled=%v", body.Enabled))
	return c.JSON(fiber.Map{"ok": true})
}

// handleDeletePlugin uninstalls a plugin (inventory removal; snapshots of already-dispatched pipelines are unaffected).
func (s *Server) handleDeletePlugin(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	// Existence pre-check (same as toggle: store.Delete silently succeeds on a missing id).
	if _, err := s.St.GetPlugin(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Coded exit: keep the errors.Is branch during migration (spec 4.4).
			return errcode.FailWrap(c, err, errcode.PLUGIN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.DeletePlugin(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plugin.uninstall", "plugin", id, "")
	return c.JSON(fiber.Map{"ok": true})
}
