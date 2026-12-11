// probe_test.go: A11 probe-item expansion — claude/codex CLI probe-item registration and absence behavior.
package probe

import "testing"

// TestDetectCLIToolAbsent: when the CLI is absent it returns an empty slice without error (same rule as the other probe
// items: absence is not an error; registry behavior stays predictable).
func TestDetectCLIToolAbsent(t *testing.T) {
	got := detectCLITool("sentia-no-such-cli-xyz")()
	if len(got) != 0 {
		t.Fatalf("a CLI that is not in place should return an empty slice, got %+v", got)
	}
}

// TestCLIDetectorsRegistered: claude/codex are registered; RunAll's disabled-skip mechanism
// works for the new probe items as well (all disabled → empty result).
func TestCLIDetectorsRegistered(t *testing.T) {
	for _, name := range []string{"claude", "codex", "uv", "python3", "java"} {
		if _, ok := registry[name]; !ok {
			t.Fatalf("probe registry missing %s", name)
		}
	}
	all := make([]string, 0, len(registry))
	for name := range registry {
		all = append(all, name)
	}
	if got := RunAll(all); len(got) != 0 {
		t.Fatalf("with all probes disabled, RunAll should return empty, got %+v", got)
	}
}
