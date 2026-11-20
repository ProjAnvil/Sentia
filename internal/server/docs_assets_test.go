// docs_assets_test.go: folder-scoped document assets (2026-11-20) through the full HTTP
// stack — multipart upload with binary verification (a png-magic wrapper around garbage is
// rejected), the online-image fetch path against a local httptest server (real bytes pass,
// non-image 200s fail, private/loopback targets are refused), and the serving endpoint's
// content types. The loopback fetch target doubles as the SSRF guard's negative test: the
// online path must refuse it even though the test server is local.
package server

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// pngBytes builds a genuinely decodable 1x1 PNG.
func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDocAssetUploadAndServe(t *testing.T) {
	srv0, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	_, sr := commentsFixture(t, st)
	_ = srv0

	// Multipart upload of a real PNG → relative ref + API url.
	code, raw := postCommentMultipart(t, app, token, fmt.Sprintf("/api/docs/spec/%d/assets", sr.ID), "ignored",
		[]struct{ Name, Type, Content string }{{Name: "diagram.png", Type: "image/png", Content: string(pngBytes(t))}})
	if code != fiber.StatusOK {
		t.Fatalf("upload = %d %s", code, raw)
	}
	if !bytes.Contains([]byte(raw), []byte(`"ref":"assets/`)) || !bytes.Contains([]byte(raw), []byte(`"url":"/api/docs/spec/`)) {
		t.Fatalf("upload response lacks ref/url: %s", raw)
	}
	file := extractJSONString(t, raw, "name")
	dir := filepath.Join(srv0.DataDir, "doc-files", fmt.Sprintf("spec-%d", sr.ID), "assets")
	if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
		t.Fatalf("asset not stored in the document folder: %v", err)
	}

	// A PNG magic prefix over garbage fails the DecodeConfig check (stored-XSS/payload guard).
	bad := append([]byte("\x89PNG\r\n\x1a\n"), []byte("not really a png at all")...)
	code, raw = postCommentMultipart(t, app, token, fmt.Sprintf("/api/docs/spec/%d/assets", sr.ID), "ignored",
		[]struct{ Name, Type, Content string }{{Name: "evil.png", Type: "image/png", Content: string(bad)}})
	if code != fiber.StatusBadRequest {
		t.Fatalf("magic-prefix garbage accepted = %d %s", code, raw)
	}

	// Serving: whitelist content type + inline + nosniff.
	code2, raw2, hdr := doGet(t, app, token, fmt.Sprintf("/api/docs/spec/%d/assets/%s", sr.ID, file))
	if code2 != fiber.StatusOK || hdr.Get("Content-Type") != "image/png" || hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("serve = %d %s %s", code2, hdr.Get("Content-Type"), raw2[:min(40, len(raw2))])
	}

	// Bad type / unknown SR are rejected before touching the disk.
	code, _ = designReq(t, app, token, "POST", fmt.Sprintf("/api/docs/release/%d/assets", sr.ID), map[string]any{"urls": []string{"https://x/1.png"}})
	if code != fiber.StatusBadRequest {
		t.Fatalf("bad type = %d", code)
	}
	code, _ = designReq(t, app, token, "POST", "/api/docs/spec/99999/assets", map[string]any{"urls": []string{"https://x/1.png"}})
	if code != fiber.StatusNotFound {
		t.Fatalf("unknown SR = %d", code)
	}
}

func TestDocAssetOnlineFetch(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	_, sr := commentsFixture(t, st)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes(t))
		case "/fake.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("<html>not an image</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	// The LOCAL test server is loopback — the SSRF guard must refuse it in production mode,
	// proving private/loopback targets never get fetched (helper AND endpoint).
	_, _, bad, err := (&Server{St: st}).fetchOnlineImage(context.Background(), srv.URL+"/ok.png")
	if !bad || err == nil {
		t.Fatalf("loopback target accepted (SSRF guard broken): bad=%v err=%v", bad, err)
	}
	code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/docs/plan/%d/assets", sr.ID),
		map[string]any{"urls": []string{srv.URL + "/ok.png"}})
	if code != fiber.StatusBadRequest {
		t.Fatalf("loopback via endpoint = %d %s", code, raw)
	}

	// With the test seam on, the fetch behaves like a production public-host fetch.
	docAssetSSRFDisabled = true
	t.Cleanup(func() { docAssetSSRFDisabled = false })
	s2 := &Server{St: st}
	data, _, bad2, err2 := s2.fetchOnlineImage(context.Background(), srv.URL+"/ok.png")
	if bad2 || err2 != nil || len(data) == 0 {
		t.Fatalf("real online png rejected: bad=%v err=%v len=%d", bad2, err2, len(data))
	}
	code, raw = designReq(t, app, token, "POST", fmt.Sprintf("/api/docs/plan/%d/assets", sr.ID),
		map[string]any{"urls": []string{srv.URL + "/ok.png"}})
	if code != fiber.StatusOK || !bytes.Contains([]byte(raw), []byte(`"ref":"assets/`)) {
		t.Fatalf("online fetch via endpoint = %d %s", code, raw)
	}
	// Non-image bytes served with an image content type: sniff + DecodeConfig reject.
	_, _, bad3, err3 := s2.fetchOnlineImage(context.Background(), srv.URL+"/fake.jpg")
	if !bad3 || err3 == nil {
		t.Fatalf("html-as-jpeg accepted: bad=%v err=%v", bad3, err3)
	}
	// 404 upstream → not-bad upstream class.
	_, _, bad4, _ := s2.fetchOnlineImage(context.Background(), srv.URL+"/missing.png")
	if bad4 {
		t.Fatalf("404 upstream misclassified as caller-input error")
	}
	// Scheme guard.
	_, _, bad5, _ := s2.fetchOnlineImage(context.Background(), "ftp://example.com/x.png")
	if !bad5 {
		t.Fatalf("ftp scheme accepted")
	}
}

func extractJSONString(t *testing.T, raw, key string) string {
	t.Helper()
	i := bytes.Index([]byte(raw), []byte(`"`+key+`":"`))
	if i < 0 {
		t.Fatalf("key %s missing in %s", key, raw)
	}
	rest := raw[i+len(key)+4:]
	j := bytes.IndexByte([]byte(rest), '"')
	return rest[:j]
}

func doGet(t *testing.T, app *fiber.App, token, path string) (int, string, http.Header) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw), resp.Header
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
