package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLLMProviderTableNames(t *testing.T) {
	if TableSysLLMProviders != "sys_llm_providers" {
		t.Fatalf("TableSysLLMProviders = %q, want sys_llm_providers", TableSysLLMProviders)
	}
	if TableSysLLMProviderBindings != "sys_llm_provider_bindings" {
		t.Fatalf("TableSysLLMProviderBindings = %q, want sys_llm_provider_bindings", TableSysLLMProviderBindings)
	}
}

func TestLLMProviderModels(t *testing.T) {
	p := LLMProvider{
		ID: "p1", Name: "primary", BaseURL: "https://example.test/v1",
		APIKeyEnc: "secret-ciphertext", Model: "gpt-test", IsGlobal: true,
	}
	if got := p.TableName(); got != TableSysLLMProviders {
		t.Fatalf("LLMProvider.TableName() = %q, want %q", got, TableSysLLMProviders)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "api_key_enc") || strings.Contains(string(raw), "secret-ciphertext") {
		t.Fatalf("provider JSON leaks the stored key: %s", raw)
	}
	b := LLMProviderBinding{FeatureID: "spec", ProviderID: "p1"}
	if got := b.TableName(); got != TableSysLLMProviderBindings {
		t.Fatalf("LLMProviderBinding.TableName() = %q, want %q", got, TableSysLLMProviderBindings)
	}
}
