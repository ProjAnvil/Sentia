// Package daemonctl owns the Sentia daemon PID, state, and process lifecycle.
// Control files live in one home directory, normally ~/.sentia. They keep the
// managed process identifiable after the CLI command that started it exits.
package daemonctl

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	json "encoding/json/v2"
)

const (
	pidFileName   = "sentia.pid"
	stateFileName = "sentia.daemon.json"
	lockFileName  = "sentia.start.lock"
	logFileName   = "sentia-daemon.log"

	stopGracePeriod = 10 * time.Second
	readyTimeout    = 10 * time.Second
	startTolerance  = 2 * time.Second
)

var (
	// ErrNotRunning reports no managed process in the state file.
	ErrNotRunning = errors.New("sentia is not running")
	// ErrAlreadyRunning reports a live process that matches the state file.
	ErrAlreadyRunning = errors.New("sentia is already running")
	// ErrStalePID reports a PID file that no longer identifies the managed process.
	ErrStalePID = errors.New("sentia PID file is stale")
)

// Config describes the foreground serve command that the daemon runs.
type Config struct {
	Addr    string
	DataDir string
}

// State records the managed process.
type State struct {
	PID        int       `json:"pid"`
	Addr       string    `json:"addr"`
	DataDir    string    `json:"data_dir"`
	Executable string    `json:"executable"`
	StartedAt  time.Time `json:"started_at"`

	// Path is the daemon stdout/stderr log. It is derived from home on load.
	Path string `json:"-"`
}

// Manager owns daemon control files under home.
type Manager struct {
	home string

	now          func() time.Time
	startProcess func(Config, string, string) (int, error)
	alive        func(int) bool
	matches      func(int, string, time.Time) bool
	signal       func(int, bool) error
	waitForExit  func(int, time.Duration) bool
	waitReady    func(context.Context, int, string) error
	portOccupied func(context.Context, string) bool
}

// New builds a Manager with production process hooks.
func New(home string) *Manager {
	return &Manager{
		home:         home,
		now:          time.Now,
		startProcess: startDetached,
		alive:        processAlive,
		matches:      processMatches,
		signal:       terminateProcess,
		waitForExit:  waitForExit,
		waitReady:    WaitReady,
		portOccupied: portOccupied,
	}
}

// Home returns the control directory.
func (m *Manager) Home() string { return m.home }

// PidPath returns the PID file path.
func (m *Manager) PidPath() string { return filepath.Join(m.home, pidFileName) }

// StatePath returns the JSON state file path.
func (m *Manager) StatePath() string { return filepath.Join(m.home, stateFileName) }

// LogPath returns the daemon stdout/stderr log path.
func (m *Manager) LogPath() string { return filepath.Join(m.home, "logs", logFileName) }

// Load reads the current state. It returns ErrNotRunning when no state file
// exists.
func (m *Manager) Load() (State, error) {
	raw, err := os.ReadFile(m.StatePath())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return State{}, ErrNotRunning
		}
		return State{}, fmt.Errorf("read daemon state: %w", err)
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("parse daemon state: %w", err)
	}
	st.Path = m.LogPath()
	return st, nil
}

// Status returns live state and removes stale control files.
func (m *Manager) Status() (State, error) {
	st, err := m.Load()
	if err != nil {
		return State{}, err
	}
	if !m.alive(st.PID) || !m.matches(st.PID, st.Executable, st.StartedAt) {
		_ = m.remove()
		return State{}, ErrStalePID
	}
	return st, nil
}

