// tools_files_test.go: Sentia's own file-read tool. Roots come from the current
// project's docs KB, its manual KBs, and <DataDir>/scv/repos; nothing else
// is reachable, and traversal / symlink escapes are refused.
package agenttools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sentia/internal/sense"
)

func readFileFixture(t *testing.T) (*Deps, string, string, string, string) {
	t.Helper()
	st, u := fixture(t)
	storage := t.TempDir()
	docs := filepath.Join(storage, "kb", "P0001", "docs")
	manual := filepath.Join(storage, "manual-kb")
	scvHome := filepath.Join(t.TempDir(), "scv")
	scv := filepath.Join(scvHome, "repos", "demo")
	for _, dir := range []string{docs, manual, scv} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.AddKBBase(1, "manual", manual, "manual", u.ID); err != nil {
		t.Fatal(err)
	}
	return &Deps{St: st, User: u, ProjectID: 1, StorageRoot: storage, SCVHome: scvHome}, docs, manual, scv, storage
}

func writeLines(t *testing.T, path string, n int) {
	t.Helper()
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "line%d\n", i)
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runReadFile(t *testing.T, d *Deps, path string, extra map[string]any) (Result, error) {
	t.Helper()
	args := map[string]any{"path": path}
	for k, v := range extra {
		args[k] = v
	}
	return entry(t, "sentia_read_file").Run(context.Background(), d, args)
}

func TestReadFileLineWindow(t *testing.T) {
	d, docs, _, _, _ := readFileFixture(t)
	path := filepath.Join(docs, "note.md")
	writeLines(t, path, 5)

	res, err := runReadFile(t, d, path, map[string]any{"offset": float64(1), "limit": float64(2)})
	if err != nil {
		t.Fatal(err)
	}
	fc, ok := res.Card.(sense.FileContent)
	if !ok {
		t.Fatalf("read card = %T, want sense.FileContent", res.Card)
	}
	if fc.Content != "line1\nline2" || fc.TotalLines != 5 || fc.Offset != 1 || fc.Limit != 2 {
		t.Fatalf("window = %+v, want lines 1-2 of 5", fc)
	}
	if strings.Contains(res.Content, "line0") {
		t.Fatalf("result must not leak lines outside the window: %q", res.Content)
	}
}

func TestReadFileDefaultAndCap(t *testing.T) {
	d, docs, _, _, _ := readFileFixture(t)
	path := filepath.Join(docs, "note.md")
	writeLines(t, path, 3)

	_, _ = runReadFile(t, d, path, nil)
	res, err := runReadFile(t, d, path, map[string]any{"limit": float64(5000)})
	if err != nil {
		t.Fatal(err)
	}
	fc := res.Card.(sense.FileContent)
	if fc.Limit != 2000 {
		t.Fatalf("limit = %d, want the 2000-line cap", fc.Limit)
	}
	defaultRes, _ := runReadFile(t, d, path, nil)
	if got := defaultRes.Card.(sense.FileContent).Limit; got != 200 {
		t.Fatalf("default limit = %d, want 200", got)
	}
}

func TestReadFileAllowedRoots(t *testing.T) {
	d, docs, manual, scv, _ := readFileFixture(t)
	for _, dir := range []string{docs, manual, scv} {
		path := filepath.Join(dir, "sample.go")
		writeLines(t, path, 2)
		res, err := runReadFile(t, d, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.Content, "line0") {
			t.Fatalf("file under %s was refused: %q", dir, res.Content)
		}
	}
}

func TestReadFileRejectsTraversalAndOutsideRoots(t *testing.T) {
	d, _, _, _, storage := readFileFixture(t)
	outside := filepath.Join(filepath.Dir(storage), "outside.txt")
	writeLines(t, outside, 2)

	res, err := runReadFile(t, d, "../outside.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "TRAVERSAL") {
		t.Fatalf("traversal content = %q, want an actionable refusal", res.Content)
	}
	res2, _ := runReadFile(t, d, outside, nil)
	if !strings.Contains(res2.Content, "OUTSIDE_ALLOWED_ROOT") {
		t.Fatalf("outside-root content = %q, want an actionable refusal", res2.Content)
	}
}

func runGrepForTest(t *testing.T, d *Deps, args map[string]any) (Result, error) {
	t.Helper()
	return entry(t, "sentia_grep").Run(context.Background(), d, args)
}

func TestGrepToolScopedRootsAndLimit(t *testing.T) {
	d, docs, _, _, _ := readFileFixture(t)
	writeLines(t, filepath.Join(docs, "a.md"), 3)
	writeGrepFile := filepath.Join(docs, "b.md")
	if err := os.WriteFile(writeGrepFile, []byte("line0\nline1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := runGrepForTest(t, d, map[string]any{
		"pattern": "line",
		"root":    docs,
		"limit":   float64(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "a.md:1") || !strings.Contains(res.Content, "line0") {
		t.Fatalf("grep content = %q, want an a.md hit with its line", res.Content)
	}
	hits, ok := res.Card.([]sense.GrepHit)
	if !ok || len(hits) != 2 {
		t.Fatalf("grep card = %T %+v, want two capped hits", res.Card, res.Card)
	}
}

func TestGrepToolRejectsInvalidPatternAndRoot(t *testing.T) {
	d, docs, _, _, _ := readFileFixture(t)
	res, err := runGrepForTest(t, d, map[string]any{"pattern": "[", "root": docs})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "INVALID_PATTERN") {
		t.Fatalf("invalid regex content = %q, want an actionable refusal", res.Content)
	}
	res2, _ := runGrepForTest(t, d, map[string]any{"pattern": "line", "root": t.TempDir()})
	if !strings.Contains(res2.Content, "OUTSIDE_ALLOWED_ROOT") {
		t.Fatalf("outside root content = %q, want an actionable refusal", res2.Content)
	}
}

func TestReadFileMissingFile(t *testing.T) {
	d, docs, _, _, _ := readFileFixture(t)
	res, err := runReadFile(t, d, filepath.Join(docs, "missing.md"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "FILE_NOT_FOUND") {
		t.Fatalf("missing file content = %q, want an actionable FILE_NOT_FOUND message", res.Content)
	}
}
