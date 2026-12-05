// provider_registry.go: persistence for the LLM provider registry (2026-12-05
// provider-registry spec §3). Provider keys are vault ciphertext at rest and
// are never returned by the store in plaintext form.
package store

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"sentia/internal/model"
)

var (
	// ErrLLMProviderNameExists guards the unique provider name (mapped to 409 by the API).
	ErrLLMProviderNameExists = errors.New("llm provider name already exists")
	// ErrLLMProviderGlobal guards deletion of the global provider.
	ErrLLMProviderGlobal = errors.New("cannot delete the global llm provider")
	// ErrLLMProviderBound guards deletion of a provider with feature bindings.
	ErrLLMProviderBound = errors.New("cannot delete a bound llm provider")
)

// isLLMProviderNameConflict maps the database unique-name constraint to the
// repository sentinel even when a concurrent write beats the pre-check.
func isLLMProviderNameConflict(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, ErrLLMProviderNameExists) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint failed") &&
		strings.Contains(msg, model.TableSysLLMProviders+".name")
}

// CreateLLMProvider stores a new provider with the key encrypted by the vault.
// An empty ID is allocated here; IsGlobal is cleared so switching global is an
// explicit operation guarded by the partial unique index.
func (s *Store) CreateLLMProvider(p *model.LLMProvider, key string) error {
	if s.vault == nil {
		return errors.New("llm provider vault is not configured")
	}
	if p.Name == "" {
		return errors.New("llm provider name is required")
	}
	var count int64
	if err := s.db.Model(&model.LLMProvider{}).Where("name = ?", p.Name).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return ErrLLMProviderNameExists
	}
	ciphertext, err := s.vault.Encrypt(key)
	if err != nil {
		return fmt.Errorf("encrypt llm provider key: %w", err)
	}
	if p.ID == "" {
		p.ID = "lp_" + rand.Text()
	}
	now := Now()
	p.APIKeyEnc = ciphertext
	p.IsGlobal = false
	p.CreatedAt = now
	p.UpdatedAt = now
	if err := s.db.Create(p).Error; err != nil {
		if isLLMProviderNameConflict(err) {
			return ErrLLMProviderNameExists
		}
		return err
	}
	return nil
}

// ListLLMProviders returns every provider in a stable order (key material stays
// as ciphertext; the model's json:"-" tag keeps it out of API responses).
func (s *Store) ListLLMProviders() ([]model.LLMProvider, error) {
	out := []model.LLMProvider{}
	err := s.db.Order("created_at ASC, id ASC").Find(&out).Error
	return out, err
}

// GetLLMProvider loads one provider by id, or ErrNotFound.
func (s *Store) GetLLMProvider(id string) (model.LLMProvider, error) {
	var p model.LLMProvider
	if err := s.db.Where("id = ?", id).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.LLMProvider{}, ErrNotFound
		}
		return model.LLMProvider{}, err
	}
	return p, nil
}

// UpdateLLMProvider replaces metadata; an empty key keeps the stored ciphertext,
// a non-empty key is re-encrypted before it reaches the database.
func (s *Store) UpdateLLMProvider(id, name, baseURL, key, providerModel string) (model.LLMProvider, error) {
	if _, err := s.GetLLMProvider(id); err != nil {
		return model.LLMProvider{}, err
	}
	var count int64
	if err := s.db.Model(&model.LLMProvider{}).
		Where("name = ? AND id <> ?", name, id).Count(&count).Error; err != nil {
		return model.LLMProvider{}, err
	}
	if count > 0 {
		return model.LLMProvider{}, ErrLLMProviderNameExists
	}
	fields := map[string]any{
		"name": name, "base_url": baseURL, "model": providerModel, "updated_at": Now(),
	}
	if key != "" {
		if s.vault == nil {
			return model.LLMProvider{}, errors.New("llm provider vault is not configured")
		}
		ciphertext, err := s.vault.Encrypt(key)
		if err != nil {
			return model.LLMProvider{}, fmt.Errorf("encrypt llm provider key: %w", err)
		}
		fields["api_key_enc"] = ciphertext
	}
	if err := s.db.Model(&model.LLMProvider{}).Where("id = ?", id).Updates(fields).Error; err != nil {
		if isLLMProviderNameConflict(err) {
			return model.LLMProvider{}, ErrLLMProviderNameExists
		}
		return model.LLMProvider{}, err
	}
	return s.GetLLMProvider(id)
}