// Start launches the managed serve process and waits until it accepts HTTP.
func (m *Manager) Start(ctx context.Context, cfg Config) (State, error) {
	if err := os.MkdirAll(filepath.Dir(m.LogPath()), 0o755); err != nil {
		return State{}, fmt.Errorf("create daemon log dir: %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return State{}, fmt.Errorf("find sentia executable: %w", err)
	}

	current, err := m.Load()
	if err == nil {
		if m.alive(current.PID) && m.matches(current.PID, current.Executable, current.StartedAt) {
			return current, ErrAlreadyRunning
		}
		_ = m.remove()
	} else if !errors.Is(err, ErrNotRunning) {
		return State{}, err
	}

	probeCtx, cancelProbe := context.WithTimeout(ctx, 500*time.Millisecond)
	occupied := m.portOccupied(probeCtx, cfg.Addr)
	cancelProbe()
	if occupied {
		return State{}, fmt.Errorf("listen address %s already serves HTTP", cfg.Addr)
	}

	release, err := m.acquireLock(exe)
	if err != nil {
		if errors.Is(err, ErrAlreadyRunning) {
			if live, loadErr := m.Load(); loadErr == nil {
				return live, ErrAlreadyRunning
			}
		}
		return State{}, err
	}
	defer release()

	pid, err := m.startProcess(cfg, exe, m.LogPath())
	if err != nil {
		return State{}, fmt.Errorf("start daemon: %w", err)
	}
	st := State{
		PID:        pid,
		Addr:       cfg.Addr,
		DataDir:    cfg.DataDir,
		Executable: exe,
		StartedAt:  m.now(),
		Path:       m.LogPath(),
	}
	if err := m.save(st); err != nil {
		_ = m.signal(pid, true)
		_ = m.remove()
		return State{}, err
	}

	readyCtx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	if err := m.waitReady(readyCtx, pid, cfg.Addr); err != nil {
		_ = m.signal(pid, true)
		_ = m.waitForExit(pid, 2*time.Second)
		_ = m.remove()
		return State{}, fmt.Errorf("daemon did not become ready: %w", err)
	}
	return st, nil
}

// Stop terminates the managed process. Termination is idempotent.
func (m *Manager) Stop(ctx context.Context) (State, error) {
	st, err := m.Load()
	if err != nil {
		return State{}, err
	}
	if !m.alive(st.PID) || !m.matches(st.PID, st.Executable, st.StartedAt) {
		_ = m.remove()
		return State{}, ErrStalePID
	}
	if err := m.signal(st.PID, false); err != nil && m.alive(st.PID) {
		return State{}, fmt.Errorf("stop daemon: %w", err)
	}
	if !m.waitForExit(st.PID, stopGracePeriod) {
		if err := m.signal(st.PID, true); err != nil && m.alive(st.PID) {
			return State{}, fmt.Errorf("kill daemon: %w", err)
		}
		_ = m.waitForExit(st.PID, 2*time.Second)
	}
	_ = ctx.Err()
	if err := m.remove(); err != nil {
		return State{}, err
	}
	return st, nil
}

// Restart stops any managed process, then starts a new one.
func (m *Manager) Restart(ctx context.Context, cfg Config) (State, error) {
	if _, err := m.Stop(ctx); err != nil &&
		!errors.Is(err, ErrNotRunning) && !errors.Is(err, ErrStalePID) {
		return State{}, err
	}
	return m.Start(ctx, cfg)
}

func (m *Manager) save(st State) error {
	if err := os.MkdirAll(m.home, 0o755); err != nil {
		return fmt.Errorf("create daemon home: %w", err)
	}
	raw, err := json.Marshal(&st)
	if err != nil {
		return fmt.Errorf("encode daemon state: %w", err)
	}
	tmp := m.StatePath() + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("write daemon state: %w", err)
	}
	if err := os.Rename(tmp, m.StatePath()); err != nil {
		return fmt.Errorf("install daemon state: %w", err)
	}
	if err := os.WriteFile(m.PidPath(), []byte(strconv.Itoa(st.PID)+"\n"), 0o600); err != nil {
		return fmt.Errorf("write daemon PID: %w", err)
	}
	return nil
}

func (m *Manager) remove() error {
	var errs []error
	for _, path := range []string{m.PidPath(), m.StatePath()} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (m *Manager) acquireLock(exe string) (func(), error) {
	path := filepath.Join(m.home, lockFileName)
	for range 2 {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, writeErr := f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
			closeErr := f.Close()
			if writeErr == nil && closeErr == nil {
				return func() { _ = os.Remove(path) }, nil
			}
			_ = os.Remove(path)
			if writeErr != nil {
				return func() {}, fmt.Errorf("write daemon lock: %w", writeErr)
			}
			return func() {}, fmt.Errorf("close daemon lock: %w", closeErr)
		}
		if !errors.Is(err, fs.ErrExist) {
			return func() {}, fmt.Errorf("acquire daemon lock: %w", err)
		}
		raw, readErr := os.ReadFile(path)
		pid, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
		if readErr == nil && convErr == nil && m.alive(pid) && m.matches(pid, exe, time.Now()) {
			return func() {}, ErrAlreadyRunning
		}
		_ = os.Remove(path)
	}
	return func() {}, errors.New("daemon start lock remained busy")
}

func startDetached(cfg Config, exe, logPath string) (int, error) {
	out, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, fmt.Errorf("open daemon log: %w", err)
	}
	defer out.Close()

	cmd := exec.Command(exe, "serve", "--addr", cfg.Addr, "--data", cfg.DataDir)
	cmd.Stdin = nil
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Env = append(os.Environ(), "SENTIA_DAEMON=1")
	prepareDetached(cmd)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	if err := cmd.Process.Release(); err != nil {
		return 0, fmt.Errorf("release daemon process: %w", err)
	}
	return pid, nil
}

func waitForExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !processAlive(pid) {
			return true
		}
		if time.Until(deadline) <= 0 {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func portOccupied(ctx context.Context, addr string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, readyURL(addr), nil)
	if err != nil {
		return false
	}
	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return true
}

// WaitReady waits for a child web server to respond while its process is alive.
func WaitReady(ctx context.Context, pid int, addr string) error {
	url := readyURL(addr)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err == nil {
			resp, doErr := client.Do(req)
			if doErr == nil {
				_ = resp.Body.Close()
				if processAlive(pid) {
					return nil
				}
				return fmt.Errorf("HTTP endpoint is served by another process")
			}
			err = doErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func readyURL(addr string) string {
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr
	}
	return "http://" + addr
}
