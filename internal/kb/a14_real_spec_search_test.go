package kb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/model"
	"sentia/internal/store"
)

// TestA14FinalizedSpecIsSearchableInRealIndex covers acceptance A14 with the
// whole document path: a human finalizes a spec shard, the post-commit sync
// materializes it, kbcli updates its real index, and a real published-index
// search returns the spec's own text. No canned hit or outcome is involved.
func TestA14FinalizedSpecIsSearchableInRealIndex(t *testing.T) {
	fx := newMaterializeFixture(t)
	docsRoot := filepath.Join(fx.root, "docs")
	initial, err := MaterializeFeature(fx.st, docsRoot, fx.feature1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(initial) == 0 {
		t.Fatal("the feature materialized no documents")
	}

	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = real.Close() }()
	kb := engine.KB{ID: "docs", Root: docsRoot, IndexPath: filepath.Join(docsRoot, ".kbvec")}
	if _, err := real.Index(context.Background(), kb, engine.IndexOptions{Profile: engine.ProfileLite}, nil); err != nil {
		t.Fatalf("Index docs before finalize: %v", err)
	}

	row := model.KBIndex{RootPath: realKBRoot(docsRoot), Kind: "docs", RootProjectID: fx.project.ID}
	if err := fx.st.DB().Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := fx.st.DB().Model(&model.KBIndex{}).Where("id = ?", row.ID).Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}

	sr := &model.SystemRequirement{
		Key: "SR0001", FeatureID: fx.feature1.ID, RepoID: fx.repo.ID,
		Title: "Retry policy", Description: "retry policy specification",
	}
	if err := fx.st.CreateSystemRequirement(sr); err != nil {
		t.Fatal(err)
	}
	const marker = "QUANTUM RETRY SPEC MARKER waits two hundred milliseconds"
	if _, err := fx.st.SaveSpec(fx.feature1.ID, sr.ID, marker); err != nil {
		t.Fatalf("SaveSpec: %v", err)
	}
	if err := fx.st.FinalizeSpec(fx.feature1.ID, sr.ID); err != nil {
		t.Fatalf("FinalizeSpec: %v", err)
	}

	recorder := &a4RecordingEngine{Engine: real}
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	kbs := func(*store.Store, int64) ([]engine.KB, error) { return []engine.KB{kb}, nil }
	sched := NewScheduler(fx.st, recorder, func(int64) (string, error) { return fx.root, nil }, settings, kbs)

	result, err := sched.SyncNow(context.Background(), fx.project.ID)
	if err != nil {
		t.Fatalf("SyncNow after finalize: %v", err)
	}
	recorder.mu.Lock()
	updates, info := recorder.updates, recorder.info
	recorder.mu.Unlock()
	if updates != 1 || result.Updates != 1 {
		t.Fatalf("updates = %d/%d, want one materialization update", result.Updates, updates)
	}
	if info.SourceTag != "kbcli-sync" || info.Changed == 0 {
		t.Fatalf("Update info = %+v, want a tagged rebuild with changed files", info)
	}

	specPath := filepath.Join(docsRoot, "features", fx.feature1.Key, "specs", "SR0001.md")
	body, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("finalized spec was not materialized at %s: %v", specPath, err)
	}
	if !strings.Contains(string(body), marker) {
		t.Fatalf("materialized spec = %q, want the finalized text", body)
	}

	// Search the published index the sync just wrote, with the host's own
	// Service so the same policy and project scoping as chat apply.
	if err := fx.st.SetKBProjectSettings(fx.project.ID, map[string]string{"condense_enabled": "off"}, 1); err != nil {
		t.Fatal(err)
	}
	svc := NewService(fx.st, real, func(string) string { return fx.root },
		func() (language.ChatModel, error) { return &stubChatModel{}, nil })
	res, err := svc.Search(context.Background(), fx.project.ID, 0, "QUANTUM RETRY SPEC MARKER", "en")
	if err != nil {
		t.Fatalf("Search published spec: %v", err)
	}
	var found bool
	for _, hit := range res.Outcome.Hits {
		if hit.Path == specPath || (strings.Contains(hit.Source, "specs/SR0001.md") && strings.Contains(hit.Text, marker)) {
			found = true
		}
	}
	if !found {
		t.Fatalf("published hits = %+v, want the finalized spec text", res.Outcome.Hits)
	}
	if res.Statuses["docs"] != StatusReady {
		t.Fatalf("docs status = %q, want ready after the update", res.Statuses["docs"])
	}
}
