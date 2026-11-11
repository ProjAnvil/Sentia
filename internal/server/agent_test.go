// agent_test.go：插件安装 rev 解析（T14 review 修复）的单元测试。
// store.Open 在测试二进制因 vec0 迁移不可用、Store 字段不可导出，无法在
// 本包构造带数据库的 Server 走 HTTP 全链路，故直接测 resolvePluginRev /
// cloneRegistryTemp 本体（rev 归一、HEAD 解析、临时目录并发唯一性）；
// handler 侧 400/502 映射与响应回显由本地 serve 冒烟覆盖（见任务报告）。
package server

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"sentia/internal/model"
)

// mustMarketplaceRepo 在 dir 初始化一个含 .claude-plugin/marketplace.json
// 提交的本地 git 仓（充当 registry 源），返回其 HEAD hash。
func mustMarketplaceRepo(t *testing.T, dir string) string {
	t.Helper()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}
	mp := filepath.Join(dir, ".claude-plugin", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(mp), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifest := `{"plugins":[{"name":"demo","version":"1.0.0","description":"测试插件"}]}`
	if err := os.WriteFile(mp, []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := wt.Add(".claude-plugin/marketplace.json"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if _, err := wt.Commit("init marketplace", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "test@sentia.local"},
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	head, err := repo.Head()
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	return head.Hash().String()
}

// TestResolvePluginRevPinsHead rev 为空/"HEAD"（含空白包裹）时解析为 registry
// 当前 HEAD 的 40 位真实 hash 落库——不再存随上游推送漂移的 "HEAD"；显式
// hash/tag 原样透传（视为 pin）。
func TestResolvePluginRevPinsHead(t *testing.T) {
	src := t.TempDir()
	head := mustMarketplaceRepo(t, src)
	if len(head) != 40 {
		t.Fatalf("测试前置：源仓 HEAD 应为 40 位 hash, got %q", head)
	}
	s := &Server{DataDir: t.TempDir()}
	reg := &model.PluginRegistry{ID: 7, Name: "local-market", GitURL: src}

	for _, rev := range []string{"HEAD", "", "  HEAD  "} {
		got, err := s.resolvePluginRev(reg, rev)
		if err != nil {
			t.Fatalf("resolvePluginRev(%q): %v", rev, err)
		}
		if got != head {
			t.Fatalf("resolvePluginRev(%q) = %q, want 源仓 HEAD hash %q", rev, got, head)
		}
	}
	hash40 := strings.Repeat("a", 40)
	for _, rev := range []string{"v1.2.3", hash40} {
		got, err := s.resolvePluginRev(reg, rev)
		if err != nil {
			t.Fatalf("resolvePluginRev(%q): %v", rev, err)
		}
		if got != rev {
			t.Fatalf("显式 rev（hash/tag）应原样落库: got %q want %q", got, rev)
		}
	}
}

// TestResolvePluginRevCloneFailure registry 源不可达时返回错误（handler 侧
// 映射 502，与 refresh 同口径）。
func TestResolvePluginRevCloneFailure(t *testing.T) {
	s := &Server{DataDir: t.TempDir()}
	reg := &model.PluginRegistry{
		ID: 9, Name: "bad",
		GitURL: filepath.Join(t.TempDir(), "not-exist"),
	}
	_, err := s.resolvePluginRev(reg, "HEAD")
	if err == nil {
		t.Fatal("克隆不存在的源应报错")
	}
	if !strings.Contains(err.Error(), "failed to clone registry source") {
		t.Fatalf("错误应带克隆失败原因, got %v", err)
	}
}

// TestCloneRegistryTempUniqueDirs 临时目录按调用唯一（os.MkdirTemp）：
// 并发触发 refresh/install 不再互踩旧的固定名目录 registry-<id>。
func TestCloneRegistryTempUniqueDirs(t *testing.T) {
	src := t.TempDir()
	mustMarketplaceRepo(t, src)
	s := &Server{DataDir: t.TempDir()}
	reg := &model.PluginRegistry{ID: 3, Name: "r", GitURL: src}

	const n = 4
	dirs := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			d, err := s.cloneRegistryTemp(reg)
			if err != nil {
				t.Errorf("并发 clone #%d: %v", i, err)
				return
			}
			dirs[i] = d
		}(i)
	}
	wg.Wait()

	seen := map[string]bool{}
	for i, d := range dirs {
		if d == "" {
			t.Fatalf("并发 clone #%d 未返回目录", i)
		}
		defer os.RemoveAll(d)
		if !strings.HasPrefix(filepath.Base(d), "registry-3-") {
			t.Fatalf("临时目录名应带 registry id 前缀: %q", filepath.Base(d))
		}
		if seen[d] {
			t.Fatalf("临时目录应唯一, 重复: %s", d)
		}
		seen[d] = true
	}
}
