package kbengine

import "testing"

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
