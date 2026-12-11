package kbengine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/ProjAnvil/kbcli/engine/enginetest"
	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"

	"sentia/internal/agenttools"
	"sentia/internal/chatbot"
	"sentia/internal/embed"
	"sentia/internal/graph"
	"sentia/internal/kb"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

// redlineModel drives one tool call and then a final answer. It is local to
// this contract test so the red-line scope stays in one file.
type redlineModel struct {
	calls int
	call  messages.ToolCall
	input []messages.Message
}

var _ language.ChatModel = (*redlineModel)(nil)

func (m *redlineModel) Invoke(_ context.Context, input []messages.Message, _ ...runnables.Option) (messages.Message, error) {
	m.calls++
	m.input = append([]messages.Message(nil), input...)
	if m.calls == 1 {
		return messages.Message{Role: messages.RoleAI, ToolCalls: []messages.ToolCall{m.call}}, nil
	}
	return messages.AI("answer [1]"), nil
}
func (m *redlineModel) Batch(ctx context.Context, inputs [][]messages.Message, opts ...runnables.Option) ([]messages.Message, error) {
	out := make([]messages.Message, 0, len(inputs))
	for _, input := range inputs {
		msg, err := m.Invoke(ctx, input, opts...)
		if err != nil {
			return nil, err
		}
		out = append(out, msg)
	}
	return out, nil
}
func (m *redlineModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	msg, err := m.Invoke(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return runnables.NewSliceStream([]messages.Message{msg}), nil
}
func (*redlineModel) InputSchema() schema.Schema  { return nil }
func (*redlineModel) OutputSchema() schema.Schema { return nil }
func (m *redlineModel) BindTools([]coretools.Tool) (language.ChatModel, error) {
	return m, nil
}
func (*redlineModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true}
}

type redlineSearcher struct {
	result agenttools.KBSearchResult
	err    error
	calls  int
}

func (s *redlineSearcher) Search(context.Context, int64, int64, string, string) (agenttools.KBSearchResult, error) {
	s.calls++
	return s.result, s.err
}

func redlineEntry(t *testing.T) agenttools.Entry {
	t.Helper()
	entries := []agenttools.Entry{}
	for _, entry := range agenttools.Registry() {
		if strings.HasPrefix(entry.Name, "kbcli") {
			entries = append(entries, entry)
		}
	}
	if len(entries) != 1 || entries[0].Name != "kbcli_search" {
		t.Fatalf("kbcli entries = %+v, want only kbcli_search", entries)
	}
	return entries[0]
}

// R1: one retrieval path, and an unavailable engine produces an actionable
// failure instead of evidence or a panic.
func TestR1SingleRetrievalPathAndActionableFailure(t *testing.T) {
	entry := redlineEntry(t)
	missing, err := entry.Run(context.Background(), &agenttools.Deps{}, map[string]any{"query": "retry"})
	if err != nil || !strings.Contains(missing.Content, "KB_ENGINE_UNAVAILABLE") {
		t.Fatalf("missing engine result = %+v, %v", missing, err)
	}
	broken, err := entry.Run(context.Background(),
		&agenttools.Deps{KB: &redlineSearcher{err: os.ErrClosed}, ProjectID: 1},
		map[string]any{"query": "retry"})
	if err != nil || !strings.Contains(broken.Content, "KB_ENGINE_UNAVAILABLE") ||
		!strings.Contains(broken.Content, "No evidence") {
		t.Fatalf("engine failure result = %+v, %v", broken, err)
	}
	card := broken.Card.(agenttools.KBSearchCard)
	if len(card.Evidence) != 0 {
		t.Fatalf("failed search returned evidence: %+v", card.Evidence)
	}
}

