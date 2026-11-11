// designs_test.go：设计物料 v2（Task 5）store 层测试——三类设计
// （enum/database/redis_key）的草稿 upsert 三态（created/replaced/
// skipped_confirmed）、ConfirmDesign 流转、redis_keys 存量列回填
// 与唯一索引择机建立、迁移+Seed 幂等性。
package store

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openDesignsStore 建临时库并走完整 OpenPlain 迁移（含 enum_designs/
// database_designs 新表与 redis_keys 回填逻辑）。
func openDesignsStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/designs.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// designsRepo 建 project + repo 供自然键（repo_id）使用。
func designsRepo(t *testing.T, s *Store, name string) *model.Repo {
	t.Helper()
	p := &model.Project{Name: "proj-" + name}
	if err := s.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: name, URL: "https://git.example.com/" + name}
	if err := s.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r
}

// openRawDesignsDB 直接 gorm.Open 建裸库（不走迁移，模拟存量旧库）。
func openRawDesignsDB(t *testing.T, path string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(path), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// countDesignRows 统计表行数。
func countDesignRows(t *testing.T, s *Store, table string) int64 {
	t.Helper()
	var n int64
	if err := s.DB().Table(table).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// TestUpsertDraftCreatedThenReplaced 同自然键两次 upsert：首次 created、
// 二次 replaced（原地替换，ID 不变），行数仍为 1。
func TestUpsertDraftCreatedThenReplaced(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "order-svc")

	t.Run("enum", func(t *testing.T) {
		a, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "OrderStatus", Name: "订单状态",
			Description: "v1", ValuesJSON: `[{"value":0}]`, Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("首次应 created, got %q err=%v", a, err)
		}
		a, err = s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "OrderStatus", Name: "订单状态",
			Description: "v2", ValuesJSON: `[{"value":0},{"value":1}]`, Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("同键二次应 replaced, got %q err=%v", a, err)
		}
		if n := countDesignRows(t, s, "enum_designs"); n != 1 {
			t.Fatalf("同键两次后应仍 1 行, got %d", n)
		}
		list, err := s.ListDesigns(DesignKindEnum, repo.ID)
		if err != nil {
			t.Fatal(err)
		}
		rows := list.([]model.EnumDesign)
		if len(rows) != 1 || rows[0].Description != "v2" || rows[0].ValuesJSON != `[{"value":0},{"value":1}]` {
			t.Fatalf("草稿应被替换为 v2 内容: %+v", rows)
		}
		if rows[0].Status != "draft" {
			t.Fatalf("upsert 后应停留 draft, got %q", rows[0].Status)
		}
	})

	t.Run("database", func(t *testing.T) {
		a, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "订单库", Description: "v1", TablesJSON: `{"t":1}`, Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("首次应 created, got %q err=%v", a, err)
		}
		a, err = s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "订单库", Description: "v2", TablesJSON: `{"t":2}`, Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("同键二次应 replaced, got %q err=%v", a, err)
		}
		if n := countDesignRows(t, s, "database_designs"); n != 1 {
			t.Fatalf("同键两次后应仍 1 行, got %d", n)
		}
		got, err := s.GetDesign(DesignKindDatabase, 1)
		if err != nil {
			t.Fatal(err)
		}
		d := got.(*model.DatabaseDesign)
		if d.Description != "v2" || d.TablesJSON != `{"t":2}` || d.Status != "draft" {
			t.Fatalf("草稿应被替换为 v2 内容: %+v", d)
		}
	})

	t.Run("redis_key", func(t *testing.T) {
		a, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "order:{id}:cache", TTL: "60s",
			ValueStruct: "string", Serialization: "json", Scenario: "v1", Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("首次应 created, got %q err=%v", a, err)
		}
		a, err = s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "order:{id}:cache", TTL: "120s",
			ValueStruct: "hash", Serialization: "json", Scenario: "v2", Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("同键二次应 replaced, got %q err=%v", a, err)
		}
		if n := countDesignRows(t, s, "redis_keys"); n != 1 {
			t.Fatalf("同键两次后应仍 1 行, got %d", n)
		}
		list, err := s.ListDesigns(DesignKindRedisKey, repo.ID)
		if err != nil {
			t.Fatal(err)
		}
		rows := list.([]model.RedisKeyDesign)
		if len(rows) != 1 || rows[0].Scenario != "v2" || rows[0].TTL != "120s" {
			t.Fatalf("草稿应被替换为 v2 内容: %+v", rows)
		}
		if rows[0].Status != "draft" {
			t.Fatalf("upsert 后应停留 draft, got %q", rows[0].Status)
		}
	})
}

