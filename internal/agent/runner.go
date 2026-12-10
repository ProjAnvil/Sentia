// runner.go implements Runner, the execution-layer orchestration core (SPEC-AE T7): it polls and claims queued pipelines,
// then advances dispatching (repo resolution + worktree + snapshot dispatch) -> coding (plugin materialization +
// executor) -> testing -> reporting (diff stats + push + result backfill), with heartbeats and a pause/cancel
// watchdog throughout; the event stream is persisted via store.AppendEvent.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"sentia/internal/execgov"
	"sentia/internal/gitutil"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

// heartbeatInterval is the heartbeat period; pauseWatchInterval is the pause/cancel watchdog
// polling period.
const (
	heartbeatInterval   = 15 * time.Second
	pauseWatchInterval  = 2 * time.Second
	defaultPollInterval = 5 * time.Second

	// runnerID identifies the claimer for the P0 single executor (not persisted yet, SPEC-AE §4.1).
	runnerID = "sentia-runner-1"
)

// RunStore narrows the runner's store dependency to the methods it actually consumes: production wiring passes
// *store.Store (the compile-time assertion below guarantees the method set fits); tests pass a fake — store.Open
// is unusable in test binaries due to the vec0 migration, and Store fields are unexported so an instance over a
// test database cannot be built directly; the interface is the only controllable injection point (see the task report for design notes).
type RunStore interface {
	ClaimPipeline(runnerID string) (*model.AgentPipeline, error)
	GetPipeline(id int64) (*model.AgentPipeline, error)
	UpdatePipelineStatus(id int64, status, stage, errMsg string) error
	SetPipelineSession(id int64, sessionID string) error
	TouchPipelineHeartbeat(id int64) error
	SavePipelineResult(id int64, testReport, diffStat string, pushed bool) error
	UpsertAutoDefect(runID, caseID int64, title, description, preconditions, steps, expected string) error
	AppendEvent(pipelineID int64, channel, payload string) (int64, error)
	TerminalPipelineIDsBefore(cutoff time.Time, limit int) ([]int64, error)
	GetRepo(id int64) (*model.Repo, error)
	RepoTokenEnc(id int64) (string, error)
	UpdateRepoLocalPath(id int64, localPath string) error
	// GetSetting reads a settings row; the runner consumes it for the effective storage
	// root resolution (storage.dataDir, final review I1) — same settings surface the
	// server side reads.
	GetSetting(key string) string
}

// Compile-time check that the production store satisfies the runner dependency.
var _ RunStore = (*store.Store)(nil)

// Runner is the execution-layer orchestration core: a v1 single executor consuming queued pipelines serially
// (plugin materialization of a pipeline also relies on that seriality — see the premise comment in plugins.go).
type Runner struct {
	St       RunStore // pipeline/event/repo persistence dependency
	Executor Executor // startup fallback when no resolver is wired
	// ResolveExecutor picks the executor named by pipeline.Executor. When
	// nil, Runner keeps the v1 single-executor behavior.
	ResolveExecutor func(name string) (Executor, error)
	Vault           *secrets.Vault   // decrypts repo access tokens; nil = clone/push without auth
	DataDir         string           // startup data root: <DataDir>/agent/{worktrees,plugins} and the storageRoot() fallback
	Interval        time.Duration    // poll interval when idle; <=0 takes 5s
	Policies        execgov.Provider // execution governance provider; nil uses shipped defaults
	EventSink       execgov.EventSink
}

// NewRunner builds a Runner (nil vault clones/pushes without auth).
func NewRunner(st RunStore, ex Executor, vault *secrets.Vault, dataDir string) *Runner {
	return &Runner{
		St: st, Executor: ex, Vault: vault, DataDir: dataDir,
		Interval: defaultPollInterval,
	}
}

