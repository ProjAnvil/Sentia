// Package textutil holds the small string helpers that kept being re-implemented
// per package (the 2026-11-20 cleanup pass collapsed four identical copies).
package textutil

// Truncate cuts s to at most n runes, appending an ellipsis when it cut.
// Rune-safe by design — the platform's content is largely CJK.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
