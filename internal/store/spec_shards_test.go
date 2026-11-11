// spec_shards_test.go: store-layer tests for the spec/plan shard read-write family (material association spec §9.4 a/b/g)
// — version incrementing within a system requirement, per-shard freezing, shard-dimension queries,
// LatestSpec/LatestPlan/GetSpecVersion shard positioning, and legacy NULL-group fallback compatibility.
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
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS specs (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  frozen INTEGER NOT NULL DEFAULT 0,
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS plans (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  system_requirement_id INTEGER,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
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
	if err := dbOld.Exec(`CREATE TABLE specs (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  content TEXT NOT NULL,
	  version INTEGER NOT NULL,
	  frozen INTEGER NOT NULL DEFAULT 0,
	  created_at TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := dbOld.Exec(`INSERT INTO specs(feature_id, content, version, frozen, created_at) VALUES(7,'旧 spec',3,1,?)`, Now()).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := dbOld.DB()
	sqlDB.Close()

	// Upgrade path: OpenPlain adds the column, old rows preserved.
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("升级迁移失败: %v", err)
	}
	defer s.Close()
	if !s.DB().Migrator().HasColumn("specs", "system_requirement_id") {
		t.Fatal("迁移后 specs 应有 system_requirement_id 列")
	}
	list, err := s.ListSpecs(7, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("存量行应保留, got %d %v", len(list), err)
	}
	if list[0].SystemRequirementID != 0 || list[0].Version != 3 || list[0].Content != "旧 spec" || !list[0].Frozen {
		t.Fatalf("存量行应归入 legacy NULL 组且字段不变: %+v", list[0])
	}
	// Writes after migration: the legacy group's version starts from the legacy maximum (continuing within the NULL group).
	if v, err := s.SaveSpec(7, 0, "新 legacy", false); err != nil || v != 4 {
		t.Fatalf("legacy 组 version 应延续为 v4, got %d %v", v, err)
	}
	// Second open is idempotent (no repeated ALTER, no error).
	s2, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("重复迁移应幂等: %v", err)
	}
	defer s2.Close()
}

// shardFixture creates one feature + two system requirement shards (one each for r1/r2), returning usable handles.
func shardFixture(t *testing.T, s *Store) (f *model.Feature, sr1, sr2 *model.SystemRequirement) {
	t.Helper()
	p := matProject(t, s, "proj")
	r1, r2 := matRepo(t, s, p, "order-svc"), matRepo(t, s, p, "pay-svc")
	f = matFeature(t, s, p, "下单优化", 0)
	q1 := matRequirement(t, s, f, "下单")
	matAttach(t, s, q1, r1.ID, r2.ID)
	if _, err := s.GenerateDefaultSystemRequirements(f.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	srs, err := s.ListSystemRequirements(f.ID)
	if err != nil || len(srs) != 2 {
		t.Fatalf("前置: 默认拆分应产 2 条, got %d %v", len(srs), err)
	}
	return f, &srs[0], &srs[1]
}

// TestSpecShardVersionIncrementWithinSystemRequirement spec §9.4 a: version incrementing
// changes from within-feature to within-system-requirement — the two shards each start at v1, and the legacy NULL group
// counts independently; ListSpecs filters by shard and lists everything (with repo projection).
func TestSpecShardVersionIncrementWithinSystemRequirement(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	if v, err := s.SaveSpec(f.ID, sr1.ID, "sr1-v1", false); err != nil || v != 1 {
		t.Fatalf("sr1 首版应为 v1, got %d %v", v, err)
	}
	if v, err := s.SaveSpec(f.ID, sr1.ID, "sr1-v2", false); err != nil || v != 2 {
		t.Fatalf("sr1 第二版应为 v2, got %d %v", v, err)
	}
	if v, err := s.SaveSpec(f.ID, sr2.ID, "sr2-v1", false); err != nil || v != 1 {
		t.Fatalf("sr2 首版应重新从 v1 起（分片内递增）, got %d %v", v, err)
	}
	if v, err := s.SaveSpec(f.ID, 0, "legacy-v1", false); err != nil || v != 1 {
		t.Fatalf("legacy NULL 组应独立从 v1 起, got %d %v", v, err)
	}

	// Shard filter: sr1 has only the v2 and v1 rows (v descending).
	list, err := s.ListSpecs(f.ID, sr1.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSpecs(sr1) 应 2 行, got %d %v", len(list), err)
	}
	if list[0].Version != 2 || list[0].SystemRequirementID != sr1.ID {
		t.Fatalf("sr1 首行应为 v2: %+v", list[0])
	}
	if list[0].RepoName != "order-svc" || list[0].RepoID == 0 || list[0].Title == "" {
		t.Fatalf("sr1 行应带 repo 投影与分片标题: %+v", list[0])
	}
	// Full list: 4 rows, legacy rows with system_requirement_id=0.
	all, _ := s.ListSpecs(f.ID, 0)
	if len(all) != 4 {
		t.Fatalf("全量应 4 行, got %d", len(all))
	}
	legacySeen := false
	for _, row := range all {
		if row.SystemRequirementID == 0 {
			legacySeen = true
			if row.RepoName != "" || row.Title != "" {
				t.Fatalf("legacy 行不应有分片投影: %+v", row)
			}
		}
	}
	if !legacySeen {
		t.Fatal("全量列表应包含 legacy NULL 行")
	}
}

// TestFreezeSpecPerShard spec §9.4 b: FreezeSpec freezes the given shard's latest version;
// FreezeAllSpecShards freezes each shard's latest version shard by shard (older versions not frozen; same rule for the legacy group).
func TestFreezeSpecPerShard(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	// sr1 two versions + sr2 one version + legacy one version
	if _, err := s.SaveSpec(f.ID, sr1.ID, "sr1-v1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpec(f.ID, sr1.ID, "sr1-v2", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpec(f.ID, sr2.ID, "sr2-v1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpec(f.ID, 0, "legacy-v1", false); err != nil {
		t.Fatal(err)
	}

	// FreezeSpec freezes only sr1: the rest untouched.
	if err := s.FreezeSpec(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	_, _, v1Frozen, _ := s.LatestSpec(f.ID, sr1.ID)
	_, _, v2Frozen, _ := s.LatestSpec(f.ID, sr2.ID)
	if !v1Frozen || v2Frozen {
		t.Fatalf("FreezeSpec(sr1) 后 sr1=%v(应冻结) sr2=%v(应未冻结)", v1Frozen, v2Frozen)
	}

	// After sr2 publishes v2, FreezeAllSpecShards: each shard (including the legacy group) freezes its latest version.
	if _, err := s.SaveSpec(f.ID, sr2.ID, "sr2-v2", false); err != nil {
		t.Fatal(err)
	}
	if err := s.FreezeAllSpecShards(f.ID); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListSpecs(f.ID, 0)
	frozen := map[int64][]bool{} // srID → [latest version, older version]
	for _, row := range list {
		frozen[row.SystemRequirementID] = append(frozen[row.SystemRequirementID], row.Frozen)
	}
	// ListSpecs sorts by (sr, version DESC): each group's first row is the latest version.
	if got := frozen[sr1.ID]; !got[0] || got[1] {
		t.Fatalf("sr1 冻结位不符（最新应冻/旧版不冻）: %v", got)
	}
	if got := frozen[sr2.ID]; !got[0] || got[1] {
		t.Fatalf("sr2 冻结位不符（最新应冻/旧版不冻）: %v", got)
	}
	if got := frozen[0]; !got[0] {
		t.Fatalf("legacy 组最新版应冻结: %v", got)
	}

	// Shard snapshot source: LatestFrozenSpecShard takes sr2's latest frozen version (v2).
	content, ver, err := s.LatestFrozenSpecShard(f.ID, sr2.ID)
	if err != nil || content != "sr2-v2" || ver != 2 {
		t.Fatalf("LatestFrozenSpecShard(sr2) = (%q,%d,%v), want (sr2-v2,2,nil)", content, ver, err)
	}
}

// TestLatestSpecPlanShardScopes spec §9.4 b/g: LatestSpec/LatestPlan shard positioning;
// GetSpecVersion must carry the shard dimension when version numbers overlap across shards of the same feature; LatestPlan
// falls back to the legacy NULL group when there is no shard plan (migration-window compatibility).
func TestLatestSpecPlanShardScopes(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	// The two shards each have v1 (overlapping version numbers)
	if _, err := s.SaveSpec(f.ID, sr1.ID, "spec-sr1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpec(f.ID, sr2.ID, "spec-sr2", false); err != nil {
		t.Fatal(err)
	}
	if content, ver, _, err := s.LatestSpec(f.ID, sr1.ID); err != nil || content != "spec-sr1" || ver != 1 {
		t.Fatalf("LatestSpec(sr1) = (%q,%d,%v)", content, ver, err)
	}
	// Same feature, same version=1: the shard dimension decides the hit row.
	if c1, _, err := s.GetSpecVersion(f.ID, sr1.ID, 1); err != nil || c1 != "spec-sr1" {
		t.Fatalf("GetSpecVersion(sr1,1) = (%q,%v), want spec-sr1", c1, err)
	}
	if c2, _, err := s.GetSpecVersion(f.ID, sr2.ID, 1); err != nil || c2 != "spec-sr2" {
		t.Fatalf("GetSpecVersion(sr2,1) = (%q,%v), want spec-sr2", c2, err)
	}

	// plan: shard increment + legacy fallback
	if v, err := s.SavePlan(f.ID, sr1.ID, "plan-sr1-v1"); err != nil || v != 1 {
		t.Fatalf("SavePlan(sr1) 首版应 v1, got %d %v", v, err)
	}
	if v, err := s.SavePlan(f.ID, sr1.ID, "plan-sr1-v2"); err != nil || v != 2 {
		t.Fatalf("SavePlan(sr1) 第二版应 v2, got %d %v", v, err)
	}
	if p, err := s.LatestPlan(f.ID, sr1.ID); err != nil || p != "plan-sr1-v2" {
		t.Fatalf("LatestPlan(sr1) = (%q,%v), want plan-sr1-v2", p, err)
	}
	// sr2 has no shard plan and the feature has no legacy plan → error
	if _, err := s.LatestPlan(f.ID, sr2.ID); err == nil {
		t.Fatal("sr2 无任何 plan 应报错")
	}
	// After adding a legacy plan, sr2 falls back and hits (migration window: B5 only ever produced feature-level plans)
	if _, err := s.SavePlan(f.ID, 0, "plan-legacy"); err != nil {
		t.Fatal(err)
	}
	if p, err := s.LatestPlan(f.ID, sr2.ID); err != nil || p != "plan-legacy" {
		t.Fatalf("LatestPlan(sr2) 应回退 legacy 组, got (%q,%v)", p, err)
	}
}
