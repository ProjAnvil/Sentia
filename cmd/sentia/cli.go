// cli.go: Cobra command tree for the sentia binary. Foreground commands keep
// their existing behavior. start/stop/restart/status manage a detached serve
// process through internal/daemonctl.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"sentia/internal/daemonctl"
	"sentia/internal/server"
)

func newRootCmd() *cobra.Command {
	dataDir := envOr("SENTIA_DATA", server.DefaultDataDir())
	root := &cobra.Command{
		Use:           "sentia",
		Short:         "Sentia development material platform",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate(fmt.Sprintf("sentia %s (%s/%s, go %s)\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version()))
	root.Flags().BoolP("version", "v", false, "version for sentia")
	root.PersistentFlags().StringVar(&dataDir, "data", dataDir, "data directory")

	serveAddr := envOr("SENTIA_ADDR", ":8321")
	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the web server in the foreground",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			serve(serveAddr, dataDir)
		},
	}
	serveCmd.Flags().StringVar(&serveAddr, "addr", serveAddr, "listen address")
	root.AddCommand(serveCmd)

	demoLang := "en"
	demoCmdCobra := &cobra.Command{
		Use:   "demo",
		Short: "Seed demo data and run the server in the foreground",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			demoCmd(dataDir, demoLang)
		},
	}
	demoCmdCobra.Flags().StringVar(&demoLang, "lang", demoLang, "demo seed language: en or zhcn")
	root.AddCommand(demoCmdCobra)

	agentInterval := "5s"
	agentOnce := false
	agentCmdCobra := &cobra.Command{
		Use:   "agent",
		Short: "Run the agent task runner",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			agentCmd(dataDir, agentInterval, agentOnce)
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
			fmt.Fprintf(cmd.OutOrStdout(), "sentia %s (%s/%s, go %s)\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version())
		},
	})
	return root
}

func daemonManager() *daemonctl.Manager {
	return daemonctl.New(server.DefaultDataDir())
}

func runDaemonStart(ctx context.Context, cmd *cobra.Command, addr, dataDir string) error {
	st, err := daemonManager().Start(ctx, daemonctl.Config{Addr: addr, DataDir: dataDir})
	if errors.Is(err, daemonctl.ErrAlreadyRunning) {
		fmt.Fprintf(cmd.OutOrStdout(), "already running: pid=%d addr=%s log=%s\n", st.PID, st.Addr, st.Path)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "started: pid=%d addr=%s data=%s log=%s\n", st.PID, st.Addr, st.DataDir, st.Path)
	return nil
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
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "restarted: pid=%d addr=%s data=%s log=%s\n", st.PID, st.Addr, st.DataDir, st.Path)
	return nil
}

func runDaemonStop(ctx context.Context, cmd *cobra.Command) error {
	st, err := daemonManager().Stop(ctx)
	if errors.Is(err, daemonctl.ErrNotRunning) || errors.Is(err, daemonctl.ErrStalePID) {
		fmt.Fprintln(cmd.OutOrStdout(), "not running")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "stopped: pid=%d addr=%s\n", st.PID, st.Addr)
	return nil
}

func runDaemonStatus(cmd *cobra.Command) error {
	st, err := daemonManager().Status()
	if errors.Is(err, daemonctl.ErrNotRunning) || errors.Is(err, daemonctl.ErrStalePID) {
		fmt.Fprintln(cmd.OutOrStdout(), "not running")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "running: pid=%d addr=%s data=%s log=%s\n", st.PID, st.Addr, st.DataDir, st.Path)
	return nil
}

func printCLIError(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
}
