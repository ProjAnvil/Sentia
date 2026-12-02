package kb

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/model"
	"sentia/internal/store"
)

// TestA17EmbedModelChangeMarksNeedsRebuildAndSkipsSearch covers acceptance A17:
// changing the embed model marks the index for a manual rebuild; the scheduler
// does not rebuild by itself, and search skips that KB with an actionable
// notice instead of failing the whole turn.
func TestA17EmbedModelChangeMarksNeedsRebuildAndSkipsSearch(t *testing.T) {
	st, projectID, _, eng, _ := newServiceFixture(t)
	if err := st.SetKBProjectSettings(projectID, map[string]string{"embed_model": "rembed"}, 1); err != nil {
		t.Fatal(err)
	}

	storage := t.TempDir()
	rootFn := func(key string) string { return filepath.Join(storage, "kb", key) }
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite, EmbedModel: "rembed"},
			engine.QueryOptions{IntentMode: engine.IntentDeepRAG}, nil, nil
	}
	sched := NewScheduler(st, &configChangeEngine{},
		func(int64) (string, error) { return rootFn("P0001"), nil }, settings, ResolverFor(rootFn))
	eng.outcome = engine.SearchOutcome{Hits: []engine.Hit{{KB: "docs", ChunkID: "d", Text: "docs evidence"}}}
	kbs, err := KBsForProject(st, rootFn, projectID)
	if err != nil {
		t.Fatal(err)
	}
	var baseIndexID int64
	for _, kb := range kbs {
		if strings.HasPrefix(kb.ID, "base-") {
			var base model.KBBase
			if err := st.DB().Where("id = ?", strings.TrimPrefix(kb.ID, "base-")).First(&base).Error; err != nil {
				t.Fatal(err)
			}
			baseIndexID = base.IndexID
		}
	}
	if baseIndexID == 0 {
		t.Fatal("fixture has no manual KB index")
	}
	configEngine := &configChangeEngine{states: []engine.KBStatus{
		{KB: "docs", State: engine.KBReady},
		{KB: "base-1", State: engine.KBStale, Index: engine.IndexInfo{StaleFields: []string{"embed_model"}}},
	}}
	sched.engine = configEngine
	if _, err := sched.SyncNow(context.Background(), projectID); err != nil {
		t.Fatalf("SyncNow after embed model change: %v", err)
	}
	var row model.KBIndex
	if err := st.DB().Where("id = ?", baseIndexID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != StatusNeedsRebuild {
		t.Fatalf("index status = %q, want %q", row.Status, StatusNeedsRebuild)
	}
	if configEngine.indexes != 0 {
		t.Fatalf("engine.Index calls = %d, want 0 before a human clicks rebuild", configEngine.indexes)
	}

	sess := model.ChatSession{}
	if err := st.DB().Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	service := NewService(st, eng, rootFn,
		func() (language.ChatModel, error) { return &stubChatModel{}, nil })
	result, err := service.Search(context.Background(), projectID, sess.ID, "retry policy", "en")
	if err != nil {
		t.Fatalf("search after config change: %v", err)
	}
	searched := map[string]bool{}
	for _, kb := range eng.req.KBs {
		searched[kb.ID] = true
	}
	if searched["base-1"] {
		t.Fatal("a KB needing rebuild must be skipped by search")
	}
	if !searched["docs"] {
		t.Fatalf("engine KBs = %+v, want the unaffected docs KB", eng.req.KBs)
	}
	if len(result.Notices) == 0 || !strings.Contains(result.Notices[0], "rebuild") {
		t.Fatalf("search notices = %+v, want an actionable rebuild notice", result.Notices)
	}
	if result.Statuses["base-1"] != StatusNeedsRebuild {
		t.Fatalf("status map = %+v, want the needs_rebuild marker", result.Statuses)
	}

	// With every KB needing a rebuild the call fails instead of silently
	// returning an empty list.
	if err := st.DB().Model(&model.KBIndex{}).Where("id > 0").Update("status", StatusNeedsRebuild).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.Search(context.Background(), projectID, sess.ID, "retry policy", "en"); err == nil {
		t.Fatal("search must fail when every KB needs a rebuild")
	}
}

// configChangeEngine counts Index calls so the test can prove no automatic
// rebuild happens after a configuration change.
type configChangeEngine struct {
	states  []engine.KBStatus
	indexes int
}

func (e *configChangeEngine) Status(context.Context, []engine.KB, engine.StatusRequest) ([]engine.KBStatus, error) {
	return e.states, nil
}
func (e *configChangeEngine) Update(context.Context, engine.KB, string, string, func(engine.Progress)) (engine.IndexInfo, error) {
	return engine.IndexInfo{BuiltAt: time.Now().UTC()}, nil
}
func (e *configChangeEngine) Index(context.Context, engine.KB, engine.IndexOptions, func(engine.Progress)) (engine.IndexInfo, error) {
	e.indexes++
	return engine.IndexInfo{BuiltAt: time.Now().UTC()}, nil
}
func (e *configChangeEngine) Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error) {
	return engine.SearchOutcome{}, nil
}
