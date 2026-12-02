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
		Root string `json:"root"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("decode bases: %v (%s)", err, raw)
	}
	if len(rows) != 1 || rows[0].Name != "first" || rows[0].ProjectID != p1.ID {
		t.Fatalf("bases = %+v, want only p1's first", rows)
	}
	if rows[0].Root == "" {
		t.Fatal("base row carries no root path for the detail subpage")
	}

	if code, raw := designReq(t, app, admin, "GET", "/api/kb/bases", nil); code != fiber.StatusBadRequest {
		t.Fatalf("GET without project_id = %d %s, want 400", code, raw)
	}

	// A plain member with feature:read sees the same list; discovery remains read-only.
	reader := materialsUser(t, st, "kb-list-reader@test.local", "product")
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
