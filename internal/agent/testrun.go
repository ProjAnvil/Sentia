// testrun.go 定义测试执行层:DetectTestCmd 按项目特征探测测试命令,
// RunTests 在指定目录真实执行测试命令并产出 TestReport——`go test -json`
// 逐行解析(pass/fail/skip 计数与 Cases),非 go 命令(如 npm test)不解析、
// 整段输出记入 RawTail。T7 runner 的 testing 阶段消费本文件产物。
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// testCmdTimeout 是单次测试命令的执行上限(RunTests 内部包裹 ctx)。
const testCmdTimeout = 10 * time.Minute

// rawTailLimit 是 RawTail 保留的原始输出字节数(取末尾)。
const rawTailLimit = 4 * 1024

// TestReport 是一次测试阶段执行的汇总报告(JSON 序列化后随 pipeline 入库)。
type TestReport struct {
	Cmd      string     `json:"cmd"`
	ExitCode int        `json:"exit_code"`
	Passed   int        `json:"passed"`
	Failed   int        `json:"failed"`
	Skipped  int        `json:"skipped"`
	Duration string     `json:"duration"`
	Cases    []TestCase `json:"cases"`
	RawTail  string     `json:"raw_tail"` // 最后 4KB 原始输出
}

// TestCase 是单个测试用例的结果,Result 取 pass|fail|skip。
type TestCase struct {
	Name     string `json:"name"`
	Result   string `json:"result"`
	Duration string `json:"duration"`
}

// DetectTestCmd 探测 dir 下项目的测试命令:go.mod 存在 → "go test ./... -json";
// package.json 的 scripts 含 "test" → "npm test"(输出不解析,仅记录);否则
// 返回空串(调用方据此跳过测试阶段)。两者皆有 go 优先。
func DetectTestCmd(dir string) string {
	if fi, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !fi.IsDir() {
		return "go test ./... -json"
	}
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return ""
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return ""
	}
	if _, ok := pkg.Scripts["test"]; ok {
		return "npm test"
	}
	return ""
}

// RunTests 在 dir 下执行探测到的测试命令,原始输出逐行喂给 onLine
// (日志流用,可为 nil)。未探测到命令时返回零值报告与 nil error(跳过
// 测试阶段)。非零退出码不是 error(报告携带 ExitCode);仅启动失败
// (context 取消/超时、二进制不存在、工作目录不可用等)返回 error。
func RunTests(ctx context.Context, dir string, onLine func(string)) (*TestReport, error) {
	cmdStr := DetectTestCmd(dir)
	if cmdStr == "" {
		return &TestReport{Cmd: "", Cases: []TestCase{}}, nil
	}
	return runTestCmd(ctx, dir, cmdStr, strings.Fields(cmdStr), onLine)
}

// runTestCmd 在 dir 下执行 argv(env 继承 + CI=1,10 分钟上限),display
// 是报告与错误信息里展示的命令行。命令本身的非零退出产出报告;启动/
// 中断类失败返回 error(报告为 nil)。
func runTestCmd(ctx context.Context, dir, display string, argv []string, onLine func(string)) (*TestReport, error) {
	run := newTestRun(display, isGoTestJSON(argv))
	w := &lineWriter{fn: func(line string) {
		if onLine != nil {
			onLine(line)
		}
		run.feedLine(line)
	}}

	runCtx, cancel := context.WithTimeout(ctx, testCmdTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CI=1")
	cmd.Stdout = w
	cmd.Stderr = w // 与 Stdout 同一 writer:exec 合用同一管道,输出按序交错不丢行

	start := time.Now()
	runErr := cmd.Run()
	w.flush()
	elapsed := time.Since(start)

	if runErr != nil {
		if runCtx.Err() != nil {
			return nil, fmt.Errorf("test command %q aborted: %w", display, runCtx.Err())
		}
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			// LookPath 失败、工作目录不存在等启动期错误。
			return nil, fmt.Errorf("start test command %q: %w", display, runErr)
		}
		return run.report(exitErr.ExitCode(), elapsed), nil
	}
	return run.report(0, elapsed), nil
}

