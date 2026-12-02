package kbengine

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/agenttools"
	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

type r4SearchEngine struct {
	req engine.SearchRequest
}

func (e *r4SearchEngine) Search(_ context.Context, req engine.SearchRequest) (engine.SearchOutcome, error) {
	e.req = req
	out := engine.SearchOutcome{
		Hits: []engine.Hit{{KB: req.KBs[0].ID, ChunkID: "c1", Path: "/kb/a.md", Text: "evidence", Rank: 1}},
	}
	for _, k := range req.KBs {
		out.KBs = append(out.KBs, engine.IndexInfo{KB: k.ID, BuiltAt: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)})
	}
	return out, nil
}

func newR4Fixture(t *testing.T, docsStatus string) (*agenttools.Result, agenttools.KBSearchCard, *r4SearchEngine) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/r4-states.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Key: "PR4", Name: "R4 states"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKBBase(project.ID, "analysis", t.TempDir(), "manual", 1); err != nil {
		t.Fatal(err)
	}
	storage := t.TempDir()
	rootFn := func(string) string { return storage }
	kbs, err := kb.KBsForProject(st, rootFn, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kbs) != 2 {
		t.Fatalf("KBs = %+v, want docs plus one base", kbs)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id > 0").Update("status", kb.StatusReady).Error; err != nil {
		t.Fatal(err)
	}
	docs, err := st.GetOrCreateKBIndex(filepath.Join(rootFn("PR4"), "docs"), project.ID, "docs")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", docs.ID).Update("status", docsStatus).Error; err != nil {
		t.Fatal(err)
	}

	eng := &r4SearchEngine{}
	svc := kb.NewService(st, eng, rootFn, func() (language.ChatModel, error) { return &redlineModel{}, nil })
	res, err := redlineEntry(t).Run(context.Background(), &agenttools.Deps{
		St: st, KB: svc, ProjectID: project.ID, SessionID: 0, Language: "en",
	}, map[string]any{"query": "retry policy"})
	if err != nil {
		t.Fatal(err)
	}
	card, ok := res.Card.(agenttools.KBSearchCard)
	if !ok {
		t.Fatalf("card = %T, want KBSearchCard", res.Card)
	}
	return &res, card, eng
}

func indexOf(card agenttools.KBSearchCard, id string) map[string]any {
	for _, row := range card.Indexes {
		if row["kb"] == id {
			return row
		}
	}
	return nil
}

// TestR4ServiceSearchAppliesIndexStates covers red line R4 beyond status
// mapping: a missing, stale or failed KB is skipped with a next-step notice,
// while has-updates stays searchable and carries the built-at marker.
func TestR4ServiceSearchAppliesIndexStates(t *testing.T) {
	cases := []struct {
		name, status, notice string
		skipped              bool
	}{
		{"missing", kb.StatusNotBuilt, "index not built", true},
		{"stale", kb.StatusNeedsRebuild, "needs a manual full rebuild", true},
		{"failed", kb.StatusFailed, "unavailable after a failed index job", true},
		{"has_updates", kb.StatusHasUpdates, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, card, eng := newR4Fixture(t, tc.status)
			var searched []string
			for _, k := range eng.req.KBs {
				searched = append(searched, k.ID)
			}
			hasDocs := false
			for _, id := range searched {
				if id == "docs" {
					hasDocs = true
				}
			}
			if hasDocs == tc.skipped {
				t.Fatalf("engine KBs = %v, want docs searched=%v", searched, !tc.skipped)
			}
			if indexOf(card, "base-1") == nil {
				t.Fatalf("card indexes = %+v, want the ready base", card.Indexes)
			}
			if tc.skipped {
				if !strings.Contains(res.Content, tc.notice) {
					t.Fatalf("search content = %q, want notice %q", res.Content, tc.notice)
				}
				return
			}
			docs := indexOf(card, "docs")
			if docs == nil {
				t.Fatalf("card indexes = %+v, want the has-updates docs KB", card.Indexes)
			}
			if docs["status"] != kb.StatusHasUpdates {
				t.Errorf("docs status marker = %v, want %q", docs["status"], kb.StatusHasUpdates)
			}
			if docs["built_at"] != "2026-12-01T08:00:00Z" {
				t.Errorf("docs built_at = %v, want the published build time", docs["built_at"])
			}
			if !strings.Contains(res.Content, "stale: has_updates") {
				t.Fatalf("search content = %q, want the has-updates marker", res.Content)
			}
		})
	}
}
