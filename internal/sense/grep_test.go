// grep_test.go: the local regex search used by the chat agent's sentia_grep
// tool — hidden paths and large files are skipped, regex is case-sensitive by
// default, and hits/lines are capped.
package sense

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeGrepFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGrepRegexAndHiddenExclusion(t *testing.T) {
	root := t.TempDir()
	writeGrepFile(t, filepath.Join(root, "a.go"), "retry policy\nother line\n")
	writeGrepFile(t, filepath.Join(root, "sub", "b.md"), "Retry case here\n")
	writeGrepFile(t, filepath.Join(root, ".hidden", "secret.txt"), "retry hidden\n")

	hits, err := Grep(root, `(?i)retry`, GrepOptions{MaxHits: 10, MaxLines: 100, MaxFileBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Fatalf("hits = %+v, want two matches and no hidden path", hits)
	}
	if hits[0].Path != "a.go" || hits[0].Line != 1 || !strings.Contains(hits[0].Text, "retry") {
		t.Fatalf("first hit = %+v, want a.go:1", hits[0])
	}
	if hits[1].Path != filepath.Join("sub", "b.md") {
		t.Fatalf("second hit path = %q, want sub/b.md", hits[1].Path)
	}
}

func TestGrepCapsHitsLinesAndLargeFiles(t *testing.T) {
	root := t.TempDir()
	writeGrepFile(t, filepath.Join(root, "one.txt"), "hit 1\nhit 2\n")
	writeGrepFile(t, filepath.Join(root, "two.txt"), "hit 3\nhit 4\n")
	writeGrepFile(t, filepath.Join(root, "big.txt"), strings.Repeat("hit big\n", 1000))

	hits, err := Grep(root, `hit`, GrepOptions{MaxHits: 3, MaxLines: 1, MaxFileBytes: 128})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Fatalf("hits = %+v, want one line per small file and no large file", hits)
	}
	for _, h := range hits {
		if h.Line != 1 {
			t.Fatalf("hit line = %d, want only the first line of each file", h.Line)
		}
	}
}

func TestGrepInvalidRegex(t *testing.T) {
	if _, err := Grep(t.TempDir(), "[", GrepOptions{}); err == nil {
		t.Fatal("an invalid regex must return an error, not silently match nothing")
	}
}
