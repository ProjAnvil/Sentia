package kb

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/ProjAnvil/kbcli/engine/index"

	"sentia/internal/model"
	"sentia/internal/store"
)

// a4RecordingEngine observes one real kbcli engine. It delegates every call,
// so changed-file detection and embedding stay the engine's own work, while
// remembering the Update target and source tag the host chose.
type a4RecordingEngine struct {
	*engine.Engine
	mu        sync.Mutex
	updates   int
	kb        engine.KB
	target    string
	sourceTag string
	info      engine.IndexInfo
}

func (e *a4RecordingEngine) Update(ctx context.Context, kb engine.KB, target, sourceTag string, progress func(engine.Progress)) (engine.IndexInfo, error) {
	info, err := e.Engine.Update(ctx, kb, target, sourceTag, progress)
	e.mu.Lock()
	e.updates++
	e.kb, e.target, e.sourceTag, e.info = kb, target, sourceTag, info
	e.mu.Unlock()
	return info, err
}

func payloadSources(t *testing.T, indexPath string) map[string]index.FileState {
	t.Helper()
	_, _, states, err := index.ReadPayload(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]index.FileState, len(states))
	for _, state := range states {
		out[state.Path] = state
	}
	return out
}

// reembeddedPaths compares the index's own per-file state. A file whose hash
// or chunk count changed is the file whose vectors the engine replaced; a file
// whose state is byte-identical was skipped by Update.
func reembeddedPaths(before, after map[string]index.FileState) []string {
	var out []string
	for path, state := range after {
		old, ok := before[path]
		if !ok || old.SHA256 != state.SHA256 || old.Chunks != state.Chunks {
			out = append(out, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

// TestA4OnlyChangedFeaturePathsAreEmbedded covers acceptance A4 with a real
// index. After one feature changes, the engine must stamp the host's source
// tag and replace vectors only for that feature's files; the other feature's
// files keep the exact index state they had before the update.
func TestA4OnlyChangedFeaturePathsAreEmbedded(t *testing.T) {
	fx := newMaterializeFixture(t)
	docsRoot := filepath.Join(fx.root, "docs")
	fx.addPRD(t, fx.feature1.ID, 0, "one.md", "one body")
	fx.addPRD(t, fx.feature2.ID, 0, "two.md", "two body")
	files1, err := MaterializeFeature(fx.st, docsRoot, fx.feature1.ID)
	if err != nil {
		t.Fatal(err)
	}
	files2, err := MaterializeFeature(fx.st, docsRoot, fx.feature2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files1) == 0 || len(files2) == 0 {
		t.Fatalf("materialized files = %d/%d, want both feature folders", len(files1), len(files2))
	}

	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = real.Close() }()
	kb := engine.KB{ID: "docs", Root: docsRoot, IndexPath: filepath.Join(docsRoot, ".kbvec")}
	if _, err := real.Index(context.Background(), kb, engine.IndexOptions{Profile: engine.ProfileLite}, nil); err != nil {
		t.Fatalf("Index docs: %v", err)
	}
	indexPath := kb.IndexPath
	before := payloadSources(t, indexPath)
	if len(before) < len(files1)+len(files2) {
		t.Fatalf("indexed files = %d, want at least %d", len(before), len(files1)+len(files2))
	}

	var feature model.Feature
	if err := fx.st.DB().Where("id = ?", fx.feature1.ID).First(&feature).Error; err != nil {
		t.Fatal(err)
	}
	feature.Title = "Feature One Renamed"
	if err := fx.st.UpdateFeature(&feature); err != nil {
		t.Fatalf("UpdateFeature: %v", err)
	}

	row := model.KBIndex{RootPath: realKBRoot(docsRoot), Kind: "docs", RootProjectID: fx.project.ID}
	if err := fx.st.DB().Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	recorder := &a4RecordingEngine{Engine: real}
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	kbs := func(*store.Store, int64) ([]engine.KB, error) { return []engine.KB{kb}, nil }
	sched := NewScheduler(fx.st, recorder, func(int64) (string, error) { return fx.root, nil }, settings, kbs)

	result, err := sched.SyncNow(context.Background(), fx.project.ID)
	if err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	recorder.mu.Lock()
	updates, target, sourceTag, updatedKB, info := recorder.updates, recorder.target, recorder.sourceTag, recorder.kb, recorder.info
	recorder.mu.Unlock()
	if updates != 1 || result.Updates != 1 {
		t.Fatalf("updates = %d/%d, want one host and engine update", result.Updates, updates)
	}
	if updatedKB.ID != "docs" || target != "" || sourceTag != "kbcli-sync" {
		t.Fatalf("Update(kb=%q, target=%q, sourceTag=%q), want docs, the whole root and kbcli-sync",
			updatedKB.ID, target, sourceTag)
	}
	if info.SourceTag != sourceTag || info.Changed == 0 || info.Removed != 0 {
		t.Fatalf("Update info = %+v, want the stamped tag and changed files only", info)
	}

	after := payloadSources(t, indexPath)
	embedded := reembeddedPaths(before, after)
	want := make([]string, 0, len(files1))
	for _, file := range files1 {
		rel, err := filepath.Rel(docsRoot, file.Path)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, filepath.ToSlash(rel))
	}
	sort.Strings(want)
	if info.Changed != len(want) {
		t.Fatalf("engine re-embedded %d files, want %d", info.Changed, len(want))
	}
	if strings.Join(embedded, ",") != strings.Join(want, ",") {
		t.Fatalf("re-embedded paths = %v, want only %v", embedded, want)
	}
	for _, file := range files2 {
		rel, err := filepath.Rel(docsRoot, file.Path)
		if err != nil {
			t.Fatal(err)
		}
		if state, ok := after[filepath.ToSlash(rel)]; !ok || state.SHA256 != before[filepath.ToSlash(rel)].SHA256 {
			t.Errorf("untouched feature file %s lost its embedded state", rel)
		}
	}
	if result.Files != len(want) {
		t.Fatalf("changed files = %d, want %d", result.Files, len(want))
	}

	// The real published index must serve both the new title and the untouched
	// feature's body: only the changed vectors were replaced.
	renamed, err := real.Search(context.Background(), engine.SearchRequest{
		KBs: []engine.KB{kb}, Query: "Feature One Renamed", Profile: engine.ProfileLite,
		Options: engine.QueryOptions{CondenseEnabled: engine.Bool(false), QueryTranslation: engine.QueryTranslationOff},
	})
	if err != nil {
		t.Fatalf("search renamed feature: %v", err)
	}
	if len(renamed.Hits) == 0 || !strings.Contains(renamed.Hits[0].Source, "features/F0001/") {
		t.Fatalf("renamed hits = %+v, want the updated feature folder", renamed.Hits)
	}
	stable, err := real.Search(context.Background(), engine.SearchRequest{
		KBs: []engine.KB{kb}, Query: "two body", Profile: engine.ProfileLite,
		Options: engine.QueryOptions{CondenseEnabled: engine.Bool(false), QueryTranslation: engine.QueryTranslationOff},
	})
	if err != nil {
		t.Fatalf("search untouched feature: %v", err)
	}
	if len(stable.Hits) == 0 || !strings.Contains(stable.Hits[0].Source, "features/F0002/") {
		t.Fatalf("untouched hits = %+v, want the original feature folder", stable.Hits)
	}
}
