// menu_visibility_test.go: store-layer tests for the deny-only menu-visibility overlay (sidebar IA
// spec §12). Contracts under test: an empty overlay leaves VisibleMenus byte-identical to the legacy
// permission-only decision (the upgrade compatibility guarantee), a hidden row removes exactly that item
// for the owning groups' users, is_admin is exempt, deny wins across a multi-group user, the CRUD
// mirrors SetMatrix's upsert semantics, and the snapshot's derived visibility mirrors VisibleMenus.
package store

import (
	"reflect"
	"testing"

	"sentia/internal/model"
)

// legacyVisibleKeys replicates the pre-overlay VisibleMenus decision loop (permission only). The
// equivalence test compares it against the live implementation on an empty overlay table.
func legacyVisibleKeys(t *testing.T, s *Store, u *model.User) []string {
	t.Helper()
	all := []model.MenuRegistry{}
	if err := s.db.Where("enabled = 1").Order("`group`, sort").Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, m := range all {
		ok := s.Allowed(u, m.RequiredAction)
		if m.Scope == "project" && !ok {
			ok = s.AllowedAnyProject(u, m.RequiredAction)
		}
		if ok {
			keys = append(keys, m.Key)
		}
	}
	return keys
}

func visibleKeys(t *testing.T, s *Store, u *model.User) []string {
	t.Helper()
	menus, err := s.VisibleMenus(u)
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(menus))
	for i, m := range menus {
		keys[i] = m.Key
	}
	return keys
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// TestVisibleMenusEmptyOverlayEquivalence is the compat contract (spec §12「表空=现状 100% 兼容」):
// with no overlay rows, every fixture user's VisibleMenus matches the legacy permission-only output.
func TestVisibleMenusEmptyOverlayEquivalence(t *testing.T) {
	s := openRbacStore(t)
	admin, dev, arch, outsider, _, _ := rbacFixture(t, s)
	for _, u := range []*model.User{admin, dev, arch, outsider} {
		want := legacyVisibleKeys(t, s, u)
		got := visibleKeys(t, s, u)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("%s: 空覆盖表改变 VisibleMenus: want %v got %v", u.Name, want, got)
		}
	}
}

