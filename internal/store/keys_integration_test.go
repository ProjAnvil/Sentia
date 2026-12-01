// keys_integration_test.go: store-layer tests of the human-key rollout (human-key spec) —
// the GORM create hook issues keys through the real store create methods (no handler/store
// changes), caller-supplied keys are preserved, and backfillKeys re-keys legacy rows
// id-ascending through the same allocator, idempotently, with the partial unique index
// rejecting duplicate issued keys while ” rows stay legal until backfilled.
package store

import (
	"fmt"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/keys"
	"sentia/internal/model"
)

// openKeyedStore builds a temp DB in the openMaterialStore shape plus the keys hook
// (keys.Register — what store.Open/OpenPlain do) and workflow_runs for the WR entity.
func openKeyedStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/keyed.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.Register(db); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Sprint{}, &model.Feature{},
		&model.Repo{}, &model.RepoFile{}, &model.RepoGroup{}, &model.Database{},
		&model.Requirement{}, &model.RequirementRepo{},
		&model.FeatureRepo{}, &model.SystemRequirement{},
		&model.Release{}, &model.TestCase{}, &model.AgentPipeline{}, &model.AgentPipelineTask{},
		&model.Defect{}, &model.DefectEvent{}, &model.WorkflowRun{}, &model.KBChange{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// TestKeysIssuedOnCreateAllEntities: one create per registered entity, through the store's
// own create methods (the handler code path) — every key is non-empty, prefix-correct, and
// the sequence advances on the second create. CreatePipeline also covers the
// hook-inside-a-transaction shape.
func TestKeysIssuedOnCreateAllEntities(t *testing.T) {
	s := openKeyedStore(t)
	p := &model.Project{Name: "p"}
	if err := s.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "f"}
	if err := s.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "order-svc"}
	if err := s.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	d := &model.Database{RepoID: r.ID, Name: "db"}
	if err := s.CreateDatabase(d, ""); err != nil {
		t.Fatal(err)
	}
	q := &model.Requirement{FeatureID: f.ID, Title: "q"}
	if err := s.DB().Create(q).Error; err != nil {
		t.Fatal(err)
	}
	sr := &model.SystemRequirement{FeatureID: f.ID, RepoID: r.ID, Title: "sr"}
	if err := s.CreateSystemRequirement(sr); err != nil {
		t.Fatal(err)
	}
	tc := &model.TestCase{FeatureID: f.ID, Title: "tc"}
	if err := s.CreateTestCase(tc); err != nil {
		t.Fatal(err)
	}
	sp := &model.Sprint{ProjectID: p.ID, Name: "S1"}
	if err := s.CreateSprint(sp); err != nil {
		t.Fatal(err)
	}
	rl := &model.Release{FeatureID: f.ID, Version: "v1"}
	if err := s.CreateRelease(rl); err != nil {
		t.Fatal(err)
	}
	wr := &model.WorkflowRun{FeatureID: f.ID, Status: "running", CurrentNode: "B1"}
	if err := s.DB().Create(wr).Error; err != nil {
		t.Fatal(err)
	}
	df := &model.Defect{Title: "df", Severity: "major", FeatureID: f.ID}
	if err := s.CreateDefect(df); err != nil {
		t.Fatal(err)
	}
	pl := &model.AgentPipeline{FeatureID: f.ID, RepoID: r.ID, BranchName: "sentia/f-1", Status: "queued"}
	if err := s.CreatePipeline(pl); err != nil {
		t.Fatal(err)
	}

	for _, x := range []struct {
		name, got, want string
	}{{"project", p.Key, "P0001"}, {"feature", f.Key, "F0001"}, {"repo", r.Key, "RP0001"},
		{"database", d.Key, "DB0001"}, {"requirement", q.Key, "BR0001"},
		{"system-requirement", sr.Key, "SR0001"}, {"test-case", tc.Key, "TC0001"},
		{"sprint", sp.Key, "SP0001"}, {"release", rl.Key, "RL0001"},
		{"workflow-run", wr.Key, "WR0001"}, {"defect", df.Key, "DF0001"},
		{"pipeline", pl.Key, "PL0001"}} {
		if x.got != x.want {
			t.Fatalf("%s key = %q, want %q", x.name, x.got, x.want)
		}
	}

	// Second round: same-prefix sequences advance independently (global per-prefix counters).
	f2 := &model.Feature{ProjectID: p.ID, Title: "f2"}
	if err := s.CreateFeature(f2); err != nil {
		t.Fatal(err)
	}
	if f2.Key != "F0002" {
		t.Fatalf("second feature key = %q, want F0002", f2.Key)
	}
	p2 := &model.Project{Name: "p2"}
	if err := s.CreateProject(p2); err != nil {
		t.Fatal(err)
	}
	if p2.Key != "P0002" {
		t.Fatalf("second project key = %q, want P0002", p2.Key)
	}
}

