// history_test.go: the host history handed to kbcli — the 20 most recent chat
// turns (40 messages) plus three vector-matched older messages, within a text budget.
package kb

import (
	"fmt"
	"strings"
	"testing"

	"sentia/internal/embed"
	"sentia/internal/model"
	"sentia/internal/store"
)

func newHistoryStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/history.db", embed.NewLocal(64))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestHistoryForSearchRecentAndMatched(t *testing.T) {
	st := newHistoryStore(t)
	originalSearch := searchInSession
	t.Cleanup(func() { searchInSession = originalSearch })
	searchInSession = func(_ *store.Store, _ int64, _ string, _ int) ([]store.SearchChunk, error) {
		return []store.SearchChunk{
			{EntityType: "chat", Text: "retry policy exponential backoff detail A"},
			{EntityType: "chat", Text: "retry policy exponential backoff detail B"},
			{EntityType: "chat", Text: "retry policy exponential backoff detail C"},
		}, nil
	}
	var sess model.ChatSession
	if err := st.DB().Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 45; i++ {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		text := fmt.Sprintf("message %02d", i)
		if i < 3 {
			text = "retry policy exponential backoff detail"
		}
		msg := model.ChatMessage{SessionID: sess.ID, Role: role, Content: text, CreatedAt: store.Now()}
		if err := st.DB().Create(&msg).Error; err != nil {
			t.Fatal(err)
		}
	}

	history, err := HistoryForSearch(st, sess.ID, "retry policy")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 43 {
		t.Fatalf("history length = %d, want 40 recent messages (20 turns) + 3 vector matches", len(history))
	}
	if history[0].Content != "message 05" || history[0].Role != "assistant" {
		t.Fatalf("first recent turn = %+v, want assistant message 05", history[0])
	}
	if history[39].Content != "message 44" || history[39].Role != "user" {
		t.Fatalf("last recent turn = %+v, want user message 44", history[39])
	}
	for i := 40; i < 43; i++ {
		if history[i].Role != "user" || !strings.Contains(history[i].Content, "retry policy exponential backoff") {
			t.Fatalf("matched turn %d = %+v, want a user-context retry policy match", i, history[i])
		}
	}
}

func TestHistoryForSearchTwentyTurns(t *testing.T) {
	st := newHistoryStore(t)
	var sess model.ChatSession
	if err := st.DB().Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		msg := model.ChatMessage{SessionID: sess.ID, Role: role,
			Content: fmt.Sprintf("message %02d", i), CreatedAt: store.Now()}
		if err := st.DB().Create(&msg).Error; err != nil {
			t.Fatal(err)
		}
	}
	history, err := HistoryForSearch(st, sess.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 40 {
		t.Fatalf("history length = %d, want 20 turns (40 user/assistant messages)", len(history))
	}
	if history[0].Content != "message 10" || history[39].Content != "message 49" {
		t.Fatalf("history window = %q..%q, want message 10..49", history[0].Content, history[39].Content)
	}
}

func TestHistoryForSearchCapsTextBudget(t *testing.T) {
	st := newHistoryStore(t)
	var sess model.ChatSession
	if err := st.DB().Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 2000)
	for i := 0; i < 25; i++ {
		msg := model.ChatMessage{SessionID: sess.ID, Role: "user", Content: long, CreatedAt: store.Now()}
		if err := st.DB().Create(&msg).Error; err != nil {
			t.Fatal(err)
		}
	}
	history, err := HistoryForSearch(st, sess.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, turn := range history {
		total += len(turn.Content)
	}
	if total > historyTextBudget {
		t.Fatalf("history text = %d chars, want at most %d", total, historyTextBudget)
	}
	if len(history) == 0 || history[len(history)-1].Content != long {
		t.Fatal("the newest turn must survive the budget trim")
	}
}
