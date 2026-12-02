package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

// kbCompatServiceStub drives the index guard without loading a real engine.
type kbCompatServiceStub struct {
	validateErr error
	calls       int
}

func (*kbCompatServiceStub) Statuses(context.Context, int64, bool) ([]engine.KBStatus, error) {
	return nil, nil
}
func (*kbCompatServiceStub) SyncNow(context.Context, int64) (kb.SyncResult, error) {
	return kb.SyncResult{}, nil
}
func (*kbCompatServiceStub) Rebuild(context.Context, int64, int64, int64) error { return nil }
func (s *kbCompatServiceStub) ValidateNewBaseIndex(context.Context, int64, string, string) error {
	s.calls++
	return s.validateErr
}

func kbCompatFixture(t *testing.T) (*Server, *store.Store, *fiber.App, string, int64, string) {
	t.Helper()
	s, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "kb-compat"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	return s, st, app, admin, project.ID, root
}

func kbCompatPayload(projectID int64, root string) map[string]any {
	return map[string]any{"project_id": projectID, "name": "with-index", "root": root, "origin": "manual"}
}

func TestKBAddRejectsIncompatibleExistingIndex(t *testing.T) {
	s, st, app, admin, projectID, root := kbCompatFixture(t)
	indexPath := filepath.Join(root, ".kbvec")
	if err := os.WriteFile(indexPath, []byte("original index"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.KB = &kbCompatServiceStub{validateErr: errors.New("incompatible index")}

	code, raw := designReq(t, app, admin, "POST", "/api/kb/bases", kbCompatPayload(projectID, root))
	if code != fiber.StatusInternalServerError || kbConfigErrBody(t, raw).Code != "KB_INDEX_FAILED" {
		t.Fatalf("add with incompatible index = %d %s, want 500 KB_INDEX_FAILED", code, raw)
	}
	bases, err := st.ListProjectKBBases(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bases) != 0 {
		t.Fatalf("incompatible add wrote %d base rows, want 0", len(bases))
	}
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original index" {
		t.Fatalf("existing index was overwritten: %q", data)
	}
}

func TestKBAddRejectsUnwritableExistingIndex(t *testing.T) {
	s, st, app, admin, projectID, root := kbCompatFixture(t)
	indexPath := filepath.Join(root, ".kbvec")
	if err := os.WriteFile(indexPath, []byte("read only index"), 0o444); err != nil {
		t.Fatal(err)
	}
	stub := &kbCompatServiceStub{}
	s.KB = stub

	code, raw := designReq(t, app, admin, "POST", "/api/kb/bases", kbCompatPayload(projectID, root))
	if code != fiber.StatusInternalServerError || kbConfigErrBody(t, raw).Code != "KB_INDEX_FAILED" {
		t.Fatalf("add with unwritable index = %d %s, want 500 KB_INDEX_FAILED", code, raw)
	}
	if stub.calls != 0 {
		t.Fatalf("engine validation calls = %d, want 0 for an unwritable file", stub.calls)
	}
	bases, err := st.ListProjectKBBases(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bases) != 0 {
		t.Fatalf("unwritable add wrote %d base rows, want 0", len(bases))
	}
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "read only index" {
		t.Fatalf("existing index was overwritten: %q", data)
	}
}

func TestKBAddAcceptsCompatibleWritableIndex(t *testing.T) {
	s, st, app, admin, projectID, root := kbCompatFixture(t)
	indexPath := filepath.Join(root, ".kbvec")
	if err := os.WriteFile(indexPath, []byte("compatible index"), 0o644); err != nil {
		t.Fatal(err)
	}
	stub := &kbCompatServiceStub{}
	s.KB = stub

	code, raw := designReq(t, app, admin, "POST", "/api/kb/bases", kbCompatPayload(projectID, root))
	if code != fiber.StatusOK {
		t.Fatalf("add with compatible index = %d %s", code, raw)
	}
	if stub.calls != 1 {
		t.Fatalf("engine validation calls = %d, want 1", stub.calls)
	}
	bases, err := st.ListProjectKBBases(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bases) != 1 {
		t.Fatalf("bases = %d, want 1", len(bases))
	}
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "compatible index" {
		t.Fatalf("compatible add overwrote the index: %q", data)
	}
}
