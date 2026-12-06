package execgov

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"
)

var (
	// ErrWallClockTimeout is the cause of a wall-clock termination.
	ErrWallClockTimeout = errors.New("execgov: wall clock timeout")
	// ErrIdleTimeout is the cause of an idle termination.
	ErrIdleTimeout = errors.New("execgov: idle timeout")
	// ErrCancelled is the cause of an operator-requested stop.
	ErrCancelled = errors.New("execgov: cancelled by operator")
)

// Active handles live only in this process. A restart leaves the persisted run
// row in "running"; the UI must treat a stale last_progress_at as lost.
var (
	activeMu sync.Mutex
	active   = map[string]*Handle{}
)

// Reason is the terminal classification of one governed run.
type Reason string

const (
	ReasonCompleted        Reason = "completed"
	ReasonFailed           Reason = "failed"
	ReasonCancelled        Reason = "cancelled"
	ReasonWallClockTimeout Reason = "wall_clock_timeout"
	ReasonIdleTimeout      Reason = "idle_timeout"
)

// Event is one governed-run event.
type Event struct {
	Type    string         `json:"type"`
	Channel string         `json:"channel,omitempty"`
	Message string         `json:"message,omitempty"`
	At      time.Time      `json:"at"`
	Data    map[string]any `json:"data,omitempty"`
}

// EventSink persists governed-run events.
type EventSink interface {
	AppendExecutionEvent(ctx context.Context, runID string, event Event) error
}

// BeginInput starts one governed run.
type BeginInput struct {
	Ctx         context.Context
	Kind        Kind
	RefID       string
	Policy      Policy
	Sink        EventSink
	OnTerminate func(Reason, error)
	Metadata    map[string]any
}

// Supervisor starts governed runs.
type Supervisor struct{}

// NewSupervisor builds a Supervisor.
func NewSupervisor() *Supervisor { return &Supervisor{} }

// Handle controls one governed run.
type Handle struct {
	id       string
	kind     Kind
	refID    string
	policy   Policy
	sink     EventSink
	ctx      context.Context
	cancel   context.CancelCauseFunc
	done     chan struct{}
	metadata map[string]any

	mu           sync.Mutex
	reason       Reason
	cause        error
	lastProgress time.Time
	lastDetail   string
	closed       bool
	notified     bool
	onTerminate  func(Reason, error)
}

// Begin starts supervision. A zero policy falls back to the shipped default.
func (s *Supervisor) Begin(in BeginInput) (*Handle, error) {
	ctx := in.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	policy := in.Policy
	if policy.WallClock <= 0 {
		policy = DefaultConfig().Policy(in.Kind)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	now := time.Now().UTC()
	h := &Handle{
		id:           uuid.NewV7().String(),
		kind:         in.Kind,
		refID:        in.RefID,
		policy:       policy,
		sink:         in.Sink,
		ctx:          ctx,
		cancel:       cancel,
		done:         make(chan struct{}),
		metadata:     in.Metadata,
		lastProgress: now,
		onTerminate:  in.OnTerminate,
	}
	activeMu.Lock()
	active[h.id] = h
	activeMu.Unlock()
	if h.metadata == nil {
		h.metadata = map[string]any{}
	}
	h.Emit("system", "started", map[string]any{
		"kind": string(in.Kind), "ref_id": in.RefID, "deadline": now.Add(policy.WallClock).UTC(),
	})
	go h.monitor(in.OnTerminate)
	return h, nil
}

func (h *Handle) monitor(onTerminate func(Reason, error)) {
	var wall <-chan time.Time
	if h.policy.WallClock > 0 {
		timer := time.NewTimer(h.policy.WallClock)
		defer timer.Stop()
		wall = timer.C
	}
	idleInterval := time.Second
	if h.policy.IdleTimeout > 0 {
		idleInterval = h.policy.IdleTimeout / 4
		if idleInterval < 10*time.Millisecond {
			idleInterval = 10 * time.Millisecond
		}
		if idleInterval > time.Second {
			idleInterval = time.Second
		}
	}
	ticker := time.NewTicker(idleInterval)
	defer ticker.Stop()

	for {
		select {
		case <-wall:
			h.terminate(ReasonWallClockTimeout, ErrWallClockTimeout, onTerminate)
			return
		case <-ticker.C:
			if h.policy.IdleTimeout <= 0 {
				continue
			}
			h.mu.Lock()
			stale := time.Since(h.lastProgress) >= h.policy.IdleTimeout
			h.mu.Unlock()
			if stale {
				h.terminate(ReasonIdleTimeout, ErrIdleTimeout, onTerminate)
				return
			}
		case <-h.ctx.Done():
			cause := context.Cause(h.ctx)
			reason := ReasonCancelled
			if errors.Is(cause, ErrWallClockTimeout) {
				reason = ReasonWallClockTimeout
			} else if errors.Is(cause, ErrIdleTimeout) {
				reason = ReasonIdleTimeout
			}
			h.close(reason, cause, nil)
			return
		}
	}
}

func (h *Handle) terminate(reason Reason, cause error, onTerminate func(Reason, error)) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.reason = reason
	h.cause = cause
	h.mu.Unlock()
	h.cancel(cause)
	h.close(reason, cause, map[string]any{"cause": cause.Error()})
}

