package kb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/store"
)

type guardEngine struct {
	state    engine.KBState
	statuses int
}

func (*guardEngine) Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error) {
	return engine.SearchOutcome{}, nil
}

func (g *guardEngine) Status(_ context.Context, _ []engine.KB, _ engine.StatusRequest) ([]engine.KBStatus, error) {
	g.statuses++
	return []engine.KBStatus{{KB: "new-base", State: g.state}}, nil
}

func newGuardService(t *testing.T, eng *guardEngine) *Service {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/guard.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	return NewService(st, eng, func(string) string { return t.TempDir() },
		func() (language.ChatModel, error) { return nil, nil })
}

func TestValidateNewBaseIndexRejectsIncompatibleEngineStatus(t *testing.T) {
	eng := &guardEngine{state: engine.KBIncompatible}
	svc := newGuardService(t, eng)
	root := t.TempDir()
	indexPath := filepath.Join(root, ".kbvec")
	if err := os.WriteFile(indexPath, []byte("foreign index"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := svc.ValidateNewBaseIndex(context.Background(), 1, root, indexPath)
	if err == nil || !strings.Contains(err.Error(), "incompatible") {
		t.Fatalf("validation error = %v, want an incompatible index error", err)
	}
	if eng.statuses != 1 {
		t.Fatalf("engine Status calls = %d, want 1", eng.statuses)
	}
}

func TestValidateNewBaseIndexAllowsMissingIndex(t *testing.T) {
	eng := &guardEngine{state: engine.KBMissing}
	svc := newGuardService(t, eng)
	root := t.TempDir()

	if err := svc.ValidateNewBaseIndex(context.Background(), 1, root, ""); err != nil {
		t.Fatalf("missing index should be buildable: %v", err)
	}
	if eng.statuses != 1 {
		t.Fatalf("engine Status calls = %d, want 1 so the engine confirms the missing index", eng.statuses)
	}
}
