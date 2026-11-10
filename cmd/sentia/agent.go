// agent.go 实现 sentia agent 子命令（SPEC-AE T10）：独立进程运行执行层
// Runner，轮询认领 queued 流水线并驱动 dispatching→coding→testing→
// reporting 全程。serve 进程不内嵌 runner——agent 与 Web 服务进程隔离，
// 一方重启不影响另一方。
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

	// 装配顺序对照 serve()：MkdirAll → secrets → store.Open → SetVault → Seed。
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

	// 执行器：注册读 store 设置的 claude 实例（设置页可配 agent.cli_path /
	// agent.model / agent.max_budget_usd），FindExecutor 取回。可用性是运行期
	// 状态：启动只打一行探测日志，不因 CLI 缺席退出——常驻模式下认领到的
	// 流水线会走 T7 的不可用转 failed 路径，CLI 就位后无需重启即可恢复。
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

	// SIGINT/SIGTERM 优雅退出：取消 ctx 后 Loop 在当前间隔点返回；在途
	// 流水线按 T7 中断语义收尾（库内 paused/cancelled 不覆盖，其余落 failed）。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("sentia agent 启动（data=%s, interval=%s），Ctrl+C 退出", *dataDir, pollInterval)
	r.Loop(ctx)
	log.Println("sentia agent 已退出")
}
