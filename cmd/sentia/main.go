// Command sentia is the single-binary entry point: embedded Web + SQLite + vector plugin, started by one command.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/chatbot"
	"sentia/internal/demo"
	"sentia/internal/graph"
	"sentia/internal/kb"
	"sentia/internal/kbengine"
	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/probe"
	"sentia/internal/secrets"
	"sentia/internal/server"
	"sentia/internal/store"
	"sentia/internal/workflow"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(0)
	}
	switch os.Args[1] {
	case "serve":
		serve()
	case "demo":
		demoCmd()
	case "agent":
		agentCmd()
	case "worktrees":
		worktreesCmd()
	case "version", "-v", "--version":
		// Release builds inject this via -ldflags "-X main.version=v1.2.3";
		// a dev binary self-reports as dev plus the build commit when present.
		fmt.Printf("sentia %s (%s/%s, go %s)\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	default:
		usage()
	}
}

// version is overridden at release time: make release VERSION=v1.2.3 wires it
// through -ldflags "-X main.version=..." (see Makefile release target).
var version = "dev"

func usage() {
	// "%s" verb (not Println): the literal carries %USERPROFILE%, which trips go vet's
	// printf-directive check on the whole Print family when passed as a bare argument.
	fmt.Printf("%s\n", "Sentia — 研发物料感知与交付平台\n\n用法:\n  sentia serve [--addr :8321] [--data <dir>]   启动(前端已内嵌,单二进制)\n  sentia demo  [--data <dir>] [--lang en|zhcn]   预置 Jiade 银行演示数据（默认全英文，--lang zhcn 全中文）\n  sentia agent [--data <dir>] [--interval 5s] [--once]   执行层 runner（认领流水线驱动编码执行）\n  sentia worktrees [--data <dir>] [--days N] [--prune]   巡检/清理 agent 工作区（默认只报告）\n  sentia version   打印版本\n（数据目录默认 ~/.sentia(Linux/macOS 为 $HOME/.sentia,Windows 为 %USERPROFILE%\\.sentia);\n自定义安装位置用 --data <绝对路径> 或环境变量 SENTIA_DATA——与默认位置完全等价)")
}

