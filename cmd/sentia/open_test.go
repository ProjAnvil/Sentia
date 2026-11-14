// open_test.go: unit tests for the shared startup assembly's decision point —
// selectEmbedder. The full openStoreWithEmbedder chain opens a real database and
// fires background sweeps, so only the provider decision (and its error surface)
// is asserted here; the rembed success path would download a ~470MB model and is
// deliberately not exercised (internal/embed covers NewForProvider's ref fallback).
package main

import (
	"strings"
	"testing"

	"sentia/internal/embed"
	"sentia/internal/store"
)

// openAssemblyStore builds a plain (vec0-less) store: settings reads/writes are
// all selectEmbedder touches, so OpenPlain is enough.
func openAssemblyStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenPlain(t.TempDir()+"/assembly.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestSelectEmbedder(t *testing.T) {
	tests := []struct {
		name      string
		provider  string // llm.embed_provider ("" = unconfigured -> local default)
		model     string // llm.embed_model
		wantErr   bool
		wantLocal bool   // expect *embed.LocalEmbedder
		wantVer   string // expected retrieval domain ("" = irrelevant on error)
	}{
		{name: "unconfigured defaults to local", wantLocal: true, wantVer: store.LocalEmbedderVersion},
		{name: "explicit local provider", provider: embed.ProviderLocal, wantLocal: true, wantVer: store.LocalEmbedderVersion},
		// A ref without a slash is neither a directory nor an org/name Hub id, so
		// rembed.Load fails deterministically offline — no network in tests.
		{name: "rembed with invalid ref fails", provider: embed.ProviderRembed, model: "not-a-model-id", wantErr: true},
		{name: "unknown provider fails", provider: "bogus", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openAssemblyStore(t)
			if tt.provider != "" {
				if err := s.SetSetting("llm.embed_provider", tt.provider); err != nil {
					t.Fatal(err)
				}
			}
			if tt.model != "" {
				if err := s.SetSetting("llm.embed_model", tt.model); err != nil {
					t.Fatal(err)
				}
			}
			emb, ver, err := selectEmbedder(s)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("selectEmbedder() error = nil, want failure (emb=%T ver=%q)", emb, ver)
				}
				if emb != nil {
					t.Fatalf("selectEmbedder() embedder = %T on error, want nil", emb)
				}
				return
			}
			if err != nil {
				t.Fatalf("selectEmbedder() unexpected error: %v", err)
			}
			if tt.wantLocal {
				if _, ok := emb.(*embed.LocalEmbedder); !ok {
					t.Fatalf("selectEmbedder() embedder = %T, want *embed.LocalEmbedder", emb)
				}
			}
			if ver != tt.wantVer {
				t.Fatalf("selectEmbedder() version = %q, want %q", ver, tt.wantVer)
			}
		})
	}
}

// TestSelectEmbedderRembedErrorHint: the rembed failure must be operator-actionable —
// naming the cache location and the first-run download, so an offline first start is
// diagnosable from the caller's log.Fatal line alone.
func TestSelectEmbedderRembedErrorHint(t *testing.T) {
	s := openAssemblyStore(t)
	if err := s.SetSetting("llm.embed_provider", embed.ProviderRembed); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("llm.embed_model", "not-a-model-id"); err != nil {
		t.Fatal(err)
	}
	_, _, err := selectEmbedder(s)
	if err == nil {
		t.Fatal("selectEmbedder() error = nil, want rembed load failure")
	}
	for _, frag := range []string{"REMBED_CACHE", "~470MB"} {
		if !strings.Contains(err.Error(), frag) {
			t.Fatalf("selectEmbedder() error = %q, must contain %q", err.Error(), frag)
		}
	}
}
