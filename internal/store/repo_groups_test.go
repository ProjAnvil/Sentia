// repo_groups_test.go: store-layer tests for the repo ↔ Knot group association (ADR 0003).
package store

import (
	"testing"

	knotmodels "github.com/ProjAnvil/knot/models"
	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/knotapi"
	"sentia/internal/model"
)

// openRepoGroupStore builds a temp DB: Sentia tables via AutoMigrate + knot_ tables created by knotapi.New.
func openRepoGroupStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/rg.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Project{}, &model.Repo{}, &model.RepoFile{},
		&model.Database{}, &model.RepoGroup{}, &model.FeatureRepo{}, &model.SystemRequirement{}, &model.KBChange{}); err != nil {
		t.Fatal(err)
	}
	if _, err := knotapi.New(db); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

func mustGroup(t *testing.T, db *gorm.DB, name string) uint {
	t.Helper()
	g, err := knotapi.GetOrCreateGroup(db, name)
	if err != nil {
		t.Fatal(err)
	}
	return g.ID
}

func mustAPI(t *testing.T, db *gorm.DB, groupID uint, name string) {
	t.Helper()
	if err := db.Create(&knotmodels.API{GroupID: groupID, Name: name,
		Endpoint: "/" + name, Method: "GET", Type: "HTTP"}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestRepoGroupSetListReplace(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1, g2, g3 := mustGroup(t, db, "payment"), mustGroup(t, db, "core"), mustGroup(t, db, "risk")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}

	if err := s.SetRepoGroups(r1.ID, []uint{g3, g1, g1}); err != nil { // Contains duplicate IDs; should dedup
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 2 || got[0] != g1 || got[1] != g3 {
		t.Fatalf("dedup + sort mismatch: %v", got)
	}
	if got := s.GroupRepos(g1); len(got) != 1 || got[0] != r1.ID {
		t.Fatalf("GroupRepos(g1) mismatch: %v", got)
	}

	// Full replace: g1/g3 out, g2 in
	if err := s.SetRepoGroups(r1.ID, []uint{g2}); err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 1 || got[0] != g2 {
		t.Fatalf("after replacement, link mismatch: %v", got)
	}
	if got := s.GroupRepos(g1); len(got) != 0 {
		t.Fatalf("old links should be deleted: %v", got)
	}

	// Empty list = clearing
	if err := s.SetRepoGroups(r1.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 0 {
		t.Fatalf("an empty list should clear links: %v", got)
	}
}

func TestCountAPIsByRepo(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1, g2 := mustGroup(t, db, "payment"), mustGroup(t, db, "core")
	mustAPI(t, db, g1, "支付回调")
	mustAPI(t, db, g1, "创建支付单")
	mustAPI(t, db, g2, "查询余额")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	r2 := &model.Repo{ProjectID: 1, Name: "repo-2"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRepo(r2, ""); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		repoID int64
		groups []uint
		want   int64
	}{
		{"关联两个分组", r1.ID, []uint{g1, g2}, 3},
		{"关联单分组", r1.ID, []uint{g1}, 2},
		{"无关联", r2.ID, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := s.SetRepoGroups(tt.repoID, tt.groups); err != nil {
				t.Fatal(err)
			}
			if got := s.CountAPIsByRepo(tt.repoID); got != tt.want {
				t.Fatalf("CountAPIsByRepo(%d) = %d, want %d", tt.repoID, got, tt.want)
			}
		})
	}
}

// When the knot tables are not built yet (first-startup window), CountAPIsByRepo safely returns 0 — no panic, no error.
func TestCountAPIsByRepoWithoutKnotTables(t *testing.T) {
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/noknot.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Repo{}, &model.RepoGroup{}); err != nil {
		t.Fatal(err)
	}
	s := &Store{db: db}
	if got := s.CountAPIsByRepo(1); got != 0 {
		t.Fatalf("when the knot table is missing, should return 0, got %d", got)
	}
}

// Deleting a repo cascades to unlink the association; the Knot side's groups/APIs are untouched.
func TestDeleteRepoCascadesRepoGroups(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1 := mustGroup(t, db, "payment")
	mustAPI(t, db, g1, "支付回调")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r1.ID, []uint{g1}); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteRepo(r1.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(r1.ID); len(got) != 0 {
		t.Fatalf("after deleting a repo, links should be empty: %v", got)
	}
	if got := s.GroupRepos(g1); len(got) != 0 {
		t.Fatalf("no repo should remain on the group side: %v", got)
	}
	var apiN, grpN int64
	db.Table("knot_apis").Count(&apiN)
	db.Table("knot_groups").Count(&grpN)
	if apiN != 1 || grpN != 1 {
		t.Fatalf("Knot data should not be deleted: apis=%d groups=%d", apiN, grpN)
	}
}

// ListRepoGroupLinks: the full attachment mapping; the settings page's reverse lookup groupId→repos depends on this API.
func TestListRepoGroupLinks(t *testing.T) {
	s := openRepoGroupStore(t)

	// An empty DB returns a non-nil slice of length 0 (JSON serializes as [] rather than null)
	if got := s.ListRepoGroupLinks(); got == nil || len(got) != 0 {
		t.Fatalf("an empty DB should return a non-nil empty slice: %v", got)
	}

	db := s.db
	g1, g2 := mustGroup(t, db, "payment"), mustGroup(t, db, "core")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	r2 := &model.Repo{ProjectID: 1, Name: "repo-2"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRepo(r2, ""); err != nil {
		t.Fatal(err)
	}
	// 2 repos × 2 groups, 3 associations in total
	if err := s.SetRepoGroups(r1.ID, []uint{g2, g1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r2.ID, []uint{g1}); err != nil {
		t.Fatal(err)
	}

	got := s.ListRepoGroupLinks()
	if len(got) != 3 {
		t.Fatalf("should return 3 links, got %d: %+v", len(got), got)
	}
	// Sorted by repo_id, group_id; the result is stable
	want := []model.RepoGroup{
		{RepoID: r1.ID, GroupID: g1},
		{RepoID: r1.ID, GroupID: g2},
		{RepoID: r2.ID, GroupID: g1},
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("entry %d mismatch: got %+v, want %+v", i, got[i], w)
		}
	}
}

// Final review I-1: after Knot deletes a group, repo_groups retains dead links; the read side (ListRepoGroups /
// ListRepoGroupLinks) filters dead rows so the frontend's full PUT no longer carries a dead group_id triggering 400.
func TestRepoGroupsFilterDeadLinks(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	g1, g2 := mustGroup(t, db, "payment"), mustGroup(t, db, "core")
	r1 := &model.Repo{ProjectID: 1, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r1.ID, []uint{g1, g2}); err != nil {
		t.Fatal(err)
	}

	// Delete group g1 on the Knot side (repo_groups retains the dead row)
	if err := db.Exec("DELETE FROM knot_groups WHERE id = ?", g1).Error; err != nil {
		t.Fatal(err)
	}

	if got := s.ListRepoGroups(r1.ID); len(got) != 1 || got[0] != g2 {
		t.Fatalf("ListRepoGroups should return only live groups: %v", got)
	}
	for _, l := range s.ListRepoGroupLinks() {
		if l.GroupID == g1 {
			t.Fatalf("ListRepoGroupLinks should not contain dead rows: %+v", l)
		}
	}

	// Full-replace self-healing: after a PUT on the repo with dead links (writing back the already-filtered ID set from the read side), the dead rows disappear
	if err := s.SetRepoGroups(r1.ID, s.ListRepoGroups(r1.ID)); err != nil {
		t.Fatal(err)
	}
	var dead int64
	db.Model(&model.RepoGroup{}).Where("group_id = ?", g1).Count(&dead)
	if dead != 0 {
		t.Fatalf("after PUT, dead rows should be gone, %d rows remain", dead)
	}
}

// When the knot_groups table is not built yet (first-startup window), the read side skips the dead-link filter to avoid an error on the first-startup query.
func TestRepoGroupsWithoutKnotGroupsTable(t *testing.T) {
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/noknot-groups.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Repo{}, &model.RepoGroup{}); err != nil {
		t.Fatal(err)
	}
	s := &Store{db: db}
	if err := db.Create(&model.RepoGroup{RepoID: 1, GroupID: 42}).Error; err != nil {
		t.Fatal(err)
	}
	if got := s.ListRepoGroups(1); len(got) != 1 || got[0] != 42 {
		t.Fatalf("when knot_groups is missing, ListRepoGroups should not filter: %v", got)
	}
	if got := s.ListRepoGroupLinks(); len(got) != 1 || got[0].GroupID != 42 {
		t.Fatalf("when knot_groups is missing, ListRepoGroupLinks should not filter: %+v", got)
	}
}

// ListRepos computed-column backfill (legacy bug fix): project_name / file_count / api_count / db_count
// all carry gorm:"-", so a direct Scan is always empty/0; real values are now backfilled via the row structure, with api_count going through the association table.
func TestListReposComputedColumns(t *testing.T) {
	s := openRepoGroupStore(t)
	db := s.db
	p := &model.Project{Name: "proj"}
	if err := s.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	g1 := mustGroup(t, db, "payment")
	mustAPI(t, db, g1, "支付回调")
	mustAPI(t, db, g1, "创建支付单")
	r1 := &model.Repo{ProjectID: p.ID, Name: "repo-1"}
	if err := s.CreateRepo(r1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepoGroups(r1.ID, []uint{g1}); err != nil {
		t.Fatal(err)
	}
	files := []model.RepoFile{{RepoID: r1.ID, Path: "a.go", Size: 1}, {RepoID: r1.ID, Path: "b.go", Size: 2}}
	if err := s.ReplaceRepoFiles(r1.ID, files); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDatabase(&model.Database{RepoID: r1.ID, Name: "db1", DBType: "sqlite"}, ""); err != nil {
		t.Fatal(err)
	}
	// A repo not attached to any group: api_count should be 0, not miscounted
	r2 := &model.Repo{ProjectID: p.ID, Name: "repo-2"}
	if err := s.CreateRepo(r2, ""); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]model.Repo{}
	for _, r := range list {
		byName[r.Name] = r
	}
	got := byName["repo-1"]
	if got.ProjectName != "proj" {
		t.Fatalf("project_name not filled: %q", got.ProjectName)
	}
	if got.FileCount != 2 || got.DBCount != 1 {
		t.Fatalf("file_count/db_count not filled: %d/%d", got.FileCount, got.DBCount)
	}
	if got.APICount != 2 {
		t.Fatalf("api_count through the link table should be 2, got %d", got.APICount)
	}
	if got := byName["repo-2"]; got.APICount != 0 {
		t.Fatalf("api_count of an unlinked repo should be 0, got %d", got.APICount)
	}
}