// TestUpsertSkipsConfirmed 同键已有 confirmed 行时 upsert 返回
// skipped_confirmed 且原行内容不动、不新增行。
func TestUpsertSkipsConfirmed(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "pay-svc")

	t.Run("enum", func(t *testing.T) {
		if _, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "PayChannel", Description: "v1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindEnum, 1); err != nil {
			t.Fatal(err)
		}
		a, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "PayChannel", Description: "AI 重写", Source: "ai",
		})
		if err != nil || a != UpsertActionSkippedConfirmed {
			t.Fatalf("confirmed 同键应 skipped_confirmed, got %q err=%v", a, err)
		}
		if n := countDesignRows(t, s, "enum_designs"); n != 1 {
			t.Fatalf("不应新增行, got %d", n)
		}
		got, _ := s.GetDesign(DesignKindEnum, 1)
		if e := got.(*model.EnumDesign); e.Description != "v1" || e.Status != "confirmed" {
			t.Fatalf("confirmed 行内容不应被改动: %+v", e)
		}
	})

	t.Run("database", func(t *testing.T) {
		if _, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "支付库", Description: "v1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindDatabase, 1); err != nil {
			t.Fatal(err)
		}
		a, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "支付库", Description: "AI 重写", Source: "ai",
		})
		if err != nil || a != UpsertActionSkippedConfirmed {
			t.Fatalf("confirmed 同键应 skipped_confirmed, got %q err=%v", a, err)
		}
		got, _ := s.GetDesign(DesignKindDatabase, 1)
		if d := got.(*model.DatabaseDesign); d.Description != "v1" || d.Status != "confirmed" {
			t.Fatalf("confirmed 行内容不应被改动: %+v", d)
		}
	})

	t.Run("redis_key", func(t *testing.T) {
		if _, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "pay:{id}:bal", Scenario: "v1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindRedisKey, 1); err != nil {
			t.Fatal(err)
		}
		a, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "pay:{id}:bal", Scenario: "AI 重写", Source: "ai",
		})
		if err != nil || a != UpsertActionSkippedConfirmed {
			t.Fatalf("confirmed 同键应 skipped_confirmed, got %q err=%v", a, err)
		}
		got, _ := s.GetDesign(DesignKindRedisKey, 1)
		if k := got.(*model.RedisKeyDesign); k.Scenario != "v1" || k.Status != "confirmed" {
			t.Fatalf("confirmed 行内容不应被改动: %+v", k)
		}
	})
}

