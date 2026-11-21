// md_assets_test.go: context-scoped markdown assets for item forms (2026-11-21) through
// the full HTTP stack — multipart upload with binary verification, the ctx→write-action
// gate (product holds feature:write but not defect:write), and the serving endpoint.
package server

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// postMDAssetMultipart uploads files plus the ctx form field through multipart.
func postMDAssetMultipart(t *testing.T, app *fiber.App, token, ctx string, files []struct{ Name, Type, Content string }) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("ctx", ctx)
	for i, f := range files {
		pw, err := mw.CreateFormFile(fmt.Sprintf("files[%d]", i), f.Name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = pw.Write([]byte(f.Content))
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/api/md-assets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("app.Test(POST /api/md-assets): %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, unwrapAPIEnvelope(string(raw))
}

func TestMDAssetUploadAndServe(t *testing.T) {
	srv, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}

	// Admin upload ctx=defect → relative ref + md-files url, stored under <dataDir>/md-files/.
	code, raw := postMDAssetMultipart(t, app, token, "defect", []struct{ Name, Type, Content string }{
		{Name: "shot.png", Type: "image/png", Content: string(pngBytes(t))},
	})
	if code != fiber.StatusOK {
		t.Fatalf("upload = %d %s", code, raw)
	}
	if !bytes.Contains([]byte(raw), []byte(`"ref":"assets/`)) || !bytes.Contains([]byte(raw), []byte(`"url":"/api/md-files/`)) {
		t.Fatalf("upload response lacks ref/url: %s", raw)
	}
	file := extractJSONString(t, raw, "name")
	if _, err := os.Stat(filepath.Join(srv.DataDir, "md-files", file)); err != nil {
		t.Fatalf("asset not stored under md-files/: %v", err)
	}

	// The ctx gate mirrors the entity's own create action: product holds feature:write
	// but NOT defect:write (seed matrix) — the same upload flips on the ctx alone.
	pm, err := st.CreateUser("pm-md@test.local", "pm", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	pmToken, err := st.CreateSession(pm.ID)
	if err != nil {
		t.Fatal(err)
	}
	png := []struct{ Name, Type, Content string }{{Name: "x.png", Type: "image/png", Content: string(pngBytes(t))}}
	if code, _ = postMDAssetMultipart(t, app, pmToken, "defect", png); code != fiber.StatusForbidden {
		t.Fatalf("product ctx=defect = %d, want 403", code)
	}
	if code, _ = postMDAssetMultipart(t, app, pmToken, "feature", png); code != fiber.StatusOK {
		t.Fatalf("product ctx=feature = %d, want 200", code)
	}

	// Unknown ctx rejected before any write-permission consult.
	if code, _ = postMDAssetMultipart(t, app, token, "release", png); code != fiber.StatusBadRequest {
		t.Fatalf("unknown ctx = %d, want 400", code)
	}
	// A PNG magic prefix over garbage fails the DecodeConfig check.
	bad := append([]byte("\x89PNG\r\n\x1a\n"), []byte("not really a png at all")...)
	if code, _ = postMDAssetMultipart(t, app, token, "defect", []struct{ Name, Type, Content string }{
		{Name: "evil.png", Type: "image/png", Content: string(bad)},
	}); code != fiber.StatusBadRequest {
		t.Fatalf("magic-prefix garbage accepted = %d", code)
	}

	// Serving: whitelist content type + inline + nosniff; unknown names 404.
	code2, raw2, hdr := doGet(t, app, token, "/api/md-files/"+file)
	if code2 != fiber.StatusOK || hdr.Get("Content-Type") != "image/png" || hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("serve = %d %s ct=%s", code2, raw2[:min(len(raw2), 40)], hdr.Get("Content-Type"))
	}
	if code3, _, _ := doGet(t, app, token, "/api/md-files/no-such.png"); code3 != fiber.StatusNotFound {
		t.Fatalf("unknown asset = %d, want 404", code3)
	}
}