// Loop is the claim -> execute -> report main loop; each runOne round wraps a panic recover so one crashing task
// never takes down the loop. Exits when ctx is cancelled.
func (r *Runner) Loop(ctx context.Context) {
	interval := r.Interval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	// Worktree governance (2026-11-22): one sweep at loop start, then hourly on the
	// idle path — terminal worktrees past their retention window get removed.
	r.sweepWorktrees()
	lastSweep := time.Now()
	for {
		if ctx.Err() != nil {
			return
		}
		if time.Since(lastSweep) > time.Hour {
			r.sweepWorktrees()
			lastSweep = time.Now()
		}
		p, err := r.St.ClaimPipeline(runnerID)
		if err != nil {
			logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] claim pipeline failed: %v", err))
		} else if p != nil {
			r.runClaimed(ctx, p)
			continue // try claiming the next one immediately (more may be queued)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// RunOnce runs one claim round and exits (cmd `agent --once` mode, for tests/smoke runs): claims one
// queued pipeline; when claimed, executes it fully (with panic recover) and returns true; no task or
// failed claim returns false. Shares runnerID with Loop, so two processes never double-claim one pipeline.
func (r *Runner) RunOnce(ctx context.Context) bool {
	p, err := r.St.ClaimPipeline(runnerID)
	if err != nil {
		logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] claim pipeline failed: %v", err))
		return false
	}
	if p == nil {
		return false
	}
	r.runClaimed(ctx, p)
	return true
}

// runClaimed wraps one execution round with panic recovery: a panic lands as failed + a system event.
func (r *Runner) runClaimed(ctx context.Context, p *model.AgentPipeline) {
	defer func() {
		if rec := recover(); rec != nil {
			logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] pipeline %d panic: %v\n%s", p.ID, rec, debug.Stack()))
			msg := fmt.Sprintf("runner panic: %v", rec)
			_ = r.St.UpdatePipelineStatus(p.ID, "failed", "", msg)
			r.emit(p.ID, "system", msg, nil)
		}
	}()
	if err := r.runOne(ctx, p); err != nil {
		logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] pipeline %d execution failed: %v", p.ID, err))
	}
}

