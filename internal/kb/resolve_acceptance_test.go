package kb

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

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
	rootFn := func(string) string { return root }
	kbs, err := KBsForProject(st, rootFn, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kbs) < 2 || kbs[0].ID != "docs" || kbs[1].ID != "base-"+itoa64ForTest(base.ID) {
		t.Fatalf("KB list = %+v, want docs plus the analysis base", kbs)
	}
	// Both indexes must be real and published; Service.Search skips an
	// unbuilt KB, which would hide a missing global ranking.
	if err := st.DB().Model(&model.KBIndex{}).Where("id > 0").Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}
	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = real.Close() }()
	for _, kb := range kbs {
		if _, err := real.Index(context.Background(), kb, engine.IndexOptions{Profile: engine.ProfileCustom}, nil); err != nil {
			t.Fatalf("Index %s: %v", kb.ID, err)
		}
	}
	if err := st.SetKBProjectSettings(project.ID, map[string]string{
		"condense_enabled": "off", "query_translation": "off",
		"rerank_enabled": "on", "rerank_type": "llm",
	}, 1); err != nil {
		t.Fatal(err)
	}
	model := &scriptedRerankModel{rank: reverseRerank}
	svc := NewService(st, real, rootFn, func() (language.ChatModel, error) { return model, nil })

	res, err := svc.Search(context.Background(), project.ID, 0, "retry policy", "en")
	if err != nil {
		t.Fatalf("Service.Search: %v", err)
	}

	// One ranked list, not two per-KB lists: each hit names its own KB and
	// points at a real file that the UI could open.
	if len(res.Outcome.Hits) != 2 {
		t.Fatalf("hits = %+v, want one global list of two hits", res.Outcome.Hits)
	}
	seen := map[string]string{}
	for i, hit := range res.Outcome.Hits {
		if hit.Rank != i+1 {
			t.Errorf("hit %d rank = %d, want %d", i, hit.Rank, i+1)
		}
		seen[hit.KB] = hit.Path
		if _, err := os.Stat(hit.Path); err != nil {
			t.Errorf("citation target %s is not a real file: %v", hit.Path, err)
		}
	}
	realDocs, err := filepath.EvalSymlinks(docs)
	if err != nil {
		t.Fatal(err)
	}
	realAnalysis, err := filepath.EvalSymlinks(analysis)
	if err != nil {
		t.Fatal(err)
	}
	wantPaths := map[string]string{
		"docs":                           filepath.Join(realDocs, "evidence.md"),
		"base-" + itoa64ForTest(base.ID): filepath.Join(realAnalysis, "evidence.md"),
	}
	for kb, path := range wantPaths {
		if seen[kb] != path {
			t.Errorf("path for %s = %q, want %q", kb, seen[kb], path)
		}
	}

	var reranks int
	for _, stage := range res.Stages {
		if stage.Name == engine.StageRerank {
			reranks++
			if stage.Configured != "llm" || stage.Ran != "llm" || stage.Err != nil {
				t.Errorf("rerank stage = %+v, want configured=llm, ran=llm and no fallback", stage)
			}
		}
	}
	if reranks != 1 || model.rerankCalls() != 1 {
		t.Fatalf("rerank stages = %d, model calls = %d, want one global rerank", reranks, model.rerankCalls())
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
