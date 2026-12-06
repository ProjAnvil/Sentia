package execgov

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type captureSink struct {
	mu     sync.Mutex
	events []Event
}

func (s *captureSink) AppendExecutionEvent(_ context.Context, _ string, event Event) error {
	s.mu.Lock()
	s.events = append(s.events, event)
	s.mu.Unlock()
	return nil
}

func (s *captureSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

func TestSupervisorWallClockTimeout(t *testing.T) {
	sink := &captureSink{}
	s := NewSupervisor()
	h, err := s.Begin(BeginInput{
		Ctx:    t.Context(),
		Kind:   KindCommand,
		RefID:  "wall-test",
		Sink:   sink,
		Policy: Policy{WallClock: 80 * time.Millisecond, GracePeriod: 5 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.Done():
	case <-time.After(time.Second):
		t.Fatal("run did not terminate")
	}
	if h.Reason() != ReasonWallClockTimeout {
		t.Fatalf("reason = %s, want %s", h.Reason(), ReasonWallClockTimeout)
	}
	if !errors.Is(h.Cause(), ErrWallClockTimeout) {
		t.Fatalf("cause = %v", h.Cause())
	}
	if sink.count() < 2 {
		t.Fatalf("events = %d, want start + terminal", sink.count())
	}
}

func TestSupervisorIdleTimeoutResetsOnProgress(t *testing.T) {
	s := NewSupervisor()
	h, err := s.Begin(BeginInput{
		Ctx:    t.Context(),
		Kind:   KindCommand,
		RefID:  "idle-test",
		Policy: Policy{WallClock: time.Second, IdleTimeout: 120 * time.Millisecond, GracePeriod: 5 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(70 * time.Millisecond)
	h.Progress("still working")
	select {
	case <-h.Done():
		t.Fatal("idle timeout fired too early")
	case <-time.After(70 * time.Millisecond):
	}
	select {
	case <-h.Done():
	case <-time.After(time.Second):
		t.Fatal("idle timeout did not fire")
	}
	if h.Reason() != ReasonIdleTimeout {
		t.Fatalf("reason = %s, want %s", h.Reason(), ReasonIdleTimeout)
	}
}

func TestSupervisorFinishWinsOverTimeout(t *testing.T) {
	s := NewSupervisor()
	h, err := s.Begin(BeginInput{
		Ctx:    t.Context(),
		Kind:   KindAgentRun,
		RefID:  "finish-test",
		Policy: Policy{WallClock: time.Hour, IdleTimeout: time.Minute, GracePeriod: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Finish(ReasonCompleted, map[string]any{"exit_code": 0}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.Done():
	case <-time.After(time.Second):
		t.Fatal("finish did not close done")
	}
	if h.Reason() != ReasonCompleted {
		t.Fatalf("reason = %s, want %s", h.Reason(), ReasonCompleted)
	}
}