// runOne orchestrates the full execution of a single pipeline (test entry point). Any stage failure: persist
// failed + current stage + Error + system event and return the error; when the pause/cancel watchdog cancels ctx,
// respect the status already written by the API (no overwrite), emit a system event, and return nil.
func (r *Runner) runOne(ctx context.Context, p *model.AgentPipeline) (retErr error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// Per-pipeline executor selection: the pipeline row freezes the engine
	// chosen at dispatch time. Without a resolver, keep the startup executor.
	// Resolve before the governance/watchdog goroutines launch so they observe
	// the final executor (no data race on ex). The fail/yield closures are
	// defined later, so a resolution error persists failed status inline here.
	ex := r.Executor
	if r.ResolveExecutor != nil && p.Executor != "" {
		resolved, err := r.ResolveExecutor(p.Executor)
		if err != nil {
			wrapped := fmt.Errorf("executor %s: %w", p.Executor, err)
			_ = r.St.UpdatePipelineStatus(p.ID, "failed", "dispatching", wrapped.Error())
			r.emit(p.ID, "system", "执行失败(dispatching): "+wrapped.Error(), nil)
			return wrapped
		}
		ex = resolved
	}

	stage := "dispatching"
	govPolicy := execgov.DefaultConfig().Policy(execgov.KindAgentRun)
	if r.Policies != nil {
		govPolicy = r.Policies.Policy(execgov.KindAgentRun)
	}
	gov, govErr := execgov.NewSupervisor().Begin(execgov.BeginInput{
		Ctx:    ctx,
		Kind:   execgov.KindAgentRun,
		RefID:  strconv.FormatInt(p.ID, 10),
		Policy: govPolicy,
		Sink:   r.EventSink,
		OnTerminate: func(reason execgov.Reason, cause error) {
			ex.Interrupt(p.ID)
			if cause == nil {
				cause = errors.New(string(reason))
			}
			cancel(cause)
		},
	})
	if govErr != nil {
		return govErr
	}
	govStore, _ := r.St.(ExecGovRunStore)
	if govStore != nil {
		policyJSON, _ := json.Marshal(map[string]any{
			"wall_clock_seconds":   int(govPolicy.WallClock.Seconds()),
			"idle_timeout_seconds": int(govPolicy.IdleTimeout.Seconds()),
			"grace_period_seconds": int(govPolicy.GracePeriod.Seconds()),
		})
		now := time.Now().UTC()
		_ = govStore.CreateExecGovRun(&model.ExecGovRun{
			ID:             gov.ID(),
			Kind:           string(execgov.KindAgentRun),
			RefID:          strconv.FormatInt(p.ID, 10),
			Status:         "running",
			StartedAt:      now,
			LastProgressAt: now,
			Deadline:       now.Add(govPolicy.WallClock),
			PolicyJSON:     string(policyJSON),
		})
	}
	defer func() {
		reason := gov.Reason()
		if reason == "" {
			if retErr == nil {
				reason = execgov.ReasonCompleted
			} else {
				reason = execgov.ReasonFailed
			}
		}
		meta := map[string]any{"stage": stage}
		if retErr != nil {
			meta["error"] = retErr.Error()
		}
		_ = gov.Finish(reason, meta)
		if govStore != nil {
			status := "success"
			if reason != execgov.ReasonCompleted {
				status = "failed"
			}
			errMsg := ""
			if retErr != nil {
				errMsg = retErr.Error()
			}
			_ = govStore.FinishExecGovRun(gov.ID(), status, string(reason), errMsg, meta, nil)
		}
	}()
	emit := func(channel, text string, data map[string]any) {
		r.emit(p.ID, channel, text, data)
		gov.Progress(text)
		if govStore != nil {
			_ = govStore.TouchExecGovRunProgress(gov.ID())
		}
		_ = gov.Emit(channel, text, data)
	}
	// interrupted handles the exit after ctx cancellation: paused/cancelled already written by the API are not
	// overwritten, only an event is emitted; other cancellations (e.g. runner shutdown) persist failed so the pipeline
	// cannot be stuck running with nobody owning it.
	interrupted := func(err error) error {
		if cur, gerr := r.St.GetPipeline(p.ID); gerr == nil &&
			(cur.Status == "paused" || cur.Status == "cancelled") {
			emit("system", "流水线已"+statusWord(cur.Status)+",runner 中断执行", nil)
			return nil
		}
		_ = r.St.UpdatePipelineStatus(p.ID, "failed", stage, "runner 中断: "+err.Error())
		emit("system", "runner 中断("+stage+"): "+err.Error(), nil)
		return fmt.Errorf("pipeline %d stage %s cancelled: %w", p.ID, stage, err)
	}
	// yield re-checks execution eligibility before every stage transition and terminal write: if the API already set
	// paused/cancelled in the DB (not relying on ctx — a pause may land inside the watchdog's 2s polling window,
	// or in the reporting tail after the last ctx observation point), or ctx is already cancelled,
	// stop=true and finish with interrupted semantics (never overwrite the stored status; emit a system event).
	yield := func(cause error) (stop bool, retErr error) {
		if cur, gerr := r.St.GetPipeline(p.ID); gerr == nil &&
			(cur.Status == "paused" || cur.Status == "cancelled") {
			emit("system", "流水线已"+statusWord(cur.Status)+",runner 中断执行", nil)
			return true, nil
		}
		if ctx.Err() != nil {
			if cause == nil {
				cause = ctx.Err()
			}
			return true, interrupted(cause)
		}
		return false, nil
	}
	// fail is the unified error exit: before writing failed, re-check via yield (paused/cancelled or ctx
	// cancelled -> no overwrite, interrupted semantics), otherwise persist failed + a system event.
	fail := func(err error) error {
		if stop, yerr := yield(err); stop {
			return yerr
		}
		_ = r.St.UpdatePipelineStatus(p.ID, "failed", stage, err.Error())
		emit("system", "执行失败("+stage+"): "+err.Error(), nil)
		return fmt.Errorf("pipeline %d stage %s failed: %w", p.ID, stage, err)
	}

	// heartbeat goroutine: periodically refreshes heartbeat_at; stops when runOne returns.
	// Each tick also snapshots the worktree's live change set (2026-11-22): when the file
	// COUNT changed since the last snapshot, a system "files" event lands in the stream —
	// the progress view and audit trail see what the agent touched without waiting for
	// the reporting stage's committed diff_stat.
	hbStop, hbDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(hbDone)
		tick := time.NewTicker(heartbeatInterval)
		defer tick.Stop()
		lastCount := -1
		for {
			select {
			case <-hbStop:
				return
			case <-tick.C:
				_ = r.St.TouchPipelineHeartbeat(p.ID)
				r.snapshotFiles(p, &lastCount)
			}
		}
	}()
	defer func() { close(hbStop); <-hbDone }()

	// pause/cancel watchdog: polls the stored status; on paused/cancelled it interrupts the executor
	// and cancels ctx (the API-side PausePipeline/CancelPipeline has already written the status).
	wdStop, wdDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(wdDone)
		tick := time.NewTicker(pauseWatchInterval)
		defer tick.Stop()
		for {
			select {
			case <-wdStop:
				return
			case <-tick.C:
				cur, err := r.St.GetPipeline(p.ID)
				if err != nil {
					continue
				}
				if cur.Status == "paused" || cur.Status == "cancelled" {
					ex.Interrupt(p.ID)
					cancel(nil)
					return
				}
			}
		}
	}()
	defer func() { close(wdStop); <-wdDone }()

	// ---------- dispatching ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	r.setStage(p, "dispatching", "dispatching")
	emit("dispatch", "已认领流水线,开始下发", map[string]any{
		"feature_id": p.FeatureID, "repo_id": p.RepoID, "branch": p.BranchName,
	})

	if ok, reason := ex.Available(); !ok {
		return fail(fmt.Errorf("executor %s unavailable: %s", ex.Name(), reason))
	}
	if p.BranchName == "" {
		return fail(fmt.Errorf("pipeline missing branch_name"))
	}
	repo, err := r.St.GetRepo(p.RepoID)
	if err != nil {
		return fail(fmt.Errorf("read repo %d: %w", p.RepoID, err))
	}
	localPath, err := r.repoLocalPath(repo)
	if err != nil {
		return fail(err)
	}
	// Reuse the worktree directory when it exists (re-dispatch of paused->resume / failed->retry: the directory
	// and branch are kept per ADR 0005 semantics; AddWorktree errors on an existing directory, so re-dispatch
	// would always explode without reuse); also skip the baseline checkout — resuming means continuing from the
	// paused/failed scene, not pulling back to the baseline. Spec/plan snapshot rewrites + CommitAll are idempotent (no-op on unchanged content).
	// WorktreePath(storageRoot(), id) keeps the runner's layout identical to what the
	// server-side workbench reads (agent.WorktreePath) — a storage.dataDir migration
	// relocates both at once. (Previously this joined the startup DataDir directly,
	// which diverged from the server's storageRoot()-based reads after a migration.)
	wtDir := WorktreePath(r.storageRoot(), p.ID)
	var wt *Worktree
	reused := false
	if fi, serr := os.Stat(wtDir); serr == nil && fi.IsDir() {
		wt, reused = &Worktree{Dir: wtDir, Branch: p.BranchName}, true
	} else {
		// Check out the baseline first when the baseline branch differs from the current HEAD (worktree branches off the baseline HEAD).
		if p.BaseBranch != "" {
			cur, berr := gitCurrentBranch(localPath)
			if berr != nil {
				return fail(berr)
			}
			if cur != p.BaseBranch {
				if _, err := runGit(localPath, "checkout", p.BaseBranch); err != nil {
					return fail(fmt.Errorf("checkout baseline branch %s: %w", p.BaseBranch, err))
				}
			}
		}
		wt, err = AddWorktree(localPath, p.BranchName, wtDir)
		if err != nil {
			return fail(err)
		}
	}
	// Commit identity is injected by CommitAll via git -c at command level (no shared config written, see worktree.go).
	if err := writeSnapshotFiles(wt.Dir, p); err != nil {
		return fail(err)
	}
	if _, err := CommitAll(wt.Dir, "sentia: 下发 spec 快照"); err != nil {
		return fail(err)
	}
	emit("dispatch", "spec/plan 快照已下发到分支 "+p.BranchName, map[string]any{
		"worktree": wt.Dir, "branch": p.BranchName, "base": p.BaseBranch,
		"worktree_reused": reused,
	})

	// ---------- coding ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	stage = "coding"
	r.setStage(p, "coding", "coding")
	emit("system", "进入 coding 阶段", nil)

	items, err := parsePluginSnapshot(p.PluginSnapshot)
	if err != nil {
		return fail(err)
	}
	plugins, err := MaterializePlugins(filepath.Join(r.DataDir, "agent", "plugins"), items)
	var matErr *MaterializeError
	if errors.As(err, &matErr) && matErr.Plugin == "superpowers" {
		// The default SDD plugin degrades, never blocks (2026-11-19): an offline upstream drops
		// superpowers from this dispatch with a warning event; the run continues on the built-in
		// prompt. Any other plugin materialization still fails the pipeline.
		emit("plugin", "superpowers 物化失败,本次按内置 prompt 继续: "+err.Error(), nil)
		var kept []MaterializedPlugin
		for _, it := range items {
			if it.Name != "superpowers" {
				if mp, merr := MaterializePlugins(filepath.Join(r.DataDir, "agent", "plugins"), []model.PluginItem{it}); merr == nil {
					kept = append(kept, mp...)
				} else {
					return fail(merr)
				}
			}
		}
		plugins = kept
	} else if err != nil {
		return fail(err)
	}
	if len(plugins) > 0 {
		names := make([]string, 0, len(plugins))
		for _, mp := range plugins {
			names = append(names, mp.Name)
		}
		emit("plugin", "插件已物化: "+strings.Join(names, ", "), map[string]any{"plugins": names})
	}

	res, err := ex.Run(ExecInput{
		Ctx:             WithPipelineID(ctx, p.ID), // injected before Run, otherwise Interrupt is a no-op
		Worktree:        wt.Dir,
		SystemPrompt:    buildSystemPrompt(p),
		UserPrompt:      "按 plan 逐任务实施,完成后提交到当前分支(遵循 superpowers SDD 工作流)",
		Plugins:         plugins,
		BudgetUSD:       p.BudgetUSD, // 0 = executor falls back to the setting
		ResumeSessionID: p.SessionID, // non-empty = pause/resume restores the session
		OnEvent:         func(channel, text string, data map[string]any) { emit(channel, text, data) },
		// Persist the session ID the moment it arrives (callback during execution, not waiting for Run to finish) —
		// a resume after pause-during-coding must not lose the session.
		OnSession: func(sessionID string) {
			if err := r.St.SetPipelineSession(p.ID, sessionID); err != nil {
				logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] pipeline %d immediate session persistence failed: %v", p.ID, err))
			}
		},
	})
	if err != nil {
		return fail(err) // fail yields first: paused/cancelled/ctx-cancelled never land as failed
	}
	if res.SessionID != "" {
		if err := r.St.SetPipelineSession(p.ID, res.SessionID); err != nil {
			return fail(fmt.Errorf("record session ID: %w", err))
		}
	}

	// ---------- testing ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	stage = "testing"
	r.setStage(p, "testing", "testing")
	emit("system", "进入 testing 阶段", nil)

	var report *TestReport
	if cmd := DetectTestCmd(wt.Dir); cmd == "" {
		emit("test", "未探测到测试命令,跳过测试", nil)
		report = &TestReport{Cmd: "", Cases: []TestCase{}}
	} else {
		emit("test", "执行测试: "+cmd, nil)
		report, err = RunTestsWithGovernance(ctx, wt.Dir, func(line string) { emit("test", line, nil) }, r.Policies,
			TestGovernance{Sink: r.EventSink, Store: govStore})
		if err != nil {
			return fail(err) // fail yields first: paused/cancelled/ctx-cancelled never land as failed
		}
	}

	// P1 auto-linkage (sidebar IA spec §11): every failing case of this run dedup-upserts a defect.
	// Hooked right after the report is final so a later reporting-stage failure cannot lose the linkage.
	r.linkAutoDefects(p, report)

	// ---------- reporting ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	stage = "reporting"
	r.setStage(p, "reporting", "reporting")
	emit("system", "进入 reporting 阶段", nil)

	// Backstop-commit uncommitted agent changes (no-op when everything is committed).
	if _, err := CommitAll(wt.Dir, "sentia: agent 变更兜底提交"); err != nil {
		return fail(err)
	}
	stats, err := DiffNumstat(wt.Dir, p.BaseBranch)
	if err != nil {
		return fail(fmt.Errorf("compute diff stats: %w", err))
	}
	// TODO(disk governance): terminal worktrees are not deleted (kept for manual inspection); v1 keeps the directory.
	pushed := false
	if gitutil.IsRemoteURL(repo.URL) {
		token, terr := r.repoToken(repo)
		if terr != nil {
			return fail(terr)
		}
		if err := PushBranch(wt.Dir, repo.URL, token, p.BranchName); err != nil {
			return fail(err)
		}
		pushed = true
	}
	testJSON, err := json.Marshal(report)
	if err != nil {
		return fail(fmt.Errorf("serialize test report: %w", err))
	}
	diffJSON, err := json.Marshal(stats)
	if err != nil {
		return fail(fmt.Errorf("serialize diff stats: %w", err))
	}
	if err := r.St.SavePipelineResult(p.ID, string(testJSON), string(diffJSON), pushed); err != nil {
		return fail(fmt.Errorf("backfill exec result: %w", err))
	}
	// Final re-check before the terminal write: a paused/cancelled landing in the reporting tail (CommitAll/diff/push
	// can take seconds) must not be overwritten by waiting_review.
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	if err := r.St.UpdatePipelineStatus(p.ID, "waiting_review", "reporting", ""); err != nil {
		return fail(fmt.Errorf("transition to waiting_review: %w", err))
	}
	pushWord := "未推送(本地 repo)"
	if pushed {
		pushWord = "已推送到远端"
	}
	emit("system", "执行完成:"+pushWord+",等待人工审核", map[string]any{
		"pushed": pushed, "files": len(stats),
	})
	return nil
}

