package kbengine

import (
	"context"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/ProjAnvil/kbcli/engine/enginetest"
)

// TestStrictMatrix checks the host's engine wiring with kbcli's own strict
// matrix. RunStrictMatrix builds every Search and Ask case with PolicyStrict,
// so a stage that silently falls back fails the case instead of skipping it.
func TestStrictMatrix(t *testing.T) {
	svc, err := Open("", 0)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = svc.Close() }()

	root := t.TempDir()
	if err := enginetest.Fixture(root); err != nil {
		t.Fatalf("Fixture: %v", err)
	}
	kb := svc.KB("fixture", root, "")
	if _, err := svc.Engine.Index(context.Background(), kb,
		engine.IndexOptions{Profile: engine.ProfileCustom}, nil); err != nil {
		t.Fatalf("Index with ProfileCustom: %v", err)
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
