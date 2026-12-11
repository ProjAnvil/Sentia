// mcpserver_test.go: full-stack HTTP-surface tests for the embedded MCP server (Task 2) — fiber
// app.Test goes through authMiddleware → adaptor → mark3labs StreamableHTTP (stateless).
// store.Open is unusable in the test binary because of vec0 (see the agent_test.go header note); like
// scan_disk_test.go, we switch to store.OpenPlain to build a Server with a store.
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// mcpTestApp builds a Server with an OpenPlain store and a stub session + Handler().
func mcpTestApp(t *testing.T) (*Server, *store.Store, *fiber.App, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/mcp.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	u, err := st.CreateUser("mcp@test.local", "mcptest", "pass123", true, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{St: st, DataDir: dir}
	return s, st, s.Handler(), token
}

// mcpResp is the subset of the JSON-RPC response the tests care about (the tools/list and tools/call shapes).
type mcpResp struct {
	Result struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// mcpPost sends a JSON-RPC POST /mcp, returning the HTTP status code and the decoded response.
func mcpPost(t *testing.T, app *fiber.App, token, method, params string) (int, mcpResp, string) {
	t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params)
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("app.Test(%s): %v", method, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	var out mcpResp
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, string(raw)
}

// mcpRepo creates a local repo in a temp dir and registers it, returning the repo ID and the directory path.
func mcpRepo(t *testing.T, st *store.Store, name string) (int64, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "mcp-proj-" + name}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: name, URL: dir, Description: "MCP 测试库"}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID, dir
}

// mcpAuditRows returns the audit row count for the repo.
func mcpAuditRows(t *testing.T, st *store.Store, repoID int64) []model.AuditLog {
	t.Helper()
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "repo", EntityID: repoID})
	if err != nil {
		t.Fatal(err)
	}
	return logs
}

func TestMCPToolsListUnauthorized(t *testing.T) {
	_, _, app, _ := mcpTestApp(t)
	code, _, raw := mcpPost(t, app, "", "tools/list", `{}`)
	if code != 401 {
		t.Fatalf("POST /mcp without token status = %d, want 401; body=%s", code, raw)
	}
	// authMiddleware is already coded (error-code spec §8 P0.3): assert the code, not the message (§6.1).
	if !strings.Contains(raw, `"code":"AUTH_UNAUTHENTICATED"`) {
		t.Errorf("401 response should contain code=AUTH_UNAUTHENTICATED, got %s", raw)
	}
}

func TestMCPToolsList(t *testing.T) {
	_, _, app, token := mcpTestApp(t)
	code, resp, raw := mcpPost(t, app, token, "tools/list", `{}`)
	if code != 200 {
		t.Fatalf("tools/list status = %d, want 200; body=%s", code, raw)
	}
	if resp.Error != nil {
		t.Fatalf("tools/list returned a JSON-RPC error: %+v", resp.Error)
	}
	got := map[string]bool{}
	for _, tl := range resp.Result.Tools {
		got[tl.Name] = true
	}
	for _, want := range []string{
		"sentia_repo_list_files", "sentia_repo_read_file", "sentia_repo_get_kb", "sentia_context_overview",
	} {
		if !got[want] {
			t.Errorf("tools/list is missing tool %q; got %v", want, got)
		}
	}
}