// snapshotFiles reports the worktree's live change-set size (LiveNumstat, working tree
// + untracked); a changed count emits a system "files" event. Returns -1 when the
// snapshot is unavailable (no worktree yet / git error) so the caller keeps the last
// known count.
func (r *Runner) snapshotFiles(p *model.AgentPipeline, lastCount *int) int {
	wtDir := WorktreePath(r.storageRoot(), p.ID)
	if fi, err := os.Stat(wtDir); err != nil || !fi.IsDir() {
		return -1
	}
	stats, err := LiveNumstat(wtDir, p.BaseBranch)
	if err != nil {
		return -1
	}
	n := len(stats)
	defer func() { *lastCount = n }()
	if n == *lastCount {
		return n
	}
	paths := make([]string, 0, n)
	for i, fs := range stats {
		if i >= 50 { // payload stays bounded; the full list rides GET /pipelines/:id/files
			break
		}
		paths = append(paths, fs.Path)
	}
	r.emit(p.ID, "system", "files", map[string]any{"count": n, "paths": paths})
	return n
}

// sweepWorktrees removes the worktrees of TERMINAL pipelines whose retention window
// (setting agent.worktree_retention_days, default 14; 0 = keep forever) has elapsed.
// Branches survive in the main repo / remote — the worktree directory is a disposable
// checkout. Best-effort: errors log and move on.
func (r *Runner) sweepWorktrees() {
	days := 14
	if v := r.St.GetSetting("agent.worktree_retention_days"); v != "" {
		if d, err := strconv.Atoi(v); err == nil && d >= 0 {
			days = d
		}
	}
	if days == 0 {
		return // retention disabled: worktrees stay for manual inspection
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days)
	ids, err := r.St.TerminalPipelineIDsBefore(cutoff, 200)
	if err != nil {
		logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] worktree sweep query failed: %v", err))
		return
	}
	for _, id := range ids {
		// Executor transcripts (pause/resume state) are disposable too; they
		// live outside the git worktrees so removing them never touches a diff.
		_ = os.Remove(wocaTranscriptPath(ExecutorTranscriptDir(r.DataDir), id))
		wtDir := WorktreePath(r.storageRoot(), id)
		if fi, err := os.Stat(wtDir); err != nil || !fi.IsDir() {
			continue
		}
		if err := RemoveWorktree(&Worktree{Dir: wtDir}, true); err != nil {
			logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] worktree sweep: remove %s: %v", wtDir, err))
			continue
		}
		logx.Component(logx.ComponentAgent).Info(fmt.Sprintf("[runner] worktree sweep: removed terminal pipeline %d worktree (retention %dd)", id, days))
	}
}

