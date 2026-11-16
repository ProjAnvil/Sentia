//go:build windows

package sense

import (
	"path/filepath"
	"strings"
)

// longPath returns the extended-length (\\?\-prefixed) form of an
// absolute path so reads and stats of deep repository paths (>260 chars,
// the MAX_PATH limit) succeed. Applied only at the open/stat boundaries
// of ReadRepoFile — the single file-content read entry shared by the Web
// file API and the MCP tools (spec D8 lineage: deep repo paths must read
// on Windows like anywhere else). Rules: already-prefixed and relative
// paths pass through unchanged (relative paths are left to the os
// package's own normalization, which accounts for the working
// directory); forward slashes are normalized to backslashes because the
// prefix disables all path parsing; UNC shares take the \\?\UNC\ form.
func longPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) || !filepath.IsAbs(p) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + strings.TrimPrefix(p, `\\`)
	}
	return `\\?\` + strings.ReplaceAll(p, `/`, `\`)
}
