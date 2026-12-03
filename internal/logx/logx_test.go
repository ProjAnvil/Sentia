// logx_test.go: hermetic unit tests for the logx facade (platform hardening
// spec §2): the pre-Setup default logger, the dual write (JSON to the
// rotating file, TEXT to the stderr mirror), the SENTIA_LOG_LEVEL=debug and
// WithDebug level switches, WithConsoleOnly, day and size rotation, the
// keep-N purge, and the Fatal helpers. Everything runs against t.TempDir
// roots and a pipe-swapped stderr seam — no real ~/.sentia is touched.
package logx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// reset restores the pre-Setup package state (default stderr logger, no file
// sink) so every test starts from a known point regardless of the order the
// runner happens to use. Registered as cleanup too, so a Setup inside the
// test never leaks into the next one.
func reset(t *testing.T) {
	t.Helper()
	prevDefault := slog.Default()
	restore := func() {
		mu.Lock()
		if activeFile != nil {
			_ = activeFile.Close()
			activeFile = nil
		}
		for _, w := range activeComponents {
			_ = w.Close()
		}
		activeComponents = make(map[string]*rotatingWriter)
		componentFailure = make(map[string]bool)
		activeConfig = config{maxBytes: defaultMaxBytes, keepFiles: defaultKeepFiles}
		activeLevel = slog.LevelInfo
		std = slog.New(slog.NewTextHandler(stdErr, &slog.HandlerOptions{Level: slog.LevelInfo}))
		mu.Unlock()
		slog.SetDefault(prevDefault)
	}
	restore()
	t.Cleanup(restore)
}

// syncBuffer guards the async pipe drain against the test goroutine reading
// the captured text. The race detector treats an unguarded bytes.Buffer as a
// data race even though the writes happen-before the final cleanup wait.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// pipeStderr swaps the package stderr seam for a pipe and returns the buffer
// its reader drains; the TEXT mirror is asserted through this capture. The
// drain goroutine keeps the pipe from filling up; the returned buffer lags a
// moment behind the synchronous handler writes, hence waitFor below.
func pipeStderr(t *testing.T) *syncBuffer {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := stdErr
	stdErr = w
	buf := &syncBuffer{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(buf, r)
	}()
	t.Cleanup(func() {
		stdErr = old
		_ = w.Close()
		wg.Wait()
		_ = r.Close()
	})
	return buf
}

// waitFor polls cond until it holds or the deadline expires (the mirror
// drain goroutine copies asynchronously).
func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// activeWriter returns the live file sink (the injectable-clock seam for the
// rotation tests).
func activeWriter(t *testing.T) *rotatingWriter {
	t.Helper()
	mu.RLock()
	defer mu.RUnlock()
	if activeFile == nil {
		t.Fatal("no file sink is active after Setup")
	}
	return activeFile
}

// logFiles lists the rotated log files under dir, sorted (same lexical order
// the purge uses).
func logFiles(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "sentia-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(matches)
	return matches
}

// withTestLimits overrides the rotation thresholds (test-only option: tiny
// sizes so rotation triggers without writing megabytes).
func withTestLimits(maxBytes int64, keepFiles int) Option {
	return func(c *config) {
		c.maxBytes = maxBytes
		c.keepFiles = keepFiles
	}
}

// TestLBeforeSetupIsUsable: L() must answer before any Setup with a usable
// stderr logger (early callers safe) — non-nil, Info enabled, Debug not.
func TestLBeforeSetupIsUsable(t *testing.T) {
	reset(t)
	l := L()
	if l == nil {
		t.Fatal("L() = nil before Setup (early callers would panic)")
	}
	ctx := context.Background()
	if !l.Enabled(ctx, slog.LevelInfo) {
		t.Fatal("pre-Setup L() must pass records at Info (the slog default level)")
	}
	if l.Enabled(ctx, slog.LevelDebug) {
		t.Fatal("pre-Setup L() must not pass Debug (default is Info; Setup opts in)")
	}
	// Logging through it must not panic even with the real stderr in place.
	l.Info("early caller line")
}

