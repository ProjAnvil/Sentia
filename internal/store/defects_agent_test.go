// defects_agent_test.go: store-layer tests for coding-agent defect
// registration. Covers defaults, anchoring to the pipeline's feature/repo,
// severity validation, idempotency, and isolation from the test-failure
// auto-linkage key space.
package store

import (
	"strings"
	"testing"

	"sentia/internal/keys"
)

// openAgentDefectStore adds the human-key hook to the shared defect fixture.
// Production registers it in store.Open; the hand-built test DB does not.
func openAgentDefectStore(t *testing.T) *Store {
	t.Helper()
	s := openDefectStore(t)
	if err := keys.Register(s.db); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCreateAgentDefectDefaults(t *testing.T) {
	s := openAgentDefectStore(t)
	p := mustPipeline(t, s, "coding")

	key, err := s.CreateAgentDefect(p.ID, "race in cache", "", "unsynchronized map write",
		"1. go test -race ./...", "no data race", "go1.24")
	if err != nil {
		t.Fatalf("CreateAgentDefect: %v", err)
	}
	if !strings.HasPrefix(key, "DF") {
		t.Fatalf("key = %q, want a DF0001-style human key", key)
	}

	d := firstDefect(t, s)
	if d.Source != "agent" || d.Status != "open" || d.Severity != "major" {
		t.Fatalf("source/status/severity = %s/%s/%s, want agent/open/major", d.Source, d.Status, d.Severity)
	}
	if d.FeatureID != p.FeatureID || d.RepoID != p.RepoID {
		t.Fatalf("feature/repo = %d/%d, want %d/%d from the pipeline row", d.FeatureID, d.RepoID, p.FeatureID, p.RepoID)
	}
	if d.PipelineRunID != p.ID || d.TestCaseID != 0 {
		t.Fatalf("pipeline_run_id/test_case_id = %d/%d, want %d/0", d.PipelineRunID, d.TestCaseID, p.ID)
	}
	if d.CreatedBy != "sentia-agent" {
		t.Fatalf("created_by = %q, want sentia-agent", d.CreatedBy)
	}
	if d.Title != "race in cache" || d.Description != "unsynchronized map write" ||
		d.Steps != "1. go test -race ./..." || d.Expected != "no data race" || d.Preconditions != "go1.24" {
		t.Fatalf("text fields not persisted: %+v", d)
	}
	evs := defectEventTuples(t, s, d.ID)
	if len(evs) != 1 || evs[0] != [3]string{"", "open", "sentia-agent"} {
		t.Fatalf("creation event = %v, want one (\"\" -> open, sentia-agent)", evs)
	}
}

func TestCreateAgentDefectSeverity(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{in: "", want: "major"},
		{in: "blocker", want: "blocker"},
		{in: "major", want: "major"},
		{in: "minor", want: "minor"},
	} {
		t.Run("severity_"+tc.in, func(t *testing.T) {
			s := openAgentDefectStore(t)
			p := mustPipeline(t, s, "coding")
			if _, err := s.CreateAgentDefect(p.ID, "t", tc.in, "", "", "", ""); err != nil {
				t.Fatalf("CreateAgentDefect: %v", err)
			}
			if got := firstDefect(t, s).Severity; got != tc.want {
				t.Fatalf("severity = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCreateAgentDefectRejectsInvalidSeverity(t *testing.T) {
	s := openAgentDefectStore(t)
	p := mustPipeline(t, s, "coding")
	if _, err := s.CreateAgentDefect(p.ID, "t", "critical", "", "", "", ""); err == nil {
		t.Fatal("an unrecognized severity must be rejected, not silently coerced")
	}
	if n := countDefects(t, s); n != 0 {
		t.Fatalf("invalid input created %d defects, want 0", n)
	}
}

func TestCreateAgentDefectIdempotent(t *testing.T) {
	s := openAgentDefectStore(t)
	p := mustPipeline(t, s, "coding")

	key1, err := s.CreateAgentDefect(p.ID, "same title", "major", "first", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	key2, err := s.CreateAgentDefect(p.ID, "same title", "blocker", "second", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if key1 != key2 {
		t.Fatalf("idempotent call returned a different key: %q vs %q", key1, key2)
	}
	if n := countDefects(t, s); n != 1 {
		t.Fatalf("defect count = %d, want 1", n)
	}
	if got := firstDefect(t, s).Description; got != "first" {
		t.Fatalf("existing defect was overwritten: description = %q", got)
	}
}

func TestCreateAgentDefectValidatesInput(t *testing.T) {
	s := openAgentDefectStore(t)
	p := mustPipeline(t, s, "coding")
	if _, err := s.CreateAgentDefect(p.ID, "   ", "major", "", "", "", ""); err == nil {
		t.Fatal("an empty title must be rejected")
	}
	if _, err := s.CreateAgentDefect(99999, "orphan", "major", "", "", "", ""); err == nil {
		t.Fatal("a missing pipeline must be rejected: the defect cannot be anchored")
	}
	if n := countDefects(t, s); n != 0 {
		t.Fatalf("invalid input created %d defects, want 0", n)
	}
}

// TestUpsertAutoDefectIsolatedFromAgentSource: the two automatic sources share
// the pipeline_run_id column. A test-failure upsert must never absorb an
// agent-reported defect with the same title (and vice versa).
func TestUpsertAutoDefectIsolatedFromAgentSource(t *testing.T) {
	s := openAgentDefectStore(t)
	p := mustPipeline(t, s, "coding")

	if _, err := s.CreateAgentDefect(p.ID, "shared title", "major", "agent finding", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertAutoDefect(p.ID, 0, "shared title", "test failure", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if n := countDefects(t, s); n != 2 {
		t.Fatalf("defect count = %d, want 2 (one per source)", n)
	}
}