// storageRoot resolves the runner's effective storage root (final review I1): the
// storage.dataDir setting (a non-empty ABSOLUTE path) wins over the startup DataDir.
// This is a minimal mirror of server.resolveStorageRoot — that one is package-private
// and the server package imports this one, so sharing it directly would be an import
// cycle; keep the two in sync when the resolution rules change. Without it the runner
// kept joining the startup DataDir for remote-repo clones while the server, after a
// storage migration, read and wrote the new root — the rows' local_path flipped
// between the two roots on every alternated scan.
func (r *Runner) storageRoot() string {
	if v := r.St.GetSetting("storage.dataDir"); v != "" && filepath.IsAbs(v) {
		return v
	}
	return r.DataDir
}

// repoLocalPath resolves a repo's local working-copy path (semantics mirror server.repoLocalPath without
// depending back on the server package): a non-remote URL is itself a local path (existing LocalPath wins);
// a remote repo ignores the DB LocalPath and always CloneOrPulls into <storageRoot()>/repos/<repoID> then
// writes back — the effective root follows the storage.dataDir setting so agent-mode and the server land
// remote copies under the same tree (see storageRoot), and short-circuiting on the first-cloned LocalPath
// would freeze the baseline forever (every pipeline dispatch must see the remote's latest HEAD).
func (r *Runner) repoLocalPath(repo *model.Repo) (string, error) {
	if !gitutil.IsRemoteURL(repo.URL) {
		if repo.LocalPath != "" {
			return repo.LocalPath, nil
		}
		return repo.URL, nil
	}
	dir := filepath.Join(r.storageRoot(), "repos", strconv.FormatInt(repo.ID, 10))
	token, err := r.repoToken(repo)
	if err != nil {
		return "", err
	}
	if err := gitutil.CloneOrPull(dir, repo.URL, token); err != nil {
		return "", fmt.Errorf("clone/update repo %d(%s): %w", repo.ID, repo.URL, err)
	}
	if err := r.St.UpdateRepoLocalPath(repo.ID, dir); err != nil {
		return "", fmt.Errorf("write back repo %d local path: %w", repo.ID, err)
	}
	return dir, nil
}

