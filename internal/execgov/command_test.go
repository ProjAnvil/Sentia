package execgov

import (
	"strings"
	"testing"
	"time"
)

func TestRunCommandSuccess(t *testing.T) {
	s := NewSupervisor()
	res, err := s.RunCommand(CommandInput{
		Ctx:     t.Context(),
		Kind:    KindCommand,
		RefID:   "command-success",
		Policy:  Policy{WallClock: 2 * time.Second, IdleTimeout: time.Second, GracePeriod: 50 * time.Millisecond},
		Command: "/bin/sh",
		Args:    []string{"-c", "printf hello"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d", res.ExitCode)
	}
	if !strings.Contains(res.OutputTail, "hello") {
		t.Fatalf("output = %q", res.OutputTail)
	}
	if res.Reason != ReasonCompleted {
		t.Fatalf("reason = %s", res.Reason)
	}
}

func TestRunCommandWallClockTimeout(t *testing.T) {
	s := NewSupervisor()
	res, err := s.RunCommand(CommandInput{
		Ctx:     t.Context(),
		Kind:    KindCommand,
		RefID:   "command-timeout",
		Policy:  Policy{WallClock: 100 * time.Millisecond, IdleTimeout: 0, GracePeriod: 20 * time.Millisecond},
		Command: "/bin/sh",
		Args:    []string{"-c", "sleep 5"},
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if res.Reason != ReasonWallClockTimeout {
		t.Fatalf("reason = %s, want %s", res.Reason, ReasonWallClockTimeout)
	}
}
