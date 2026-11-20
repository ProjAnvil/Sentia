// comments_test.go: forum-style doc comment threads (2026-11-20 ruling) through the full HTTP
// stack: list/post/edit roundtrip per entity type, multipart attachments (whitelist + serving
// content types), author-or-admin edit authorization, and the typed project gates.
package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// commentsFixture builds one project + feature + system requirement to comment on.
func commentsFixture(t *testing.T, st *store.Store) (*model.Feature, *model.SystemRequirement) {
	t.Helper()
	p := &model.Project{Name: "comments-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "cust-svc", URL: t.TempDir()}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "评论承载功能", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	sr := &model.SystemRequirement{FeatureID: f.ID, RepoID: r.ID, Title: "客户档案 @ cust-svc"}
	if err := st.CreateSystemRequirement(sr); err != nil {
		t.Fatal(err)
	}
	return f, sr
}

// postCommentMultipart posts one comment with N attachment parts through the real multipart path.
func postCommentMultipart(t *testing.T, app *fiber.App, token, path, body string, files []struct{ Name, Type, Content string }) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("body", body)
	for i, f := range files {
		pw, err := mw.CreateFormFile(fmt.Sprintf("files[%d]", i), f.Name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = pw.Write([]byte(f.Content))
	}
	mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("app.Test(POST %s): %v", path, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, unwrapAPIEnvelope(string(raw))
}

func TestDocCommentsFlow(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	f, sr := commentsFixture(t, st)

	// Empty thread answers 200 [].
	code, raw := designReq(t, app, token, "GET", fmt.Sprintf("/api/comments/feature/%d", f.ID), nil)
	if code != fiber.StatusOK || strings.TrimSpace(raw) != "[]" {
		t.Fatalf("empty thread = %d %s (want 200 [])", code, raw)
	}

	// Post with one image + one document attachment through multipart.
	files := []struct{ Name, Type, Content string }{
		{Name: "shot.png", Type: "image/png", Content: "\x89PNG fake"},
		{Name: "spec.docx", Type: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Content: "doc"},
	}
	code, raw = postCommentMultipart(t, app, token, fmt.Sprintf("/api/comments/spec/%d", sr.ID), "v2 评审意见：补充 EC-5 边界场景", files)
	if code != fiber.StatusOK {
		t.Fatalf("post spec comment = %d %s", code, raw)
	}
	if !strings.Contains(raw, `"attachments":"[{`) || !strings.Contains(raw, "shot.png") || !strings.Contains(raw, "spec.docx") {
		t.Fatalf("comment attachments missing in response: %s", raw)
	}

	// A second comment lands on the same thread (oldest first).
	code, _ = designReq(t, app, token, "POST", fmt.Sprintf("/api/comments/feature/%d", f.ID), map[string]any{"body": "not multipart"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("json body post should fail on missing form body, got %d", code)
	}
	code, raw = postCommentMultipart(t, app, token, fmt.Sprintf("/api/comments/feature/%d", f.ID), "需求确认：绿色通道仅上浮单笔", nil)
	if code != fiber.StatusOK {
		t.Fatalf("post feature comment = %d %s", code, raw)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/comments/feature/%d", f.ID), nil)
	if code != fiber.StatusOK || !strings.Contains(raw, "绿色通道") {
		t.Fatalf("feature thread after post = %d %s", code, raw)
	}

	// plan is a distinct thread from spec on the same system requirement.
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/comments/plan/%d", sr.ID), nil)
	if code != fiber.StatusOK || strings.Contains(raw, "评审意见") {
		t.Fatalf("plan thread should be empty (spec comment must not leak): %d %s", code, raw)
	}

	// Serve the stored image: whitelist content type + inline disposition + nosniff.
	var cm model.DocComment
	if err := st.DB().Where("entity_type = ? AND entity_id = ?", "spec", sr.ID).First(&cm).Error; err != nil {
		t.Fatal(err)
	}
	atts := []struct {
		Name string `json:"name"`
		File string `json:"file"`
	}{}
	if err := json.Unmarshal([]byte(cm.Attachments), &atts); err != nil || len(atts) != 2 {
		t.Fatalf("attachments decode: %v %+v", err, cm.Attachments)
	}
	req := httptest.NewRequest("GET", "/api/comment-files/"+atts[0].File, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusOK || resp.Header.Get("Content-Type") != "image/png" ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("image serve = %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("X-Content-Type-Options"))
	}
	// The docx attachment downloads with an attachment disposition.
	req2 := httptest.NewRequest("GET", "/api/comment-files/"+atts[1].File, nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	resp2, _ := app.Test(req2, 10000)
	if resp2.StatusCode != fiber.StatusOK || !strings.HasPrefix(resp2.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("docx serve disposition = %q", resp2.Header.Get("Content-Disposition"))
	}

	// Bad type and unknown entity are rejected before any write.
	code, _ = designReq(t, app, token, "GET", fmt.Sprintf("/api/comments/release/%d", f.ID), nil)
	if code != fiber.StatusBadRequest {
		t.Fatalf("bad type = %d (want 400)", code)
	}
	code, _ = designReq(t, app, token, "GET", "/api/comments/feature/99999", nil)
	if code != fiber.StatusNotFound {
		t.Fatalf("unknown feature = %d (want 404)", code)
	}
}

func TestDocCommentEditAuthorization(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	_, sr := commentsFixture(t, st)

	code, raw := postCommentMultipart(t, app, token, fmt.Sprintf("/api/comments/spec/%d", sr.ID), "初稿意见", nil)
	if code != fiber.StatusOK {
		t.Fatalf("post = %d %s", code, raw)
	}
	var list []model.DocComment
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/comments/spec/%d", sr.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("list = %d %s", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil || len(list) != 1 {
		t.Fatalf("list decode: %v %s", err, raw)
	}
	cm := list[0]

	// The author edits: body rewrites, edited flips on.
	code, _ = designReq(t, app, token, "PUT", fmt.Sprintf("/api/comments/%d", cm.ID), map[string]any{"body": "修订后的意见"})
	if code != fiber.StatusOK {
		t.Fatalf("author edit = %d", code)
	}
	got, _ := st.GetDocComment(cm.ID)
	if got.Body != "修订后的意见" || !got.Edited {
		t.Fatalf("edit result = %+v", got)
	}

	// Another member (plain non-admin user) may not edit someone else's comment.
	otherUser, err := st.CreateUser("other@test.local", "other", "pass123", false, []string{"testing"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := st.CreateSession(otherUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, _ = designReq(t, app, otherToken, "PUT", fmt.Sprintf("/api/comments/%d", cm.ID), map[string]any{"body": "hijack"})
	if code != fiber.StatusForbidden {
		t.Fatalf("non-author edit = %d (want 403)", code)
	}

	// Empty body is rejected.
	code, _ = designReq(t, app, token, "PUT", fmt.Sprintf("/api/comments/%d", cm.ID), map[string]any{"body": "  "})
	if code != fiber.StatusBadRequest {
		t.Fatalf("empty edit = %d (want 400)", code)
	}
}
