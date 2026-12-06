package execgov

import (
	"testing"
	"time"
)

func TestDefaultConfigCoversAllKinds(t *testing.T) {
	cfg := DefaultConfig()
	for _, kind := range AllKinds() {
		if _, ok := cfg.Policies[kind]; !ok {
			t.Fatalf("missing default policy for %s", kind)
		}
	}
	if err := Validate(cfg); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
}

func TestPolicyConvertsSecondsToDurations(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Policies[KindSCVSubprocess] = PolicyDTO{
		WallClockSeconds:   43200,
		IdleTimeoutSeconds: 3600,
		GracePeriodSeconds: 30,
	}

	got := cfg.Policy(KindSCVSubprocess)
	if got.WallClock != 12*time.Hour {
		t.Fatalf("WallClock = %s, want 12h", got.WallClock)
	}
	if got.IdleTimeout != time.Hour {
		t.Fatalf("IdleTimeout = %s, want 1h", got.IdleTimeout)
	}
	if got.GracePeriod != 30*time.Second {
		t.Fatalf("GracePeriod = %s, want 30s", got.GracePeriod)
	}
}

func TestNormalizeFillsMissingKinds(t *testing.T) {
	cfg := Config{Version: 1, Policies: map[Kind]PolicyDTO{
		KindSCVSubprocess: {WallClockSeconds: 100, IdleTimeoutSeconds: 0, GracePeriodSeconds: 5},
	}}
	got := cfg.Normalize()
	if len(got.Policies) != len(AllKinds()) {
		t.Fatalf("policy count = %d, want %d", len(got.Policies), len(AllKinds()))
	}
	if got.Policies[KindSCVSubprocess].WallClockSeconds != 100 {
		t.Fatalf("custom policy overwritten")
	}
	if got.Policies[KindAgentRun].WallClockSeconds != 14400 {
		t.Fatalf("missing policy not filled")
	}
}

func TestValidateRejectsBadPolicy(t *testing.T) {
	tests := []struct {
		name   string
		kind   Kind
		policy PolicyDTO
	}{
		{"zero wall", KindAgentRun, PolicyDTO{WallClockSeconds: 0}},
		{"idle above wall", KindAgentRun, PolicyDTO{WallClockSeconds: 60, IdleTimeoutSeconds: 60}},
		{"negative grace", KindAgentRun, PolicyDTO{WallClockSeconds: 60, GracePeriodSeconds: -1}},
		{"wall above cap", KindAgentRun, PolicyDTO{WallClockSeconds: 172801}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.Policies[tt.kind] = tt.policy
			if err := Validate(cfg); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestSettingsProviderFallsBackToDefaults(t *testing.T) {
	st := &settingStub{value: "not-json"}
	p := NewSettingsProvider(st)
	cfg := p.Config()
	if cfg.Policies[KindSCVSubprocess].WallClockSeconds != 43200 {
		t.Fatalf("fallback policy missing")
	}
}
