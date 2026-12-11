package store

import "testing"

func openAutoReviewStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/autoreview.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestAgentAutoReviewDefaultsOff(t *testing.T) {
	s := openAutoReviewStore(t)
	if s.AgentAutoReviewEnabled() {
		t.Fatal("AgentAutoReviewEnabled() = true, want false when unset")
	}
}

func TestSetAgentAutoReviewRoundTrip(t *testing.T) {
	s := openAutoReviewStore(t)
	if err := s.SetAgentAutoReview(true); err != nil {
		t.Fatal(err)
	}
	if got := s.GetSetting(SettingAgentAutoReview); got != AutoReviewOn {
		t.Fatalf("stored = %q, want %q", got, AutoReviewOn)
	}
	if !s.AgentAutoReviewEnabled() {
		t.Fatal("AgentAutoReviewEnabled() = false after enabling")
	}
	if err := s.SetAgentAutoReview(false); err != nil {
		t.Fatal(err)
	}
	if s.AgentAutoReviewEnabled() {
		t.Fatal("AgentAutoReviewEnabled() = true after disabling")
	}
	if got := s.GetSetting(SettingAgentAutoReview); got != AutoReviewOff {
		t.Fatalf("stored = %q, want %q", got, AutoReviewOff)
	}
}

func TestAgentAutoReviewUnknownValueReadsOff(t *testing.T) {
	s := openAutoReviewStore(t)
	if err := s.SetSetting(SettingAgentAutoReview, "bogus"); err != nil {
		t.Fatal(err)
	}
	if s.AgentAutoReviewEnabled() {
		t.Fatal("unknown stored value must read as off")
	}
}

func TestValidAutoReviewValue(t *testing.T) {
	for _, v := range []string{"", AutoReviewOff, AutoReviewOn} {
		if !ValidAutoReviewValue(v) {
			t.Errorf("ValidAutoReviewValue(%q) = false, want true", v)
		}
	}
	for _, v := range []string{"true", "2", "yes"} {
		if ValidAutoReviewValue(v) {
			t.Errorf("ValidAutoReviewValue(%q) = true, want false", v)
		}
	}
}
