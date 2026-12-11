// defect_drafts_test.go: store-layer coverage for the human-gated draft lane.
// Proves topic-level drafts with multiple evidence items, idempotent merges,
// unverified rejection, and the confirm/reject transitions.
package store

import (
	"encoding/json"
	"strings"
	"testing"

	"sentia/internal/keys"
	"sentia/internal/model"
)

func openDraftStore(t *testing.T) *Store {
	t.Helper()
	s := openDefectStore(t)
	if err := s.db.AutoMigrate(&model.ReviewRun{}, &model.DefectDraft{}); err != nil {
		t.Fatal(err)
	}
	if err := keys.Register(s.db); err != nil {
		t.Fatal(err)
	}
	return s
}

func mustReviewRun(t *testing.T, s *Store) (*model.AgentPipeline, *model.ReviewRun) {
	t.Helper()
	p := mustPipeline(t, s, "success")
	r := &model.ReviewRun{
		PipelineID: p.ID, RepoID: p.RepoID, FeatureID: p.FeatureID,
		BaseSHA: "aaa111", HeadSHA: "bbb222", BaseRef: "refs/heads/main",
		Trigger: "post_approval", Status: ReviewStatusRunning, Executor: "woca",
	}
	if err := s.CreateReviewRun(r); err != nil {
		t.Fatal(err)
	}
	return p, r
}

