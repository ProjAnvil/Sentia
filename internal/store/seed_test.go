// seed_test.go: regression test for Seed idempotency (found by e2e: every serve start bumped each of the 4 default
// templates by one version, piling up meaningless versions across restarts — it used the nonexistent {{sdd_marker}} to decide
// whether the content was the built-in version, always judging "changed"). The DB-building method is the same as agent_state_test.go (not via
// store.Open; the vec0 virtual table cannot be created in the test binary).
package store

import (
	"strings"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // Register the sqlite3 driver
	_ "github.com/ncruces/go-sqlite3/embed"  // Embed the SQLite WASM binary
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openSeedStore builds a temp DB and AutoMigrates the tables Seed touches (groups / role matrix / templates).
func openSeedStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/seed.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Group{}, &model.RoleMatrixEntry{}, &model.ProjectRoleMatrix{}, &model.MenuRegistry{}, &model.Template{}, &model.KBChange{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// countTemplates counts the template versions of a kind.
func countTemplates(t *testing.T, s *Store, kind string) int64 {
	t.Helper()
	var n int64
	if err := s.DB().Model(&model.Template{}).Where("kind = ?", kind).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// latestDefaultTemplate takes the highest-versioned default template of a kind.
func latestDefaultTemplate(t *testing.T, s *Store, kind string) model.Template {
	t.Helper()
	var cur model.Template
	if err := s.DB().Where("kind = ? AND is_default = 1", kind).
		Order("version DESC").First(&cur).Error; err != nil {
		t.Fatal(err)
	}
	return cur
}

var seedKinds = []string{"spec", "plan", "testcase", "release"}

// Regression: Seed on an empty DB then Seed again (simulating repeated restarts): all 4 kinds keep version count 1 with content identical to the built-in version.
func TestSeedTemplatesIdempotent(t *testing.T) {
	s := openSeedStore(t)
	for i := 0; i < 3; i++ { // First start + two restarts
		if err := s.Seed(); err != nil {
			t.Fatalf("Seed attempt %d failed: %v", i+1, err)
		}
	}
	want := map[string]string{
		"spec": sddSpecTemplate, "plan": sddPlanTemplate,
		"testcase": sddTestcaseTemplate, "release": sddReleaseTemplate,
	}
	for _, kind := range seedKinds {
		if n := countTemplates(t, s, kind); n != 1 {
			t.Errorf("kind %s after repeated Seed should have 1 version, got %d", kind, n)
		}
		cur := latestDefaultTemplate(t, s, kind)
		if cur.Version != 1 || cur.Content != want[kind] {
			t.Errorf("kind %s should stay at the v1 built-in content, got v%d (content matches=%v)",
				kind, cur.Version, cur.Content == want[kind])
		}
	}
}

// Old-DB upgrade / built-in-update semantics preserved: when the latest default version's content differs from the built-in → bump one version to the built-in content,
// history versions preserved; subsequent Seeds bump no further (even if the user edited it, no repeated piling — one bump converges).
func TestSeedTemplateUpgradesOnContentDiff(t *testing.T) {
	s := openSeedStore(t)
	// Pre-seed an old default template (non-built-in content, simulating an old DB or a user-edited latest version)
	if err := s.DB().Create(&model.Template{
		Name: "spec-默认", Kind: "spec", Content: "旧结构 spec", Version: 1, IsDefault: true, Rollout: 100, CreatedAt: Now(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	if n := countTemplates(t, s, "spec"); n != 2 {
		t.Fatalf("different content should bump one version (history kept), got %d versions", n)
	}
	cur := latestDefaultTemplate(t, s, "spec")
	if cur.Version != 2 || cur.Content != sddSpecTemplate {
		t.Fatalf("should rise to v2 with built-in content, got v%d content matches=%v", cur.Version, cur.Content == sddSpecTemplate)
	}

	// After the upgrade, repeated Seeds: converged, no new versions produced
	for i := 0; i < 2; i++ {
		if err := s.Seed(); err != nil {
			t.Fatalf("repeat Seed attempt %d failed: %v", i+1, err)
		}
	}
	if n := countTemplates(t, s, "spec"); n != 2 {
		t.Fatalf("after version convergence, repeated Seed should not add a version, got %d versions", n)
	}
}

// Groups and the role matrix go through FirstOrCreate (natural-key idempotency); repeated Seeds keep row counts unchanged.
func TestSeedGroupsAndMatrixIdempotent(t *testing.T) {
	s := openSeedStore(t)
	for i := 0; i < 2; i++ {
		if err := s.Seed(); err != nil {
			t.Fatalf("Seed attempt %d failed: %v", i+1, err)
		}
	}
	var groups, matrix int64
	s.DB().Model(&model.Group{}).Count(&groups)
	s.DB().Model(&model.RoleMatrixEntry{}).Count(&matrix)
	if groups != int64(len(model.BuiltinGroups)) {
		t.Errorf("builtin group row count mismatch: got %d, want %d", groups, len(model.BuiltinGroups))
	}
	if matrix == 0 {
		t.Error("role matrix should be non-empty")
	}
	// Row counts still unchanged after the third Seed
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	var groups2, matrix2 int64
	s.DB().Model(&model.Group{}).Count(&groups2)
	s.DB().Model(&model.RoleMatrixEntry{}).Count(&matrix2)
	if groups2 != groups || matrix2 != matrix {
		t.Errorf("group/matrix Seed is not idempotent: groups %d->%d, matrix %d->%d", groups, groups2, matrix, matrix2)
	}
}

// TestSeedPerceptionTemplate Task 9: Seed builds in the Kind=perception perception template
// (default version, idempotent); DefaultTemplate can fetch the built-in content.
func TestSeedPerceptionTemplate(t *testing.T) {
	s := openSeedStore(t)
	for i := 0; i < 2; i++ { // First start + restart
		if err := s.Seed(); err != nil {
			t.Fatalf("Seed attempt %d failed: %v", i+1, err)
		}
	}
	if n := countTemplates(t, s, "perception"); n != 1 {
		t.Fatalf("perception template after repeated Seed should have 1 version, got %d", n)
	}
	name, content, ver, err := s.DefaultTemplate("perception")
	if err != nil {
		t.Fatal(err)
	}
	if name != "Perception Default" || ver != 1 || content != SDDPerceptionTemplate {
		t.Fatalf("default perception template mismatch: name=%q v%d content matches=%v", name, ver, content == SDDPerceptionTemplate)
	}
	if !strings.Contains(content, "design_upsert_draft") {
		t.Fatal("perception template should instruct calling the design_upsert_draft tool")
	}
}

// matrixAllowed reports whether a role/action row is allowed in the given matrix table.
func matrixAllowed(t *testing.T, s *Store, model any, roleColumn, role, action string) bool {
	t.Helper()
	var n int64
	if err := s.DB().Model(model).
		Where(roleColumn+" = ? AND action = ? AND allowed = 1", role, action).Count(&n).Error; err != nil {
		t.Fatalf("query %s for %s/%s: %v", roleColumn, role, action, err)
	}
	return n > 0
}

func TestSeedKBAddMatrix(t *testing.T) {
	s := openSeedStore(t)
	if err := s.Seed(); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	globalRoles := []string{"admin", "project_admin", "product", "development", "testing", "operations", "architect"}
	for _, role := range globalRoles {
		want := role == "admin"
		if got := matrixAllowed(t, s, &model.RoleMatrixEntry{}, "role", role, "kb:add"); got != want {
			t.Errorf("global kb:add for %s = %v, want %v", role, got, want)
		}
	}

	for _, role := range []string{"owner", "maintainer", "lead"} {
		if got := matrixAllowed(t, s, &model.ProjectRoleMatrix{}, "project_role", role, "kb:add"); !got {
			t.Errorf("project overlay kb:add for %s = false, want true", role)
		}
	}
	if got := matrixAllowed(t, s, &model.ProjectRoleMatrix{}, "project_role", "lead", "kb:write"); !got {
		t.Error("project overlay kb:write for lead = false, want true")
	}
	if got := matrixAllowed(t, s, &model.ProjectRoleMatrix{}, "project_role", "member", "kb:add"); got {
		t.Error("project overlay kb:add for member = true, want false")
	}
}