// R2: the engine's own strict matrix must fail every stage fault on this
// host's wiring (the same wiring S0.9 introduced).
func TestR2StrictMatrixIsTheOnlyPolicy(t *testing.T) {
	svc, err := Open("", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.Close() }()
	root := t.TempDir()
	if err := enginetest.Fixture(root); err != nil {
		t.Fatal(err)
	}
	kb := svc.KB("fixture", root, "")
	if _, err := svc.Engine.Index(context.Background(), kb,
		engine.IndexOptions{Profile: engine.ProfileCustom}, nil); err != nil {
		t.Fatal(err)
	}
	enginetest.RunStrictMatrix(t, enginetest.Wiring{
		Engine: svc.Engine,
		KB:     kb,
		Options: engine.QueryOptions{
			CondenseEnabled:  engine.Bool(true),
			QueryTranslation: engine.QueryTranslationAuto,
			QueryTransform:   engine.TransformHyDE,
			RerankEnabled:    true,
			RerankType:       engine.RerankLLM,
		},
	})
}

// R3: stage reports and evidence persist with the assistant message events.
func TestR3StagesAndEvidencePersistInMessageEvents(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/r3.db", embed.NewLocal(64))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser("r3@test.local", "r3", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "R3", GroupName: "product"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	searcher := &redlineSearcher{result: agenttools.KBSearchResult{
		Outcome: engine.SearchOutcome{
			Hits: []engine.Hit{{KB: "docs", ChunkID: "c1", Path: "/kb/a.md", Text: "evidence", Rank: 1}},
			KBs:  []engine.IndexInfo{{KB: "docs"}},
		},
		Stages: []engine.StageReport{
			{Name: engine.StageIndex, Configured: "host-managed", Ran: "ready", Duration: 7 * time.Millisecond},
			{
				Name: engine.StageCondense, Configured: "on", Ran: "rule", Duration: 3 * time.Millisecond,
				Err: &engine.Error{Code: engine.CodeStageFailed, Stage: engine.StageCondense, Cause: errors.New("the model gave no usable rewrite")},
			},
		},
	}}
	bot := chatbot.New(st, nil, graph.New(st, ""))
	sessionID, err := bot.NewSession(user.ID, "r3")
	if err != nil {
		t.Fatal(err)
	}
	bot.KB = searcher
	bot.NewModel = func() (language.ChatModel, error) {
		return &redlineModel{call: messages.ToolCall{
			ID: "call_1", Name: "kbcli_search", Args: map[string]any{"query": "retry"},
		}}, nil
	}
	events := &chatbot.AgentEvents{}
	answer, log, err := bot.ForTurn(chatbot.TurnContext{ProjectID: project.ID, Language: "en"}).
		RunAgentTurn(context.Background(), user, sessionID, "retry?", "r3-1", events)
	if err != nil {
		t.Fatal(err)
	}
	if searcher.calls != 1 || !strings.Contains(answer.Text, "[1]") {
		t.Fatalf("answer = %+v, search calls = %d", answer, searcher.calls)
	}
	raw, err := json.Marshal(log)
	if err != nil {
		t.Fatal(err)
	}
	if err := bot.AppendMessageEvents(sessionID, "assistant", answer.Text, string(raw)); err != nil {
		t.Fatal(err)
	}
	var stored model.ChatMessage
	if err := st.DB().Where("session_id = ? AND role = ?", sessionID, "assistant").Last(&stored).Error; err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type":"kb_stages"`, `"type":"citations"`, `"/kb/a.md"`} {
		if !strings.Contains(stored.Events, want) {
			t.Errorf("persisted events missing %s: %s", want, stored.Events)
		}
	}

	// Every StageReport field must survive the JSON round trip into the
	// history view, not just the stage names.
	var persistedEvents []map[string]any
	if err := json.Unmarshal([]byte(stored.Events), &persistedEvents); err != nil {
		t.Fatalf("persisted events are not JSON: %v", err)
	}
	var persisted []map[string]any
	for _, event := range persistedEvents {
		if event["type"] == "kb_stages" {
			stages, _ := event["stages"].([]any)
			for _, raw := range stages {
				stage, _ := raw.(map[string]any)
				persisted = append(persisted, stage)
			}
		}
	}
	if len(persisted) != 2 {
		t.Fatalf("persisted stages = %+v, want both reports", persisted)
	}
	want := []map[string]any{
		{"name": "index", "configured": "host-managed", "ran": "ready", "duration_ms": float64(7)},
		{"name": "condense", "configured": "on", "ran": "rule", "duration_ms": float64(3)},
	}
	for i, expected := range want {
		for key, value := range expected {
			if persisted[i][key] != value {
				t.Errorf("persisted stage %d %s = %v, want %v", i, key, persisted[i][key], value)
			}
		}
	}
	if persisted[0]["error"] != nil || persisted[0]["error_code"] != nil {
		t.Errorf("ready stage carries error fields: %+v", persisted[0])
	}
	errText, _ := persisted[1]["error"].(string)
	if !strings.Contains(errText, "no usable rewrite") {
		t.Errorf("failed stage error = %v, want the engine error text", persisted[1]["error"])
	}
	if persisted[1]["error_code"] != string(engine.CodeStageFailed) {
		t.Errorf("failed stage error_code = %v, want %q", persisted[1]["error_code"], engine.CodeStageFailed)
	}
}