// TestMenuHiddenRemovesItem: one hidden row removes exactly that menu for the owning group's users;
// other roles and other menus are untouched.
func TestMenuHiddenRemovesItem(t *testing.T) {
	s := openRbacStore(t)
	_, dev, arch, _, _, _ := rbacFixture(t, s)
	if err := s.SetMenuHidden("development", "features", true); err != nil {
		t.Fatal(err)
	}
	if !s.IsMenuHidden("development", "features") {
		t.Fatal("IsMenuHidden 应为 true")
	}
	devKeys := visibleKeys(t, s, dev)
	if contains(devKeys, "features") {
		t.Fatal("隐藏后 dev 不应再见 features")
	}
	if !contains(devKeys, "sprints") {
		t.Fatal("未隐藏的菜单不受影响")
	}
	archKeys := visibleKeys(t, s, arch)
	if !contains(archKeys, "features") {
		t.Fatal("arch 非 development 组，features 不应被隐藏")
	}
	// Un-hide restores the derived state exactly.
	if err := s.ClearMenuHidden("development", "features"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(visibleKeys(t, s, dev), legacyVisibleKeys(t, s, dev)) {
		t.Fatal("取消隐藏后应恢复派生可见集")
	}
}

// TestMenuHiddenAdminExempt: is_admin bypasses the overlay at the VisibleMenus call site — even a row
// hand-inserted for the 'admin' role cannot hide anything from a flag admin.
func TestMenuHiddenAdminExempt(t *testing.T) {
	s := openRbacStore(t)
	admin, _, _, _, _, _ := rbacFixture(t, s)
	if err := s.SetMenuHidden("admin", "features", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMenuHidden("admin", "org", true); err != nil {
		t.Fatal(err)
	}
	got := visibleKeys(t, s, admin)
	if !contains(got, "features") || !contains(got, "org") {
		t.Fatalf("admin 豁免：仍应看到全部菜单, got %v", got)
	}
	if !reflect.DeepEqual(got, legacyVisibleKeys(t, s, admin)) {
		t.Fatal("admin 的 VisibleMenus 应与派生结果完全一致")
	}
	// The pure predicate itself stays role-based (no exemption inside).
	if !s.IsMenuHidden("admin", "features") {
		t.Fatal("IsMenuHidden 纯谓词：admin 角色行应返回 true")
	}
}

// TestMenuHiddenMultiGroupDenyWins: the overlay consults every owning group (same role source as
// Allowed); a menu hidden for any one of them is hidden for the user — deny-only, never widening.
func TestMenuHiddenMultiGroupDenyWins(t *testing.T) {
	s := openRbacStore(t)
	_, _, _, _, _, _ = rbacFixture(t, s)
	mixed, err := s.CreateUser("mixed@x", "mixed", "p", false, []string{"development", "testing"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(visibleKeys(t, s, mixed), "features") {
		t.Fatal("前置：混合组用户默认可见 features")
	}
	if err := s.SetMenuHidden("testing", "features", true); err != nil {
		t.Fatal(err)
	}
	if contains(visibleKeys(t, s, mixed), "features") {
		t.Fatal("任一所属组隐藏即隐藏（deny wins）")
	}
}

// TestMenuVisibilityCRUD: SetMenuHidden/Clear/List/ClearAll mirror SetMatrix's upsert semantics.
func TestMenuVisibilityCRUD(t *testing.T) {
	s := openRbacStore(t)
	if rows, err := s.ListMenuVisibility(); err != nil || len(rows) != 0 {
		t.Fatalf("初始应无覆盖行: rows=%v err=%v", rows, err)
	}
	if err := s.SetMenuHidden("development", "features", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMenuHidden("testing", "sprints", true); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListMenuVisibility()
	if err != nil || len(rows) != 2 {
		t.Fatalf("应有 2 行: rows=%v err=%v", rows, err)
	}
	// Upsert on the composite PK updates in place, no duplicate row.
	if err := s.SetMenuHidden("development", "features", true); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.ListMenuVisibility(); len(rows) != 2 {
		t.Fatalf("重复 Set 应 upsert 而非追加: %v", rows)
	}
	// A hidden=false write is stored (pure store) but VisibleMenus ignores it — rows filter on hidden=1.
	if err := s.SetMenuHidden("operations", "apis", false); err != nil {
		t.Fatal(err)
	}
	if s.IsMenuHidden("operations", "apis") {
		t.Fatal("hidden=false 行不算隐藏")
	}
	// Strong-write flip (task-7 fix round): hidden=true -> false on an existing row must persist
	// (gorm Assign used to skip the zero-value false), leaving exactly one hidden=false row —
	// unlike ClearMenuHidden's delete, the row survives.
	if err := s.SetMenuHidden("development", "features", false); err != nil {
		t.Fatal(err)
	}
	if s.IsMenuHidden("development", "features") {
		t.Fatal("翻转后 hidden=false 不应再隐藏")
	}
	rows, err = s.ListMenuVisibility()
	if err != nil {
		t.Fatal(err)
	}
	flipped := 0
	for _, r := range rows {
		if r.Role == "development" && r.MenuKey == "features" {
			flipped++
			if r.Hidden {
				t.Fatalf("行应翻转为 hidden=false: %+v", r)
			}
		}
	}
	if flipped != 1 {
		t.Fatalf("翻转应保留单行, got %d (%v)", flipped, rows)
	}
	if err := s.ClearMenuHidden("development", "features"); err != nil {
		t.Fatal(err)
	}
	if s.IsMenuHidden("development", "features") {
		t.Fatal("清除后应恢复默认")
	}
	if err := s.ClearAllMenuVisibility(); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.ListMenuVisibility(); len(rows) != 0 {
		t.Fatalf("ClearAll 后应无行: %v", rows)
	}
}

// TestMenuVisibilityMatrixSnapshot: the admin-UI payload — enabled rows only, the documented role
// universe (builtin groups + distinct matrix roles incl. 'admin'), and derived cells that mirror
// VisibleMenus' scope branches for a synthetic single-group user.
func TestMenuVisibilityMatrixSnapshot(t *testing.T) {
	s := openRbacStore(t)
	_, _, _, _, _, _ = rbacFixture(t, s)
	snap, err := s.MenuVisibilityMatrix()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range snap.Menus {
		if !m.Enabled {
			t.Errorf("快照不应含 disabled 行: %s", m.Key)
		}
	}
	if !contains(snap.Roles, "admin") || !contains(snap.Roles, "project_admin") || !contains(snap.Roles, "development") {
		t.Fatalf("角色全集应含 builtin 组+admin: %v", snap.Roles)
	}
	derived := map[string]bool{}
	for _, d := range snap.Derived {
		derived[d.Role+"\x00"+d.MenuKey] = d.Visible
	}
	// development: features (feature:read=true) visible; repos rides the same feature:read
	// read-only visibility (2026-11-19 ruling — the materials rows dropped from material:write).
	if !derived["development\x00features"] {
		t.Fatal("development×features 应派生可见")
	}
	if !derived["development\x00repos"] {
		t.Fatal("development×repos 应派生可见（只读可见, 2026-11-19 裁决）")
	}
	// probes is scope=project entity:write=false globally, but the seed owner/maintainer overlay widens
	// entity:write — mirroring VisibleMenus' AllowedAnyProject branch for a single-group member.
	if !derived["development\x00probes"] {
		t.Fatal("development×probes 应经项目叠加派生可见")
	}
	// Overrides land verbatim.
	if err := s.SetMenuHidden("development", "features", true); err != nil {
		t.Fatal(err)
	}
	snap, err = s.MenuVisibilityMatrix()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Overrides) != 1 || snap.Overrides[0].Role != "development" || snap.Overrides[0].MenuKey != "features" {
		t.Fatalf("覆盖行应原样返回: %v", snap.Overrides)
	}
}
