// Package scvrun drives github.com/projanvil/scv/cmd/scv as one-shot subprocesses of the
// SenseRepo scan chain: a structure-graph build is `scv run <source>`
// with the engine's NDJSON stdout stream decoded into a Result.
//
// Since v0.15 the Go SDK is internal. Use the public CLI contract;
// scvembed separately supports the last public injected-agent supervisor.
package scvrun

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

import (
	"sentia/internal/execgov"
	"sentia/internal/logx"
)

// scv exit-code table (engine/cmd/scv/root.go). The names mirror the
// engine's documented typed failure paths; only the ones Sentia reacts
// to distinctly are mapped below, the rest fold into ErrRunFailed.
const (
	exitOK              = 0
	exitError           = 1
	exitUsage           = 2
	exitVerIncompatible = 3
	exitLocked          = 5
	exitNotFound        = 6
	exitNameExists      = 7
	exitPathNotFound    = 8
	exitEnvIncomplete   = 9
	exitCancelled       = 10
)

// Sentinel errors, bound to errcode codes at server startup
// (RegisterSentinel, like sense.ErrBinary before them).
var (
	// ErrUnavailable means the scv binary or its runtime is absent —
	// the caller degrades silently to the native scan chain (never an
	// HTTP error: absence is the zero-configuration default).
	ErrUnavailable = errors.New("scv: engine or runtime not installed")
	// ErrLocked means the per-project run is already in flight in this
	// process, or the engine's per-analysis-dir flock refused the run.
	ErrLocked = errors.New("scv: a run for this repo is already in flight")
	// ErrEnvIncomplete means blocking dependencies (uv/python3/git/
	// perception runtime) are missing on the host; the stderr tail
	// carries the engine's repair hints.
	ErrEnvIncomplete = errors.New("scv: host environment incomplete")
	// ErrVersionIncompatible means the perceive contract handshake
	// refused the run (runtime tarball too old/new for the binary).
	ErrVersionIncompatible = errors.New("scv: perceive contract mismatch")
	// ErrCancelled means the run ended cancelled (caller cancellation
	// or the engine's own SIGINT/SIGTERM handling).
	ErrCancelled = errors.New("scv: run cancelled")
	// ErrTimeout is the Sentia-side wall clock firing: SIGTERM to the
	// scv process group, 30s grace, then SIGKILL via WaitDelay.
	ErrTimeout = errors.New("scv: run exceeded wall-clock budget")
	// ErrIdleTimeout means the run produced no events for the configured idle budget.
	ErrIdleTimeout = errors.New("scv: run exceeded idle budget")
	// ErrRunFailed is every other non-zero exit (usage, clone/pull/
	// analyzer/finalize failures, I/O): wrap preserves the engine's
	// event error code and stderr tail in the message.
	ErrRunFailed = errors.New("scv: run failed")
)

// Event is one line of the scv NDJSON stdout stream — the exact schema
// of the engine's events.jsonl (engine/internal/job/events.go). Only
// the fields Sentia consumes are decoded; unknown keys are ignored.
type Event struct {
	ID     string         `json:"id"`
	Seq    int            `json:"seq"`
	TS     time.Time      `json:"ts"`
	Type   string         `json:"type"`
	Stage  string         `json:"stage"`
	Detail map[string]any `json:"detail,omitempty"`
	Error  *EventError    `json:"error,omitempty"`
}

// EventError is the error payload of stage_failed/job_result events.
type EventError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	LogTail   string `json:"log_tail"`
}

// Result summarizes one completed (exit-0) run: the terminal job_result
// line plus the stages observed on the stream.
type Result struct {
	JobID            string
	State            string // terminal state: done | skipped | failed | cancelled
	Skipped          bool
	SkippedReason    string // commit-unchanged | uv-missing | disabled
	AnalysisDir      string
	PerceptionStatus string // ok | degraded | skipped, from perceive stdout
	Stages           []string
	Degraded         []string // degraded event reasons (detail.reason)
	StructureVG      string   // <AnalysisDir>/structure.vg when built
}

// Runner owns the scv subprocess lifecycle for one Sentia process.
// Binary and Home are resolved once by Detect; all methods are safe for
// concurrent use. Timeout is the per-run wall clock (zero disables it —
// tests only; production always sets one).
type Runner struct {
	Binary   string
	Home     string // scv home = <DataDir>/scv; engine artifacts live under it
	Timeout  time.Duration
	Policies execgov.Provider

	mu       sync.Mutex
	inflight map[string]bool // per-project guard: the engine flock only guards the analysis dir after spawn
}