// isGoTestJSON 判断 argv 是否为携带 -json 的 go test 命令(决定是否逐行解析)。
func isGoTestJSON(argv []string) bool {
	if len(argv) == 0 || argv[0] != "go" {
		return false
	}
	for _, a := range argv[1:] {
		if a == "-json" {
			return true
		}
	}
	return false
}

// goTestEvent 对应 go test -json 输出的单行事件(仅取关心的字段)。
type goTestEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
	Output  string  `json:"Output"`
}

// parseGoTestEvent 容错解析一行 go test -json 事件:容忍 {} 前后空白;
// 截断/非法 JSON 解析失败返回 ok=false,由调用方按原始行处理。
func parseGoTestEvent(line string) (goTestEvent, bool) {
	s := strings.TrimSpace(line)
	if len(s) == 0 || s[0] != '{' {
		return goTestEvent{}, false
	}
	var ev goTestEvent
	if err := json.Unmarshal([]byte(s), &ev); err != nil || ev.Action == "" {
		return goTestEvent{}, false
	}
	return ev, true
}

// testRun 累计一次测试执行的状态:用例计数、Cases 与原始输出尾部。
type testRun struct {
	display string
	goJSON  bool
	passed  int
	failed  int
	skipped int
	cases   []TestCase
	tail    tailBuf
}

func newTestRun(display string, goJSON bool) *testRun {
	return &testRun{display: display, goJSON: goJSON}
}

// feedLine 消费一行原始输出。go JSON 模式:解析事件,Test 非空的
// pass/fail/skip 计入用例计数与 Cases(Elapsed 单位秒),非 JSON 行
// (编译错误、panic 输出)与 output 事件的正文记入尾部;非 go 命令:
// 整段输出记入尾部。空白行忽略。
func (r *testRun) feedLine(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	if !r.goJSON {
		r.tail.WriteString(line + "\n")
		return
	}
	ev, ok := parseGoTestEvent(line)
	if !ok {
		r.tail.WriteString(line + "\n")
		return
	}
	switch ev.Action {
	case "output":
		r.tail.WriteString(ev.Output)
	case "pass", "fail", "skip":
		if ev.Test == "" {
			return // 包级事件(package 整体 pass/fail)不计用例
		}
		r.cases = append(r.cases, TestCase{
			Name:     ev.Test,
			Result:   ev.Action,
			Duration: time.Duration(ev.Elapsed * float64(time.Second)).String(),
		})
		switch ev.Action {
		case "pass":
			r.passed++
		case "fail":
			r.failed++
		default:
			r.skipped++
		}
	}
}

// report 汇总当前状态为 TestReport;Duration 按 0.1s 粒度取整
// (time.Duration.String,如 3m12s/1.2s)。
func (r *testRun) report(exitCode int, d time.Duration) *TestReport {
	cases := r.cases
	if cases == nil {
		cases = []TestCase{}
	}
	return &TestReport{
		Cmd:      r.display,
		ExitCode: exitCode,
		Passed:   r.passed,
		Failed:   r.failed,
		Skipped:  r.skipped,
		Duration: d.Round(100 * time.Millisecond).String(),
		Cases:    cases,
		RawTail:  r.tail.String(),
	}
}

// lineWriter 把字节流按 \n 拆行喂给 fn(\r\n 兼容,行尾 \r 去除);
// stdout/stderr 指向同一实例即可合流。
type lineWriter struct {
	fn  func(string)
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSuffix(string(w.buf[:i]), "\r")
		w.buf = w.buf[i+1:]
		w.fn(line)
	}
	return len(p), nil
}

// flush 把末尾不足一行的残余字节作为最后一行喂出。
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		line := strings.TrimSuffix(string(w.buf), "\r")
		w.buf = nil
		w.fn(line)
	}
}

// tailBuf 是只保留末尾 rawTailLimit 字节的滚动缓冲(RawTail 用)。
type tailBuf struct{ b []byte }

func (t *tailBuf) WriteString(s string) {
	if s == "" {
		return
	}
	t.b = append(t.b, s...)
	if len(t.b) > rawTailLimit {
		t.b = t.b[len(t.b)-rawTailLimit:]
	}
}

func (t *tailBuf) String() string {
	if len(t.b) > rawTailLimit {
		t.b = t.b[len(t.b)-rawTailLimit:]
	}
	return string(t.b)
}
