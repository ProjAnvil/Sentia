// knowledge_test.go: store-layer tests for the immutable knowledge archive (knowledge-archive spec §4.1) —
// idempotent save on the (source_type, source_id, checksum) triple, the feature timeline ordering
// (created_at DESC with id DESC tiebreak), and per-source aggregation.
package store

import (
	"errors"
	"testing"
	"time"

	"sentia/internal/model"
)

// openKnowledgeStore builds a temp DB via OpenPlain: the vec0 module is unavailable in test
// binaries, and these CRUD tests never touch the vector index.
func openKnowledgeStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/knowledge.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// krCount returns the total number of knowledge_records rows.
func krCount(t *testing.T, s *Store) int64 {
	t.Helper()
	var n int64
	if err := s.db.Model(&model.KnowledgeRecord{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSaveKnowledgeRecordIdempotent(t *testing.T) {
	s := openKnowledgeStore(t)

	// First save of a new (source_type, source_id, checksum) triple creates a row.
	created, err := s.SaveKnowledgeRecord(&model.KnowledgeRecord{
		SourceType: "frozen_spec", SourceID: 0, FeatureID: 7,
		Title: "feature spec freeze v1", Content: "body-1",
		Checksum: "c1", EmbedderVer: LocalEmbedderVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("first save of a new triple: want created=true")
	}
	if n := krCount(t, s); n != 1 {
		t.Fatalf("row count after first save: want 1, got %d", n)
	}

	// Re-archiving the identical triple (same content, same checksum) is skipped.
	created, err = s.SaveKnowledgeRecord(&model.KnowledgeRecord{
		SourceType: "frozen_spec", SourceID: 0, FeatureID: 7,
		Title: "feature spec freeze v1", Content: "body-1",
		Checksum: "c1", EmbedderVer: LocalEmbedderVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("re-save of identical triple: want created=false")
	}
	if n := krCount(t, s); n != 1 {
		t.Fatalf("row count after re-save: want 1, got %d", n)
	}

	// Same source identity but changed content (new checksum): a new archive row.
	created, err = s.SaveKnowledgeRecord(&model.KnowledgeRecord{
		SourceType: "frozen_spec", SourceID: 0, FeatureID: 7,
		Title: "feature spec freeze v2", Content: "body-2",
		Checksum: "c2", EmbedderVer: LocalEmbedderVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("changed content (new checksum): want created=true")
	}
	if n := krCount(t, s); n != 2 {
		t.Fatalf("row count after changed content: want 2, got %d", n)
	}
}

func TestListKnowledgeRecordsOrdering(t *testing.T) {
	s := openKnowledgeStore(t)
	base := time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)

	// Seed so id order does not correlate with time order, and the two newest rows share
	// created_at to exercise the id DESC tiebreak behind created_at DESC.
	rows := []model.KnowledgeRecord{
		{SourceType: "frozen_spec", SourceID: 1, FeatureID: 5, Title: "mid", Content: "m", Checksum: "m", CreatedAt: base.Add(1 * time.Hour)},
		{SourceType: "frozen_spec", SourceID: 2, FeatureID: 5, Title: "new-a", Content: "na", Checksum: "na", CreatedAt: base.Add(2 * time.Hour)},
		{SourceType: "release_pkg", SourceID: 9, FeatureID: 5, Title: "new-b", Content: "nb", Checksum: "nb", CreatedAt: base.Add(2 * time.Hour)},
		{SourceType: "frozen_spec", SourceID: 3, FeatureID: 5, Title: "old", Content: "o", Checksum: "o", CreatedAt: base},
	}
	for i := range rows {
		created, err := s.SaveKnowledgeRecord(&rows[i])
		if err != nil || !created {
			t.Fatalf("seed row %q: created=%v err=%v", rows[i].Title, created, err)
		}
	}
	// A different feature's newest row must not leak into feature 5's timeline.
	if created, err := s.SaveKnowledgeRecord(&model.KnowledgeRecord{
		SourceType: "frozen_spec", SourceID: 1, FeatureID: 6,
		Title: "other-feature", Content: "x", Checksum: "x", CreatedAt: base.Add(3 * time.Hour),
	}); err != nil || !created {
		t.Fatalf("other-feature row: created=%v err=%v", created, err)
	}

	got, err := s.ListKnowledgeRecords(5)
	if err != nil {
		t.Fatal(err)
	}
	wantTitles := []string{"new-b", "new-a", "mid", "old"} // created_at DESC, id DESC within the shared timestamp
	if len(got) != len(wantTitles) {
		t.Fatalf("feature 5 rows: want %d, got %d", len(wantTitles), len(got))
	}
	for i, r := range got {
		if r.Title != wantTitles[i] {
			t.Fatalf("row %d: want title %q, got %q", i, wantTitles[i], r.Title)
		}
	}
}

func TestListBySource(t *testing.T) {
	s := openKnowledgeStore(t)
	base := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)

	rows := []model.KnowledgeRecord{
		{SourceType: "frozen_spec", SourceID: 1, FeatureID: 3, Title: "sr1-v1", Content: "a", Checksum: "a", CreatedAt: base},
		{SourceType: "frozen_spec", SourceID: 1, FeatureID: 3, Title: "sr1-v2", Content: "b", Checksum: "b", CreatedAt: base.Add(1 * time.Hour)},
		{SourceType: "frozen_spec", SourceID: 2, FeatureID: 3, Title: "sr2-v1", Content: "c", Checksum: "c", CreatedAt: base},
		{SourceType: "release_pkg", SourceID: 9, FeatureID: 3, Title: "rel9", Content: "d", Checksum: "d", CreatedAt: base},
	}
	for i := range rows {
		created, err := s.SaveKnowledgeRecord(&rows[i])
		if err != nil || !created {
			t.Fatalf("seed row %q: created=%v err=%v", rows[i].Title, created, err)
		}
	}

	tests := []struct {
		name       string
		sourceType string
		sourceID   int64
		wantTitles []string
	}{
		{"two rows for sr=1", "frozen_spec", 1, []string{"sr1-v2", "sr1-v1"}},
		{"one row for sr=2", "frozen_spec", 2, []string{"sr2-v1"}},
		{"one row for release r=9", "release_pkg", 9, []string{"rel9"}},
		{"unknown source is empty", "frozen_spec", 7, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ListKnowledgeRecordsBySource(tt.sourceType, tt.sourceID)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.wantTitles) {
				t.Fatalf("rows for %s/%d: want %d, got %d", tt.sourceType, tt.sourceID, len(tt.wantTitles), len(got))
			}
			for i, r := range got {
				if r.Title != tt.wantTitles[i] {
					t.Fatalf("row %d: want title %q, got %q", i, tt.wantTitles[i], r.Title)
				}
			}
		})
	}
}

// errEmbedder simulates an embedder whose backend is down: every Embed call fails, so the G4
// no-backfill-on-failure contract can be exercised under OpenPlain without the vec0 module.
type errEmbedder struct{}

func (errEmbedder) Dim() int                        { return 8 }
func (errEmbedder) Embed(string) ([]float32, error) { return nil, errors.New("embedder unavailable") }

// seedSpecRow inserts one raw specs row; srID nil seeds the legacy NULL shard.
func seedSpecRow(t *testing.T, s *Store, featureID int64, srID *int64, content string, version int, frozen bool) {
	t.Helper()
	f := 0
	if frozen {
		f = 1
	}
	if err := s.db.Exec(`INSERT INTO specs(feature_id, system_requirement_id, content, version, frozen, created_at)
		VALUES(?,?,?,?,?,?)`, featureID, srID, content, version, f, Now()).Error; err != nil {
		t.Fatal(err)
	}
}

func TestLatestFrozenSpecShards(t *testing.T) {
	s := openKnowledgeStore(t)
	sr1 := int64(1)
	// Feature 9, two shards: sr=1 has v1 and v2 both frozen; the NULL group has v3 frozen
	// and v2 unfrozen. Expected per shard: the highest frozen version only.
	seedSpecRow(t, s, 9, &sr1, "sr1-v1", 1, true)
	seedSpecRow(t, s, 9, &sr1, "sr1-v2", 2, true)
	seedSpecRow(t, s, 9, nil, "null-v2", 2, false)
	seedSpecRow(t, s, 9, nil, "null-v3", 3, true)
	// Another feature's frozen shard must not leak into feature 9's result.
	seedSpecRow(t, s, 10, &sr1, "other-feature", 5, true)

	got, err := s.LatestFrozenSpecShards(9)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("rows: want 2 (one per shard), got %d: %+v", len(got), got)
	}
	byShard := map[int64]FrozenSpecRow{}
	for _, r := range got {
		key := int64(0)
		if r.SystemRequirementID != nil {
			key = *r.SystemRequirementID
		}
		byShard[key] = r
	}
	sr1Row, ok := byShard[1]
	if !ok || sr1Row.Version != 2 || sr1Row.Content != "sr1-v2" || sr1Row.ID == 0 {
		t.Fatalf("shard sr=1: want (sr1-v2, v2, id>0), got %+v", sr1Row)
	}
	nullRow, ok := byShard[0]
	if !ok || nullRow.Version != 3 || nullRow.Content != "null-v3" || nullRow.SystemRequirementID != nil {
		t.Fatalf("NULL shard: want (null-v3, v3, nil sr), got %+v", nullRow)
	}
}

func TestIndexKnowledgeRecordNoBackfillOnFailure(t *testing.T) {
	s := openKnowledgeStore(t)
	rec := &model.KnowledgeRecord{
		SourceType: "frozen_spec", SourceID: 1, FeatureID: 4,
		Title: "spec freeze v1", Content: "body", Checksum: "c1", EmbedderVer: LocalEmbedderVersion,
	}
	if created, err := s.SaveKnowledgeRecord(rec); err != nil || !created {
		t.Fatalf("save: created=%v err=%v", created, err)
	}

	// Embedder backend down: the index write must surface the error ...
	s.SetEmbedder(errEmbedder{})
	if err := s.IndexKnowledgeRecord(rec); err == nil {
		t.Fatal("IndexKnowledgeRecord with failing embedder: want error, got nil")
	}
	// ... and indexed_at must stay NULL (G4 core: no backfill on failure, the sweep retries later).
	var row model.KnowledgeRecord
	if err := s.db.First(&row, rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.IndexedAt != nil {
		t.Fatalf("indexed_at must stay NULL after a failed index, got %v", row.IndexedAt)
	}

	// No embedder injected at all (OpenPlain + nil): silent skip returning nil, still no backfill.
	s.SetEmbedder(nil)
	if err := s.IndexKnowledgeRecord(&row); err != nil {
		t.Fatalf("Emb==nil: want nil error, got %v", err)
	}
	if err := s.db.First(&row, rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.IndexedAt != nil {
		t.Fatalf("indexed_at must stay NULL without an embedder, got %v", row.IndexedAt)
	}
}

// okEmbedder is the healthy counterpart of errEmbedder: a zero vector per call. Combined with the
// plain-table vec_chunks_vec stand-in below it lets the *success* half of the index write path
// (indexed_at backfill, sweep counting) run under OpenPlain — vec0's MATCH search stays e2e-only.
type okEmbedder struct{}

func (okEmbedder) Dim() int                        { return EmbedDim }
func (okEmbedder) Embed(string) ([]float32, error) { return make([]float32, EmbedDim), nil }

// fakeVecTable pre-creates vec_chunks_vec as a plain stand-in table: IndexEntity only issues
// rowid-keyed INSERT/DELETE against it, both satisfiable by a regular table, so the success path
// becomes testable without the vec0 module (which test binaries cannot load).
func fakeVecTable(t *testing.T, s *Store) {
	t.Helper()
	if err := s.db.Exec(`CREATE TABLE vec_chunks_vec (rowid INTEGER PRIMARY KEY, embedding BLOB)`).Error; err != nil {
		t.Fatal(err)
	}
}

// TestIndexKnowledgeRecordSuccessBackfills covers the success half of G4: a working index write
// must backfill indexed_at (the sweep predicate) and land the chunk under entity_type "archive".
func TestIndexKnowledgeRecordSuccessBackfills(t *testing.T) {
	s := openKnowledgeStore(t)
	fakeVecTable(t, s)
	s.SetEmbedder(okEmbedder{})
	rec := &model.KnowledgeRecord{
		SourceType: "release_pkg", SourceID: 5, FeatureID: 4,
		Title: "release v9", Content: "note", Checksum: "ok1", EmbedderVer: LocalEmbedderVersion,
	}
	if created, err := s.SaveKnowledgeRecord(rec); err != nil || !created {
		t.Fatalf("save: created=%v err=%v", created, err)
	}
	if err := s.IndexKnowledgeRecord(rec); err != nil {
		t.Fatal(err)
	}
	if rec.IndexedAt == nil {
		t.Fatal("in-memory record: IndexedAt not set after success")
	}
	var row model.KnowledgeRecord
	if err := s.db.First(&row, rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.IndexedAt == nil {
		t.Fatal("indexed_at not backfilled after a successful index write")
	}
	var chunks int64
	if err := s.db.Table("vec_chunks").
		Where("entity_type = ? AND entity_id = ?", "archive", rec.ID).Count(&chunks).Error; err != nil {
		t.Fatal(err)
	}
	if chunks == 0 {
		t.Fatal("no archive chunk written to vec_chunks")
	}
}

// TestSweepPendingIndexRecordsCountsIndexed covers the sweep's success branch (n counts only rows
// actually indexed) and that already-indexed rows are left alone.
func TestSweepPendingIndexRecordsCountsIndexed(t *testing.T) {
	s := openKnowledgeStore(t)
	fakeVecTable(t, s)
	s.SetEmbedder(okEmbedder{})
	done := &model.KnowledgeRecord{
		SourceType: "frozen_spec", SourceID: 1, FeatureID: 4,
		Title: "t1", Content: "c1", Checksum: "s1", EmbedderVer: LocalEmbedderVersion,
	}
	if _, err := s.SaveKnowledgeRecord(done); err != nil {
		t.Fatal(err)
	}
	if err := s.IndexKnowledgeRecord(done); err != nil {
		t.Fatal(err)
	}
	for i, cs := range []string{"s2", "s3"} {
		if _, err := s.SaveKnowledgeRecord(&model.KnowledgeRecord{
			SourceType: "frozen_spec", SourceID: int64(i + 2), FeatureID: 4,
			Title: "t", Content: "c", Checksum: cs, EmbedderVer: LocalEmbedderVersion,
		}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.SweepPendingIndexRecords()
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("sweep: want n=2 indexed this pass, got %d", n)
	}
	var pending int64
	if err := s.db.Model(&model.KnowledgeRecord{}).Where("indexed_at IS NULL").Count(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("pending rows after sweep: want 0, got %d", pending)
	}
}

func TestSweepPendingIndexRecords(t *testing.T) {
	s := openKnowledgeStore(t)
	// Two pending rows (indexed_at NULL). The success path (n=2, indexed_at set) cannot run under
	// OpenPlain — the vec_chunks_vec insert fails and rolls back — and is left to e2e/manual checks.
	for i, cs := range []string{"c1", "c2"} {
		created, err := s.SaveKnowledgeRecord(&model.KnowledgeRecord{
			SourceType: "frozen_spec", SourceID: int64(i + 1), FeatureID: 4,
			Title: "spec freeze", Content: "body", Checksum: cs, EmbedderVer: LocalEmbedderVersion,
		})
		if err != nil || !created {
			t.Fatalf("seed %q: created=%v err=%v", cs, created, err)
		}
	}

	// Every index attempt fails (embedder down): n=0, no error, and both rows stay pending.
	s.SetEmbedder(errEmbedder{})
	n, err := s.SweepPendingIndexRecords()
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("sweep with failing embedder: want n=0, got %d", n)
	}
	var pending int64
	if err := s.db.Model(&model.KnowledgeRecord{}).Where("indexed_at IS NULL").Count(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if pending != 2 {
		t.Fatalf("pending rows after failed sweep: want 2, got %d", pending)
	}
}
