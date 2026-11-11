// agent.go implements the sentia agent subcommand (SPEC-AE T10): runs the execution-layer
// Runner as a standalone process, polling and claiming queued pipelines and driving
// dispatching->coding->testing->reporting end to end. The serve process embeds no runner — the agent
// and Web service processes are isolated, so restarting one never affects the other.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"sentia/internal/agent"
	"sentia/internal/embed"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

func agentCmd() {
	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	dataDir := fs.String("data", envOr("SENTIA_DATA", "./data"), "数据目录")
	interval := fs.String("interval", "5s", "无任务时的轮询间隔（如 5s、1m）")
	once := fs.Bool("once", false, "跑一轮认领即退（测试/冒烟用）")
	_ = fs.Parse(os.Args[2:])

	pollInterval, err := time.ParseDuration(*interval)
	if err != nil {
		log.Fatalf("invalid --interval %q: %v", *interval, err)
	}
	if pollInterval <= 0 {
		log.Fatalf("invalid --interval %q: must be a positive duration", *interval)
	}

	// Wiring order mirrors serve(): MkdirAll -> secrets -> store.Open -> SetVault -> Seed.
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	vault, err := secrets.New(*dataDir)
	if err != nil {
		log.Fatal("secret key init failed: ", err)
	}
	st, err := store.Open(filepath.Join(*dataDir, "sentia.db"), embed.NewLocal(store.EmbedDim))
	if err != nil {
		log.Fatal("open database failed: ", err)
	}
	defer st.Close()
	st.SetVault(vault)
	if err := st.Seed(); err != nil {
		log.Fatal("seed data failed: ", err)
	}

	// Executor: register a claude instance reading store settings (agent.cli_path /
	// agent.model / agent.max_budget_usd configurable in the settings page); FindExecutor retrieves
	// it. Availability is a runtime state: startup logs one probe line and never exits on a missing
	// CLI — in resident mode a claimed pipeline takes T7's unavailable->failed path, and recovery needs no restart once the CLI appears.
	agent.RegisterExecutor(agent.NewClaudeExecutor(st.GetSetting))
	ex, err := agent.FindExecutor("claude")
	if err != nil {
		log.Fatal("executor assembly failed: ", err)
	}
	if ok, reason := ex.Available(); ok {
		log.Printf("executor probe: %s available", ex.Name())
	} else {
		log.Printf("executor probe: %s unavailable: %s", ex.Name(), reason)
		if *once {
			log.Println("warning: no executor available in --once mode; no pipeline claimed, exiting (code 0)")
			return
		}
	}

	r := agent.NewRunner(st, ex, vault, *dataDir)
	r.Interval = pollInterval

	if *once {
		if r.RunOnce(context.Background()) {
			log.Println("[runner] single round complete")
		} else {
			log.Println("[runner] no pipeline to run")
		}
		return
	}

	// SIGINT/SIGTERM graceful exit: cancel ctx and Loop returns at the current interval point; the
	// in-flight pipeline finalizes per T7 interruption semantics (stored paused/cancelled not overwritten; the rest land failed).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("sentia agent started (data=%s, interval=%s); Ctrl+C to exit", *dataDir, pollInterval)
	r.Loop(ctx)
	log.Println("sentia agent exited")
}
