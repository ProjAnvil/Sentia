// service_test.go: the concrete kb.Service seam — it builds the strict, fixed
// deep-RAG engine request from host state and never reorders kbcli's evidence.
package kb

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"

	"sentia/internal/embed"
	"sentia/internal/model"
	"sentia/internal/store"
)

type searchFakeEngine struct {
	calls   int
	req     engine.SearchRequest
	outcome engine.SearchOutcome
	err     error
}

func (f *searchFakeEngine) Search(_ context.Context, req engine.SearchRequest) (engine.SearchOutcome, error) {
	f.calls++
	f.req = req
	return f.outcome, f.err
}

type stubChatModel struct {
	inputs [][]messages.Message
}

func (m *stubChatModel) Invoke(_ context.Context, input []messages.Message, _ ...runnables.Option) (messages.Message, error) {
	m.inputs = append(m.inputs, append([]messages.Message(nil), input...))
	return messages.AI("ok"), nil
}
func (*stubChatModel) Batch(_ context.Context, inputs [][]messages.Message, _ ...runnables.Option) ([]messages.Message, error) {
	out := make([]messages.Message, len(inputs))
	return out, nil
}
func (*stubChatModel) Stream(_ context.Context, _ []messages.Message, _ ...runnables.Option) (runnables.Stream[messages.Message], error) {
	return runnables.NewSliceStream([]messages.Message{messages.AI("ok")}), nil
}
func (*stubChatModel) InputSchema() schema.Schema  { return nil }
func (*stubChatModel) OutputSchema() schema.Schema { return nil }
func (m *stubChatModel) BindTools([]coretools.Tool) (language.ChatModel, error) {
	return m, nil
}
func (*stubChatModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true}
}

func newServiceFixture(t *testing.T) (*store.Store, int64, func(string) string, *searchFakeEngine, *Service) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/service.db", embed.NewLocal(64))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	proj := &model.Project{Name: "Service", GroupName: "product"}
	if err := st.DB().Create(proj).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKBBase(proj.ID, "Analysis", t.TempDir(), "manual", 1); err != nil {
		t.Fatal(err)
	}
	rootDir := filepath.Join(t.TempDir(), "kb")
	root := func(string) string { return rootDir }
	// Materialize the docs index row too, then mark both indexes built: the
	// fixture models a project whose indexes already exist and are searchable.
	if _, err := KBsForProject(st, root, proj.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id > 0").Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}
	eng := &searchFakeEngine{}
	svc := NewService(st, eng, root, func() (language.ChatModel, error) { return &stubChatModel{}, nil })
	return st, proj.ID, root, eng, svc
}

func TestServiceSearchRequiresProjectBeforeOpeningGovRun(t *testing.T) {
	st, projectID, _, eng, svc := newServiceFixture(t)
	_ = projectID

	_, err := svc.Search(context.Background(), 0, 0, "question", "zh")
	if err == nil || !strings.Contains(err.Error(), "project") {
		t.Fatalf("projectless search error = %v, want an actionable project error", err)
	}
	if eng.calls != 0 {
		t.Fatalf("projectless search reached kbcli engine %d times, want zero", eng.calls)
	}
	var runs int64
	if err := st.DB().Model(&model.ExecGovRun{}).Where("kind = ?", "kbcli.query").Count(&runs).Error; err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Fatalf("projectless search created %d governed runs with project_id=0, want zero", runs)
	}
}

func TestServiceSearchBuildsStrictDeepRAGRequest(t *testing.T) {
	st, projectID, _, eng, svc := newServiceFixture(t)
	sess := model.ChatSession{}
	if err := st.DB().Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	msg := model.ChatMessage{SessionID: sess.ID, Role: "user", Content: "earlier question", CreatedAt: store.Now()}
	if err := st.DB().Create(&msg).Error; err != nil {
		t.Fatal(err)
	}
	hits := []engine.Hit{
		{KB: "base-1", ChunkID: "a", Rank: 1, Text: "first"},
		{KB: "docs", ChunkID: "b", Rank: 2, Text: "second"},
	}
	eng.outcome = engine.SearchOutcome{Hits: hits, Stages: []engine.StageReport{{Name: engine.StageRetrieval}}}

	result, err := svc.Search(context.Background(), projectID, sess.ID, "what about it", "en")
	if err != nil {
		t.Fatal(err)
	}
	req := eng.req
	if req.Policy != engine.PolicyStrict {
		t.Errorf("engine policy = %q, want %q", req.Policy, engine.PolicyStrict)
	}
	if req.Options.IntentMode != engine.IntentDeepRAG {
		t.Errorf("intent mode = %q, want %q", req.Options.IntentMode, engine.IntentDeepRAG)
	}
	if req.Options.Language != engine.LangEn {
		t.Errorf("language = %q, want %q", req.Options.Language, engine.LangEn)
	}
	if req.Profile != engine.ProfileCustom {
		t.Errorf("profile = %q, want %q so project settings survive", req.Profile, engine.ProfileCustom)
	}
	if req.Model == nil {
		t.Fatal("engine request must carry a masked host model")
	}
	if len(req.History) != 1 || req.History[0].Content != "earlier question" {
		t.Fatalf("engine history = %+v, want the stored user message", req.History)
	}
	if len(req.KBs) != 2 || req.KBs[0].ID != "docs" || req.KBs[1].ID != "base-1" {
		t.Fatalf("engine KB list = %+v, want docs plus the project's manual base", req.KBs)
	}
	if len(result.Outcome.Hits) != 2 || result.Outcome.Hits[0].Text != "first" || result.Outcome.Hits[1].Text != "second" {
		t.Fatalf("service changed kbcli's evidence order: %+v", result.Outcome.Hits)
	}
	if len(result.Stages) != 1 {
		t.Fatalf("stages = %+v, want the engine's stage report", result.Stages)
	}
}

