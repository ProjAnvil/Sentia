// component_test.go: component-scoped logger contract. Each named component
// writes the central aggregate plus its own rotating file. Component loggers
// stay valid across Setup re-homing, sanitize names, and keep rotation state
// independent from the central sink.
package logx

import (
	"encoding/json"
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

func componentLogFiles(t *testing.T, dataDir, component string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dataDir, "logs", "components", component, component+"-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(matches)
	return matches
}

func readJSONRecord(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log record %s: %v", path, err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 0 {
		t.Fatalf("empty log file %s", path)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &rec); err != nil {
		t.Fatalf("log line is not JSON in %s: %q (%v)", path, lines[len(lines)-1], err)
	}
	return rec
}

// TestComponentLoggerWritesCentralAndDedicatedFile: a component record lands
// in the central aggregate and in the component's own file, both tagged with
// the component name.
func TestComponentLoggerWritesCentralAndDedicatedFile(t *testing.T) {
	reset(t)
	buf := pipeStderr(t)
	dir := t.TempDir()
	Setup(dir)

	Component(ComponentServer).Info("component ready", "port", 8321)

	date := time.Now().Format("20060102")
	central := filepath.Join(dir, "logs", "sentia-"+date+".log")
	dedicated := filepath.Join(dir, "logs", "components", ComponentServer, ComponentServer+"-"+date+".log")
	for _, path := range []string{central, dedicated} {
		rec := readJSONRecord(t, path)
		if rec["msg"] != "component ready" || rec["level"] != "INFO" ||
			rec["component"] != ComponentServer || rec["port"] != float64(8321) {
			t.Fatalf("record in %s = %v (want component server record)", path, rec)
		}
	}
	waitFor(t, func() bool {
		s := buf.String()
		return strings.Contains(s, "component ready") && strings.Contains(s, "component="+ComponentServer)
	}, "component line on the stderr mirror")
}

// TestComponentLoggerBeforeSetupUsesStderr: an early component logger works
// before Setup and does not create files.
func TestComponentLoggerBeforeSetupUsesStderr(t *testing.T) {
	reset(t)
	buf := pipeStderr(t)
	// reset() runs before the pipe swap and restores the default handler bound
	// to the then-current stdErr. Re-arm the seam for the pre-Setup logger.
	mu.Lock()
	std = slog.New(slog.NewTextHandler(stdErr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	mu.Unlock()
	dir := t.TempDir()

	Component("early").Info("early component line")
	waitFor(t, func() bool {
		return strings.Contains(buf.String(), "early component line") &&
			strings.Contains(buf.String(), "component=early")
	}, "early component line on stderr")
	if _, err := os.Stat(filepath.Join(dir, "logs")); !os.IsNotExist(err) {
		t.Fatalf("early component logger created a logs dir: %v", err)
	}
}

// TestComponentNameSanitization keeps component names inside the components
// directory. Path separators and traversal segments cannot escape the log root.
func TestComponentNameSanitization(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir)

	Component("../bad name").Info("sanitized component line")

	want := filepath.Join(dir, "logs", "components", "bad-name", "bad-name-"+time.Now().Format("20060102")+".log")
	if got := ActiveComponentFilePath("../bad name"); got != want {
		t.Fatalf("ActiveComponentFilePath = %q, want %q", got, want)
	}
	rec := readJSONRecord(t, want)
	if rec["component"] != "bad-name" || rec["msg"] != "sanitized component line" {
		t.Fatalf("sanitized component record = %v", rec)
	}
}

// TestComponentRotationIsIndependent: component files rotate on their own
// thresholds. A busy component does not rotate another component's files or
// change the central rotation policy.
func TestComponentRotationIsIndependent(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir, withTestLimits(80, 2))

	for i := 0; i < 3; i++ {
		Component(ComponentServer).Info("server-rotation-record-" + strings.Repeat("x", 60))
	}
	Component(ComponentStore).Info("store short line")

	serverFiles := componentLogFiles(t, dir, ComponentServer)
	if len(serverFiles) != 2 {
		t.Fatalf("server component files = %v (want 2 after purge)", serverFiles)
	}
	if !strings.Contains(filepath.Base(serverFiles[0]), "-002.log") ||
		!strings.Contains(string(mustReadFile(t, serverFiles[0])), "server-rotation-record") {
		t.Fatalf("rotated server file %s = %q", serverFiles[0], mustReadFile(t, serverFiles[0]))
	}

	storeFiles := componentLogFiles(t, dir, ComponentStore)
	if len(storeFiles) != 1 {
		t.Fatalf("store component files = %v (want 1; store did not rotate)", storeFiles)
	}
	if !strings.Contains(string(mustReadFile(t, storeFiles[0])), "store short line") {
		t.Fatalf("store component file = %q", mustReadFile(t, storeFiles[0]))
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestComponentLoggerSurvivesRehome: a logger obtained before a second Setup
// follows the new log root. This is the storage-root migration path.
func TestComponentLoggerSurvivesRehome(t *testing.T) {
	reset(t)
	dirA := t.TempDir()
	dirB := t.TempDir()
	Setup(dirA)
	logger := Component(ComponentServer)
	logger.Info("before rehome")

	Setup(dirB)
	logger.Info("after rehome")

	date := time.Now().Format("20060102")
	wantB := filepath.Join(dirB, "logs", "components", ComponentServer, ComponentServer+"-"+date+".log")
	if got := ActiveComponentFilePath(ComponentServer); got != wantB {
		t.Fatalf("component path after rehome = %q, want %q", got, wantB)
	}
	raw := string(mustReadFile(t, wantB))
	if !strings.Contains(raw, "after rehome") || strings.Contains(raw, "before rehome") {
		t.Fatalf("new component file = %q (want only the post-rehome record)", raw)
	}
}

// TestComponentLoggerConcurrentRehome logs while Setup swaps the log root.
// The read lock held across Handle must make the rehome wait for in-flight
// records and let every later record use the new root.
func TestComponentLoggerConcurrentRehome(t *testing.T) {
	reset(t)
	dirA := t.TempDir()
	dirB := t.TempDir()
	Setup(dirA)
	logger := Component(ComponentServer)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			for j := 0; j < 25; j++ {
				logger.Info("concurrent rehome record", "worker", n, "seq", j)
			}
		}(i)
	}
	close(start)
	Setup(dirB)
	wg.Wait()
	logger.Info("after concurrent rehome")

	path := ActiveComponentFilePath(ComponentServer)
	wantB := filepath.Join(dirB, "logs", "components", ComponentServer, ComponentServer+"-"+time.Now().Format("20060102")+".log")
	if path != wantB {
		t.Fatalf("component path = %q, want %q", path, wantB)
	}
	raw := string(mustReadFile(t, wantB))
	if !strings.Contains(raw, "after concurrent rehome") {
		t.Fatalf("new component file missing post-rehome record: %q", raw)
	}
}