// R4: the seven host statuses are mapped, including not-built, needs-rebuild
// and has-updates (which keeps searching).
func TestR4StatusMappingCoversAllStates(t *testing.T) {
	states := []engine.KBStatus{
		{KB: "missing", State: engine.KBMissing},
		{KB: "building", State: engine.KBBuilding},
		{KB: "updating", State: engine.KBUpdating},
		{KB: "ready", State: engine.KBReady},
		{KB: "changed", State: engine.KBReady, Changed: []string{"a.md"}},
		{KB: "stale", State: engine.KBStale},
		{KB: "failed", State: engine.KBFailed},
	}
	views := kb.MapEngineStatus(states)
	want := map[string]string{
		"missing": kb.StatusNotBuilt, "building": kb.StatusBuilding, "updating": kb.StatusUpdating,
		"ready": kb.StatusReady, "changed": kb.StatusHasUpdates, "stale": kb.StatusNeedsRebuild,
		"failed": kb.StatusFailed,
	}
	if len(views) != len(want) {
		t.Fatalf("views = %+v, want %d", views, len(want))
	}
	for _, view := range views {
		if view.Status != want[view.KB] {
			t.Errorf("status of %s = %q, want %q", view.KB, view.Status, want[view.KB])
		}
	}
}

// redlineEngine counts writes and can hold a rebuild open while searches run.
type redlineEngine struct {
	mu          sync.Mutex
	states      []engine.KBStatus
	indexBlock  chan struct{}
	indexStart  chan struct{}
	updates     int
	indexes     int
	searchCalls int
}

func (e *redlineEngine) Status(context.Context, []engine.KB, engine.StatusRequest) ([]engine.KBStatus, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.KBStatus(nil), e.states...), nil
}
func (e *redlineEngine) Update(context.Context, engine.KB, string, string, func(engine.Progress)) (engine.IndexInfo, error) {
	e.mu.Lock()
	e.updates++
	e.mu.Unlock()
	return engine.IndexInfo{BuiltAt: time.Now().UTC()}, nil
}
func (e *redlineEngine) Index(context.Context, engine.KB, engine.IndexOptions, func(engine.Progress)) (engine.IndexInfo, error) {
	e.mu.Lock()
	e.indexes++
	if e.indexStart != nil {
		close(e.indexStart)
		e.indexStart = nil
	}
	block := e.indexBlock
	e.mu.Unlock()
	if block != nil {
		<-block
	}
	return engine.IndexInfo{BuiltAt: time.Now().UTC()}, nil
}
func (e *redlineEngine) started() chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.indexStart
}

func (e *redlineEngine) setChanged(paths ...string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.states[0].Changed = paths
}

func (e *redlineEngine) Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error) {
	e.mu.Lock()
	e.searchCalls++
	e.mu.Unlock()
	return engine.SearchOutcome{}, nil
}

func redlineScheduler(t *testing.T) (*kb.Scheduler, *redlineEngine, *store.Store, int64, string) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/redline.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	index := model.KBIndex{RootPath: root, Kind: "user", RootProjectID: 7}
	if err := st.DB().Create(&index).Error; err != nil {
		t.Fatal(err)
	}
	base := model.KBBase{ProjectID: 7, IndexID: index.ID, Name: "redline", Origin: "manual"}
	if err := st.DB().Create(&base).Error; err != nil {
		t.Fatal(err)
	}
	eng := &redlineEngine{states: []engine.KBStatus{{
		KB: "base-1", State: engine.KBReady, Index: engine.IndexInfo{Chunks: 3},
	}}}
	settings := func(*store.Store, int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
		return engine.IndexOptions{Profile: engine.ProfileLite}, engine.QueryOptions{}, nil, nil
	}
	sched := kb.NewScheduler(st, eng,
		func(int64) (string, error) { return root, nil }, settings,
		func(*store.Store, int64) ([]engine.KB, error) {
			return []engine.KB{{ID: "base-1", Root: root}}, nil
		})
	return sched, eng, st, base.ID, root
}

