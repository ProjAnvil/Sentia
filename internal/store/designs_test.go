// designs_test.go: store-layer tests for design artifacts v2 (Task 5) — the draft upsert three states
// (created/replaced/version_created) for the three design kinds
// (enum/database/redis_key), the ConfirmDesign transition, backfilling the legacy
// redis_keys columns with opportunistic unique-index creation, plus migration+Seed idempotency.
package store

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openDesignsStore builds a temp DB and runs the full OpenPlain migration (including the enum_designs/
// database_designs new tables and the redis_keys backfill logic).
func openDesignsStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/designs.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// designsRepo creates a project + repo for the natural key (repo_id).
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

// openRawDesignsDB opens a bare DB directly via gorm.Open (no migrations, simulating a legacy DB).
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

// countDesignRows counts the table's rows.
func countDesignRows(t *testing.T, s *Store, table string) int64 {
	t.Helper()
	var n int64
	if err := s.DB().Table(table).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// TestUpsertDraftCreatedThenReplaced: two upserts on the same natural key: first created,
// second replaced (in-place replacement, ID unchanged), the row count stays 1.
func TestUpsertDraftCreatedThenReplaced(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "order-svc")

	t.Run("enum", func(t *testing.T) {
		_, a, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "OrderStatus", Name: "订单状态",
			Description: "v1", ValuesJSON: `[{"value":0}]`, Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("first upsert should be created, got %q err=%v", a, err)
		}
		_, a, err = s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "OrderStatus", Name: "订单状态",
			Description: "v2", ValuesJSON: `[{"value":0},{"value":1}]`, Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("second upsert with the same key should be replaced, got %q err=%v", a, err)
		}
		if n := countDesignRows(t, s, model.TableAppDesignEnums); n != 1 {
			t.Fatalf("after two upserts with the same key there should still be 1 row, got %d", n)
		}
		list, err := s.ListDesigns(DesignKindEnum, repo.ID)
		if err != nil {
			t.Fatal(err)
		}
		rows := list.([]model.EnumDesign)
		if len(rows) != 1 || rows[0].Description != "v2" || rows[0].ValuesJSON != `[{"value":0},{"value":1}]` {
			t.Fatalf("draft should be replaced with v2 content: %+v", rows)
		}
		if rows[0].Status != "draft" {
			t.Fatalf("after upsert should stay at draft, got %q", rows[0].Status)
		}
	})

	t.Run("database", func(t *testing.T) {
		_, a, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "订单库", Description: "v1", TablesJSON: `{"t":1}`, Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("first upsert should be created, got %q err=%v", a, err)
		}
		_, a, err = s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "订单库", Description: "v2", TablesJSON: `{"t":2}`, Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("second upsert with the same key should be replaced, got %q err=%v", a, err)
		}
		if n := countDesignRows(t, s, model.TableAppDesignTables); n != 1 {
			t.Fatalf("after two upserts with the same key there should still be 1 row, got %d", n)
		}
		got, err := s.GetDesign(DesignKindDatabase, 1)
		if err != nil {
			t.Fatal(err)
		}
		d := got.(*model.DatabaseDesign)
		if d.Description != "v2" || d.TablesJSON != `{"t":2}` || d.Status != "draft" {
			t.Fatalf("draft should be replaced with v2 content: %+v", d)
		}
	})

	t.Run("redis_key", func(t *testing.T) {
		_, a, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "order:{id}:cache", TTL: "60s",
			ValueStruct: "string", Serialization: "json", Scenario: "v1", Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("first upsert should be created, got %q err=%v", a, err)
		}
		_, a, err = s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "order:{id}:cache", TTL: "120s",
			ValueStruct: "hash", Serialization: "json", Scenario: "v2", Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("second upsert with the same key should be replaced, got %q err=%v", a, err)
		}
		if n := countDesignRows(t, s, model.TableAppDesignRedisKeys); n != 1 {
			t.Fatalf("after two upserts with the same key there should still be 1 row, got %d", n)
		}
		list, err := s.ListDesigns(DesignKindRedisKey, repo.ID)
		if err != nil {
			t.Fatal(err)
		}
		rows := list.([]model.RedisKeyDesign)
		if len(rows) != 1 || rows[0].Scenario != "v2" || rows[0].TTL != "120s" {
			t.Fatalf("draft should be replaced with v2 content: %+v", rows)
		}
		if rows[0].Status != "draft" {
			t.Fatalf("after upsert should stay at draft, got %q", rows[0].Status)
		}
	})
}

