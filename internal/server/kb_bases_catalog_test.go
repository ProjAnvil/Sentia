package server

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

// kbCatalogServiceStub records index enqueues for the manual index endpoint.
type kbCatalogServiceStub struct {
	rebuilds []int64
}

func (*kbCatalogServiceStub) Statuses(context.Context, int64, bool) ([]engine.KBStatus, error) {
	return nil, nil
}
func (*kbCatalogServiceStub) SyncNow(context.Context, int64) (kb.SyncResult, error) {
	return kb.SyncResult{}, nil
}
func (s *kbCatalogServiceStub) Rebuild(_ context.Context, _, kbID, _ int64) error {
	s.rebuilds = append(s.rebuilds, kbID)
	return nil
}

// TestKBBasesListEndpoint pins the read side the management page needs: a
// project-scoped list behind feature:read, with no writes and no index work.
func TestKBBasesListEndpoint(t *testing.T) {
	s, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p1 := &model.Project{Name: "kb-list-1"}
	p2 := &model.Project{Name: "kb-list-2"}
	for _, p := range []*model.Project{p1, p2} {
		if err := st.CreateProject(p); err != nil {
			t.Fatal(err)
		}
	}
	first, err := st.AddKBBase(p1.ID, "first", t.TempDir(), "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKBBase(p2.ID, "other", t.TempDir(), "manual", 1); err != nil {
		t.Fatal(err)
	}
	_ = first

	code, raw := designReq(t, app, admin, "GET", fmt.Sprintf("/api/kb/bases?project_id=%d", p1.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/kb/bases = %d %s", code, raw)
	}
	var rows []struct {
		model.KBBase
		Root   string `json:"root"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("decode bases: %v (%s)", err, raw)
	}
	if len(rows) != 2 {
		t.Fatalf("bases = %+v, want the docs pseudo-base plus p1's first", rows)
	}
	byKind := map[string]struct {
		model.KBBase
		Root   string `json:"root"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
	}{}
	for _, row := range rows {
		kind := row.Kind
		if kind == "" {
			kind = "user"
		}
		byKind[kind] = row
	}
	if row := byKind["user"]; row.Name != "first" || row.ProjectID != p1.ID || row.Root == "" {
		t.Fatalf("manual base = %+v, want p1's first with a root", row)
	}
	docs := byKind["docs"]
	if docs.ID == 0 || docs.ProjectID != p1.ID || docs.Root == "" || docs.Status != "not_built" {
		t.Fatalf("docs pseudo-base = %+v, want an addressable not-built row scoped to p1", docs)
	}

	if code, raw := designReq(t, app, admin, "GET", "/api/kb/bases", nil); code != fiber.StatusBadRequest {
		t.Fatalf("GET without project_id = %d %s, want 400", code, raw)
	}

	// A plain member with feature:read sees the same list; discovery remains read-only.
	reader := materialsProjectMember(t, st, "kb-list-reader@test.local", "product", p1.ID)
	if code, raw := designReq(t, app, reader, "GET", fmt.Sprintf("/api/kb/bases?project_id=%d", p1.ID), nil); code != fiber.StatusOK {
		t.Fatalf("reader GET /api/kb/bases = %d %s", code, raw)
	}
	_ = s
}

// TestKBIndexEndpoint pins the initial-build action: kb:write, explicit kb_id,
// project ownership, one enqueue and a distinct audit verb.
func TestKBIndexEndpoint(t *testing.T) {
	s, st, app, admin := designTestApp(t)
	stub := &kbCatalogServiceStub{}
	s.KB = stub
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "kb-index"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	base, err := st.AddKBBase(p.ID, "index-me", t.TempDir(), "manual", 1)
	if err != nil {
		t.Fatal(err)
	}
	other := &model.Project{Name: "kb-index-other"}
	if err := st.CreateProject(other); err != nil {
		t.Fatal(err)
	}

	payload := map[string]any{"project_id": p.ID, "kb_id": base.ID}
	code, raw := designReq(t, app, admin, "POST", "/api/kb/index", payload)
	if code != fiber.StatusOK {
		t.Fatalf("POST /api/kb/index = %d %s", code, raw)
	}
	if len(stub.rebuilds) != 1 || stub.rebuilds[0] != base.ID {
		t.Fatalf("enqueued rebuilds = %v, want [%d]", stub.rebuilds, base.ID)
	}
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "kb"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range logs {
		if entry.Action == "kb.index" {
			found = true
		}
	}
	if !found {
		t.Fatal("kb.index audit verb is missing")
	}

	// A base from another project cannot be indexed through this project's scope.
	code, raw = designReq(t, app, admin, "POST", "/api/kb/index",
		map[string]any{"project_id": other.ID, "kb_id": base.ID})
	if code != fiber.StatusNotFound {
		t.Fatalf("cross-project index = %d %s, want 404", code, raw)
	}
	if code, raw = designReq(t, app, admin, "POST", "/api/kb/index",
		map[string]any{"project_id": p.ID}); code != fiber.StatusBadRequest {
		t.Fatalf("index without kb_id = %d %s, want 400", code, raw)
	}

	reader := materialsUser(t, st, "kb-index-reader@test.local", "product")
	if code, raw := designReq(t, app, reader, "POST", "/api/kb/index", payload); code != fiber.StatusForbidden {
		t.Fatalf("reader POST /api/kb/index = %d %s, want 403", code, raw)
	}
}

// TestKBDocsPseudoBaseBuildAndRebuild pins the docs KB on the product surface:
// it has an addressable id in the base list and both manual writers accept it,
// but only within the project that owns the docs index row.
func TestKBDocsPseudoBaseBuildAndRebuild(t *testing.T) {
	s, st, app, admin := designTestApp(t)
	stub := &kbCatalogServiceStub{}
	s.KB = stub
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-docs-pseudo"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	other := &model.Project{Name: "kb-docs-pseudo-other"}
	if err := st.CreateProject(other); err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, admin, "GET", fmt.Sprintf("/api/kb/bases?project_id=%d", project.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET /api/kb/bases = %d %s", code, raw)
	}
	var rows []struct {
		ID        int64  `json:"id"`
		ProjectID int64  `json:"project_id"`
		Root      string `json:"root"`
		Kind      string `json:"kind"`
		Status    string `json:"status"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("decode bases: %v (%s)", err, raw)
	}
	var docsID int64
	for _, row := range rows {
		if row.Kind == "docs" {
			docsID = row.ID
			if row.ID == 0 || row.ID > 0 || row.ProjectID != project.ID || row.Root == "" || row.Status != "not_built" {
				t.Fatalf("docs pseudo-base = %+v, want a negative addressable id and p1's not-built row", row)
			}
		}
	}
	if docsID == 0 {
		t.Fatalf("bases = %+v, want a docs pseudo-base", rows)
	}

	for _, path := range []string{"/api/kb/index", "/api/kb/rebuild"} {
		code, raw = designReq(t, app, admin, "POST", path,
			map[string]any{"project_id": project.ID, "kb_id": docsID})
		if code != fiber.StatusOK {
			t.Fatalf("POST %s for docs = %d %s", path, code, raw)
		}
	}
	if len(stub.rebuilds) != 2 || stub.rebuilds[0] != docsID || stub.rebuilds[1] != docsID {
		t.Fatalf("enqueued writers = %v, want the docs id twice", stub.rebuilds)
	}

	for _, path := range []string{"/api/kb/index", "/api/kb/rebuild"} {
		code, raw = designReq(t, app, admin, "POST", path,
			map[string]any{"project_id": other.ID, "kb_id": docsID})
		if code != fiber.StatusNotFound {
			t.Fatalf("cross-project POST %s = %d %s, want 404", path, code, raw)
		}
	}
	if len(stub.rebuilds) != 2 {
		t.Fatalf("cross-project requests enqueued extra writers: %v", stub.rebuilds)
	}
}
