// errcode_wiring_test.go：错误码体系 Task 2 集成证明——高频挂码站点经完整
// HTTP 栈（app.Test → ErrorHandler → errcode.Respond）输出 {"error","code"}，
// status 与迁移前逐一冻结。复用 designs_test.go 的 designTestApp 助手。
package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// errcodeBody 解析统一错误出口的 {"error","code"} 响应体。
type errcodeBody struct {
	Status int    `json:"-"`
	Error  string `json:"error"`
	Code   string `json:"code"`
}

// postErrcode 发一次 POST 并解析 status + {"error","code"} 响应。
func postErrcode(t *testing.T, app *fiber.App, path, payload string) errcodeBody {
	t.Helper()
	req := httptest.NewRequest(fiber.MethodPost, path, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	return doErrcode(t, app, req)
}

func doErrcode(t *testing.T, app *fiber.App, req *http.Request) errcodeBody {
	t.Helper()
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", req.Method, req.URL.Path, err)
	}
	var body errcodeBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	body.Status = resp.StatusCode
	return body
}

// TestErrcodeLoginInvalidCredentials 是 Task 2 的验收断言（spec §8 P0.6）：
// 错误密码登录返回 401 + {"error":"invalid email or password",
// "code":"AUTH_INVALID_CREDENTIALS"}。
func TestErrcodeLoginInvalidCredentials(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if _, err := st.CreateUser("errcode@test.local", "errcode", "pass123", true, nil); err != nil {
		t.Fatal(err)
	}

	got := postErrcode(t, app, "/api/auth/login",
		`{"email":"errcode@test.local","password":"wrong"}`)
	if got.Status != fiber.StatusUnauthorized {
		t.Fatalf("login status = %d, want 401; body=%+v", got.Status, got)
	}
	if got.Error != "invalid email or password" || got.Code != "AUTH_INVALID_CREDENTIALS" {
		t.Fatalf("login body = %+v, want error=%q code=%q",
			got, "invalid email or password", "AUTH_INVALID_CREDENTIALS")
	}
}

// TestErrcodeAuthUnauthenticated 覆盖 authMiddleware 挂码站点（server.go 475）：
// 无会话访问 /api/* → 401 + AUTH_UNAUTHENTICATED（status 冻结）。
func TestErrcodeAuthUnauthenticated(t *testing.T) {
	_, _, app, _ := designTestApp(t)

	got := postErrcode(t, app, "/api/repos/1/perceive", `{"kinds":["enum"]}`)
	if got.Status != fiber.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401; body=%+v", got.Status, got)
	}
	if got.Code != "AUTH_UNAUTHENTICATED" || got.Error != "authentication required or session expired" {
		t.Fatalf("unauth body = %+v, want code=AUTH_UNAUTHENTICATED", got)
	}
}

// TestErrcodeInvalidBody 覆盖 bodyErr 挂码（server.go 186，全部调用点随函数
// 一次性生效）：login 畸形 JSON → 400 + VALIDATION_INVALID_BODY。
func TestErrcodeInvalidBody(t *testing.T) {
	_, _, app, _ := designTestApp(t)

	got := postErrcode(t, app, "/api/auth/login", "{not json")
	if got.Status != fiber.StatusBadRequest {
		t.Fatalf("bad body status = %d, want 400; body=%+v", got.Status, got)
	}
	if got.Code != "VALIDATION_INVALID_BODY" {
		t.Fatalf("bad body code = %q, want VALIDATION_INVALID_BODY", got.Code)
	}
	if !strings.HasPrefix(got.Error, "invalid request body: ") {
		t.Fatalf("bad body error = %q, want prefix %q", got.Error, "invalid request body: ")
	}
}
