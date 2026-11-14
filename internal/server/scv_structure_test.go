// scv_structure_test.go: the D-2 list field and the D-3 read endpoint
// (scan-frontend spec 1.4, Task 3 of the SCV P1a plan). Reuses the
// scv_scan_test.go harness (stub engine binary + full HTTP stack); the
// graphs under test are written straight to the analysis dirs through
// the same vectra pin the engine's loader uses.
package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/projanvil/vectra"

	"sentia/internal/model"
	"sentia/internal/scvrun"
	"sentia/internal/store"
)

// scvStructureResp decodes the D-3 endpoint body (spec 1.4 shape).
type scvStructureResp struct {
	Summary struct {
		Nodes int `json:"nodes"`
		Edges int `json:"edges"`
	} `json:"summary"`
	Stale          bool   `json:"stale"`
	Head           string `json:"head"`
	AnalyzedCommit string `json:"analyzed_commit"`
	Nodes          []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Name  string `json:"name"`
	} `json:"nodes"`
	Edges []struct {
		Src   string `json:"src"`
		Dst   string `json:"dst"`
		Label string `json:"label"`
	} `json:"edges"`
}

// scvCodeErr decodes the uniform coded-error body {"error", "code"}.
type scvCodeErr struct {
	Code string `json:"code"`
}

