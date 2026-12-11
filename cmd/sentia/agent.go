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

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/woca/engine"

	"sentia/internal/agent"
	"sentia/internal/execgov"
	"sentia/internal/llm"
	"sentia/internal/logx"
	"sentia/internal/perception"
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

	// Executors: woca engine is the default in-process coding engine; the Claude
	// CLI executor stays registered as the settings-selectable fallback. Each
	// pipeline row freezes its executor at dispatch time and the Runner resolves
	// it per pipeline via FindExecutor.
	wocaEx := agent.NewWocaExecutor(func() (language.ChatModel, error) {
		return perception.NewChatModelForFeature(st, llm.FeatureChat)
	}, agent.ExecutorTranscriptDir(dataDir))
	// v0.4.0 requires an explicit provider/model. Label the host-owned
	// instance with the registry's OpenAI-compatible descriptor so prompt
	// labels and thinking detection use the real model name. Never pass Key.
	wocaEx.ModelProfile = func() engine.ModelSpec {
		rec, err := llm.ResolveProviderRecord(st, llm.FeatureChat)
		if err != nil {
			return engine.ModelSpec{}
		}
		return engine.ModelSpec{Provider: "openai", Name: rec.Model}
	}
	// Expose defect registration as a host tool inside the coding engine. The
	// sink writes on behalf of the dispatch; the chat-layer HITL write flow
	// does not apply to an unattended pipeline.
	wocaEx.DefectSink = agent.NewDefectSink(st)
	agent.RegisterExecutor(wocaEx)
	agent.RegisterExecutor(agent.NewClaudeExecutor(st.GetSetting))

	// Availability is runtime state: startup logs one probe line per executor
	// and never exits on a missing CLI. In --once mode exit (code 0) only when
	// NO executor is available at all; woca needs no external CLI, so a missing
	// Claude CLI no longer blocks a one-shot run.
	anyAvailable := false
	for _, candidate := range agent.Executors() {
		if ok, reason := candidate.Available(); ok {
			logx.Component(logx.ComponentAgent).Info(fmt.Sprintf("executor probe: %s available", candidate.Name()))
			anyAvailable = true
		} else {
			logx.Component(logx.ComponentAgent).Warn(fmt.Sprintf("executor probe: %s unavailable: %s", candidate.Name(), reason))
		}
	}
	if once && !anyAvailable {
		logx.Component(logx.ComponentAgent).Warn("warning: no executor available in --once mode; no pipeline claimed, exiting (code 0)")
		return
	}

	// Startup fallback: only legacy pipeline rows with an empty Executor column
	// use it. Honor the configured system default, degrading to the shipped
	// default if that name is not registered.
	defaultName := st.AgentExecutorSystem()
	ex, err := agent.FindExecutor(defaultName)
	if err != nil {
		logx.Component(logx.ComponentAgent).Warn(fmt.Sprintf("configured default executor %q unavailable, falling back to %s: %v", defaultName, store.DefaultAgentExecutor, err))
		ex, err = agent.FindExecutor(store.DefaultAgentExecutor)
	}
	if err != nil {
		logx.ComponentFatal(logx.ComponentAgent, "executor assembly failed: ", err)
	}

	r := agent.NewRunner(st, ex, vault, dataDir)
	r.ResolveExecutor = agent.FindExecutor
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
