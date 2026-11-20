// spec_shards_test.go: store-layer tests for the spec/plan shard read-write family (material association spec §9.4 a/b/g)
// — version incrementing within a system requirement, per-shard finalize, shard-dimension queries,
// LatestSpec/LatestPlan/GetSpecVersion shard positioning. Specs and plans hang on system-requirement
// shards only; there is no feature-level whole-document scope. Doc states follow the 2026-11-20
// ruling: every save lands as a NEW reviewing version; only FinalizeSpec/FinalizePlan (human actions)
// flip a version to final.
package store

import (
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// ensureSpecPlanTables builds the raw specs/plans tables (with the P1 shard columns, isomorphic to store.go
// rawTables; the test DB skips migrateBase and is built by hand).
func ensureSpecPlanTables(t *testing.T, s *Store) {
	t.Helper()
	db := s.DB()
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS app_flow_specs (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  status TEXT NOT NULL DEFAULT 'reviewing',
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS app_flow_plans (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  status TEXT NOT NULL DEFAULT 'reviewing',
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
}

// TestMigrateAddsShardColumnToLegacyDB spec §9.4 a: a legacy DB (specs/plans without the
// system_requirement_id column) gets the column added automatically via OpenPlain→migrateBase ALTER; legacy rows
// fall into the legacy NULL group with unchanged behavior (version continues the within-feature count).
func TestMigrateAddsShardColumnToLegacyDB(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	// First build the DB with the old schema (simulating a legacy DB from before the P1 upgrade).
	dbOld, err := gorm.Open(gormlite.Open(path), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := dbOld.Exec(`CREATE TABLE app_flow_specs (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  status TEXT NOT NULL DEFAULT 'reviewing',
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := dbOld.Exec(`INSERT INTO app_flow_specs(feature_id, content, version, status, created_at) VALUES(7,'legacy spec',3,'final',?)`, Now()).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := dbOld.DB()
	sqlDB.Close()

	// Upgrade path: OpenPlain adds the column, old rows preserved.
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("upgrade migration failed: %v", err)
	}
	defer s.Close()
	if !s.DB().Migrator().HasColumn("app_flow_specs", "system_requirement_id") {
		t.Fatal("post-migration specs must carry the system_requirement_id column")
	}
	list, err := s.ListSpecs(7, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("legacy rows must survive, got %d rows (%v)", len(list), err)
	}
	if list[0].SystemRequirementID != 0 || list[0].Version != 3 || list[0].Content != "legacy spec" || list[0].Status != "final" {
		t.Fatalf("legacy row must keep the NULL shard group and unchanged fields: %+v", list[0])
	}
	// Whole-document writes are rejected: specs hang on system-requirement shards only.
	if _, err := s.SaveSpec(7, 0, "new legacy"); err == nil {
		t.Fatal("SaveSpec(0) must be rejected (specs hang on system-requirement shards)")
	}
	// Second open is idempotent (no repeated ALTER, no error).
	s2, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("repeated migration must be idempotent: %v", err)
	}
	defer s2.Close()
}

// shardFixture creates one feature + two system requirement shards (one each for r1/r2), returning usable handles.
func shardFixture(t *testing.T, s *Store) (f *model.Feature, sr1, sr2 *model.SystemRequirement) {
	t.Helper()
	p := matProject(t, s, "proj")
	r1, r2 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "pay-svc")
	f = matFeature(t, s, p, "checkout tuning", 0)
	q1 := matRequirement(t, s, f, "orders")
	matAttach(t, s, q1, r1.ID, r2.ID)
	if _, err := s.GenerateDefaultSystemRequirements(f.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	srs, err := s.ListSystemRequirements(f.ID)
	if err != nil || len(srs) != 2 {
		t.Fatalf("fixture: default split must produce 2 shards, got %d (%v)", len(srs), err)
	}
	return f, &srs[0], &srs[1]
}

// TestSpecShardVersionIncrementWithinSystemRequirement spec §9.4 a: version incrementing
// is within-system-requirement — the two shards each start at v1; ListSpecs filters by shard
// and lists everything (with repo projection). Every save lands as a reviewing version.
func TestSpecShardVersionIncrementWithinSystemRequirement(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	if v, err := s.SaveSpec(f.ID, sr1.ID, "sr1-v1"); err != nil || v != 1 {
		t.Fatalf("sr1 first save must be v1, got %d (%v)", v, err)
	}
	if v, err := s.SaveSpec(f.ID, sr1.ID, "sr1-v2"); err != nil || v != 2 {
		t.Fatalf("sr1 second save must be v2, got %d (%v)", v, err)
	}
	if v, err := s.SaveSpec(f.ID, sr2.ID, "sr2-v1"); err != nil || v != 1 {
		t.Fatalf("sr2 must restart at v1 (per-shard increment), got %d (%v)", v, err)
	}

	// Shard filter: sr1 has only the v2 and v1 rows (v descending).
	list, err := s.ListSpecs(f.ID, sr1.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSpecs(sr1) must hold 2 rows, got %d (%v)", len(list), err)
	}
	if list[0].Version != 2 || list[0].SystemRequirementID != sr1.ID {
		t.Fatalf("sr1 first row must be v2: %+v", list[0])
	}
	if list[0].Status != "reviewing" {
		t.Fatalf("a fresh save must land as reviewing, got %q", list[0].Status)
	}
	if list[0].RepoName != "order-svc" || list[0].RepoID == 0 || list[0].Title == "" {
		t.Fatalf("sr1 row must carry the repo projection and shard title: %+v", list[0])
	}
	// Full list: 3 shard rows.
	all, _ := s.ListSpecs(f.ID, 0)
	if len(all) != 3 {
		t.Fatalf("full list must hold 3 rows, got %d", len(all))
	}
	for _, row := range all {
		if row.SystemRequirementID == 0 {
			t.Fatalf("no whole-document row may exist: %+v", row)
		}
	}
}

// TestFinalizeSpecPerShard spec §9.4 b (doc-status model): FinalizeSpec flips the given shard's
// latest version to final; FinalizeAllSpecShards finalizes each shard's latest version shard by
// shard (older versions stay reviewing — history is immutable).
func TestFinalizeSpecPerShard(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	// sr1 two versions + sr2 one version, all reviewing.
	for _, sv := range []struct {
		sr *model.SystemRequirement
		c  string
	}{{sr1, "sr1-v1"}, {sr1, "sr1-v2"}, {sr2, "sr2-v1"}} {
		if _, err := s.SaveSpec(f.ID, sv.sr.ID, sv.c); err != nil {
			t.Fatal(err)
		}
	}

	// FinalizeSpec finalizes only sr1's latest version: everything else stays reviewing.
	if err := s.FinalizeSpec(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	_, _, st1, _ := s.LatestSpec(f.ID, sr1.ID)
	_, _, st2, _ := s.LatestSpec(f.ID, sr2.ID)
	if st1 != "final" || st2 != "reviewing" {
		t.Fatalf("after FinalizeSpec(sr1): sr1=%q (want final), sr2=%q (want reviewing)", st1, st2)
	}

	// After sr2 publishes v2, FinalizeAllSpecShards: each shard finalizes its latest version only.
	if _, err := s.SaveSpec(f.ID, sr2.ID, "sr2-v2"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinalizeAllSpecShards(f.ID); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListSpecs(f.ID, 0)
	statuses := map[int64][]string{} // srID → [latest version, older version]
	for _, row := range list {
		statuses[row.SystemRequirementID] = append(statuses[row.SystemRequirementID], row.Status)
	}
	// ListSpecs sorts by (sr, version DESC): each group's first row is the latest version.
	if got := statuses[sr1.ID]; got[0] != "final" || got[1] != "reviewing" {
		t.Fatalf("sr1 status bits mismatch (latest final / older reviewing): %v", got)
	}
	if got := statuses[sr2.ID]; got[0] != "final" || got[1] != "reviewing" {
		t.Fatalf("sr2 status bits mismatch (latest final / older reviewing): %v", got)
	}

	// Shard snapshot source: LatestFinalSpecShard takes sr2's latest final version (v2).
	content, ver, err := s.LatestFinalSpecShard(f.ID, sr2.ID)
	if err != nil || content != "sr2-v2" || ver != 2 {
		t.Fatalf("LatestFinalSpecShard(sr2) = (%q,%d,%v), want (sr2-v2,2,nil)", content, ver, err)
	}
}

// TestFinalizePlanPerShard mirrors TestFinalizeSpecPerShard on the plan side (2026-11-20 ruling:
// plans share the reviewing|final doc states): FinalizePlan flips the shard's latest plan version;
// FinalizeAllPlanShards finalizes every shard's latest version, older versions stay reviewing.
func TestFinalizePlanPerShard(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	for _, pv := range []struct {
		sr *model.SystemRequirement
		c  string
	}{{sr1, "plan-sr1-v1"}, {sr1, "plan-sr1-v2"}, {sr2, "plan-sr2-v1"}} {
		if _, err := s.SavePlan(f.ID, pv.sr.ID, pv.c); err != nil {
			t.Fatal(err)
		}
	}

	// FinalizePlan flips only sr1's latest plan version (v2); v1 and sr2 stay reviewing.
	if err := s.FinalizePlan(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	sr1Rows, err := s.ListPlans(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64][]string{}
	for _, row := range sr1Rows {
		got[row.SystemRequirementID] = append(got[row.SystemRequirementID], row.Status)
	}
	if g := got[sr1.ID]; g[0] != "final" || g[1] != "reviewing" {
		t.Fatalf("sr1 plan statuses (latest first) = %v, want [final reviewing]", g)
	}
	if g := got[sr2.ID]; g[0] != "reviewing" {
		t.Fatalf("sr2 plan must stay reviewing before its finalize, got %v", g)
	}

	// FinalizeAllPlanShards (the B5 gate action): every shard's latest version becomes final.
	if err := s.FinalizeAllPlanShards(f.ID); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListPlans(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	got = map[int64][]string{}
	for _, row := range all {
		got[row.SystemRequirementID] = append(got[row.SystemRequirementID], row.Status)
	}
	if g := got[sr1.ID]; g[0] != "final" || g[1] != "reviewing" {
		t.Fatalf("sr1 plan statuses after finalize-all = %v, want [final reviewing]", g)
	}
	if g := got[sr2.ID]; g[0] != "final" {
		t.Fatalf("sr2 plan must be final after finalize-all, got %v", g)
	}

	// Idempotence: re-finalizing keeps the same states (no error, no drift).
	if err := s.FinalizeAllPlanShards(f.ID); err != nil {
		t.Fatal(err)
	}
}

// TestLatestSpecPlanShardScopes spec §9.4 b/g: LatestSpec/LatestPlan shard positioning;
// GetSpecVersion must carry the shard dimension when version numbers overlap across shards of the
// same feature; a shard without a plan errors (plans hang on shards only).
func TestLatestSpecPlanShardScopes(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	// The two shards each have v1 (overlapping version numbers)
	if _, err := s.SaveSpec(f.ID, sr1.ID, "spec-sr1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpec(f.ID, sr2.ID, "spec-sr2"); err != nil {
		t.Fatal(err)
	}
	if content, ver, status, err := s.LatestSpec(f.ID, sr1.ID); err != nil || content != "spec-sr1" || ver != 1 || status != "reviewing" {
		t.Fatalf("LatestSpec(sr1) = (%q,%d,%q,%v)", content, ver, status, err)
	}
	// Same feature, same version=1: the shard dimension decides the hit row.
	if c1, st1, err := s.GetSpecVersion(f.ID, sr1.ID, 1); err != nil || c1 != "spec-sr1" || st1 != "reviewing" {
		t.Fatalf("GetSpecVersion(sr1,1) = (%q,%q,%v), want (spec-sr1,reviewing)", c1, st1, err)
	}
	if c2, _, err := s.GetSpecVersion(f.ID, sr2.ID, 1); err != nil || c2 != "spec-sr2" {
		t.Fatalf("GetSpecVersion(sr2,1) = (%q,%v), want spec-sr2", c2, err)
	}

	// plan: shard increment + legacy fallback
	if v, err := s.SavePlan(f.ID, sr1.ID, "plan-sr1-v1"); err != nil || v != 1 {
		t.Fatalf("SavePlan(sr1) first version must be v1, got %d (%v)", v, err)
	}
	if v, err := s.SavePlan(f.ID, sr1.ID, "plan-sr1-v2"); err != nil || v != 2 {
		t.Fatalf("SavePlan(sr1) second version must be v2, got %d (%v)", v, err)
	}
	if p, err := s.LatestPlan(f.ID, sr1.ID); err != nil || p != "plan-sr1-v2" {
		t.Fatalf("LatestPlan(sr1) = (%q,%v), want plan-sr1-v2", p, err)
	}
	// sr2 has no shard plan → error; whole-document writes are rejected outright.
	if _, err := s.LatestPlan(f.ID, sr2.ID); err == nil {
		t.Fatal("sr2 without any plan must error")
	}
	if _, err := s.SavePlan(f.ID, 0, "plan-legacy"); err == nil {
		t.Fatal("SavePlan(0) must be rejected (plans hang on system-requirement shards)")
	}
}
