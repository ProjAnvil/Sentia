// Command sentia 是单二进制入口：内嵌 Web + SQLite + 向量插件，一条命令启动。
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sentia/internal/chatbot"
	"sentia/internal/demo"
	"sentia/internal/embed"
	"sentia/internal/gitutil"
	"sentia/internal/graph"
	"sentia/internal/knotapi"
	"sentia/internal/llm"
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
	fmt.Println("Sentia — 研发物料感知与交付平台\n\n用法:\n  sentia serve [--addr :8321] [--data ./data]\n  sentia demo  [--data ./data]   预置 Jiade 银行演示数据\n  sentia agent [--data ./data] [--interval 5s] [--once]   执行层 runner（认领流水线驱动编码执行）")
}

func demoCmd() {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	dataDir := fs.String("data", envOr("SENTIA_DATA", "./data"), "数据目录")
	_ = fs.Parse(os.Args[2:])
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
	// 环境变量 → 设置一次性迁移（老部署兼容；之后以网页设置为准）。
	migrateEnvSetting(st, "SENTIA_LLM_BASE", "llm.base")
	migrateEnvSetting(st, "SENTIA_LLM_KEY", "llm.key")
	migrateEnvSetting(st, "SENTIA_LLM_MODEL", "llm.model")
	migrateEnvSetting(st, "SENTIA_CI_WEBHOOK", "ci.webhook")
	if _, err := st.GetUserByEmail("admin@sentia.local"); err != nil {
		if _, err := st.CreateUser("admin@sentia.local", "系统管理员", envOr("SENTIA_ADMIN_PASSWORD", "sentia-admin"), true, []string{}); err != nil {
			log.Fatal("创建管理员失败: ", err)
		}
	}
	// Knot 引擎（A3 数据面）：设表前缀并建 knot_ 表，demo seed 直接写 Knot 模型。
	if _, err := knotapi.New(st.DB()); err != nil {
		log.Fatal("knot 引擎初始化失败: ", err)
	}
	eng := workflow.New(st, llm.NewDynamic(st))
	if err := demo.Seed(st, eng, vault, *dataDir); err != nil {
		log.Fatal("演示数据生成失败: ", err)
	}
	log.Println("演示数据已生成。用 pm@jiade.demo / dev@jiade.demo 等（密码 demo123）登录体验。")
}

func serve() {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("SENTIA_ADDR", ":8321"), "监听地址")
	dataDir := fs.String("data", envOr("SENTIA_DATA", "./data"), "数据目录")
	_ = fs.Parse(os.Args[2:])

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
	// 环境变量 → 设置一次性迁移（老部署兼容；之后以网页设置为准）。
	migrateEnvSetting(st, "SENTIA_LLM_BASE", "llm.base")
	migrateEnvSetting(st, "SENTIA_LLM_KEY", "llm.key")
	migrateEnvSetting(st, "SENTIA_LLM_MODEL", "llm.model")
	migrateEnvSetting(st, "SENTIA_CI_WEBHOOK", "ci.webhook")
	// 默认管理员（首次启动创建，密码可用 SENTIA_ADMIN_PASSWORD 覆盖）。
	adminPass := envOr("SENTIA_ADMIN_PASSWORD", "sentia-admin")
	if _, err := st.GetUserByEmail("admin@sentia.local"); err != nil {
		if _, err := st.CreateUser("admin@sentia.local", "系统管理员", adminPass, true, []string{}); err != nil {
			log.Fatal("创建管理员失败: ", err)
		}
		log.Printf("已创建默认管理员 admin@sentia.local（密码见 SENTIA_ADMIN_PASSWORD，默认 sentia-admin）")
	}
	// 启动时执行一次环境探测（A11）。
	if results := probe.RunAll(nil); len(results) > 0 {
		if err := st.ReplaceProbes(results); err != nil {
			log.Println("环境探测入库失败: ", err)
		} else {
			log.Printf("环境探测完成：%d 项", len(results))
		}
	}

	provider := llm.NewDynamic(st)
	if provider.Available() {
		log.Println("LLM 已在设置页配置")
	} else {
		log.Println("LLM 未配置（设置页可配），workflow 与 chatbot 走规则降级")
	}
	eng := workflow.New(st, provider)
	g := graph.New(st, filepath.Join(*dataDir, "materials.vg"))
	defer g.Close()
	bot := chatbot.New(st, provider, g)
	srv, err := server.New(st, vault, eng, bot, provider, *addr, *dataDir, g)
	if err != nil {
		log.Fatal(err)
	}
	// Knot 建表与旧接口迁移完成后重建图谱（首启时 graph.New 早于引擎建表/迁移）。
	g.Refresh()
	// 调度器：每日探测环境（A11）；周期检查 repo HEAD 变化并增量感知（A2-2，
	// 间隔可配 repo.sense_interval / SENTIA_REPO_SENSE_INTERVAL，默认 10m；
	// SenseRepo 对 HEAD 未变的 repo 自动跳过，无变化不重建索引）。
	go func() {
		probeTicker := time.NewTicker(24 * time.Hour)
		defer probeTicker.Stop()
		for {
			select {
			case <-probeTicker.C:
				if results := probe.RunAll(srvProbeDisabled(st)); len(results) > 0 {
					if err := st.ReplaceProbes(results); err != nil {
						log.Println("定时探测失败: ", err)
					}
				}
			case <-time.After(repoSenseInterval(st)):
				repos, err := st.ListRepos(0)
				if err != nil {
					continue
				}
				for _, r := range repos {
					if r.LocalPath != "" || gitutil.IsRemoteURL(r.URL) {
						if _, err := srv.SenseRepo(r.ID, false); err != nil {
							log.Printf("repo %d 增量感知失败: %v", r.ID, err)
						}
					}
				}
			}
		}
	}()
	log.Printf("Sentia 启动于 http://localhost%s", *addr)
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

// migrateEnvSetting 老部署兼容：设置项为空时从环境变量迁移一次。
func migrateEnvSetting(st *store.Store, env, key string) {
	if st.GetSetting(key) != "" {
		return
	}
	if v := os.Getenv(env); v != "" {
		_ = st.SetSetting(key, v)
		log.Printf("设置 %s 已从 %s 迁移", key, env)
	}
}

// srvProbeDisabled 调度器用：设置项优先，环境变量兜底。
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

// repoSenseInterval A2-2 后台增量感知间隔：设置 repo.sense_interval 优先
// （设置页可配，duration 形如 5m/30s），环境变量 SENTIA_REPO_SENSE_INTERVAL
// 兜底，默认 10m；空/非法/非正值一律回退默认。
func repoSenseInterval(st *store.Store) time.Duration {
	const def = 10 * time.Minute
	v := st.GetSetting("repo.sense_interval")
	if v == "" {
		v = os.Getenv("SENTIA_REPO_SENSE_INTERVAL")
	}
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		log.Printf("非法 repo 感知间隔 %q，回退默认 %s", v, def)
		return def
	}
	return d
}
