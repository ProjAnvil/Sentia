// Package scvembed runs the SCV engine in-process (the supervisor façade
// of github.com/projanvil/scv/engine) with Sentia's own documentation
// agent injected, producing the structure graph AND the four AI project
// documents in one engine run. It is the first link of the scan degrade
// chain (spec 2026-11-15-scv-agent-docgen): agent-mode here, subprocess
// structure-only (scvrun) next, native sense as the always-present floor.
package scvembed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"

	"sentia/internal/execgov"
	"sentia/internal/scvrun"
)

// Doc-generation budget (spec ADR-3): the llm section is built in memory
// (never written to <home>/config.json — scvrun owns that file with a
// structure-only shape), but it must be non-nil or the pipeline stays
// structure-only (docgenOn := cfg.LLM != nil).
const (
	// attemptTimeoutS is the per-document-attempt budget: a tool-less
	// agent makes exactly one model call per attempt (HTTP timeout 120s
	// upstream), so 300s is generous without the 600s engine default's
	// slack.
	attemptTimeoutS = 300
	// attemptRetry is the number of ADDITIONAL attempts per document
	// after the first failure (engine semantics: 1 = two total
	// attempts), absorbing transient model errors.
	attemptRetry = 1
	// defaultWallClock bounds one whole run (perceive + 4 documents x
	// 2 attempts x 300s = 40min worst case, plus margin).
	defaultWallClock = 60 * time.Minute
	// pumpInterval is the event-poll cadence for JobHandle.Events.
	pumpInterval = 2 * time.Second
)

// Deps wires the embedder into the server: the scv home is shared with
// scvrun (<DataDir>/scv), NewModel resolves the perception provider from the
// registry (feature binding or global provider — registry changes take effect
// on the next scan), and Root anchors every engine run the supervisor starts.
type Deps struct {
	Root     context.Context
	Home     string
	NewModel func() (language.ChatModel, error)
	Timeout  time.Duration // whole-run wall clock; zero -> defaultWallClock
	Policies execgov.Provider
}

// policy resolves the frozen in-process policy. Timeout stays as the fallback
// for direct construction and tests without settings wiring.
func (r *Runner) policy() execgov.Policy {
	if r != nil && r.deps.Policies != nil {
		p := r.deps.Policies.Policy(execgov.KindSCVEmbed)
		if p.WallClock > 0 {
			return p
		}
	}
	fallback := defaultWallClock
	if r != nil && r.deps.Timeout > 0 {
		fallback = r.deps.Timeout
	}
	return execgov.Policy{WallClock: fallback, GracePeriod: 30 * time.Second}
}

// agentInvoker is the platform-neutral executor seam of agent mode: the
// invoke surface of a langchain-golang agent. It mirrors the engine
// supervisor's AgentInvoker method set exactly (*agents.Agent satisfies
// both structurally), but is declared locally so the engine import stays
// inside the unix build — the engine module is unix-only (process groups
// + flock in internal/run and internal/job), and Windows must still
// compile this package with the agent-mode path simply inactive.
type agentInvoker interface {
	Invoke(ctx context.Context, msgs []messages.Message) ([]messages.Message, error)
}

// runOutcome is the platform-neutral terminal outcome of one run: the
// fields of the engine's RunResult that Run consumes.
type runOutcome struct {
	Docs []string // generated document paths (engine RunResult.Docs)
}

// jobHandleOps is the run-handle surface Run consumes: the unix build
// adapts the concrete *supervisor.JobHandle onto it (engine_unix.go);
// tests substitute a scripted handle to cover the pump, mapping, and
// timeout logic without an engine runtime.
type jobHandleOps interface {
	Events(ctx context.Context, since int) ([]scvrun.Event, error)
	Wait(ctx context.Context) (*runOutcome, error)
	Cancel(ctx context.Context) error
}

