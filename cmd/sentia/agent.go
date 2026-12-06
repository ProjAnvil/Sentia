// agent.go implements the sentia agent subcommand (SPEC-AE T10): runs the execution-layer
// Runner as a standalone process, polling and claiming queued pipelines and driving
// dispatching->coding->testing->reporting end to end. The serve process embeds no runner — the agent
// and Web service processes are isolated, so restarting one never affects the other.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sentia/internal/agent"
	"sentia/internal/execgov"
	"sentia/internal/logx"
	"sentia/internal/secrets"
	"sentia/internal/server"
	"sentia/internal/store"
)

func agentCmd(dataDir, interval string, once bool) {
	pollInterval, err := time.ParseDuration(interval)
	if err != nil {
		logx.ComponentFatalf(logx.ComponentAgent, "invalid --interval %q: %v", interval, err)
	}
	if pollInterval <= 0 {
		logx.ComponentFatalf(logx.ComponentAgent, "invalid --interval %q: must be a positive duration", interval)
	}

	// Logging first (before any store open) so every later line lands in
	// <dataDir>/logs (platform hardening T2).
	logx.Setup(dataDir)

	// One-shot adoption of a legacy ./data instance (final review I1): the same
	// pre-store slot as serve(), with identical safety. Without it, a legacy
	// machine that runs `sentia agent` first would create the default root's
	// sentia.db and .secret_key itself — permanently defeating adoption
	// condition 2 (an existing target DB means "not empty") and leaving a later
	// serve boot EMPTY, the exact bug this branch fixes. A failure is fatal,
	// same as serve: never continue into a fresh default-root instance while
	// the user's data sits in ./data.
	if _, err := server.MaybeAdoptLegacyDataDir(dataDir); err != nil {
		logx.ComponentFatal(logx.ComponentAgent, "legacy data directory adoption failed: ", err)
	}

	// Wiring order mirrors serve(): MkdirAll -> secrets -> openStoreWithEmbedder
	// (store.Open -> SetVault -> Seed -> settings-driven embedder + index maintenance).
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		logx.ComponentFatal(logx.ComponentAgent, err)
	}
	vault, err := secrets.New(dataDir)
	if err != nil {
		logx.ComponentFatal(logx.ComponentAgent, "secret key init failed: ", err)
	}
	st, err := openStoreWithEmbedder(dataDir, func(st *store.Store) error {
		st.SetVault(vault)
		return st.Seed()
	})
	if err != nil {
		logx.ComponentFatal(logx.ComponentAgent, err)
	}
	defer st.Close()

	// Executor: register a claude instance reading store settings (agent.cli_path /
	// agent.model / agent.max_budget_usd configurable in the settings page); FindExecutor retrieves
	// it. Availability is a runtime state: startup logs one probe line and never exits on a missing
	// CLI — in resident mode a claimed pipeline takes T7's unavailable->failed path, and recovery needs no restart once the CLI appears.
	agent.RegisterExecutor(agent.NewClaudeExecutor(st.GetSetting))
	ex, err := agent.FindExecutor("claude")
	if err != nil {
		logx.ComponentFatal(logx.ComponentAgent, "executor assembly failed: ", err)
	}
	if ok, reason := ex.Available(); ok {
		logx.Component(logx.ComponentAgent).Info(fmt.Sprintf("executor probe: %s available", ex.Name()))
	} else {
		logx.Component(logx.ComponentAgent).Warn(fmt.Sprintf("executor probe: %s unavailable: %s", ex.Name(), reason))
		if once {
			logx.Component(logx.ComponentAgent).Warn("warning: no executor available in --once mode; no pipeline claimed, exiting (code 0)")
			return
		}
	}

	r := agent.NewRunner(st, ex, vault, dataDir)
	r.Interval = pollInterval
	r.Policies = execgov.NewSettingsProvider(st)
	r.EventSink = &store.ExecGovEventSink{St: st}

	if once {
		if r.RunOnce(context.Background()) {
			logx.Component(logx.ComponentAgent).Info("[runner] single round complete")
		} else {
			logx.Component(logx.ComponentAgent).Info("[runner] no pipeline to run")
		}
		return
	}

	// SIGINT/SIGTERM graceful exit: cancel ctx and Loop returns at the current interval point; the
	// in-flight pipeline finalizes per T7 interruption semantics (stored paused/cancelled not overwritten; the rest land failed).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logx.Component(logx.ComponentAgent).Info(fmt.Sprintf("sentia agent started (data=%s, interval=%s); Ctrl+C to exit", dataDir, pollInterval))
	r.Loop(ctx)
	logx.Component(logx.ComponentAgent).Info("sentia agent exited")
}
