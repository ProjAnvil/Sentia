// sense_handlers.go: the sense loop internals, SCV scan jobs/progress and the perception endpoints.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"sentia/internal/codeprofile"
	"sentia/internal/errcode"
	"sentia/internal/execgov"
	"sentia/internal/gitutil"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/scvembed"
	"sentia/internal/scvrun"
	"sentia/internal/sense"
	"sentia/internal/store"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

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
func (s *Server) beginScvExecGov(repoID int64, kind execgov.Kind) (*execgov.Handle, context.Context) {
	policy := execgov.NewSettingsProvider(s.St).Policy(kind)
	handle, err := execgov.NewSupervisor().Begin(execgov.BeginInput{
		Ctx:    context.Background(),
		Kind:   kind,
		RefID:  strconv.FormatInt(repoID, 10),
		Policy: policy,
		Sink:   &store.ExecGovEventSink{St: s.St},
	})
	if err != nil {
		return nil, context.Background()
	}
	policyJSON, _ := json.Marshal(map[string]any{
		"wall_clock_seconds":   int(policy.WallClock.Seconds()),
		"idle_timeout_seconds": int(policy.IdleTimeout.Seconds()),
		"grace_period_seconds": int(policy.GracePeriod.Seconds()),
	})
	now := time.Now().UTC()
	_ = s.St.CreateExecGovRun(&model.ExecGovRun{
		ID:             handle.ID(),
		Kind:           string(kind),
		RefID:          strconv.FormatInt(repoID, 10),
		ProjectID:      s.projectOfRepo(repoID),
		Status:         "running",
		StartedAt:      now,
		LastProgressAt: now,
		Deadline:       now.Add(policy.WallClock),
		PolicyJSON:     string(policyJSON),
	})
	return handle, handle.Context()
}

func (s *Server) emitScvExecGovEvent(handle *execgov.Handle, ev scvrun.Event) {
	if handle == nil {
		return
	}
	handle.Progress(ev.Type)
	_ = handle.Emit("scv", ev.Type, map[string]any{
		"id": ev.ID, "seq": ev.Seq, "stage": ev.Stage, "detail": ev.Detail, "error": ev.Error,
	})
}

func (s *Server) finishScvExecGov(handle *execgov.Handle, stats map[string]any) {
	if handle == nil {
		return
	}
	reason := execgov.ReasonCompleted
	if r, ok := stats["state"].(string); ok && r == "failed" {
		reason = execgov.ReasonFailed
	}
	if hReason := handle.Reason(); hReason != "" {
		reason = hReason
	}
	meta := map[string]any{"state": stats["state"]}
	if msg, ok := stats["error"].(string); ok {
		meta["error"] = msg
	}
	_ = handle.Finish(reason, meta)
	status := "success"
	if reason != execgov.ReasonCompleted {
		status = "failed"
	}
	errMsg, _ := meta["error"].(string)
	_ = s.St.FinishExecGovRun(handle.ID(), status, string(reason), errMsg, meta, nil)
}

func (s *Server) runScvStructure(repoID int64, root string, force bool, lang string) map[string]any {
	if s.scvEmbed != nil && s.scvEmbed.Active() {
		handle, ctx := s.beginScvExecGov(repoID, execgov.KindSCVEmbed)
		stats := s.runScvAgent(ctx, handle, repoID, root, force, lang)
		s.finishScvExecGov(handle, stats)
		return stats
	}
	r := s.scv
	if !r.Available() {
		return map[string]any{"available": false}
	}
	handle, ctx := s.beginScvExecGov(repoID, execgov.KindSCVSubprocess)
	stats := s.runScvSubprocess(ctx, handle, r, repoID, root, force, func(ev scvrun.Event) {
		s.handleScvEvent(repoID, ev)
		s.emitScvExecGovEvent(handle, ev)
	})
	s.finishScvExecGov(handle, stats)
	return stats
}

func (s *Server) handleScvEvent(repoID int64, ev scvrun.Event) {
	switch ev.Type {
	case "stage_started":
		s.scanStage(repoID, ev.Stage)
		s.scanJob(repoID, ev.ID)
	case "degraded":
		if reason, _ := ev.Detail["reason"].(string); reason != "" {
			s.scanDegraded(repoID, reason)
		}
	}
}

func (s *Server) runScvSubprocess(ctx context.Context, handle *execgov.Handle, r *scvrun.Runner, repoID int64, root string, force bool, onEvent func(scvrun.Event)) map[string]any {
	res, err := r.Run(ctx, root, fmt.Sprintf("r%d", repoID), force, onEvent)
	if err != nil {
		return map[string]any{
			"available": true, "state": "failed",
			"graph": codeprofile.Exists(r.Home, repoID),
			"error": scvErrorDetail(err),
		}
	}
	stats := map[string]any{
		"available": true, "job": res.JobID, "state": res.State,
		"skipped": res.Skipped, "stages": res.Stages, "analysis_dir": res.AnalysisDir,
		"graph": codeprofile.Exists(r.Home, repoID), "graph_path": codeprofile.Path(r.Home, repoID),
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
func (s *Server) runScvAgent(ctx context.Context, handle *execgov.Handle, repoID int64, root string, force bool, lang string) map[string]any {
	if lang == "" {
		lang = "zh"
	}
	home := s.scvHome()
	res, err := s.scvEmbed.Run(ctx, root, fmt.Sprintf("r%d", repoID), force, lang, func(ev scvrun.Event) {
		s.handleScvEvent(repoID, ev)
		s.emitScvExecGovEvent(handle, ev)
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
	logx.Component(logx.ComponentSense).Error(fmt.Sprintf("%s: scv structure failed for repo %d: %v", scope, repoID, esc))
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
