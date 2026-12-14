// cli_test.go: Cobra command surface contract. The binary must keep the
// existing foreground commands and add managed daemon commands.
package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sentia/internal/daemonctl"
)

func TestSentiaHome(t *testing.T) {
	user := t.TempDir()
	t.Setenv("HOME", user)
	t.Setenv("USERPROFILE", user)
	home, legacy := t.TempDir(), t.TempDir()
	for _, tc := range []struct{ home, legacy, data, control string }{
		{"", "", filepath.Join(user, ".sentia"), filepath.Join(user, ".sentia")},
		{"", legacy, legacy, filepath.Join(user, ".sentia")},
		{home, legacy, home, home},
	} {
		t.Setenv("SENTIA_HOME", tc.home)
		t.Setenv("SENTIA_DATA", tc.legacy)
		cmd := newRootCmd()
		if got := cmd.PersistentFlags().Lookup("data").Value.String(); got != tc.data || daemonManager().Home() != tc.control {
			t.Errorf("data=%q control=%q, want %q and %q", got, daemonManager().Home(), tc.data, tc.control)
		}
		if err := cmd.ParseFlags([]string{"--data", user}); err != nil {
			t.Fatal(err)
		}
		if got := cmd.PersistentFlags().Lookup("data").Value.String(); got != user {
			t.Errorf("--data did not override environment: %s", got)
		}
	}
}

func TestDemoResetCommand(t *testing.T) {
	cmd, _, err := newRootCmd().Find([]string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"reset", "serve", "addr"} {
		if cmd.Flags().Lookup(flag) == nil {
			t.Errorf("demo is missing --%s", flag)
		}
	}
}

func TestRootCommandSurface(t *testing.T) {
	root := newRootCmd()
	want := []string{"serve", "demo", "agent", "worktrees", "start", "stop", "restart", "status", "version"}
	for _, name := range want {
		cmd, _, err := root.Find([]string{name})
		if err != nil || cmd == nil || cmd.Name() != name {
			t.Fatalf("root command %q missing: cmd=%v err=%v", name, cmd, err)
		}
	}
	if root.PersistentFlags().Lookup("data") == nil {
		t.Fatal("root persistent flag --data is missing")
	}
	for _, name := range []string{"start", "restart", "serve"} {
		cmd, _, err := root.Find([]string{name})
		if err != nil || cmd == nil {
			t.Fatalf("find %s: %v", name, err)
		}
		if cmd.Flags().Lookup("addr") == nil {
			t.Fatalf("%s command has no --addr flag", name)
		}
	}
}

func TestVersionCommand(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("version command: %v", err)
	}
	if !strings.Contains(out.String(), "sentia "+version) {
		t.Fatalf("version output = %q, want sentia %s", out.String(), version)
	}
}

func TestBannerIsPureASCII(t *testing.T) {
	for i, r := range banner() {
		if r == '\n' || (r >= 0x20 && r <= 0x7e) {
			continue
		}
		t.Fatalf("banner contains non-ASCII rune %q at byte %d", r, i)
	}
	if !strings.Contains(banner(), "Sentia "+version) {
		t.Fatalf("banner missing version: %q", banner())
	}
}

func TestRootHelpShowsBanner(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatalf("help command: %v", err)
	}
	if !strings.Contains(out.String(), bannerArt) {
		t.Fatalf("help output missing banner: %q", out.String())
	}
}

func testState() daemonctl.State {
	return daemonctl.State{
		PID:       4242,
		Addr:      ":8321",
		DataDir:   "/tmp/sentia-data",
		Path:      "/tmp/sentia/logs/sentia-daemon.log",
		StartedAt: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC),
	}
}

func TestStartResultIsFriendly(t *testing.T) {
	var out bytes.Buffer
	if err := writeStartResult(&out, testState(), nil); err != nil {
		t.Fatalf("writeStartResult: %v", err)
	}
	for _, want := range []string{bannerArt, "Sentia is up and running.", "Web UI", "http://localhost:8321", "Next steps", "sentia stop"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("start output missing %q:\n%s", want, out.String())
		}
	}
	t.Logf("start output:\n%s", out.String())
}

func TestStartResultAlreadyRunning(t *testing.T) {
	var out bytes.Buffer
	if err := writeStartResult(&out, testState(), daemonctl.ErrAlreadyRunning); err != nil {
		t.Fatalf("writeStartResult: %v", err)
	}
	for _, want := range []string{"already running", "No changes made", "sentia restart"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("already-running output missing %q:\n%s", want, out.String())
		}
	}
}

func TestStopResultIsFriendly(t *testing.T) {
	var out bytes.Buffer
	if err := writeStopResult(&out, testState(), nil); err != nil {
		t.Fatalf("writeStopResult: %v", err)
	}
	for _, want := range []string{"Sentia stopped cleanly.", "PID", "4242", "sentia start"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("stop output missing %q:\n%s", want, out.String())
		}
	}
	t.Logf("stop output:\n%s", out.String())
}

func TestStopResultNotRunning(t *testing.T) {
	var out bytes.Buffer
	if err := writeStopResult(&out, daemonctl.State{}, daemonctl.ErrNotRunning); err != nil {
		t.Fatalf("writeStopResult: %v", err)
	}
	if !strings.Contains(out.String(), "Nothing to stop") || !strings.Contains(out.String(), "sentia start") {
		t.Fatalf("not-running output = %q", out.String())
	}
}