// repoToken decrypts a repo's access token; a missing Vault or ciphertext returns an empty string (treated as
// unauthenticated); decryption failure is an error.
func (r *Runner) repoToken(repo *model.Repo) (string, error) {
	if r.Vault == nil {
		return "", nil
	}
	enc, err := r.St.RepoTokenEnc(repo.ID)
	if err != nil {
		return "", fmt.Errorf("read repo %d token: %w", repo.ID, err)
	}
	if enc == "" {
		return "", nil
	}
	token, err := r.Vault.Decrypt(enc)
	if err != nil {
		return "", fmt.Errorf("decrypt repo %d token: %w", repo.ID, err)
	}
	return token, nil
}

// setStage advances the pipeline status; a write failure is only logged, not blocking (subsequent steps will
// surface DB-level faults as proper errors).
func (r *Runner) setStage(p *model.AgentPipeline, status, stage string) {
	if err := r.St.UpdatePipelineStatus(p.ID, status, stage, ""); err != nil {
		logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] pipeline %d status advance to %s/%s failed: %v", p.ID, status, stage, err))
	}
}

// emit appends one pipeline event (payload shaped like {"text":...,"data":...}); a failed event write
// never blocks the main flow.
func (r *Runner) emit(pipelineID int64, channel, text string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	payload, err := json.Marshal(map[string]any{"text": text, "data": data})
	if err != nil {
		payload = []byte(fmt.Sprintf(`{"text":%q,"data":{}}`, text))
	}
	if _, err := r.St.AppendEvent(pipelineID, channel, string(payload)); err != nil {
		logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] pipeline %d write %s event failed: %v", pipelineID, channel, err))
	}
}

