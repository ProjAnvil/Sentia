// Package probe 实现机器环境感知（A11）。
// 只读探测：uv、python3（含 conda/venv）、JAVA_HOME/JDK、agent CLI（claude/codex）。
// 探测注册表可扩展：Register 追加新的探测项。
package probe

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"sentia/internal/model"
)

// Detector 探测一项环境物料。
type Detector func() []model.ProbeResult

var registry = map[string]Detector{}

func Register(name string, d Detector) { registry[name] = d }

func init() {
	Register("uv", detectUV)
	Register("python3", detectPython)
	Register("java", detectJava)
	// A11 探测项扩展（SPEC-AE Phase 0）：agent 执行器依赖的 CLI 在位与版本。
	Register("claude", detectCLITool("claude"))
	Register("codex", detectCLITool("codex"))
}

// RunAll 执行全部注册探测。disabled 中的名字被跳过。
func RunAll(disabled []string) []model.ProbeResult {
	skip := map[string]bool{}
	for _, d := range disabled {
		skip[d] = true
	}
	out := []model.ProbeResult{}
	for name, d := range registry {
		if skip[name] {
			continue
		}
		out = append(out, safeRun(name, d)...)
	}
	return out
}

func safeRun(name string, d Detector) (out []model.ProbeResult) {
	defer func() {
		if r := recover(); r != nil {
			out = []model.ProbeResult{{Kind: "toolchain", Name: name, DetailJSON: `{"error":"panic"}`}}
		}
	}()
	return d()
}

func run(cmd string, args ...string) (string, error) {
	c := exec.Command(cmd, args...)
	c.Env = os.Environ()
	b, err := c.Output()
	return strings.TrimSpace(string(b)), err
}

// detectUV：uv 安装与 venv 目录。
func detectUV() []model.ProbeResult {
	out := []model.ProbeResult{}
	p, err := exec.LookPath("uv")
	if err != nil {
		return out
	}
	ver, _ := run(p, "--version")
	detail := map[string]any{"venv_dirs": []string{}}
	// 常见 venv 位置探测（只读目录检查）。
	for _, dir := range []string{".venv", "venv", filepath.Join(os.Getenv("HOME"), ".venv")} {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			detail["venv_dirs"] = append(detail["venv_dirs"].([]string), dir)
		}
	}
	b, _ := json.Marshal(detail)
	out = append(out, model.ProbeResult{
		Kind: "toolchain", Name: "uv", Path: p, Version: firstLine(ver), DetailJSON: string(b),
	})
	return out
}

// detectPython：python3 解释器路径与版本（含 conda / venv）。
func detectPython() []model.ProbeResult {
	out := []model.ProbeResult{}
	p, err := exec.LookPath("python3")
	if err != nil {
		return out
	}
	ver, _ := run(p, "--version")
	detail := map[string]any{"implementation": runtime.Compiler}
	if env := os.Getenv("CONDA_PREFIX"); env != "" {
		detail["conda_prefix"] = env
	}
	if env := os.Getenv("VIRTUAL_ENV"); env != "" {
		detail["virtual_env"] = env
	}
	b, _ := json.Marshal(detail)
	out = append(out, model.ProbeResult{
		Kind: "runtime", Name: "python3", Path: p, Version: firstLine(ver), DetailJSON: string(b),
	})
	return out
}

// detectJava：JAVA_HOME 与 JDK 版本。
func detectJava() []model.ProbeResult {
	out := []model.ProbeResult{}
	javaHome := os.Getenv("JAVA_HOME")
	javaBin, err := exec.LookPath("java")
	if javaHome == "" && err != nil {
		return out
	}
	path := javaBin
	if javaHome != "" {
		path = filepath.Join(javaHome, "bin", "java")
	}
	ver, _ := run(path, "-version")
	if ver == "" && javaBin != "" {
		ver, _ = run(javaBin, "-version")
	}
	detail := map[string]any{"JAVA_HOME": javaHome}
	b, _ := json.Marshal(detail)
	out = append(out, model.ProbeResult{
		Kind: "runtime", Name: "java", Path: path, Version: firstLine(ver), DetailJSON: string(b),
	})
	return out
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// detectCLITool 通用 CLI 在位探测（A11 扩展）：LookPath 在位检测 + `--version`
// 版本解析（如 `claude --version` / `codex --version`）。不在位返回空切片
// （与其他探测项同口径：缺席不算错误）；版本输出可能带多行，取首行。
func detectCLITool(name string) Detector {
	return func() []model.ProbeResult {
		out := []model.ProbeResult{}
		p, err := exec.LookPath(name)
		if err != nil {
			return out
		}
		ver, _ := run(p, "--version")
		detail, _ := json.Marshal(map[string]any{"cli": true})
		return append(out, model.ProbeResult{
			Kind: "toolchain", Name: name, Path: p,
			Version: firstLine(ver), DetailJSON: string(detail),
		})
	}
}
