package execgov

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const commandTailLimit = 8 * 1024

// CommandInput describes one governed external command.
type CommandInput struct {
	Ctx     context.Context
	Handle  *Handle
	Kind    Kind
	RefID   string
	Policy  Policy
	Command string
	Args    []string
	Dir     string
	Env     []string
	Sink    EventSink
	OnLine  func(stream, line string)
}

// CommandResult is the outcome of one governed command.
type CommandResult struct {
	RunID      string
	ExitCode   int
	OutputTail string
	Reason     Reason
	Duration   time.Duration
}

// RunCommand executes an external tool under governance.
// Python and Node tools use this seam through their CLI entry points.
func (s *Supervisor) RunCommand(in CommandInput) (CommandResult, error) {
	if strings.TrimSpace(in.Command) == "" {
		return CommandResult{}, errors.New("execgov: empty command")
	}
	kind := in.Kind
	if kind == "" {
		kind = KindCommand
	}
	var killOnce sync.Once
	var grace time.Duration
	cmdDone := make(chan struct{})
	kill := func(active *exec.Cmd) error {
		var err error
		killOnce.Do(func() {
			if active != nil && active.Process != nil {
				err = terminateProcessGroup(active, grace, cmdDone)
			}
		})
		return err
	}
	handle := in.Handle
	ownsHandle := false
	if handle == nil {
		var err error
		handle, err = s.Begin(BeginInput{
			Ctx:    in.Ctx,
			Kind:   kind,
			RefID:  in.RefID,
			Policy: in.Policy,
			Sink:   in.Sink,
		})
		if err != nil {
			return CommandResult{}, err
		}
		ownsHandle = true
	}

	started := time.Now().UTC()
	grace = handle.Policy().GracePeriod
	active := exec.CommandContext(handle.Context(), in.Command, in.Args...)
	active.Dir = in.Dir
	if len(in.Env) > 0 {
		active.Env = append(os.Environ(), in.Env...)
	}
	configureCommandProcess(active)
	active.Cancel = func() error { return kill(active) }
	waitDelay := grace
	if waitDelay <= 0 {
		waitDelay = 5 * time.Second
	}
	active.WaitDelay = waitDelay

	tail := &tailWriter{
		limit: commandTailLimit,
		onLine: func(line string) {
			handle.Progress(line)
			if in.OnLine != nil {
				in.OnLine("combined", line)
			}
		},
	}
	active.Stdout = tail
	active.Stderr = tail
	runErr := active.Run()
	close(cmdDone)
	tail.Flush()
	reason := handle.Reason()
	if reason == "" && ownsHandle {
		if runErr != nil && ctxFailed(handle.Context(), runErr) {
			reason = ReasonCancelled
		} else if runErr != nil {
			reason = ReasonFailed
		} else {
			reason = ReasonCompleted
		}
		meta := map[string]any{"tail": tail.String()}
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			meta["exit_code"] = exitErr.ExitCode()
		}
		_ = handle.Finish(reason, meta)
	} else if reason == "" {
		if runErr != nil && ctxFailed(handle.Context(), runErr) {
			reason = ReasonCancelled
		} else if runErr != nil {
			reason = ReasonFailed
		} else {
			reason = ReasonCompleted
		}
	}
	if reason == ReasonWallClockTimeout || reason == ReasonIdleTimeout {
		return CommandResult{
			RunID:      handle.ID(),
			ExitCode:   -1,
			OutputTail: tail.String(),
			Reason:     reason,
			Duration:   time.Since(started),
		}, fmt.Errorf("execgov: %s: %w", in.Command, handle.Cause())
	}
	return CommandResult{
		RunID:      handle.ID(),
		ExitCode:   exitCodeOf(runErr),
		OutputTail: tail.String(),
		Reason:     reason,
		Duration:   time.Since(started),
	}, nil
}

func ctxFailed(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

type tailWriter struct {
	mu      sync.Mutex
	buf     []byte
	pending []byte
	limit   int
	onLine  func(string)
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.limit {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.limit:]...)
	}
	w.pending = append(w.pending, p...)
	if len(w.pending) > w.limit {
		w.pending = append([]byte(nil), w.pending[len(w.pending)-w.limit:]...)
	}
	lines := w.takeLinesLocked()
	w.mu.Unlock()
	w.emitLines(lines)
	return len(p), nil
}

func (w *tailWriter) Flush() {
	w.mu.Lock()
	line := strings.TrimRight(string(w.pending), "\r")
	w.pending = nil
	w.mu.Unlock()
	if line != "" && w.onLine != nil {
		w.onLine(line)
	}
}

func (w *tailWriter) takeLinesLocked() []string {
	lines := []string{}
	for {
		idx := bytes.IndexByte(w.pending, '\n')
		if idx < 0 {
			return lines
		}
		line := strings.TrimRight(string(w.pending[:idx]), "\r")
		w.pending = append([]byte(nil), w.pending[idx+1:]...)
		if line != "" {
			lines = append(lines, line)
		}
	}
}

func (w *tailWriter) emitLines(lines []string) {
	if w.onLine == nil {
		return
	}
	for _, line := range lines {
		w.onLine(line)
	}
}

func (w *tailWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.buf)
}

var _ io.Writer = (*tailWriter)(nil)
