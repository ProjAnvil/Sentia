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
		log.Fatalf("非法 --interval %q: %v", *interval, err)
	}
	if pollInterval <= 0 {
		log.Fatalf("非法 --interval %q: 必须为正时长", *interval)
	}

	// Wiring order mirrors serve(): MkdirAll -> secrets -> store.Open -> SetVault -> Seed.
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	vault, err := secrets.New(*dataDir)
	if err != nil {
		log.Fatal("密钥初始化失败: ", err)
	}
	st, err := store.Open(filepath.Join(*dataDir, "sentia.db"), embed.NewLocal(store.EmbedDim))
	if err != nil {
		log.Fatal("数据库打开失败: ", err)
	}
	defer st.Close()
	st.SetVault(vault)
	if err := st.Seed(); err != nil {
		log.Fatal("种子数据失败: ", err)
	}

	// Executor: register a claude instance reading store settings (agent.cli_path /
	// agent.model / agent.max_budget_usd configurable in the settings page); FindExecutor retrieves
	// it. Availability is a runtime state: startup logs one probe line and never exits on a missing
	// CLI — in resident mode a claimed pipeline takes T7's unavailable->failed path, and recovery needs no restart once the CLI appears.
	agent.RegisterExecutor(agent.NewClaudeExecutor(st.GetSetting))
	ex, err := agent.FindExecutor("claude")
	if err != nil {
		log.Fatal("执行器装配失败: ", err)
	}
	if ok, reason := ex.Available(); ok {
		log.Printf("执行器探测: %s 可用", ex.Name())
	} else {
		log.Printf("执行器探测: %s 不可用: %s", ex.Name(), reason)
		if *once {
			log.Println("warning: --once 模式下执行器不可用，未认领流水线，退出（码 0）")
			return
		}
	}

	r := agent.NewRunner(st, ex, vault, *dataDir)
	r.Interval = pollInterval

	if *once {
		if r.RunOnce(context.Background()) {
			log.Println("[runner] 单轮执行完成")
		} else {
			log.Println("[runner] 无待执行流水线")
		}
		return
	}

	// SIGINT/SIGTERM graceful exit: cancel ctx and Loop returns at the current interval point; the
	// in-flight pipeline finalizes per T7 interruption semantics (stored paused/cancelled not overwritten; the rest land failed).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("sentia agent 启动（data=%s, interval=%s），Ctrl+C 退出", *dataDir, pollInterval)
	r.Loop(ctx)
	log.Println("sentia agent 已退出")
}