func demoCmd() {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	dataDir := fs.String("data", envOr("SENTIA_DATA", server.DefaultDataDir()), "数据目录")
	langFlag := fs.String("lang", "en", "种子文案语言 en|zhcn（默认英文，zhcn=全中文）")
	_ = fs.Parse(os.Args[2:])
	lang, err := demo.ParseLang(*langFlag)
	if err != nil {
		logx.ComponentFatal(logx.ComponentCLI,err)
	}
	// Logging first (before any store open) so every later line lands in
	// <dataDir>/logs (platform hardening T2).
	logx.Setup(*dataDir)
	// Final review I1: fail fast when the legacy-adoption trigger holds —
	// demo seeds a fresh instance, and on a legacy machine the seeding itself
	// (MkdirAll -> secrets -> store open) would create the default root's
	// sentia.db and .secret_key BEFORE serve ever runs its adoption,
	// permanently defeating adoption condition 2 and leaving a later serve
	// boot EMPTY. Demo never adopts on its own: seeding over adopted REAL data
	// would taint it, so the only safe move is the diagnostic below.
	if err := demoLegacyGuard(*dataDir); err != nil {
		logx.ComponentFatal(logx.ComponentCLI,err)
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
	// Environment variables -> one-time settings migration (legacy-deploy compatibility; the web settings take precedence afterwards).
	migrateEnvSetting(st, "SENTIA_LLM_BASE", "llm.base")
	migrateEnvSetting(st, "SENTIA_LLM_KEY", "llm.key")
	migrateEnvSetting(st, "SENTIA_LLM_MODEL", "llm.model")
	migrateEnvSetting(st, "SENTIA_CI_WEBHOOK", "ci.webhook")
	if _, err := st.GetUserByEmail("admin@sentia.local"); err != nil {
		if _, err := st.CreateUser("admin@sentia.local", demo.AdminName(lang), envOr("SENTIA_ADMIN_PASSWORD", "sentia-admin"), true, []string{}, model.CredentialStateNormal); err != nil {
			logx.ComponentFatal(logx.ComponentCLI,"create admin failed: ", err)
		}
	}
	// Knot engine (A3 data plane): set the table prefix and create knot_ tables; the demo seed writes Knot models directly.
	if _, err := knotapi.New(st.DB()); err != nil {
		logx.ComponentFatal(logx.ComponentCLI,"knot engine init failed: ", err)
	}
	eng := workflow.New(st, llm.NewDynamic(st))
	// Per-task agent configuration (2026-11-19): each generation slot may override the
	// default provider; an empty task base inherits llm.* (settings UI inherit switch).
	eng.LLMFor = func(task string) llm.Provider { return llm.NewDynamicTask(st, task) }
	if err := demo.Seed(st, eng, vault, *dataDir, lang); err != nil {
		logx.ComponentFatal(logx.ComponentCLI,"demo data generation failed: ", err)
	}
	logx.Component(logx.ComponentCLI).Info("demo data generated. Log in with pm@jiade.demo / dev@jiade.demo etc. (password demo123) to explore.")
}

func serve() {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("SENTIA_ADDR", ":8321"), "监听地址")
	dataDir := fs.String("data", envOr("SENTIA_DATA", server.DefaultDataDir()), "数据目录")
	_ = fs.Parse(os.Args[2:])

	// Logging first (before the legacy adoption and any store open) so every
	// later line lands in <dataDir>/logs (platform hardening T2). The empty
	// logs dir itself is adoption-inert: a legacy ./data never holds one
	// (logx postdates every legacy instance) and adoption skips destinations
	// that already exist.
	logx.Setup(*dataDir)

	// One-shot adoption of a legacy ./data instance into the default data dir
	// (platform hardening spec §1): must run BEFORE anything opens the store,
	// so the moved sentia.db/.secret_key are the ones this boot continues
	// with. A failure is fatal — never boot a silently-empty default-root
	// instance while the user's data sits in ./data.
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
	// Environment variables -> one-time settings migration (legacy-deploy compatibility; the web settings take precedence afterwards).
	migrateEnvSetting(st, "SENTIA_LLM_BASE", "llm.base")
	migrateEnvSetting(st, "SENTIA_LLM_KEY", "llm.key")
	migrateEnvSetting(st, "SENTIA_LLM_MODEL", "llm.model")
	migrateEnvSetting(st, "SENTIA_CI_WEBHOOK", "ci.webhook")
	// One-time migration onto the sense loop's hot settings key (final review C1) — must
	// run before Server.Run starts the loop, which reads the key every round.
	migrateSenseIntervalSetting(st)
	// Default admin (created on first startup; password overridable via SENTIA_ADMIN_PASSWORD).
	adminPass := envOr("SENTIA_ADMIN_PASSWORD", "sentia-admin")
	if _, err := st.GetUserByEmail("admin@sentia.local"); err != nil {
		if _, err := st.CreateUser("admin@sentia.local", "系统管理员", adminPass, true, []string{}, model.CredentialStateNormal); err != nil {
			logx.ComponentFatal(logx.ComponentCLI,"create admin failed: ", err)
		}
		logx.Component(logx.ComponentCLI).Info("default admin admin@sentia.local created (password: see SENTIA_ADMIN_PASSWORD, default sentia-admin)")
	}
	// Run the environment probe once at startup (A11).
	if results := probe.RunAll(nil); len(results) > 0 {
		if err := st.ReplaceProbes(results); err != nil {
			logx.Component(logx.ComponentCLI).Error("environment probe persistence failed: " + err.Error())
		} else {
			logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("environment probe complete: %d items", len(results)))
		}
	}

	provider := llm.NewDynamic(st)
	if provider.Available() {
		logx.Component(logx.ComponentCLI).Info("LLM already configured in settings")
	} else {
		logx.Component(logx.ComponentCLI).Warn("LLM not configured (set it on the settings page); workflow and chatbot fall back to rule-based mode")
	}
	eng := workflow.New(st, provider)
	// Per-task agent configuration (2026-11-19): generation slots resolve their own provider
	// (llm.NewDynamicTask falls back to the llm.* defaults on an empty task base).
	eng.LLMFor = func(task string) llm.Provider { return llm.NewDynamicTask(st, task) }
	// D7: the materials.vg path derivation lives in the server package (storage.dataDir
	// setting wins over the startup --data dir); main only opens the initial graph, and
	// server.MaterialsGraphPath guarantees the initial open and the server's later
	// reloadGraph resolve to the same file.
	g := graph.New(st, server.MaterialsGraphPath(st, *dataDir))
	defer g.Close()
	bot := chatbot.New(st, provider, g)
	srv, err := server.New(st, vault, eng, bot, provider, *addr, *dataDir, g)
	if err != nil {
		logx.ComponentFatal(logx.ComponentCLI,err)
	}
	// KB engine (S3): one engine and one service per process. The service is the
	// status/sync/rebuild surface for HTTP and the retrieval seam for chat/MCP;
	// its scheduler follows the process lifetime and never rebuilds on its own.
	engineSvc, err := kbengine.Open("", 0)
	if err != nil {
		logx.ComponentFatal(logx.ComponentCLI,"KB engine init failed: ", err)
	}
	defer engineSvc.Close()
	kbRoot := func(projectKey string) string { return server.KBRootFor(st, *dataDir, projectKey) }
	kbSvc := kb.NewService(st, engineSvc.Engine, kbRoot,
		func() (language.ChatModel, error) { return perception.NewChatModel(st) })
	rootByProject := func(projectID int64) (string, error) {
		project, err := st.GetProject(projectID)
		if err != nil {
			return "", err
		}
		return kbRoot(project.Key), nil
	}
	sched := kb.NewScheduler(st, engineSvc.Engine, rootByProject, kb.OptionsForProject, kb.ResolverFor(kbRoot))
	kbSvc.SetScheduler(sched)
	processCtx, cancelProcess := context.WithCancel(context.Background())
	defer cancelProcess()
	kbSvc.Start(processCtx)
	// The normal delivery path: a committed write materializes its feature
	// through the observer and syncs that project's KB via the scheduler hook.
	// Outbox polling started above remains the crash-recovery path.
	startKBPostCommitObserver(st, sched, processCtx, rootByProject)
	srv.KB = kbSvc
	srv.KBSearch = kbSvc
	bot.KB = kbSvc
	// Rebuild the graph after Knot table creation and legacy API migration (at first startup graph.New precedes engine table creation/migration).
	g.Refresh()
	// Scheduler: daily environment probing (A11) — nothing else. The periodic repo-sense
	// arm that used to live here (final review C1) was retired: the server-side sense
	// loop (Server.Run -> runSenseLoop, driven by the hot repo.senseIntervalMinutes
	// setting, migrated above) is the single periodic scanner; keeping this arm too ran
	// two concurrent scanners over every repo.
	go func() {
		probeTicker := time.NewTicker(24 * time.Hour)
		defer probeTicker.Stop()
		for range probeTicker.C {
			if results := probe.RunAll(srvProbeDisabled(st)); len(results) > 0 {
				if err := st.ReplaceProbes(results); err != nil {
					logx.Component(logx.ComponentCLI).Error("scheduled probe failed: " + err.Error())
				}
			}
		}
	}()
	logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("Sentia listening on http://localhost%s", *addr))
	if err := srv.Run(); err != nil && err != http.ErrServerClosed {
		logx.ComponentFatal(logx.ComponentCLI,err)
	}
}

