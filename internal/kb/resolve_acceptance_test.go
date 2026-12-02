package kb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	oneBase, err := st.AddKBBase(one.ID, "analysis", analysis, "scv", 1)
	if err != nil {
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

	// Service.Search, not just the KB list, must honor the project boundary:
	// the added base reaches the engine only for project one.
	if err := st.DB().Model(&model.KBIndex{}).Where("id > 0").Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}
	searchEngine := &searchFakeEngine{outcome: engine.SearchOutcome{
		Hits: []engine.Hit{{KB: "docs", ChunkID: "c", Text: "evidence"}},
	}}
	newModel := func() (language.ChatModel, error) { return &stubChatModel{}, nil }
	if _, err := NewService(st, searchEngine, rootFn, newModel).Search(context.Background(), one.ID, 0, "retry policy", "en"); err != nil {
		t.Fatalf("Search project one: %v", err)
	}
	oneIDs := map[string]bool{}
	for _, kb := range searchEngine.req.KBs {
		oneIDs[kb.ID] = true
	}
	if !oneIDs["base-"+itoa64ForTest(oneBase.ID)] {
		t.Fatalf("project one engine KBs = %+v, want its added base", searchEngine.req.KBs)
	}
	if _, err := NewService(st, searchEngine, rootFn, newModel).Search(context.Background(), two.ID, 0, "retry policy", "en"); err != nil {
		t.Fatalf("Search project two: %v", err)
	}
	for _, kb := range searchEngine.req.KBs {
		if kb.Root == analysis || kb.ID == "base-"+itoa64ForTest(oneBase.ID) {
			t.Fatalf("project two engine KBs = %+v, must not include project one's base", searchEngine.req.KBs)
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

// TestA16SharedRebuildIsVisibleToBothProjects covers acceptance A16 with a
// real rebuild: two projects add one directory, and after a rebuild requested
// by project one, both services immediately read the new published version
// from the shared index file without another sync.
func TestA16SharedRebuildIsVisibleToBothProjects(t *testing.T) {
	storage := t.TempDir()
	sharedRoot := filepath.Join(storage, "shared")
	for _, dir := range []string{sharedRoot, filepath.Join(storage, "docs")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sharedFile := filepath.Join(sharedRoot, "service.md")
	if err := os.WriteFile(sharedFile, []byte("# Service\nold version\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := store.OpenPlain(filepath.Join(t.TempDir(), "a16.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	one := &model.Project{Key: "PA16", Name: "One"}
	two := &model.Project{Key: "PB16", Name: "Two"}
	for _, project := range []*model.Project{one, two} {
		if err := st.DB().Create(project).Error; err != nil {
			t.Fatal(err)
		}
	}
	first, err := st.AddKBBase(one.ID, "shared-one", sharedRoot, "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.AddKBBase(two.ID, "shared-two", sharedRoot, "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.IndexID != second.IndexID {
		t.Fatalf("index ids = %d/%d, want one shared row", first.IndexID, second.IndexID)
	}

	rootFn := func(string) string { return storage }
	oneKBs, err := KBsForProject(st, rootFn, one.ID)
	if err != nil {
		t.Fatal(err)
	}
	twoKBs, err := KBsForProject(st, rootFn, two.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(oneKBs) != 2 || len(twoKBs) != 2 || oneKBs[1].IndexPath != twoKBs[1].IndexPath {
		t.Fatalf("shared KBs = %+v / %+v, want the same index file", oneKBs, twoKBs)
	}
	// Only the shared base is built; the docs pseudo-base stays unbuilt and
	// is skipped, so every hit comes from the shared index.
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", first.IndexID).Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}

	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = real.Close() }()
	if _, err := real.Index(context.Background(), oneKBs[1], engine.IndexOptions{Profile: engine.ProfileLite}, nil); err != nil {
		t.Fatalf("Index shared base: %v", err)
	}
	if err := st.SetKBProjectSettings(one.ID, map[string]string{"condense_enabled": "off", "query_translation": "off"}, 1); err != nil {
		t.Fatal(err)
	}
	if err := st.SetKBProjectSettings(two.ID, map[string]string{"condense_enabled": "off", "query_translation": "off"}, 1); err != nil {
		t.Fatal(err)
	}
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite},
			engine.QueryOptions{CondenseEnabled: engine.Bool(false)}, nil, nil
	}
	kbsFn := func(*store.Store, int64) ([]engine.KB, error) { return oneKBs, nil }
	sched := NewScheduler(st, real, func(int64) (string, error) { return storage, nil }, settings, kbsFn)
	newModel := func() (language.ChatModel, error) { return &stubChatModel{}, nil }
	svcOne := NewService(st, real, rootFn, newModel)
	svcTwo := NewService(st, real, rootFn, newModel)

	oneBefore := projectSearchText(t, svcOne, one.ID)
	twoBefore := projectSearchText(t, svcTwo, two.ID)
	if !strings.Contains(oneBefore.text, "old version") || !strings.Contains(twoBefore.text, "old version") {
		t.Fatalf("before rebuild = %q / %q, want the shared old version", oneBefore.text, twoBefore.text)
	}

	if err := os.WriteFile(sharedFile, []byte("# Service\nnew version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Start(ctx)
	if err := sched.Rebuild(ctx, one.ID, first.ID, 1); err != nil {
		t.Fatalf("Rebuild from project one: %v", err)
	}
	waitForRebuildAudit(t, st)
	deadline := time.Now().Add(10 * time.Second)
	var row model.KBIndex
	for time.Now().Before(deadline) {
		if err := st.DB().Where("id = ?", first.IndexID).First(&row).Error; err == nil && row.Status == StatusReady {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := st.DB().Where("id = ?", first.IndexID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != StatusReady {
		t.Fatalf("status after rebuild = %q, want ready", row.Status)
	}

	oneAfter := projectSearchText(t, svcOne, one.ID)
	twoAfter := projectSearchText(t, svcTwo, two.ID)
	for name, got := range map[string]publishedView{"project one": oneAfter, "project two": twoAfter} {
		if !strings.Contains(got.text, "new version") || strings.Contains(got.text, "old version") {
			t.Errorf("%s after rebuild = %q, want the new published version", name, got.text)
		}
		if !got.builtAt.After(twoBefore.builtAt) {
			t.Errorf("%s built_at = %v, want a newer published version than %v", name, got.builtAt, twoBefore.builtAt)
		}
	}
}

type publishedView struct {
	text    string
	builtAt time.Time
}

func projectSearchText(t *testing.T, svc *Service, projectID int64) publishedView {
	t.Helper()
	res, err := svc.Search(context.Background(), projectID, 0, "version", "en")
	if err != nil {
		t.Fatalf("Service.Search project %d: %v", projectID, err)
	}
	view := publishedView{}
	for _, hit := range res.Outcome.Hits {
		view.text += hit.Text + "\n"
	}
	for _, info := range res.Outcome.KBs {
		if info.BuiltAt.After(view.builtAt) {
			view.builtAt = info.BuiltAt
		}
	}
	return view
}
