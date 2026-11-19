package textutil

import (
	"strings"
	"testing"
)

func TestTruncate(t *testing.T) {
	cases := []struct {
		in, want string
		n        int
	}{
		{"", "", 3},                        // empty stays empty
		{"short", "short", 10},             // under the limit: untouched, no ellipsis
		{"exactly-11!", "exactly-11!", 11}, // exactly at the limit: no ellipsis
		{"对公账户余额查询", "对公账户…", 4},           // CJK: runes, not bytes
		{"abcdef", "abc…", 3},
	}
	for _, c := range cases {
		if got := Truncate(c.in, c.n); got != c.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
	if got := Truncate("对公账户", 100); got != "对公账户" {
		t.Errorf("large n must not touch the string, got %q", got)
	}
	// The ellipsis always rides a cut, never a pass-through.
	if strings.HasSuffix(Truncate("abc", 3), "…") {
		t.Error("at-limit input must not gain an ellipsis")
	}
}
