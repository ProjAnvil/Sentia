package kb

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

func TestResolveKBForProjectResolvesDocsAndBasesByProject(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/resolve-id.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	first := &model.Project{Key: "P0001", Name: "First"}
	second := &model.Project{Key: "P0002", Name: "Second"}
	for _, p := range []*model.Project{first, second} {
		if err := st.CreateProject(p); err != nil {
			t.Fatalf("CreateProject: %v", err)
		}
	}
	rootOf := func(key string) string { return filepath.Join(t.TempDir(), "kb", key) }
	if _, err := KBsForProject(st, rootOf, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := KBsForProject(st, rootOf, second.ID); err != nil {
		t.Fatal(err)
	}
	base, err := st.AddKBBase(first.ID, "manual", t.TempDir(), "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	otherBase, err := st.AddKBBase(second.ID, "other", t.TempDir(), "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	docsFirst, err := st.GetOrCreateKBIndex(filepath.Join(rootOf(first.Key), "docs"), first.ID, "docs")
	if err != nil {
		t.Fatal(err)
	}

	docs, row, err := ResolveKBForProject(st, first.ID, -docsFirst.ID)
	if err != nil {
		t.Fatalf("resolve docs id: %v", err)
	}
	if docs.ID != "docs" || row.ID != docsFirst.ID || row.RootProjectID != first.ID {
		t.Fatalf("docs resolution = %+v row=%+v, want p1's docs index", docs, row)
	}
	real, row, err := ResolveKBForProject(st, first.ID, base.ID)
	if err != nil {
		t.Fatalf("resolve base id: %v", err)
	}
	if real.ID != fmt.Sprintf("base-%d", base.ID) || row.ID != base.IndexID {
		t.Fatalf("base resolution = %+v row=%+v, want p1's base index", real, row)
	}
	if _, _, err := ResolveKBForProject(st, second.ID, -docsFirst.ID); err == nil {
		t.Fatal("another project must not resolve p1's docs pseudo-base id")
	}
	if _, _, err := ResolveKBForProject(st, first.ID, otherBase.ID); err == nil {
		t.Fatal("another project's base id must not resolve in p1")
	}
	if _, _, err := ResolveKBForProject(st, first.ID, 0); err == nil {
		t.Fatal("zero id must be rejected")
	}
}

func TestResolveKBsForProject(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/resolve.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	project := &model.Project{Key: "P0001", Name: "Resolve Project"}
	if err := st.CreateProject(project); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	other := &model.Project{Key: "P0002", Name: "Other Project"}
	if err := st.CreateProject(other); err != nil {
		t.Fatalf("CreateProject other: %v", err)
	}

	storageBase := t.TempDir()
	storage, err := filepath.EvalSymlinks(storageBase)
	if err != nil {
		t.Fatalf("resolve storage: %v", err)
	}
	rootOf := func(key string) string { return filepath.Join(storage, "kb", key) }
	shared, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve shared root: %v", err)
	}
	first, err := st.AddKBBase(project.ID, "scv-a", shared, "scv", 1)
	if err != nil {
		t.Fatalf("AddKBBase first: %v", err)
	}
	second, err := st.AddKBBase(project.ID, "scv-b", shared, "scv", 1)
	if err != nil {
		t.Fatalf("AddKBBase second: %v", err)
	}
	if _, err := st.AddKBBase(other.ID, "scv-other", t.TempDir(), "scv", 2); err != nil {
		t.Fatalf("AddKBBase other project: %v", err)
	}

	kbs, err := KBsForProject(st, rootOf, project.ID)
	if err != nil {
		t.Fatalf("KBsForProject: %v", err)
	}
	if len(kbs) != 3 {
		t.Fatalf("KBs = %+v, want docs plus two bases", kbs)
	}

	wantDocsRoot := filepath.Join(rootOf(project.Key), "docs")
	if kbs[0].ID != "docs" || kbs[0].Root != wantDocsRoot {
		t.Fatalf("docs KB = %+v, want id=docs root=%s", kbs[0], wantDocsRoot)
	}
	if kbs[0].IndexPath != filepath.Join(wantDocsRoot, ".kbvec") {
		t.Fatalf("docs index path = %q, want <root>/.kbvec", kbs[0].IndexPath)
	}
	for i, base := range []model.KBBase{first, second} {
		kb := kbs[i+1]
		wantID := fmt.Sprintf("base-%d", base.ID)
		if kb.ID != wantID {
			t.Fatalf("base KB %d id = %q, want %q", i, kb.ID, wantID)
		}
		if kb.Root != shared || kb.IndexPath != filepath.Join(shared, ".kbvec") {
			t.Fatalf("base KB %d = %+v, want shared root/index %s", i, kb, shared)
		}
	}
	if kbs[1].IndexPath != kbs[2].IndexPath {
		t.Fatalf("shared index must resolve to one path: %q vs %q", kbs[1].IndexPath, kbs[2].IndexPath)
	}

	otherKBs, err := KBsForProject(st, rootOf, other.ID)
	if err != nil {
		t.Fatalf("KBsForProject other: %v", err)
	}
	if len(otherKBs) != 2 || otherKBs[0].ID != "docs" || otherKBs[1].ID == "" {
		t.Fatalf("other project KBs = %+v, want docs plus its own base", otherKBs)
	}

	var docsIndex model.KBIndex
	if err := st.DB().Where("kind = ? AND root_project_id = ?", "docs", project.ID).
		First(&docsIndex).Error; err != nil {
		t.Fatalf("docs index row missing: %v", err)
	}
	if docsIndex.RootPath != wantDocsRoot {
		t.Fatalf("docs index root = %q, want %q", docsIndex.RootPath, wantDocsRoot)
	}
}

func TestKBsForProjectCreatesDocsRootOnFirstUse(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/docs-root.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	project := &model.Project{Key: "P0001", Name: "Fresh"}
	if err := st.CreateProject(project); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	storage := t.TempDir()
	rootOf := func(key string) string { return filepath.Join(storage, "kb", key) }
	docsRoot := filepath.Join(rootOf(project.Key), "docs")
	if _, err := os.Stat(docsRoot); !os.IsNotExist(err) {
		t.Fatalf("docs root must not exist before first resolve: %v", err)
	}

	kbs, err := KBsForProject(st, rootOf, project.ID)
	if err != nil {
		t.Fatalf("KBsForProject: %v", err)
	}
	if len(kbs) == 0 || kbs[0].ID != "docs" || kbs[0].Root != docsRoot {
		t.Fatalf("first KB = %+v, want docs at %s", kbs[0], docsRoot)
	}
	fi, err := os.Stat(docsRoot)
	if err != nil {
		t.Fatalf("docs root not created: %v", err)
	}
	if !fi.IsDir() {
		t.Fatalf("docs root %s is not a directory", docsRoot)
	}

	var docsIndex model.KBIndex
	if err := st.DB().Where("kind = ? AND root_project_id = ?", "docs", project.ID).First(&docsIndex).Error; err != nil {
		t.Fatalf("docs index row missing: %v", err)
	}
	if _, _, err := ResolveKBForProject(st, project.ID, -docsIndex.ID); err != nil {
		t.Fatalf("ResolveKBForProject docs: %v", err)
	}
}