func evidenceJSON(t *testing.T, items ...model.DefectEvidenceItem) string {
	t.Helper()
	raw, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func countDrafts(t *testing.T, s *Store) int64 {
	t.Helper()
	var n int64
	if err := s.db.Model(&model.DefectDraft{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func draftEvidence(t *testing.T, raw string) []model.DefectEvidenceItem {
	t.Helper()
	var items []model.DefectEvidenceItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatal(err)
	}
	return items
}

func TestCreateDefectDraftTopicWithEvidence(t *testing.T) {
	s := openDraftStore(t)
	p, r := mustReviewRun(t, s)
	ev := evidenceJSON(t,
		model.DefectEvidenceItem{FileLine: "internal/agent/woca.go:125", RuleID: "G404", Snippet: "unsynchronized map"},
		model.DefectEvidenceItem{FileLine: "internal/agent/runner.go:449", RuleID: "llm:concurrency"},
		model.DefectEvidenceItem{FileLine: "internal/store/defects.go:244", RuleID: "G404"},
	)
	id, created, err := s.CreateDefectDraft(r.ID, p.ID, "shared cache has a data race", "", "three files race on the same map", ev)
	if err != nil {
		t.Fatalf("CreateDefectDraft: %v", err)
	}
	if !created || id == 0 {
		t.Fatalf("created=%v id=%d, want a new draft", created, id)
	}
	d, err := s.GetDefectDraft(id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != DraftStatusDraft || d.Severity != "major" {
		t.Fatalf("status/severity = %s/%s, want draft/major", d.Status, d.Severity)
	}
	if d.ReviewRunID != r.ID || d.PipelineID != p.ID || d.RepoID != p.RepoID || d.FeatureID != p.FeatureID {
		t.Fatalf("anchors not inherited from review run: %+v", d)
	}
	if d.BaseSHA != r.BaseSHA || d.HeadSHA != r.HeadSHA {
		t.Fatalf("SHA anchors = %s/%s, want %s/%s", d.BaseSHA, d.HeadSHA, r.BaseSHA, r.HeadSHA)
	}
	if got := draftEvidence(t, d.Evidence); len(got) != 3 || got[0].FileLine != "internal/agent/woca.go:125" {
		t.Fatalf("evidence not preserved as an array: %+v", got)
	}
}

func TestCreateDefectDraftIdempotentMergesEvidence(t *testing.T) {
	s := openDraftStore(t)
	p, r := mustReviewRun(t, s)
	first := evidenceJSON(t, model.DefectEvidenceItem{FileLine: "a.go:1", RuleID: "G404"})
	id1, created, err := s.CreateDefectDraft(r.ID, p.ID, "same topic", "major", "d1", first)
	if err != nil || !created {
		t.Fatalf("first call: created=%v err=%v", created, err)
	}
	second := evidenceJSON(t,
		model.DefectEvidenceItem{FileLine: "a.go:1", RuleID: "G404"}, // duplicate
		model.DefectEvidenceItem{FileLine: "b.go:20", RuleID: "llm:race"},
	)
	id2, created, err := s.CreateDefectDraft(r.ID, p.ID, "same topic", "blocker", "d2", second)
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if created || id2 != id1 {
		t.Fatalf("repeat topic created=%v id=%d, want false / %d", created, id2, id1)
	}
	if n := countDrafts(t, s); n != 1 {
		t.Fatalf("draft count = %d, want 1", n)
	}
	d, _ := s.GetDefectDraft(id1)
	if d.Description != "d1" || d.Severity != "major" {
		t.Fatalf("existing draft overwritten: %s / %s", d.Description, d.Severity)
	}
	if got := draftEvidence(t, d.Evidence); len(got) != 2 || got[1].FileLine != "b.go:20" {
		t.Fatalf("evidence not merged and deduped: %+v", got)
	}
}

func TestCreateDefectDraftRejectsUnverified(t *testing.T) {
	s := openDraftStore(t)
	p, r := mustReviewRun(t, s)
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "empty array", raw: "[]"},
		{name: "malformed", raw: "{not json"},
		{name: "missing file_line", raw: `[{"rule_id":"G404"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := s.CreateDefectDraft(r.ID, p.ID, "t", "major", "", tc.raw); err == nil {
				t.Fatal("unverified finding must be rejected")
			}
		})
	}
	if n := countDrafts(t, s); n != 0 {
		t.Fatalf("invalid input created %d drafts, want 0", n)
	}
}

func TestCreateDefectDraftValidatesInput(t *testing.T) {
	s := openDraftStore(t)
	p, r := mustReviewRun(t, s)
	ev := evidenceJSON(t, model.DefectEvidenceItem{FileLine: "a.go:1", RuleID: "G404"})
	if _, _, err := s.CreateDefectDraft(r.ID, p.ID, "   ", "major", "", ev); err == nil {
		t.Fatal("empty title must be rejected")
	}
	if _, _, err := s.CreateDefectDraft(r.ID, p.ID, "t", "critical", "", ev); err == nil {
		t.Fatal("unknown severity must be rejected")
	}
	if _, _, err := s.CreateDefectDraft(99999, p.ID, "t", "major", "", ev); err == nil {
		t.Fatal("missing review run must be rejected")
	}
	if n := countDrafts(t, s); n != 0 {
		t.Fatalf("invalid input created %d drafts, want 0", n)
	}
}

func TestConfirmDefectDraft(t *testing.T) {
	s := openDraftStore(t)
	p, r := mustReviewRun(t, s)
	ev := evidenceJSON(t, model.DefectEvidenceItem{FileLine: "a.go:1", RuleID: "G404", Snippet: "map write"})
	id, _, err := s.CreateDefectDraft(r.ID, p.ID, "race in cache", "blocker", "unsynchronized", ev)
	if err != nil {
		t.Fatal(err)
	}
	key, err := s.ConfirmDefectDraft(id, "reviewer")
	if err != nil {
		t.Fatalf("ConfirmDefectDraft: %v", err)
	}
	if !strings.HasPrefix(key, "DF") {
		t.Fatalf("defect key = %q, want DF0001-style", key)
	}
	d := firstDefect(t, s)
	if d.Source != "review" || d.Status != "open" || d.CreatedBy != "reviewer" || d.Severity != "blocker" {
		t.Fatalf("formal defect = %+v, want source=review open reviewer blocker", d)
	}
	if d.FeatureID != p.FeatureID || d.RepoID != p.RepoID || d.PipelineRunID != p.ID {
		t.Fatalf("formal defect anchors = %d/%d/%d, want %d/%d/%d", d.FeatureID, d.RepoID, d.PipelineRunID, p.FeatureID, p.RepoID, p.ID)
	}
	if !strings.Contains(d.Steps, "a.go:1") || !strings.Contains(d.Steps, "G404") {
		t.Fatalf("evidence not rendered into Steps: %q", d.Steps)
	}
	evs := defectEventTuples(t, s, d.ID)
	if len(evs) != 1 || evs[0] != [3]string{"", "open", "reviewer"} {
		t.Fatalf("creation event = %v, want one (\"\" -> open, reviewer)", evs)
	}
	draft, _ := s.GetDefectDraft(id)
	if draft.Status != DraftStatusConfirmed || draft.ConfirmedBy != "reviewer" || draft.DefectID != d.ID {
		t.Fatalf("draft not marked confirmed: %+v", draft)
	}
	if _, err := s.ConfirmDefectDraft(id, "reviewer"); err == nil {
		t.Fatal("a confirmed draft must not create a second defect")
	}
	if n := countDefects(t, s); n != 1 {
		t.Fatalf("defect count = %d, want 1", n)
	}
}

func TestRejectDefectDraft(t *testing.T) {
	s := openDraftStore(t)
	p, r := mustReviewRun(t, s)
	ev := evidenceJSON(t, model.DefectEvidenceItem{FileLine: "a.go:1", RuleID: "G404"})
	id, _, err := s.CreateDefectDraft(r.ID, p.ID, "noise", "minor", "", ev)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RejectDefectDraft(id, "reviewer"); err != nil {
		t.Fatal(err)
	}
	d, _ := s.GetDefectDraft(id)
	if d.Status != DraftStatusRejected || d.ConfirmedBy != "reviewer" {
		t.Fatalf("draft = %+v, want rejected by reviewer", d)
	}
	if n := countDefects(t, s); n != 0 {
		t.Fatalf("reject created %d formal defects, want 0", n)
	}
	if err := s.RejectDefectDraft(id, "reviewer"); err == nil {
		t.Fatal("a rejected draft must not flip back to draft")
	}
}

func TestListDefectDrafts(t *testing.T) {
	s := openDraftStore(t)
	p, r := mustReviewRun(t, s)
	ev := evidenceJSON(t, model.DefectEvidenceItem{FileLine: "a.go:1", RuleID: "G404"})
	if _, _, err := s.CreateDefectDraft(r.ID, p.ID, "one", "minor", "", ev); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListDefectDrafts("", r.ID, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("ListDefectDrafts = %d rows, err=%v, want 1", len(rows), err)
	}
	rows, err = s.ListDefectDrafts(DraftStatusConfirmed, 0, p.ID)
	if err != nil || len(rows) != 0 {
		t.Fatalf("confirmed filter = %d rows, err=%v, want 0", len(rows), err)
	}
}
