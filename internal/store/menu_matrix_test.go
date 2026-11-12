// menu_matrix_test.go: store-layer tests for the role-action matrix pair and the menu/role
// existence guards backing the visibility overlay (sidebar IA spec §12) — ListMatrix/SetMatrix
// upsert semantics (mirroring SetMenuHidden's), MenuKeyExists counting disabled registry rows
// (a re-enabled menu keeps its overlay), and RoleExists' three-source role universe.
package store

import (
	"testing"

	"sentia/internal/model"
)

// TestMenuKeyExistsUniverse: enabled keys, disabled keys (pipelines ships Enabled=false in the
// seed — its overlay must keep applying after a future re-enable), and unknown keys.
func TestMenuKeyExistsUniverse(t *testing.T) {
	s := openRbacStore(t)
	rbacFixture(t, s) // Seed fills menu_registry

	if !s.MenuKeyExists("features") {
		t.Fatal("seeded enabled key should exist")
	}
	if !s.MenuKeyExists("pipelines") {
		t.Fatal("seeded disabled key should exist (overlay survives re-enable)")
	}
	if s.MenuKeyExists("no-such-key") {
		t.Fatal("unknown key must not exist")
	}
}

// TestRoleExistsUniverse: builtin groups, role_matrix-only roles (admin), custom groups_ rows,
// and none of the above.
func TestRoleExistsUniverse(t *testing.T) {
	s := openRbacStore(t)
	rbacFixture(t, s)

	if !s.RoleExists("development") {
		t.Fatal("builtin group should exist")
	}
	if !s.RoleExists("admin") {
		t.Fatal("matrix role should exist")
	}
	// A freshly created custom group (no matrix rows yet) is a valid overlay column.
	// CreateUser rejects unknown groups, so the groups_ row is inserted directly.
	if err := s.DB().Create(&model.Group{Name: "qa-custom"}).Error; err != nil {
		t.Fatal(err)
	}
	if !s.RoleExists("qa-custom") {
		t.Fatal("custom group should exist")
	}
	if s.RoleExists("ghost-role") {
		t.Fatal("unknown role must not exist")
	}
}

// TestMatrixListUpsert: ListMatrix returns the seeded rows; SetMatrix inserts a fresh cell and
// flips an existing one in place (FirstOrCreate+Assign — one row per (role, action), same
// semantics the overlay's SetMenuHidden documents).
func TestMatrixListUpsert(t *testing.T) {
	s := openRbacStore(t)
	rbacFixture(t, s)

	rows, err := s.ListMatrix()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("seeded matrix should not be empty")
	}
	hasAdmin := false
	for _, r := range rows {
		if r.Role == "admin" && r.Action == "feature:read" && r.Allowed {
			hasAdmin = true
		}
	}
	if !hasAdmin {
		t.Fatal("seeded admin feature:read row missing")
	}

	// kb:read is not part of the seed — SetMatrix creates it.
	if err := s.SetMatrix("testing", "kb:read", true); err != nil {
		t.Fatal(err)
	}
	// Replay: still exactly one row for the cell (FirstOrCreate+Assign upsert keeps it unique).
	if err := s.SetMatrix("testing", "kb:read", true); err != nil {
		t.Fatal(err)
	}
	var cells []model.RoleMatrixEntry
	if err := s.DB().Where("role = ? AND action = ?", "testing", "kb:read").Find(&cells).Error; err != nil {
		t.Fatal(err)
	}
	if len(cells) != 1 || !cells[0].Allowed {
		t.Fatalf("upsert cell = %+v, want single allowed row", cells)
	}

	// Creation with allowed=false (a fresh denied cell, e.g. a role never granted audit:read).
	if err := s.SetMatrix("guest", "audit:read", false); err != nil {
		t.Fatal(err)
	}
	cells = nil
	if err := s.DB().Where("role = ? AND action = ?", "guest", "audit:read").Find(&cells).Error; err != nil {
		t.Fatal(err)
	}
	if len(cells) != 1 || cells[0].Allowed {
		t.Fatalf("denied cell = %+v, want single denied row", cells)
	}
}

// TestSetMatrixFlipToDenied: the deny flip regression (defect found by this suite in the task-7
// round and fixed there): gorm's Assign skips zero-value fields, so SetMatrix(..., false) on an
// existing allowed=true cell used to be a silent no-op — permission narrowing never landed.
// The flip must persist, stay a single row, and be reflected by ListMatrix.
func TestSetMatrixFlipToDenied(t *testing.T) {
	s := openRbacStore(t)
	rbacFixture(t, s)

	cell := func(t *testing.T) (bool, bool) {
		t.Helper()
		rows, err := s.ListMatrix()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		allowed := false
		for _, r := range rows {
			if r.Role == "testing" && r.Action == "kb:read" {
				found, allowed = true, r.Allowed
			}
		}
		return found, allowed
	}

	if err := s.SetMatrix("testing", "kb:read", true); err != nil {
		t.Fatal(err)
	}
	if found, allowed := cell(t); !found || !allowed {
		t.Fatalf("after allow: found=%v allowed=%v", found, allowed)
	}

	// The deny flip: allowed=true -> false must land (regression: was a silent no-op).
	if err := s.SetMatrix("testing", "kb:read", false); err != nil {
		t.Fatal(err)
	}
	if found, allowed := cell(t); !found || allowed {
		t.Fatalf("after deny: found=%v allowed=%v, want present and denied", found, allowed)
	}
	var n int64
	if err := s.DB().Model(&model.RoleMatrixEntry{}).
		Where("role = ? AND action = ?", "testing", "kb:read").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("flip must upsert in place, got %d rows", n)
	}

	// And back: false -> true re-allows (the un-deny direction).
	if err := s.SetMatrix("testing", "kb:read", true); err != nil {
		t.Fatal(err)
	}
	if found, allowed := cell(t); !found || !allowed {
		t.Fatalf("after re-allow: found=%v allowed=%v", found, allowed)
	}
}
