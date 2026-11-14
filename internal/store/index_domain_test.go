// index_domain_test.go: phase-2 embedding-domain isolation (rembed spec) — the vec_chunks
// embedder_ver column, the legacy-row migration backfill, the embedder-version helper, and the
// domain-filter SQL constructor. All tests run on OpenPlain databases (the vec0 module is
// unavailable in test binaries), so retrieval is asserted at the SQL level and IndexEntity keeps
// failing on plain DBs exactly as before — domain filtering changes nothing about the missing
// virtual table.
package store

import (
	"strings"
	"testing"
)

// stubEmbedder is a plain Embedder (no Version method). It stands in for embed.LocalEmbedder,
// which cannot be imported here: embed already imports store, so a store-internal test importing
// embed would cycle. LocalEmbedder predates versioning and implements only Embedder, so the
// fallback path exercised here is exactly its behavior.
type stubEmbedder struct{ dim int }

func (e *stubEmbedder) Dim() int { return e.dim }
func (e *stubEmbedder) Embed(string) ([]float32, error) { return make([]float32, e.dim), nil }

// stubVersionedEmbedder implements VersionedEmbedder with a fixed version.
type stubVersionedEmbedder struct {
	stubEmbedder
	ver string
}

func (e *stubVersionedEmbedder) Version() string { return e.ver }

// openDomainStore builds a plain test Store with the given embedder.
func openDomainStore(t *testing.T, emb Embedder) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/domain.db", emb)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestEmbedderVersion covers the domain-key helper: a plain embedder (the LocalEmbedder surface)
// and a nil embedder (OpenPlain without vector indexing) both fall back to the local-v1 domain;
// a VersionedEmbedder reports its own generation; an empty Version() also falls back so the
// migration invariant "embedder_ver is never ''" holds.
func TestEmbedderVersion(t *testing.T) {
	tests := []struct {
		name string
		emb  Embedder
		want string
	}{
		{"plain embedder falls back to local", &stubEmbedder{dim: 384}, LocalEmbedderVersion},
		{"nil embedder falls back to local", nil, LocalEmbedderVersion},
		{"versioned embedder reports own version", &stubVersionedEmbedder{stubEmbedder{384}, "rembed:test-model"}, "rembed:test-model"},
		{"empty version falls back to local", &stubVersionedEmbedder{stubEmbedder{384}, ""}, LocalEmbedderVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := embedderVersion(tt.emb); got != tt.want {
				t.Fatalf("embedderVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestStoreEmbedderVersionAndSetEmbedder: the exported accessors — EmbedderVersion follows the
// active embedder across SetEmbedder swaps (settings-driven provider reload shape).
func TestStoreEmbedderVersionAndSetEmbedder(t *testing.T) {
	s := openDomainStore(t, nil)
	if got := s.EmbedderVersion(); got != LocalEmbedderVersion {
		t.Fatalf("nil embedder: EmbedderVersion() = %q, want %q", got, LocalEmbedderVersion)
	}
	s.SetEmbedder(&stubVersionedEmbedder{stubEmbedder{384}, "rembed:bge-small"})
	if got := s.EmbedderVersion(); got != "rembed:bge-small" {
		t.Fatalf("versioned embedder: EmbedderVersion() = %q, want %q", got, "rembed:bge-small")
	}
	s.SetEmbedder(&stubEmbedder{dim: 384})
	if got := s.EmbedderVersion(); got != LocalEmbedderVersion {
		t.Fatalf("plain embedder: EmbedderVersion() = %q, want %q", got, LocalEmbedderVersion)
	}
}

// TestMigrateBackfillsVecChunkEmbedderVer: rows written before the embedder_ver column existed
// (embedded as '' via raw SQL, bypassing the model) are stamped into the local-v1 domain the next
// time migrateBase runs (re-open); already-stamped rows keep their domain and a second re-open
// changes nothing (idempotent).
func TestMigrateBackfillsVecChunkEmbedderVer(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	// One legacy row ('' version) and one already-stamped rembed row: the backfill must converge
	// the former and never touch the latter.
	for _, r := range []struct{ id int64; ver string }{{1, ""}, {2, "rembed:keep"}} {
		if err := s.db.Exec(`INSERT INTO vec_chunks (entity_type, entity_id, title, chunk_text, allowed_roles, embedder_ver, created_at)
		  VALUES ('feature', ?, 'legacy', 'text', '[]', ?, ?)`, r.id, r.ver, Now()).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	for round := 1; round <= 2; round++ {
		s, err = OpenPlain(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		var legacy, stamped string
		if err := s.db.Raw(`SELECT embedder_ver FROM vec_chunks WHERE entity_id = 1`).Scan(&legacy).Error; err != nil {
			t.Fatal(err)
		}
		if legacy != LocalEmbedderVersion {
			t.Fatalf("round %d: 旧行应回填为 %q, got %q", round, LocalEmbedderVersion, legacy)
		}
		if err := s.db.Raw(`SELECT embedder_ver FROM vec_chunks WHERE entity_id = 2`).Scan(&stamped).Error; err != nil {
			t.Fatal(err)
		}
		if stamped != "rembed:keep" {
			t.Fatalf("round %d: 已标域行不应被改写: got %q", round, stamped)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestIndexEntityStillFailsOnPlainDB pins the OpenPlain regression surface: with an embedder
// injected, IndexEntity reaches the vec_chunks_vec insert and fails for lack of the vec0 virtual
// table, exactly as before domain filtering (test binaries cannot load vec0).
func TestIndexEntityStillFailsOnPlainDB(t *testing.T) {
	s := openDomainStore(t, &stubEmbedder{dim: 384})
	err := s.IndexEntity(ChunkSource{EntityType: "feature", EntityID: 1, Title: "t", Text: "hello"})
	if err == nil {
		t.Fatal("OpenPlain 库上 IndexEntity 应因缺 vec_chunks_vec 失败")
	}
	if !strings.Contains(err.Error(), "vec_chunks_vec") {
		t.Fatalf("失败应指向 vec_chunks_vec 虚拟表缺失, got %q", err.Error())
	}
}

// TestDomainFilter asserts the domain-isolation predicate injected into every search JOIN.
func TestDomainFilter(t *testing.T) {
	tests := []struct {
		name, ver, wantFragment string
	}{
		{"local domain", "local-v1", "c.embedder_ver = 'local-v1'"},
		{"rembed domain", "rembed:bge-small", "c.embedder_ver = 'rembed:bge-small'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domainFilter(tt.ver); !strings.Contains(got, tt.wantFragment) {
				t.Fatalf("domainFilter(%q) = %q, want fragment %q", tt.ver, got, tt.wantFragment)
			}
		})
	}
	// The version is embedder-defined, not user input, but a quote must never break out of the
	// literal (the migration invariant relies on well-formed values).
	if got, want := domainFilter("x' OR 1=1--"), "c.embedder_ver = 'x OR 1=1--'"; got != want {
		t.Fatalf("domainFilter 应剥离引号: got %q, want %q", got, want)
	}
}
