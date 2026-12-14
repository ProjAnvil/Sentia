// cli.go: Cobra command tree for the sentia binary. Foreground commands keep
// their existing behavior. start/stop/restart/status manage a detached serve
// process through internal/daemonctl.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"sentia/internal/daemonctl"
	"sentia/internal/server"
)

func newRootCmd() *cobra.Command {
	dataDir := envOr("SENTIA_HOME", envOr("SENTIA_DATA", server.DefaultDataDir()))
	root := &cobra.Command{
		Use:   "sentia",
		Short: "Sentia development material platform",
		Long: banner() + "\nSentia development material platform. Use a command below to run or manage the server.\n\n" +
			"Web UI links are clickable in terminals that support OSC 8. Set FORCE_HYPERLINK=1 or 0 to override detection.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate(fmt.Sprintf("sentia %s (%s/%s, %s)\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version()))
	root.Flags().BoolP("version", "v", false, "version for sentia")
	root.PersistentFlags().StringVar(&dataDir, "data", dataDir, "data directory (overrides SENTIA_HOME and SENTIA_DATA)")

	serveAddr := envOr("SENTIA_ADDR", ":8321")
	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the web server in the foreground",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			release, err := holdBankHome(dataDir)
			if err != nil {
				return err
			}
			defer release()
			serve(serveAddr, dataDir)
			return nil
		},
	}
	serveCmd.Flags().StringVar(&serveAddr, "addr", serveAddr, "listen address")
	root.AddCommand(serveCmd)

	demoLang := "en"
	var resetDemo, serveDemo bool
	var demoAddr string
	demoCmdCobra := &cobra.Command{
		Use:   "demo",
		Short: "Seed demo data; optionally reset the temporary banking home and run Web + Agent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if resetDemo && cmd.Flags().Changed("data") {
				return errors.New("demo --reset only targets the temporary banking home; omit --data")
			}
			if resetDemo || serveDemo {
				return runBankDemo(cmd.Context(), dataDir, demoLang, demoAddr, resetDemo, serveDemo)
			}
			demoCmd(dataDir, demoLang)
			return nil
		},
	}
	demoCmdCobra.Flags().StringVar(&demoLang, "lang", demoLang, "demo seed language: en or zhcn")
	demoCmdCobra.Flags().BoolVar(&resetDemo, "reset", false, "recreate only the marked banking demo under the OS temporary directory")
	demoCmdCobra.Flags().BoolVar(&serveDemo, "serve", false, "start the web server and agent runner after seeding")
	demoCmdCobra.Flags().StringVar(&demoAddr, "addr", "127.0.0.1:8321", "demo listen address")
	root.AddCommand(demoCmdCobra)

	agentInterval := "5s"
	agentOnce := false
	agentCmdCobra := &cobra.Command{
		Use:   "agent",
		Short: "Run the agent task runner",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			release, err := holdBankHome(dataDir)
			if err != nil {
				return err
			}
			defer release()
			agentCmd(dataDir, agentInterval, agentOnce)
			return nil
		},
	}
	agentCmdCobra.Flags().StringVar(&agentInterval, "interval", agentInterval, "poll interval when idle")
	agentCmdCobra.Flags().BoolVar(&agentOnce, "once", false, "claim one round and exit")
	root.AddCommand(agentCmdCobra)

	execGovRun := &cobra.Command{
		Use:                "run -- <command> [args...]",
		Short:              "Run an external tool under execution governance",
		DisableFlagParsing: true,
		Args:               cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return execGovRunCmd(dataDir, args)
		},
	}
	execGovCmd := &cobra.Command{
		Use:   "execgov",
		Short: "Execute governed commands",
	}
	execGovCmd.AddCommand(execGovRun)
	root.AddCommand(execGovCmd)

	worktreeDays := -1
	worktreePrune := false
	worktreesCmdCobra := &cobra.Command{
		Use:   "worktrees",
		Short: "Inspect agent worktrees",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			worktreesCmd(dataDir, worktreeDays, worktreePrune)
		},
	}
	worktreesCmdCobra.Flags().IntVar(&worktreeDays, "days", worktreeDays, "idle threshold in days; -1 uses settings")
	worktreesCmdCobra.Flags().BoolVar(&worktreePrune, "prune", false, "remove idle and orphan worktrees")
	root.AddCommand(worktreesCmdCobra)

	startAddr := envOr("SENTIA_ADDR", ":8321")
	startCmd := &cobra.Command{
		Use:   "start",
		Short: "Start the web server in the background",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemonStart(cmd.Context(), cmd, startAddr, dataDir)
		},
	}
	startCmd.Flags().StringVar(&startAddr, "addr", startAddr, "listen address")
	root.AddCommand(startCmd)

	restartAddr := envOr("SENTIA_ADDR", ":8321")
	restartCmd := &cobra.Command{
		Use:   "restart",
		Short: "Restart the background web server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemonRestart(cmd.Context(), cmd, restartAddr, dataDir)
		},
	}
	restartCmd.Flags().StringVar(&restartAddr, "addr", restartAddr, "listen address")
	root.AddCommand(restartCmd)

	root.AddCommand(&cobra.Command{
		Use:   "stop",
		Short: "Stop the background web server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemonStop(cmd.Context(), cmd)
		},
	})
	root.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show background web server status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemonStatus(cmd)
		},
	})
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the binary version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "sentia %s (%s/%s, %s)\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version())
		},
	})
	return root
}

