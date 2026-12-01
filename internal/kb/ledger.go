// ledger.go: the per-turn citation ledger. kbcli's Ledger keeps evidence
// numbers stable when one turn searches more than once; Sentia owns its
// lifecycle and throws it away when the next user message starts a new turn.
package kb

import (
	"sync"

	"github.com/ProjAnvil/kbcli/engine"
)

var ledgers = struct {
	mu sync.Mutex
	m  map[int64]*engine.Ledger
}{m: map[int64]*engine.Ledger{}}

// LedgerForSession returns the session's current ledger, creating an empty one
// on first use. It is process-memory only: a restart starts numbering again.
func LedgerForSession(sessionID int64) *engine.Ledger {
	ledgers.mu.Lock()
	defer ledgers.mu.Unlock()
	if l := ledgers.m[sessionID]; l != nil {
		return l
	}
	l := engine.NewLedger()
	ledgers.m[sessionID] = l
	return l
}

// ResetLedger installs a fresh ledger for the new user turn and returns it.
func ResetLedger(sessionID int64) *engine.Ledger {
	l := engine.NewLedger()
	ledgers.mu.Lock()
	ledgers.m[sessionID] = l
	ledgers.mu.Unlock()
	return l
}
