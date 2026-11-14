// knowledge_test.go: store-layer tests for the immutable knowledge archive (knowledge-archive spec §4.1) —
// idempotent save on the (source_type, source_id, checksum) triple, the feature timeline ordering
// (created_at DESC with id DESC tiebreak), and per-source aggregation.
package store

import (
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
