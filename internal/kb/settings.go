package kb

import (
	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/errcode"
	"sentia/internal/kbremote"
	"sentia/internal/store"
)

// SettingsForProject resolves the system defaults and project overrides into
// the settings the engine runs with. Intent routing is fixed by the host to
// deep RAG, and no session-memory option is produced: Sentia does not use the
// engine's conversational memory. An invalid setting is reported as an issue
// and mapped to KB_SETTINGS_INVALID; the offending value stays visible.
func SettingsForProject(st *store.Store, projectID int64) (engine.Settings, []engine.Issue, error) {
	effective, err := st.KBProjectSettings(projectID)
	if err != nil {
		return nil, nil, err
	}
	settings, issues := engine.ResolveSettings(nil, engine.Settings(effective))
	settings["intent_mode"] = string(engine.IntentDeepRAG)

	// OptionsFromSettings is the same validation seen from the typed side.
	// Report both so the caller can display every offending field.
	_, _, _, optionIssues := engine.OptionsFromSettings(settings)
	issues = append(issues, optionIssues...)
	if len(issues) > 0 {
		return settings, issues, errcode.New(errcode.KB_SETTINGS_INVALID)
	}
	return settings, nil, nil
}

// OptionsForProject is the typed form of SettingsForProject for index and
// query calls. It never adds session memory: kbcli carries no session option
// in QueryOptions, and Sentia does not pass conversation state to the engine.
// A configured remote rerank endpoint is injected here: its base URL and key
// are host-owned transport values that live outside the settings catalog.
func OptionsForProject(st *store.Store, projectID int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error) {
	settings, issues, err := SettingsForProject(st, projectID)
	if err != nil {
		return engine.IndexOptions{}, engine.QueryOptions{}, issues, err
	}
	_, indexOpts, queryOpts, optionIssues := engine.OptionsFromSettings(settings)
	issues = append(issues, optionIssues...)
	if len(issues) > 0 {
		return indexOpts, queryOpts, issues, errcode.New(errcode.KB_SETTINGS_INVALID)
	}
	cfg, sec := kbremote.Load(st)
	cfg.ApplyToQuery(&queryOpts, sec)
	return indexOpts, queryOpts, nil, nil
}