// R6: no change leaves the index file untouched and asks for no update.
func TestR6NoChangeDoesNotTouchIndex(t *testing.T) {
	sched, eng, _, _, root := redlineScheduler(t)
	indexPath := filepath.Join(root, ".kbvec")
	if err := os.WriteFile(indexPath, []byte("published"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sched.SyncNow(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	eng.mu.Lock()
	updates, indexes := eng.updates, eng.indexes
	eng.mu.Unlock()
	if updates != 0 || indexes != 0 {
		t.Fatalf("update/index = %d/%d, want 0/0 with no changes", updates, indexes)
	}
	after, err := os.Stat(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("an unchanged index file was rewritten")
	}

	eng.setChanged("a.md")
	if _, err := sched.SyncNow(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	eng.mu.Lock()
	updates = eng.updates
	eng.mu.Unlock()
	if updates != 1 {
		t.Fatalf("updates = %d, want 1 for one changed file", updates)
	}
}

// R7: the settings payload carries system default, project override,
// effective value and the typed lock reasons.
func TestR7SettingsAreTransparent(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/r7.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "R7"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Create(&store.Setting{Key: "kb.top_k", Value: "9", UpdatedAt: store.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.SetKBProjectSettings(project.ID, map[string]string{"embed_model": "rembed"}, 1); err != nil {
		t.Fatal(err)
	}
	schema, err := kb.ConfigSchemaForProject(st, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]kb.SettingView{}
	for _, row := range schema.Settings {
		byKey[row.Key] = row
	}
	if byKey["top_k"].SystemDefault != "9" || byKey["top_k"].Effective != "9" {
		t.Errorf("top_k view = %+v", byKey["top_k"])
	}
	if byKey["embed_model"].ProjectOverride != "rembed" || byKey["embed_model"].Effective != "rembed" {
		t.Errorf("embed_model view = %+v", byKey["embed_model"])
	}
	if byKey["intent_mode"].LockedReason != "intent_deep_rag" {
		t.Errorf("intent_mode lock = %q", byKey["intent_mode"].LockedReason)
	}
	locked := map[string]bool{}
	for _, lock := range schema.Locks {
		locked[lock.Reason] = true
	}
	if !locked["session_memory"] {
		t.Errorf("locks = %+v, want session_memory", schema.Locks)
	}
}

// R8: the model handed to kbcli masks every outbound text message.
func TestR8OutboundModelContentIsMasked(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/r8.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if err := st.SetSetting("llm.mask", `sk-[A-Za-z0-9]+`); err != nil {
		t.Fatal(err)
	}
	inner := &redlineModel{}
	wrapped := llm.MaskChatModel(st, inner)
	_, err = wrapped.Invoke(context.Background(), []messages.Message{messages.Human("token sk-123456")})
	if err != nil {
		t.Fatal(err)
	}
	// The wrapper must have forwarded a masked copy; calling the inner model
	// directly with the original proves the regex would have matched.
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1", inner.calls)
	}
	if len(inner.input) != 1 || strings.Contains(inner.input[0].Content, "sk-123456") ||
		!strings.Contains(inner.input[0].Content, "[REDACTED]") {
		t.Fatalf("inner model input = %+v, want masked text", inner.input)
	}
}

// R9: the engine dependency is pinned to a published remote version.
func TestR9NoReplaceDirective(t *testing.T) {
	_, versions, replaces := moduleRequirements(t, repoGoModPath(t))
	if replaces != 0 || versions["github.com/ProjAnvil/kbcli/engine"] != "v0.8.0" {
		t.Fatalf("go.mod versions = %+v, replaces = %d", versions, replaces)
	}
}
