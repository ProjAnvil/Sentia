// demo_archive_test.go: Seed's knowledge-archive prerequisite for e2e / dev instances. The demo
// workflow stops at the B1 gate, so the engine archive trigger points (B4 freeze / B8 publish)
// never fire — Seed must fabricate the "frozen + released" deliverable history with direct store
// primitives. The store is opened via OpenPlain (no vec0 virtual tables): IndexKnowledgeRecord is
// a silent no-op there, so these tests assert knowledge_records rows and fields only; the pending
// row keeps indexed_at NULL, and the two indexed-path rows are not strictly asserted (the
// production vec0 binary backfills them, leaving exactly one NULL row overall).
package demo

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
	"sentia/internal/workflow"
)

// seedDemo opens a plain (no vec0) store and runs the full demo seed, mirroring the production
// demo command wiring: vault, base seed, knot tables, dynamic-LLM engine (unavailable → rule-based).
func seedDemo(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	vault, err := secrets.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenPlain(filepath.Join(dir, "sentia.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	st.SetVault(vault)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	if _, err := knotapi.New(st.DB()); err != nil {
		t.Fatal(err)
	}
	if err := Seed(st, workflow.New(st, llm.NewDynamic(st)), vault, dir); err != nil {
		t.Fatal(err)
	}
	return st
}

// demoFeature returns the demo main feature (the one the workflow seed drives to B1).
func demoFeature(t *testing.T, st *store.Store) *model.Feature {
	t.Helper()
	feats, err := st.ListFeatures(0)
	if err != nil {
		t.Fatal(err)
	}
	for i := range feats {
		if feats[i].Title == "对公账户余额查询" {
			return &feats[i]
		}
	}
	t.Fatal("demo main feature not found")
	return nil
}

// TestSeedArchivePrerequisite verifies the deliverable archive Seed fabricates behind the B1-gated
// workflow: frozen spec rows (legacy NULL group + one system-requirement shard), at least one
// release, and knowledge records — frozen_spec x2 + release_pkg x1 — with engine-format titles,
// caller-computed checksums, and one direct-insert row left pending (indexed_at NULL) for the e2e
// compensation sweep.
func TestSeedArchivePrerequisite(t *testing.T) {
	st := seedDemo(t)
	f := demoFeature(t, st)

	// Frozen specs: the legacy NULL group plus one system-requirement shard.
	shards, err := st.LatestFrozenSpecShards(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(shards) != 2 {
		t.Fatalf("frozen shards: want NULL group + 1 shard, got %d (%+v)", len(shards), shards)
	}
	nullVer, shardVer, hasShard := 0, 0, false
	for _, sh := range shards {
		if sh.Content == "" || sh.Version < 1 {
			t.Fatalf("frozen shard must carry content and a positive version: %+v", sh)
		}
		if sh.SystemRequirementID == nil {
			nullVer = sh.Version
		} else {
			shardVer = sh.Version
			hasShard = true
		}
	}
	if nullVer == 0 || !hasShard {
		t.Fatalf("want both a NULL-group and a shard frozen row: %+v", shards)
	}
	srs, err := st.ListSystemRequirements(f.ID)
	if err != nil || len(srs) != 1 {
		t.Fatalf("demo feature should own exactly one system requirement, got %d (%v)", len(srs), err)
	}
	rels, err := st.ListReleases(f.ID, 0)
	if err != nil || len(rels) < 1 {
		t.Fatalf("demo feature should have >=1 release, got %d (%v)", len(rels), err)
	}

	// Knowledge archive: frozen_spec x2 + release_pkg x1 with engine-format titles and checksums.
	recs, err := st.ListKnowledgeRecords(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("knowledge records: want 3 (frozen_spec x2 + release_pkg), got %d (%+v)", len(recs), recs)
	}
	var shardRec, nullRec, relRec *model.KnowledgeRecord
	for i := range recs {
		r := &recs[i]
		if r.EmbedderVer != store.LocalEmbedderVersion {
			t.Fatalf("EmbedderVer: want %s, got %q", store.LocalEmbedderVersion, r.EmbedderVer)
		}
		if r.Content == "" {
			t.Fatalf("archived content must not be empty: %+v", r)
		}
		sum := sha256.Sum256([]byte(r.Content))
		if r.Checksum != hex.EncodeToString(sum[:]) {
			t.Fatalf("checksum must be hex(sha256(content)): %+v", r)
		}
		switch {
		case r.SourceType == "frozen_spec" && r.SourceID == 0:
			nullRec = r
		case r.SourceType == "frozen_spec":
			shardRec = r
			if r.SourceID != srs[0].ID {
				t.Fatalf("frozen_spec SourceID: want system requirement %d, got %d", srs[0].ID, r.SourceID)
			}
		case r.SourceType == "release_pkg":
			relRec = r
			if r.SourceID != rels[0].ID {
				t.Fatalf("release_pkg SourceID: want release %d, got %d", rels[0].ID, r.SourceID)
			}
		default:
			t.Fatalf("unexpected knowledge record: %+v", r)
		}
	}
	if shardRec == nil || nullRec == nil || relRec == nil {
		t.Fatalf("want one shard frozen_spec, one NULL-group frozen_spec and one release_pkg: %+v", recs)
	}
	if want := fmt.Sprintf("[%s] spec 冻结 v%d", f.Title, shardVer); shardRec.Title != want {
		t.Fatalf("frozen_spec title: want %q, got %q", want, shardRec.Title)
	}
	if want := fmt.Sprintf("[%s] spec 冻结 v%d", f.Title, nullVer); nullRec.Title != want {
		t.Fatalf("pending frozen_spec title: want %q, got %q", want, nullRec.Title)
	}
	if want := fmt.Sprintf("[%s] 发布 %s", f.Title, rels[0].Version); relRec.Title != want {
		t.Fatalf("release_pkg title: want %q, got %q", want, relRec.Title)
	}
	if !strings.Contains(relRec.Content, rels[0].ReleaseNote) {
		t.Fatalf("release_pkg content should embed the release note: %q", relRec.Content)
	}

	// Pending state for the e2e sweep: the direct-insert row keeps indexed_at NULL. Under OpenPlain
	// IndexKnowledgeRecord cannot backfill (no vec0), so the indexed-path rows' state is not
	// asserted here — the production vec0 binary backfills them, leaving exactly one NULL row.
	if nullRec.IndexedAt != nil {
		t.Fatalf("direct-insert pending record must keep indexed_at NULL: %+v", nullRec)
	}
}

// failEmbedder simulates a broken embedder backend for the seed tolerance test (every Embed fails).
type failEmbedder struct{}

func (failEmbedder) Dim() int                        { return 8 }
func (failEmbedder) Embed(string) ([]float32, error) { return nil, errors.New("embedder unavailable") }

// TestSaveAndIndexKnowledgeTolerance pins the seed helper's two tolerance branches (mirroring the
// engine's saveAndIndexKnowledge): an index-write failure is warn-only (the row stays, indexed_at
// stays NULL for the compensation sweep), and re-seeding a deduped triple is a silent no-op.
func TestSaveAndIndexKnowledgeTolerance(t *testing.T) {
	dir := t.TempDir()
	st, err := store.OpenPlain(filepath.Join(dir, "sentia.db"), failEmbedder{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	rec := &model.KnowledgeRecord{
		SourceType: "frozen_spec", SourceID: 1, FeatureID: 4,
		Title: "t", Content: "c", Checksum: "dedupe-1", EmbedderVer: store.LocalEmbedderVersion,
	}
	if err := saveAndIndexKnowledge(st, rec); err != nil {
		t.Fatalf("index failure must be warn-only, got %v", err)
	}
	var row model.KnowledgeRecord
	if err := st.DB().First(&row, rec.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.IndexedAt != nil {
		t.Fatalf("indexed_at must stay NULL after a failed index write: %+v", row)
	}
	// Same (source_type, source_id, checksum) triple: dedupe hit, no second row, no error.
	if err := saveAndIndexKnowledge(st, rec); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := st.DB().Model(&model.KnowledgeRecord{}).Where("checksum = ?", "dedupe-1").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("deduped re-seed must not add a row, got %d", n)
	}
}