// TestSetupDualWriteFileJSONAndStderrText: after Setup one Info record lands
// BOTH as a JSON line in <dataDir>/logs/sentia-YYYYMMDD.log and as a TEXT
// line on the stderr mirror.
func TestSetupDualWriteFileJSONAndStderrText(t *testing.T) {
	reset(t)
	buf := pipeStderr(t)
	dir := t.TempDir()
	Setup(dir)
	L().Info("hello mirror", "k", "v")

	name := filepath.Join(dir, "logs", "sentia-"+time.Now().Format("20060102")+".log")
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("rotating file missing: %v", err)
	}
	var rec map[string]any
	if err := json.Unmarshal(raw[:len(raw)-1], &rec); err != nil { // strip the trailing newline
		t.Fatalf("file record is not JSON: %q (%v)", raw, err)
	}
	if rec["msg"] != "hello mirror" || rec["level"] != "INFO" || rec["k"] != "v" {
		t.Fatalf("file record = %v (want msg=hello mirror level=INFO k=v)", rec)
	}
	waitFor(t, func() bool {
		s := buf.String()
		return strings.Contains(s, "msg=\"hello mirror\"") && strings.Contains(s, "level=INFO") && strings.Contains(s, "k=v")
	}, "the stderr TEXT mirror line")
}

// TestSetupLevelSwitches: plain Setup stays at Info; SENTIA_LOG_LEVEL=debug
// and WithDebug() each open the Debug level on both sinks.
func TestSetupLevelSwitches(t *testing.T) {
	reset(t)
	ctx := context.Background()
	Setup(t.TempDir())
	if L().Enabled(ctx, slog.LevelDebug) {
		t.Fatal("plain Setup must not enable Debug")
	}

	reset(t)
	t.Setenv("SENTIA_LOG_LEVEL", "debug")
	Setup(t.TempDir())
	if !L().Enabled(ctx, slog.LevelDebug) {
		t.Fatal("SENTIA_LOG_LEVEL=debug must enable Debug")
	}

	reset(t)
	Setup(t.TempDir(), WithDebug())
	if !L().Enabled(ctx, slog.LevelDebug) {
		t.Fatal("WithDebug() must enable Debug")
	}
}

// TestConsoleOnlySkipsFiles: WithConsoleOnly keeps the stderr mirror and
// never creates <dataDir>/logs.
func TestConsoleOnlySkipsFiles(t *testing.T) {
	reset(t)
	buf := pipeStderr(t)
	dir := t.TempDir()
	Setup(dir, WithConsoleOnly())
	L().Warn("console only line")
	if _, err := os.Stat(filepath.Join(dir, "logs")); !os.IsNotExist(err) {
		t.Fatalf("WithConsoleOnly created a logs dir: %v", err)
	}
	waitFor(t, func() bool { return strings.Contains(buf.String(), "console only line") }, "the stderr mirror line")
}

// TestRotateBySize: a record that would push the current file past maxBytes
// rotates the file aside to a -NNN sibling first.
func TestRotateBySize(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir, withTestLimits(80, 14))
	for i := 0; i < 3; i++ {
		L().Info("size-rotation-record-number-" + strings.Repeat("x", 60)) // each > 80 bytes of JSON
	}
	files := logFiles(t, filepath.Join(dir, "logs"))
	if len(files) != 3 {
		t.Fatalf("rotated files = %v (want 3: -001, -002 and the live base)", files)
	}
	if got := filepath.Base(files[0]); got != "sentia-"+time.Now().Format("20060102")+"-001.log" {
		t.Fatalf("first aside file = %s (want the -001 suffix)", got)
	}
}