// TestUpsertCreatesVersionForConfirmed: when a confirmed row already exists for the key, upsert
// starts a new draft version and leaves the original row untouched.
func TestUpsertCreatesVersionForConfirmed(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "pay-svc")

	t.Run("enum", func(t *testing.T) {
		if _, _, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "PayChannel", Description: "v1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindEnum, 1); err != nil {
			t.Fatal(err)
		}
		id, a, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
			RepoID: repo.ID, Code: "PayChannel", Description: "AI 重写", Source: "ai",
		})
		if err != nil || a != UpsertActionVersionCreated || id <= 0 {
			t.Fatalf("confirmed same key should start a version, got %q id=%d err=%v", a, id, err)
		}
		if n := countDesignRows(t, s, model.TableAppDesignEnums); n != 2 {
			t.Fatalf("should add exactly one version row, got %d", n)
		}
		got, _ := s.GetDesign(DesignKindEnum, 1)
		if e := got.(*model.EnumDesign); e.Description != "v1" || e.Status != "confirmed" {
			t.Fatalf("confirmed row content should not change: %+v", e)
		}
		newRow, _ := s.GetDesign(DesignKindEnum, id)
		if e := newRow.(*model.EnumDesign); e.Description != "AI 重写" || e.Status != "draft" {
			t.Fatalf("new version should carry the AI content as a draft: %+v", e)
		}
	})

	t.Run("database", func(t *testing.T) {
		if _, _, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "支付库", Description: "v1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindDatabase, 1); err != nil {
			t.Fatal(err)
		}
		id, a, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "支付库", Description: "AI 重写", Source: "ai",
		})
		if err != nil || a != UpsertActionVersionCreated || id <= 0 {
			t.Fatalf("confirmed same key should start a version, got %q id=%d err=%v", a, id, err)
		}
		got, _ := s.GetDesign(DesignKindDatabase, 1)
		if d := got.(*model.DatabaseDesign); d.Description != "v1" || d.Status != "confirmed" {
			t.Fatalf("confirmed row content should not change: %+v", d)
		}
		newRow, _ := s.GetDesign(DesignKindDatabase, id)
		if d := newRow.(*model.DatabaseDesign); d.Description != "AI 重写" || d.Status != "draft" {
			t.Fatalf("new version should carry the AI content as a draft: %+v", d)
		}
	})

	t.Run("redis_key", func(t *testing.T) {
		if _, _, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "pay:{id}:bal", Scenario: "v1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindRedisKey, 1); err != nil {
			t.Fatal(err)
		}
		id, a, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "pay:{id}:bal", Scenario: "AI 重写", Source: "ai",
		})
		if err != nil || a != UpsertActionVersionCreated || id <= 0 {
			t.Fatalf("confirmed same key should start a version, got %q id=%d err=%v", a, id, err)
		}
		got, _ := s.GetDesign(DesignKindRedisKey, 1)
		if k := got.(*model.RedisKeyDesign); k.Scenario != "v1" || k.Status != "confirmed" {
			t.Fatalf("confirmed row content should not change: %+v", k)
		}
		newRow, _ := s.GetDesign(DesignKindRedisKey, id)
		if k := newRow.(*model.RedisKeyDesign); k.Scenario != "AI 重写" || k.Status != "draft" {
			t.Fatalf("new version should carry the AI content as a draft: %+v", k)
		}
	})
}

