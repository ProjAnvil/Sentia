package kbengine

import (
	"os"
	"path/filepath"
	"testing"

	kbmodel "github.com/ProjAnvil/kbcli/engine/model"

	"sentia/internal/kbremote"
)

func TestOpenEmptyCacheDirAndClose(t *testing.T) {
	svc, err := Open("", 0)
	if err != nil {
		t.Fatalf("Open with an empty cache dir: %v", err)
	}
	if svc == nil {
		t.Fatal("Open returned a nil Service, want a usable Service")
	}
	if svc.Engine == nil {
		t.Error("Service.Engine is nil after Open, want an open engine")
	}
	if err := svc.Close(); err != nil {
		t.Errorf("Close: %v, want nil", err)
	}
}

func TestOpenNormalizesNegativeWorkers(t *testing.T) {
	svc, err := Open("", -3)
	if err != nil {
		t.Fatalf("Open with negative workers: %v, want the engine default to be used", err)
	}
	if svc == nil || svc.Engine == nil {
		t.Fatal("Open with negative workers returned no usable engine, want one using the default worker count")
	}
	if err := svc.Close(); err != nil {
		t.Errorf("Close after negative workers: %v, want nil", err)
	}
}

func TestModelSpecCoversBothKinds(t *testing.T) {
	svc, err := Open(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.Close() }()

	embedSpec, err := svc.ModelSpec(kbmodel.Embedder, "BAAI/bge-m3", "")
	if err != nil {
		t.Fatal(err)
	}
	wantEmbedDir := filepath.Join(svc.cacheDir, "BAAI--bge-m3")
	if embedSpec.Kind != kbmodel.Embedder || embedSpec.Ref != "BAAI/bge-m3" || embedSpec.Dir != wantEmbedDir {
		t.Fatalf("embedder spec = %+v, want dir %q", embedSpec, wantEmbedDir)
	}

	rerankSpec, err := svc.ModelSpec(kbmodel.Reranker, "ms-marco-MiniLM-L-6-v2", "")
	if err != nil {
		t.Fatal(err)
	}
	wantRerankDir := filepath.Join(svc.cacheDir, "rerank", "ms-marco-MiniLM-L-6-v2")
	if rerankSpec.Kind != kbmodel.Reranker || rerankSpec.Ref != "ms-marco-MiniLM-L-6-v2" || rerankSpec.Dir != wantRerankDir {
		t.Fatalf("reranker spec = %+v, want dir %q", rerankSpec, wantRerankDir)
	}

	custom, err := svc.ModelSpec(kbmodel.Reranker, "org/cross-encoder", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if custom.Ref != "org/cross-encoder" || !filepath.IsAbs(custom.Dir) {
		t.Fatalf("custom reranker spec = %+v, want an absolute dir", custom)
	}
	if _, err := svc.ModelSpec(kbmodel.Reranker, "../bad", ""); err == nil {
		t.Fatal("a parent-segment reranker ref must be refused")
	}
}

func TestDownloadStateWriterAndModelStatus(t *testing.T) {
	svc, err := Open(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.Close() }()
	spec := kbmodel.Spec{
		Kind: kbmodel.Reranker, Ref: "ms-marco-MiniLM-L-6-v2",
		Dir: filepath.Join(svc.cacheDir, "rerank", "ms-marco-MiniLM-L-6-v2"),
	}

	writer := &downloadStateWriter{path: svc.stateFile, spec: spec}
	writer.write(kbmodel.Progress{
		Kind: kbmodel.Reranker, Phase: "downloading", File: "model.onnx",
		Downloaded: 3, Total: 6,
	})
	state, err := kbmodel.ReadState(svc.stateFile)
	if err != nil {
		t.Fatal(err)
	}
	if state.State != "downloading" || state.File != "model.onnx" || state.Downloaded != 3 || state.Total != 6 {
		t.Fatalf("state = %+v, want downloading progress", state)
	}
	statuses, err := svc.ModelStatus(spec)
	if err != nil || len(statuses) != 1 {
		t.Fatalf("ModelStatus = %+v, %v", statuses, err)
	}
	if statuses[0].State != "downloading" || statuses[0].Percent != 50 {
		t.Fatalf("status = %+v, want downloading at 50%%", statuses[0])
	}

	writer.fail()
	state, err = kbmodel.ReadState(svc.stateFile)
	if err != nil || state.State != "incomplete" {
		t.Fatalf("failed state = %+v, %v", state, err)
	}
	writer.clear()
	if _, err := os.Stat(svc.stateFile); !os.IsNotExist(err) {
		t.Fatalf("state file still exists after clear: %v", err)
	}
}

func TestKBUsesHostPaths(t *testing.T) {
	svc, err := Open("", 0)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = svc.Close() }()

	kb := svc.KB("kb-1", "/data/kb/root", "/data/kb/root/.kbvec")
	if kb.ID != "kb-1" {
		t.Errorf("KB.ID = %q, want %q", kb.ID, "kb-1")
	}
	if kb.Root != "/data/kb/root" {
		t.Errorf("KB.Root = %q, want %q", kb.Root, "/data/kb/root")
	}
	if kb.IndexPath != "/data/kb/root/.kbvec" {
		t.Errorf("KB.IndexPath = %q, want %q", kb.IndexPath, "/data/kb/root/.kbvec")
	}
}

// TestReconfigureSwapsRemoteEngine proves a remote config write replaces the
// engine behind the Service. kbcli fixes engine.Options at Open, so the only
// way to change RemoteEmbedders without a process restart is a fresh engine.
func TestReconfigureSwapsRemoteEngine(t *testing.T) {
	enabled := false
	remote := func() (kbremote.Config, kbremote.Secrets) {
		cfg := kbremote.DefaultConfig()
		cfg.Embed.Enabled = enabled
		cfg.Embed.BaseURL = "https://embed.example.com"
		cfg.Embed.Model = "remote-e5"
		cfg.Embed.Dim = 8
		return cfg, kbremote.Secrets{EmbedAPIKey: "k"}
	}
	svc, err := OpenWithRemote(t.TempDir(), 1, remote)
	if err != nil {
		t.Fatalf("OpenWithRemote: %v", err)
	}
	defer func() { _ = svc.Close() }()
	first := svc.Engine
	if first == nil {
		t.Fatal("no engine after OpenWithRemote")
	}

	enabled = true
	if err := svc.Reconfigure(); err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	if svc.Engine == nil || svc.Engine == first {
		t.Fatal("Reconfigure did not install a fresh engine")
	}
	if svc.opts.CurrentEmbedder.Provider != "remote" {
		t.Fatalf("CurrentEmbedder not registered: %+v", svc.opts.CurrentEmbedder)
	}
	if len(svc.opts.RemoteEmbedders) != 2 {
		t.Fatalf("RemoteEmbedders = %+v, want ref and domain keys", svc.opts.RemoteEmbedders)
	}
}
