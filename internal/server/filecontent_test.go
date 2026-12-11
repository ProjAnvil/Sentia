// filecontent_test.go: full-stack tests for the GET /api/repos/:id/file single-file content API (Task 3A)
// — same app.Test construction as mcpserver_test.go (authMiddleware → read-side RBAC →
// routes). The reader's pure logic (traversal/binary/1MB truncation) is already covered in internal/sense; here we
// assert the HTTP error mapping (404/415/400) and the full-file-mode JSON shape.
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
)

// fileBody is a subset of the file API response: shared by the 200 shape (FileContent summary) and the error shape.
type fileBody struct {
	Path      string `json:"path"`
	Language  string `json:"language"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
	Error     string `json:"error"`
	Code      string `json:"code"`
}

// fileRepo builds a Server with an OpenPlain store (reusing mcpTestApp) + a local-path repo,
// with files pre-written at the repo root. Returns the app, the session token, and the API path prefix for that repo.
func fileRepo(t *testing.T, files map[string]string) (*fiber.App, string, string) {
	t.Helper()
	_, st, app, token := mcpTestApp(t)
	dir := t.TempDir()
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &model.Project{Name: "proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "file-svc", URL: dir, LocalPath: dir}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return app, token, fmt.Sprintf("/api/repos/%d/file", r.ID)
}

// fileGet sends a session-carrying GET, returning the HTTP status code and a decoded body subset.
func fileGet(t *testing.T, app *fiber.App, token, pathAndQuery string) (int, fileBody) {
	t.Helper()
	req := httptest.NewRequest("GET", pathAndQuery, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("app.Test(%s): %v", pathAndQuery, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	var body fileBody
	_ = json.Unmarshal([]byte(unwrapAPIEnvelope(string(raw))), &body)
	return resp.StatusCode, body
}

// TestHandleRepoFileOK txt + go file reads: go hits the language allowlist, txt does not (empty);
// content/size/not-truncated assertions.
func TestHandleRepoFileOK(t *testing.T) {
	app, token, base := fileRepo(t, map[string]string{
		"main.go":  "package main\n",
		"note.txt": "hello sentia\n",
	})
	code, body := fileGet(t, app, token, base+"?path=main.go")
	if code != fiber.StatusOK {
		t.Fatalf("main.go status = %d, want 200（body: %+v）", code, body)
	}
	if body.Path != "main.go" || body.Language != "go" || body.Content != "package main\n" ||
		body.Size != int64(len("package main\n")) || body.Truncated {
		t.Errorf("main.go body = %+v", body)
	}
	code, body = fileGet(t, app, token, base+"?path=note.txt")
	if code != fiber.StatusOK {
		t.Fatalf("note.txt status = %d, want 200（body: %+v）", code, body)
	}
	if body.Language != "" || body.Content != "hello sentia\n" {
		t.Errorf("note.txt body = %+v (txt is not in the language allowlist, language should be empty)", body)
	}
}

// TestHandleRepoFileTraversal404: ../ traversal and absolute paths both yield 404 (error code
// REPO_FILE_PATH_TRAVERSAL, distinguished from the bare 404 of an unmatched route).
func TestHandleRepoFileTraversal404(t *testing.T) {
	app, token, base := fileRepo(t, map[string]string{"main.go": "x\n"})
	for _, p := range []string{"../../../etc/passwd", "/etc/passwd"} {
		code, body := fileGet(t, app, token, base+"?path="+url.QueryEscape(p))
		if code != fiber.StatusNotFound {
			t.Errorf("path=%q status = %d, want 404", p, code)
		}
		if body.Code != string(errcode.REPO_FILE_PATH_TRAVERSAL) {
			t.Errorf("path=%q code = %q, want %s", p, body.Code, errcode.REPO_FILE_PATH_TRAVERSAL)
		}
	}
}

// TestHandleRepoFileBinary415: a binary file containing NUL bytes yields 415.
func TestHandleRepoFileBinary415(t *testing.T) {
	app, token, base := fileRepo(t, map[string]string{"blob.bin": "BIN\x00DATA"})
	code, body := fileGet(t, app, token, base+"?path=blob.bin")
	if code != fiber.StatusUnsupportedMediaType {
		t.Fatalf("blob.bin status = %d, want 415（body: %+v）", code, body)
	}
}

// TestHandleRepoFileTruncated: 1.5MB text truncated in full-file mode: truncated=true,
// content is exactly the first 1MB, size records the real file size.
func TestHandleRepoFileTruncated(t *testing.T) {
	big := strings.Repeat("x", 1536*1024) // 1.5MB: between the 1MB truncation line and the 10MB hard cap
	app, token, base := fileRepo(t, map[string]string{"big.txt": big})
	code, body := fileGet(t, app, token, base+"?path=big.txt")
	if code != fiber.StatusOK {
		t.Fatalf("big.txt status = %d, want 200（body: %+v）", code, body)
	}
	if !body.Truncated || len(body.Content) != 1<<20 || body.Size != int64(len(big)) {
		t.Errorf("big.txt truncated=%v contentLen=%d size=%d, want true/1MB/%d",
			body.Truncated, len(body.Content), body.Size, len(big))
	}
}

// TestHandleRepoFileMissingPath400: missing path query parameter → 400.
func TestHandleRepoFileMissingPath400(t *testing.T) {
	app, token, base := fileRepo(t, nil)
	if code, body := fileGet(t, app, token, base); code != fiber.StatusBadRequest {
		t.Fatalf("missing path status = %d, want 400 (body: %+v)", code, body)
	}
}