// startRunFn adapts the engine interaction (lazy supervisor
// construction, AgentDocGenerator adaptation, RunWithDocs) into one
// callable. Bound per platform by platformStartRun: the real supervisor
// on unix, a refusal on Windows. A Runner field so tests can swap the
// engine for a scripted seam; the returned error is always
// sentinel-wrapped.
type startRunFn func(ctx context.Context, agent agentInvoker, source, project string, force bool, lang string) (jobHandleOps, error)

// Runner owns the in-process supervisor lifecycle for one Sentia process.
// The supervisor is built lazily (first Run wins) because New also
// prepares the engine's jobs directory. All methods are safe for
// concurrent use.
type Runner struct {
	deps Deps

	baselinePgid  int
	defaultStart  startRunFn // platform engine seam, bound by New (unix: supervisor; windows: refuse)
	startRunField startRunFn // nil -> defaultStart; tests swap in a scripted seam

	mu       sync.Mutex
	inflight map[string]bool // per-project guard ahead of the engine flock
}

// New builds the runner; nothing is probed here — activation is decided
// per scan by Active so a settings change or a runtime unpack flips the
// path without a restart.
func New(d Deps) *Runner {
	if d.Root == nil {
		d.Root = context.Background()
	}
	if d.Timeout <= 0 {
		d.Timeout = defaultWallClock
	}
	r := &Runner{deps: d, baselinePgid: currentPgid(), inflight: map[string]bool{}}
	r.defaultStart = platformStartRun(r)
	return r
}

// Active reports whether this scan should take the agent-mode path: the
// model must be configured (NewModel succeeding is the same
// registry-provider check the perception path applies) AND the perception
// runtime must be present under the shared home. The scv BINARY is
// deliberately not required — the engine is imported in-process — which
// is the one condition this path narrows against scvrun.Available. On
// Windows the in-process engine cannot exist at all (the engine module
// is unix-only), so Active is a constant false and the scan degrade
// chain falls through to the scvrun subprocess path and the native sense
// floor (inProcessEngineSupported, engine_unix.go / engine_windows.go).
func (r *Runner) Active() bool {
	if r == nil || r.deps.NewModel == nil || !inProcessEngineSupported {
		return false
	}
	if _, err := r.deps.NewModel(); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(r.deps.Home, "perception", "perceive.py")); err != nil {
		return false
	}
	return true
}

// Result summarizes one agent-mode run, aligned with scvrun.Result (same
// terminal-state vocabulary from the job_result event) plus the document
// artifact paths and the language the assets were generated in.
type Result struct {
	JobID            string
	State            string // done | skipped | failed | cancelled
	Skipped          bool
	SkippedReason    string // commit-unchanged | uv-missing | disabled
	AnalysisDir      string
	PerceptionStatus string
	Stages           []string
	Degraded         []string
	Docs             []string // generated document paths (engine RunResult.Docs)
	Lang             string
}

