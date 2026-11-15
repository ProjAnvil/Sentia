package embed

import (
	"os"
	"strings"
	"testing"

	"sentia/internal/store"
)

// Task 10 (knowledge-archive & re-embed spec): the provider registry names the
// embedder generations. The local hash embedder stays the zero-dependency
// default; rembed is the experimental neural backend.

func TestNewForProviderLocal(t *testing.T) {
	e, err := NewForProvider("local", "")
	if err != nil {
		t.Fatalf("NewForProvider(local): %v", err)
	}
	le, ok := e.(*LocalEmbedder)
	if !ok {
		t.Fatalf("NewForProvider(local) = %T, want *LocalEmbedder", e)
	}
	if got := le.Dim(); got != store.EmbedDim {
		t.Errorf("local dim = %d, want %d (store.EmbedDim)", got, store.EmbedDim)
	}
}

func TestNewForProviderUnknown(t *testing.T) {
	_, err := NewForProvider("foo", "")
	if err == nil {
		t.Fatal("NewForProvider(foo): want error, got nil")
	}
	if !strings.Contains(err.Error(), "foo") {
		t.Errorf("error should name the rejected provider, got: %v", err)
	}
}

// The real rembed model load never enters CI (network/weights): the rembed
// branch asserts only error propagation for an invalid ref — offline, no cache.
func TestNewForProviderRembedInvalidRef(t *testing.T) {
	_, err := NewForProvider("rembed", "./nonexistent")
	if err == nil {
		t.Fatal("NewForProvider(rembed, ./nonexistent): want error, got nil")
	}
	if !strings.Contains(err.Error(), "./nonexistent") {
		t.Errorf("error should carry the model ref/path, got: %v", err)
	}
}

// The local embedder's generation identity is the store-declared constant
// (declared in store to keep embed -> store one-way). Phase-2 re-embed keys
// off it — an accidental change would silently skip or redo every backfill,
// so pin the value.
func TestLocalEmbedderVersionConstant(t *testing.T) {
	if got := store.LocalEmbedderVersion; got != "local-v1" {
		t.Errorf("store.LocalEmbedderVersion = %q, want %q", got, "local-v1")
	}
}

// Optional, local-only: with a populated cache (REMBED_CACHE plus
// SENTIA_EMBED_REMBED_REF naming a cached model ref), Version() reports
// "rembed:<ref>". Skipped in CI — the real load needs the cached weights.
func TestRembedVersionCachedModel(t *testing.T) {
	ref := os.Getenv("SENTIA_EMBED_REMBED_REF")
	if ref == "" {
		t.Skip("set SENTIA_EMBED_REMBED_REF (plus REMBED_CACHE to a populated cache) to exercise the real-model Version path")
	}
	e, err := NewRembed(ref)
	if err != nil {
		t.Fatalf("NewRembed(%q): %v", ref, err)
	}
	defer e.Close()
	want := "rembed:" + strings.TrimPrefix(ref, "hf:")
	if got := e.Version(); got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}
}

// TestDownloadToCacheOfflinePaths covers the D9 pre-download's pre-network
// branches only (no Hugging Face egress in CI): a local-directory ref needs
// no download (nil), a non-id/non-path ref is refused, and rembed's
// local-path heuristic — an org/name whose parent segment IS a local
// directory must fail as a missing local path, not silently turn into
// network egress — is mirrored.
func TestDownloadToCacheOfflinePaths(t *testing.T) {
	// A local directory ref: nothing to pre-download.
	dir := t.TempDir()
	if err := DownloadToCache(dir, nil); err != nil {
		t.Fatalf("DownloadToCache(local dir %q) = %v, want nil", dir, err)
	}
	// Neither a local path nor an org/name id.
	if err := DownloadToCache("not-a-model-id", nil); err == nil {
		t.Fatal("DownloadToCache(garbage) = nil, want an error naming the ref")
	} else if !strings.Contains(err.Error(), "not-a-model-id") {
		t.Errorf("error should name the rejected ref, got: %v", err)
	}
	// Parent-directory heuristic: "models/missing" with ./models present is a
	// missing LOCAL path, and the error must say so (use the hf: hint). The
	// heuristic is CWD-relative like rembed's, so the test parks itself in a
	// temp dir first.
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("models", 0o755); err != nil {
		t.Fatal(err)
	}
	err := DownloadToCache("models/missing", nil)
	if err == nil {
		t.Fatal("DownloadToCache(missing local path) = nil, want the local-path error")
	}
	if !strings.Contains(err.Error(), "local path") {
		t.Errorf("error should explain the local-path assumption, got: %v", err)
	}
}
