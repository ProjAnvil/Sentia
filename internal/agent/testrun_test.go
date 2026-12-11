package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// goTestJSONFixture is a mixed go test -json sample: pass/fail/skip cases,
// package-level events (not counted as cases), non-JSON lines (compile errors/panic), a truncated JSON line,
// whitespace around {}, unknown Actions, and a line with extra trailing content after the JSON.
const goTestJSONFixture = `
{"Action":"start","Package":"tmp"}
{"Action":"run","Package":"tmp","Test":"TestOK"}
{"Action":"output","Package":"tmp","Test":"TestOK","Output":"=== RUN   TestOK\n"}
{"Action":"output","Package":"tmp","Test":"TestOK","Output":"--- PASS: TestOK (1.20s)\n"}
{"Action":"pass","Package":"tmp","Test":"TestOK","Elapsed":1.2}
{"Action":"run","Package":"tmp","Test":"TestFail"}
{"Action":"output","Package":"tmp","Test":"TestFail","Output":"--- FAIL: TestFail (0.50s)\n"}
{"Action":"fail","Package":"tmp","Test":"TestFail","Elapsed":0.5}
{"Action":"run","Package":"tmp","Test":"TestSkip"}
{"Action":"skip","Package":"tmp","Test":"TestSkip","Elapsed":0}
{"Action":"pass","Package":"tmp","Elapsed":0.42}
   {"Action":"pass","Package":"tmp","Test":"TestPadded","Elapsed":0.25}
{"Action":"output","Package":"tmp","Output":"# tmp/internal\n"}
not-json: 编译错误行
panic: boom
{"Action":"trunc
{"Action":"ignore","Package":"tmp","Test":"TestIgnore","Elapsed":1}
{"Action":"pass","Package":"tmp","Test":"TestTrailing","Elapsed":0.5} extra
`

func TestParseGoTestJSON(t *testing.T) {
	run := newTestRun("go test ./... -json", true)
	for _, line := range strings.Split(goTestJSONFixture, "\n") {
		run.feedLine(line)
	}
	rep := run.report(1, 192*time.Second)

	if rep.Passed != 2 || rep.Failed != 1 || rep.Skipped != 1 {
		t.Errorf("count = passed %d/failed %d/skipped %d, want 2/1/1", rep.Passed, rep.Failed, rep.Skipped)
	}
	if rep.Cmd != "go test ./... -json" || rep.ExitCode != 1 {
		t.Errorf("Cmd/ExitCode = %q/%d, want go test ./... -json/1", rep.Cmd, rep.ExitCode)
	}
	if rep.Duration != "3m12s" {
		t.Errorf("Duration = %q, want 3m12s", rep.Duration)
	}

	want := []TestCase{
		{Name: "TestOK", Result: "pass", Duration: "1.2s"},
		{Name: "TestFail", Result: "fail", Duration: "500ms"},
		{Name: "TestSkip", Result: "skip", Duration: "0s"},
		{Name: "TestPadded", Result: "pass", Duration: "250ms"},
	}
	if len(rep.Cases) != len(want) {
		t.Fatalf("Cases count = %d, want %d: %+v", len(rep.Cases), len(want), rep.Cases)
	}
	for i, wc := range want {
		if rep.Cases[i] != wc {
			t.Errorf("Cases[%d] = %+v, want %+v", i, rep.Cases[i], wc)
		}
	}

	for _, s := range []string{
		"--- PASS: TestOK", "--- FAIL: TestFail", "# tmp/internal",
		"not-json: 编译错误行", "panic: boom", `{"Action":"trunc`, "TestTrailing",
	} {
		if !strings.Contains(rep.RawTail, s) {
			t.Errorf("RawTail should contain %q, got: %q", s, rep.RawTail)
		}
	}
	if strings.Contains(rep.RawTail, "TestIgnore") {
		t.Errorf("JSON event lines with an unknown Action should not enter RawTail: %q", rep.RawTail)
	}
}

func TestDetectTestCmd(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantCmd string
	}{
		{"go.mod", map[string]string{"go.mod": "module tmp\n\ngo 1.21\n"}, "go test ./... -json"},
		{"package.json 含 test 脚本", map[string]string{"package.json": `{"name":"x","scripts":{"test":"jest","build":"tsc"}}`}, "npm test"},
		{"package.json 无 test 脚本", map[string]string{"package.json": `{"scripts":{"build":"tsc"}}`}, ""},
		{"package.json 非法 JSON", map[string]string{"package.json": "{oops"}, ""},
		{"两者都有 go 优先", map[string]string{
			"go.mod": "module tmp\n", "package.json": `{"scripts":{"test":"jest"}}`,
		}, "go test ./... -json"},
		{"都没有", map[string]string{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatalf("write %s: %v", name, err)
				}
			}
			if got := DetectTestCmd(dir); got != tt.wantCmd {
				t.Errorf("DetectTestCmd() = %q, want %q", got, tt.wantCmd)
			}
		})
	}
}

func TestRunTestsEmptyCmd(t *testing.T) {
	rep, err := RunTests(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatalf("no detected test command should not fail: %v", err)
	}
	if rep.Cmd != "" {
		t.Errorf("Cmd = %q, want an empty string", rep.Cmd)
	}
	if rep.Passed != 0 || rep.Failed != 0 || rep.Skipped != 0 || len(rep.Cases) != 0 || rep.RawTail != "" {
		t.Errorf("an empty command report should be a zero value, got %+v", rep)
	}
}

