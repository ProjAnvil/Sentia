package kb

import (
	"testing"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

func newSettingsStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenPlain(t.TempDir()+"/kb_settings.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func seedSystemSetting(t *testing.T, s *store.Store, key, value string) {
	t.Helper()
	if err := s.DB().Create(&store.Setting{Key: "kb." + key, Value: value}).Error; err != nil {
		t.Fatalf("seed system setting %s: %v", key, err)
	}
}

func TestSettingsForProjectDeepRAG(t *testing.T) {
	s := newSettingsStore(t)
	seedSystemSetting(t, s, "chunk_size", "2000")
	if err := s.SetKBProjectSettings(7, map[string]string{"top_k": "4"}, 42); err != nil {
		t.Fatalf("set project override: %v", err)
	}

	settings, issues, err := SettingsForProject(s, 7)
	if err != nil || len(issues) != 0 {
		t.Fatalf("SettingsForProject = %v, issues=%v, err=%v", settings, issues, err)
	}
	if settings["intent_mode"] != string(engine.IntentDeepRAG) {
		t.Fatalf("intent_mode = %q, want deep RAG", settings["intent_mode"])
	}
	if settings["chunk_size"] != "2000" || settings["top_k"] != "4" {
		t.Fatalf("effective settings = %v, want system default chunk_size and project top_k", settings)
	}

	indexOpts, queryOpts, optIssues, err := OptionsForProject(s, 7)
	if err != nil || len(optIssues) != 0 {
		t.Fatalf("OptionsForProject issues=%v err=%v", optIssues, err)
	}
	if queryOpts.IntentMode != engine.IntentDeepRAG {
		t.Fatalf("query IntentMode = %q, want %q", queryOpts.IntentMode, engine.IntentDeepRAG)
	}
	if indexOpts.Ingest == nil || indexOpts.Ingest.ChunkSize != 2000 {
		t.Fatalf("index options must carry the system chunk_size, got %+v", indexOpts)
	}
	if queryOpts.TopK != 4 {
		t.Fatalf("query TopK = %d, want the project override 4", queryOpts.TopK)
	}
	if queryOpts.CondenseEnabled == nil || !*queryOpts.CondenseEnabled {
		t.Fatalf("strict-ready options must keep condense enabled, got %v", queryOpts.CondenseEnabled)
	}

	other, _, err := SettingsForProject(s, 8)
	if err != nil {
		t.Fatalf("SettingsForProject other project: %v", err)
	}
	if other["top_k"] != "" || other["chunk_size"] != "2000" {
		t.Fatalf("project override leaked into project 8: %v", other)
	}
}

func TestSettingsForProjectInvalid(t *testing.T) {
	s := newSettingsStore(t)
	// Bypass store validation to simulate a bad value already in the DB: the
	// adapter must surface engine issues, not silently repair the value.
	if err := s.DB().Create(&model.KBSettings{
		ProjectID: 7, Key: "top_k", Value: "not-a-number",
	}).Error; err != nil {
		t.Fatalf("insert invalid override: %v", err)
	}

	settings, issues, err := SettingsForProject(s, 7)
	if errcode.CodeOf(err) != errcode.KB_SETTINGS_INVALID {
		t.Fatalf("error code = %q, want KB_SETTINGS_INVALID (err=%v)", errcode.CodeOf(err), err)
	}
	if len(issues) == 0 || issues[0].Field != "top_k" {
		t.Fatalf("issues = %+v, want a top_k issue", issues)
	}
	if settings["top_k"] != "not-a-number" {
		t.Fatalf("invalid value must be returned unchanged for display, got %q", settings["top_k"])
	}
}
