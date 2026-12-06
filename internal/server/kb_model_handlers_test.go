package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	kbmodel "github.com/ProjAnvil/kbcli/engine/model"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// fakeKBModelService is the handler's engine seam. ModelSpec applies the same
// ref shape rule the production service uses so bad refs still fail at the
// HTTP boundary.
type fakeKBModelService struct {
	ensure modelEnsureFunc
	status []kbmodel.Status
}

func (f *fakeKBModelService) ModelSpec(kind kbmodel.Kind, ref, dir string) (kbmodel.Spec, error) {
	ref = strings.TrimSpace(ref)
	if strings.Contains(ref, "..") || strings.HasPrefix(ref, "/") {
		return kbmodel.Spec{}, errors.New("invalid model ref")
	}
	if dir == "" {
		dir = filepath.Join("/tmp/kb-models", string(kind), strings.ReplaceAll(ref, "/", "--"))
	}
	return kbmodel.Spec{Kind: kind, Ref: ref, Dir: dir}, nil
}

func (f *fakeKBModelService) EnsureModel(ctx context.Context, spec kbmodel.Spec, progress func(kbmodel.Progress)) ([]kbmodel.Status, error) {
	if f.ensure == nil {
		return []kbmodel.Status{{Kind: spec.Kind, Model: spec.Ref, Dir: spec.Dir, State: "installed"}}, nil
	}
	return f.ensure(ctx, spec, progress)
}

func (f *fakeKBModelService) ModelStatus(kbmodel.Spec) ([]kbmodel.Status, error) {
	return f.status, nil
}

func waitKBModelView(t *testing.T, app *fiber.App, token, path string, want string) modelDownloadView {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		code, raw := designReq(t, app, token, "GET", path, nil)
		if code != fiber.StatusOK {
			t.Fatalf("GET %s = %d %s", path, code, raw)
		}
		var view modelDownloadView
		if err := json.Unmarshal([]byte(raw), &view); err != nil {
			t.Fatalf("decode progress: %v (%s)", err, raw)
		}
		if view.State == want {
			return view
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("GET %s never reached state %q", path, want)
	return modelDownloadView{}
}

func TestKBModelProgressAndEnsure(t *testing.T) {
	srv, _, app, admin := designTestApp(t)
	srv.KBModels = &fakeKBModelService{}
	progressSent := make(chan struct{})
	srv.kbModelEnsure = func(ctx context.Context, spec kbmodel.Spec, progress func(kbmodel.Progress)) ([]kbmodel.Status, error) {
		progress(kbmodel.Progress{
			Kind: kbmodel.Embedder, Phase: "downloading", File: "model.safetensors",
			Downloaded: 5, Total: 10, FilesDone: 1, FilesTotal: 2,
		})
		close(progressSent)
		return []kbmodel.Status{{Kind: spec.Kind, Model: spec.Ref, State: "installed"}}, nil
	}

	code, raw := designReq(t, app, admin, "GET", "/api/kb/models?kind=embedder", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET models = %d %s", code, raw)
	}
	var view modelDownloadView
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		t.Fatalf("decode progress: %v (%s)", err, raw)
	}
	if view.State != embedModelStateIdle {
		t.Fatalf("initial state = %q, want idle", view.State)
	}

	code, raw = designReq(t, app, admin, "POST", "/api/kb/models", map[string]any{
		"kind": "embedder", "model": "BAAI/bge-m3",
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST models = %d %s", code, raw)
	}
	<-progressSent
	view = waitKBModelView(t, app, admin, "/api/kb/models?kind=embedder", embedModelStateDone)
	if view.Percent != 100 || view.Kind != "embedder" || view.Model != "BAAI/bge-m3" {
		t.Fatalf("settled slot = %+v, want embedder done at 100%%", view)
	}
}

func TestKBModelEnsureRejectsBadRef(t *testing.T) {
	srv, _, app, admin := designTestApp(t)
	srv.KBModels = &fakeKBModelService{}
	code, raw := designReq(t, app, admin, "POST", "/api/kb/models", map[string]any{
		"kind": "embedder", "model": "../bad",
	})
	if code != fiber.StatusBadRequest {
		t.Fatalf("POST bad ref = %d %s, want 400", code, raw)
	}
}

func TestKBModelEnsureRejectsBadKind(t *testing.T) {
	srv, _, app, admin := designTestApp(t)
	srv.KBModels = &fakeKBModelService{}
	code, raw := designReq(t, app, admin, "POST", "/api/kb/models", map[string]any{
		"kind": "unknown", "model": "BAAI/bge-m3",
	})
	if code != fiber.StatusBadRequest {
		t.Fatalf("POST bad kind = %d %s, want 400", code, raw)
	}
}

// TestKBRerankModelPersistsProjectSettings covers the v0.6 requirement: a
// downloaded reranker is useless to aikit until rerank_model_dir points at
// the downloaded tree.
func TestKBRerankModelPersistsProjectSettings(t *testing.T) {
	srv, st, app, admin := designTestApp(t)
	srv.KBModels = &fakeKBModelService{}
	p := &model.Project{Name: "kb-rerank-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, admin, "POST", "/api/kb/models", map[string]any{
		"kind":       "reranker",
		"model":      "ms-marco-MiniLM-L-6-v2",
		"project_id": p.ID,
	})
	if code != fiber.StatusOK {
		t.Fatalf("POST reranker = %d %s", code, raw)
	}
	view := waitKBModelView(t, app, admin, "/api/kb/models?kind=reranker&project_id="+strconv.FormatInt(p.ID, 10), embedModelStateDone)
	if view.Kind != "reranker" {
		t.Fatalf("slot kind = %q, want reranker", view.Kind)
	}
	settings, err := st.KBProjectSettings(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if settings["rerank_model"] != "ms-marco-MiniLM-L-6-v2" || settings["rerank_model_dir"] == "" {
		t.Fatalf("project settings = %+v, want rerank_model and rerank_model_dir", settings)
	}
}

// TestKBModelProgressReadsSharedState covers the cross-process path: when no
// slot exists in this process, the engine's state file still reports a
// download started elsewhere.
func TestKBModelProgressReadsSharedState(t *testing.T) {
	srv, _, app, admin := designTestApp(t)
	srv.KBModels = &fakeKBModelService{status: []kbmodel.Status{{
		Kind: kbmodel.Reranker, Model: "ms-marco-MiniLM-L-6-v2",
		Dir: "/tmp/rerank", State: "downloading", Downloaded: 3, Total: 6, File: "model.onnx",
	}}}
	code, raw := designReq(t, app, admin, "GET", "/api/kb/models?kind=reranker", nil)
	if code != fiber.StatusOK {
		t.Fatalf("GET models = %d %s", code, raw)
	}
	var view modelDownloadView
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		t.Fatalf("decode progress: %v (%s)", err, raw)
	}
	if view.State != embedModelStateDownloading || view.File != "model.onnx" || view.Percent != 50 {
		t.Fatalf("shared state view = %+v, want downloading at 50%%", view)
	}
}
