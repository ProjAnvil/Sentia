// index_domain_test.go: phase-2 embedding-domain isolation (rembed spec) — the app_chat_vec_chunks
// embedder_ver column, the legacy-row migration backfill, the embedder-version helper, and the
// domain-filter SQL constructor. All tests run on OpenPlain databases (the vec0 module is
// unavailable in test binaries), so retrieval is asserted at the SQL level and IndexEntity keeps
// failing on plain DBs exactly as before — domain filtering changes nothing about the missing
// virtual table.
package store

import (
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// stubEmbedder is a plain Embedder (no Version method). It stands in for embed.LocalEmbedder,
// which cannot be imported here: embed already imports store, so a store-internal test importing
// embed would cycle. LocalEmbedder predates versioning and implements only Embedder, so the
// fallback path exercised here is exactly its behavior.
type stubEmbedder struct{ dim int }

func (e *stubEmbedder) Dim() int                        { return e.dim }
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
// migration invariant "embedder_ver is never ”" holds.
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
// active embedder across SetEmbedder swaps (sys_core_settings-driven provider reload shape).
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

// TestSetEmbedderConcurrentSwap is the T8-review race regression: the D9
// model-download slot swaps the embedder from a background goroutine while
// index reads run, so SetEmbedder vs Embedder/EmbedderVersion must be
// race-free (atomic pointer — a bare field swap trips the race detector
// here). Writers alternate between the different concrete stub types and nil
// precisely because the atomic.Value route would panic on the type change.
func TestSetEmbedderConcurrentSwap(t *testing.T) {
	s := openDomainStore(t, &stubEmbedder{dim: 384})
	var wg sync.WaitGroup
	for w := 0; w < 2; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				switch (w + i) % 3 {
				case 0:
					s.SetEmbedder(nil)
				case 1:
					s.SetEmbedder(&stubEmbedder{dim: 384})
				default:
					s.SetEmbedder(&stubVersionedEmbedder{stubEmbedder{384}, "rembed:race"})
				}
			}
		}(w)
	}
	for r := 0; r < 2; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				if emb := s.Embedder(); emb != nil {
					if _, err := emb.Embed("race probe"); err != nil {
						t.Errorf("Embed: %v", err)
						return
					}
				}
				_ = s.EmbedderVersion()
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("concurrent swap test hung")
	}
	// Sanity: the atomic still resolves a final embedder.
	s.SetEmbedder(&stubVersionedEmbedder{stubEmbedder{384}, "rembed:final"})
	if got := s.EmbedderVersion(); got != "rembed:final" {
		t.Fatalf("final EmbedderVersion() = %q, want rembed:final", got)
	}
}

