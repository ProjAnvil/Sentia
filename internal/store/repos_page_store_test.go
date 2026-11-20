// repos_page_store_test.go: store-level contract for ListReposPage
// (scale-readiness spec D1) — pagination slice/count coherence, the q LIKE
// with metacharacter escaping, the clamp contract, and the legacy-database
// upgrade path (rows predating the updated_at column sort last, never break
// the read).
package store

import (
	"testing"

	"sentia/internal/model"
)

func mustRepoPage(t *testing.T, s *Store, projectID int64, q string, page, size int) ([]model.Repo, int64) {
	t.Helper()
	rows, total, err := s.ListReposPage(projectID, q, page, size)
	if err != nil {
		t.Fatalf("ListReposPage(%d, %q, %d, %d): %v", projectID, q, page, size, err)
	}
	return rows, total
}

// pageOrphanRepo seeds an unattached repo (matRepo requires a project).
func pageOrphanRepo(t *testing.T, s *Store, name string) {
	t.Helper()
	if err := s.CreateRepo(&model.Repo{Name: name}, ""); err != nil {
		t.Fatal(err)
	}
}

// TestListReposPageSliceAndCount: items are the LIMIT/OFFSET slice of the
// fixed updated_at DESC ordering while total stays the full filtered count;
// the q LIKE matches name and URL as a literal substring.
func TestListReposPageSliceAndCount(t *testing.T) {
	s := openMaterialStore(t)
	p := matProject(t, s, "page-proj")
	matRepo(t, s, p, "pay-svc")
	matRepo(t, s, p, "pay-worker")
	pageOrphanRepo(t, s, "orphan") // unattached: visible at projectID=0 only

	rows, total := mustRepoPage(t, s, 0, "", 1, 2)
	if total != 3 || len(rows) != 2 {
		t.Fatalf("page 1/size 2: rows=%d total=%d, want 2/3", len(rows), total)
	}
	rows, total = mustRepoPage(t, s, 0, "", 2, 2)
	if total != 3 || len(rows) != 1 {
		t.Fatalf("page 2/size 2: rows=%d total=%d, want 1/3", len(rows), total)
	}
	rows, _ = mustRepoPage(t, s, 0, "", 3, 2)
	if len(rows) != 0 {
		t.Fatalf("page beyond range: rows=%d, want 0", len(rows))
	}

	// Project scoping mirrors ListRepos: strict when set, all (incl. orphan) at 0.
	rows, total = mustRepoPage(t, s, p.ID, "", 1, 50)
	if total != 2 || len(rows) != 2 {
		t.Fatalf("project filter: rows=%d total=%d, want 2/2", len(rows), total)
	}

	// q hits name and URL alike.
	urlRepo := &model.Repo{ProjectID: p.ID, Name: "cdn", URL: "/srv/pay-cdn"}
	if err := s.CreateRepo(urlRepo, ""); err != nil {
		t.Fatal(err)
	}
	_, total = mustRepoPage(t, s, 0, "pay-cdn", 1, 50)
	if total != 1 {
		t.Fatalf("q URL match: total=%d, want 1", total)
	}

	// Metacharacters are literals: pay_ must not match pay-svc.
	matRepo(t, s, p, "pay_web")
	_, total = mustRepoPage(t, s, 0, "pay_", 1, 50)
	if total != 1 {
		t.Fatalf("q=pay_ with escaping: total=%d, want 1 (pay_web only)", total)
	}
}

