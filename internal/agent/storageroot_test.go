// storageroot_test.go: the runner's effective storage root (final review I1) — the
// storage.dataDir setting (non-empty absolute) must win over the startup DataDir, and
// remote-repo clones must land under <storageRoot>/repos/<id> with that path written
// back. After a server-side storage migration the two processes otherwise alternated
// the rows' local_path between the old and new roots on every scan.
package agent

import (
	"os"
	"path/filepath"
	"testing"

	"sentia/internal/model"
)

// TestRunnerStorageRootResolution: unset/empty/relative storage.dataDir falls back to
// the startup DataDir (a relative value would resolve against the process CWD — the
// filepath discipline rejects it); a non-empty absolute path wins.
func TestRunnerStorageRootResolution(t *testing.T) {
	st := openRunnerStore(t)
	r := NewRunner(st, nil, nil, "/startup/data")

	if got := r.storageRoot(); got != "/startup/data" {
		t.Fatalf("storageRoot() unset = %q, want the startup DataDir", got)
	}
	st.settings["storage.dataDir"] = "  "
	if got := r.storageRoot(); got != "/startup/data" {
		t.Fatalf("storageRoot() blank = %q, want the startup DataDir", got)
	}
	st.settings["storage.dataDir"] = "relative/root"
	if got := r.storageRoot(); got != "/startup/data" {
		t.Fatalf("storageRoot() relative = %q, want the startup DataDir (relative values are ignored)", got)
	}
	abs := t.TempDir()
	st.settings["storage.dataDir"] = abs
	if got := r.storageRoot(); got != abs {
		t.Fatalf("storageRoot() absolute = %q, want %q", got, abs)
	}
}

// TestRunnerRepoLocalPathHonorsStorageDataDir: a remote repo (the git fixture's bare
// repo behind a file:// URL — IsRemoteURL classifies it as remote, no network) clones
// under <storage.dataDir>/repos/<id> when the setting is set and under
// <DataDir>/repos/<id> otherwise, and UpdateRepoLocalPath records that same path — the
// server's repoLocalPath contract, so the rows never flip between roots.
func TestRunnerRepoLocalPathHonorsStorageDataDir(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: requires system git (use -short to skip)")
	}
	fx := newGitFixture(t)
	dataDir := t.TempDir()
	migratedRoot := t.TempDir()

	run := func(rootSetting string) (string, string) {
		t.Helper()
		st := openRunnerStore(t)
		if rootSetting != "" {
			st.settings["storage.dataDir"] = rootSetting
		}
		repo := &model.Repo{Name: "remote-svc", URL: "file://" + fx.remote}
		if err := st.db.Create(repo).Error; err != nil {
			t.Fatal(err)
		}
		r := NewRunner(st, nil, nil, dataDir)
		got, err := r.repoLocalPath(repo)
		if err != nil {
			t.Fatalf("repoLocalPath: %v", err)
		}
		var row model.Repo
		if err := st.db.First(&row, repo.ID).Error; err != nil {
			t.Fatal(err)
		}
		return got, row.LocalPath
	}

	wantDir := filepath.Join(dataDir, "repos", "1")
	got, written := run("")
	if got != wantDir || written != wantDir {
		t.Fatalf("unset setting: repoLocalPath = %q / local_path = %q, want both %q", got, written, wantDir)
	}
	if fi, err := os.Stat(filepath.Join(wantDir, ".git", "HEAD")); err != nil || fi.IsDir() {
		t.Fatalf("clone missing under the startup DataDir at %s: %v", wantDir, err)
	}

	wantDir = filepath.Join(migratedRoot, "repos", "1")
	got, written = run(migratedRoot)
	if got != wantDir || written != wantDir {
		t.Fatalf("storage.dataDir set: repoLocalPath = %q / local_path = %q, want both %q", got, written, wantDir)
	}
	if fi, err := os.Stat(filepath.Join(wantDir, ".git", "HEAD")); err != nil || fi.IsDir() {
		t.Fatalf("clone missing under the storage.dataDir root at %s: %v", wantDir, err)
	}
}