// linkAutoDefects upserts one defect per failing case of the run's test report (P1 auto-linkage,
// sidebar IA spec §11): dedup key (pipeline_run_id, test_case_id) with create / verified-reopen /
// no-op semantics implemented by Store.UpsertAutoDefect. Runtime go-test cases carry no test_cases
// row, so caseID=0 and the deterministic title built from the case name discriminates them within
// the run. Best-effort: a linkage error is logged and never fails the pipeline; a nil store/report
// guard keeps the path safe for reduced wiring. No reproduction fields exist on a parsed test case,
// so the three reproduction segments stay empty (the run context goes into the description).
// The summary event counts only upserts that returned nil (a dedup no-op also counts: the failure
// was absorbed by an existing row) — attempted-but-failed linkages are excluded so the event never
// overstates what actually landed.
func (r *Runner) linkAutoDefects(p *model.AgentPipeline, report *TestReport) {
	if r.St == nil || report == nil {
		return
	}
	linked := 0
	for _, c := range report.Cases {
		if c.Result != "fail" {
			continue
		}
		title := "[自动] 用例 " + c.Name + " 失败"
		desc := fmt.Sprintf("流水线 #%d 测试阶段用例失败(耗时 %s)", p.ID, c.Duration)
		if err := r.St.UpsertAutoDefect(p.ID, 0, title, desc, "", "", ""); err != nil {
			logx.Component(logx.ComponentAgent).Error(fmt.Sprintf("[runner] pipeline %d auto defect %q failed: %v", p.ID, c.Name, err))
			continue
		}
		linked++
	}
	if linked > 0 {
		r.emit(p.ID, "test", fmt.Sprintf("已自动联动缺陷 %d 条", linked), nil)
	}
}

