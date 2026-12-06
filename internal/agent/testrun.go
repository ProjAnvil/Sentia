// testrun.go defines the test execution layer: DetectTestCmd probes the test command by project traits,
// RunTests actually runs the detected test command in a directory and produces a TestReport — `go test -json`
// is parsed line by line (pass/fail/skip counts and Cases); non-go commands (e.g. npm test) are not parsed,
// the whole output lands in RawTail. The T7 runner's testing stage consumes this file's output.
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

	"sentia/internal/execgov"
	"sentia/internal/model"
)

// ExecGovRunStore is the persistence seam used by governed test commands.
type ExecGovRunStore interface {
	CreateExecGovRun(*model.ExecGovRun) error
	FinishExecGovRun(id, status, reason, errMsg string, metadata map[string]any, exitCode *int) error
	TouchExecGovRunProgress(id string) error
}

// TestGovernance carries the optional run persistence and event sink for tool.test.
type TestGovernance struct {
	Sink  execgov.EventSink
	Store ExecGovRunStore
}

// testCmdTimeout is the execution cap of one test command (RunTests wraps it in a ctx).
const testCmdTimeout = 10 * time.Minute

// rawTailLimit is how many raw output bytes RawTail keeps (from the end).
const rawTailLimit = 4 * 1024

// TestReport is the summary report of one test-stage execution (JSON-serialized and persisted with the pipeline).
type TestReport struct {
	Cmd      string     `json:"cmd"`
	ExitCode int        `json:"exit_code"`
	Passed   int        `json:"passed"`
	Failed   int        `json:"failed"`
	Skipped  int        `json:"skipped"`
	Duration string     `json:"duration"`
	Cases    []TestCase `json:"cases"`
	RawTail  string     `json:"raw_tail"` // last 4KB of raw output
}

// TestCase is the result of a single test case; Result is pass|fail|skip.
type TestCase struct {
	Name     string `json:"name"`
	Result   string `json:"result"`
	Duration string `json:"duration"`
}

// DetectTestCmd probes the test command of the project at dir: go.mod present -> "go test ./... -json";
// package.json scripts containing "test" -> "npm test" (output not parsed, recorded only); otherwise
// returns an empty string (the caller skips the test stage). When both exist, go wins.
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

// RunTests executes the detected test command at dir, feeding each raw output line to onLine
// (for log streaming; may be nil). With no detected command it returns a zero report and nil error (skip
// the test stage). A non-zero exit code is not an error (the report carries ExitCode); only launch failures
// (ctx cancellation/timeout, missing binary, unusable working directory) return an error.
func RunTests(ctx context.Context, dir string, onLine func(string)) (*TestReport, error) {
	return RunTestsWithGovernance(ctx, dir, onLine, nil)
}

