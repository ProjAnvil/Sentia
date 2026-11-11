// probe_test.go: A11 probe-item expansion — claude/codex CLI probe-item registration and absence behavior.
package probe

import "testing"

// TestDetectCLIToolAbsent: when the CLI is absent it returns an empty slice without error (same rule as the other probe
// items: absence is not an error; registry behavior stays predictable).
func TestDetectCLIToolAbsent(t *testing.T) {
	got := detectCLITool("sentia-no-such-cli-xyz")()
	if len(got) != 0 {
		t.Fatalf("不在位的 CLI 应返回空切片, got %+v", got)
	}
}

// TestCLIDetectorsRegistered: claude/codex are registered; RunAll's disabled-skip mechanism
// works for the new probe items as well (all disabled → empty result).
func TestCLIDetectorsRegistered(t *testing.T) {
	for _, name := range []string{"claude", "codex", "uv", "python3", "java"} {
		if _, ok := registry[name]; !ok {
			t.Fatalf("探测注册表缺少 %s", name)
		}
	}
	all := make([]string, 0, len(registry))
	for name := range registry {
		all = append(all, name)
	}
	if got := RunAll(all); len(got) != 0 {
		t.Fatalf("全部探测项禁用后 RunAll 应返回空, got %+v", got)
	}
}
