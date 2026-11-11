// filecontent_test.go：GET /api/repos/:id/file 单文件内容 API（Task 3A）全链路
// 测试——mcpserver_test.go 同款 app.Test 构造（authMiddleware → 读侧 RBAC →
// 路由）。读取器纯逻辑（穿越/二进制/1MB 截断）已在 internal/sense 覆盖，这里
// 断言 HTTP 错误映射（404/415/400）与全文件模式 JSON 形状。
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

// fileBody 是文件 API 响应子集：200 形状（FileContent 摘要）与错误形状共用。
type fileBody struct {
	Path      string `json:"path"`
	Language  string `json:"language"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
	Error     string `json:"error"`
	Code      string `json:"code"`
}

// fileRepo 构造带 OpenPlain 库的 Server（复用 mcpTestApp）+ 一个本地路径 repo，
// files 预写到仓库根。返回 app、会话 token 与该 repo 的 API 路径前缀。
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

// fileGet 发一次带会话的 GET，返回 HTTP 状态码与解码后的 body 子集。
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
	_ = json.Unmarshal(raw, &body)
	return resp.StatusCode, body
}

// TestHandleRepoFileOK txt + go 文件读取：go 命中语言白名单、txt 不命中（空）；
// 内容/大小/未截断断言。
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
		t.Errorf("note.txt body = %+v（txt 不在语言白名单，language 应为空）", body)
	}
}

// TestHandleRepoFileTraversal404 ../ 穿越与绝对路径均 404（错误码
// REPO_FILE_PATH_TRAVERSAL，与路由未命中的裸 404 区分）。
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

// TestHandleRepoFileBinary415 含 NUL 字节的二进制文件 415。
func TestHandleRepoFileBinary415(t *testing.T) {
	app, token, base := fileRepo(t, map[string]string{"blob.bin": "BIN\x00DATA"})
	code, body := fileGet(t, app, token, base+"?path=blob.bin")
	if code != fiber.StatusUnsupportedMediaType {
		t.Fatalf("blob.bin status = %d, want 415（body: %+v）", code, body)
	}
}

// TestHandleRepoFileTruncated 1.5MB 文本全文件模式截断：truncated=true、
// content 恰为前 1MB、size 记真实文件大小。
func TestHandleRepoFileTruncated(t *testing.T) {
	big := strings.Repeat("x", 1536*1024) // 1.5MB：介于 1MB 截断线与 10MB 硬上限之间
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

// TestHandleRepoFileMissingPath400 缺 path 查询参数 → 400。
func TestHandleRepoFileMissingPath400(t *testing.T) {
	app, token, base := fileRepo(t, nil)
	if code, body := fileGet(t, app, token, base); code != fiber.StatusBadRequest {
		t.Fatalf("缺 path status = %d, want 400（body: %+v）", code, body)
	}
}