// TestConfirmDesign draft confirmation transition: draft → confirmed (enum/database set
// updated_at, redis_keys only status); nonexistent → ErrNotFound; basic CRUD sanity.
func TestConfirmDesign(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "svc")

	t.Run("enum draft to confirmed", func(t *testing.T) {
		if _, _, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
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
			t.Fatalf("after confirm, should be confirmed with updated_at set: %+v", e)
		}
	})

	t.Run("database draft to confirmed", func(t *testing.T) {
		if _, _, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
			RepoID: repo.ID, Name: "DB1", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindDatabase, 1); err != nil {
			t.Fatal(err)
		}
		got, _ := s.GetDesign(DesignKindDatabase, 1)
		if d := got.(*model.DatabaseDesign); d.Status != "confirmed" || d.UpdatedAt.IsZero() {
			t.Fatalf("after confirm, should be confirmed with updated_at set: %+v", d)
		}
	})

	t.Run("redis_key draft to confirmed", func(t *testing.T) {
		if _, _, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: repo.ID, KeyPattern: "k:{id}", Source: "ai",
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmDesign(DesignKindRedisKey, 1); err != nil {
			t.Fatal(err)
		}
		got, _ := s.GetDesign(DesignKindRedisKey, 1)
		if k := got.(*model.RedisKeyDesign); k.Status != "confirmed" {
			t.Fatalf("after confirm, should be confirmed: %+v", k)
		}
	})

	t.Run("missing id ErrNotFound", func(t *testing.T) {
		if err := s.ConfirmDesign(DesignKindEnum, 9999); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing row should be ErrNotFound, got %v", err)
		}
	})

	t.Run("crud basics", func(t *testing.T) {
		// Create defaults to confirmed/manual; Update only changes content; Delete removes the row.
		e := &model.EnumDesign{RepoID: repo.ID, Code: "C2", Name: "手工"}
		if err := s.CreateDesign(DesignKindEnum, e); err != nil {
			t.Fatal(err)
		}
		if e.Status != "confirmed" || e.Source != "manual" {
			t.Fatalf("manual creation defaults to confirmed/manual, got %q/%q", e.Status, e.Source)
		}
		e.Description = "改描述"
		if err := s.UpdateDesign(DesignKindEnum, e); err != nil {
			t.Fatal(err)
		}
		got, _ := s.GetDesign(DesignKindEnum, e.ID)
		if got.(*model.EnumDesign).Description != "改描述" {
			t.Fatalf("UpdateDesign did not take effect: %+v", got)
		}
		if err := s.DeleteDesign(DesignKindEnum, e.ID); err != nil {
			t.Fatal(err)
		}
		if n := countDesignRows(t, s, model.TableAppDesignEnums); n != 1 { // Only C1 remains (the confirmed row of the first subtest)
			t.Fatalf("after delete, row count mismatch, got %d", n)
		}
	})
}

// legacyRedisKeyRow simulates the old model (no status/source columns). Table creation must go through gormlite
// AutoMigrate (the DDL text matches its product): type differences from a hand-written DDL trigger gormlite
// AlterColumn's rebuild path (incomplete column copying, data loss) — real legacy DBs were all built by gormlite.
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

func (legacyRedisKeyRow) TableName() string { return model.TableAppDesignRedisKeys }

// legacyRedisKeysDB builds the DB with the old model and inserts rows (simulating a legacy DB from before design artifacts v2).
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

