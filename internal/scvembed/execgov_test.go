package scvembed

import (
	"testing"
	"time"

	"sentia/internal/execgov"
)

func TestPolicyUsesProviderWallClock(t *testing.T) {
	cfg := execgov.DefaultConfig()
	cfg.Policies[execgov.KindSCVEmbed] = execgov.PolicyDTO{
		WallClockSeconds:   43200,
		IdleTimeoutSeconds: 1800,
		GracePeriodSeconds: 60,
	}
	r := New(Deps{Policies: execgov.NewStaticProvider(cfg)})
	got := r.policy()
	if got.WallClock != 12*time.Hour {
		t.Fatalf("WallClock = %s, want 12h", got.WallClock)
	}
	if got.IdleTimeout != 30*time.Minute {
		t.Fatalf("IdleTimeout = %s, want 30m", got.IdleTimeout)
	}
	if got.GracePeriod != time.Minute {
		t.Fatalf("GracePeriod = %s, want 1m", got.GracePeriod)
	}
}

func TestPolicyFallsBackToDepsTimeout(t *testing.T) {
	r := New(Deps{Timeout: 90 * time.Minute})
	got := r.policy()
	if got.WallClock != 90*time.Minute {
		t.Fatalf("WallClock = %s, want 90m", got.WallClock)
	}
}
