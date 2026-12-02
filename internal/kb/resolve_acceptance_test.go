package kb

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/agenttools"
	"sentia/internal/model"
	"sentia/internal/store"
)

// TestA9CrossDocumentAndCodeEvidenceIsOneGlobalList covers acceptance A9: one
// ranked list carries both the docs KB and the selected SCV analysis KB, each
// with its id, a real file path and line range for the UI to open.
func TestA9CrossDocumentAndCodeEvidenceIsOneGlobalList(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/a9.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	analysis := filepath.Join(root, "analysis")
	for dir, body := range map[string]string{
		docs:     "# Product note\nretry policy\n",
		analysis: "# order-svc analysis\nretry policy implementation\n",
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "evidence.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	project := &model.Project{Key: "P0009", Name: "A9"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	base, err := st.AddKBBase(project.ID, "analysis", analysis, "scv", 1)
	if err != nil {
		t.Fatal(err)
	}
	kbs, err := KBsForProject(st, func(string) string { return root }, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kbs) < 2 || kbs[0].ID != "docs" || kbs[1].ID != "base-"+itoa64ForTest(base.ID) {
		t.Fatalf("KB list = %+v, want docs plus the analysis base", kbs)
	}

	docPath := filepath.Join(docs, "evidence.md")
	codePath := filepath.Join(analysis, "evidence.md")
	searcher := acceptanceSearcher{result: agenttools.KBSearchResult{Outcome: engine.SearchOutcome{
		Hits: []engine.Hit{
			{KB: "docs", ChunkID: "d1", Path: docPath, Source: "evidence.md", Lines: engine.LineRange{Start: 2, End: 2}, Text: "retry policy", Rank: 1},
			{KB: "base-" + itoa64ForTest(base.ID), ChunkID: "c1", Path: codePath, Source: "evidence.md", Lines: engine.LineRange{Start: 2, End: 2}, Text: "retry policy implementation", Rank: 2},
		},
	}}}
	entry := kbSearchEntry(t)
	res, err := entry.Run(context.Background(), &agenttools.Deps{KB: searcher, ProjectID: project.ID},
		map[string]any{"query": "retry policy"})
	if err != nil {
		t.Fatal(err)
	}
	card := res.Card.(agenttools.KBSearchCard)
	if len(card.Evidence) != 2 {
		t.Fatalf("evidence = %+v, want one global list of two hits", card.Evidence)
	}
	want := []struct {
		kb   string
		path string
		line string
	}{
		{"docs", docPath, "2"},
		{"base-" + itoa64ForTest(base.ID), codePath, "2"},
	}
	for i, item := range want {
		if card.Evidence[i]["kb"] != item.kb || card.Evidence[i]["path"] != item.path || card.Evidence[i]["lines"] != item.line {
			t.Errorf("evidence[%d] = %+v, want %+v", i, card.Evidence[i], item)
		}
		if _, err := os.Stat(item.path); err != nil {
			t.Errorf("citation target %s is not a real file: %v", item.path, err)
		}
	}
}

// TestA11ProjectScopeIsolation covers acceptance A11: adding a directory in
// one project does not add it to another; a second directory added to both is
// visible in both.
func TestA11ProjectScopeIsolation(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/a11.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	one := &model.Project{Key: "P0011", Name: "One"}
	two := &model.Project{Key: "P0012", Name: "Two"}
	for _, project := range []*model.Project{one, two} {
		if err := st.DB().Create(project).Error; err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	analysis := filepath.Join(root, "analysis")
	shared := filepath.Join(root, "shared")
	for _, dir := range []string{analysis, shared} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.AddKBBase(one.ID, "analysis", analysis, "scv", 1); err != nil {
		t.Fatal(err)
	}
	rootFn := func(string) string { return root }
	inOne, err := KBsForProject(st, rootFn, one.ID)
	if err != nil {
		t.Fatal(err)
	}
	inTwo, err := KBsForProject(st, rootFn, two.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(inOne) != 2 || len(inTwo) != 1 {
		t.Fatalf("KB counts = %d/%d, want 2 in project one and 1 in project two", len(inOne), len(inTwo))
	}
	for _, kb := range inTwo {
		if kb.Root == analysis {
			t.Fatal("the other project must not see a base it did not add")
		}
	}

	if _, err := st.AddKBBase(one.ID, "shared-one", shared, "manual", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKBBase(two.ID, "shared-two", shared, "manual", 1); err != nil {
		t.Fatal(err)
	}
	inOne, err = KBsForProject(st, rootFn, one.ID)
	if err != nil {
		t.Fatal(err)
	}
	inTwo, err = KBsForProject(st, rootFn, two.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(inOne) != 3 || len(inTwo) != 2 {
		t.Fatalf("KB counts after sharing = %d/%d, want 3/2", len(inOne), len(inTwo))
	}
	seen := map[string]bool{}
	for _, kb := range append(inOne, inTwo...) {
		if kb.Root == realKBRoot(shared) {
			seen[kb.IndexPath] = true
		}
	}
	if len(seen) != 1 {
		t.Fatalf("shared index paths = %v, want one path", seen)
	}
}
