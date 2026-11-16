// fileread.go: the repository file reader — the single file-content read entry shared by MCP tools
// and the Web file API. Provides path-traversal and symlink-escape protection, first-8KB NUL binary
// detection, a 10MB hard cap, 1MB full-text truncation, windowed line reads, and an extension->language whitelist mapping.
package sense

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Size and detection thresholds (bytes).
const (
	maxFullBytes     = 1 << 20  // 1MB: content cap in full-file mode, truncated beyond
	maxFileBytes     = 10 << 20 // 10MB: hard cap, rejected outright
	binaryProbeBytes = 8 << 10  // 8KB: NUL-byte binary probe window
)

// File-read sentinel errors: callers discriminate with errors.Is.
var (
	ErrTraversal = errors.New("sense: path escapes repository root (traversal or symlink escape)")
	ErrBinary    = errors.New("sense: binary file")
	ErrTooLarge  = errors.New("sense: file exceeds 10MB limit")
)

// FileContent is the result of one read. Size records the true file size; in window mode
// Offset/Limit echo the request parameters, and TotalLines is always the full file's line count. The json tags
// let MCP tools and the file API serialize directly (snake_case, AI-client facing).
type FileContent struct {
	Path       string `json:"path"`
	Content    string `json:"content"`
	Language   string `json:"language"`
	Size       int64  `json:"size"`
	Truncated  bool   `json:"truncated"`
	TotalLines int    `json:"total_lines"`
	Offset     int    `json:"offset"`
	Limit      int    `json:"limit"`
}

// LineWindow is a line-window request: Offset is the 0-based line number, Limit the line count.
// The zero value (Limit<=0) means full-file mode.
type LineWindow struct {
	Offset int
	Limit  int
}

// langByExt is the extension->language whitelist; anything outside returns an empty string; yml folds into yaml.
var langByExt = map[string]string{
	"go": "go", "ts": "ts", "tsx": "tsx", "vue": "vue", "sql": "sql",
	"yaml": "yaml", "yml": "yaml", "json": "json", "md": "md", "java": "java",
	"py": "py", "rs": "rs", "sh": "sh", "js": "js", "css": "css",
	"html": "html", "xml": "xml", "proto": "proto", "toml": "toml",
}

// DetectLanguage maps an extension to a whitelisted language identifier; accepts dotted or undotted,
// case-insensitive input; unknown extensions return an empty string.
func DetectLanguage(ext string) string {
	return langByExt[strings.ToLower(strings.TrimPrefix(ext, "."))]
}

// ReadRepoFile reads the file at relPath inside the root repository.
// Safety: absolute paths and relative paths that escape after Clean are rejected up front; the joined result
// must still sit inside root after EvalSymlinks resolution (symlink-escape guard).
// Content policy: probe the first 8KB for NUL bytes first (ErrBinary); over 10MB is rejected
// outright (ErrTooLarge); in full-file mode 1MB-10MB is truncated to the first 1MB with
// Truncated set; in line-window mode (win.Limit>0) Content holds only the window lines.
func ReadRepoFile(root, relPath string, win LineWindow) (FileContent, error) {
	// Reject up front: absolute paths and relative paths escaping root after Clean.
	if filepath.IsAbs(relPath) {
		return FileContent{}, ErrTraversal
	}
	clean := filepath.Clean(relPath)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return FileContent{}, ErrTraversal
	}
	// Symlink resolution: take real paths of both root and target before the containment check.
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return FileContent{}, err
	}
	real, err := filepath.EvalSymlinks(filepath.Join(rootReal, clean))
	if err != nil {
		return FileContent{}, err
	}
	if real != rootReal && !strings.HasPrefix(real, rootReal+string(filepath.Separator)) {
		return FileContent{}, ErrTraversal
	}
	// Hard size cap and content read (≤10MB guaranteed here). Both open
	// boundaries go through longPath: on Windows it lifts the 260-char
	// MAX_PATH limit for deep repo paths (\\?\ prefix); on unix it is the
	// identity. Everything above (traversal checks, EvalSymlinks) works
	// on the unprefixed path so the containment compare stays plain.
	fi, err := os.Stat(longPath(real))
	if err != nil {
		return FileContent{}, err
	}
	if fi.Size() > maxFileBytes {
		return FileContent{}, ErrTooLarge
	}
	data, err := os.ReadFile(longPath(real))
	if err != nil {
		return FileContent{}, err
	}
	// Probe the first 8KB for NUL to detect binary.
	probe := data
	if len(probe) > binaryProbeBytes {
		probe = probe[:binaryProbeBytes]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		return FileContent{}, ErrBinary
	}
	lines := splitLines(data)
	fc := FileContent{
		Path:       clean,
		Language:   DetectLanguage(filepath.Ext(clean)),
		Size:       fi.Size(),
		TotalLines: len(lines),
	}
	if win.Limit > 0 {
		// line-window mode: take only the window lines; negative Offset and out-of-range endpoints clamp to the file range.
		fc.Offset, fc.Limit = win.Offset, win.Limit
		start := max(win.Offset, 0)
		end := len(lines)
		if win.Limit < end-start {
			end = start + win.Limit
		}
		if start < end {
			fc.Content = strings.Join(lines[start:end], "\n")
		}
		return fc, nil
	}
	// full-file mode: 1MB-10MB truncated to the first 1MB.
	if len(data) > maxFullBytes {
		fc.Content = string(data[:maxFullBytes])
		fc.Truncated = true
	} else {
		fc.Content = string(data)
	}
	return fc, nil
}

// splitLines splits on \n and drops the empty tail element produced by a trailing newline; an empty file returns nil.
func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
