// spec_shards_test.go：spec/plan 分片读写族（物料关联规格 §9.4 a/b/g）的
// store 层测试——系统需求内 version 递增、逐分片冻结、分片维度查询、
// LatestSpec/LatestPlan/GetSpecVersion 分片定位与 legacy NULL 组回退兼容。
package store

import (
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// ensureSpecPlanTables 建 specs/plans raw 表（含 P1 分片列，与 store.go
// rawTables 同构；测试库不走 migrateBase，手工建）。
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

// TestMigrateAddsShardColumnToLegacyDB 规格 §9.4 a：存量库（specs/plans 无
// system_requirement_id 列）经 OpenPlain→migrateBase 自动 ALTER 补列，存量行
// 归入 legacy NULL 组且行为不变（version 延续 feature 内计数）。
func TestMigrateAddsShardColumnToLegacyDB(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	// 先用旧 schema 建库（模拟 P1 升级前的存量库）。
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

	// 升级路径：OpenPlain 补列，旧行保留。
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
	// 迁移后写入：legacy 组 version 从存量最大值起（NULL 组内延续）。
	if v, err := s.SaveSpec(7, 0, "新 legacy", false); err != nil || v != 4 {
		t.Fatalf("legacy 组 version 应延续为 v4, got %d %v", v, err)
	}
	// 二次打开幂等（不重复 ALTER、不报错）。
	s2, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("重复迁移应幂等: %v", err)
	}
	defer s2.Close()
}

// shardFixture 建一个 feature + 两个系统需求分片（r1/r2 各一），返回可用句柄。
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

// TestSpecShardVersionIncrementWithinSystemRequirement 规格 §9.4 a：version 从
// feature 内递增改为系统需求内递增——两个分片各自从 v1 起，legacy NULL 组
// 独立计数；ListSpecs 按分片过滤与全量列表（带 repo 投影）。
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

	// 分片过滤：sr1 只有 v2、v1 两行（v 倒序）。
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
	// 全量列表：4 行，legacy 行 system_requirement_id=0。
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

// TestFreezeSpecPerShard 规格 §9.4 b：FreezeSpec 冻结指定分片最新版；
// FreezeAllSpecShards 逐分片冻结各分片最新版（旧版不冻结，legacy 组同规则）。
func TestFreezeSpecPerShard(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	// sr1 两版 + sr2 一版 + legacy 一版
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

	// FreezeSpec 只冻 sr1：其余不动。
	if err := s.FreezeSpec(f.ID, sr1.ID); err != nil {
		t.Fatal(err)
	}
	_, _, v1Frozen, _ := s.LatestSpec(f.ID, sr1.ID)
	_, _, v2Frozen, _ := s.LatestSpec(f.ID, sr2.ID)
	if !v1Frozen || v2Frozen {
		t.Fatalf("FreezeSpec(sr1) 后 sr1=%v(应冻结) sr2=%v(应未冻结)", v1Frozen, v2Frozen)
	}

	// sr2 出 v2 后 FreezeAllSpecShards：每分片（含 legacy 组）各冻最新版。
	if _, err := s.SaveSpec(f.ID, sr2.ID, "sr2-v2", false); err != nil {
		t.Fatal(err)
	}
	if err := s.FreezeAllSpecShards(f.ID); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListSpecs(f.ID, 0)
	frozen := map[int64][]bool{} // srID → [最新版, 旧版]
	for _, row := range list {
		frozen[row.SystemRequirementID] = append(frozen[row.SystemRequirementID], row.Frozen)
	}
	// ListSpecs 按 (sr, version DESC) 排序：每组首行为最新版。
	if got := frozen[sr1.ID]; !got[0] || got[1] {
		t.Fatalf("sr1 冻结位不符（最新应冻/旧版不冻）: %v", got)
	}
	if got := frozen[sr2.ID]; !got[0] || got[1] {
		t.Fatalf("sr2 冻结位不符（最新应冻/旧版不冻）: %v", got)
	}
	if got := frozen[0]; !got[0] {
		t.Fatalf("legacy 组最新版应冻结: %v", got)
	}

	// 分片快照源：LatestFrozenSpecShard 取 sr2 最新冻结版（v2）。
	content, ver, err := s.LatestFrozenSpecShard(f.ID, sr2.ID)
	if err != nil || content != "sr2-v2" || ver != 2 {
		t.Fatalf("LatestFrozenSpecShard(sr2) = (%q,%d,%v), want (sr2-v2,2,nil)", content, ver, err)
	}
}

// TestLatestSpecPlanShardScopes 规格 §9.4 b/g：LatestSpec/LatestPlan 分片定位；
// GetSpecVersion 在同 feature 各分片版本号重合时必须带分片维度；LatestPlan
// 无分片 plan 时回退 legacy NULL 组（迁移窗口兼容）。
func TestLatestSpecPlanShardScopes(t *testing.T) {
	s := openMaterialStore(t)
	ensureSpecPlanTables(t, s)
	f, sr1, sr2 := shardFixture(t, s)

	// 两个分片各自 v1（版本号重合）
	if _, err := s.SaveSpec(f.ID, sr1.ID, "spec-sr1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSpec(f.ID, sr2.ID, "spec-sr2", false); err != nil {
		t.Fatal(err)
	}
	if content, ver, _, err := s.LatestSpec(f.ID, sr1.ID); err != nil || content != "spec-sr1" || ver != 1 {
		t.Fatalf("LatestSpec(sr1) = (%q,%d,%v)", content, ver, err)
	}
	// 同 feature 同 version=1：分片维度决定命中行。
	if c1, _, err := s.GetSpecVersion(f.ID, sr1.ID, 1); err != nil || c1 != "spec-sr1" {
		t.Fatalf("GetSpecVersion(sr1,1) = (%q,%v), want spec-sr1", c1, err)
	}
	if c2, _, err := s.GetSpecVersion(f.ID, sr2.ID, 1); err != nil || c2 != "spec-sr2" {
		t.Fatalf("GetSpecVersion(sr2,1) = (%q,%v), want spec-sr2", c2, err)
	}

	// plan：分片递增 + legacy 回退
	if v, err := s.SavePlan(f.ID, sr1.ID, "plan-sr1-v1"); err != nil || v != 1 {
		t.Fatalf("SavePlan(sr1) 首版应 v1, got %d %v", v, err)
	}
	if v, err := s.SavePlan(f.ID, sr1.ID, "plan-sr1-v2"); err != nil || v != 2 {
		t.Fatalf("SavePlan(sr1) 第二版应 v2, got %d %v", v, err)
	}
	if p, err := s.LatestPlan(f.ID, sr1.ID); err != nil || p != "plan-sr1-v2" {
		t.Fatalf("LatestPlan(sr1) = (%q,%v), want plan-sr1-v2", p, err)
	}
	// sr2 无分片 plan、feature 也无 legacy plan → 报错
	if _, err := s.LatestPlan(f.ID, sr2.ID); err == nil {
		t.Fatal("sr2 无任何 plan 应报错")
	}
	// 补 legacy plan 后 sr2 回退命中（迁移窗口：B5 只产出过 feature 级 plan）
	if _, err := s.SavePlan(f.ID, 0, "plan-legacy"); err != nil {
		t.Fatal(err)
	}
	if p, err := s.LatestPlan(f.ID, sr2.ID); err != nil || p != "plan-legacy" {
		t.Fatalf("LatestPlan(sr2) 应回退 legacy 组, got (%q,%v)", p, err)
	}
}
