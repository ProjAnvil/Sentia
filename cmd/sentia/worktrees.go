// worktrees.go implements the sentia worktrees subcommand (2026-11-22): a disk-side
// inspector for the agent worktree directory — classify every <root>/agent/worktrees/*
// entry against its pipeline row (live / idle / orphan / foreign), print the report,
// and optionally remove the idle+orphan ones with --prune. Dry-run by default; it is
// the manual counterpart of the runner's hourly sweep and works without a running
// agent process.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"sentia/internal/agent"
	"sentia/internal/logx"
	"sentia/internal/secrets"
	"sentia/internal/server"
	"sentia/internal/store"
)

func worktreesCmd() {
	fs := flag.NewFlagSet("worktrees", flag.ExitOnError)
	dataDir := fs.String("data", envOr("SENTIA_DATA", server.DefaultDataDir()), "数据目录")
	days := fs.Int("days", -1, "闲置判定天数；-1 = 读设置 agent.worktree_retention_days（缺省 14）；0 = 永不判闲置")
	prune := fs.Bool("prune", false, "删除 idle 与 orphan 工作区（默认只报告不动盘）")
	_ = fs.Parse(os.Args[2:])

	logx.Setup(*dataDir)
	if _, err := server.MaybeAdoptLegacyDataDir(*dataDir); err != nil {
		logx.ComponentFatal(logx.ComponentCLI,"legacy data directory adoption failed: ", err)
	}
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		logx.ComponentFatal(logx.ComponentCLI,err)
	}
	vault, err := secrets.New(*dataDir)
	if err != nil {
		logx.ComponentFatal(logx.ComponentCLI,"secret key init failed: ", err)
	}
	st, err := openStoreWithEmbedder(*dataDir, func(st *store.Store) error {
		st.SetVault(vault)
		return st.Seed()
	})
	if err != nil {
		logx.ComponentFatal(logx.ComponentCLI,err)
	}
	defer st.Close()

	retention := *days
	if retention < 0 {
		retention = 14
		if v := st.GetSetting("agent.worktree_retention_days"); v != "" {
			if d, perr := strconv.Atoi(v); perr == nil && d >= 0 {
				retention = d
			}
		}
	}

	root := filepath.Join(server.StorageRootFor(st, *dataDir), "agent", "worktrees")
	rows := agent.ScanWorktrees(st, root, retention)
	fmt.Println(agent.HumanSummarize(rows))

	if !*prune {
		fmt.Println("(dry-run; pass --prune to remove idle/orphan worktrees)")
		return
	}
	removed, errs := agent.PruneScannedWorktrees(rows)
	fmt.Printf("pruned %d worktree(s)\n", removed)
	for _, e := range errs {
		fmt.Println("error:", e)
	}
	if len(errs) > 0 {
		os.Exit(1)
	}
}
