//go:build !windows

// The doubles below are unix-shaped end to end: the stub scv binary is a
// /bin/sh script and holdLock flocks the analysis-dir lock file, so this
// suite pins the unix behavior (which must stay byte-identical). The
// Windows degrade semantics are pinned separately in
// platform_windows_test.go.

package scvrun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// stubSCV writes a shell script masquerading as the scv binary. Behavior is
// selected by $SCV_STUB_MODE; admin verbs (repo remove) append their argv to
// the admin log so the NAME_EXISTS recovery path is observable.
const stubScript = `#!/bin/sh
if [ "$SCV_HOME" != "$SCV_STUB_HOME" ]; then
  echo "wrong SCV_HOME: $SCV_HOME" >&2
  exit 1
fi
if [ "$1" = "repo" ] || [ "$2" = "repo" ]; then
  echo "$@" >> "$SCV_STUB_ADMIN_LOG"
  exit 0
fi
case "$SCV_STUB_MODE" in
  ok)
    echo '{"id":"j_1","seq":1,"ts":"2026-11-14T00:00:00Z","type":"stage_started","stage":"checking"}'
    echo '{"id":"j_1","seq":2,"ts":"2026-11-14T00:00:01Z","type":"stage_finished","stage":"checking"}'
    echo '{"id":"j_1","seq":3,"ts":"2026-11-14T00:00:01Z","type":"stage_started","stage":"perceive"}'
    echo '{"id":"j_1","seq":4,"ts":"2026-11-14T00:00:02Z","type":"stage_finished","stage":"perceive"}'
    echo '{"id":"j_1","seq":5,"ts":"2026-11-14T00:00:02Z","type":"degraded","stage":"checking","detail":{"reason":"llm-unconfigured"}}'
    echo '{"id":"j_1","seq":6,"ts":"2026-11-14T00:00:03Z","type":"job_result","stage":"done","detail":{"analysis_dir":"'"$SCV_STUB_ANALYSIS_DIR"'","perception_status":"ok"}}'
    echo "human diagnostics" >&2
    exit 0
    ;;
  skip)
    echo '{"id":"j_2","seq":1,"ts":"2026-11-14T00:00:00Z","type":"stage_started","stage":"checking"}'
    echo '{"id":"j_2","seq":2,"ts":"2026-11-14T00:00:01Z","type":"job_result","stage":"skipped","detail":{"reason":"commit-unchanged"}}'
    exit 0
    ;;
  name_exists_once)
    if [ -f "$SCV_STUB_ADMIN_LOG" ]; then
      # Retry after repo remove: succeed.
      SCV_STUB_MODE=ok exec "$0" "$@"
    fi
    echo "NAME_EXISTS: entry exists" >&2
    exit 7
    ;;
  notokenresult)
    echo '{"id":"j_3","seq":1,"ts":"2026-11-14T00:00:00Z","type":"stage_started","stage":"checking"}'
    exit 0
    ;;
  sleep) sleep 30 ;;
esac
echo "stub failure: $SCV_STUB_MODE" >&2
exit ${SCV_STUB_EXIT:-1}
`

