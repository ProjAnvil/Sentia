package scvrun

import (
	"testing"
	"time"

	"sentia/internal/execgov"
)

func TestPolicyUsesProviderWallClock(t *testing.T) {
	cfg := execgov.DefaultConfig()
	cfg.Policies[execgov.KindSCVSubprocess] = execgov.PolicyDTO{
		WallClockSeconds:   43200,
		IdleTimeoutSeconds: 3600,
		GracePeriodSeconds: 45,
	}
	r := &Runner{Timeout: 20 * time.Minute, Policies: execgov.NewStaticProvider(cfg)}
	got := r.policy()
	if got.WallClock != 12*time.Hour {
		t.Fatalf("WallClock = %s, want 12h", got.WallClock)
	}
	if got.IdleTimeout != time.Hour {
		t.Fatalf("IdleTimeout = %s, want 1h", got.IdleTimeout)
	}
	if got.GracePeriod != 45*time.Second {
		t.Fatalf("GracePeriod = %s, want 45s", got.GracePeriod)
	}
}

func TestPolicyFallsBackToRunnerTimeout(t *testing.T) {
	r := &Runner{Timeout: 7 * time.Minute}
	got := r.policy()
	if got.WallClock != 7*time.Minute {
		t.Fatalf("WallClock = %s, want 7m", got.WallClock)
	}
}
