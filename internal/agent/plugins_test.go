package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sentia/internal/model"
)

// pluginFixture describes a local bare remote repo usable as a plugin source.
type pluginFixture struct {
	remote string // bare remote path (the URL for CloneOrPull)
	head   string // initial commit hash (the tag points to it)
	tag    string // initial tag name (v1.0.0)
	work   string // working copy (for tests to append commits to the remote)
}

// newPluginFixture builds the plugin source repo: bare remote + working copy, contents including
// .claude-plugin/plugin.json (omitted when withManifest=false) + skills/<name>/SKILL.md
// + hooks/pre-commit.sh; tags v1.0.0 then pushes. Skipped under testing.Short().
func newPluginFixture(t *testing.T, name string, withManifest bool) *pluginFixture {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping: requires system git (use -short to skip)")
	}
	tmp := t.TempDir()
	fx := &pluginFixture{
		remote: filepath.Join(tmp, name+".git"),
		work:   filepath.Join(tmp, name),
		tag:    "v1.0.0",
	}
	runTestGit(t, "", "init", "--bare", fx.remote)
	runTestGit(t, "", "clone", fx.remote, fx.work)
	runTestGit(t, fx.work, "config", "user.email", "plugin@sentia.local")
	runTestGit(t, fx.work, "config", "user.name", "Plugin Fixture")

	if withManifest {
		manifest := fmt.Sprintf(`{"name":%q,"description":"fixture plugin","version":"1.0.0","author":"sentia"}`, name)
		if err := os.MkdirAll(filepath.Join(fx.work, ".claude-plugin"), 0o755); err != nil {
			t.Fatalf("mkdir .claude-plugin: %v", err)
		}
		if err := os.WriteFile(filepath.Join(fx.work, ".claude-plugin", "plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatalf("write plugin.json: %v", err)
		}
	}
	skillDir := filepath.Join(fx.work, "skills", name+"-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir skills: %v", err)
	}
	skillMd := "---\nname: " + name + "-skill\ndescription: fixture skill\n---\n\n# " + name + " skill\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMd), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(fx.work, "hooks"), 0o755); err != nil {
		t.Fatalf("mkdir hooks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fx.work, "hooks", "pre-commit.sh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write hook: %v", err)
	}

	runTestGit(t, fx.work, "add", "-A")
	runTestGit(t, fx.work, "commit", "-m", "plugin init")
	runTestGit(t, fx.work, "tag", fx.tag)
	runTestGit(t, fx.work, "push", "origin", "HEAD", "--tags")
	fx.head = strings.TrimSpace(runTestGit(t, fx.work, "rev-parse", "HEAD"))
	return fx
}

// writeLocalPlugin writes a valid local plugin directory under dir (plugin.json + skills).
func writeLocalPlugin(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".claude-plugin"), 0o755); err != nil {
		t.Fatalf("mkdir .claude-plugin: %v", err)
	}
	manifest := fmt.Sprintf(`{"name":%q,"version":"1.0.0"}`, name)
	if err := os.WriteFile(filepath.Join(dir, ".claude-plugin", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", name+"-skill"), 0o755); err != nil {
		t.Fatalf("mkdir skills: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skills", name+"-skill", "SKILL.md"), []byte("---\nname: x\n---\n"), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}
}