// newStubRunner prepares a Runner whose Binary is the stub and whose Home has
// a minimal runtime marker (perception/perceive.py), returning the dir for
// assertions.
func newStubRunner(t *testing.T) (*Runner, string) {
	t.Helper()
	dir := t.TempDir()
	stub := filepath.Join(dir, "scv")
	if err := os.WriteFile(stub, []byte(stubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "scvhome")
	if err := os.MkdirAll(filepath.Join(home, "perception"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "perception", "perceive.py"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SCV_STUB_ADMIN_LOG", filepath.Join(dir, "admin.log"))
	t.Setenv("SCV_STUB_HOME", home)
	t.Setenv("SCV_HOME", filepath.Join(dir, "foreign"))
	t.Setenv("SCV_STUB_ANALYSIS_DIR", filepath.Join(home, "analysis", "r1"))
	r := &Runner{Binary: stub, Home: home, Timeout: 10 * time.Second, inflight: map[string]bool{}}
	return r, dir
}

func TestRunnerAvailable(t *testing.T) {
	r, _ := newStubRunner(t)
	if !r.Available() {
		t.Fatal("expected available with binary + perceive.py in place")
	}
	if err := os.Remove(filepath.Join(r.Home, "perception", "perceive.py")); err != nil {
		t.Fatal(err)
	}
	if r.Available() {
		t.Fatal("expected unavailable without the runtime marker")
	}
	dist := filepath.Join(r.Home, "perception", "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "scv-perception"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r.Available() {
		t.Fatal("native structure analysis also requires the loader")
	}
	if err := os.MkdirAll(filepath.Join(dist, "loader"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "loader", "perception-loader"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !r.Available() {
		t.Fatal("native bundle must not require perceive.py")
	}
}

func TestRunOKDecodesStreamAndWritesConfig(t *testing.T) {
	r, _ := newStubRunner(t)
	t.Setenv("SCV_STUB_MODE", "ok")
	var seen []string
	res, err := r.Run(context.Background(), "/tmp/repo", "r1", false, func(ev Event) {
		seen = append(seen, ev.Type)
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.JobID != "j_1" || res.State != "done" || res.Skipped {
		t.Fatalf("result: %+v", res)
	}
	if res.PerceptionStatus != "ok" || res.AnalysisDir != filepath.Join(r.Home, "analysis", "r1") {
		t.Fatalf("result detail: %+v", res)
	}
	if len(res.Stages) != 2 || res.Stages[0] != "checking" || res.Stages[1] != "perceive" {
		t.Fatalf("stages: %v", res.Stages)
	}
	if len(res.Degraded) != 1 || res.Degraded[0] != "llm-unconfigured" {
		t.Fatalf("degraded: %v", res.Degraded)
	}
	if len(seen) != 6 {
		t.Fatalf("onEvent calls: %d", len(seen))
	}
	// The deterministic engine config must be written on first run.
	cfg, err := os.ReadFile(filepath.Join(r.Home, "config.json"))
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if !strings.Contains(string(cfg), `"structure_analysis_enabled":true`) {
		t.Fatalf("config content: %s", cfg)
	}
}

func TestRunSkippedMapsResult(t *testing.T) {
	r, _ := newStubRunner(t)
	t.Setenv("SCV_STUB_MODE", "skip")
	res, err := r.Run(context.Background(), "/tmp/repo", "r1", false, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !res.Skipped || res.SkippedReason != "commit-unchanged" || res.State != "skipped" {
		t.Fatalf("result: %+v", res)
	}
}

func TestRunExitCodeMapping(t *testing.T) {
	cases := []struct {
		exit int
		want error
	}{
		{2, ErrRunFailed},
		{3, ErrVersionIncompatible},
		{5, ErrLocked},
		{9, ErrEnvIncomplete},
		{10, ErrCancelled},
		{1, ErrRunFailed},
	}
	for _, tc := range cases {
		r, _ := newStubRunner(t)
		t.Setenv("SCV_STUB_MODE", "generic")
		t.Setenv("SCV_STUB_EXIT", strconv.Itoa(tc.exit))
		_, err := r.Run(context.Background(), "/tmp/repo", "r1", false, nil)
		if !errors.Is(err, tc.want) {
			t.Fatalf("exit %d: got %v, want %v", tc.exit, err, tc.want)
		}
	}
}

func TestRunNameExistsRecoversViaRepoRemove(t *testing.T) {
	r, dir := newStubRunner(t)
	t.Setenv("SCV_STUB_MODE", "name_exists_once")
	res, err := r.Run(context.Background(), "/tmp/repo", "r1", false, nil)
	if err != nil {
		t.Fatalf("run after recovery: %v", err)
	}
	if res.State != "done" {
		t.Fatalf("state: %+v", res)
	}
	admin, err := os.ReadFile(filepath.Join(dir, "admin.log"))
	if err != nil {
		t.Fatalf("admin log: %v", err)
	}
	if !strings.Contains(string(admin), "repo remove r1 --confirm") {
		t.Fatalf("admin log: %s", admin)
	}
}

func TestRunMissingJobResultFails(t *testing.T) {
	r, _ := newStubRunner(t)
	t.Setenv("SCV_STUB_MODE", "notokenresult")
	_, err := r.Run(context.Background(), "/tmp/repo", "r1", false, nil)
	if !errors.Is(err, ErrRunFailed) {
		t.Fatalf("got %v, want ErrRunFailed", err)
	}
}

func TestRunTimeoutKillsStub(t *testing.T) {
	r, _ := newStubRunner(t)
	t.Setenv("SCV_STUB_MODE", "sleep")
	r.Timeout = 500 * time.Millisecond
	start := time.Now()
	_, err := r.Run(context.Background(), "/tmp/repo", "r1", false, nil)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v, want ErrTimeout", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("timeout took too long: %s", time.Since(start))
	}
}

func TestRunInFlightGuard(t *testing.T) {
	r, _ := newStubRunner(t)
	t.Setenv("SCV_STUB_MODE", "sleep")
	r.Timeout = 15 * time.Second
	var wg sync.WaitGroup
	wg.Add(2)
	results := make([]error, 2)
	go func() { defer wg.Done(); _, results[0] = r.Run(context.Background(), "/tmp/repo", "r1", false, nil) }()
	// Give the first run a moment to claim the project before racing.
	time.Sleep(100 * time.Millisecond)
	go func() { defer wg.Done(); _, results[1] = r.Run(context.Background(), "/tmp/repo", "r1", false, nil) }()
	wg.Wait()
	// Whichever call lost the guard must see ErrLocked, the other ErrTimeout.
	locked, timedOut := 0, 0
	for _, err := range results {
		switch {
		case errors.Is(err, ErrLocked):
			locked++
		case errors.Is(err, ErrTimeout):
			timedOut++
		}
	}
	if locked != 1 || timedOut != 1 {
		t.Fatalf("results: locked=%d timedOut=%d (%v / %v)", locked, timedOut, results[0], results[1])
	}
}

// holdLock opens <home>/analysis/<project>/.scv-lock (creating the dir and
// file the way the engine's AcquireRepoLock would) and holds an exclusive
// non-blocking flock on it, returning the release func. The holder is this
// process on an independent fd — flock contention is per open-file
// description, so LockHeld's own open sees EWOULDBLOCK exactly as it would
// against a foreign engine subprocess.
func holdLock(t *testing.T, home, project string) func() {
	t.Helper()
	dir := filepath.Join(home, "analysis", project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, ".scv-lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("hold flock: %v", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
}

// TestLockHeld pins the orphan-run probe: held lock -> true, released or
// absent lock file -> false, never-scanned project (no lock file) -> false.
func TestLockHeld(t *testing.T) {
	r, _ := newStubRunner(t)
	if r.LockHeld("r1") {
		t.Fatal("never-scanned project has no lock file: LockHeld must be false")
	}
	release := holdLock(t, r.Home, "r1")
	if !r.LockHeld("r1") {
		t.Fatal("held lock: LockHeld must be true")
	}
	release()
	if r.LockHeld("r1") {
		t.Fatal("released lock: LockHeld must be false")
	}
}