// TestKeysStorePreservesSuppliedKey: a row created with a caller-set Key keeps it, and the
// allocator continues from its own counter (a supplied key neither advances nor blocks it).
func TestKeysStorePreservesSuppliedKey(t *testing.T) {
	s := openKeyedStore(t)
	manual := &model.Feature{Title: "manual", Key: "F9001"}
	if err := s.CreateFeature(manual); err != nil {
		t.Fatal(err)
	}
	if manual.Key != "F9001" {
		t.Fatalf("supplied key overwritten: %q", manual.Key)
	}
	auto := &model.Feature{Title: "auto"}
	if err := s.CreateFeature(auto); err != nil {
		t.Fatal(err)
	}
	if auto.Key != "F0001" {
		t.Fatalf("auto key = %q, want F0001", auto.Key)
	}
}

// TestKeysBackfillIdempotent: legacy rows (key=” — the state every pre-rollout row migrates
// into) are keyed id-ascending through the same allocator; a re-run changes nothing (keys
// stable, counter unmoved); new creates continue the sequence.
func TestKeysBackfillIdempotent(t *testing.T) {
	s := openKeyedStore(t)
	// Three legacy feature rows, inserted raw so the hook cannot key them (the pre-upgrade
	// database state); the column default leaves key=''. updated_at carries a fixed UTC text
	// so the no-auto-touch assertion below is exact.
	for _, title := range []string{"legacy-1", "legacy-2", "legacy-3"} {
		if err := s.DB().Exec(`INSERT INTO app_flow_features (project_id, title, state, created_at, updated_at)
		  VALUES(0, ?, 'draft', '2026-01-01T00:00:00Z', '2026-01-01T01:02:03Z')`, title).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.backfillKeys(); err != nil {
		t.Fatal(err)
	}
	var rows []model.Feature
	if err := s.DB().Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	for i, r := range rows {
		want := fmt.Sprintf("F%04d", i+1)
		if r.Key != want {
			t.Fatalf("row id=%d key = %q, want %q (id ASC)", r.ID, r.Key, want)
		}
		// Regression pin: re-keying must not auto-touch updated_at (GORM Update would stamp the
		// driver-local clock and trip the features UTC re-stamp migration; UpdateColumn avoids it).
		if got := rawFeatureUpdatedAt(t, s, r.ID); got != "2026-01-01T01:02:03Z" {
			t.Fatalf("row id=%d updated_at = %q, want untouched", r.ID, got)
		}
	}

	// Idempotency: a second run leaves keys and the counter alone.
	if err := s.backfillKeys(); err != nil {
		t.Fatal(err)
	}
	var rows2 []model.Feature
	if err := s.DB().Order("id ASC").Find(&rows2).Error; err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		if rows2[i].Key != rows[i].Key {
			t.Fatalf("re-run re-keyed row id=%d: %q -> %q", rows[i].ID, rows[i].Key, rows2[i].Key)
		}
	}
	f := &model.Feature{Title: "post-backfill"}
	if err := s.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	if f.Key != "F0004" {
		t.Fatalf("post-backfill create key = %q, want F0004", f.Key)
	}
}

// TestKeysBackfillUniqueIndexAndEmptyRows: after backfill the per-table partial unique
// index rejects a duplicate issued key, while a raw ” row (a create path that bypassed
// GORM) stays legal and gets keyed by the next backfill run.
func TestKeysBackfillUniqueIndexAndEmptyRows(t *testing.T) {
	s := openKeyedStore(t)
	if err := s.DB().Exec(`INSERT INTO app_flow_features (project_id, title, state, created_at, updated_at)
	  VALUES(0, 'legacy', 'draft', ?, ?)`, Now(), Now()).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.backfillKeys(); err != nil {
		t.Fatal(err)
	}

	// Duplicate of the issued F0001 must fail; an empty key must pass (partial index).
	if err := s.DB().Exec(`INSERT INTO app_flow_features (project_id, title, state, "key", created_at, updated_at)
	  VALUES(0, 'dupe', 'draft', 'F0001', ?, ?)`, Now(), Now()).Error; err == nil {
		t.Fatal("duplicate issued key accepted by partial unique index")
	}
	if err := s.DB().Exec(`INSERT INTO app_flow_features (project_id, title, state, created_at, updated_at)
	  VALUES(0, 'empty', 'draft', ?, ?)`, Now(), Now()).Error; err != nil {
		t.Fatalf("empty-key insert rejected: %v", err)
	}

	// The next backfill run keys the '' row; everything stays unique.
	if err := s.backfillKeys(); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := s.DB().Model(&model.Feature{}).Where(`"key" = ''`).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("empty keys remain after backfill: %d", n)
	}
	if err := s.DB().Raw(`SELECT COUNT(DISTINCT "key") FROM app_flow_features`).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	var total int64
	if err := s.DB().Model(&model.Feature{}).Count(&total).Error; err != nil {
		t.Fatal(err)
	}
	if n != total {
		t.Fatalf("distinct keys %d != rows %d", n, total)
	}
}