// RunTestsWithGovernance executes the detected test command through execgov.
// A nil provider uses the shipped tool.test policy.
func RunTestsWithGovernance(ctx context.Context, dir string, onLine func(string), provider execgov.Provider, governance ...TestGovernance) (*TestReport, error) {
	cmdStr := DetectTestCmd(dir)
	if cmdStr == "" {
		return &TestReport{Cmd: "", Cases: []TestCase{}}, nil
	}
	argv := strings.Fields(cmdStr)
	run := newTestRun(cmdStr, isGoTestJSON(argv))
	policy := execgov.DefaultConfig().Policy(execgov.KindToolTest)
	if provider != nil {
		policy = provider.Policy(execgov.KindToolTest)
	}
	gov := TestGovernance{}
	if len(governance) > 0 {
		gov = governance[0]
	}
	supervisor := execgov.NewSupervisor()
	handle, err := supervisor.Begin(execgov.BeginInput{
		Ctx: ctx, Kind: execgov.KindToolTest, RefID: dir,
		Policy: policy, Sink: gov.Sink,
	})
	if err != nil {
		return nil, err
	}
	policyJSON, _ := json.Marshal(map[string]any{
		"wall_clock_seconds":   int(policy.WallClock.Seconds()),
		"idle_timeout_seconds": int(policy.IdleTimeout.Seconds()),
		"grace_period_seconds": int(policy.GracePeriod.Seconds()),
	})
	now := time.Now().UTC()
	if gov.Store != nil {
		_ = gov.Store.CreateExecGovRun(&model.ExecGovRun{
			ID: handle.ID(), Kind: string(execgov.KindToolTest), RefID: dir,
			Status: "running", StartedAt: now, LastProgressAt: now,
			Deadline: now.Add(policy.WallClock), PolicyJSON: string(policyJSON),
		})
	}
	result, err := supervisor.RunCommand(execgov.CommandInput{
		Ctx: ctx, Handle: handle, Kind: execgov.KindToolTest, RefID: dir,
		Policy: policy, Command: argv[0], Args: argv[1:], Dir: dir,
		Env: []string{"CI=1"}, Sink: gov.Sink,
		OnLine: func(_, line string) {
			run.feedLine(line)
			if gov.Store != nil {
				_ = gov.Store.TouchExecGovRunProgress(handle.ID())
			}
			if onLine != nil {
				onLine(line)
			}
		},
	})
	reason := result.Reason
	if current := handle.Reason(); current != "" {
		reason = current
	}
	if reason == "" {
		if err != nil {
			reason = execgov.ReasonFailed
		} else {
			reason = execgov.ReasonCompleted
		}
	}
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	_ = handle.Finish(reason, map[string]any{"exit_code": result.ExitCode, "error": errMsg})
	if gov.Store != nil {
		status := "success"
		if reason != execgov.ReasonCompleted {
			status = "failed"
		}
		_ = gov.Store.FinishExecGovRun(handle.ID(), status, string(reason), errMsg, map[string]any{"exit_code": result.ExitCode}, &result.ExitCode)
	}
	if reason == execgov.ReasonWallClockTimeout || reason == execgov.ReasonIdleTimeout {
		return nil, fmt.Errorf("test command %q aborted: %w", cmdStr, err)
	}
	if reason == execgov.ReasonCancelled || result.ExitCode < 0 {
		return nil, fmt.Errorf("test command %q aborted: exit=%d err=%v", cmdStr, result.ExitCode, err)
	}
	return run.report(result.ExitCode, result.Duration), nil
}

// runTestCmd executes argv at dir (env inherited + CI=1, 10-minute cap); display
// is the command line shown in the report and error messages. A non-zero exit of the command itself yields a report;
// launch/interruption failures return an error (report nil).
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
	cmd.Stderr = w // same writer as Stdout: exec shares one pipe, output interleaves in order without losing lines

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
			// launch-phase errors: LookPath failure, missing working directory, etc.
			return nil, fmt.Errorf("start test command %q: %w", display, runErr)
		}
		return run.report(exitErr.ExitCode(), elapsed), nil
	}
	return run.report(0, elapsed), nil
}

// isGoTestJSON reports whether argv is a go test command with -json (decides line-by-line parsing).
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

// goTestEvent is one line event of go test -json output (only the fields we care about).
type goTestEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
	Output  string  `json:"Output"`
}

// parseGoTestEvent tolerantly parses one go test -json event line: whitespace around {} tolerated;
// truncated/invalid JSON fails with ok=false, and the caller handles the raw line.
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

// testRun accumulates the state of one test execution: case counts, Cases, and the raw output tail.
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

// feedLine consumes one raw output line. In go JSON mode: parse the event; pass/fail/skip with a non-empty
// Test name go into the case counts and Cases (Elapsed in seconds); non-JSON lines
// (compile errors, panic output) and the bodies of output events land in the tail; for non-go commands:
// the whole output lands in the tail. Blank lines are ignored.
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
			return // package-level events (whole-package pass/fail) do not count as cases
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

// report summarizes the current state into a TestReport; Duration is rounded to 0.1s granularity
// (time.Duration.String, e.g. 3m12s/1.2s).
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

// lineWriter splits a byte stream on \n and feeds lines to fn (\r\n tolerant, trailing \r stripped);
// pointing stdout and stderr at the same instance merges the streams.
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

// flush feeds the trailing partial line (fewer bytes than a full line) as the last line.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		line := strings.TrimSuffix(string(w.buf), "\r")
		w.buf = nil
		w.fn(line)
	}
}

// tailBuf is a rolling buffer keeping only the last rawTailLimit bytes (for RawTail).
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
