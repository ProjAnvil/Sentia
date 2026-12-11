// scan_disk_test.go: direct tests of the pure dedup-marking logic of scan ingestion (RepoScan P0; the full HTTP stack
// cannot be constructed in the test binary, see the agent_test.go header note) — URL-normalization hit / .git suffix
// variants / local-path hit (double lookup of URL and LocalPath) / same-name warning / internal duplicates in the result.
package server

import (
	"path/filepath"
	"testing"

	"sentia/internal/gitutil"
	"sentia/internal/model"
	"sentia/internal/store"
)

func scanServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/scan.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Server{St: st}, st
}

func TestMarkScanItems(t *testing.T) {
	s, st := scanServer(t)
	p := &model.Project{Name: "proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	for _, r := range []*model.Repo{
		{ProjectID: p.ID, Name: "order-svc", URL: "https://github.com/acme/order.git"},
		{ProjectID: p.ID, Name: "local-svc", URL: local},
		{ProjectID: p.ID, Name: "pay-svc", URL: "git@acme:pay.git", LocalPath: "/data/repos/9"},
	} {
		if err := st.CreateRepo(r, ""); err != nil {
			t.Fatal(err)
		}
	}

	items, err := s.markScanItems([]gitutil.DiscoveredRepo{
		{Name: "order", Path: "/w/order", RemoteURL: "https://github.com/acme/order"},             // URL-normalization hit (no .git variant)
		{Name: "pay", Path: "/data/repos/9", RemoteURL: ""},                                       // Hits a registered repo's LocalPath
		{Name: "local-svc", Path: local, RemoteURL: ""},                                           // Same name + same path → Registered wins
		{Name: "notify", Path: "/w/notify", RemoteURL: "https://github.com/acme/notify.git"},      // Brand new
		{Name: "notify2", Path: "/w/notify", RemoteURL: "https://github.com/acme/notify.git"},     // Internally duplicate of the previous entry
		{Name: "order-svc", Path: "/w/order-svc", RemoteURL: "https://github.com/acme/order-svc"}, // Same-name warning
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		idx          int
		registered   bool
		duplicate    bool
		nameConflict bool
	}{
		{0, true, false, false},
		{1, true, false, false},
		{2, true, false, false},
		{3, false, false, false},
		{4, false, true, false},
		{5, false, false, true},
	}
	for _, w := range want {
		got := items[w.idx]
		if got.Registered != w.registered || got.Duplicate != w.duplicate || got.NameConflict != w.nameConflict {
			t.Fatalf("items[%d] %+v differs from expected (registered=%v duplicate=%v nameConflict=%v)", w.idx, got, w.registered, w.duplicate, w.nameConflict)
		}
	}
}

func TestMarkScanItemsLocalPathVariant(t *testing.T) {
	// When a local-path repo's URL has a trailing slash / is a symlink, the normalized form should still hit
	s, st := scanServer(t)
	p := &model.Project{Name: "proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	if err := st.CreateRepo(&model.Repo{ProjectID: p.ID, Name: "svc", URL: local}, ""); err != nil {
		t.Fatal(err)
	}
	items, err := s.markScanItems([]gitutil.DiscoveredRepo{
		{Name: "svc", Path: filepath.Join(local, "sub", ".."), RemoteURL: ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !items[0].Registered {
		t.Fatalf("trailing-slash/../ path variants should hit the registered path: %+v", items[0])
	}
}