// policy resolves the frozen subprocess policy. The Timeout field stays as a
// fallback for direct construction and tests without settings wiring.
func (r *Runner) policy() execgov.Policy {
	if r != nil && r.Policies != nil {
		p := r.Policies.Policy(execgov.KindSCVSubprocess)
		if p.WallClock > 0 {
			return p
		}
	}
	fallback := 20 * time.Minute
	if r != nil && r.Timeout > 0 {
		fallback = r.Timeout
	}
	return execgov.Policy{WallClock: fallback, GracePeriod: 30 * time.Second}
}

// Home is pinned to the startup directory, even when a child changes cwd.
func Home(dataDir string) string {
	path := filepath.Join(dataDir, "scv")
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// Detect resolves the engine placement: the binary from $SENTIA_SCV_BIN,
// then <dataDir>/scv/bin/scv, then PATH; the scv home is always
// <dataDir>/scv (redirected away from ~/.scv so instances never share
// state with a developer's Claude-Code-side SCV install). A nil Runner
// (nil binary or absent runtime) means the degrade path.
func Detect(dataDir string) *Runner {
	home := Home(dataDir)
	bin := os.Getenv("SENTIA_SCV_BIN")
	if bin == "" {
		local := filepath.Join(home, "bin", "scv")
		if runtime.GOOS == "windows" {
			local += ".exe"
		}
		if info, err := os.Stat(local); err == nil && !info.IsDir() {
			bin = local
		}
	}
	if bin == "" {
		if p, err := exec.LookPath("scv"); err == nil {
			bin = p
		}
	}
	if bin == "" {
		return nil
	}
	return &Runner{Binary: bin, Home: home, Timeout: 20 * time.Minute, inflight: map[string]bool{}}
}

// LockHeld reports whether the engine's per-analysis-dir lock for project
// is currently held by another process: a non-blocking exclusive flock on
// <Home>/analysis/<project>/.scv-lock (the exact file the engine's
// AcquireRepoLock flocks, engine/internal/run/lock.go). It is the
// orphan-run probe of GET /repos/:id/scan/progress (spec 1.2) — after a
// Sentia restart with a scan's scv subprocess still alive, the
// cross-process flock semantics make this probe authoritative. A missing
// lock file (the repo was never scanned, or no run ever touched the
// analysis dir) or any open error means not held. The probe never creates
// the file and never blocks. Platform note (2026-11-16 cross-platform
// hardening): the flock probe is unix-only — on Windows lockHeld
// (scvrun_windows.go) is a compile-time false, so the progress endpoint
// reports idle there; orphan-run detection is best-effort, unix-only.
func (r *Runner) LockHeld(project string) bool {
	return lockHeld(filepath.Join(r.Home, "analysis", project, ".scv-lock"))
}

// Available accepts either a native v0.15 bundle or a Python runtime.
func (r *Runner) Available() bool {
	if r == nil || r.Binary == "" {
		return false
	}
	if info, err := os.Stat(r.Binary); err != nil || info.IsDir() {
		return false
	}
	root := filepath.Join(r.Home, "perception")
	native := filepath.Join(root, "dist", "scv-perception")
	if info, err := os.Stat(native); err == nil {
		loader, err := os.Stat(filepath.Join(root, "dist", "loader", "perception-loader"))
		return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 &&
			err == nil && loader.Mode().IsRegular() && loader.Mode().Perm()&0o111 != 0
	}
	info, err := os.Stat(filepath.Join(root, "perceive.py"))
	return err == nil && info.Mode().IsRegular()
}

// ensureConfig writes a deterministic engine config when absent: the
// defaults we rely on (structure on, deep analysis off — engine v1
// reports deep as degrading-unsupported) made explicit so a future
// engine default change cannot silently alter scan behavior. The llm
// section stays absent in P0: structure-only runs.
func (r *Runner) ensureConfig() {
	path := filepath.Join(r.Home, "config.json")
	if _, err := os.Stat(path); err == nil {
		return
	}
	if err := os.MkdirAll(r.Home, 0o755); err != nil {
		logx.Component(logx.ComponentSCV).Error(fmt.Sprintf("scvrun: create scv home: %v", err))
		return
	}
	cfg := []byte(`{"structure_analysis_enabled":true,"deep_analysis_enabled":false}`)
	if err := os.WriteFile(path, cfg, 0o644); err != nil {
		logx.Component(logx.ComponentSCV).Error(fmt.Sprintf("scvrun: write engine config: %v", err))
	}
}

// Run executes `scv run source` for one project (the Sentia project
// name is r<repoID> — unique, avoiding the NAME_EXISTS collisions of
// basename-derived entry names). force mirrors the scan force flag into
// --force so an explicit rebuild bypasses the engine's own skip check.
// onEvent, when non-nil, observes every decoded NDJSON line (stage
// progress for future live polling).
func (r *Runner) Run(ctx context.Context, source, project string, force bool, onEvent func(Event)) (*Result, error) {
	if !r.acquire(project) {
		return nil, fmt.Errorf("%w: %s", ErrLocked, project)
	}
	defer r.release(project)
	r.ensureConfig()

	res, err := r.runOnce(ctx, source, project, force, onEvent)
	// NAME_EXISTS (exit 7): a linked repos entry pointing at another
	// absolute path — the repo URL/LocalPath was changed after a scan.
	// A linked entry never touches its target directory (repo remove
	// semantics), so dropping the stale entry and retrying once is safe.
	if err != nil && errors.Is(err, ErrNameExists) {
		logx.Component(logx.ComponentSCV).Warn(fmt.Sprintf("scvrun: repos entry %s stale (%v); removing and retrying", project, err))
		r.execAdmin("repo", "remove", project, "--confirm")
		res, err = r.runOnce(ctx, source, project, force, onEvent)
	}
	return res, err
}

// ErrNameExists marks the exit-7 retry path internally; Run folds the
// second failure into the generic ErrRunFailed.
var ErrNameExists = errors.New("scv: repo entry name collision")

func (r *Runner) acquire(project string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inflight[project] {
		return false
	}
	if r.inflight == nil {
		r.inflight = map[string]bool{}
	}
	r.inflight[project] = true
	return true
}

func (r *Runner) release(project string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.inflight, project)
}

