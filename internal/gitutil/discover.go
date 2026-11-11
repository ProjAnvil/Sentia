// discover.go 目录探查（扫描接入 P0）：给定一个本地目录，识别目录自身或
// 一级子目录中的 git 仓库，供预览勾选后批量注册。只读，不落库。
package gitutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
)

// DiscoveredRepo 是探查结果中的单个仓库（目录名 + git 元数据）。
type DiscoveredRepo struct {
	Name       string `json:"name"`        // 目录名（预填代码库名）
	Path       string `json:"path"`        // 绝对路径
	RemoteURL  string `json:"remote_url"`  // origin URL；空 = 纯本地库
	Branch     string `json:"branch"`      // 当前检出分支（空仓库为空）
	Head       string `json:"head"`        // HEAD hash（空仓库为空）
	LastCommit string `json:"last_commit"` // 最近提交时间 RFC3339（可空）
	IsRoot     bool   `json:"is_root"`     // true = 给定目录本身是仓库
}

// MaxDiscover 单次探查上限，防误指超大目录（如 /）拖垮响应。
const MaxDiscover = 200

// ExpandPath 展开 ~ / ~/ 前缀并转绝对路径（路径以服务端视角为准）。
func ExpandPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("路径为空")
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return filepath.Abs(p)
}

// DiscoverRepos 探查 root：root 本身是 git 仓库 → 仅返回它（IsRoot=true）；
// 否则枚举一级子目录中的 git 仓库。单个子目录打开失败（损坏/权限）静默跳过。
func DiscoverRepos(root string) ([]DiscoveredRepo, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if hasDotGit(abs) {
		item, err := inspectRepo(abs, true)
		if err != nil {
			return nil, err
		}
		return []DiscoveredRepo{item}, nil
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	out := []DiscoveredRepo{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		sub := filepath.Join(abs, e.Name())
		if !hasDotGit(sub) {
			continue
		}
		item, err := inspectRepo(sub, false)
		if err != nil {
			continue
		}
		out = append(out, item)
		if len(out) >= MaxDiscover {
			break
		}
	}
	return out, nil
}

func hasDotGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// inspectRepo 读单个仓库的 origin/HEAD 元数据；空仓库（无提交）字段留空仍可列出。
// remote 取 origin，无 origin 时取第一个（fork-only 场景不漏检）。
func inspectRepo(path string, isRoot bool) (DiscoveredRepo, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return DiscoveredRepo{}, err
	}
	item := DiscoveredRepo{Name: filepath.Base(path), Path: path, IsRoot: isRoot}
	firstURL := ""
	if remotes, err := repo.Remotes(); err == nil {
		for _, r := range remotes {
			cfg := r.Config()
			if len(cfg.URLs) == 0 {
				continue
			}
			if firstURL == "" {
				firstURL = cfg.URLs[0]
			}
			if cfg.Name == "origin" {
				item.RemoteURL = cfg.URLs[0]
				break
			}
		}
	}
	if item.RemoteURL == "" {
		item.RemoteURL = firstURL
	}
	if head, err := repo.Head(); err == nil {
		item.Branch = head.Name().Short()
		item.Head = head.Hash().String()
		if commit, err := repo.CommitObject(head.Hash()); err == nil {
			item.LastCommit = commit.Committer.When.Format(time.RFC3339)
		}
	}
	return item, nil
}

// NormalizeRemote 归一化远程 URL 用于去重（去尾 / 与 .git 后缀）。
func NormalizeRemote(u string) string {
	u = strings.TrimSpace(u)
	u = strings.TrimSuffix(u, "/")
	return strings.TrimSuffix(u, ".git")
}

// NormalizeLocalPath 归一化本地路径（绝对化 + 尽力解析 symlink），用于去重。
func NormalizeLocalPath(p string) string {
	p = strings.TrimSpace(p)
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}