func TestRunTestsGo(t *testing.T) {
	lookHelper(t, "go")
	// The temp module has no external dependencies: clear GOFLAGS (-mod=vendor etc.) and disable go.work,
	// to keep the outer environment from interfering with the subprocess go test.
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "off")

	t.Run("全部通过", func(t *testing.T) {
		dir := writeTmpGoModule(t, `func TestOK(t *testing.T) {
	if 1+1 != 2 {
		t.Fatal("bad math")
	}
}
`)
		var lines []string
		rep, err := RunTests(context.Background(), dir, func(line string) { lines = append(lines, line) })
		if err != nil {
			t.Fatalf("RunTests failed: %v", err)
		}
		if rep.Cmd != "go test ./... -json" {
			t.Errorf("Cmd = %q, want %q", rep.Cmd, "go test ./... -json")
		}
		if rep.ExitCode != 0 {
			t.Errorf("ExitCode = %d, want 0(RawTail: %q)", rep.ExitCode, rep.RawTail)
		}
		if rep.Passed != 1 || rep.Failed != 0 || rep.Skipped != 0 {
			t.Errorf("count = passed %d/failed %d/skipped %d, want 1/0/0", rep.Passed, rep.Failed, rep.Skipped)
		}
		if len(rep.Cases) != 1 {
			t.Fatalf("Cases count = %d, want 1: %+v", len(rep.Cases), rep.Cases)
		}
		if rep.Cases[0].Name != "TestOK" || rep.Cases[0].Result != "pass" {
			t.Errorf("Cases[0] = %+v, want TestOK/pass", rep.Cases[0])
		}
		if rep.Duration == "" {
			t.Error("Duration should not be empty")
		}
		if !strings.Contains(rep.RawTail, "--- PASS: TestOK") {
			t.Errorf("RawTail should contain PASS output, got: %q", rep.RawTail)
		}
		jsonLines := 0
		for _, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), "{") {
				jsonLines++
			}
		}
		if len(lines) == 0 || jsonLines == 0 {
			t.Errorf("onLine should receive raw lines with JSON events, %d lines total (%d JSON lines)", len(lines), jsonLines)
		}
	})

	t.Run("含失败用例", func(t *testing.T) {
		dir := writeTmpGoModule(t, `func TestOK(t *testing.T) {}

func TestFail(t *testing.T) {
	t.Fatal("case that must fail")
}
`)
		rep, err := RunTests(context.Background(), dir, nil) // onLine being nil also works
		if err != nil {
			t.Fatalf("a failing case (nonzero exit) should not be an error: %v", err)
		}
		if rep.ExitCode == 0 {
			t.Errorf("ExitCode = 0, want nonzero (RawTail: %q)", rep.RawTail)
		}
		if rep.Passed != 1 || rep.Failed != 1 {
			t.Errorf("count = passed %d/failed %d, want 1/1", rep.Passed, rep.Failed)
		}
		if !strings.Contains(rep.RawTail, "--- FAIL: TestFail") {
			t.Errorf("RawTail should contain failure output, got: %q", rep.RawTail)
		}
	})
}

func TestRunTestsNonGoCommand(t *testing.T) {
	sh := lookHelper(t, "sh")
	dir := t.TempDir()

	t.Run("整段输出进 RawTail 且计数为零", func(t *testing.T) {
		rep, err := runTestCmd(context.Background(), dir, "npm test",
			[]string{sh, "-c", "echo npm-out; echo npm-err >&2"}, nil)
		if err != nil {
			t.Fatalf("runTestCmd failed: %v", err)
		}
		if rep.Cmd != "npm test" {
			t.Errorf("Cmd = %q, want %q", rep.Cmd, "npm test")
		}
		if rep.Passed != 0 || rep.Failed != 0 || rep.Skipped != 0 || len(rep.Cases) != 0 {
			t.Errorf("a non-go command should not parse cases, got %+v", rep)
		}
		if !strings.Contains(rep.RawTail, "npm-out") || !strings.Contains(rep.RawTail, "npm-err") {
			t.Errorf("RawTail should contain the full stdout+stderr output, got: %q", rep.RawTail)
		}
	})

	t.Run("非零退出码产出报告而非 error", func(t *testing.T) {
		rep, err := runTestCmd(context.Background(), dir, "npm test",
			[]string{sh, "-c", "echo boom >&2; exit 3"}, nil)
		if err != nil {
			t.Fatalf("a nonzero exit code should not be an error: %v", err)
		}
		if rep.ExitCode != 3 {
			t.Errorf("ExitCode = %d, want 3", rep.ExitCode)
		}
		if !strings.Contains(rep.RawTail, "boom") {
			t.Errorf("RawTail should contain stderr output, got: %q", rep.RawTail)
		}
	})
}

func TestRunTestsStartupFailures(t *testing.T) {
	dir := t.TempDir()

	t.Run("二进制不存在", func(t *testing.T) {
		rep, err := runTestCmd(context.Background(), dir, "nosuch-test-runner",
			[]string{"/definitely/not/a/test-runner", "--version"}, nil)
		if err == nil {
			t.Fatal("a start failure should return an error")
		}
		if rep != nil {
			t.Errorf("a start failure should not produce a report, got %+v", rep)
		}
	})

	t.Run("context 超时被杀", func(t *testing.T) {
		sh := lookHelper(t, "sh")
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		start := time.Now()
		rep, err := runTestCmd(ctx, dir, "npm test", []string{sh, "-c", "exec sleep 5"}, nil)
		if err == nil {
			t.Fatal("context timeout should return an error")
		}
		if rep != nil {
			t.Errorf("the timeout path should not produce a report, got %+v", rep)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("should return promptly after timeout, elapsed %s", elapsed)
		}
	})
}

// writeTmpGoModule creates a minimal go module (module tmp) in a temp dir and writes the given
// test function source, returning the directory path.
func writeTmpGoModule(t *testing.T, testFuncs string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":      "module tmp\n\ngo 1.21\n",
		"tmp_test.go": "package tmp\n\nimport \"testing\"\n\n" + testFuncs,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}