// TestRotateByDay: when the (injected) clock crosses midnight, the next
// record opens the new day's file; both day files survive with their content.
func TestRotateByDay(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir, withTestLimits(1<<20, 14))
	w := activeWriter(t)
	day1 := time.Date(2030, 1, 1, 23, 59, 0, 0, time.Local)
	day2 := day1.Add(2 * time.Hour) // past midnight
	w.now = func() time.Time { return day1 }
	L().Info("day one record")
	w.now = func() time.Time { return day2 }
	L().Info("day two record")

	for name, want := range map[string]string{
		"sentia-20300101.log": "day one record",
		"sentia-20300102.log": "day two record",
	} {
		raw, err := os.ReadFile(filepath.Join(dir, "logs", name))
		if err != nil {
			t.Fatalf("day file %s missing: %v", name, err)
		}
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%s = %q (want %q)", name, raw, want)
		}
	}
}

// TestRotateKeepsNewest14: after enough rotations to exceed the keep count,
// exactly keepFiles files remain and the survivors are the newest (the oldest
// asides are purged; the live base keeps the latest record).
func TestRotateKeepsNewest14(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir, withTestLimits(80, 14))
	w := activeWriter(t)
	fixed := time.Date(2030, 1, 1, 12, 0, 0, 0, time.Local)
	w.now = func() time.Time { return fixed }
	const writes = 20
	for i := 0; i < writes; i++ {
		L().Info("purge-record-" + strings.Repeat("y", 60)) // each write forces a rotation
	}
	files := logFiles(t, filepath.Join(dir, "logs"))
	if len(files) != 14 {
		t.Fatalf("kept files = %d %v (want exactly 14)", len(files), files)
	}
	date := "20300101"
	if _, err := os.Stat(filepath.Join(dir, "logs", "sentia-"+date+"-001.log")); !os.IsNotExist(err) {
		t.Fatalf("the oldest aside -001 survived the purge: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "logs", "sentia-"+date+".log"))
	if err != nil || !strings.Contains(string(raw), "purge-record-") {
		t.Fatalf("live base file = %q, %v (want the newest record)", raw, err)
	}
}

// TestFatalLogsAndExits: Fatal/Fatalf mirror the log package semantics —
// an Error record then exit status 1. (The record goes through L(), so the
// sink is whatever Setup installed; console-only keeps the test hermetic.)
func TestFatalLogsAndExits(t *testing.T) {
	reset(t)
	buf := pipeStderr(t)
	Setup(t.TempDir(), WithConsoleOnly())
	var code int
	exit = func(c int) { code = c }
	t.Cleanup(func() { exit = os.Exit })

	Fatal("boom: ", io.EOF)
	if code != 1 {
		t.Fatalf("Fatal exit code = %d (want 1)", code)
	}
	Fatalf("bad interval %q", "x")
	// The TEXT handler quotes/escapes the Fatalf message, so assert on the
	// stable substrings only.
	waitFor(t, func() bool {
		s := buf.String()
		return strings.Contains(s, "boom: EOF") && strings.Contains(s, "level=ERROR") &&
			strings.Contains(s, "bad interval")
	}, "both Fatal lines on the stderr mirror")
	if code != 1 {
		t.Fatalf("Fatalf exit code = %d (want 1)", code)
	}
}

// probeHandler is a minimal slog.Handler used to observe fan-out decisions:
// it can reject records by level, fail on Handle, and remember With/Group calls.
type probeHandler struct {
	level     slog.Level
	handleErr error
	handled   int
	attrs     []slog.Attr
	groups    []string
}

func (h *probeHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level }

func (h *probeHandler) Handle(_ context.Context, _ slog.Record) error {
	h.handled++
	return h.handleErr
}

func (h *probeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return h
}

func (h *probeHandler) WithGroup(name string) slog.Handler {
	h.groups = append(append([]string(nil), h.groups...), name)
	return h
}

// TestMultiHandlerEnabledAndHandle covers the fan-out gate and error join: a
// sink that would filter the record is skipped, an error from another sink is
// returned, and Enabled stays true when at least one sink accepts the level.
func TestMultiHandlerEnabledAndHandle(t *testing.T) {
	ctx := context.Background()
	if (multiHandler{}).Enabled(ctx, slog.LevelInfo) {
		t.Fatal("an empty multiHandler must not enable any record")
	}

	quiet := &probeHandler{level: slog.LevelError}
	if (multiHandler{sinks: []slog.Handler{quiet}}).Enabled(ctx, slog.LevelInfo) {
		t.Fatal("multiHandler enabled Info with every sink at Error")
	}
	active := &probeHandler{level: slog.LevelInfo}
	if !(multiHandler{sinks: []slog.Handler{quiet, active}}).Enabled(ctx, slog.LevelInfo) {
		t.Fatal("multiHandler must enable Info when one sink accepts it")
	}

	sentinel := errors.New("sink write failed")
	failing := &probeHandler{level: slog.LevelInfo, handleErr: sentinel}
	h := multiHandler{sinks: []slog.Handler{quiet, failing, active}}
	err := h.Handle(ctx, slog.NewRecord(time.Now(), slog.LevelInfo, "fan out", 0))
	if !errors.Is(err, sentinel) {
		t.Fatalf("Handle error = %v (want the sink error)", err)
	}
	if quiet.handled != 0 {
		t.Fatalf("filtered sink handled %d records (want 0)", quiet.handled)
	}
	if failing.handled != 1 || active.handled != 1 {
		t.Fatalf("handled counts = failing %d, active %d (want 1 each)", failing.handled, active.handled)
	}
}

// TestMultiHandlerWithAttrsAndGroup: WithAttrs/WithGroup must reach every sink
// so the component tag and groups survive the fan-out.
func TestMultiHandlerWithAttrsAndGroup(t *testing.T) {
	p := &probeHandler{level: slog.LevelInfo}
	h := multiHandler{sinks: []slog.Handler{p}}
	derived := h.WithAttrs([]slog.Attr{slog.String("k", "v")}).WithGroup("g")
	_ = derived.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "derived", 0))
	if len(p.attrs) != 1 || p.attrs[0].Key != "k" || p.attrs[0].Value.String() != "v" {
		t.Fatalf("sink attrs = %v (want k=v)", p.attrs)
	}
	if len(p.groups) != 1 || p.groups[0] != "g" {
		t.Fatalf("sink groups = %v (want [g])", p.groups)
	}
}