// ID returns the generated run ID.
func (h *Handle) ID() string { return h.id }

// Kind returns the governed kind.
func (h *Handle) Kind() Kind { return h.kind }

// Context returns the run context.
func (h *Handle) Context() context.Context { return h.ctx }

// Policy returns the frozen policy.
func (h *Handle) Policy() Policy { return h.policy }

// Done closes when supervision reaches a terminal state.
func (h *Handle) Done() <-chan struct{} { return h.done }

// Reason returns the terminal reason.
func (h *Handle) Reason() Reason {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reason
}

// Cause returns the terminal cause.
func (h *Handle) Cause() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cause
}

// Progress refreshes the last-progress timestamp.
func (h *Handle) Progress(detail string) {
	h.mu.Lock()
	h.lastProgress = time.Now().UTC()
	if detail != "" {
		h.lastDetail = detail
	}
	h.mu.Unlock()
}

// Finish closes the run with an explicit reason.
func (h *Handle) Finish(reason Reason, metadata map[string]any) error {
	err := h.close(reason, nil, metadata)
	h.cancel(nil)
	return err
}

// Emit writes one governed-run event.
func (h *Handle) Emit(channel, message string, data map[string]any) error {
	if h.sink == nil {
		return nil
	}
	return h.sink.AppendExecutionEvent(h.ctx, h.id, Event{
		Type:    "log",
		Channel: channel,
		Message: message,
		At:      time.Now().UTC(),
		Data:    data,
	})
}

func (h *Handle) close(reason Reason, cause error, metadata map[string]any) error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	if h.reason == "" {
		h.reason = reason
	}
	if h.cause == nil {
		h.cause = cause
	}
	for key, value := range metadata {
		h.metadata[key] = value
	}
	h.mu.Unlock()
	err := h.Emit("system", string(reason), map[string]any{
		"detail":   h.lastDetail,
		"kind":     string(h.kind),
		"ref_id":   h.refID,
		"reason":   string(reason),
		"metadata": h.metadata,
	})
	close(h.done)
	activeMu.Lock()
	delete(active, h.id)
	activeMu.Unlock()
	h.notify(reason, cause)
	return err
}

func (h *Handle) notify(reason Reason, cause error) {
	h.mu.Lock()
	if h.notified {
		h.mu.Unlock()
		return
	}
	h.notified = true
	cb := h.onTerminate
	h.mu.Unlock()
	if cb != nil {
		go cb(reason, cause)
	}
}

// Cancel requests an operator stop. The monitor observes the cancelled
// context and closes the run with ReasonCancelled, notifying the caller once.
func (h *Handle) Cancel() error {
	h.mu.Lock()
	closed := h.closed
	h.mu.Unlock()
	if closed {
		return nil
	}
	if err := h.Emit("system", "cancel_requested", map[string]any{"reason": string(ReasonCancelled)}); err != nil {
		return err
	}
	h.cancel(ErrCancelled)
	return nil
}

// CancelRun stops one in-process governed run by id. False means the run is
// absent (already finished or owned by another process).
func CancelRun(id string) bool {
	activeMu.Lock()
	h := active[id]
	activeMu.Unlock()
	if h == nil {
		return false
	}
	_ = h.Cancel()
	return true
}
