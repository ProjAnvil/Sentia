// probe_test.go：A11 探测项扩展——claude/codex CLI 探测项注册与缺席行为。
package probe

import "testing"

// TestDetectCLIToolAbsent CLI 不在位时返回空切片且不报错（与其他探测项同口径：
// 缺席不算错误，注册表行为可预期）。
func TestDetectCLIToolAbsent(t *testing.T) {
	got := detectCLITool("sentia-no-such-cli-xyz")()
	if len(got) != 0 {
		t.Fatalf("不在位的 CLI 应返回空切片, got %+v", got)
	}
}

// TestCLIDetectorsRegistered claude/codex 已注册；RunAll 的 disabled 跳过机制
// 对新探测项同样生效（全部禁用 → 空结果）。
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
