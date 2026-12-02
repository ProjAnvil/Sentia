// history.go: the host-side conversation history handed to kbcli. Sentia owns
// the chat transcript and the in-session vector memory; the engine only sees
// the resulting turns and uses them for query condensation.
package kb

import (
	"strings"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/model"
	"sentia/internal/store"
	"sentia/internal/textutil"
)

const (
	// historyRecent is the transcript window named by the spec: the latest 20
	// user/assistant turns, i.e. 40 ChatMessage rows (spec §5.1).
	historyRecent = 40
	// historyMatches is the in-session vector recall window.
	historyMatches = 3
	// historyTextBudget bounds the total characters sent to the model as history.
	historyTextBudget = 12000
	// historyMatchPrefix marks vector-recalled messages as context, not new user input.
	historyMatchPrefix = "[earlier session context] "
)

// searchInSession is the single seam around in-session vector recall. Tests
// substitute deterministic matches; production calls the store's vector search.
var searchInSession = func(st *store.Store, sessionID int64, query string, k int) ([]store.SearchChunk, error) {
	return st.SearchInSession(sessionID, query, k)
}

// HistoryForSearch builds the engine history of one turn: the 20 most recent
// chat turns (40 messages) in chronological order, followed by up to three older messages
// recalled by in-session vector search. SearchInSession is best-effort — an
// absent embedder or a failed recall degrades to the transcript window alone.
func HistoryForSearch(st *store.Store, sessionID int64, query string) ([]engine.Turn, error) {
	var messages []model.ChatMessage
	if err := st.DB().Where("session_id = ?", sessionID).Order("id DESC").Limit(historyRecent).Find(&messages).Error; err != nil {
		return nil, err
	}
	turns := make([]engine.Turn, 0, len(messages)+historyMatches)
	for i := len(messages) - 1; i >= 0; i-- {
		turns = append(turns, engine.Turn{Role: messageRole(messages[i].Role), Content: messages[i].Content})
	}
	if sessionID > 0 && strings.TrimSpace(query) != "" && st.Embedder() != nil {
		if matches, err := searchInSession(st, sessionID, query, historyMatches); err == nil {
			for _, m := range matches {
				turns = append(turns, engine.Turn{
					Role:    "user",
					Content: historyMatchPrefix + textutil.Truncate(m.Text, 2000),
				})
			}
		}
	}
	return trimHistoryToBudget(turns), nil
}

func messageRole(role string) string {
	if role == "assistant" {
		return "assistant"
	}
	return "user"
}

// trimHistoryToBudget drops oldest turns first so the newest turn always fits.
func trimHistoryToBudget(turns []engine.Turn) []engine.Turn {
	total := 0
	for _, t := range turns {
		total += len(t.Content)
	}
	for total > historyTextBudget && len(turns) > 1 {
		total -= len(turns[0].Content)
		turns = turns[1:]
	}
	return turns
}