// startKBPostCommitObserver wires the store's post-commit KB event to a
// project-aware observer. It is extracted from serve so the real bootstrap
// path is unit-testable without opening the full HTTP server. The returned
// worker is owned by ctx and the store registration lives for the process.
func startKBPostCommitObserver(st *store.Store, sched *kb.Scheduler, ctx context.Context, root kb.RootResolver) {
	observer := kb.NewObserver(st, root, kb.NewSchedulerSyncHook(sched))
	st.RegisterKBObserver(observer)
	observer.Start(ctx)
}

// demoLegacyGuard refuses to seed when the legacy-adoption trigger holds
// (final review I1): the default root holds no sentia.db while the CWD holds
// ./data/sentia.db — the exact machine state where `sentia serve` would adopt.
// Seeding past this point would create the default root's sentia.db and
// permanently defeat the adoption, so the guard returns the fail-fast
// diagnostic instead (the caller Fatals on it, exit status 1). Extracted from
// demoCmd so the guard decision is unit-testable (demo_guard_test.go); the
// predicate itself lives with the adoption (server.LegacyAdoptionPending) so
// the guard can never drift from the adoption trigger.
func demoLegacyGuard(dataDir string) error {
	pending, err := server.LegacyAdoptionPending(dataDir)
	if err != nil {
		return fmt.Errorf("demo: legacy data directory check failed: %w", err)
	}
	if pending {
		return errors.New("legacy ./data detected — run `sentia serve` once to adopt it, then retry demo")
	}
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// migrateEnvSetting: legacy-deploy compatibility — migrate a setting from the environment variable once when empty.
func migrateEnvSetting(st *store.Store, env, key string) {
	if st.GetSetting(key) != "" {
		return
	}
	if v := os.Getenv(env); v != "" {
		_ = st.SetSetting(key, v)
		logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("setting %s migrated from %s", key, env))
	}
}

