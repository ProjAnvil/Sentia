// runner_resolver_test.go: per-pipeline executor resolution (woca default / claude
// fallback). The pipeline row freezes its engine at dispatch time; the Runner must
// use that engine for Available/Run/Interrupt, not the startup fallback.
package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestRunnerResolveExecutorUsesPipelineEngine: with a resolver wired, runOne
// drives the executor named by p.Executor and leaves the startup fallback idle.
func TestRunnerResolveExecutorUsesPipelineEngine(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)
	p.Executor = "woca"

	resolved := &FakeExecutor{FakeName: "woca", Result: ExecResult{SessionID: "sess-woca", FinalText: "done"}}
	var gotNames []string
	e.r.ResolveExecutor = func(name string) (Executor, error) {
		gotNames = append(gotNames, name)
		return resolved, nil
	}

	if err := e.r.runOne(context.Background(), p); err != nil {
		t.Fatalf("runOne: %v", err)
	}
	if len(gotNames) != 1 || gotNames[0] != "woca" {
		t.Fatalf("resolver names = %v, want [woca]", gotNames)
	}
	if len(resolved.Inputs) != 1 {
		t.Fatalf("resolved executor Run called %d times, want 1", len(resolved.Inputs))
	}
	if len(e.fake.Inputs) != 0 {
		t.Errorf("startup fallback Run called %d times, want 0", len(e.fake.Inputs))
	}
	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SessionID != "sess-woca" {
		t.Errorf("SessionID = %q, want sess-woca (resolved executor result)", got.SessionID)
	}
}

// TestRunnerResolveExecutorErrorMarksFailed: a resolution failure persists a
// failed status with the cause and a system event; no executor runs.
func TestRunnerResolveExecutorErrorMarksFailed(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)

	e.r.ResolveExecutor = func(name string) (Executor, error) {
		return nil, fmt.Errorf("no such executor %q", name)
	}

	if err := e.r.runOne(context.Background(), p); err == nil {
		t.Fatal("runOne = nil, want resolution error")
	}
	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" {
		t.Errorf("Status = %q, want failed", got.Status)
	}
	if !strings.Contains(got.Error, "no such executor") {
		t.Errorf("Error = %q, want resolution cause", got.Error)
	}
	if len(e.fake.Inputs) != 0 {
		t.Errorf("startup fallback Run called %d times, want 0", len(e.fake.Inputs))
	}
	if !hasText(eventTexts(e.events(t, p.ID), "system"), "no such executor") {
		t.Error("system channel missing resolution failure event")
	}
}

// TestRunnerResolvedExecutorUnavailable: the resolved executor's own
// Available() gates dispatch, not the startup fallback's.
func TestRunnerResolvedExecutorUnavailable(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)

	resolved := &FakeExecutor{FakeName: "claude", UnavailReason: "claude CLI missing"}
	e.r.ResolveExecutor = func(name string) (Executor, error) { return resolved, nil }

	if err := e.r.runOne(context.Background(), p); err == nil {
		t.Fatal("runOne = nil, want unavailable error")
	}
	got, err := e.st.GetPipeline(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Error, "claude CLI missing") {
		t.Errorf("Error = %q, want resolved executor unavailability", got.Error)
	}
	if len(resolved.Inputs) != 0 {
		t.Errorf("resolved executor Run called %d times, want 0", len(resolved.Inputs))
	}
}

// TestRunnerNoResolverKeepsStartupExecutor: without a resolver the runner
// preserves the v1 single-executor behavior even when p.Executor names a
// different engine.
func TestRunnerNoResolverKeepsStartupExecutor(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)
	p.Executor = "woca" // differs from the startup fallback name "fake"

	if err := e.r.runOne(context.Background(), p); err != nil {
		t.Fatalf("runOne: %v", err)
	}
	if len(e.fake.Inputs) != 1 {
		t.Fatalf("startup fallback Run called %d times, want 1 (v1 behavior)", len(e.fake.Inputs))
	}
}

// blockingExecutor blocks Run until Interrupt arrives. It proves the
// pause/cancel watchdog signals the resolved executor, not the fallback.
type blockingExecutor struct {
	name       string
	release    chan struct{}
	once       sync.Once
	mu         sync.Mutex
	ran        bool
	interrupts []int64
}

func (b *blockingExecutor) Name() string              { return b.name }
func (b *blockingExecutor) Available() (bool, string) { return true, "" }
func (b *blockingExecutor) Run(in ExecInput) (ExecResult, error) {
	b.mu.Lock()
	b.ran = true
	b.mu.Unlock()
	<-b.release
	return ExecResult{SessionID: "sess-blocked"}, nil
}
func (b *blockingExecutor) Interrupt(id int64) {
	b.mu.Lock()
	b.interrupts = append(b.interrupts, id)
	b.mu.Unlock()
	b.once.Do(func() { close(b.release) })
}
func (b *blockingExecutor) snapshot() (bool, []int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ran, append([]int64(nil), b.interrupts...)
}

// TestRunnerInterruptTargetsResolvedExecutor: a pause landing during coding
// makes the watchdog call Interrupt on the resolved executor only.
func TestRunnerInterruptTargetsResolvedExecutor(t *testing.T) {
	e := newRunnerEnv(t)
	repo := e.mustRepo(t, e.fx.remote)
	p := e.mustPipeline(t, repo.ID)
	e.st.pauseBeforeStatus = "coding"

	resolved := &blockingExecutor{name: "woca", release: make(chan struct{})}
	e.r.ResolveExecutor = func(name string) (Executor, error) { return resolved, nil }

	done := make(chan error, 1)
	go func() { done <- e.r.runOne(context.Background(), p) }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runOne = %v, want nil (paused/interrupted semantics)", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runOne did not return: watchdog never interrupted the resolved executor")
	}

	ran, interrupts := resolved.snapshot()
	if !ran {
		t.Fatal("resolved executor Run was never called")
	}
	if len(interrupts) == 0 || interrupts[0] != p.ID {
		t.Errorf("resolved executor interrupts = %v, want [%d]", interrupts, p.ID)
	}
	if len(e.fake.Interrupts) != 0 {
		t.Errorf("startup fallback interrupts = %v, want none", e.fake.Interrupts)
	}
}
