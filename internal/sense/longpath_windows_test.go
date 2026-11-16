//go:build windows

package sense

import "testing"

// TestLongPathPrefixing pins the Windows normalization rules of the
// ReadRepoFile open/stat boundary helper. Pure string logic, so it runs
// anywhere a Windows test binary can run (a Windows CI runner; a darwin
// host can compile it via GOOS=windows go test -c but not execute it).
func TestLongPathPrefixing(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{`C:\repo\deep\a.go`, `\\?\C:\repo\deep\a.go`},       // drive path: prefixed
		{`C:/repo/fwd/a.go`, `\\?\C:\repo\fwd\a.go`},         // forward slashes normalized
		{`\\?\C:\already\a.go`, `\\?\C:\already\a.go`},       // already extended: untouched
		{`\\?\UNC\srv\share\a.go`, `\\?\UNC\srv\share\a.go`}, // already extended UNC: untouched
		{`\\srv\share\a.go`, `\\?\UNC\srv\share\a.go`},       // UNC share: UNC form
		{"repo/rel/a.go", "repo/rel/a.go"},                   // relative: left to os
		{"", ""},                                             // empty: untouched
	}
	for _, tc := range cases {
		if got := longPath(tc.in); got != tc.want {
			t.Errorf("longPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