// runOnce is one spawn of the scv binary. stderr is captured (tail
// bounded) because the engine's repair hints and human diagnostics go
// there; stdout is the NDJSON event stream and nothing else.
func (r *Runner) runOnce(ctx context.Context, source, project string, force bool, onEvent func(Event)) (*Result, error) {
	policy := r.policy()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if policy.WallClock > 0 {
		var timeoutCancel context.CancelFunc
		runCtx, timeoutCancel = context.WithTimeout(runCtx, policy.WallClock)
		defer timeoutCancel()
	}
	var lastProgress atomic.Int64
	lastProgress.Store(time.Now().UnixNano())
	var idleHit atomic.Bool
	watchStop := make(chan struct{})
	if policy.IdleTimeout > 0 {
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-watchStop:
					return
				case <-ticker.C:
					last := time.Unix(0, lastProgress.Load())
					if time.Since(last) >= policy.IdleTimeout {
						idleHit.Store(true)
						cancel()
						return
					}
				}
			}
		}()
	}
	defer close(watchStop)
	args := []string{"run", source, "--scv-home", r.Home, "--project", project, "--skip-unchanged"}
	if force {
		args = append(args, "--force")
	}
	cmd := exec.CommandContext(runCtx, r.Binary, args...)
	cmd.Env = append(cmd.Environ(), "SCV_HOME="+r.Home)
	// Platform seam: own process group on unix (signal scv + its perceive
	// subtree together); on Windows the scv binary is a plain direct child.
	ownRunGroup(cmd)
	// On timeout/cancel, terminate the run: SIGTERM the whole group on
	// unix (the engine relays an orderly unwind and records CANCELLED) or
	// kill the direct child on Windows; WaitDelay then hard-kills a stuck
	// unwind (the engine's own relay is single-shot).
	cmd.Cancel = func() error { return terminateRun(cmd) }
	grace := policy.GracePeriod
	if grace <= 0 {
		grace = 30 * time.Second
	}
	cmd.WaitDelay = grace

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: stdout pipe: %v", ErrRunFailed, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: stderr pipe: %v", ErrRunFailed, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: start %s: %v", ErrRunFailed, r.Binary, err)
	}
	var errTail boundedTail
	go func() { errTail.capture(stderr) }()

	res := &Result{Stages: []string{}}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		lastProgress.Store(time.Now().UnixNano())
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			logx.Component(logx.ComponentSCV).Warn(fmt.Sprintf("scvrun: undecodable event line: %v", err))
			continue
		}
		res.observe(ev)
		if onEvent != nil {
			onEvent(ev)
		}
	}
	waitErr := cmd.Wait()

	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("%w: %s", ErrCancelled, errTail.Tail())
	}
	if idleHit.Load() {
		return nil, fmt.Errorf("%w after %s (%s)", ErrIdleTimeout, policy.IdleTimeout, errTail.Tail())
	}
	if ctxErr := runCtx.Err(); ctxErr != nil && errors.Is(ctxErr, context.DeadlineExceeded) {
		return nil, fmt.Errorf("%w after %s (%s)", ErrTimeout, policy.WallClock, errTail.Tail())
	}
	if waitErr != nil {
		exitErr := &exec.ExitError{}
		if errors.As(waitErr, &exitErr) {
			return nil, r.mapExit(exitErr.ExitCode(), res, errTail.Tail())
		}
		return nil, fmt.Errorf("%w: %v", ErrRunFailed, waitErr)
	}
	if res.State == "" {
		return nil, fmt.Errorf("%w: stream ended without a job_result line (%s)", ErrRunFailed, errTail.Tail())
	}
	return res, nil
}

