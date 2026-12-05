package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

func TestKBCreateStandaloneWithoutRepo(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "standalone-kb", Key: "STAND"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, admin, "POST", "/api/kb/bases/create", map[string]any{
		"project_id": project.ID,
		"name":       "Product Docs / 2026",
	})
	if code != fiber.StatusOK {
		t.Fatalf("create standalone KB = %d %s, want 200", code, raw)
	}
	bases, err := st.ListProjectKBBases(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bases) != 1 {
		t.Fatalf("bases = %d, want 1", len(bases))
	}
	if bases[0].Name != "Product Docs / 2026" || bases[0].Origin != "standalone" {
		t.Fatalf("base = %+v, want standalone base", bases[0])
	}
	var index model.KBIndex
	if err := st.DB().Where("id = ?", bases[0].IndexID).First(&index).Error; err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(index.RootPath)
	if err != nil || !info.IsDir() {
		t.Fatalf("base root %q is not a directory: %v", index.RootPath, err)
	}
	if !strings.Contains(filepath.ToSlash(index.RootPath), "/kb/STAND/bases/Product-Docs-2026") {
		t.Fatalf("base root %q does not use the sanitized slug", index.RootPath)
	}
}

func TestKBCreateStandaloneRejectsDuplicateName(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Name: "dup-kb", Key: "DUP"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{"project_id": project.ID, "name": "Same Name"}
	code, raw := designReq(t, app, admin, "POST", "/api/kb/bases/create", payload)
	if code != fiber.StatusOK {
		t.Fatalf("create #1 = %d %s, want 200", code, raw)
	}
	code, raw = designReq(t, app, admin, "POST", "/api/kb/bases/create", payload)
	if code != fiber.StatusConflict || kbConfigErrBody(t, raw).Code != "CONFLICT" {
		t.Fatalf("duplicate create = %d %s, want 409 CONFLICT", code, raw)
	}
	bases, err := st.ListProjectKBBases(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bases) != 1 {
		t.Fatalf("bases = %d, want 1", len(bases))
	}
}

func TestKBCreateStandaloneValidatesInput(t *testing.T) {
	_, _, app, admin := designTestApp(t)
	code, raw := designReq(t, app, admin, "POST", "/api/kb/bases/create", map[string]any{
		"project_id": 1,
		"name":       "   ",
	})
	if code != fiber.StatusBadRequest {
		t.Fatalf("blank name = %d %s, want 400", code, raw)
	}
}

func TestKBBaseSlug(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Product Docs", "Product-Docs"},
		{"../etc/passwd", "etc-passwd"},
		{"   ", "kb"},
		{"a_b-c.1", "a_b-c-1"},
		{"中文 知识库", "中文-知识库"},
	}
	for _, tc := range cases {
		if got := kbBaseSlug(tc.in); got != tc.want {
			t.Errorf("kbBaseSlug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
