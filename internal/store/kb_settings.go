package store

import (
	"fmt"
	"strings"

	"github.com/ProjAnvil/kbcli/engine"
	"gorm.io/gorm"

	"sentia/internal/model"
)

// DefaultKBScheduleMinutes is the directory check interval a project gets
// before its own schedule row exists.
const DefaultKBScheduleMinutes = 5

// validKBSettingKeys is the engine's setting catalog: Sentia does not restate
// the keys, it asks the engine which ones exist.
func validKBSettingKeys() map[string]bool {
	keys := make(map[string]bool)
	for _, spec := range engine.SettingCatalog() {
		keys[spec.Key] = true
	}
	return keys
}

// KBProjectSettings returns the effective settings of one project: the kb.*
// defaults from sys_core_settings with the project's own overrides on top.
// Keys are returned without the kb. prefix, in the form the engine expects.
func (s *Store) KBProjectSettings(projectID int64) (map[string]string, error) {
	var system []Setting
	if err := s.db.Where("key LIKE ?", "kb.%").Find(&system).Error; err != nil {
		return nil, err
	}
	keys := validKBSettingKeys()
	out := make(map[string]string, len(system))
	for _, row := range system {
		key := strings.TrimPrefix(row.Key, "kb.")
		if keys[key] {
			out[key] = row.Value
		}
	}

	var overrides []model.KBSettings
	if err := s.db.Where("project_id = ?", projectID).Find(&overrides).Error; err != nil {
		return nil, err
	}
	for _, row := range overrides {
		if keys[row.Key] {
			out[row.Key] = row.Value
		}
	}
	return out, nil
}

// KBConfigSources returns the two value sources of the settings screen
// separately: system defaults (kb.* from sys_core_settings) and the project's
// own overrides (app_kb_settings). The screen shows all three columns, so a
// merged map is not enough. Keys outside the engine catalog are ignored.
func (s *Store) KBConfigSources(projectID int64) (map[string]string, map[string]string, error) {
	keys := validKBSettingKeys()
	var system []Setting
	if err := s.db.Where("key LIKE ?", "kb.%").Find(&system).Error; err != nil {
		return nil, nil, err
	}
	defaults := make(map[string]string, len(system))
	for _, row := range system {
		key := strings.TrimPrefix(row.Key, "kb.")
		if keys[key] {
			defaults[key] = row.Value
		}
	}
	var overrides []model.KBSettings
	if err := s.db.Where("project_id = ?", projectID).Find(&overrides).Error; err != nil {
		return nil, nil, err
	}
	project := make(map[string]string, len(overrides))
	for _, row := range overrides {
		if keys[row.Key] {
			project[row.Key] = row.Value
		}
	}
	return defaults, project, nil
}

// validateKBSettingValues rejects keys outside the engine catalog before any
// row is written. Host-managed keys are filtered by the HTTP gate, not here:
// the store already lets the effective-settings resolver override them.
func validateKBSettingValues(values map[string]string) error {
	keys := validKBSettingKeys()
	for key := range values {
		if !keys[key] {
			return fmt.Errorf("unknown KB setting key: %s", key)
		}
	}
	return nil
}

// SetKBSystemDefaults writes the kb.* system defaults. Keys are the engine's
// catalog keys; the kb. prefix is added here, never by the caller.
func (s *Store) SetKBSystemDefaults(values map[string]string) error {
	if err := validateKBSettingValues(values); err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			row := Setting{Key: "kb." + key}
			if value == "" {
				if err := tx.Where("key = ?", row.Key).Delete(&Setting{}).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Where("key = ?", row.Key).
				Assign(map[string]any{"value": value, "is_secret": 0, "updated_at": Now()}).
				FirstOrCreate(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// SetKBProjectSettings upserts one project's overrides. Keys outside the
// engine catalog and the host-managed intent lock are rejected before any row
// is written. An empty value clears that key's override: the engine default
// (or system default) becomes effective again.
func (s *Store) SetKBProjectSettings(projectID int64, values map[string]string, updatedBy int64) error {
	if err := validateKBSettingValues(values); err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			if value == "" {
				if err := tx.Where("project_id = ? AND key = ?", projectID, key).Delete(&model.KBSettings{}).Error; err != nil {
					return err
				}
				continue
			}
			row := model.KBSettings{ProjectID: projectID, Key: key}
			if err := tx.Where("project_id = ? AND key = ?", projectID, key).Assign(map[string]any{
				"value":      value,
				"updated_at": Now(),
				"updated_by": updatedBy,
			}).FirstOrCreate(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// KBSchedule returns the project's directory check interval in minutes.
func (s *Store) KBSchedule(projectID int64) (int, error) {
	var row model.KBSchedule
	err := s.db.Where("project_id = ?", projectID).First(&row).Error
	if err == ErrNotFound {
		return DefaultKBScheduleMinutes, nil
	}
	if err != nil {
		return 0, err
	}
	return row.IntervalMinutes, nil
}

// SetKBSchedule writes the project's directory check interval.
func (s *Store) SetKBSchedule(projectID int64, minutes int) error {
	row := model.KBSchedule{ProjectID: projectID}
	return s.db.Where("project_id = ?", projectID).
		Assign(map[string]any{"interval_minutes": minutes, "updated_at": Now()}).
		FirstOrCreate(&row).Error
}
