// fileread_test.go: unit tests for the repo file reader — path traversal and symlink-escape rejection,
// binary detection, full-file mode, 1MB truncation, line-window semantics, language allowlist mapping.
package sense

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFixture writes the file name under dir (parent dirs auto-created).
func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadRepoFileTraversal(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "ok.txt", "fine")
	for _, p := range []string{"../escape", "/etc/passwd", "sub/../../out"} {
		if _, err := ReadRepoFile(root, p, LineWindow{}); !errors.Is(err, ErrTraversal) {
			t.Errorf("ReadRepoFile(%q) error = %v, want ErrTraversal", p, err)
		}
	}
}

func TestReadRepoFileBinary(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "blob.dat", "text\x00binary")
	if _, err := ReadRepoFile(root, "blob.dat", LineWindow{}); !errors.Is(err, ErrBinary) {
		t.Errorf("ReadRepoFile binary-file error = %v, want ErrBinary", err)
	}
}

func TestReadRepoFileFullMode(t *testing.T) {
	root := t.TempDir()
	src := "package main\n\nfunc main() {}\n"
	writeFixture(t, root, "main.go", src)
	fc, err := ReadRepoFile(root, "main.go", LineWindow{})
	if err != nil {
		t.Fatal(err)
	}
	if fc.Content != src {
		t.Errorf("Content = %q, want full content %q", fc.Content, src)
	}
	if fc.Language != "go" {
		t.Errorf("Language = %q, want \"go\"", fc.Language)
	}
	if fc.Truncated {
		t.Error("Truncated = true, want false")
	}
	if fc.Path != "main.go" {
		t.Errorf("Path = %q, want \"main.go\"", fc.Path)
	}
	if fc.Size != int64(len(src)) {
		t.Errorf("Size = %d, want %d", fc.Size, len(src))
	}
	if fc.TotalLines != 3 {
		t.Errorf("TotalLines = %d, want 3", fc.TotalLines)
	}
}

func TestReadRepoFileTruncate(t *testing.T) {
	root := t.TempDir()
	src := strings.Repeat("a\n", 800<<10) // 1.6MB text, between 1MB and 10MB
	writeFixture(t, root, "big.txt", src)
	fc, err := ReadRepoFile(root, "big.txt", LineWindow{})
	if err != nil {
		t.Fatal(err)
	}
	if !fc.Truncated {
		t.Error("Truncated = false, want true")
	}
	if len(fc.Content) > 1<<20 {
		t.Errorf("len(Content) = %d, want <= 1MB", len(fc.Content))
	}
	if fc.Content != src[:1<<20] {
		t.Error("Content was not truncated at the 1MB boundary")
	}
	if fc.Size != int64(len(src)) {
		t.Errorf("Size = %d, want the real file size %d", fc.Size, len(src))
	}
}

func TestReadRepoFileWindow(t *testing.T) {
	root := t.TempDir()
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = fmt.Sprintf("line%02d", i+1)
	}
	writeFixture(t, root, "win.txt", strings.Join(lines, "\n")+"\n")
	fc, err := ReadRepoFile(root, "win.txt", LineWindow{Offset: 10, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if fc.TotalLines != 60 {
		t.Errorf("TotalLines = %d, want 60", fc.TotalLines)
	}
	if want := strings.Join(lines[10:30], "\n"); fc.Content != want { // lines 11–30
		t.Errorf("Content = %q, want lines 11-30 %q", fc.Content, want)
	}
	if fc.Offset != 10 || fc.Limit != 20 {
		t.Errorf("Offset/Limit = %d/%d, want echoed 10/20", fc.Offset, fc.Limit)
	}
	if fc.Truncated {
		t.Error("Truncated = true, want false")
	}
}

func TestReadRepoFileSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("top secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "leak.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRepoFile(root, "leak.txt", LineWindow{}); !errors.Is(err, ErrTraversal) {
		t.Errorf("symlink escape error = %v, want ErrTraversal", err)
	}
}

func TestDetectLanguage(t *testing.T) {
	cases := []struct{ ext, want string }{
		{".go", "go"},
		{"go", "go"},
		{".GO", "go"},
		{".ts", "ts"},
		{".tsx", "tsx"},
		{".vue", "vue"},
		{".sql", "sql"},
		{".yaml", "yaml"},
		{".yml", "yaml"},
		{".json", "json"},
		{".md", "md"},
		{".java", "java"},
		{".py", "py"},
		{".rs", "rs"},
		{".sh", "sh"},
		{".js", "js"},
		{".css", "css"},
		{".html", "html"},
		{".xml", "xml"},
		{".proto", "proto"},
		{".toml", "toml"},
		{".exe", ""},
		{".", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := DetectLanguage(c.ext); got != c.want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", c.ext, got, c.want)
		}
	}
}
