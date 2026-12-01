// grep.go: the local regex search behind the chat agent's sentia_grep tool.
// It walks regular files only, skips hidden path segments and large/binary
// files, and caps both the lines scanned per file and the returned hits.
package sense

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// GrepOptions bounds one search. Zero fields take the defaults below.
type GrepOptions struct {
	MaxHits      int
	MaxLines     int
	MaxFileBytes int64
}

// GrepHit is one matching line. Path is relative to the searched root.
type GrepHit struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

const (
	grepDefaultHits      = 50
	grepDefaultLines     = 2000
	grepDefaultFileBytes = 2 << 20
)

var errGrepDone = errors.New("sense: grep hit limit reached")

// Grep searches root with a Go regular expression. Matches are returned in
// filepath.WalkDir order (lexical), with 1-based line numbers and no trailing
// newline in Text. An invalid pattern is an error; unreadable files are skipped.
func Grep(root, pattern string, opts GrepOptions) ([]GrepHit, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex %q: %w", pattern, err)
	}
	if opts.MaxHits <= 0 {
		opts.MaxHits = grepDefaultHits
	}
	if opts.MaxLines <= 0 {
		opts.MaxLines = grepDefaultLines
	}
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = grepDefaultFileBytes
	}

	hits := make([]GrepHit, 0, opts.MaxHits)
	walkErr := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable file or directory: skip, never fail the search
		}
		if p == root {
			return nil
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.Size() > opts.MaxFileBytes {
			return nil
		}
		data, err := os.ReadFile(longPath(p))
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		for i, line := range strings.Split(string(data), "\n") {
			if i >= opts.MaxLines {
				break
			}
			if re.MatchString(line) {
				hits = append(hits, GrepHit{Path: rel, Line: i + 1, Text: line})
				if len(hits) >= opts.MaxHits {
					return errGrepDone
				}
			}
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errGrepDone) {
		return nil, walkErr
	}
	return hits, nil
}