// TestConfirmDesign 草稿确认流转：draft → confirmed（enum/database 落
// updated_at，redis_keys 仅 status）；不存在 → ErrNotFound；CRUD 基本面。
func TestConfirmDesign(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "svc")

	t.Run("enum draft to confirmed", func(t *testing.T) {
		if _, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "C1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindEnum, 1); err != nil {
			t.Fatal(err)
		}
		got, _ := s.GetDesign(DesignKindEnum, 1)
		e := got.(*model.EnumDesign)
		if e.Status != "confirmed" || e.UpdatedAt.IsZero() {
			t.Fatalf("确认后应 confirmed 且 updated_at 落值: %+v", e)
		}
	})

	t.Run("database draft to confirmed", func(t *testing.T) {
		if _, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "DB1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindDatabase, 1); err != nil {
			t.Fatal(err)
		}
		got, _ := s.GetDesign(DesignKindDatabase, 1)
		if d := got.(*model.DatabaseDesign); d.Status != "confirmed" || d.UpdatedAt.IsZero() {
			t.Fatalf("确认后应 confirmed 且 updated_at 落值: %+v", d)
		}
	})

	t.Run("redis_key draft to confirmed", func(t *testing.T) {
		if _, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "k:{id}", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindRedisKey, 1); err != nil {
			t.Fatal(err)
		}
		got, _ := s.GetDesign(DesignKindRedisKey, 1)
		if k := got.(*model.RedisKeyDesign); k.Status != "confirmed" {
			t.Fatalf("确认后应 confirmed: %+v", k)
		}
	})

	t.Run("missing id ErrNotFound", func(t *testing.T) {
		if err := s.ConfirmDesign(DesignKindEnum, 9999); !errors.Is(err, ErrNotFound) {
			t.Fatalf("不存在应 ErrNotFound, got %v", err)
		}
	})

	t.Run("crud basics", func(t *testing.T) {
		// Create 默认 confirmed/manual；Update 只改内容；Delete 删行。
		e := &model.EnumDesign{RepoID: repo.ID, Code: "C2", Name: "手工"}
		if err := s.CreateDesign(DesignKindEnum, e); err != nil {
			t.Fatal(err)
		}
		if e.Status != "confirmed" || e.Source != "manual" {
			t.Fatalf("人工创建默认 confirmed/manual, got %q/%q", e.Status, e.Source)
		}
		e.Description = "改描述"
		if err := s.UpdateDesign(DesignKindEnum, e); err != nil {
			t.Fatal(err)
		}
		got, _ := s.GetDesign(DesignKindEnum, e.ID)
		if got.(*model.EnumDesign).Description != "改描述" {
			t.Fatalf("UpdateDesign 未生效: %+v", got)
		}
		if err := s.DeleteDesign(DesignKindEnum, e.ID); err != nil {
			t.Fatal(err)
		}
		if n := countDesignRows(t, s, "enum_designs"); n != 1 { // 仅剩 C1（首个子测试的确认行）
			t.Fatalf("删除后行数不符, got %d", n)
		}
	})
}

// legacyRedisKeyRow 模拟旧模型（无 status/source 列）。建表必须走 gormlite
// AutoMigrate（DDL 文本与其产物一致）：手写 DDL 的类型差异会触发 gormlite
// AlterColumn 的重建路径（拷贝列不全、丢数据）——真实存量库均为 gormlite 所建。
type legacyRedisKeyRow struct {
	ID            int64
	RepoID        int64
	FeatureID     int64
	KeyPattern    string
	TTL           string
	ValueStruct   string
	Serialization string
	Scenario      string
	CreatedAt     time.Time
}

func (legacyRedisKeyRow) TableName() string { return "redis_keys" }

