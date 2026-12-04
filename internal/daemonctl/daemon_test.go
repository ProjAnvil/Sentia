// daemon_test.go: hermetic tests for PID/state files, stale detection, and
// process lifecycle transitions. No real server process is started here.
package daemonctl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testManager(t *testing.T) (*Manager, string) {
	t.Helper()
	home := t.TempDir()
	m := New(home)
	m.now = func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }
	m.startProcess = func(Config, string, string) (int, error) { return 4242, nil }
	m.alive = func(int) bool { return true }
	m.matches = func(int, string, time.Time) bool { return true }
	m.signal = func(int, bool) error { return nil }
	m.waitForExit = func(int, time.Duration) bool { return true }
	m.waitReady = func(context.Context, int, string) error { return nil }
	m.portOccupied = func(context.Context, string) bool { return false }
	return m, home
}

func TestStartWritesPidAndStateUnderHome(t *testing.T) {
	m, home := testManager(t)
	cfg := Config{Addr: ":9000", DataDir: "/tmp/sentia-data"}

	st, err := m.Start(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if st.PID != 4242 || st.Addr != cfg.Addr || st.DataDir != cfg.DataDir {
		t.Fatalf("state = %+v, want pid 4242 and config %+v", st, cfg)
	}
	raw, err := os.ReadFile(filepath.Join(home, "sentia.pid"))
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	if string(raw) != "4242\n" {
		t.Fatalf("pid file = %q, want %q", raw, "4242\n")
	}
	loaded, err := m.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.PID != 4242 || loaded.Path != filepath.Join(home, "logs", "sentia-daemon.log") {
		t.Fatalf("loaded state = %+v", loaded)
	}
}

func TestStartRefusesLiveProcess(t *testing.T) {
	m, _ := testManager(t)
	if err := m.save(State{PID: 77, Addr: ":8321", DataDir: "/tmp/data", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}

	_, err := m.Start(context.Background(), Config{Addr: ":8321", DataDir: "/tmp/data"})
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("Start with live PID = %v, want ErrAlreadyRunning", err)
	}
}

func TestStartClearsStalePid(t *testing.T) {
	m, _ := testManager(t)
	m.alive = func(int) bool { return false }
	if err := m.save(State{PID: 77, Addr: ":8321", DataDir: "/tmp/data", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}

	st, err := m.Start(context.Background(), Config{Addr: ":8321", DataDir: "/tmp/data"})
	if err != nil {
		t.Fatalf("Start after stale PID: %v", err)
	}
	if st.PID != 4242 {
		t.Fatalf("state pid = %d, want 4242", st.PID)
	}
}

func TestStartRefusesOccupiedPort(t *testing.T) {
	m, _ := testManager(t)
	m.portOccupied = func(context.Context, string) bool { return true }

	_, err := m.Start(context.Background(), Config{Addr: ":8321", DataDir: "/tmp/data"})
	if err == nil || !strings.Contains(err.Error(), "already serves HTTP") {
		t.Fatalf("Start with occupied port = %v, want occupied-port error", err)
	}
}

func TestStopSendsTermThenKillsWhenNeeded(t *testing.T) {
	m, _ := testManager(t)
	if err := m.save(State{PID: 99, Addr: ":8321", DataDir: "/tmp/data", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var calls []string
	m.signal = func(pid int, force bool) error {
		if force {
			calls = append(calls, "kill")
		} else {
			calls = append(calls, "term")
		}
		return nil
	}
	m.waitForExit = func(int, time.Duration) bool { return false }

	st, err := m.Stop(context.Background())
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if st.PID != 99 {
		t.Fatalf("stopped state pid = %d, want 99", st.PID)
	}
	if len(calls) != 2 || calls[0] != "term" || calls[1] != "kill" {
		t.Fatalf("signal calls = %v, want [term kill]", calls)
	}
	if _, err := os.Stat(filepath.Join(m.home, "sentia.pid")); !os.IsNotExist(err) {
		t.Fatalf("pid file survived stop: %v", err)
	}
}

func TestStopWhenNotRunning(t *testing.T) {
	m, _ := testManager(t)
	if _, err := m.Stop(context.Background()); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("Stop without state = %v, want ErrNotRunning", err)
	}
}

func TestStatusRejectsMismatchedProcess(t *testing.T) {
	m, _ := testManager(t)
	if err := m.save(State{PID: 101, Addr: ":8321", DataDir: "/tmp/data", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	m.matches = func(int, string, time.Time) bool { return false }

	_, err := m.Status()
	if !errors.Is(err, ErrStalePID) {
		t.Fatalf("Status with mismatched process = %v, want ErrStalePID", err)
	}
}

func TestRestartStopsThenStarts(t *testing.T) {
	m, _ := testManager(t)
	if err := m.save(State{PID: 55, Addr: ":8321", DataDir: "/tmp/data", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var calls []string
	m.signal = func(pid int, force bool) error {
		calls = append(calls, "term-"+strconv.Itoa(pid))
		return nil
	}

	st, err := m.Restart(context.Background(), Config{Addr: ":9000", DataDir: "/tmp/next"})
	if err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if st.PID != 4242 || st.Addr != ":9000" {
		t.Fatalf("restart state = %+v", st)
	}
	if len(calls) != 1 || calls[0] != "term-55" {
		t.Fatalf("restart signal calls = %v", calls)
	}
}
