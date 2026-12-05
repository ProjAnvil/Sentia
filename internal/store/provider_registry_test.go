package store

import (
	"errors"
	"testing"

	"sentia/internal/model"
	"sentia/internal/secrets"
)

func providerTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	st, err := OpenPlain(dir+"/providers.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	vault, err := secrets.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetVault(vault)
	return st
}

func createProvider(t *testing.T, st *Store, id, name, key string) model.LLMProvider {
	t.Helper()
	p := model.LLMProvider{ID: id, Name: name, BaseURL: "https://" + name + ".test/v1", APIKeyEnc: "unused", Model: "gpt-test"}
	if err := st.CreateLLMProvider(&p, key); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProviderTablesMigration(t *testing.T) {
	st := providerTestStore(t)
	if !st.DB().Migrator().HasTable(&model.LLMProvider{}) {
		t.Fatalf("table %s is missing", model.TableSysLLMProviders)
	}
	if !st.DB().Migrator().HasTable(&model.LLMProviderBinding{}) {
		t.Fatalf("table %s is missing", model.TableSysLLMProviderBindings)
	}
	var indexes int64
	if err := st.DB().Raw(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`,
		"idx_sys_llm_providers_one_global").Scan(&indexes).Error; err != nil {
		t.Fatal(err)
	}
	if indexes != 1 {
		t.Fatalf("one-global index count = %d, want 1", indexes)
	}

	first := model.LLMProvider{ID: "p1", Name: "one", BaseURL: "https://one.test/v1", APIKeyEnc: "enc-one", Model: "m1", IsGlobal: true}
	if err := st.DB().Create(&first).Error; err != nil {
		t.Fatal(err)
	}
	second := model.LLMProvider{ID: "p2", Name: "two", BaseURL: "https://two.test/v1", APIKeyEnc: "enc-two", Model: "m2", IsGlobal: true}
	if err := st.DB().Create(&second).Error; err == nil {
		t.Fatal("second global provider insert must be rejected by the unique index")
	}
}

func TestLLMProviderCRUD(t *testing.T) {
	st := providerTestStore(t)
	first := createProvider(t, st, "p1", "primary", "key-one")
	createProvider(t, st, "p2", "secondary", "key-two")

	list, err := st.ListLLMProviders()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListLLMProviders = %d, %v; want 2 providers", len(list), err)
	}
	got, err := st.GetLLMProvider(first.ID)
	if err != nil || got.Name != "primary" || got.BaseURL != first.BaseURL {
		t.Fatalf("GetLLMProvider = %+v, %v", got, err)
	}

	updated, err := st.UpdateLLMProvider(first.ID, "primary-renamed", "https://renamed.test/v1", "", "gpt-new")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "primary-renamed" || updated.Model != "gpt-new" || updated.BaseURL != "https://renamed.test/v1" {
		t.Fatalf("UpdateLLMProvider = %+v", updated)
	}
	plain, err := st.DecryptLLMProviderKey(updated.APIKeyEnc)
	if err != nil || plain != "key-one" {
		t.Fatalf("empty key update must keep the old key, got %q, %v", plain, err)
	}
	updated, err = st.UpdateLLMProvider(first.ID, "primary-renamed", first.BaseURL, "key-replaced", "gpt-new")
	if err != nil {
		t.Fatal(err)
	}
	plain, err = st.DecryptLLMProviderKey(updated.APIKeyEnc)
	if err != nil || plain != "key-replaced" {
		t.Fatalf("non-empty key update must replace the key, got %q, %v", plain, err)
	}
	if err := st.DeleteLLMProvider(first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetLLMProvider(first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetLLMProvider after delete = %v, want ErrNotFound", err)
	}
}

func TestLLMProviderKeyEncryption(t *testing.T) {
	st := providerTestStore(t)
	p := createProvider(t, st, "p1", "primary", "sk-super-secret")
	if p.APIKeyEnc == "" || p.APIKeyEnc == "sk-super-secret" {
		t.Fatalf("stored key is not ciphertext: %q", p.APIKeyEnc)
	}
	plain, err := st.DecryptLLMProviderKey(p.APIKeyEnc)
	if err != nil || plain != "sk-super-secret" {
		t.Fatalf("DecryptLLMProviderKey = %q, %v", plain, err)
	}
}

func TestLLMProviderGlobal(t *testing.T) {
	st := providerTestStore(t)
	createProvider(t, st, "p1", "one", "key-one")
	createProvider(t, st, "p2", "two", "key-two")

	if _, err := st.GlobalLLMProvider(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GlobalLLMProvider with no global = %v, want ErrNotFound", err)
	}
	if err := st.SetGlobalLLMProvider("p1"); err != nil {
		t.Fatal(err)
	}
	g, err := st.GlobalLLMProvider()
	if err != nil || g.ID != "p1" {
		t.Fatalf("GlobalLLMProvider = %+v, %v; want p1", g, err)
	}
	if err := st.SetGlobalLLMProvider("p2"); err != nil {
		t.Fatal(err)
	}
	g, err = st.GlobalLLMProvider()
	if err != nil || g.ID != "p2" || !g.IsGlobal {
		t.Fatalf("GlobalLLMProvider = %+v, %v; want p2", g, err)
	}
	list, err := st.ListLLMProviders()
	if err != nil {
		t.Fatal(err)
	}
	globals := 0
	for _, p := range list {
		if p.IsGlobal {
			globals++
		}
	}
	if globals != 1 {
		t.Fatalf("global provider count = %d, want 1", globals)
	}
	if err := st.SetGlobalLLMProvider("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetGlobalLLMProvider(missing) = %v, want ErrNotFound", err)
	}
}

func TestClearGlobalLLMProvider(t *testing.T) {
	st := providerTestStore(t)
	createProvider(t, st, "p1", "one", "key-one")
	createProvider(t, st, "p2", "two", "key-two")

	if err := st.ClearGlobalLLMProvider("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ClearGlobalLLMProvider(missing) = %v, want ErrNotFound", err)
	}
	// Clearing an existing non-global provider is a no-op, not an error.
	if err := st.ClearGlobalLLMProvider("p1"); err != nil {
		t.Fatalf("idempotent clear of non-global provider: %v", err)
	}
	if err := st.SetGlobalLLMProvider("p1"); err != nil {
		t.Fatal(err)
	}
	// Clearing p2 must leave the named global p1 untouched.
	if err := st.ClearGlobalLLMProvider("p2"); err != nil {
		t.Fatal(err)
	}
	if global, err := st.GlobalLLMProvider(); err != nil || global.ID != "p1" {
		t.Fatalf("global after clearing p2 = %+v, %v; want p1", global, err)
	}
	if err := st.ClearGlobalLLMProvider("p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GlobalLLMProvider(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GlobalLLMProvider after clear = %v, want ErrNotFound", err)
	}
	if err := st.ClearGlobalLLMProvider("p1"); err != nil {
		t.Fatalf("second clear must be idempotent: %v", err)
	}
}

func TestLLMProviderBindings(t *testing.T) {
	st := providerTestStore(t)
	createProvider(t, st, "p1", "one", "key-one")
	if id, err := st.LLMProviderBinding("spec"); err != nil || id != "" {
		t.Fatalf("missing binding = %q, %v; want empty and no error", id, err)
	}
	if err := st.SetLLMProviderBinding("spec", "p1"); err != nil {
		t.Fatal(err)
	}
	id, err := st.LLMProviderBinding("spec")
	if err != nil || id != "p1" {
		t.Fatalf("LLMProviderBinding(spec) = %q, %v; want p1", id, err)
	}
	if err := st.ClearLLMProviderBinding("spec"); err != nil {
		t.Fatal(err)
	}
	id, err = st.LLMProviderBinding("spec")
	if err != nil || id != "" {
		t.Fatalf("cleared binding = %q, %v; want empty", id, err)
	}
	if err := st.SetLLMProviderBinding("chat", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetLLMProviderBinding(missing) = %v, want ErrNotFound", err)
	}
}

func TestLLMProviderDuplicate(t *testing.T) {
	st := providerTestStore(t)
	createProvider(t, st, "p1", "primary", "key-one")
	p := model.LLMProvider{ID: "p2", Name: "primary", BaseURL: "https://dup.test/v1", Model: "gpt-test"}
	if err := st.CreateLLMProvider(&p, "key-two"); !errors.Is(err, ErrLLMProviderNameExists) {
		t.Fatalf("duplicate create = %v, want ErrLLMProviderNameExists", err)
	}
	createProvider(t, st, "p2", "secondary", "key-two")
	if _, err := st.UpdateLLMProvider("p1", "secondary", "https://primary.test/v1", "", "gpt-test"); !errors.Is(err, ErrLLMProviderNameExists) {
		t.Fatalf("duplicate name on update = %v, want ErrLLMProviderNameExists", err)
	}
}

func TestLLMProviderDeleteGuards(t *testing.T) {
	st := providerTestStore(t)
	createProvider(t, st, "p1", "one", "key-one")
	createProvider(t, st, "p2", "two", "key-two")

	if err := st.SetGlobalLLMProvider("p1"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteLLMProvider("p1"); !errors.Is(err, ErrLLMProviderGlobal) {
		t.Fatalf("delete global = %v, want ErrLLMProviderGlobal", err)
	}
	if err := st.SetLLMProviderBinding("spec", "p2"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteLLMProvider("p2"); !errors.Is(err, ErrLLMProviderBound) {
		t.Fatalf("delete bound = %v, want ErrLLMProviderBound", err)
	}
	if err := st.ClearLLMProviderBinding("spec"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGlobalLLMProvider("p2"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteLLMProvider("p1"); err != nil {
		t.Fatalf("delete unbound non-global provider: %v", err)
	}
}
