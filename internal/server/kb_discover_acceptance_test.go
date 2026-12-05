package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/kb"
	"sentia/internal/kbengine"
	"sentia/internal/model"
	"sentia/internal/store"
)

// capturingSearchEngine observes the request a real engine receives without
// replacing retrieval: A12 must prove the directory is absent from search
// before it is added and skipped before it is indexed.
type capturingSearchEngine struct {
	*engine.Engine
	req engine.SearchRequest
}

func (e *capturingSearchEngine) Search(ctx context.Context, req engine.SearchRequest) (engine.SearchOutcome, error) {
	e.req = req
	return e.Engine.Search(ctx, req)
}

// TestA12DiscoveryIsReadOnlyUntilAddedAndIndexed covers acceptance A12: the
// candidate list neither registers a base nor writes .kbvec; adding and
// explicitly indexing the directory are separate actions.
func TestA12DiscoveryIsReadOnlyUntilAddedAndIndexed(t *testing.T) {
	storage := t.TempDir()
	s, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	s.DataDir = storage
	home := t.TempDir()
	t.Setenv("HOME", home)
	analysis := filepath.Join(storage, "scv", "analysis")
	if err := os.MkdirAll(analysis, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(analysis, "order-svc.md"), []byte("# order-svc\nretry policy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Key: "P0012", Name: "A12"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}

	engineSvc, err := kbengine.Open(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = engineSvc.Close() }()
	rootFn := func(string) string { return filepath.Join(storage, "kb") }
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{}, nil, nil
	}
	sched := kb.NewScheduler(st, engineSvc.Engine,
		func(int64) (string, error) { return filepath.Join(storage, "kb", project.Key), nil },
		settings, kb.ResolverFor(rootFn))
	if err := st.SetKBProjectSettings(project.ID, map[string]string{
		"condense_enabled": "off", "query_translation": "off",
	}, 1); err != nil {
		t.Fatal(err)
	}
	capture := &capturingSearchEngine{Engine: engineSvc.Engine}
	kbSvc := kb.NewService(st, capture, rootFn,
		func() (language.ChatModel, error) { return nil, nil })
	kbSvc.SetScheduler(sched)
	s.KB = kbSvc
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sched.Start(ctx)

	// Before the directory is added, no searchable KB exists for this project.
	beforeAdd, err := kbSvc.Search(context.Background(), project.ID, 0, "retry policy", "en")
	if err == nil {
		t.Fatal("search before add must fail with an actionable not-built notice")
	}
	if !strings.Contains(strings.Join(beforeAdd.Notices, " "), "index not built") {
		t.Fatalf("pre-add notices = %+v, want an index-not-built notice", beforeAdd.Notices)
	}

	code, raw := designReq(t, app, token, "GET", "/api/kb/discover", nil)
	if code != 200 {
		t.Fatalf("discover = %d %s", code, raw)
	}
	var discovered kbDiscoverResponse
	if err := json.Unmarshal([]byte(raw), &discovered); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, candidate := range discovered.Candidates {
		if candidate.Path == realPathForTest(t, analysis) {
			found = true
		}
	}
	if !found {
		t.Fatalf("discover candidates = %+v, want the storage SCV analysis directory", discovered.Candidates)
	}
	var bases []model.KBBase
	if err := st.DB().Find(&bases).Error; err != nil {
		t.Fatal(err)
	}
	if len(bases) != 0 {
		t.Fatalf("discovery registered %d bases, want 0", len(bases))
	}
	kbAssertNoIndexFile(t, storage)

	code, raw = designReq(t, app, token, "POST", "/api/kb/bases", map[string]any{
		"project_id": project.ID, "name": "analysis", "root": analysis, "origin": "scv",
	})
	if code != 200 {
		t.Fatalf("add base = %d %s", code, raw)
	}
	var base model.KBBase
	if err := json.Unmarshal([]byte(raw), &base); err != nil {
		t.Fatal(err)
	}
	// Added but not indexed: the base is visible to management yet still
	// skipped by Service.Search, with a next-step notice naming the base.
	beforeIndex, err := kbSvc.Search(context.Background(), project.ID, 0, "retry policy", "en")
	if err == nil {
		t.Fatal("search before index must skip the unbuilt base")
	}
	baseID := "base-" + strconv.FormatInt(base.ID, 10)
	if !strings.Contains(strings.Join(beforeIndex.Notices, " "), baseID) {
		t.Fatalf("pre-index notices = %+v, want the unbuilt %s", beforeIndex.Notices, baseID)
	}

	code, raw = designReq(t, app, token, "POST", "/api/kb/index",
		map[string]any{"project_id": project.ID, "kb_id": base.ID})
	if code != 200 {
		t.Fatalf("index base = %d %s", code, raw)
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(analysis, ".kbvec")); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(analysis, ".kbvec")); err != nil {
		t.Fatalf("explicit indexing did not create .kbvec in the base directory: %v", err)
	}
	if _, err := kbSvc.Search(context.Background(), project.ID, 0, "retry policy", "en"); err != nil {
		t.Fatalf("search after index: %v", err)
	}
	searched := false
	for _, kb := range capture.req.KBs {
		if kb.ID == baseID {
			searched = true
		}
	}
	if !searched {
		t.Fatalf("engine KBs = %+v, want the indexed base %s", capture.req.KBs, baseID)
	}
}

// TestA15DetectedAddressesAreExposed covers acceptance A15's data side: the
// add-KB card reads kb/discover and the add-repo SCV tab reads repos/scv.
func TestA15DetectedAddressesAreExposed(t *testing.T) {
	storage := t.TempDir()
	s, _, app, token := designTestApp(t)
	s.DataDir = storage
	home := t.TempDir()
	t.Setenv("HOME", home)
	homeSCV := filepath.Join(home, ".scv")
	analysis := filepath.Join(homeSCV, "analysis")
	reposDir := filepath.Join(homeSCV, "repos")
	for _, dir := range []string{analysis, filepath.Join(reposDir, "order-svc")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	code, raw := designReq(t, app, token, "GET", "/api/kb/discover", nil)
	if code != 200 {
		t.Fatalf("discover = %d %s", code, raw)
	}
	var discovered kbDiscoverResponse
	if err := json.Unmarshal([]byte(raw), &discovered); err != nil {
		t.Fatal(err)
	}
	if len(discovered.Candidates) != 1 || discovered.Candidates[0].Path != realPathForTest(t, analysis) {
		t.Fatalf("discover candidates = %+v, want the home analysis address", discovered.Candidates)
	}

	code, raw = designReq(t, app, token, "GET", "/api/repos/scv", nil)
	if code != 200 {
		t.Fatalf("repos/scv = %d %s", code, raw)
	}
	var scv kbSCVResponse
	if err := json.Unmarshal([]byte(raw), &scv); err != nil {
		t.Fatal(err)
	}
	if scv.Home != realPathForTest(t, homeSCV) || scv.Analysis != realPathForTest(t, analysis) ||
		scv.ReposDir != realPathForTest(t, reposDir) {
		t.Fatalf("SCV addresses = %+v, want home/analysis/repos paths", scv)
	}
	if len(scv.Repos) != 1 || scv.Repos[0].Name != "order-svc" ||
		scv.Repos[0].Path != realPathForTest(t, filepath.Join(reposDir, "order-svc")) {
		t.Fatalf("SCV repos = %+v, want the detected order-svc directory", scv.Repos)
	}
}
