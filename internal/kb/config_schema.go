package kb

import (
	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/store"
)

// SettingView is one catalog row plus the three value columns the settings
// screen renders. The catalog shape itself comes from engine.SettingCatalog()
// and is never restated here.
type SettingView struct {
	Key             string   `json:"key"`
	Group           string   `json:"group"`
	Kind            string   `json:"kind"`
	Min             float64  `json:"min"`
	Max             float64  `json:"max"`
	Step            float64  `json:"step"`
	Options         []string `json:"options"`
	IndexAffecting  bool     `json:"index_affecting"`
	Default         string   `json:"default"`
	SystemDefault   string   `json:"system_default"`
	ProjectOverride string   `json:"project_override"`
	Effective       string   `json:"effective"`
	LockedReason    string   `json:"locked_reason"`
}

// LockView is a typed host lock. A lock with a Setting key marks a catalog
// row; an empty Setting is a host-owned capability with no engine field.
type LockView struct {
	Reason    string `json:"reason"`
	Setting   string `json:"setting"`
	ManagedBy string `json:"managed_by"`
}

// ConfigSchema is the read-only payload behind GET /api/kb/config/schema.
type ConfigSchema struct {
	ProjectID int64         `json:"project_id"`
	Settings  []SettingView `json:"settings"`
	Locks     []LockView    `json:"locks"`
}

// hostLocks are the host's policy overrides, not engine setting fields. The
// intent field comes from the engine's own deep-RAG vocabulary; the session
// memory capability has no engine field at all and is owned by Sentia.
var hostLocks = []LockView{
	{Reason: "intent_deep_rag", Setting: "intent_mode", ManagedBy: "sentia"},
	{Reason: "session_memory", Setting: "", ManagedBy: "sentia"},
}

// ValidateConfigValues runs a proposed value set through the same engine
// catalog and option checks the search path uses. A write with issues is
// rejected before it can make every later search fail. An empty value clears
// a project override in the store, so it is not a live setting to validate.
func ValidateConfigValues(values map[string]string) []engine.Issue {
	present := make(map[string]string, len(values))
	for key, value := range values {
		if value != "" {
			present[key] = value
		}
	}
	settings, issues := engine.ResolveSettings(nil, engine.Settings(present))
	_, _, _, optionIssues := engine.OptionsFromSettings(settings)
	return append(issues, optionIssues...)
}

// ConfigSchemaForProject joins the engine catalog with the system defaults,
// project overrides and effective values. It never writes: changing settings
// stays a separate, permission-gated action.
func ConfigSchemaForProject(st *store.Store, projectID int64) (ConfigSchema, error) {
	defaults, overrides, err := st.KBConfigSources(projectID)
	if err != nil {
		return ConfigSchema{}, err
	}
	merged := make(engine.Settings, len(defaults)+len(overrides))
	for k, v := range defaults {
		merged[k] = v
	}
	for k, v := range overrides {
		merged[k] = v
	}
	effective, _ := engine.ResolveSettings(nil, merged)
	lockOf := func(key string) *LockView {
		for i := range hostLocks {
			if hostLocks[i].Setting != "" && hostLocks[i].Setting == key {
				return &hostLocks[i]
			}
		}
		return nil
	}
	for i := range hostLocks {
		if hostLocks[i].Setting == "" {
			continue // host-owned capability, no catalog field to force
		}
		effective[hostLocks[i].Setting] = string(engine.IntentDeepRAG)
	}

	catalog := engine.SettingCatalog()
	out := ConfigSchema{ProjectID: projectID, Settings: make([]SettingView, 0, len(catalog)), Locks: hostLocks}
	for _, spec := range catalog {
		row := SettingView{
			Key: spec.Key, Group: spec.Group, Kind: string(spec.Kind),
			Min: spec.Min, Max: spec.Max, Step: spec.Step, Options: spec.Options,
			IndexAffecting: spec.IndexAffecting, Default: spec.Default,
			SystemDefault: spec.Default, Effective: spec.Default,
		}
		if v, ok := defaults[spec.Key]; ok {
			row.SystemDefault = v
		}
		if v, ok := overrides[spec.Key]; ok {
			row.ProjectOverride = v
		}
		if v, ok := effective[spec.Key]; ok {
			row.Effective = v
		}
		if lock := lockOf(spec.Key); lock != nil {
			row.LockedReason = lock.Reason
		}
		out.Settings = append(out.Settings, row)
	}
	return out, nil
}
