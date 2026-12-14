package server

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"sentia/internal/gitutil"
	"sentia/internal/model"
)

type kbDiscoverResponse struct {
	Candidates []kbDiscoverCandidate `json:"candidates"`
}

func realPathForTest(t *testing.T, path string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolve %s: %v", path, err)
	}
	return real
}

func kbAssertNoIndexFile(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && entry.Name() == ".kbvec" {
			t.Errorf("discovery created an index file: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
}

func TestSCVDiscoverCandidates(t *testing.T) {
	storage := t.TempDir()
	s, _, _, token := designTestApp(t)
	s.DataDir = storage
	if err := s.St.SetSetting("storage.dataDir", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	homeSCV := filepath.Join(home, ".scv")
	homeAnalysis := filepath.Join(homeSCV, "analysis")
	storageAnalysis := filepath.Join(storage, "scv", "analysis")
	for _, dir := range []string{homeAnalysis, filepath.Join(homeSCV, "repos"), storageAnalysis} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	config := `{"output_dir":"` + homeAnalysis + `/./"}`
	if err := os.WriteFile(filepath.Join(homeSCV, "config.json"), []byte(config), 0o644); err != nil {
		t.Fatalf("write scv config: %v", err)
	}

	code, raw := designReq(t, s.Handler(), token, "GET", "/api/kb/discover", nil)
	if code != 200 {
		t.Fatalf("discover = %d %s", code, raw)
	}
	var resp kbDiscoverResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("decode discover response: %v (%s)", err, raw)
	}
	byPath := map[string]string{}
	for _, c := range resp.Candidates {
		byPath[c.Path] = c.Source
	}
	if len(resp.Candidates) != 2 {
		t.Fatalf("candidates = %+v, want exactly two distinct paths", resp.Candidates)
	}
	if byPath[realPathForTest(t, homeAnalysis)] != "home" {
		t.Fatalf("home analysis candidate missing: %+v", resp.Candidates)
	}
	if byPath[realPathForTest(t, storageAnalysis)] != "storage" {
		t.Fatalf("storage analysis candidate missing: %+v", resp.Candidates)
	}
	kbAssertNoIndexFile(t, storage)
	kbAssertNoIndexFile(t, home)
}

func TestSCVDiscoverFallbackAndRepos(t *testing.T) {
	storage := t.TempDir()
	s, st, app, token := designTestApp(t)
	s.DataDir = storage
	home := t.TempDir()
	t.Setenv("HOME", home)
	homeSCV := filepath.Join(home, ".scv")
	homeRepos := filepath.Join(homeSCV, "repos")
	storageSCV := filepath.Join(storage, "scv")
	storageRepos := filepath.Join(storageSCV, "repos")
	for _, dir := range []string{filepath.Join(homeSCV, "analysis"), homeRepos,
		filepath.Join(storageSCV, "analysis"), storageRepos} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	alphaPath := newGitFixture(t)
	if err := os.Symlink(alphaPath, filepath.Join(homeRepos, "alpha")); err != nil {
		t.Fatalf("link git fixture: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRepos, "beta"), 0o755); err != nil {
		t.Fatal(err)
	}

	project := &model.Project{Name: "scv-discover"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRepo(&model.Repo{ProjectID: project.ID, Name: "alpha", URL: alphaPath}, ""); err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, token, "GET", "/api/repos/scv", nil)
	if code != 200 {
		t.Fatalf("repos/scv = %d %s", code, raw)
	}
	var resp kbSCVResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("decode repos/scv: %v (%s)", err, raw)
	}
	if len(resp.Sources) != 2 || resp.Home != realPathForTest(t, homeSCV) ||
		resp.Analysis != realPathForTest(t, filepath.Join(homeSCV, "analysis")) {
		t.Fatalf("unexpected SCV layout: %+v", resp)
	}
	var homeReposView, storageReposView []kbSCVRepo
	for _, src := range resp.Sources {
		if src.ReposDir == realPathForTest(t, homeRepos) {
			homeReposView = src.Repos
		}
		if src.ReposDir == realPathForTest(t, storageRepos) {
			storageReposView = src.Repos
		}
	}
	if len(homeReposView) != 1 || homeReposView[0].Name != "alpha" || !homeReposView[0].Added {
		t.Fatalf("home repo entries = %+v, want added alpha", homeReposView)
	}
	wantHead, err := gitutil.HeadHash(alphaPath)
	if err != nil {
		t.Fatalf("fixture HEAD: %v", err)
	}
	if homeReposView[0].Head != wantHead {
		t.Fatalf("repo HEAD = %q, want %q", homeReposView[0].Head, wantHead)
	}
	if len(storageReposView) != 1 || storageReposView[0].Name != "beta" || storageReposView[0].Added {
		t.Fatalf("storage repo entries = %+v, want unadded beta", storageReposView)
	}
	kbAssertNoIndexFile(t, storage)
	kbAssertNoIndexFile(t, home)
}
