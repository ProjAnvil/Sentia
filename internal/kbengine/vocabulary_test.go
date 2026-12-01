// vocabulary_test.go: contract guard over engine's typed vocabularies. When
// kbcli adds a stage, code or setting, this test fails unless Sentia's event
// payload and settings adapter cover it or it is explicitly listed as locked
// for this batch.
package kbengine

import (
	"context"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/agenttools"
	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

// lockedForThisBatch records vocabulary the chat batch intentionally does not
// surface: Ask-only warnings and profile-forcing reasons are settings-page
// work (S4), and stale indexes are surfaced as an index-status flag instead.
var lockedForThisBatch = map[string]bool{
	"warning:" + string(engine.WarningStaleIndex): true,
}

func init() {
	for _, reason := range engine.ForcedReasons() {
		lockedForThisBatch["forced:"+string(reason)] = true
	}
}

type vocabSearcher struct {
	result agenttools.KBSearchResult
}

func (s vocabSearcher) Search(context.Context, int64, int64, string, string) (agenttools.KBSearchResult, error) {
	return s.result, nil
}

func TestVocabularyStagesAndCodesReachEventPayload(t *testing.T) {
	reports := make([]engine.StageReport, 0, 64)
	for _, stage := range engine.StageNames() {
		for _, configured := range stage.ConfiguredValues() {
			reports = append(reports, engine.StageReport{Name: stage, Configured: engine.StageConfigured(configured)})
		}
		for _, ran := range stage.RanValues() {
			reports = append(reports, engine.StageReport{Name: stage, Ran: engine.StageRan(ran)})
		}
	}
	for _, code := range engine.Codes() {
		reports = append(reports, engine.StageReport{
			Name: engine.StageRetrieval,
			Err:  &engine.Error{Code: code},
		})
	}

	fake := vocabSearcher{result: agenttools.KBSearchResult{
		Outcome: engine.SearchOutcome{Stages: reports},
		Stages:  reports,
	}}
	var entry *agenttools.Entry
	for _, e := range agenttools.Registry() {
		if e.Name == "kbcli_search" {
			e := e
			entry = &e
			break
		}
	}
	if entry == nil {
		t.Fatal("kbcli_search manifest entry is missing")
	}
	res, err := entry.Run(context.Background(),
		&agenttools.Deps{KB: fake, ProjectID: 1}, map[string]any{"query": "coverage"})
	if err != nil {
		t.Fatal(err)
	}
	card, ok := res.Card.(agenttools.KBSearchCard)
	if !ok {
		t.Fatalf("event card = %T, want KBSearchCard", res.Card)
	}
	if len(card.Stages) != len(reports) {
		t.Fatalf("stage payload has %d entries, want one per vocabulary value (%d)", len(card.Stages), len(reports))
	}
	seen := map[string]bool{}
	for _, stage := range card.Stages {
		if stage["name"] == nil || stage["configured"] == nil || stage["ran"] == nil {
			t.Fatalf("stage payload lost a typed field: %+v", stage)
		}
		if code, ok := stage["error_code"].(string); ok && code != "" {
			seen[code] = true
		}
	}
	for _, code := range engine.Codes() {
		if !seen[string(code)] {
			t.Errorf("engine code %q is not carried by the tool_end stage payload", code)
		}
	}
}

func TestVocabularyLockedWarningsAndForcedReasons(t *testing.T) {
	for _, kind := range engine.WarningKinds() {
		if !lockedForThisBatch["warning:"+string(kind)] {
			t.Errorf("warning kind %q has no host display and is not listed as locked", kind)
		}
	}
	for _, reason := range engine.ForcedReasons() {
		if !lockedForThisBatch["forced:"+string(reason)] {
			t.Errorf("forced reason %q has no host display and is not listed as locked", reason)
		}
	}
}

func TestVocabularySettingsAdapterCoversCatalog(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/vocab.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "Vocabulary", GroupName: "product"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	for _, spec := range engine.SettingCatalog() {
		if err := st.SetKBProjectSettings(project.ID, map[string]string{spec.Key: spec.Default}, 1); err != nil {
			t.Errorf("settings adapter rejects catalog key %q: %v", spec.Key, err)
			continue
		}
		settings, issues, err := kb.SettingsForProject(st, project.ID)
		if err != nil {
			t.Errorf("resolve catalog key %q: %v (%+v)", spec.Key, err, issues)
			continue
		}
		want := spec.Default
		if spec.Key == "intent_mode" {
			want = string(engine.IntentDeepRAG) // deliberately locked by the host
		}
		if got := settings[spec.Key]; got != want {
			t.Errorf("effective %q = %q, want %q", spec.Key, got, want)
		}
	}
}