// srvProbeDisabled for the scheduler: the setting wins, the env var is the fallback.
func srvProbeDisabled(st *store.Store) []string {
	v := st.GetSetting("probe.disabled")
	if v == "" {
		v = os.Getenv("SENTIA_PROBE_DISABLE")
	}
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

// migrateSenseIntervalSetting performs the one-time migration onto the hot sense-loop key
// repo.senseIntervalMinutes (final review C1): the pre-branch scheduler read the legacy
// repo.sense_interval setting (a duration string) with SENTIA_REPO_SENSE_INTERVAL as its env
// fallback and a 10m default, and that scheduler is now retired in favor of the server-side
// runSenseLoop driven by the new key. Precedence: an existing new-key value always wins — the
// literal "0" is an explicit opt-out and must survive; else the legacy setting; else the env;
// else the shipped default "10" (the pre-branch deployment was always-on at 10m, so an
// unconfigured instance must stay on, not silently disable). Legacy duration strings convert
// to whole minutes, sub-minute intervals rounding up (the new key is integer minutes and "0"
// would disable); invalid/non-positive legacy values meant the 10m default under the old
// resolver and fall through the same way.
func migrateSenseIntervalSetting(st *store.Store) {
	const newKey = "repo.senseIntervalMinutes"
	if st.GetSetting(newKey) != "" {
		return
	}
	for _, src := range []struct{ name, val string }{
		{"repo.sense_interval", st.GetSetting("repo.sense_interval")},
		{"SENTIA_REPO_SENSE_INTERVAL", os.Getenv("SENTIA_REPO_SENSE_INTERVAL")},
	} {
		if src.val == "" {
			continue
		}
		d, err := time.ParseDuration(src.val)
		if err != nil || d <= 0 {
			continue
		}
		mins := int(math.Ceil(d.Minutes()))
		if mins < 1 {
			mins = 1
		}
		_ = st.SetSetting(newKey, strconv.Itoa(mins))
		logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("setting %s migrated from %s (%s = %d minute(s))", newKey, src.name, src.val, mins))
		return
	}
	_ = st.SetSetting(newKey, "10")
	logx.Component(logx.ComponentCLI).Info(fmt.Sprintf("setting %s defaulted to 10 (pre-branch scheduler default: always-on 10m)", newKey))
}
