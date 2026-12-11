// backfill_test.go: tests for the one-shot repo_groups backfill (ADR 0003).
package knotapi

import (
	"testing"

	knotmodels "github.com/ProjAnvil/knot/models"
	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openBackfillDB builds a temp DB: repos + repo_groups + knot_ tables (via New).
func openBackfillDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/backfill.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Repo{}, &model.RepoGroup{}); err != nil {
		t.Fatal(err)
	}
	if _, err := New(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestBackfillRepoGroups(t *testing.T) {
	db := openBackfillDB(t)
	repos := []model.Repo{
		{ID: 1, ProjectID: 1, Name: "payment"},
		{ID: 2, ProjectID: 1, Name: "已改名"}, // Renamed: differs from every group name → no backfill
		{ID: 3, ProjectID: 1, Name: "customer"},
	}
	if err := db.Create(&repos).Error; err != nil {
		t.Fatal(err)
	}
	pay, err := GetOrCreateGroup(db, "payment")
	if err != nil {
		t.Fatal(err)
	}
	cust, err := GetOrCreateGroup(db, "customer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := GetOrCreateGroup(db, "无关分组"); err != nil { // No same-named repo → no association created
		t.Fatal(err)
	}
	// Explicit association already present (the payment association left before repo2 was renamed): the backfill must not touch it
	if err := db.Create(&model.RepoGroup{RepoID: 2, GroupID: pay.ID}).Error; err != nil {
		t.Fatal(err)
	}

	if err := BackfillRepoGroups(db); err != nil {
		t.Fatal(err)
	}
	want := map[int64]uint{1: pay.ID, 2: pay.ID, 3: cust.ID}
	var links []model.RepoGroup
	if err := db.Order("repo_id").Find(&links).Error; err != nil {
		t.Fatal(err)
	}
	if len(links) != len(want) {
		t.Fatalf("link row count mismatch: got %v", links)
	}
	for _, l := range links {
		if want[l.RepoID] != l.GroupID {
			t.Fatalf("link mismatch: repo=%d group=%d", l.RepoID, l.GroupID)
		}
	}

	// Idempotent: re-running neither duplicates nor changes
	if err := BackfillRepoGroups(db); err != nil {
		t.Fatal(err)
	}
	var n int64
	db.Model(&model.RepoGroup{}).Count(&n)
	if n != int64(len(want)) {
		t.Fatalf("after rerun, link row count should stay unchanged, got %d", n)
	}
}

// knot tables not built (first-startup window) or no repos: skip, no error.
func TestBackfillRepoGroupsSkips(t *testing.T) {
	tests := []struct {
		name string
		setu func(t *testing.T) *gorm.DB
	}{
		{"knot 表未建", func(t *testing.T) *gorm.DB {
			db, err := gorm.Open(gormlite.Open(t.TempDir()+"/a.db"), &gorm.Config{
				Logger: gormlogger.Default.LogMode(gormlogger.Silent),
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.AutoMigrate(&model.Repo{}, &model.RepoGroup{}); err != nil {
				t.Fatal(err)
			}
			return db
		}},
		{"无 repo", func(t *testing.T) *gorm.DB {
			db := openBackfillDB(t)
			if _, err := GetOrCreateGroup(db, "空分组"); err != nil {
				t.Fatal(err)
			}
			return db
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := tt.setu(t)
			if err := BackfillRepoGroups(db); err != nil {
				t.Fatalf("should skip without failing: %v", err)
			}
			var n int64
			db.Model(&model.RepoGroup{}).Count(&n)
			if n != 0 {
				t.Fatalf("should not write link rows, got %d", n)
			}
		})
	}
}

// ListAPIsByGroupIDs: filter by the group-ID set; empty set/missing table safely returns empty.
func TestListAPIsByGroupIDs(t *testing.T) {
	db := openBackfillDB(t)
	g1, err := GetOrCreateGroup(db, "payment")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := GetOrCreateGroup(db, "core")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []knotmodels.API{
		{GroupID: g1.ID, Name: "支付回调", Endpoint: "/callback", Method: "POST", Type: "HTTP"},
		{GroupID: g1.ID, Name: "创建支付单", Endpoint: "/payments", Method: "POST", Type: "HTTP"},
		{GroupID: g2.ID, Name: "查询余额", Endpoint: "/balance", Method: "GET", Type: "HTTP"},
	} {
		if err := db.Create(&a).Error; err != nil {
			t.Fatal(err)
		}
	}

	got, err := ListAPIsByGroupIDs(db, []uint{g1.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].GroupName != "payment" {
		t.Fatalf("filter by g1 mismatch: %+v", got)
	}
	got, err = ListAPIsByGroupIDs(db, []uint{g1.ID, g2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("multi-group filter mismatch: %+v", got)
	}
	if got, err = ListAPIsByGroupIDs(db, nil); err != nil || len(got) != 0 {
		t.Fatalf("an empty ID set should return empty: %v %v", got, err)
	}
	if got, err = ListAPIsByGroupIDs(db, []uint{9999}); err != nil || len(got) != 0 {
		t.Fatalf("a missing group should return empty: %v %v", got, err)
	}
}
