// plugins.go implements pre-execution plugin materialization: market/git plugins are cloned at the pinned rev
// and checked out into <pluginsDir>/<name>@<rev>; local plugins are validated in place; compatible with the
// Claude Code / MindForge marketplace directory layout (.claude-plugin/plugin.json + skills/).
package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sentia/internal/gitutil"
	"sentia/internal/model"
)

// local git identity written into materialized plugin repos (so checkout/commits still work
// in environments without a global identity).
const (
	agentGitUser  = "sentia-agent"
	agentGitEmail = "agent@sentia.local"
)

// MaterializedPlugin is a plugin already in place, ready to inject into an executor.
type MaterializedPlugin struct {
	Name string // plugin name
	Rev  string // pinned rev (market/git items; usually empty for local)
	Path string // absolute path of the plugin directory (materialized dir for market/git, original path for local)
}

// MaterializePlugins materializes items one by one under pluginsDir and validates plugin.json:
//   - market/git items: target <pluginsDir>/<name>@<rev>; if the target exists with plugin.json
//     in place, the clone is skipped (idempotent); otherwise CloneOrPull (shallow; no auth when the token
//     is empty; the URL is resolved by the caller from RegistryID and passed via PluginItem.GitURL) -> write a local
//     git identity → shell git checkout rev.
//   - local items: not copied; the local directory pointed to by GitURL is validated directly.
//
// Any plugin failing fails the whole call (the error carries the plugin name). The materializer queries no DB;
// registry resolution is done by the caller (T7 runner / T9 handler).
//
// Caller premise: materializations into the same pluginsDir must be serial (v1 is guaranteed by a single
// runner executing tasks serially); concurrent callers must add their own locking.
func MaterializePlugins(pluginsDir string, items []model.PluginItem) ([]MaterializedPlugin, error) {
	out := make([]MaterializedPlugin, 0, len(items))
	for _, it := range items {
		p, err := materializeOne(pluginsDir, it)
		if err != nil {
			return nil, &MaterializeError{Plugin: it.Name, Err: err}
		}
		out = append(out, p)
	}
	return out, nil
}

// materializeOne materializes a single plugin item.
func materializeOne(pluginsDir string, it model.PluginItem) (MaterializedPlugin, error) {
	if it.Name == "" {
		return MaterializedPlugin{}, fmt.Errorf("plugin entry missing name, cannot materialize")
	}
	if err := safePathSegment(it.Name); err != nil {
		return MaterializedPlugin{}, fmt.Errorf("plugin %s has invalid name: %w", it.Name, err)
	}

	switch it.SourceType {
	case "local":
		if it.GitURL == "" {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s missing local path (GitURL required for local entries)", it.Name)
		}
		if err := ValidatePluginDir(it.GitURL); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s verification failed: %w", it.Name, err)
		}
		return MaterializedPlugin{Name: it.Name, Rev: it.Rev, Path: it.GitURL}, nil

	case "market", "git":
		if it.GitURL == "" {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s missing GitURL (required for %s entries, expected to be resolved by registry)", it.Name, it.SourceType)
		}
		if it.Rev == "" {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s missing rev pin, cannot materialize", it.Name)
		}
		if err := safePathSegment(it.Rev); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s has invalid rev %s: %w", it.Name, it.Rev, err)
		}

		target := filepath.Join(pluginsDir, fmt.Sprintf("%s@%s", it.Name, it.Rev))
		if fi, err := os.Stat(target); err == nil && fi.IsDir() && ValidatePluginDir(target) == nil {
			// already materialized with plugin.json in place: skip the clone, staying idempotent.
			return MaterializedPlugin{Name: it.Name, Rev: it.Rev, Path: target}, nil
		}

		if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to create directory %s: %w", it.Name, pluginsDir, err)
		}
		// shallow clone/pull (pure go-git); token semantics ride on the URL side, pass empty here.
		if err := gitutil.CloneOrPull(target, it.GitURL, ""); err != nil {
			// a failed clone/pull leaves a broken repo (or a bad leftover directory) at target;
			// the next retry takes the pull branch, PlainOpen errors, no self-healing — clear the residue so the
			// next attempt starts from a clean clone. Only the target of this failed materialization is cleared;
			// idempotent skips and successful directories never take this path.
			if rmErr := os.RemoveAll(target); rmErr != nil {
				return MaterializedPlugin{}, fmt.Errorf("plugin %s clone failed: %w (cleanup of leftover directory %s also failed: %v)", it.Name, err, target, rmErr)
			}
			return MaterializedPlugin{}, fmt.Errorf("plugin %s clone failed: %w", it.Name, err)
		}
		// environments without a global identity need a local config for checkout/subsequent commits.
		if _, err := runGit(target, "config", "user.name", agentGitUser); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to set git identity: %w", it.Name, err)
		}
		if _, err := runGit(target, "config", "user.email", agentGitEmail); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to set git identity: %w", it.Name, err)
		}
		// check out the pinned rev (commit hash / tag / branch).
		if _, err := runGit(target, "checkout", it.Rev); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s failed to checkout rev %s: %w", it.Name, it.Rev, err)
		}
		if err := ValidatePluginDir(target); err != nil {
			return MaterializedPlugin{}, fmt.Errorf("plugin %s verification failed: %w", it.Name, err)
		}
		return MaterializedPlugin{Name: it.Name, Rev: it.Rev, Path: target}, nil

	default:
		return MaterializedPlugin{}, fmt.Errorf("plugin %s source type %q unsupported (must be market|git|local)", it.Name, it.SourceType)
	}
}

// MaterializeError names the plugin a materialization failed for (the runner keys its
// superpowers degradation on this type, not on error text).
type MaterializeError struct {
	Plugin string
	Err    error
}

func (e *MaterializeError) Error() string { return fmt.Sprintf("plugin %s: %v", e.Plugin, e.Err) }
func (e *MaterializeError) Unwrap() error { return e.Err }

// safePathSegment rejects segments containing path separators or "." / "..", preventing a plugin name/rev
// from escaping pluginsDir (name@rev is concatenated straight into the path).
func safePathSegment(seg string) error {
	if seg == "." || seg == ".." || strings.ContainsAny(seg, `/\`) {
		return fmt.Errorf("%q is not usable as a path segment", seg)
	}
	return nil
}

// ValidatePluginDir checks the directory is a valid Claude Code / MindForge plugin:
// .claude-plugin/plugin.json exists, the JSON parses, and name is non-empty.
func ValidatePluginDir(path string) error {
	manifestPath := filepath.Join(path, ".claude-plugin", "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", manifestPath, err)
	}
	var manifest struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("failed to parse %s: %w", manifestPath, err)
	}
	if manifest.Name == "" {
		return fmt.Errorf("%s missing non-empty name", manifestPath)
	}
	return nil
}