// observe folds one event into the running Result.
func (res *Result) observe(ev Event) {
	switch ev.Type {
	case "stage_started":
		res.JobID = ev.ID
	case "stage_finished":
		res.Stages = append(res.Stages, ev.Stage)
	case "degraded":
		if reason, _ := ev.Detail["reason"].(string); reason != "" {
			res.Degraded = append(res.Degraded, reason)
		}
	case "job_result":
		res.JobID = ev.ID
		res.State = ev.Stage
		if ev.Stage == "skipped" {
			res.Skipped = true
			res.SkippedReason, _ = ev.Detail["reason"].(string)
		}
		if d := ev.Detail; d != nil {
			res.AnalysisDir, _ = d["analysis_dir"].(string)
			res.PerceptionStatus, _ = d["perception_status"].(string)
		}
		if ev.Error != nil && ev.Error.Code != "" {
			res.PerceptionStatus = ev.Error.Code
		}
	}
}

// mapExit translates the documented exit-code table onto the sentinel
// family; res carries the last decoded event error (code + log tail) so
// the generic path reports the engine's own typed failure, not just
// "exit status 1".
func (r *Runner) mapExit(code int, res *Result, stderrTail string) error {
	switch code {
	case exitUsage, exitNotFound, exitPathNotFound:
		return fmt.Errorf("%w: exit %d (%s)", ErrRunFailed, code, stderrTail)
	case exitVerIncompatible:
		return fmt.Errorf("%w: %s", ErrVersionIncompatible, stderrTail)
	case exitLocked:
		return fmt.Errorf("%w: %s", ErrLocked, stderrTail)
	case exitNameExists:
		return fmt.Errorf("%w: %s", ErrNameExists, stderrTail)
	case exitEnvIncomplete:
		return fmt.Errorf("%w: %s", ErrEnvIncomplete, stderrTail)
	case exitCancelled:
		return fmt.Errorf("%w: %s", ErrCancelled, stderrTail)
	default:
		detail := stderrTail
		if res != nil && res.PerceptionStatus != "" {
			detail = res.PerceptionStatus + ": " + detail
		}
		return fmt.Errorf("%w: exit %d (%s)", ErrRunFailed, code, detail)
	}
}

// execAdmin runs a synchronous engine verb (repo remove) without event
// streaming; failures only log — the caller's retry surfaces the real
// error if the entry could not be dropped. The --scv-home flag goes
// after the verb, the same placement runOnce uses.
func (r *Runner) execAdmin(args ...string) {
	full := append(append([]string{}, args...), "--scv-home", r.Home)
	cmd := exec.Command(r.Binary, full...)
	cmd.Env = append(cmd.Environ(), "SCV_HOME="+r.Home)
	out, err := cmd.CombinedOutput()
	if err != nil {
		logx.Component(logx.ComponentSCV).Error(fmt.Sprintf("scvrun: %s: %v: %s", strings.Join(args, " "), err, bytes.TrimSpace(out)))
	}
}

// stderrTailCap bounds the captured stderr (repair hints are short;
// perception logs are not — the durable copy lives in the job dir).
const stderrTailCap = 8 * 1024

// boundedTail keeps the last stderrTailCap bytes of a stream.
type boundedTail struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// capture drains r into the bounded tail (named capture, not ReadFrom,
// to keep io.ReaderFrom's (int64, error) contract out of the way).
func (t *boundedTail) capture(r io.Reader) {
	raw, _ := io.ReadAll(r)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(raw)
	if t.buf.Len() > stderrTailCap {
		keep := t.buf.Bytes()[t.buf.Len()-stderrTailCap:]
		t.buf = *bytes.NewBuffer(append([]byte(nil), keep...))
	}
}

func (t *boundedTail) Tail() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(t.buf.String())
}