func TestMaterializePlugins(t *testing.T) {
	tmp := t.TempDir()
	pluginsDir := filepath.Join(tmp, "plugins")

	fxGit := newPluginFixture(t, "alpha", true)   // rev=commit hash
	fxMarket := newPluginFixture(t, "beta", true) // rev=tag
	localDir := filepath.Join(tmp, "local-gamma")
	writeLocalPlugin(t, localDir, "gamma")

	items := []model.PluginItem{
		{Name: "alpha", SourceType: "git", Rev: fxGit.head, GitURL: fxGit.remote},
		{Name: "beta", SourceType: "market", Rev: fxMarket.tag, GitURL: fxMarket.remote},
		{Name: "gamma", SourceType: "local", GitURL: localDir},
	}

	got, err := MaterializePlugins(pluginsDir, items)
	if err != nil {
		t.Fatalf("MaterializePlugins: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d plugins (%+v), want 3", len(got), got)
	}

	// alpha (git, rev=commit hash): path <pluginsDir>/alpha@<rev>, HEAD is the pin.
	alphaPath := filepath.Join(pluginsDir, "alpha@"+fxGit.head)
	if got[0].Name != "alpha" || got[0].Rev != fxGit.head || got[0].Path != alphaPath {
		t.Errorf("alpha = %+v, want {alpha %s %s}", got[0], fxGit.head, alphaPath)
	}
	if fi, err := os.Stat(filepath.Join(alphaPath, ".claude-plugin", "plugin.json")); err != nil || fi.IsDir() {
		t.Errorf("alpha plugin.json missing at %s: %v", alphaPath, err)
	}
	if head, err := HeadOf(alphaPath); err != nil {
		t.Fatalf("HeadOf(alpha): %v", err)
	} else if head != fxGit.head {
		t.Errorf("alpha HEAD = %s, want pinned rev %s", head, fxGit.head)
	}
	if _, err := os.Stat(filepath.Join(alphaPath, "skills", "alpha-skill", "SKILL.md")); err != nil {
		t.Errorf("alpha SKILL.md missing: %v", err)
	}

	// beta (market, rev=tag): path contains the tag name, HEAD is the commit the tag points to.
	betaPath := filepath.Join(pluginsDir, "beta@"+fxMarket.tag)
	if got[1].Name != "beta" || got[1].Rev != fxMarket.tag || got[1].Path != betaPath {
		t.Errorf("beta = %+v, want {beta %s %s}", got[1], fxMarket.tag, betaPath)
	}
	if head, err := HeadOf(betaPath); err != nil {
		t.Fatalf("HeadOf(beta): %v", err)
	} else if head != fxMarket.head {
		t.Errorf("beta HEAD = %s, want tag target %s", head, fxMarket.head)
	}

	// gamma (local): the path is the local directory itself — no copy, no clone.
	if got[2].Name != "gamma" || got[2].Path != localDir {
		t.Errorf("gamma = %+v, want {gamma %s %s}", got[2], localDir, localDir)
	}
	if _, err := os.Stat(filepath.Join(localDir, ".claude-plugin", "plugin.json")); err != nil {
		t.Errorf("gamma plugin.json missing: %v", err)
	}

	// The cloned repo must carry a local git identity (needed to commit in an environment without a global identity).
	if v := strings.TrimSpace(runTestGit(t, alphaPath, "config", "user.name")); v != "sentia-agent" {
		t.Errorf("alpha user.name = %q, want sentia-agent", v)
	}
	if v := strings.TrimSpace(runTestGit(t, alphaPath, "config", "user.email")); v != "agent@sentia.local" {
		t.Errorf("alpha user.email = %q, want agent@sentia.local", v)
	}
}

func TestMaterializeIdempotent(t *testing.T) {
	tmp := t.TempDir()
	pluginsDir := filepath.Join(tmp, "plugins")
	fx := newPluginFixture(t, "alpha", true)

	items := []model.PluginItem{{Name: "alpha", SourceType: "git", Rev: fx.head, GitURL: fx.remote}}
	first, err := MaterializePlugins(pluginsDir, items)
	if err != nil {
		t.Fatalf("first MaterializePlugins: %v", err)
	}
	target := first[0].Path
	fi1, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat %s: %v", target, err)
	}

	// The remote advances by one commit; if the second materialization re-clones/pulls, both HEAD and mtime change.
	if err := os.WriteFile(filepath.Join(fx.work, "README.md"), []byte("v2\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runTestGit(t, fx.work, "add", "-A")
	runTestGit(t, fx.work, "commit", "-m", "advance remote")
	runTestGit(t, fx.work, "push", "origin", "HEAD")

	second, err := MaterializePlugins(pluginsDir, items)
	if err != nil {
		t.Fatalf("second MaterializePlugins: %v", err)
	}
	if len(second) != 1 || second[0].Path != target {
		t.Fatalf("second = %+v, want path %s", second, target)
	}
	if head, err := HeadOf(target); err != nil {
		t.Fatalf("HeadOf: %v", err)
	} else if head != fx.head {
		t.Errorf("materialized HEAD advanced to %s, want pinned %s (re-cloned/pulled)", head, fx.head)
	}
	fi2, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat %s again: %v", target, err)
	}
	if !fi1.ModTime().Equal(fi2.ModTime()) {
		t.Errorf("target dir mtime changed: %v -> %v (suspected re-clone)", fi1.ModTime(), fi2.ModTime())
	}
}

func TestMaterializeBadPlugin(t *testing.T) {
	tmp := t.TempDir()
	pluginsDir := filepath.Join(tmp, "plugins")

	// Git repo exists but has no .claude-plugin/plugin.json: the error must contain the plugin name.
	fxNoManifest := newPluginFixture(t, "broken", false)
	_, err := MaterializePlugins(pluginsDir, []model.PluginItem{
		{Name: "broken", SourceType: "git", Rev: fxNoManifest.head, GitURL: fxNoManifest.remote},
	})
	if err == nil {
		t.Fatal("MaterializePlugins(no plugin.json) = nil, want error")
	}
	if !strings.Contains(err.Error(), "broken") {
		t.Errorf("error should mention plugin name %q: %s", "broken", err)
	}

	// The local directory has no plugin.json: the error contains the plugin name.
	badLocal := filepath.Join(tmp, "bad-local")
	if err := os.MkdirAll(badLocal, 0o755); err != nil {
		t.Fatalf("mkdir bad-local: %v", err)
	}
	_, err = MaterializePlugins(pluginsDir, []model.PluginItem{
		{Name: "gamma", SourceType: "local", GitURL: badLocal},
	})
	if err == nil {
		t.Fatal("MaterializePlugins(local without plugin.json) = nil, want error")
	}
	if !strings.Contains(err.Error(), "gamma") {
		t.Errorf("error should mention plugin name %q: %s", "gamma", err)
	}

	// Nonexistent rev: the error contains the plugin name and the rev.
	fxGood := newPluginFixture(t, "good", true)
	const badRev = "no-such-rev-xyz"
	_, err = MaterializePlugins(pluginsDir, []model.PluginItem{
		{Name: "good", SourceType: "git", Rev: badRev, GitURL: fxGood.remote},
	})
	if err == nil {
		t.Fatal("MaterializePlugins(bad rev) = nil, want error")
	}
	if !strings.Contains(err.Error(), "good") || !strings.Contains(err.Error(), badRev) {
		t.Errorf("error should mention plugin %q and rev %q: %s", "good", badRev, err)
	}

	// market/git entry missing GitURL: the error contains the plugin name.
	_, err = MaterializePlugins(pluginsDir, []model.PluginItem{
		{Name: "orphan", SourceType: "market", Rev: "abc1234"},
	})
	if err == nil {
		t.Fatal("MaterializePlugins(missing GitURL) = nil, want error")
	}
	if !strings.Contains(err.Error(), "orphan") {
		t.Errorf("error should mention plugin name %q: %s", "orphan", err)
	}
}