// allRedisKeyRows queries redis_keys directly (bypassing ListRedisKeys's repos inner join).
func allRedisKeyRows(t *testing.T, s *Store) []model.RedisKeyDesign {
	t.Helper()
	rows := []model.RedisKeyDesign{}
	if err := s.DB().Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestRedisKeyBackfill: upgrading legacy redis_keys (no status/source columns): after adding the columns,
// old rows are backfilled to confirmed/manual; the natural-key unique index is created only when legacy rows have no duplicates — with duplicates it is not created and
// upsert remains usable via the query-based path.
func TestRedisKeyBackfill(t *testing.T) {
	t.Run("clean legacy backfilled and indexed", func(t *testing.T) {
		path := t.TempDir() + "/legacy-clean.db"
		legacyRedisKeysDB(t, path, []string{"user:{id}:profile", "order:{id}:cache"})

		s, err := OpenPlain(path, nil)
		if err != nil {
			t.Fatalf("upgrade migration failed: %v", err)
		}
		defer s.Close()
		rows := allRedisKeyRows(t, s)
		if len(rows) != 2 {
			t.Fatalf("existing rows should keep 2 rows, got %d", len(rows))
		}
		for _, k := range rows {
			if k.KeyPattern == "" || k.Status != "confirmed" || k.Source != "manual" {
				t.Fatalf("existing rows should keep content and be filled with confirmed/manual, got %+v", k)
			}
		}
		if !s.DB().Migrator().HasIndex(model.TableAppDesignRedisKeys, "idx_redis_keys_repo_pattern") {
			t.Fatal("existing rows with no duplicates should get the unique index")
		}
		// Second open: backfill is idempotent, values stable.
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		s2, err := OpenPlain(path, nil)
		if err != nil {
			t.Fatalf("a repeated migration should be idempotent: %v", err)
		}
		defer s2.Close()
		rows2 := allRedisKeyRows(t, s2)
		if len(rows2) != 2 || rows2[0].Status != "confirmed" || rows2[0].Source != "manual" {
			t.Fatalf("after a second open, row count and filled values should stay stable: %+v", rows2)
		}
	})

	t.Run("duplicated legacy plain index upsert still works", func(t *testing.T) {
		path := t.TempDir() + "/legacy-dup.db"
		legacyRedisKeysDB(t, path, []string{"user:{id}:profile", "user:{id}:profile"})

		s, err := OpenPlain(path, nil)
		if err != nil {
			t.Fatalf("migration should not fail on duplicate existing rows: %v", err)
		}
		defer s.Close()
		if !s.DB().Migrator().HasIndex(model.TableAppDesignRedisKeys, "idx_redis_keys_repo_pattern") {
			t.Fatal("natural-key index should be rebuilt as a plain index")
		}
		// Duplicate-key old rows are backfilled confirmed: same-key upsert starts a version.
		_, a, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: 1, KeyPattern: "user:{id}:profile", Scenario: "AI", Source: "ai",
		})
		if err != nil || a != UpsertActionVersionCreated {
			t.Fatalf("after duplicate existing rows are filled as confirmed, the same key should start a version, got %q err=%v", a, err)
		}
		// The full draft upsert flow still works on a DB without the index (query-based, created→replaced).
		_, a, err = s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: 1, KeyPattern: "biz:{id}:hot", Scenario: "v1", Source: "ai",
		})
		if err != nil || a != UpsertActionCreated {
			t.Fatalf("a new key should be created, got %q err=%v", a, err)
		}
		_, a, err = s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
			RepoID: 1, KeyPattern: "biz:{id}:hot", Scenario: "v2", Source: "ai",
		})
		if err != nil || a != UpsertActionReplaced {
			t.Fatalf("same key should be replaced, got %q err=%v", a, err)
		}
	})
}

// TestMigrationIdempotent: run migration + Seed twice; all table row counts unchanged
// (including the backfill guard, the unique index IF NOT EXISTS, and each FirstOrCreate family in Seed).
func TestMigrationIdempotent(t *testing.T) {
	path := t.TempDir() + "/idem.db"
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	// Put one row of draft business data to verify the second migration pass does not touch it.
	if _, _, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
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
		t.Fatalf("second migration failed: %v", err)
	}
	defer s2.Close()
	if err := s2.Seed(); err != nil {
		t.Fatal(err)
	}
	after := designTableCounts(t, s2)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("row counts changed after a second Migrate+Seed:\nbefore=%v\nafter=%v", before, after)
	}
	// The draft row's content and status stay as-is.
	got, err := s2.GetDesign(DesignKindEnum, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e := got.(*model.EnumDesign); e.Description != "草稿" || e.Status != "draft" {
		t.Fatalf("a second migration should not change business rows: %+v", e)
	}
}

// designTableCounts: snapshot of all table names → row counts in the DB.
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
			t.Fatalf("count %s: %v", tbl, err)
		}
		out[tbl] = n
	}
	return out
}