// legacyRedisKeysDB 用旧模型建库并插入行（模拟设计物料 v2 升级前的存量库）。
func legacyRedisKeysDB(t *testing.T, path string, patterns []string) {
	t.Helper()
	db := openRawDesignsDB(t, path)
	if err := db.AutoMigrate(&legacyRedisKeyRow{}); err != nil {
		t.Fatal(err)
	}
	for i, p := range patterns {
		if err := db.Create(&legacyRedisKeyRow{
			RepoID: 1, FeatureID: 0, KeyPattern: p,
			TTL: "3600s", ValueStruct: "hash", Serialization: "json",
			Scenario: fmt.Sprintf("旧行%d", i+1), CreatedAt: Now(),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	sqlDB, _ := db.DB()
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
}

// allRedisKeyRows 直查 redis_keys（不经 ListRedisKeys 的 repos 内连接）。
func allRedisKeyRows(t *testing.T, s *Store) []model.RedisKeyDesign {
	t.Helper()
	rows := []model.RedisKeyDesign{}
	if err := s.DB().Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestRedisKeyBackfill 存量 redis_keys（无 status/source 列）升级：补列后
// 旧行回填 confirmed/manual；存量无重复才建自然键唯一索引，有重复则不建、
// upsert 保持查询式可用。
func TestRedisKeyBackfill(t *testing.T) {
	t.Run("clean legacy backfilled and indexed", func(t *testing.T) {
		path := t.TempDir() + "/legacy-clean.db"
		legacyRedisKeysDB(t, path, []string{"user:{id}:profile", "order:{id}:cache"})

		s, err := OpenPlain(path, nil)
		if err != nil {
			t.Fatalf("升级迁移失败: %v", err)
		}
		defer s.Close()
		rows := allRedisKeyRows(t, s)
		if len(rows) != 2 {
			t.Fatalf("存量行应保留 2 行, got %d", len(rows))
		}
		for _, k := range rows {
			if k.KeyPattern == "" || k.Status != "confirmed" || k.Source != "manual" {
				t.Fatalf("存量行应保留内容并回填 confirmed/manual, got %+v", k)
			}
		}
		if !s.DB().Migrator().HasIndex("redis_keys", "idx_redis_keys_repo_pattern") {
			t.Fatal("存量无重复应建唯一索引")
		}
		// 二次打开：回填幂等，值稳定。
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		s2, err := OpenPlain(path, nil)
		if err != nil {
			t.Fatalf("重复迁移应幂等: %v", err)
		}
		defer s2.Close()
		rows2 := allRedisKeyRows(t, s2)
		if len(rows2) != 2 || rows2[0].Status != "confirmed" || rows2[0].Source != "manual" {
			t.Fatalf("二开后行数/回填值应稳定: %+v", rows2)
		}
	})

	t.Run("duplicated legacy no index upsert still works", func(t *testing.T) {
		path := t.TempDir() + "/legacy-dup.db"
		legacyRedisKeysDB(t, path, []string{"user:{id}:profile", "user:{id}:profile"})

		s, err := OpenPlain(path, nil)
		if err != nil {
			t.Fatalf("重复存量下迁移不应失败: %v", err)
		}
		defer s.Close()
		if s.DB().Migrator().HasIndex("redis_keys", "idx_redis_keys_repo_pattern") {
			t.Fatal("存量有重复时不应建唯一索引")
		}
		// 重复键旧行已回填 confirmed：同键 upsert → skipped_confirmed（查询式判定）。
		a, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: 1, KeyPattern: "user:{id}:profile", Scenario: "AI", Source: "ai",
		})
		if err != nil || a != UpsertActionSkippedConfirmed {
			t.Fatalf("重复存量行回填 confirmed 后同键应 skipped_confirmed, got %q err=%v", a, err)
		}
		// 无索引库上草稿 upsert 全流程仍可用（查询式，created→replaced）。
		a, err = s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: 1, KeyPattern: "biz:{id}:hot", Scenario: "v1", Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("新键应 created, got %q err=%v", a, err)
		}
		a, err = s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: 1, KeyPattern: "biz:{id}:hot", Scenario: "v2", Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("同键应 replaced, got %q err=%v", a, err)
		}
	})
}

// TestMigrationIdempotent 迁移 + Seed 跑两遍，全部表行数不变
//（含回填守卫、唯一索引 IF NOT EXISTS、Seed 各 FirstOrCreate 族）。
func TestMigrationIdempotent(t *testing.T) {
	path := t.TempDir() + "/idem.db"
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	// 放一行草稿业务数据，验证二遍迁移不动它。
	if _, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: 1, Code: "Stable", Description: "草稿", Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	before := designTableCounts(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatalf("二遍迁移失败: %v", err)
	}
	defer s2.Close()
	if err := s2.Seed(); err != nil {
		t.Fatal(err)
	}
	after := designTableCounts(t, s2)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("二遍 Migrate+Seed 后行数变化:\nbefore=%v\nafter=%v", before, after)
	}
	// 草稿行内容与状态原样。
	got, err := s2.GetDesign(DesignKindEnum, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e := got.(*model.EnumDesign); e.Description != "草稿" || e.Status != "draft" {
		t.Fatalf("二遍迁移不应改动业务行: %+v", e)
	}
}

// designTableCounts 库内全部表名 → 行数快照。
func designTableCounts(t *testing.T, s *Store) map[string]int64 {
	t.Helper()
	tables, err := s.DB().Migrator().GetTables()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, tbl := range tables {
		var n int64
		if err := s.DB().Table(tbl).Count(&n).Error; err != nil {
			t.Fatalf("统计 %s: %v", tbl, err)
		}
		out[tbl] = n
	}
	return out
}