func TestMaterializeCleansResidueOnCloneFailure(t *testing.T) {
	tmp := t.TempDir()
	pluginsDir := filepath.Join(tmp, "plugins")
	fx := newPluginFixture(t, "alpha", true)

	// Artificially break the target directory: non-git content so that when CloneOrPull takes the pull branch,
	// PlainOpen fails (equivalent to a broken repo left behind by a clone interrupted mid-way).
	target := filepath.Join(pluginsDir, "alpha@"+fx.head)
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("mkdir residue: %v", err)
	}
	if err := os.WriteFile(filepath.Join(target, "junk.txt"), []byte("not a repo\n"), 0o644); err != nil {
		t.Fatalf("write junk: %v", err)
	}

	items := []model.PluginItem{{Name: "alpha", SourceType: "git", Rev: fx.head, GitURL: fx.remote}}

	// First call: error (with the plugin name) and the residual directory cleaned up — self-healing works.
	_, err := MaterializePlugins(pluginsDir, items)
	if err == nil {
		t.Fatal("MaterializePlugins(bad residue) = nil, want error")
	}
	if !strings.Contains(err.Error(), "alpha") {
		t.Errorf("error should mention plugin name %q: %s", "alpha", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("residue dir %s not cleaned after failed materialize: %v", target, err)
	}

	// Second call (remote healthy): starts from a clean clone and should succeed.
	got, err := MaterializePlugins(pluginsDir, items)
	if err != nil {
		t.Fatalf("retry MaterializePlugins: %v", err)
	}
	if len(got) != 1 || got[0].Path != target {
		t.Fatalf("retry = %+v, want path %s", got, target)
	}
	if err := ValidatePluginDir(target); err != nil {
		t.Errorf("retry left invalid plugin dir: %v", err)
	}
	if head, err := HeadOf(target); err != nil {
		t.Fatalf("HeadOf: %v", err)
	} else if head != fx.head {
		t.Errorf("retry HEAD = %s, want pinned %s", head, fx.head)
	}
}

func TestValidatePluginDir(t *testing.T) {
	tmp := t.TempDir()

	valid := filepath.Join(tmp, "valid")
	writeLocalPlugin(t, valid, "valid")

	noManifest := filepath.Join(tmp, "no-manifest")
	if err := os.MkdirAll(noManifest, 0o755); err != nil {
		t.Fatalf("mkdir no-manifest: %v", err)
	}

	badJSON := filepath.Join(tmp, "bad-json")
	if err := os.MkdirAll(filepath.Join(badJSON, ".claude-plugin"), 0o755); err != nil {
		t.Fatalf("mkdir bad-json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(badJSON, ".claude-plugin", "plugin.json"), []byte("not-json{"), 0o644); err != nil {
		t.Fatalf("write bad plugin.json: %v", err)
	}

	emptyName := filepath.Join(tmp, "empty-name")
	if err := os.MkdirAll(filepath.Join(emptyName, ".claude-plugin"), 0o755); err != nil {
		t.Fatalf("mkdir empty-name: %v", err)
	}
	if err := os.WriteFile(filepath.Join(emptyName, ".claude-plugin", "plugin.json"), []byte(`{"version":"1.0.0"}`), 0o644); err != nil {
		t.Fatalf("write nameless plugin.json: %v", err)
	}

	tests := []struct {
		name    string
		dir     string
		wantErr bool
	}{
		{"valid", valid, false},
		{"missing dir", filepath.Join(tmp, "missing"), true},
		{"no plugin.json", noManifest, true},
		{"invalid json", badJSON, true},
		{"empty name", emptyName, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePluginDir(tt.dir)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePluginDir(%s) = %v, wantErr %v", tt.dir, err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), ".claude-plugin") {
				t.Errorf("error should mention plugin.json path: %s", err)
			}
		})
	}
}
