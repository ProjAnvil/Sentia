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
			t.Errorf("ReadRepoFile(%q) 错误 = %v，期望 ErrTraversal", p, err)
		}
	}
}

func TestReadRepoFileBinary(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "blob.dat", "text\x00binary")
	if _, err := ReadRepoFile(root, "blob.dat", LineWindow{}); !errors.Is(err, ErrBinary) {
		t.Errorf("ReadRepoFile 二进制文件错误 = %v，期望 ErrBinary", err)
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
		t.Errorf("Content = %q，期望全量 %q", fc.Content, src)
	}
	if fc.Language != "go" {
		t.Errorf("Language = %q，期望 \"go\"", fc.Language)
	}
	if fc.Truncated {
		t.Error("Truncated = true，期望 false")
	}
	if fc.Path != "main.go" {
		t.Errorf("Path = %q，期望 \"main.go\"", fc.Path)
	}
	if fc.Size != int64(len(src)) {
		t.Errorf("Size = %d，期望 %d", fc.Size, len(src))
	}
	if fc.TotalLines != 3 {
		t.Errorf("TotalLines = %d，期望 3", fc.TotalLines)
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
		t.Error("Truncated = false，期望 true")
	}
	if len(fc.Content) > 1<<20 {
		t.Errorf("len(Content) = %d，期望 ≤ 1MB", len(fc.Content))
	}
	if fc.Content != src[:1<<20] {
		t.Error("Content 未按 1MB 边界截断")
	}
	if fc.Size != int64(len(src)) {
		t.Errorf("Size = %d，期望真实文件大小 %d", fc.Size, len(src))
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
		t.Errorf("TotalLines = %d，期望 60", fc.TotalLines)
	}
	if want := strings.Join(lines[10:30], "\n"); fc.Content != want { // lines 11–30
		t.Errorf("Content = %q，期望第 11–30 行 %q", fc.Content, want)
	}
	if fc.Offset != 10 || fc.Limit != 20 {
		t.Errorf("Offset/Limit = %d/%d，期望回显 10/20", fc.Offset, fc.Limit)
	}
	if fc.Truncated {
		t.Error("Truncated = true，期望 false")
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
		t.Errorf("符号链接逃逸错误 = %v，期望 ErrTraversal", err)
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
			t.Errorf("DetectLanguage(%q) = %q，期望 %q", c.ext, got, c.want)
		}
	}
}
