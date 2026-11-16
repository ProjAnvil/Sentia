// Package probe implements machine-environment perception (A11).
// Read-only probing: uv, python3 (incl. conda/venv), JAVA_HOME/JDK, agent CLIs (claude/codex).
// The probe registry is extensible: Register appends new probes.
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

// Detector probes one environment material.
type Detector func() []model.ProbeResult

var registry = map[string]Detector{}

func Register(name string, d Detector) { registry[name] = d }

func init() {
	Register("uv", detectUV)
	Register("python3", detectPython)
	Register("java", detectJava)
	// A11 probe extensions (SPEC-AE Phase 0): presence and version of the CLIs the agent executors depend on.
	Register("claude", detectCLITool("claude"))
	Register("codex", detectCLITool("codex"))
}

// RunAll runs all registered probes. Names in disabled are skipped.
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

// detectUV: uv installation and venv directories.
func detectUV() []model.ProbeResult {
	out := []model.ProbeResult{}
	p, err := exec.LookPath("uv")
	if err != nil {
		return out
	}
	ver, _ := run(p, "--version")
	detail := map[string]any{"venv_dirs": []string{}}
	// common venv locations (read-only directory checks). The home
	// candidate resolves via os.UserHomeDir (D8: no bare $HOME — it is
	// not set on Windows) and is skipped when the home is unresolvable.
	candidates := []string{".venv", "venv"}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".venv"))
	}
	for _, dir := range candidates {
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

// detectPython: python3 interpreter path and version (incl. conda / venv).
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

// detectJava: JAVA_HOME and JDK version.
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

// detectCLITool: generic CLI presence probe (A11 extension): LookPath presence check + `--version`
// version parsing (e.g. `claude --version` / `codex --version`). Missing returns an empty slice
// (same rule as the other probes: absence is not an error); version output may be multi-line — take the first line.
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
