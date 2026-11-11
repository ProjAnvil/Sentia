// scan_disk_test.go：扫描接入（RepoScan P0）去重标记纯逻辑直测（HTTP 全链路
// 在测试二进制不可构造，见 agent_test.go 头注）——URL 归一命中 / .git 后缀
// 变体 / 本地路径命中（URL 与 LocalPath 双查）/ 同名警示 / 结果内部重复。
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
		{Name: "order", Path: "/w/order", RemoteURL: "https://github.com/acme/order"},            // URL 归一命中（无 .git 变体）
		{Name: "pay", Path: "/data/repos/9", RemoteURL: ""},                                     // 命中已注册 repo 的 LocalPath
		{Name: "local-svc", Path: local, RemoteURL: ""},                                         // 同名 + 同路径 → Registered 优先
		{Name: "notify", Path: "/w/notify", RemoteURL: "https://github.com/acme/notify.git"},     // 全新
		{Name: "notify2", Path: "/w/notify", RemoteURL: "https://github.com/acme/notify.git"},    // 与上一条内部重复
		{Name: "order-svc", Path: "/w/order-svc", RemoteURL: "https://github.com/acme/order-svc"}, // 同名警示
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
			t.Fatalf("items[%d] %+v 与期望不符 (registered=%v duplicate=%v nameConflict=%v)", w.idx, got, w.registered, w.duplicate, w.nameConflict)
		}
	}
}

func TestMarkScanItemsLocalPathVariant(t *testing.T) {
	// 本地路径 repo 的 URL 带尾斜杠 / symlink 时，归一后应命中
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
		t.Fatalf("尾斜杠/../ 变体路径应命中已注册: %+v", items[0])
	}
}
