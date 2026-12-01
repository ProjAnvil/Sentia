package kb

import (
	"fmt"
	"path/filepath"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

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
