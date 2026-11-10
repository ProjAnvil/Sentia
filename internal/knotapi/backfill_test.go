// backfill_test.go：repo_groups 一次性回填（ADR 0003）测试。
package knotapi

import (
	"testing"

	knotmodels "github.com/ProjAnvil/knot/models"
	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openBackfillDB 建临时库：repos + repo_groups + knot_ 表（经 New）。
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
		{ID: 2, ProjectID: 1, Name: "已改名"},           // 改过名：与任何分组不同名 → 不补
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
	if _, err := GetOrCreateGroup(db, "无关分组"); err != nil { // 无同名 repo → 不产生关联
		t.Fatal(err)
	}
	// 已有显式关联（repo2 改名前留下的 payment 关联）：回填不得动它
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
		t.Fatalf("关联行数不符: got %v", links)
	}
	for _, l := range links {
		if want[l.RepoID] != l.GroupID {
			t.Fatalf("关联不符: repo=%d group=%d", l.RepoID, l.GroupID)
		}
	}

	// 幂等：重跑不重复、不改动
	if err := BackfillRepoGroups(db); err != nil {
		t.Fatal(err)
	}
	var n int64
	db.Model(&model.RepoGroup{}).Count(&n)
	if n != int64(len(want)) {
		t.Fatalf("重跑后关联行数应不变，got %d", n)
	}
}

// knot 表未建（首启窗口）或无 repo：跳过、不报错。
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
				t.Fatalf("应跳过不报错: %v", err)
			}
			var n int64
			db.Model(&model.RepoGroup{}).Count(&n)
			if n != 0 {
				t.Fatalf("不应写入关联，got %d", n)
			}
		})
	}
}

// ListAPIsByGroupIDs：按分组 ID 集合过滤，空集合/表缺失安全返回空。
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
		t.Fatalf("按 g1 过滤不符: %+v", got)
	}
	got, err = ListAPIsByGroupIDs(db, []uint{g1.ID, g2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("多分组过滤不符: %+v", got)
	}
	if got, err = ListAPIsByGroupIDs(db, nil); err != nil || len(got) != 0 {
		t.Fatalf("空 ID 集合应返回空: %v %v", got, err)
	}
	if got, err = ListAPIsByGroupIDs(db, []uint{9999}); err != nil || len(got) != 0 {
		t.Fatalf("不存在的分组应返回空: %v %v", got, err)
	}
}