// observe folds one engine event into the result — the same vocabulary
// the subprocess path decodes from its NDJSON stream (scvrun.Result.
// observe): job_result carries the terminal state in Stage and the
// outcome detail; stage_finished accumulates the reached stages.
func (res *Result) observe(ev scvrun.Event) {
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

// Run executes one in-process agent-mode pipeline run: build the doc
// agent fresh (settings changes apply immediately), adapt it through the
// engine seam, and pump the job log to onEvent with the scvrun event
// vocabulary. The whole run is bounded by Deps.Timeout (Cancel on
// expiry, mapped to the timeout sentinel). The returned error always
// wraps a scvembed or scvrun sentinel for the errcode registry.
func (r *Runner) Run(ctx context.Context, source, project string, force bool, lang string, onEvent func(scvrun.Event)) (*Result, error) {
	if r == nil {
		return nil, scvrun.ErrUnavailable
	}
	if !r.acquire(project) {
		return nil, fmt.Errorf("%w: %s", scvrun.ErrLocked, project)
	}
	defer func() {
		r.release(project)
		// ADR-4: the engine pipeline moved this process into its own
		// group; once no run is in flight, move it back so terminal
		// group signals reach Sentia again. Best-effort by design.
		r.mu.Lock()
		idle := len(r.inflight) == 0
		r.mu.Unlock()
		if idle {
			if err := restorePgid(r.baselinePgid); err != nil {
				fmt.Fprintf(os.Stderr, "scvembed: restore process group: %v\n", err)
			}
		}
	}()

	model, err := r.deps.NewModel()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", scvrun.ErrEnvIncomplete, err)
	}
	agent, err := NewDocAgent(model)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", scvrun.ErrRunFailed, err)
	}
	start := r.startRunField
	if start == nil {
		start = r.defaultStart
	}
	handle, err := start(ctx, agent, source, project, force, lang)
	if err != nil {
		return nil, err
	}

	// Wall clock and idle budget: on expiry cancel the run and flag the
	// cause so failure mapping prefers the governance sentinel over the
	// engine's cancelled-state code.
	policy := r.policy()
	var timedOut atomic.Bool
	var idleHit atomic.Bool
	var lastProgress atomic.Int64
	lastProgress.Store(time.Now().UnixNano())
	var timer *time.Timer
	if policy.WallClock > 0 {
		timer = time.AfterFunc(policy.WallClock, func() {
			timedOut.Store(true)
			_ = handle.Cancel(context.Background())
		})
	}
	idleStop := make(chan struct{})
	if policy.IdleTimeout > 0 {
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-idleStop:
					return
				case <-ticker.C:
					last := time.Unix(0, lastProgress.Load())
					if time.Since(last) >= policy.IdleTimeout {
						idleHit.Store(true)
						_ = handle.Cancel(context.Background())
						return
					}
				}
			}
		}()
	}
	defer close(idleStop)

	res := &Result{Lang: lang}
	lastErr := new(scvrun.EventError)
	sawErr := false
	feed := func(ev scvrun.Event) {
		lastProgress.Store(time.Now().UnixNano())
		res.observe(ev)
		if ev.Error != nil && ev.Error.Code != "" {
			*lastErr = *ev.Error
			sawErr = true
		}
		if onEvent != nil {
			onEvent(ev)
		}
	}

	// Event pump: poll the durable job log (WithoutCancel so terminal
	// events stay readable while a cancelled run unwinds), stop on
	// signal, and hand the cursor back for the final drain.
	stop := make(chan struct{})
	pumped := make(chan int, 1)
	readCtx := context.WithoutCancel(ctx)
	go func() {
		defer close(pumped) // closed after the cursor lands
		since := 0
		for {
			evs, err := handle.Events(readCtx, since)
			if err != nil {
				break
			}
			for _, ev := range evs {
				since = ev.Seq
				feed(ev)
			}
			select {
			case <-stop:
				pumped <- since
				return
			case <-time.After(pumpInterval):
			}
		}
		pumped <- since
	}()

	waitRes, waitErr := handle.Wait(ctx)
	close(stop)
	since := <-pumped
	// Final drain: everything the log gained between the pump's last
	// poll and the terminal event.
	if evs, err := handle.Events(readCtx, since); err == nil {
		for _, ev := range evs {
			feed(ev)
		}
	}
	if timer != nil {
		timer.Stop()
	}

	if idleHit.Load() {
		return res, fmt.Errorf("%w: agent-mode run exceeded its idle budget: %v", scvrun.ErrIdleTimeout, waitErr)
	}
	if waitErr != nil {
		code := ""
		var evErr *scvrun.EventError
		if sawErr {
			evErr = lastErr
			code = lastErr.Code
		}
		return res, mapFailure(code, timedOut.Load(), evErr, waitErr)
	}
	if res.State == "" {
		res.State = "done"
	}
	if waitRes != nil {
		res.Docs = waitRes.Docs
	}
	return res, nil
}

// acquire reserves the project slot (the engine flock only guards the
// analysis dir once the pipeline reaches preparing).
func (r *Runner) acquire(project string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inflight == nil {
		r.inflight = map[string]bool{}
	}
	if r.inflight[project] {
		return false
	}
	r.inflight[project] = true
	return true
}

// release frees the project slot.
func (r *Runner) release(project string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.inflight, project)
}