// scvStructureRepo registers a repo with a fixed LastHead (the stale
// derivation compares the metadata sidecar against it).
func scvStructureRepo(t *testing.T, st *store.Store, head string) int64 {
	t.Helper()
	p := &model.Project{Name: "scv-struct-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "scv-struct", URL: "/tmp/scv-struct", LastHead: head}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// scvWriteVG writes a three-node two-edge snapshot (one named node, two
// edge labels) into the repo's analysis dir, engine-format.
func scvWriteVG(t *testing.T, home string, repoID int64) {
	t.Helper()
	adir := filepath.Join(home, "analysis", fmt.Sprintf("r%d", repoID))
	if err := os.MkdirAll(adir, 0o755); err != nil {
		t.Fatal(err)
	}
	g := vectra.New()
	_ = g.Batch(func(g *vectra.Graph) {
		_, _ = g.AddNode("f:main.go", "File", map[string]any{"name": "main.go"})
		_, _ = g.AddNode("t:Server", "Type", nil)
		_, _ = g.AddNode("p:handler", "Func", map[string]any{"name": "handler"})
		_, _ = g.AddEdge("f:main.go", "t:Server", "DECLARES", nil)
		_, _ = g.AddEdge("p:handler", "t:Server", "RECEIVES", nil)
	})
	if err := g.SaveFile(filepath.Join(adir, "structure.vg")); err != nil {
		t.Fatal(err)
	}
}

// scvWriteMeta writes the engine-shaped metadata sidecar.
func scvWriteMeta(t *testing.T, home string, repoID int64, commit string) {
	t.Helper()
	adir := filepath.Join(home, "analysis", fmt.Sprintf("r%d", repoID))
	if err := os.MkdirAll(adir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"last_analyzed_commit":%q,"scv_version":"2.0"}`, commit)
	if err := os.WriteFile(filepath.Join(adir, ".scv_metadata.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func getStructure(t *testing.T, app *fiber.App, token string, repoID int64, query string) (int, scvStructureResp) {
	t.Helper()
	code, body := designReq(t, app, token, fiber.MethodGet,
		fmt.Sprintf("/api/repos/%d/structure%s", repoID, query), nil)
	var resp scvStructureResp
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode structure body: %v; body=%s", err, body)
	}
	return code, resp
}

// TestRepoStructureNotBuilt: no snapshot on disk maps to the bound
// ErrNotBuilt sentinel — 404 with the SCV_GRAPH_NOT_FOUND code — and the
// endpoint stays behind the login gate.
func TestRepoStructureNotBuilt(t *testing.T) {
	_, st, app, token, _ := newScvScanApp(t)
	repoID := scvStructureRepo(t, st, "headA")

	code, body := designReq(t, app, token, fiber.MethodGet,
		fmt.Sprintf("/api/repos/%d/structure", repoID), nil)
	if code != fiber.StatusNotFound {
		t.Fatalf("not-built status = %d, want 404 (body=%s)", code, body)
	}
	var e scvCodeErr
	if err := json.Unmarshal([]byte(body), &e); err != nil || e.Code != "SCV_GRAPH_NOT_FOUND" {
		t.Fatalf("not-built code = %q (err=%v), want SCV_GRAPH_NOT_FOUND", e.Code, err)
	}
	if code, _ := designReq(t, app, "", fiber.MethodGet,
		fmt.Sprintf("/api/repos/%d/structure", repoID), nil); code == fiber.StatusOK {
		t.Fatal("structure GET without a session must not be 200")
	}
}

// TestRepoStructureUnreadable: a present-but-garbage snapshot (the test
// stand-in for engine version skew) must surface as the distinct 502
// code, never as 404 — conflating them would steer users to "go scan"
// when a rescan is the remedy.
func TestRepoStructureUnreadable(t *testing.T) {
	srv, st, app, token, _ := newScvScanApp(t)
	repoID := scvStructureRepo(t, st, "headA")
	adir := filepath.Join(srv.scv.Home, "analysis", fmt.Sprintf("r%d", repoID))
	if err := os.MkdirAll(adir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adir, "structure.vg"), []byte("VGX\x00not a snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, body := designReq(t, app, token, fiber.MethodGet,
		fmt.Sprintf("/api/repos/%d/structure", repoID), nil)
	if code != fiber.StatusBadGateway {
		t.Fatalf("unreadable status = %d, want 502 (body=%s)", code, body)
	}
	var e scvCodeErr
	if err := json.Unmarshal([]byte(body), &e); err != nil || e.Code != "SCV_GRAPH_UNREADABLE" {
		t.Fatalf("unreadable code = %q (err=%v), want SCV_GRAPH_UNREADABLE", e.Code, err)
	}
}

// TestRepoStructureOK is the happy path: full dump shape (summary counts,
// key/label/name nodes, key-endpoint edges), the stale/head/analyzed_commit
// derivation against the repo's LastHead, and the ?label= edge filter —
// which narrows only the edge list, never the whole-graph summary.
func TestRepoStructureOK(t *testing.T) {
	srv, st, app, token, _ := newScvScanApp(t)
	home := srv.scv.Home

	fresh := scvStructureRepo(t, st, "headA")
	scvWriteVG(t, home, fresh)
	scvWriteMeta(t, home, fresh, "headA")

	code, resp := getStructure(t, app, token, fresh, "")
	if code != fiber.StatusOK {
		t.Fatalf("fresh status = %d, want 200", code)
	}
	if resp.Summary.Nodes != 3 || resp.Summary.Edges != 2 {
		t.Fatalf("fresh summary = %+v, want 3/2", resp.Summary)
	}
	if resp.Stale || resp.Head != "headA" || resp.AnalyzedCommit != "headA" {
		t.Fatalf("fresh flags = stale=%v head=%q commit=%q, want false/headA/headA",
			resp.Stale, resp.Head, resp.AnalyzedCommit)
	}
	if len(resp.Nodes) != 3 || resp.Nodes[0].Key == "" || resp.Nodes[0].Label == "" {
		t.Fatalf("nodes = %+v, want key+label on every row", resp.Nodes)
	}
	if len(resp.Edges) != 2 || resp.Edges[0].Src == "" || resp.Edges[0].Dst == "" || resp.Edges[0].Label == "" {
		t.Fatalf("edges = %+v, want key endpoints and label", resp.Edges)
	}

	staleID := scvStructureRepo(t, st, "headB")
	scvWriteVG(t, home, staleID)
	scvWriteMeta(t, home, staleID, "headOld")
	code, resp = getStructure(t, app, token, staleID, "")
	if code != fiber.StatusOK || !resp.Stale {
		t.Fatalf("stale variant: code=%d stale=%v, want 200/true", code, resp.Stale)
	}
	if resp.AnalyzedCommit != "headOld" || resp.Head != "headB" {
		t.Fatalf("stale variant heads: %+v", resp)
	}

	code, resp = getStructure(t, app, token, fresh, "?label=DECLARES")
	if code != fiber.StatusOK {
		t.Fatalf("filtered status = %d, want 200", code)
	}
	if len(resp.Edges) != 1 || resp.Edges[0].Label != "DECLARES" {
		t.Fatalf("filtered edges = %+v, want the single DECLARES row", resp.Edges)
	}
	if resp.Summary.Nodes != 3 || resp.Summary.Edges != 2 {
		t.Fatalf("filtered summary = %+v, want whole-graph 3/2", resp.Summary)
	}
}

// TestReposStructureStatusFill covers the D-2 list field's disk states
// (none / fresh / stale, plus the empty-head weak-fresh) with the engine
// available, and the "unavailable" override when it is not — while the
// same list keeps proving the snapshot itself stays readable with the
// engine down (reading is pure disk).
func TestReposStructureStatusFill(t *testing.T) {
	srv, st, app, token, _ := newScvScanApp(t)
	home := srv.scv.Home

	none := scvStructureRepo(t, st, "headA")
	fresh := scvStructureRepo(t, st, "headA")
	scvWriteVG(t, home, fresh)
	scvWriteMeta(t, home, fresh, "headA")
	stale := scvStructureRepo(t, st, "headB")
	scvWriteVG(t, home, stale)
	scvWriteMeta(t, home, stale, "headOld")
	weak := scvStructureRepo(t, st, "") // non-git mount: no head identity
	scvWriteVG(t, home, weak)

	want := map[int64]string{none: "none", fresh: "fresh", stale: "stale", weak: "fresh"}
	code, body := designReq(t, app, token, fiber.MethodGet, "/api/repos", nil)
	if code != fiber.StatusOK {
		t.Fatalf("repos status = %d, want 200 (body=%s)", code, body)
	}
	var rows []struct {
		ID              int64  `json:"id"`
		StructureStatus string `json:"structure_status"`
	}
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatalf("decode repos body: %v; body=%s", err, body)
	}
	if len(rows) != len(want) {
		t.Fatalf("repos rows = %d, want %d", len(rows), len(want))
	}
	for _, r := range rows {
		if r.StructureStatus != want[r.ID] {
			t.Fatalf("repo %d structure_status = %q, want %q", r.ID, r.StructureStatus, want[r.ID])
		}
	}

	// Engine absent (binary resolved to nothing): every row flips to
	// "unavailable" regardless of disk state, yet D-3 still serves the
	// on-disk snapshot — home resolution does not depend on availability.
	srv.scv = &scvrun.Runner{Binary: "", Home: home}
	code, body = designReq(t, app, token, fiber.MethodGet, "/api/repos", nil)
	if code != fiber.StatusOK {
		t.Fatalf("repos (engine down) status = %d, want 200", code)
	}
	rows = rows[:0]
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatalf("decode repos body (engine down): %v", err)
	}
	for _, r := range rows {
		if r.StructureStatus != "unavailable" {
			t.Fatalf("repo %d structure_status = %q with engine down, want unavailable", r.ID, r.StructureStatus)
		}
	}
	code, resp := getStructure(t, app, token, fresh, "")
	if code != fiber.StatusOK || resp.Summary.Nodes != 3 {
		t.Fatalf("structure with engine down: code=%d summary=%+v, want 200/3 nodes", code, resp.Summary)
	}
}
