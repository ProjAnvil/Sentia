package kb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/ProjAnvil/kbcli/engine/enginetest"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/model"
	"sentia/internal/store"
)

// recordingRealEngine delegates to one real kbcli engine while remembering the
// exact request the host built and the stage reports the engine emitted. It is
// an observation seam, not a fake: retrieval still runs against a real index.
type recordingRealEngine struct {
	*engine.Engine
	req    engine.SearchRequest
	stages []engine.StageReport
}

func (e *recordingRealEngine) Search(ctx context.Context, req engine.SearchRequest) (engine.SearchOutcome, error) {
	e.req = req
	req.OnStage = func(report engine.StageReport) { e.stages = append(e.stages, report) }
	return e.Engine.Search(ctx, req)
}

// TestA1RealEngineCondensesPronounQuery covers acceptance A1 with a real kbcli
// index instead of a canned outcome. The host sends the user's original
// pronoun question and history; the engine's condense stage must rewrite it
// with the scripted model and retrieve the passage only the standalone query
// can find. The StageReport is the host-visible proof the stage ran as "llm".
func TestA1RealEngineCondensesPronounQuery(t *testing.T) {
	storage := t.TempDir()
	docsRoot := filepath.Join(storage, "docs")
	if err := os.MkdirAll(docsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	const evidence = "The payments service retry policy waits two hundred milliseconds between attempts.\n"
	if err := os.WriteFile(filepath.Join(docsRoot, "retry.md"), []byte("# Retry policy\n"+evidence), 0o644); err != nil {
		t.Fatal(err)
	}

	eng, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = eng.Close() }()
	kb := engine.KB{ID: "docs", Root: docsRoot, IndexPath: filepath.Join(docsRoot, ".kbvec")}
	if _, err := eng.Index(context.Background(), kb, engine.IndexOptions{Profile: engine.ProfileCustom}, nil); err != nil {
		t.Fatalf("Index docs: %v", err)
	}

	const rewrite = "payments service retry policy two hundred milliseconds"
	scripted := enginetest.NewModel().On("Judge whether the current question can stand alone",
		enginetest.Script{Content: rewrite})

	st, err := store.OpenPlain(t.TempDir()+"/a1-real.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	project := &model.Project{Key: "P0001", Name: "A1 real"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	rootFn := func(string) string { return storage }
	index, err := st.GetOrCreateKBIndex(docsRoot, project.ID, "docs")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id = ?", index.ID).Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}
	recorder := &recordingRealEngine{Engine: eng}
	svc := NewService(st, recorder, rootFn, func() (language.ChatModel, error) { return scripted, nil })

	sess := model.ChatSession{}
	if err := st.DB().Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	for _, msg := range []model.ChatMessage{
		{SessionID: sess.ID, Role: "user", Content: "What is the retry policy for the payments service?", CreatedAt: store.Now()},
		{SessionID: sess.ID, Role: "assistant", Content: "It waits two hundred milliseconds.", CreatedAt: store.Now()},
	} {
		if err := st.DB().Create(&msg).Error; err != nil {
			t.Fatal(err)
		}
	}

	const pronoun = "它用的什么重试策略？"
	result, err := svc.Search(context.Background(), project.ID, sess.ID, pronoun, "en")
	if err != nil {
		t.Fatalf("Service.Search: %v", err)
	}

	// The host must not guess the rewrite: it sends the original words plus the
	// earlier turns, and the engine owns anaphora resolution.
	if recorder.req.Query != pronoun {
		t.Fatalf("engine query = %q, want the original pronoun question %q", recorder.req.Query, pronoun)
	}
	var history string
	for _, turn := range recorder.req.History {
		history += turn.Content + "\n"
	}
	if !strings.Contains(history, "payments service") || !strings.Contains(history, "two hundred milliseconds") {
		t.Fatalf("engine history = %q, want both earlier turns", history)
	}
	if recorder.req.Model == nil {
		t.Fatal("engine request must carry the model that performs the rewrite")
	}

	var condense *engine.StageReport
	for i := range recorder.stages {
		if recorder.stages[i].Name == engine.StageCondense {
			condense = &recorder.stages[i]
		}
	}
	if condense == nil {
		t.Fatalf("stages = %+v, want a condense stage report", recorder.stages)
	}
	if condense.Configured != "on" || condense.Ran != "llm" || condense.Err != nil {
		t.Fatalf("condense stage = %+v, want configured=on, ran=llm and no fallback", condense)
	}

	// The scripted rewrite is visible in the model's call: the user text carries
	// the conversation, and its answer is the standalone query the engine uses.
	var sawHistory bool
	for _, call := range scripted.Calls() {
		if strings.Contains(call.User, "payments service") && strings.Contains(call.User, pronoun) {
			sawHistory = true
		}
	}
	if !sawHistory {
		t.Fatalf("condense model calls = %+v, want the pronoun question with its history", scripted.Calls())
	}

	if len(result.Outcome.Hits) == 0 || result.Outcome.Hits[0].Source != "retry.md" ||
		!strings.Contains(result.Outcome.Hits[0].Text, "two hundred milliseconds") {
		t.Fatalf("real-engine hits = %+v, want the passage matched by the rewritten query", result.Outcome.Hits)
	}
}