// TestListReposPageClamp: the store normalizes page/size itself — page < 1
// becomes 1, size clamps to 1..200 with 50 as the default — so the LIMIT
// math never sees a zero/negative/huge value even if a handler forgets.
func TestListReposPageClamp(t *testing.T) {
	s := openMaterialStore(t)
	pageOrphanRepo(t, s, "only")

	rows, total := mustRepoPage(t, s, 0, "", 0, 0)
	if len(rows) != 1 || total != 1 {
		t.Fatalf("size=0 default: rows=%d total=%d, want 1/1", len(rows), total)
	}
	rows, _ = mustRepoPage(t, s, 0, "", -5, -1)
	if len(rows) != 1 {
		t.Fatalf("negative page/size clamp: rows=%d, want 1", len(rows))
	}
	// size>200 clamps to 200; one seeded row still slices fine.
	rows, _ = mustRepoPage(t, s, 0, "", 1, 100000)
	if len(rows) != 1 {
		t.Fatalf("size=100000 clamp: rows=%d, want 1", len(rows))
	}
}

// TestListReposPageScopedUnion: the RBAC variant narrows to the member
// project union and treats an empty union as an empty page — never the
// unfiltered all-view.
func TestListReposPageScopedUnion(t *testing.T) {
	s := openMaterialStore(t)
	p1 := matProject(t, s, "u1")
	p2 := matProject(t, s, "u2")
	matRepo(t, s, p1, "in-p1")
	matRepo(t, s, p2, "in-p2")
	pageOrphanRepo(t, s, "orphan")

	rows, total := mustRepoPageScoped(t, s, []int64{p1.ID, p2.ID}, "", 1, 50)
	if total != 2 || len(rows) != 2 {
		t.Fatalf("union: rows=%d total=%d, want 2/2 (orphan excluded)", len(rows), total)
	}
	rows, total = mustRepoPageScoped(t, s, nil, "", 1, 50)
	if total != 0 || len(rows) != 0 {
		t.Fatalf("empty union: rows=%d total=%d, want 0/0 (never all)", len(rows), total)
	}
}

func mustRepoPageScoped(t *testing.T, s *Store, ids []int64, q string, page, size int) ([]model.Repo, int64) {
	t.Helper()
	rows, total, err := s.ListReposPageScoped(ids, q, page, size)
	if err != nil {
		t.Fatalf("ListReposPageScoped(%v, %q, %d, %d): %v", ids, q, page, size, err)
	}
	return rows, total
}

// TestListReposPageLegacyDB simulates a database written before the
// updated_at column existed (schema downgrade via table rebuild): AutoMigrate
// re-adds the column, legacy rows read as NULL, and they sort AFTER
// timestamped rows under the fixed updated_at DESC ordering — the read never
// breaks across the upgrade.
func TestListReposPageLegacyDB(t *testing.T) {
	s := openMaterialStore(t)
	pageOrphanRepo(t, s, "legacy-a")
	pageOrphanRepo(t, s, "legacy-b")

	// Degrade to the pre-D1 schema: drop updated_at by table rebuild.
	if err := s.db.Exec(`CREATE TABLE repos_old AS SELECT id, project_id, name, url, local_path, last_head, token_enc, branch_strategy, default_branch, description, created_at FROM app_material_repos; DROP TABLE app_material_repos; ALTER TABLE repos_old RENAME TO app_material_repos;`).Error; err != nil {
		t.Fatalf("schema downgrade: %v", err)
	}
	// A fresh open AutoMigrates the column back; emulate that on the open handle.
	if err := s.db.AutoMigrate(&model.Repo{}); err != nil {
		t.Fatalf("re-migrate with updated_at: %v", err)
	}

	// A post-upgrade row sorts first; NULL legacy rows keep listing, last.
	pageOrphanRepo(t, s, "new-repo")
	rows, total := mustRepoPage(t, s, 0, "", 1, 50)
	if total != 3 || len(rows) != 3 {
		t.Fatalf("upgraded db: rows=%d total=%d, want 3/3", len(rows), total)
	}
	if rows[0].Name != "new-repo" {
		t.Fatalf("first row = %q, want new-repo (NULL legacy rows sort last)", rows[0].Name)
	}
	if _, err := s.ListRepos(0); err != nil {
		t.Fatalf("legacy ListRepos on upgraded db: %v", err)
	}
}