// TestMigrateBackfillsVecChunkEmbedderVer reproduces the real upgrade path: a database written
// before the embedder_ver column existed is re-opened after the phase-2 model lands. AutoMigrate
// ALTER TABLE ADD COLUMN fills the legacy row with NULL (not ”), so the backfill must match NULL
// as well as ” (in-app zero-value writes). Already-stamped rows keep their domain and a second
// re-open changes nothing (idempotent).
func TestMigrateBackfillsVecChunkEmbedderVer(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Roll the schema back to pre-phase-2: drop the index first (SQLite refuses to drop an indexed
	// column), then the column itself, and write legacy rows the way the old schema did.
	if err := s.db.Exec(`DROP INDEX IF EXISTS idx_vec_ver`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Exec(`ALTER TABLE app_chat_vec_chunks DROP COLUMN embedder_ver`).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2} {
		if err := s.db.Exec(`INSERT INTO app_chat_vec_chunks (entity_type, entity_id, title, chunk_text, allowed_roles, created_at)
		  VALUES ('feature', ?, 'legacy', 'text', '[]', ?)`, id, Now()).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// The upgrade open: AutoMigrate re-adds the column and SQLite fills the legacy rows with NULL
	// (not '') — the backfill must stamp them into the local-v1 domain right here, or they stay
	// invisible to every domain-filtered search forever.
	s, err = OpenPlain(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2} {
		var got sql.NullString
		if err := s.db.Raw(`SELECT embedder_ver FROM app_chat_vec_chunks WHERE entity_id = ?`, id).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		if !got.Valid || got.String != LocalEmbedderVersion {
			t.Fatalf("after an upgrade open, old rows should be filled with %q, got %v", LocalEmbedderVersion, got)
		}
	}
	// Post-upgrade rows: an in-app zero-value write ('', writer omitting EmbedderVer) converges on
	// the next migration; an already-stamped rembed row must never be touched.
	for _, r := range []struct {
		id  int64
		ver sql.NullString
	}{{3, sql.NullString{String: "", Valid: true}}, {4, sql.NullString{String: "rembed:keep", Valid: true}}} {
		if err := s.db.Exec(`INSERT INTO app_chat_vec_chunks (entity_type, entity_id, title, chunk_text, allowed_roles, embedder_ver, created_at)
		  VALUES ('feature', ?, 'legacy', 'text', '[]', ?, ?)`, r.id, r.ver, Now()).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Two more opens: the '' row converges on the first, the second proves idempotence.
	for round := 3; round <= 4; round++ {
		s, err = OpenPlain(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := map[int64]string{1: LocalEmbedderVersion, 2: LocalEmbedderVersion, 3: LocalEmbedderVersion, 4: "rembed:keep"}
		for id, w := range want {
			var got sql.NullString
			if err := s.db.Raw(`SELECT embedder_ver FROM app_chat_vec_chunks WHERE entity_id = ?`, id).Scan(&got).Error; err != nil {
				t.Fatal(err)
			}
			if !got.Valid || got.String != w {
				t.Fatalf("round %d: entity %d embedder_ver = %v, want %q", round, id, got, w)
			}
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestBackfillVecEmbedderVerErrorArm: the backfill's only failure mode is the UPDATE itself
// erroring (a broken database handle) — induced here by closing the underlying sql.DB so the
// wrap ("app_chat_vec_chunks embedder_ver backfill") surfaces instead of a bare driver error.
func TestBackfillVecEmbedderVerErrorArm(t *testing.T) {
	s := openDomainStore(t, nil)
	sqlDB, err := s.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillVecEmbedderVer(); err == nil || !strings.Contains(err.Error(), "vec_chunks embedder_ver backfill") {
		t.Fatalf("backfillVecEmbedderVer() on a closed db = %v, want wrapped backfill error", err)
	}
}

// TestIndexEntityStillFailsOnPlainDB pins the OpenPlain regression surface: with an embedder
// injected, IndexEntity reaches the app_chat_vec_chunks_vec insert and fails for lack of the vec0 virtual
// table, exactly as before domain filtering (test binaries cannot load vec0).
func TestIndexEntityStillFailsOnPlainDB(t *testing.T) {
	s := openDomainStore(t, &stubEmbedder{dim: 384})
	err := s.IndexEntity(ChunkSource{EntityType: "feature", EntityID: 1, Title: "t", Text: "hello"})
	if err == nil {
		t.Fatal("IndexEntity on an OpenPlain store must fail for lack of vec_chunks_vec")
	}
	if !strings.Contains(err.Error(), "vec_chunks_vec") {
		t.Fatalf("failure should point at the missing vec_chunks_vec virtual table, got %q", err.Error())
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
		t.Fatalf("domainFilter should strip quotes: got %q, want %q", got, want)
	}
}

// ---------- copy-based domain rebuild (Task 12: ReindexDomain) ----------

// insertDomainChunk writes a app_chat_vec_chunks row raw, so a plain (vec0-less) database can still carry
// domain payload for the rebuild tests — same manual-INSERT pattern as the migration test above.
func insertDomainChunk(t *testing.T, s *Store, entityType string, entityID int64, title, chunk, roles, ver string) {
	t.Helper()
	if err := s.db.Exec(`INSERT INTO app_chat_vec_chunks (entity_type, entity_id, title, chunk_text, allowed_roles, embedder_ver, created_at)
	  VALUES (?, ?, ?, ?, ?, ?, ?)`, entityType, entityID, title, chunk, roles, ver, Now()).Error; err != nil {
		t.Fatal(err)
	}
}

// countDomainRows counts the chunks of one retrieval domain.
func countDomainRows(t *testing.T, s *Store, ver string) int {
	t.Helper()
	var n int64
	if err := s.db.Raw(`SELECT COUNT(*) FROM app_chat_vec_chunks WHERE embedder_ver = ?`, ver).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// TestCollectDomainChunks (rebuild layer 1, vec0-independent): the candidate collector reads only
// the from domain, skips chat message vectors (in-session memory is not material payload), and
// preserves the original embed input (title + chunk_text) plus the metadata a verbatim copy needs.
func TestCollectDomainChunks(t *testing.T) {
	s := openDomainStore(t, &stubEmbedder{dim: 384})
	// from domain has three rows: two chunks of the same entity + one api chunk with a role restriction
	insertDomainChunk(t, s, "feature", 1, "登录功能", "chunk-one", "[]", LocalEmbedderVersion)
	insertDomainChunk(t, s, "feature", 1, "登录功能", "chunk-two", "[]", LocalEmbedderVersion)
	insertDomainChunk(t, s, "api", 7, "创建用户", "POST /users", `["admin"]`, LocalEmbedderVersion)
	// chat row in the from domain: session memory is not part of material rebuild and must be skipped
	insertDomainChunk(t, s, "chat", 99, "会话消息", "in-session memory", "[]", LocalEmbedderVersion)
	// one row in the to domain: the target already has data, so it is not a from candidate
	insertDomainChunk(t, s, "feature", 2, "别的域", "already migrated", "[]", "rembed:target")

	got, err := s.collectDomainChunks(LocalEmbedderVersion)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("collectDomainChunks returned %d rows, want 3 (chat skipped, to domain excluded)", len(got))
	}
	want := []domainChunk{
		{EntityType: "feature", EntityID: 1, Title: "登录功能", ChunkText: "chunk-one", AllowedRoles: "[]"},
		{EntityType: "feature", EntityID: 1, Title: "登录功能", ChunkText: "chunk-two", AllowedRoles: "[]"},
		{EntityType: "api", EntityID: 7, Title: "创建用户", ChunkText: "POST /users", AllowedRoles: `["admin"]`},
	}
	for i, w := range want {
		if got[i].EntityType != w.EntityType || got[i].EntityID != w.EntityID || got[i].Title != w.Title ||
			got[i].ChunkText != w.ChunkText || got[i].AllowedRoles != w.AllowedRoles {
			t.Fatalf("row %d = %+v, want %+v (original string and metadata must be preserved field by field)", i, got[i], w)
		}
	}
}

// TestCountDomainChunks (Task 14): the startup rebuild gate's row counter — one domain's
// material chunks only. Chat message vectors are out of ReindexDomain's scope, so they must
// not make a domain look populated (a false positive would skip the migration permanently).
func TestCountDomainChunks(t *testing.T) {
	s := openDomainStore(t, &stubEmbedder{dim: 384})
	insertDomainChunk(t, s, "feature", 1, "登录功能", "chunk-one", "[]", LocalEmbedderVersion)
	insertDomainChunk(t, s, "feature", 1, "登录功能", "chunk-two", "[]", LocalEmbedderVersion)
	insertDomainChunk(t, s, "api", 7, "创建用户", "POST /users", `["admin"]`, LocalEmbedderVersion)
	// chat rows belong to in-session memory, not the material index the gate reasons about
	insertDomainChunk(t, s, "chat", 99, "会话消息", "in-session memory", "[]", LocalEmbedderVersion)
	insertDomainChunk(t, s, "feature", 2, "已迁移", "already migrated", "[]", "rembed:target")

	if got := s.CountDomainChunks(LocalEmbedderVersion); got != 3 {
		t.Fatalf("CountDomainChunks(%q) = %d, want 3 (chat excluded)", LocalEmbedderVersion, got)
	}
	if got := s.CountDomainChunks("rembed:target"); got != 1 {
		t.Fatalf("CountDomainChunks(rembed:target) = %d, want 1", got)
	}
	if got := s.CountDomainChunks("rembed:absent"); got != 0 {
		t.Fatalf("CountDomainChunks(rembed:absent) = %d, want 0", got)
	}
}

// TestReindexDomainFailsOnPlainDB (rebuild layer 2): on an OpenPlain database the vector insert
// fails (no vec0 module in test binaries); the error must bubble up and the whole transaction
// roll back — the to domain gains zero rows (no half-written copy) and keeps what it already had.
func TestReindexDomainFailsOnPlainDB(t *testing.T) {
	s := openDomainStore(t, &stubEmbedder{dim: 384})
	insertDomainChunk(t, s, "feature", 1, "登录功能", "chunk-one", "[]", LocalEmbedderVersion)
	insertDomainChunk(t, s, "api", 7, "创建用户", "POST /users", `["admin"]`, LocalEmbedderVersion)
	insertDomainChunk(t, s, "feature", 2, "旧迁移", "already there", "[]", "rembed:target")

	err := s.ReindexDomain(LocalEmbedderVersion, "rembed:target")
	if err == nil {
		t.Fatal("ReindexDomain on an OpenPlain store must fail for lack of vec_chunks_vec")
	}
	if !strings.Contains(err.Error(), "vec_chunks_vec") {
		t.Fatalf("failure should point at the missing vec_chunks_vec virtual table, got %q", err.Error())
	}
	if n := countDomainRows(t, s, "rembed:target"); n != 1 {
		t.Fatalf("after the failure the to-domain must have zero new rows (only the 1 pre-seeded), got %d", n)
	}
}

// TestReindexDomainGuards: guard rails; no embedder injected (nothing to embed with) and from == to
// (a self-copy would duplicate every row) are both rejected before any work starts.
func TestReindexDomainGuards(t *testing.T) {
	sNil := openDomainStore(t, nil)
	if err := sNil.ReindexDomain(LocalEmbedderVersion, "rembed:x"); err == nil {
		t.Fatal("without an embedder, should fail instead of a nil pointer or silent skip")
	}
	s := openDomainStore(t, &stubEmbedder{dim: 384})
	if err := s.ReindexDomain("same-domain", "same-domain"); err == nil {
		t.Fatal("self-copy with from == to should fail")
	}
}

// failEmbedder fails every Embed call — exercises the copy loop's embed-error branch; it must
// bubble up before any row lands (and on a real database rolls the transaction back with it).
type failEmbedder struct{ stubEmbedder }

func (e *failEmbedder) Embed(string) ([]float32, error) { return nil, errors.New("embed down") }

func TestReindexDomainEmbedErrorBubbles(t *testing.T) {
	s := openDomainStore(t, &failEmbedder{stubEmbedder{dim: 384}})
	insertDomainChunk(t, s, "feature", 1, "登录功能", "chunk-one", "[]", LocalEmbedderVersion)
	err := s.ReindexDomain(LocalEmbedderVersion, "rembed:x")
	if err == nil || !strings.Contains(err.Error(), "embed down") {
		t.Fatalf("Embed error should bubble up, got %v", err)
	}
	if n := countDomainRows(t, s, "rembed:x"); n != 0 {
		t.Fatalf("after an Embed failure the to domain should have zero rows, got %d", n)
	}
}
