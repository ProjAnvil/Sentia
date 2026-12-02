package store

import (
	"errors"
	"path/filepath"
	"testing"

	"sentia/internal/model"
)

// newKBBaseStore opens a plain store with the KB tables migrated.
func newKBBaseStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/kb_bases.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestKBBaseSharedRoot(t *testing.T) {
	s := newKBBaseStore(t)
	root := t.TempDir()

	first, err := s.AddKBBase(11, "scv", root, "scv", 101)
	if err != nil {
		t.Fatalf("first AddKBBase: %v", err)
	}
	if first.ProjectID != 11 || first.Name != "scv" || first.Origin != "scv" || first.AddedBy != 101 {
		t.Fatalf("first base fields = %+v", first)
	}
	if first.IndexID <= 0 {
		t.Fatalf("first base must own an index row, got index_id=%d", first.IndexID)
	}

	second, err := s.AddKBBase(22, "shared-scv", root, "manual", 202)
	if err != nil {
		t.Fatalf("second AddKBBase: %v", err)
	}
	if second.IndexID != first.IndexID {
		t.Fatalf("shared root must reuse index %d, got %d", first.IndexID, second.IndexID)
	}

	var indexes []model.KBIndex
	if err := s.DB().Where("id IN ?", []int64{first.IndexID, second.IndexID}).Find(&indexes).Error; err != nil {
		t.Fatalf("query indexes: %v", err)
	}
	if len(indexes) != 1 {
		t.Fatalf("one root must have exactly one index row, got %d", len(indexes))
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatalf("resolve test root: %v", err)
	}
	if indexes[0].RootPath != realRoot {
		t.Fatalf("index root = %q, want real path %q", indexes[0].RootPath, realRoot)
	}
	if indexes[0].RootProjectID != 11 {
		t.Fatalf("config owner must be the first project (11), got %d", indexes[0].RootProjectID)
	}

	firstList, err := s.ListProjectKBBases(11)
	if err != nil {
		t.Fatalf("list project 11: %v", err)
	}
	if len(firstList) != 1 || firstList[0].ID != first.ID {
		t.Fatalf("project 11 list must contain only its own base, got %+v", firstList)
	}
	secondList, err := s.ListProjectKBBases(22)
	if err != nil {
		t.Fatalf("list project 22: %v", err)
	}
	if len(secondList) != 1 || secondList[0].ID != second.ID {
		t.Fatalf("project 22 list must contain only its own base, got %+v", secondList)
	}

	got, err := s.GetKBBase(22, second.ID)
	if err != nil || got.IndexID != first.IndexID {
		t.Fatalf("GetKBBase owner = %+v, %v", got, err)
	}
	if _, err := s.GetKBBase(11, second.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-project GetKBBase error = %v, want ErrNotFound", err)
	}

	if err := s.RemoveKBBase(22, second.ID); err != nil {
		t.Fatalf("RemoveKBBase: %v", err)
	}
	if _, err := s.GetKBBase(22, second.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed base still readable: %v", err)
	}
	if err := s.DB().Where("id = ?", first.IndexID).First(&model.KBIndex{}).Error; err != nil {
		t.Fatalf("removing one project's base must keep the shared index: %v", err)
	}
	if err := s.RemoveKBBase(22, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-project RemoveKBBase error = %v, want ErrNotFound", err)
	}
}

func TestKBBaseGetOrCreateIndex(t *testing.T) {
	s := newKBBaseStore(t)
	root := t.TempDir()

	created, err := s.GetOrCreateKBIndex(root, 33, "docs")
	if err != nil {
		t.Fatalf("create index: %v", err)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatalf("resolve test root: %v", err)
	}
	if created.Kind != "docs" || created.RootProjectID != 33 || created.RootPath != realRoot {
		t.Fatalf("created index = %+v, want root %q", created, realRoot)
	}
	if created.Status != "not_built" {
		t.Fatalf("new index status = %q, want not_built", created.Status)
	}
	again, err := s.GetOrCreateKBIndex(root, 44, "user")
	if err != nil {
		t.Fatalf("get index: %v", err)
	}
	if again.ID != created.ID || again.Kind != "docs" || again.RootProjectID != 33 {
		t.Fatalf("existing index must stay unchanged, got %+v", again)
	}

	var count int64
	if err := s.DB().Model(&model.KBIndex{}).Where("root_path = ?", created.RootPath).Count(&count).Error; err != nil {
		t.Fatalf("count indexes: %v", err)
	}
	if count != 1 {
		t.Fatalf("index rows = %d, want 1", count)
	}
}