// TestActiveFilePath (final review I3 seam): ActiveFilePath reports the file
// the sink is appending to — empty with no file sink (pre-Setup /
// WithConsoleOnly), the dated file under <dataDir>/logs after Setup, and the
// NEW root's file after a second Setup re-homes the sink (the storage-root
// migration's post-cutover step).
func TestActiveFilePath(t *testing.T) {
	reset(t)
	if got := ActiveFilePath(); got != "" {
		t.Fatalf("ActiveFilePath() before Setup = %q, want \"\"", got)
	}
	reset(t)
	Setup("", WithConsoleOnly())
	if got := ActiveFilePath(); got != "" {
		t.Fatalf("ActiveFilePath() with the console-only sink = %q, want \"\"", got)
	}

	reset(t)
	dirA := t.TempDir()
	Setup(dirA)
	wantA := filepath.Join(dirA, "logs", "sentia-"+time.Now().Format("20060102")+".log")
	if got := ActiveFilePath(); got != wantA {
		t.Fatalf("ActiveFilePath() after Setup = %q, want %q", got, wantA)
	}
	// A write lands in exactly that file.
	L().Info("seam probe")
	if b, err := os.ReadFile(ActiveFilePath()); err != nil || !strings.Contains(string(b), "seam probe") {
		t.Fatalf("record missing from the reported active file: %q, %v", b, err)
	}

	// Re-homing (the migration's second Setup): the reported path follows the
	// new root and the previous sink is closed, not appended to anymore.
	reset(t)
	dirB := t.TempDir()
	Setup(dirB)
	wantB := filepath.Join(dirB, "logs", "sentia-"+time.Now().Format("20060102")+".log")
	if got := ActiveFilePath(); got != wantB {
		t.Fatalf("ActiveFilePath() after re-homing = %q, want %q", got, wantB)
	}
}
