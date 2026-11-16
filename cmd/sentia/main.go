// Command sentia is the single-binary entry point: embedded Web + SQLite + vector plugin, started by one command.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"sentia/internal/chatbot"
	"sentia/internal/demo"
	"sentia/internal/graph"
	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/probe"
	"sentia/internal/secrets"
	"sentia/internal/server"
	"sentia/internal/store"
	"sentia/internal/workflow"
)

func main() {
	log.SetPrefix("[sentia] ")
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
	default:
		usage()
	}
}

func usage() {
	fmt.Println("Sentia — 研发物料感知与交付平台\n\n用法:\n  sentia serve [--addr :8321] [--data ~/.sentia]\n  sentia demo  [--data ~/.sentia]   预置 Jiade 银行演示数据\n  sentia agent [--data ~/.sentia] [--interval 5s] [--once]   执行层 runner（认领流水线驱动编码执行）\n（--data 默认 ~/.sentia，可用 SENTIA_DATA 或 --data 覆盖）")
}

func demoCmd() {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	dataDir := fs.String("data", envOr("SENTIA_DATA", server.DefaultDataDir()), "数据目录")
	_ = fs.Parse(os.Args[2:])
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	vault, err := secrets.New(*dataDir)
	if err != nil {
		log.Fatal("secret key init failed: ", err)
	}
	st, err := openStoreWithEmbedder(*dataDir, func(st *store.Store) error {
		st.SetVault(vault)
		return st.Seed()
	})
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	// Environment variables -> one-time settings migration (legacy-deploy compatibility; the web settings take precedence afterwards).
	migrateEnvSetting(st, "SENTIA_LLM_BASE", "llm.base")
	migrateEnvSetting(st, "SENTIA_LLM_KEY", "llm.key")
	migrateEnvSetting(st, "SENTIA_LLM_MODEL", "llm.model")
	migrateEnvSetting(st, "SENTIA_CI_WEBHOOK", "ci.webhook")
	if _, err := st.GetUserByEmail("admin@sentia.local"); err != nil {
		if _, err := st.CreateUser("admin@sentia.local", "系统管理员", envOr("SENTIA_ADMIN_PASSWORD", "sentia-admin"), true, []string{}, model.CredentialStateNormal); err != nil {
			log.Fatal("create admin failed: ", err)
		}
	}
	// Knot engine (A3 data plane): set the table prefix and create knot_ tables; the demo seed writes Knot models directly.
	if _, err := knotapi.New(st.DB()); err != nil {
		log.Fatal("knot engine init failed: ", err)
	}
	eng := workflow.New(st, llm.NewDynamic(st))
	if err := demo.Seed(st, eng, vault, *dataDir); err != nil {
		log.Fatal("demo data generation failed: ", err)
	}
	log.Println("demo data generated. Log in with pm@jiade.demo / dev@jiade.demo etc. (password demo123) to explore.")
}

func serve() {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("SENTIA_ADDR", ":8321"), "监听地址")
	dataDir := fs.String("data", envOr("SENTIA_DATA", server.DefaultDataDir()), "数据目录")
	_ = fs.Parse(os.Args[2:])

	// One-shot adoption of a legacy ./data instance into the default data dir
	// (platform hardening spec §1): must run BEFORE anything opens the store,
	// so the moved sentia.db/.secret_key are the ones this boot continues
	// with. A failure is fatal — never boot a silently-empty default-root
	// instance while the user's data sits in ./data.
	if _, err := server.MaybeAdoptLegacyDataDir(*dataDir); err != nil {
		log.Fatal("legacy data directory adoption failed: ", err)
	}

	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	vault, err := secrets.New(*dataDir)
	if err != nil {
		log.Fatal("secret key init failed: ", err)
	}
	st, err := openStoreWithEmbedder(*dataDir, func(st *store.Store) error {
		st.SetVault(vault)
		return st.Seed()
	})
	if err != nil {
		log.Fatal(err)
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
			log.Fatal("create admin failed: ", err)
		}
		log.Printf("default admin admin@sentia.local created (password: see SENTIA_ADMIN_PASSWORD, default sentia-admin)")
	}
	// Run the environment probe once at startup (A11).
	if results := probe.RunAll(nil); len(results) > 0 {
		if err := st.ReplaceProbes(results); err != nil {
			log.Println("environment probe persistence failed: ", err)
		} else {
			log.Printf("environment probe complete: %d items", len(results))
		}
	}

	provider := llm.NewDynamic(st)
	if provider.Available() {
		log.Println("LLM already configured in settings")
	} else {
		log.Println("LLM not configured (set it on the settings page); workflow and chatbot fall back to rule-based mode")
	}
	eng := workflow.New(st, provider)
	// D7: the materials.vg path derivation lives in the server package (storage.dataDir
	// setting wins over the startup --data dir); main only opens the initial graph, and
	// server.MaterialsGraphPath guarantees the initial open and the server's later
	// reloadGraph resolve to the same file.
	g := graph.New(st, server.MaterialsGraphPath(st, *dataDir))
	defer g.Close()
	bot := chatbot.New(st, provider, g)
	srv, err := server.New(st, vault, eng, bot, provider, *addr, *dataDir, g)
	if err != nil {
		log.Fatal(err)
	}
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
					log.Println("scheduled probe failed: ", err)
				}
			}
		}
	}()
	log.Printf("Sentia listening on http://localhost%s", *addr)
	if err := srv.Run(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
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
		log.Printf("setting %s migrated from %s", key, env)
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
		log.Printf("setting %s migrated from %s (%s = %d minute(s))", newKey, src.name, src.val, mins)
		return
	}
	_ = st.SetSetting(newKey, "10")
	log.Printf("setting %s defaulted to 10 (pre-branch scheduler default: always-on 10m)", newKey)
}