// writeSnapshotFiles writes the frozen spec/plan snapshots into the worktree's sentia/ directory
// (spec-v{N}.md and plan.md) for executor and human review.
func writeSnapshotFiles(wtDir string, p *model.AgentPipeline) error {
	dir := filepath.Join(wtDir, "sentia")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	spec := filepath.Join(dir, fmt.Sprintf("spec-v%d.md", p.SpecVersion))
	if err := os.WriteFile(spec, []byte(p.SpecSnapshot), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", spec, err)
	}
	plan := filepath.Join(dir, "plan.md")
	if err := os.WriteFile(plan, []byte(p.PlanSnapshot), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", plan, err)
	}
	return nil
}

// statusWord turns paused/cancelled into event wording.
func statusWord(status string) string {
	if status == "cancelled" {
		return "取消"
	}
	return "暂停"
}

// gitCurrentBranch returns the branch name of dir's current HEAD (detached HEAD is an error).
func gitCurrentBranch(dir string) (string, error) {
	out, err := runGit(dir, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read %s current branch: %w", dir, err)
	}
	return strings.TrimSpace(out), nil
}

// snapshotPlugin is one entry of the PluginSnapshot JSON. Contract (progress.md): the snapshot is the JSON of
// []model.PluginItem; the GitURL of market/git items (json:"-" on the entity, absent from standard serialization)
// is written into the snapshot under the git_url key, resolved via the registry by T9 at pipeline creation.
type snapshotPlugin struct {
	Name       string `json:"name"`
	SourceType string `json:"source_type"`
	Rev        string `json:"rev"`
	GitURL     string `json:"git_url"`
}

// parsePluginSnapshot parses the snapshot JSON; empty string/null returns an empty slice.
func parsePluginSnapshot(raw string) ([]model.PluginItem, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return nil, nil
	}
	var snaps []snapshotPlugin
	if err := json.Unmarshal([]byte(s), &snaps); err != nil {
		return nil, fmt.Errorf("parse plugin_snapshot: %w", err)
	}
	items := make([]model.PluginItem, 0, len(snaps))
	for _, sp := range snaps {
		items = append(items, model.PluginItem{
			Name: sp.Name, SourceType: sp.SourceType, Rev: sp.Rev, GitURL: sp.GitURL,
		})
	}
	return items, nil
}

// runnerPreamble is the fixed preamble sent to the executor: role + safety constraints.
const runnerPreamble = "你是 Sentia 派出的编码 agent,在一个独立的 worktree 分支上完成功能开发任务。" +
	"约束:仅修改当前分支检出目录内的文件;不要切换分支、不要执行 push、不要改动 git 远端配置;" +
	"严格按 spec 与 plan 实施;完成后把全部变更提交到当前分支。" +
	"当 superpowers 插件可用时,遵循其 SDD 工作流执行(spec 为事实来源,按 plan 逐任务实施,实现前先写测试)。"

// buildSystemPrompt assembles the executor SystemPrompt: preamble + full spec + full plan.
// TODO(P1): inject repo API context (knotapi.ListAPIsByGroupIDs, when the feature is linked to
// repo_groups); v1 does not wire knotapi, placeholder kept.
func buildSystemPrompt(p *model.AgentPipeline) string {
	var b strings.Builder
	b.WriteString(runnerPreamble)
	b.WriteString("\n\n# Spec(v")
	b.WriteString(strconv.Itoa(p.SpecVersion))
	b.WriteString(")\n\n")
	b.WriteString(p.SpecSnapshot)
	b.WriteString("\n\n# Plan\n\n")
	b.WriteString(p.PlanSnapshot)
	b.WriteString("\n")
	return b.String()
}
