//go:build !windows

package sense

// longPath is a no-op on unix: the 260-char MAX_PATH limit (and the \\?\
// extended-length prefix that lifts it) is a Windows-only concern, so
// the open/stat boundaries of ReadRepoFile compile to plain os calls.
func longPath(p string) string { return p }