func TestSearchableKBsSkipsEmptyStatusWithNotBuiltNotice(t *testing.T) {
	st, projectID, root, _, _ := newServiceFixture(t)
	kbs, err := KBsForProject(st, root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := st.GetOrCreateKBIndex(filepath.Join(root("P0001"), "docs"), projectID, "docs")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", docs.ID).Update("status", "").Error; err != nil {
		t.Fatal(err)
	}

	searchable, statuses, notices := searchableKBs(st, kbs)
	if len(searchable) != 1 || searchable[0].ID != "base-1" {
		t.Fatalf("searchable KBs = %+v, want only the ready manual base", searchable)
	}
	if statuses["docs"] != "" {
		t.Fatalf("docs status = %q, want the stored empty status", statuses["docs"])
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "knowledge base index not built") {
		t.Fatalf("notices = %+v, want an explicit knowledge base index not built notice", notices)
	}
}

func TestServiceSearchSkipsNotBuiltKBWithoutEngineError(t *testing.T) {
	st, projectID, root, eng, svc := newServiceFixture(t)
	docs, err := st.GetOrCreateKBIndex(filepath.Join(root("P0001"), "docs"), projectID, "docs")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", docs.ID).Update("status", "").Error; err != nil {
		t.Fatal(err)
	}

	result, err := svc.Search(context.Background(), projectID, 0, "question", "en")
	if err != nil {
		t.Fatalf("search with one usable KB must not fail: %v", err)
	}
	if len(eng.req.KBs) != 1 || eng.req.KBs[0].ID != "base-1" {
		t.Fatalf("engine KBs = %+v, want only the ready manual base", eng.req.KBs)
	}
	if len(result.Notices) != 1 || !strings.Contains(result.Notices[0], "knowledge base index not built") {
		t.Fatalf("search notices = %+v, want an explicit knowledge base index not built notice", result.Notices)
	}
}

func TestServiceSearchPropagatesEngineError(t *testing.T) {
	_, projectID, _, eng, svc := newServiceFixture(t)
	eng.err = errors.New("engine: INDEX_NOT_FOUND")
	_, err := svc.Search(context.Background(), projectID, 0, "question", "zh")
	if err == nil {
		t.Fatal("engine error must reach the handler")
	}
	if eng.req.Policy != engine.PolicyStrict {
		t.Fatalf("a failed search must still be strict, got %q", eng.req.Policy)
	}
}

func TestServiceSearchMasksModelInput(t *testing.T) {
	st, projectID, _, eng, _ := newServiceFixture(t)
	if err := st.SetSetting("llm.mask", `sk-[A-Za-z0-9]+`); err != nil {
		t.Fatal(err)
	}
	recorder := &stubChatModel{}
	svc := NewService(st, eng, func(string) string { return t.TempDir() },
		func() (language.ChatModel, error) { return recorder, nil })
	if _, err := svc.Search(context.Background(), projectID, 0, "question", "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.req.Model.Invoke(context.Background(), []messages.Message{messages.Human("token sk-123456")}); err != nil {
		t.Fatal(err)
	}
	if len(recorder.inputs) != 1 || strings.Contains(recorder.inputs[0][0].Content, "sk-123456") ||
		!strings.Contains(recorder.inputs[0][0].Content, "[REDACTED]") {
		t.Fatalf("engine model must be wrapped by llm.mask, got %+v", recorder.inputs)
	}
}

func TestServiceSearchFallsBackToChineseLocale(t *testing.T) {
	_, projectID, _, eng, svc := newServiceFixture(t)
	// An unknown locale keeps the zh-first default rather than sending an
	// unsupported engine.Lang to a strict call.
	if _, err := svc.Search(context.Background(), projectID, 0, "question", "fr-FR"); err != nil {
		t.Fatalf("unknown locale should fall back to zh: %v", err)
	}
	if eng.req.Options.Language != engine.LangZh {
		t.Fatalf("language = %q, want %q", eng.req.Options.Language, engine.LangZh)
	}
}

// TestServiceStartDoesNotBlockCaller: the scheduler owns its own loop; the
// process bootstrap must reach HTTP listen instead of parking in Start.
func TestServiceStartDoesNotBlockCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc := &Service{Scheduler: NewScheduler(nil, nil, nil, nil, nil)}
	done := make(chan struct{})
	go func() {
		svc.Start(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Service.Start blocked the caller; the scheduler must run in its own goroutine")
	}
}
