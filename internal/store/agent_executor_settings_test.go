package store

import (
	"testing"

	"sentia/internal/model"
)

func openAgentExecutorStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/executor.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestAgentExecutorDefaultsToWoca(t *testing.T) {
	s := openAgentExecutorStore(t)
	if got := s.AgentExecutorSystem(); got != AgentExecutorWoca {
		t.Fatalf("AgentExecutorSystem() = %q, want %q", got, AgentExecutorWoca)
	}
	if got, source, err := s.AgentExecutorForProject(7); err != nil {
		t.Fatal(err)
	} else if got != AgentExecutorWoca || source != "system" {
		t.Fatalf("AgentExecutorForProject(7) = (%q, %q), want (%q, system)", got, source, AgentExecutorWoca)
	}
	override, err := s.AgentExecutorProject(7)
	if err != nil {
		t.Fatal(err)
	}
	if override != "" {
		t.Fatalf("AgentExecutorProject(7) = %q, want empty", override)
	}
}

func TestAgentExecutorSystemSettingIsHonored(t *testing.T) {
	s := openAgentExecutorStore(t)
	if err := s.SetSetting(SettingAgentExecutor, AgentExecutorClaude); err != nil {
		t.Fatal(err)
	}
	if got := s.AgentExecutorSystem(); got != AgentExecutorClaude {
		t.Fatalf("AgentExecutorSystem() = %q, want %q", got, AgentExecutorClaude)
	}
	// Clearing the row returns the shipped default.
	if err := s.SetSetting(SettingAgentExecutor, ""); err != nil {
		t.Fatal(err)
	}
	if got := s.AgentExecutorSystem(); got != DefaultAgentExecutor {
		t.Fatalf("after clear AgentExecutorSystem() = %q, want %q", got, DefaultAgentExecutor)
	}
}

func TestAgentExecutorRejectsUnknownStoredValues(t *testing.T) {
	s := openAgentExecutorStore(t)
	if err := s.SetSetting(SettingAgentExecutor, "bogus-engine"); err != nil {
		t.Fatal(err)
	}
	if got := s.AgentExecutorSystem(); got != DefaultAgentExecutor {
		t.Fatalf("bad system value degraded to %q, want %q", got, DefaultAgentExecutor)
	}
	// A corrupt project row must not disable dispatch either.
	if err := s.db.Create(&model.AgentSetting{
		ProjectID: 9, Key: "executor", Value: "bogus-engine",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if got, err := s.AgentExecutorProject(9); err != nil {
		t.Fatal(err)
	} else if got != "" {
		t.Fatalf("bad project row read as %q, want empty", got)
	}
}

func TestAgentExecutorProjectOverrideWins(t *testing.T) {
	s := openAgentExecutorStore(t)
	if err := s.SetSetting(SettingAgentExecutor, AgentExecutorClaude); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAgentExecutor(7, AgentExecutorWoca, 42); err != nil {
		t.Fatal(err)
	}
	if got := mustProjectOverride(t, s, 7); got != AgentExecutorWoca {
		t.Fatalf("override = %q, want woca", got)
	}
	got, source, err := s.AgentExecutorForProject(7)
	if err != nil {
		t.Fatal(err)
	}
	if got != AgentExecutorWoca || source != "project" {
		t.Fatalf("effective = (%q, %q), want (woca, project)", got, source)
	}
	// Another project without an override follows the system default.
	got, source, err = s.AgentExecutorForProject(8)
	if err != nil {
		t.Fatal(err)
	}
	if got != AgentExecutorClaude || source != "system" {
		t.Fatalf("effective = (%q, %q), want (claude, system)", got, source)
	}
}

func TestAgentExecutorClearOverride(t *testing.T) {
	s := openAgentExecutorStore(t)
	if err := s.SetAgentExecutor(7, AgentExecutorClaude, 42); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAgentExecutor(7, "", 42); err != nil {
		t.Fatal(err)
	}
	if got := mustProjectOverride(t, s, 7); got != "" {
		t.Fatalf("override after clear = %q, want empty", got)
	}
	got, source, err := s.AgentExecutorForProject(7)
	if err != nil {
		t.Fatal(err)
	}
	if got != DefaultAgentExecutor || source != "system" {
		t.Fatalf("effective = (%q, %q), want (woca, system)", got, source)
	}
}

func TestAgentExecutorSetRejectsInvalidInput(t *testing.T) {
	s := openAgentExecutorStore(t)
	if err := s.SetAgentExecutor(0, AgentExecutorWoca, 42); err == nil {
		t.Error("SetAgentExecutor(projectID=0) = nil, want error")
	}
	if err := s.SetAgentExecutor(7, "bogus-engine", 42); err == nil {
		t.Error("SetAgentExecutor(bogus) = nil, want error")
	}
}

func TestAgentExecutorOptionsAndValidation(t *testing.T) {
	opts := AgentExecutorOptions()
	if len(opts) != 2 || opts[0] != AgentExecutorWoca || opts[1] != AgentExecutorClaude {
		t.Fatalf("AgentExecutorOptions() = %v, want [woca claude]", opts)
	}
	for _, v := range []string{AgentExecutorWoca, AgentExecutorClaude} {
		if !ValidAgentExecutor(v) {
			t.Errorf("ValidAgentExecutor(%q) = false, want true", v)
		}
	}
	for _, v := range []string{"", "bogus", "WOCA", "claude "} {
		if ValidAgentExecutor(v) {
			t.Errorf("ValidAgentExecutor(%q) = true, want false", v)
		}
	}
}

// mustProjectOverride reads the override through the production helper and
// fails the test on an unexpected error, keeping the assertions readable.
func mustProjectOverride(t *testing.T, s *Store, projectID int64) string {
	t.Helper()
	v, err := s.AgentExecutorProject(projectID)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
