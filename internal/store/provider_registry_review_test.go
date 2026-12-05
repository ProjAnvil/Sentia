package store

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"sentia/internal/model"
)

func TestSetLLMProviderBindingRejectsProviderDeletedInTransaction(t *testing.T) {
	st := providerTestStore(t)
	p := createProvider(t, st, "p1", "primary", "key-one")

	// The callback deletes the provider after the repository's pre-check but
	// before the binding row is written, simulating a concurrent deletion.
	err := st.DB().Callback().Create().Before("gorm:create").Register("test:delete_provider", func(tx *gorm.DB) {
		if tx.Statement.Table == model.TableSysLLMProviderBindings {
			tx.Session(&gorm.Session{NewDB: true}).Where("id = ?", p.ID).Delete(&model.LLMProvider{})
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetLLMProviderBinding("spec", p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("binding to a provider deleted in the transaction = %v, want ErrNotFound", err)
	}
	id, err := st.LLMProviderBinding("spec")
	if err != nil || id != "" {
		t.Fatalf("binding after rollback = %q, %v; want empty", id, err)
	}
}

func TestCreateLLMProviderMapsConstraintRaceToNameExists(t *testing.T) {
	st := providerTestStore(t)
	err := st.DB().Callback().Create().Before("gorm:create").Register("test:insert_duplicate", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*model.LLMProvider); ok {
			tx.Exec(`INSERT INTO `+model.TableSysLLMProviders+
				` (id, name, base_url, api_key_enc, model, is_global, created_at, updated_at)`+
				` VALUES (?, ?, ?, ?, ?, 0, datetime('now'), datetime('now'))`,
				"dup-row", "primary", "https://dup.test/v1", "enc", "m")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	p := model.LLMProvider{ID: "p1", Name: "primary", BaseURL: "https://primary.test/v1", Model: "m"}
	if err := st.CreateLLMProvider(&p, "key"); !errors.Is(err, ErrLLMProviderNameExists) {
		t.Fatalf("constraint race create = %v, want ErrLLMProviderNameExists", err)
	}
}

func TestUpdateLLMProviderMapsConstraintRaceToNameExists(t *testing.T) {
	st := providerTestStore(t)
	createProvider(t, st, "p1", "primary", "key-one")
	createProvider(t, st, "p2", "other", "key-two")
	err := st.DB().Callback().Update().Before("gorm:update").Register("test:insert_duplicate", func(tx *gorm.DB) {
		if tx.Statement.Table == model.TableSysLLMProviders {
			tx.Exec(`INSERT INTO `+model.TableSysLLMProviders+
				` (id, name, base_url, api_key_enc, model, is_global, created_at, updated_at)`+
				` VALUES (?, ?, ?, ?, ?, 0, datetime('now'), datetime('now'))`,
				"dup-row", "other-name", "https://dup.test/v1", "enc", "m")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.UpdateLLMProvider("p1", "other-name", "https://primary.test/v1", "", "m")
	if !errors.Is(err, ErrLLMProviderNameExists) {
		t.Fatalf("constraint race update = %v, want ErrLLMProviderNameExists", err)
	}
}