// bannerArt is pure ASCII. Unicode box characters break on Windows consoles
// and in redirected daemon logs, so keep every glyph in the 7-bit range.
const bannerArt = `  ____  _____ _   _ _____ ___    _
 / ___|| ____| \ | |_   _|_ _|  / \
 \___ \|  _| |  \| | | |  | |  / _ \
  ___) | |___| |\  | | |  | | / ___ \
 |____/|_____|_| \_| |_| |___/_/   \_\`

func banner() string {
	return fmt.Sprintf("%s\n  Sentia %s  |  %s  |  %s/%s  |  %s\n",
		bannerArt, version, "development material platform", runtime.GOOS, runtime.GOARCH, runtime.Version())
}

func daemonManager() *daemonctl.Manager {
	return daemonctl.New(envOr("SENTIA_HOME", server.DefaultDataDir()))
}

func runDaemonStart(ctx context.Context, cmd *cobra.Command, addr, dataDir string) error {
	st, err := daemonManager().Start(ctx, daemonctl.Config{Addr: addr, DataDir: dataDir})
	return writeStartResult(cmd.OutOrStdout(), st, err)
}

func runDaemonRestart(ctx context.Context, cmd *cobra.Command, addr, dataDir string) error {
	if current, err := daemonManager().Status(); err == nil {
		if !cmd.Flags().Changed("addr") {
			addr = current.Addr
		}
		if !cmd.Root().PersistentFlags().Changed("data") {
			dataDir = current.DataDir
		}
	}
	st, err := daemonManager().Restart(ctx, daemonctl.Config{Addr: addr, DataDir: dataDir})
	return writeRestartResult(cmd.OutOrStdout(), st, err)
}

func runDaemonStop(ctx context.Context, cmd *cobra.Command) error {
	st, err := daemonManager().Stop(ctx)
	return writeStopResult(cmd.OutOrStdout(), st, err)
}

func runDaemonStatus(cmd *cobra.Command) error {
	st, err := daemonManager().Status()
	return writeStatusResult(cmd.OutOrStdout(), st, err)
}

// The lifecycle writers below are pure rendering functions: they take state and
// error, then write a friendly report. Keeping them free of process hooks makes
// the CLI wording testable without starting a real daemon.
func lifecycleLine(w io.Writer, label string, value any) {
	fmt.Fprintf(w, "  %-9s %v\n", label, value)
}

func printServerDetails(w io.Writer, st daemonctl.State, withData, linkEnabled bool) {
	url := webURL(st.Addr)
	lifecycleLine(w, "Web UI", formatHyperlink(url, url, linkEnabled))
	lifecycleLine(w, "Open", clickHint())
	lifecycleLine(w, "PID", st.PID)
	lifecycleLine(w, "Address", st.Addr)
	if withData {
		lifecycleLine(w, "Data", st.DataDir)
	}
	lifecycleLine(w, "Log", st.Path)
	if !st.StartedAt.IsZero() {
		lifecycleLine(w, "Started", st.StartedAt.Local().Format("2006-01-02 15:04:05"))
	}
}

func printHints(w io.Writer, hints [][2]string) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  Next steps:")
	for _, h := range hints {
		fmt.Fprintf(w, "    %-16s %s\n", h[0], h[1])
	}
}

var runningHints = [][2]string{
	{"sentia status", "Check the server"},
	{"sentia restart", "Restart with new settings"},
	{"sentia stop", "Stop the server"},
}

func writeStartResult(w io.Writer, st daemonctl.State, err error) error {
	already := errors.Is(err, daemonctl.ErrAlreadyRunning)
	if err != nil && !already {
		return err
	}
	printBanner(w)
	if already {
		fmt.Fprintln(w, "Sentia is already running. No changes made.")
	} else {
		fmt.Fprintln(w, "Sentia is up and running.")
	}
	fmt.Fprintln(w)
	printServerDetails(w, st, !already, hyperlinksEnabled(w))
	printHints(w, runningHints)
	return nil
}

func writeRestartResult(w io.Writer, st daemonctl.State, err error) error {
	if err != nil {
		return err
	}
	printBanner(w)
	fmt.Fprintln(w, "Sentia restarted successfully.")
	fmt.Fprintln(w)
	printServerDetails(w, st, true, hyperlinksEnabled(w))
	printHints(w, runningHints)
	return nil
}

func writeStopResult(w io.Writer, st daemonctl.State, err error) error {
	idle := errors.Is(err, daemonctl.ErrNotRunning) || errors.Is(err, daemonctl.ErrStalePID)
	if err != nil && !idle {
		return err
	}
	printBanner(w)
	if idle {
		fmt.Fprintln(w, "Sentia is not running. Nothing to stop.")
		printHints(w, [][2]string{{"sentia start", "Start the server"}})
		return nil
	}
	fmt.Fprintln(w, "Sentia stopped cleanly.")
	fmt.Fprintln(w)
	lifecycleLine(w, "PID", st.PID)
	lifecycleLine(w, "Address", st.Addr)
	printHints(w, [][2]string{{"sentia start", "Start the server again"}})
	return nil
}

func writeStatusResult(w io.Writer, st daemonctl.State, err error) error {
	idle := errors.Is(err, daemonctl.ErrNotRunning) || errors.Is(err, daemonctl.ErrStalePID)
	if err != nil && !idle {
		return err
	}
	printBanner(w)
	if idle {
		fmt.Fprintln(w, "Sentia is not running.")
		printHints(w, [][2]string{{"sentia start", "Start the server"}})
		return nil
	}
	fmt.Fprintln(w, "Sentia is running.")
	fmt.Fprintln(w)
	printServerDetails(w, st, true, hyperlinksEnabled(w))
	if !st.StartedAt.IsZero() {
		lifecycleLine(w, "Uptime", time.Since(st.StartedAt).Truncate(time.Second))
	}
	printHints(w, runningHints)
	return nil
}

func printBanner(w io.Writer) {
	fmt.Fprintln(w, banner())
}

// OSC 8 wraps visible text in a terminal hyperlink. BEL (0x07) terminates the
// sequence and is accepted by more terminals than ST (ESC backslash). The URL
// stays as the visible text, so an unsupported terminal still shows a URL that
// can be copied or opened with the terminal's own URL detection.
func formatHyperlink(url, text string, enabled bool) string {
	if !enabled {
		return text
	}
	return "\x1b]8;;" + url + "\x07" + text + "\x1b]8;;\x07"
}

func clickHint() string {
	if runtime.GOOS == "darwin" {
		return "Cmd+Click the Web UI URL above to open it"
	}
	return "Ctrl+Click the Web UI URL above to open it"
}

// hyperlinksEnabled reports whether w is a terminal that renders OSC 8 links.
// Unsupported or redirected output keeps plain text instead of raw escape bytes.
func hyperlinksEnabled(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	if v, forced := forcedHyperlinks(); forced {
		return v
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	return terminalSupportsHyperlinks()
}

// forcedHyperlinks implements the FORCE_HYPERLINK override used by
// supports-hyperlinks and termlink: 0/false/never/disabled/no turns links off,
// any other non-empty value turns them on.
func forcedHyperlinks() (bool, bool) {
	v := os.Getenv("FORCE_HYPERLINK")
	if v == "" {
		return false, false
	}
	switch strings.ToLower(v) {
	case "0", "false", "never", "disabled", "no":
		return false, true
	}
	return true, true
}

// terminalSupportsHyperlinks mirrors the conservative allowlist from
// supports-hyperlinks / termlink. tmux and CI output are excluded: tmux needs
// `set -ga terminal-features "*:hyperlinks"` and CI log viewers show raw escapes.
func terminalSupportsHyperlinks() bool {
	if v, forced := forcedHyperlinks(); forced {
		return v
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("CI") != "" || os.Getenv("TEAMCITY_VERSION") != "" {
		return false
	}
	if os.Getenv("TMUX") != "" {
		return false
	}
	term := os.Getenv("TERM")
	if term == "" || term == "dumb" {
		return false
	}
	if os.Getenv("WT_SESSION") != "" || os.Getenv("DOMTERM") != "" {
		return true
	}
	if os.Getenv("TERMINAL_EMULATOR") == "JetBrains-JediTerm" {
		return true
	}
	if v := os.Getenv("VTE_VERSION"); v != "" {
		if n, ok := vteVersionValue(v); ok {
			return n > 5000 // 0.50.0 crashes on OSC 8
		}
	}
	if p := os.Getenv("TERM_PROGRAM"); p != "" {
		major, minor, _ := semver(os.Getenv("TERM_PROGRAM_VERSION"))
		switch p {
		case "ghostty":
			return true
		case "WezTerm":
			return major >= 20200620
		case "iTerm.app":
			if major == 3 {
				return minor >= 1
			}
			return major > 3
		case "vscode":
			return major > 1 || (major == 1 && minor >= 72)
		}
	}
	switch term {
	case "alacritty", "alacritty-direct", "xterm-kitty", "xterm-ghostty", "foot", "xterm-wezterm":
		return true
	}
	return os.Getenv("COLORTERM") == "xfce4-terminal"
}

// semver reads the leading numeric part of each dot-separated segment. Terminal
// version strings carry suffixes (20200620-160318-e00b076c, 3.1.0beta1).
func semver(s string) (int, int, int) {
	parts := strings.Split(s, ".")
	value := func(i int) int {
		if i >= len(parts) {
			return 0
		}
		return leadingInt(parts[i])
	}
	return value(0), value(1), value(2)
}

func leadingInt(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// vteVersionValue normalizes VTE_VERSION to one scale. Numeric form "5202"
// means 0.52.2; dotted form "0.52.2" maps to the same 5202.
func vteVersionValue(s string) (int, bool) {
	if !strings.Contains(s, ".") {
		n := leadingInt(s)
		return n, n > 0
	}
	major, minor, patch := semver(s)
	if major == 0 && minor == 0 && patch == 0 {
		return 0, false
	}
	return major*10000 + minor*100 + patch, true
}

// webURL turns a listen address into a URL a person can paste into a browser.
func webURL(addr string) string {
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func printCLIError(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	if strings.Contains(err.Error(), "already serves HTTP") {
		fmt.Fprintln(os.Stderr, "Hint: pick a free port with --addr, or run `sentia status` to inspect the running server.")
	}
	if strings.Contains(err.Error(), "did not become ready") {
		fmt.Fprintf(os.Stderr, "Hint: check %s for startup errors.\n", daemonManager().LogPath())
	}
}