// TestComponentLoggerWithAttrsAndGroup keeps slog With/WithGroup semantics
// on both sinks and keeps the component field at the record root.
func TestComponentLoggerWithAttrsAndGroup(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir)

	Component(ComponentKB).With("request", "r1").WithGroup("kb").Info("searched", "hits", 2)

	path := filepath.Join(dir, "logs", "components", ComponentKB, ComponentKB+"-"+time.Now().Format("20060102")+".log")
	rec := readJSONRecord(t, path)
	if rec["component"] != ComponentKB || rec["request"] != "r1" {
		t.Fatalf("root fields = %v (want component and request)", rec)
	}
	group, ok := rec["kb"].(map[string]any)
	if !ok || group["hits"] != float64(2) {
		t.Fatalf("grouped fields = %v (want kb.hits=2)", rec["kb"])
	}
}

// TestComponentNamesListsManagedComponents: ComponentNames is the management
// surface for operators and tests; it lists every shipped component exactly once.
func TestComponentNamesListsManagedComponents(t *testing.T) {
	want := []string{
		ComponentCLI, ComponentServer, ComponentStore, ComponentWorkflow,
		ComponentAgent, ComponentChatbot, ComponentPerception, ComponentGraph,
		ComponentKB, ComponentKBEngine, ComponentSCV, ComponentDocgen,
		ComponentSense, ComponentMigration, ComponentErrcode, ComponentDemo,
	}
	got := ComponentNames()
	if len(got) != len(want) {
		t.Fatalf("ComponentNames() = %v (want %v)", got, want)
	}
	set := make(map[string]bool, len(got))
	for _, name := range got {
		if set[name] {
			t.Fatalf("duplicate component name %q in %v", name, got)
		}
		set[name] = true
	}
	for _, name := range want {
		if !set[name] {
			t.Fatalf("ComponentNames() missing %q: %v", name, got)
		}
	}
}

// TestComponentFatalLogsAndExits: component Fatal helpers write to the
// component file and exit 1.
func TestComponentFatalLogsAndExits(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir)
	var code int
	exit = func(c int) { code = c }
	t.Cleanup(func() { exit = os.Exit })

	ComponentFatal(ComponentCLI, "startup failed: ", io.EOF)
	if code != 1 {
		t.Fatalf("ComponentFatal exit code = %d (want 1)", code)
	}
	ComponentFatalf(ComponentCLI, "bad value %q", "x")

	path := ActiveComponentFilePath(ComponentCLI)
	raw := string(mustReadFile(t, path))
	if !strings.Contains(raw, "startup failed: EOF") || !strings.Contains(raw, "bad value") {
		t.Fatalf("component fatal file = %q", raw)
	}
	if !strings.Contains(raw, "component") || !strings.Contains(raw, ComponentCLI) {
		t.Fatalf("fatal file missing component tag: %q", raw)
	}
}

// TestWithRotationOption tunes the public rotation settings. Invalid values
// fall back to defaults rather than disabling rotation entirely.
func TestWithRotationOption(t *testing.T) {
	reset(t)
	dir := t.TempDir()
	Setup(dir, WithRotation(80, 3))

	mu.RLock()
	cfg := activeConfig
	mu.RUnlock()
	if cfg.maxBytes != 80 || cfg.keepFiles != 3 {
		t.Fatalf("rotation config = %+v (want 80 bytes / 3 files)", cfg)
	}

	reset(t)
	dir = t.TempDir()
	Setup(dir, WithRotation(0, -1))
	mu.RLock()
	cfg = activeConfig
	mu.RUnlock()
	if cfg.maxBytes != defaultMaxBytes || cfg.keepFiles != defaultKeepFiles {
		t.Fatalf("invalid rotation config = %+v (want defaults)", cfg)
	}
}
