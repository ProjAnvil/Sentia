// open_test.go: unit tests for the shared startup assembly — openStoreWithEmbedder
// (open/wire/select error surfaces, default-local happy path) and its decision point
// selectEmbedder. Test binaries cannot load the sqlite-vec binding, so the opener seam
// is substituted with store.OpenPlain (the vec0-less twin); the rembed success path
// would download a ~470MB model and is deliberately not exercised (internal/embed
// covers NewForProvider's ref fallback).
package main

import (
	"errors"
	"strings"
	"testing"
	"time"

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

// plainOpener swaps the opener seam to store.OpenPlain for one test (vec0 is unavailable
// in test binaries) and restores it afterwards.
func plainOpener(t *testing.T) {
	t.Helper()
	prev := openStore
	openStore = store.OpenPlain
	t.Cleanup(func() { openStore = prev })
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

// stubDimEmbedder satisfies store.Embedder with a fixed dimension — enough to drive
// checkEmbedderDim's arms without loading a model (Embed is never called; RembedEmbedder's
// Dim comes from the loaded model, and NewForProvider cannot be substituted with a stub).
type stubDimEmbedder struct{ dim int }

func (e stubDimEmbedder) Dim() int { return e.dim }
func (e stubDimEmbedder) Embed(string) ([]float32, error) {
	return nil, errors.New("stub: not implemented")
}

// TestCheckEmbedderDim covers the boot dim guard's outcomes: the local hash embedder
// (the store.EmbedDim contract) passes, any other matching width passes, and a mismatch
// fails naming the configured model ref, the actual and expected dimensions, and the
// fixed-at-creation vec0 table so the operator knows re-creating the index is the only
// way to change the expected side.
func TestCheckEmbedderDim(t *testing.T) {
	tests := []struct {
		name     string
		emb      store.Embedder
		modelRef string
		wantErr  bool
		frags    []string // fragments the error must carry (wantErr only)
	}{
		{name: "local hash embedder passes", emb: embed.NewLocal(store.EmbedDim), modelRef: ""},
		{name: "matching width passes", emb: stubDimEmbedder{dim: store.EmbedDim}, modelRef: "intfloat/multilingual-e5-small"},
		{
			name:     "mismatch fails with ref, dims, and vec0 hint",
			emb:      stubDimEmbedder{dim: 1024},
			modelRef: "BAAI/bge-m3",
			wantErr:  true,
			frags:    []string{"BAAI/bge-m3", "1024", "384", "vec0"},
		},
		{
			name:    "mismatch with empty ref names the default model",
			emb:     stubDimEmbedder{dim: 768},
			wantErr: true,
			frags:   []string{embed.DefaultRembedRef, "768"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkEmbedderDim(tt.emb, tt.modelRef)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("checkEmbedderDim() error = nil, want dimension mismatch (emb dim %d)", tt.emb.Dim())
				}
				for _, frag := range tt.frags {
					if !strings.Contains(err.Error(), frag) {
						t.Fatalf("checkEmbedderDim() error = %q, must contain %q", err.Error(), frag)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("checkEmbedderDim() unexpected error: %v", err)
			}
		})
	}
}

// TestOpenStoreWithEmbedderDefaultLocal: the zero-config happy path — no settings, no
// wire hook — opens the store, selects the local embedder, and stamps the local-v1
// retrieval domain (EmbedderVersion proves SetEmbedder ran). The rebuild gate is a
// no-op for the local domain and the background sweep fires without blocking boot.
func TestOpenStoreWithEmbedderDefaultLocal(t *testing.T) {
	plainOpener(t)
	st, err := openStoreWithEmbedder(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("openStoreWithEmbedder() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if got := st.EmbedderVersion(); got != store.LocalEmbedderVersion {
		t.Fatalf("openStoreWithEmbedder() EmbedderVersion() = %q, want %q", got, store.LocalEmbedderVersion)
	}
}

// TestOpenStoreWithEmbedderNoBootSweep: SENTIA_NO_BOOT_SWEEP=1 (the e2e fixture seam) keeps
// boot working with the compensation sweep suppressed — the demo pending-index row must
// survive for the badge specs. A pending record is seeded after open and must stay
// un-indexed (the boot sweep is the only background writer of indexed_at).
func TestOpenStoreWithEmbedderNoBootSweep(t *testing.T) {
	plainOpener(t)
	t.Setenv("SENTIA_NO_BOOT_SWEEP", "1")
	st, err := openStoreWithEmbedder(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("openStoreWithEmbedder() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.DB().Exec(`INSERT INTO app_kb_archives (source_type, source_id, title, content, checksum, created_at)
	  VALUES ('frozen_spec', NULL, 'pending fixture', 'text', 'abc', '2026-11-14 00:00:00')`).Error; err != nil {
		t.Fatal(err)
	}
	// Give a (wrongly started) sweep a beat, then assert the row stayed pending.
	time.Sleep(200 * time.Millisecond)
	var n int64
	if err := st.DB().Raw(`SELECT COUNT(*) FROM app_kb_archives WHERE indexed_at IS NULL`).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pending rows = %d, want 1 (boot sweep must be skipped)", n)
	}
}

// TestOpenStoreWithEmbedderOpenError: the opener seam failing surfaces as the
// contextualized "open database failed" wrap, and the store is never returned.
func TestOpenStoreWithEmbedderOpenError(t *testing.T) {
	prev := openStore
	openStore = func(path string, emb store.Embedder) (*store.Store, error) {
		return nil, errors.New("vec0 unavailable")
	}
	t.Cleanup(func() { openStore = prev })
	st, err := openStoreWithEmbedder(t.TempDir(), nil)
	if err == nil {
		_ = st.Close()
		t.Fatal("openStoreWithEmbedder() error = nil, want open failure")
	}
	if !strings.Contains(err.Error(), "open database failed") || !strings.Contains(err.Error(), "vec0 unavailable") {
		t.Fatalf("openStoreWithEmbedder() error = %q, want wrapped open failure", err.Error())
	}
}

// TestOpenStoreWithEmbedderWireError: a failing wire hook closes the store and wraps
// the cause — the caller must not keep a half-wired store handle.
func TestOpenStoreWithEmbedderWireError(t *testing.T) {
	plainOpener(t)
	_, err := openStoreWithEmbedder(t.TempDir(), func(*store.Store) error {
		return errors.New("seed exploded")
	})
	if err == nil {
		t.Fatal("openStoreWithEmbedder() error = nil, want wire failure")
	}
	if !strings.Contains(err.Error(), "store wiring failed") || !strings.Contains(err.Error(), "seed exploded") {
		t.Fatalf("openStoreWithEmbedder() error = %q, want wrapped wire failure", err.Error())
	}
}

// TestOpenStoreWithEmbedderSelectError: a configured-but-unloadable rembed provider
// fails boot (no silent degradation to local). The wire hook is where the test writes
// the settings, mirroring a previously configured db.
func TestOpenStoreWithEmbedderSelectError(t *testing.T) {
	plainOpener(t)
	_, err := openStoreWithEmbedder(t.TempDir(), func(st *store.Store) error {
		if err := st.SetSetting("llm.embed_provider", embed.ProviderRembed); err != nil {
			return err
		}
		return st.SetSetting("llm.embed_model", "not-a-model-id")
	})
	if err == nil {
		t.Fatal("openStoreWithEmbedder() error = nil, want rembed load failure")
	}
	if !strings.Contains(err.Error(), "REMBED_CACHE") {
		t.Fatalf("openStoreWithEmbedder() error = %q, must carry the REMBED_CACHE hint", err.Error())
	}
}

// insertVerChunk seeds one vec_chunks row in the given retrieval domain (raw SQL: the
// domain helpers of internal/store are not exported).
func insertVerChunk(t *testing.T, st *store.Store, ver string, entityID int64) {
	t.Helper()
	if err := st.DB().Exec(`INSERT INTO app_chat_vec_chunks (entity_type, entity_id, title, chunk_text, allowed_roles, embedder_ver, created_at)
	  VALUES ('feature', ?, 'title', 'chunk', '[]', ?, '2026-11-14 00:00:00')`, entityID, ver).Error; err != nil {
		t.Fatal(err)
	}
}

func countVerChunks(t *testing.T, st *store.Store, ver string) int64 {
	t.Helper()
	var n int64
	if err := st.DB().Raw(`SELECT COUNT(*) FROM app_chat_vec_chunks WHERE embedder_ver = ?`, ver).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRembedCacheDir pins the hint resolution: REMBED_CACHE wins, otherwise the user
// cache dir default. (The final fallback arm — os.UserCacheDir itself failing — cannot
// be induced portably and stays uncovered.)
func TestRembedCacheDir(t *testing.T) {
	t.Setenv("REMBED_CACHE", "/tmp/custom-rembed-cache")
	if got := rembedCacheDir(); got != "/tmp/custom-rembed-cache" {
		t.Fatalf("rembedCacheDir() = %q, want /tmp/custom-rembed-cache", got)
	}
	t.Setenv("REMBED_CACHE", "")
	got := rembedCacheDir()
	if got == "" || strings.Contains(got, "unavailable") {
		t.Fatalf("rembedCacheDir() = %q, want the user cache dir default", got)
	}
}

// TestMaybeRebuildDomain covers the gate's branching on an OpenPlain store (the rembed
// success path needs a loadable model, so the copy branch is asserted through its
// deterministic OpenPlain failure: vec_chunks_vec missing → transaction rollback →
// log-and-continue, target stays empty for the next-restart retry).
func TestMaybeRebuildDomain(t *testing.T) {
	const target = "rembed:target"

	t.Run("local domain is a no-op", func(t *testing.T) {
		s := openAssemblyStore(t)
		maybeRebuildDomain(s, store.LocalEmbedderVersion) // must not count, copy, or panic
	})

	t.Run("skips when target already populated", func(t *testing.T) {
		s := openAssemblyStore(t)
		insertVerChunk(t, s, store.LocalEmbedderVersion, 1)
		insertVerChunk(t, s, target, 2)
		maybeRebuildDomain(s, target)
		if got := countVerChunks(t, s, target); got != 1 {
			t.Fatalf("target rows = %d, want untouched 1", got)
		}
		if got := countVerChunks(t, s, store.LocalEmbedderVersion); got != 1 {
			t.Fatalf("local rows = %d, want untouched 1", got)
		}
	})

	t.Run("skips when source domain empty", func(t *testing.T) {
		s := openAssemblyStore(t)
		insertVerChunk(t, s, target, 1)
		maybeRebuildDomain(s, target)
		if got := countVerChunks(t, s, target); got != 1 {
			t.Fatalf("target rows = %d, want untouched 1", got)
		}
	})

	t.Run("attempts copy on empty target with populated source; plain-store failure leaves no half rows", func(t *testing.T) {
		s := openAssemblyStore(t)
		s.SetEmbedder(embed.NewLocal(store.EmbedDim)) // ReindexDomain needs an embedder to reach the vec0 insert
		insertVerChunk(t, s, store.LocalEmbedderVersion, 1)
		insertVerChunk(t, s, store.LocalEmbedderVersion, 2)
		maybeRebuildDomain(s, target) // log-and-continue: boot must survive the rebuild failure
		if got := countVerChunks(t, s, target); got != 0 {
			t.Fatalf("target rows after failed rebuild = %d, want 0 (transaction rolled back)", got)
		}
		if got := countVerChunks(t, s, store.LocalEmbedderVersion); got != 2 {
			t.Fatalf("local rows after failed rebuild = %d, want untouched 2", got)
		}
	})
}