func TestRestartResultIsFriendly(t *testing.T) {
	var out bytes.Buffer
	if err := writeRestartResult(&out, testState(), nil); err != nil {
		t.Fatalf("writeRestartResult: %v", err)
	}
	for _, want := range []string{"Sentia restarted successfully.", "http://localhost:8321", "Next steps"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("restart output missing %q:\n%s", want, out.String())
		}
	}
	t.Logf("restart output:\n%s", out.String())
}

func TestStatusResultNotRunning(t *testing.T) {
	var out bytes.Buffer
	if err := writeStatusResult(&out, daemonctl.State{}, daemonctl.ErrStalePID); err != nil {
		t.Fatalf("writeStatusResult: %v", err)
	}
	if !strings.Contains(out.String(), "Sentia is not running.") {
		t.Fatalf("status output = %q", out.String())
	}
}

func TestWebURL(t *testing.T) {
	cases := map[string]string{
		":8321":            "http://localhost:8321",
		"0.0.0.0:8321":     "http://localhost:8321",
		"127.0.0.1:9000":   "http://127.0.0.1:9000",
		"http://host:9000": "http://host:9000",
	}
	for addr, want := range cases {
		if got := webURL(addr); got != want {
			t.Fatalf("webURL(%q) = %q, want %q", addr, got, want)
		}
	}
}

func TestFormatHyperlink(t *testing.T) {
	const url = "http://localhost:8321"
	if got := formatHyperlink(url, url, false); got != url {
		t.Fatalf("disabled hyperlink = %q, want plain URL", got)
	}
	want := "\x1b]8;;" + url + "\x07" + url + "\x1b]8;;\x07"
	if got := formatHyperlink(url, url, true); got != want {
		t.Fatalf("enabled hyperlink = %q, want %q", got, want)
	}
}

func neutralHyperlinkEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"FORCE_HYPERLINK", "NO_COLOR", "CI", "TEAMCITY_VERSION", "TMUX", "TERM",
		"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "VTE_VERSION", "WT_SESSION",
		"DOMTERM", "TERMINAL_EMULATOR", "COLORTERM",
	} {
		t.Setenv(key, "")
	}
}

func TestTerminalSupportsHyperlinks(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"forced on", map[string]string{"FORCE_HYPERLINK": "1"}, true},
		{"forced off", map[string]string{"FORCE_HYPERLINK": "0", "TERM_PROGRAM": "ghostty"}, false},
		{"iTerm2 3.1", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "iTerm.app", "TERM_PROGRAM_VERSION": "3.1.0"}, true},
		{"iTerm2 3.0", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "iTerm.app", "TERM_PROGRAM_VERSION": "3.0.0"}, false},
		{"vscode 1.72", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "vscode", "TERM_PROGRAM_VERSION": "1.72.0"}, true},
		{"vscode 1.71", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "vscode", "TERM_PROGRAM_VERSION": "1.71.0"}, false},
		{"WezTerm", map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "WezTerm", "TERM_PROGRAM_VERSION": "20200620-160318-e00b076c"}, true},
		{"ghostty", map[string]string{"TERM": "xterm-ghostty", "TERM_PROGRAM": "ghostty"}, true},
		{"alacritty", map[string]string{"TERM": "alacritty"}, true},
		{"kitty", map[string]string{"TERM": "xterm-kitty"}, true},
		{"Windows Terminal", map[string]string{"TERM": "xterm-256color", "WT_SESSION": "abc"}, true},
		{"VTE 5202", map[string]string{"TERM": "xterm-256color", "VTE_VERSION": "5202"}, true},
		{"VTE 0.52.2", map[string]string{"TERM": "xterm-256color", "VTE_VERSION": "0.52.2"}, true},
		{"VTE 5000 crashes", map[string]string{"TERM": "xterm-256color", "VTE_VERSION": "5000"}, false},
		{"dumb terminal", map[string]string{"TERM": "dumb"}, false},
		{"no TERM", map[string]string{}, false},
		{"CI", map[string]string{"TERM": "alacritty", "CI": "true"}, false},
		{"NO_COLOR", map[string]string{"TERM": "alacritty", "NO_COLOR": "1"}, false},
		{"tmux needs config", map[string]string{"TERM": "screen-256color", "TMUX": "/tmp/tmux"}, false},
		{"unknown terminal", map[string]string{"TERM": "xterm-256color"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			neutralHyperlinkEnv(t)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			if got := terminalSupportsHyperlinks(); got != tc.want {
				t.Fatalf("terminalSupportsHyperlinks() = %v, want %v (env %v)", got, tc.want, tc.env)
			}
		})
	}
}

func TestStartResultEmitsOSC8WhenForced(t *testing.T) {
	neutralHyperlinkEnv(t)
	t.Setenv("FORCE_HYPERLINK", "1")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	if err := writeStartResult(w, testState(), nil); err != nil {
		t.Fatalf("writeStartResult: %v", err)
	}
	_ = w.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	_ = r.Close()
	if !strings.Contains(string(raw), "\x1b]8;;http://localhost:8321\x07http://localhost:8321\x1b]8;;\x07") {
		t.Fatalf("forced output missing OSC 8 link: %q", raw)
	}
}

func TestStartResultFallsBackToPlainURL(t *testing.T) {
	neutralHyperlinkEnv(t)
	t.Setenv("FORCE_HYPERLINK", "0")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	if err := writeStartResult(w, testState(), nil); err != nil {
		t.Fatalf("writeStartResult: %v", err)
	}
	_ = w.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	_ = r.Close()
	if strings.Contains(string(raw), "\x1b]8;;") {
		t.Fatalf("fallback output contains OSC 8 escape: %q", raw)
	}
	if !strings.Contains(string(raw), "http://localhost:8321") {
		t.Fatalf("fallback output missing plain URL: %q", raw)
	}
}