func TestMCPRepoReadFileRoundtrip(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	repoID, _ := mcpRepo(t, st, "roundtrip")
	wantContent := "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"

	before := len(mcpAuditRows(t, st, repoID))
	code, resp, raw := mcpPost(t, app, token, "tools/call",
		fmt.Sprintf(`{"name":"sentia_repo_read_file","arguments":{"repo_id":%d,"path":"main.go"}}`, repoID))
	if code != 200 {
		t.Fatalf("tools/call status = %d, want 200; body=%s", code, raw)
	}
	if resp.Error != nil {
		t.Fatalf("tools/call JSON-RPC error: %+v", resp.Error)
	}
	if resp.Result.IsError || len(resp.Result.Content) == 0 {
		t.Fatalf("read_file tool execution failed: %s", raw)
	}
	var fc struct {
		Path       string `json:"path"`
		Content    string `json:"content"`
		Language   string `json:"language"`
		TotalLines int    `json:"total_lines"`
		Offset     int    `json:"offset"`
		Limit      int    `json:"limit"`
	}
	if err := json.Unmarshal([]byte(resp.Result.Content[0].Text), &fc); err != nil {
		t.Fatalf("tool result is not FileContent JSON: %v; text=%s", err, resp.Result.Content[0].Text)
	}
	if fc.Path != "main.go" || fc.Language != "go" || fc.TotalLines != 5 {
		t.Errorf("FileContent metadata mismatch: path=%q language=%q total_lines=%d, want main.go/go/5", fc.Path, fc.Language, fc.TotalLines)
	}
	if got := strings.TrimSuffix(fc.Content, "\n"); got != strings.TrimSuffix(wantContent, "\n") {
		t.Errorf("content mismatch: got %q want %q", got, strings.TrimSuffix(wantContent, "\n"))
	}
	if fc.Limit != 500 {
		t.Errorf("default limit should be echoed as 500, got %d", fc.Limit)
	}

	logs := mcpAuditRows(t, st, repoID)
	if len(logs)-before != 1 {
		t.Fatalf("tools/call should add 1 audit row, before=%d after=%d", before, len(logs))
	}
	if logs[0].Action != "mcp.tool" {
		t.Errorf("audit action = %q, want mcp.tool", logs[0].Action)
	}
	if !strings.Contains(logs[0].Detail, "sentia_repo_read_file") {
		t.Errorf("audit detail should contain the tool name, got %q", logs[0].Detail)
	}
}

func TestMCPReadFileWindow(t *testing.T) {
	_, st, app, token := mcpTestApp(t)
	repoID, dir := mcpRepo(t, st, "window")
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("L%d", i)
	}
	if err := os.WriteFile(filepath.Join(dir, "win.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	readWin := func(args string) (mcpResp, string) {
		code, resp, raw := mcpPost(t, app, token, "tools/call",
			fmt.Sprintf(`{"name":"sentia_repo_read_file","arguments":{"repo_id":%d,%s}}`, repoID, args))
		if code != 200 || resp.Error != nil || resp.Result.IsError {
			t.Fatalf("read_file(%s) failed: code=%d raw=%s", args, code, raw)
		}
		return resp, raw
	}
	parseFC := func(resp mcpResp) map[string]any {
		var fc map[string]any
		if err := json.Unmarshal([]byte(resp.Result.Content[0].Text), &fc); err != nil {
			t.Fatalf("tool result is not JSON: %v", err)
		}
		return fc
	}

	// offset/limit in effect: take 3 rows starting from row 2.
	before := len(mcpAuditRows(t, st, repoID))
	resp, _ := readWin(`"path":"win.txt","offset":2,"limit":3`)
	fc := parseFC(resp)
	if fc["content"] != "L2\nL3\nL4" {
		t.Errorf("window content = %v, want L2\\nL3\\nL4", fc["content"])
	}
	if fc["total_lines"] != float64(10) || fc["offset"] != float64(2) || fc["limit"] != float64(3) {
		t.Errorf("window metadata mismatch: %v", fc)
	}

	// limit above the cap converges to 2000.
	resp, _ = readWin(`"path":"win.txt","limit":99999`)
	if got := parseFC(resp)["limit"]; got != float64(2000) {
		t.Errorf("limit=99999 should clamp to 2000, got %v", got)
	}

	// Default limit=500 and the full text is readable.
	resp, _ = readWin(`"path":"win.txt"`)
	fc = parseFC(resp)
	if fc["limit"] != float64(500) {
		t.Errorf("default limit should be 500, got %v", fc["limit"])
	}
	if fc["content"] != strings.Join(lines, "\n") {
		t.Errorf("default window content should contain all 10 lines, got %v", fc["content"])
	}

	// Each tools/call leaves one mcp.tool audit.
	if n := len(mcpAuditRows(t, st, repoID)) - before; n != 3 {
		t.Errorf("3 tools/call calls should add 3 audit rows, got %d", n)
	}
}
