//go:build !windows

package sense

import "testing"

// TestLongPathIdentityNoop pins the unix contract: the open/stat
// boundaries of ReadRepoFile compile to plain os calls.
func TestLongPathIdentityNoop(t *testing.T) {
	for _, p := range []string{"", "/tmp/repo", "relative/x.go", `C:\repo\y.go`} {
		if got := longPath(p); got != p {
			t.Fatalf("longPath(%q) = %q, want identity", p, got)
		}
	}
}
