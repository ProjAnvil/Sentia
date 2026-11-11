// discover.go 目录探查（扫描接入 P0/P1）：给定一个本地目录，识别目录自身或
// 子目录中的项目目录（.git 或构建标志文件），供预览勾选后批量注册。只读不落库。
package gitutil

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
)

// DiscoveredRepo 是探查结果中的单个项目目录（目录名 + git/技术栈元数据）。
type DiscoveredRepo struct {
	Name       string `json:"name"`        // 目录名（预填代码库名）
	Path       string `json:"path"`        // 绝对路径
	RemoteURL  string `json:"remote_url"`  // origin URL；空 = 纯本地库
	Branch     string `json:"branch"`      // 当前检出分支（空仓库/非 git 为空）
	Head       string `json:"head"`        // HEAD hash（空仓库/非 git 为空）
	LastCommit string `json:"last_commit"` // 最近提交时间 RFC3339（可空）
	IsRoot     bool   `json:"is_root"`     // true = 给定目录本身是项目目录
	Stack      string `json:"stack"`       // 技术栈标签（Go/Node/Gradle/Maven/uv；可空）
	HasGit     bool   `json:"has_git"`     // false = 仅凭构建标志识别（非 git 仓库）
}

// MaxDiscover 单次探查上限，防误指超大目录（如 /）拖垮响应。
const MaxDiscover = 200

// buildMarkers 构建标志文件 → 技术栈标签，按检测优先级排序（package.json
// 在文档站/脚手架里到处都是，放最后）。非 git 目录凭这些也认定为独立项目。
var buildMarkers = []struct{ File, Stack string }{
	{"uv.lock", "uv"},
	{"go.mod", "Go"},
	{"pom.xml", "Maven"},
	{"build.gradle", "Gradle"},
	{"build.gradle.kts", "Gradle"},
	{"package.json", "Node"},
}

// skipDescend 递归探查时不下钻的目录名（依赖/构建产物：规模爆炸且无项目意义）。
var skipDescend = map[string]bool{
	"node_modules": true, "vendor": true, "venv": true, ".venv": true,
	"dist": true, "target": true, "build": true, "out": true,
}

// detectStack 读目录一级文件名，返回命中的技术栈标签（无标志返回空）。
func detectStack(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
	}
	for _, m := range buildMarkers {
		if names[m.File] {
			return m.Stack
		}
	}
	return ""
}

func hasDotGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func isProjectDir(dir string) bool {
	return hasDotGit(dir) || detectStack(dir) != ""
}

// ExpandPath 展开 ~ / ~/ 前缀并转绝对路径（路径以服务端视角为准）。
func ExpandPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", os.ErrInvalid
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

// DiscoverRepos 探查 root：root 本身是项目目录 → 仅返回它（IsRoot=true）；
// 否则按 maxDepth 递归枚举子目录中的项目目录（1 = 只看一级子目录）。
// 已识别为项目的目录不再下钻（monorepo 内层包不重复登记）；无权限/损坏的
// 子树静默跳过。
func DiscoverRepos(root string, maxDepth int) ([]DiscoveredRepo, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if maxDepth < 1 {
		maxDepth = 1
	}
	if isProjectDir(abs) {
		item, err := inspectRepo(abs, true)
		if err != nil {
			return nil, err
		}
		return []DiscoveredRepo{item}, nil
	}
	out := []DiscoveredRepo{}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return // 子目录不可读：静默跳过（root 已在入口校验）
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || skipDescend[e.Name()] {
				continue
			}
			sub := filepath.Join(dir, e.Name())
			if isProjectDir(sub) {
				if item, err := inspectRepo(sub, false); err == nil {
					out = append(out, item)
				}
				continue // 项目目录不再下钻
			}
			if depth < maxDepth {
				walk(sub, depth+1)
			}
			if len(out) >= MaxDiscover {
				return
			}
		}
	}
	walk(abs, 1)
	return out, nil
}

// inspectRepo 读单个项目目录的元数据：git 部分（remote/HEAD/最近提交）在
// 非 git 目录上整体跳过、字段留空；技术栈标签始终尝试。
func inspectRepo(path string, isRoot bool) (DiscoveredRepo, error) {
	item := DiscoveredRepo{Name: filepath.Base(path), Path: path, IsRoot: isRoot, Stack: detectStack(path)}
	repo, err := git.PlainOpen(path)
	if err != nil {
		return item, nil // 非 git 项目目录（仅构建标志）
	}
	item.HasGit = true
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