// DeleteLLMProvider removes an unbound, non-global provider. Both guards are
// enforced in one transaction so a concurrent binding cannot slip through.
func (s *Store) DeleteLLMProvider(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var p model.LLMProvider
		if err := tx.Where("id = ?", id).First(&p).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if p.IsGlobal {
			return ErrLLMProviderGlobal
		}
		var bindings int64
		if err := tx.Model(&model.LLMProviderBinding{}).Where("provider_id = ?", id).Count(&bindings).Error; err != nil {
			return err
		}
		if bindings > 0 {
			return ErrLLMProviderBound
		}
		return tx.Where("id = ?", id).Delete(&model.LLMProvider{}).Error
	})
}

// SetGlobalLLMProvider clears the old global flag before setting the new one;
// the partial unique index rejects any attempt to hold two globals at once.
func (s *Store) SetGlobalLLMProvider(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var p model.LLMProvider
		if err := tx.Where("id = ?", id).First(&p).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := tx.Model(&model.LLMProvider{}).Where("1 = 1").Update("is_global", false).Error; err != nil {
			return fmt.Errorf("clear llm provider global: %w", err)
		}
		if err := tx.Model(&model.LLMProvider{}).Where("id = ?", id).Update("is_global", true).Error; err != nil {
			return fmt.Errorf("set llm provider global: %w", err)
		}
		return nil
	})
}

// ClearGlobalLLMProvider unsets the global flag on one provider. It is
// idempotent: an existing provider that is not global is a no-op. Only the
// named provider is updated; other globals are never swept.
func (s *Store) ClearGlobalLLMProvider(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var p model.LLMProvider
		if err := tx.Where("id = ?", id).First(&p).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		return tx.Model(&model.LLMProvider{}).Where("id = ?", id).Update("is_global", false).Error
	})
}

// GlobalLLMProvider returns the current global provider, or ErrNotFound when
// none has been selected.
func (s *Store) GlobalLLMProvider() (model.LLMProvider, error) {
	var p model.LLMProvider
	if err := s.db.Where("is_global = ?", true).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.LLMProvider{}, ErrNotFound
		}
		return model.LLMProvider{}, err
	}
	return p, nil
}

// SetLLMProviderBinding upserts a per-feature provider override. The provider
// existence check and insert share one transaction so a concurrent delete
// cannot leave a binding pointing at a missing provider.
func (s *Store) SetLLMProviderBinding(featureID, providerID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.LLMProvider{}).Where("id = ?", providerID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
		if err := tx.Where("feature_id = ?", featureID).Delete(&model.LLMProviderBinding{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.LLMProviderBinding{FeatureID: featureID, ProviderID: providerID}).Error; err != nil {
			return err
		}
		// Re-check after the insert: any delete that landed before the write
		// rolls the whole binding back instead of leaving an orphan row.
		count = 0
		if err := tx.Model(&model.LLMProvider{}).Where("id = ?", providerID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ClearLLMProviderBinding removes the override so the feature inherits global.
func (s *Store) ClearLLMProviderBinding(featureID string) error {
	return s.db.Where("feature_id = ?", featureID).Delete(&model.LLMProviderBinding{}).Error
}

// LLMProviderBinding returns the bound provider id; an empty id with no error
// means the feature inherits the global provider.
func (s *Store) LLMProviderBinding(featureID string) (string, error) {
	var b model.LLMProviderBinding
	if err := s.db.Select("provider_id").Where("feature_id = ?", featureID).Limit(1).Find(&b).Error; err != nil {
		return "", err
	}
	return b.ProviderID, nil
}

// DecryptLLMProviderKey decrypts one stored ciphertext with the active vault.
func (s *Store) DecryptLLMProviderKey(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if s.vault == nil {
		return "", errors.New("llm provider vault is not configured")
	}
	return s.vault.Decrypt(ciphertext)
}
