// ledger_test.go: one citation ledger per chat session/turn. Numbers stay
// stable while the turn searches repeatedly, and a new user turn resets them.
package kb

import (
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
)

func TestLedgerNumbersGrowWithinOneTurn(t *testing.T) {
	sessionID := int64(5101)
	ResetLedger(sessionID)
	ledger := LedgerForSession(sessionID)

	first, _ := ledger.Register([]engine.Hit{
		{KB: "docs", ChunkID: "a", Rank: 1},
		{KB: "docs", ChunkID: "b", Rank: 2},
	})
	if len(first) != 2 || first[0] != 1 || first[1] != 2 {
		t.Fatalf("first registration numbers = %v, want [1 2]", first)
	}
	second, _ := ledger.Register([]engine.Hit{
		{KB: "base-7", ChunkID: "c", Rank: 1},
		{KB: "docs", ChunkID: "a", Rank: 2},
	})
	if len(second) != 2 || second[0] != 3 || second[1] != 1 {
		t.Fatalf("second registration numbers = %v, want [3 1] (a keeps its number)", second)
	}
	if LedgerForSession(sessionID) != ledger {
		t.Fatal("the same session must reuse one ledger within a turn")
	}
}

func TestLedgerResetsOnNewTurn(t *testing.T) {
	sessionID := int64(5102)
	ResetLedger(sessionID)
	ledger := LedgerForSession(sessionID)
	_, _ = ledger.Register([]engine.Hit{{KB: "docs", ChunkID: "old"}})

	ResetLedger(sessionID)
	fresh := LedgerForSession(sessionID)
	if fresh == ledger {
		t.Fatal("a new turn must install a fresh ledger")
	}
	numbers, all := fresh.Register([]engine.Hit{{KB: "docs", ChunkID: "new"}})
	if len(numbers) != 1 || numbers[0] != 1 || len(all) != 1 || all[0].ChunkID != "new" {
		t.Fatalf("reset ledger registration = %v / %+v, want number 1 and only the new hit", numbers, all)
	}
}
