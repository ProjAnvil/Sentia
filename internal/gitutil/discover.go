// discover.go: directory probing (scan onboarding P0/P1): given a local directory, identify project directories
// among itself or its children (.git or build-marker files) for preview-and-select batch registration. Read-only, nothing persisted.
package gitutil

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
)

// DiscoveredRepo is one project directory in the probe result (directory name + git/stack metadata).
type DiscoveredRepo struct {
	Name       string `json:"name"`        // directory name (prefills the repo name)
	Path       string `json:"path"`        // absolute path
	RemoteURL  string `json:"remote_url"`  // origin URL; empty = purely local repository
	Branch     string `json:"branch"`      // currently checked-out branch (empty for an empty repo / non-git)
	Head       string `json:"head"`        // HEAD hash (empty for an empty repo / non-git)
	LastCommit string `json:"last_commit"` // last commit time RFC3339 (nullable)
	IsRoot     bool   `json:"is_root"`     // true = the given directory itself is a project directory
	Stack      string `json:"stack"`       // stack tag (Go/Node/Gradle/Maven/uv; nullable)
	HasGit     bool   `json:"has_git"`     // false = identified by build markers only (not a git repository)
}

// MaxDiscover caps one probe, so mistaking a huge directory (e.g. /) for a root cannot drag the response down.
const MaxDiscover = 200

// buildMarkers: build-marker file -> stack tag, ordered by detection priority (package.json sits last —
// it is everywhere in doc sites/scaffolds). Non-git directories count as independent projects by these markers alone.
var buildMarkers = []struct{ File, Stack string }{
	{"uv.lock", "uv"},
	{"go.mod", "Go"},
	{"pom.xml", "Maven"},
	{"build.gradle", "Gradle"},
	{"build.gradle.kts", "Gradle"},
	{"package.json", "Node"},
}

// skipDescend: directory names not descended into during recursive probing (deps/build outputs: explosive in number and project-less).
var skipDescend = map[string]bool{
	"node_modules": true, "vendor": true, "venv": true, ".venv": true,
	"dist": true, "target": true, "build": true, "out": true,
}

// detectStack reads the first-level file names of a directory and returns the matched stack tag (empty when no marker).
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

// ExpandPath expands a ~ / ~/ prefix into an absolute path (paths are server-side).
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

// DiscoverRepos probes root: if root itself is a project directory, return just it (IsRoot=true);
// otherwise enumerate project directories among the children recursively up to maxDepth (1 = first-level children only).
// Directories already identified as projects are not descended into (inner monorepo packages are not double-registered);
// unreadable/corrupt subtrees are skipped silently.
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
			return // unreadable child: skip silently (root was validated at the entry)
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
				continue // project directory: do not descend further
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

// inspectRepo reads one project directory's metadata: the git part (remote/HEAD/last commit) is skipped
// wholesale on non-git directories with fields left empty; the stack tag is always attempted.
func inspectRepo(path string, isRoot bool) (DiscoveredRepo, error) {
	item := DiscoveredRepo{Name: filepath.Base(path), Path: path, IsRoot: isRoot, Stack: detectStack(path)}
	repo, err := git.PlainOpen(path)
	if err != nil {
		return item, nil // non-git project directory (build markers only)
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

// NormalizeRemote normalizes a remote URL for dedup (strips trailing / and the .git suffix).
func NormalizeRemote(u string) string {
	u = strings.TrimSpace(u)
	u = strings.TrimSuffix(u, "/")
	return strings.TrimSuffix(u, ".git")
}

// NormalizeLocalPath normalizes a local path (absolutized + best-effort symlink resolution) for dedup.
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
