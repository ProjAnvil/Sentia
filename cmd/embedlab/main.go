// Command embedlab compares embedding backends on a bilingual corpus that
// mimics Sentia content (features / specs / test cases / release notes).
//
// Usage:
//
//	REMBED_CACHE=./.embedlab-cache go run ./cmd/embedlab
//
// Measures recall@5, MRR@10, index-build time, and query latency for:
//   - local  (internal/embed hash embedder, prod default)
//   - e5     (rembed multilingual-e5-small, symmetric "query: " prefix —
//     exactly how RembedEmbedder would run behind store.Embedder)
//   - e5-asym (proper "query: "/"passage: " split — quality upper bound)
package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/rostamlabs/rembed"

	"sentia/internal/embed"
)

type doc struct {
	id   int
	kind string
	text string
}

type query struct {
	text     string
	relevant []int
}

var corpus = []doc{
	{1, "feature", "用户登录与鉴权：支持账号密码登录、Bearer 会话 token 管理、连续登录失败触发账号锁定，防止暴力破解。"},
	{2, "spec", "RBAC 权限模型：全局权限矩阵 + 项目角色叠加（只放宽不收紧），菜单可见性 deny-only，kb:write 与 prd:write 拆分为独立权限簇。"},
	{3, "test", "登录接口自动化用例：密码错误三次触发锁定；锁定期间输入正确密码仍拒绝；10 分钟后自动解锁恢复登录。"},
	{4, "release", "v0.9.1 发布说明：修复 Safari 下侧栏滚动位置丢失；成员冷启动引导（首次登录强制改密 + 默认分组）；API 导入两步向导上线。"},
	{5, "feature", "Agent pipeline execution: coding, testing, reporting stages; each run executes in an isolated git worktree, runs go test -json, and pushes a feature branch on success."},
	{6, "spec", "Error code system: 48 registered codes with four-level decoding; CI gate lint-error-codes enforces that every new error registers a code before merge."},
	{7, "api", "Knot 网关同步：导入两步向导，dryRun 预览分组与变更统计，parameters 平铺，409 冲突自动移组重试。"},
	{8, "spec", "感知派遣 HITL：redis_key 由感知任务发现后进入确认态，成员拒绝即硬删可重提，确认后入物料图 DEFINES 边。"},
	{9, "feature", "Knowledge base management: each repo keeps four generated documents (README, SUMMARY, ARCHITECTURE, FILE_INDEX); regeneration is guarded by the kb:write permission; FILE_INDEX is read-only."},
	{10, "feature", "数据库设计物料：枚举设计与表结构设计建模为独立实体，草稿态不入物料图，确认后可被需求引用。"},
	{11, "feature", "SCV 结构图：SenseRepo 扫描链尾部以子进程执行 scv run，产出 structure.vg 代码结构图；增量扫描按 HEAD 跳过未变更仓库。"},
	{12, "spec", "向量检索：实体文本按 600 rune 分块，哈希嵌入 384 维，sqlite-vec 虚拟表存储，检索按 RBAC 过滤并按实体类型分组加权。"},
	{13, "feature", "缺陷管理：测试报告中的失败用例自动去重创建缺陷，缺陷记录携带 PipelineRunID 与 TestCaseID 供追溯。"},
	{14, "spec", "工作流八阶段：spec → plan → testcases → implement → acceptance → release，B4 gate 通过即冻结 spec 版本，历史版本不可变。"},
	{15, "api", "Settings 通用配置页：语言偏好、LLM 基地址与密钥（vault 托管）、扫描并发数等运行时配置集中于 /settings/general。"},
	{16, "test", "侧栏导航 e2e 用例：分组菜单计数在角色变更后刷新；rail 折叠态键盘可达；菜单可见性 deny 项对无权用户隐藏。"},
	{17, "release", "v0.10.0 发布说明：SCV 引擎接入（结构图随扫描生成）、错误码体系全量落地、侧栏 IA 重构（分组菜单 + rail 模式）。"},
	{18, "feature", "i18n 国际化：zh-CN 与 en-US 词典双侧零差异门禁，翻译键 1278 个，Playwright 断言文案走词典而非硬编码。"},
	{19, "spec", "物料关联体系 v2：一跳关系物化，系统需求分层；图谱边（P2）缓期，当前以关联表 + 防抖图快照 materials.vg 提供影响面查询。"},
	{20, "api", "成员冷启动 API：管理员创建成员返回一次性明文密码暂存，首次登录强制自助改密，credential_state 状态机驱动 UI 引导。"},
}

var queries = []query{
	{"怎么防止暴力破解密码", []int{1, 3}},
	{"authentication and session token management", []int{1}},
	{"谁能编辑知识库，权限怎么控制", []int{2, 9}},
	{"上线后发现 bug 怎么办，发布单里有什么", []int{4, 17}},
	{"automated test for login lockout policy", []int{3}},
	{"代码流水线在哪里跑测试，怎么隔离", []int{5}},
	{"新增一个报错需要登记什么", []int{6}},
	{"网关导入冲突 409 怎么处理", []int{7}},
	{"Redis 键发现后需要人工确认吗", []int{8}},
	{"how is the repo knowledge base regenerated", []int{9}},
	{"表结构设计存在哪个实体里", []int{10}},
	{"成员第一次登录的引导流程", []int{4, 20}},
	{"error code registration CI gate", []int{6}},
	{"扫描仓库生成代码结构图，未变更的会跳过吗", []int{11}},
	{"incremental scan skip unchanged repos", []int{11}},
	{"向量检索文本怎么分块，维度多少", []int{12}},
	{"测试失败自动建缺陷吗，能追溯吗", []int{13}},
	{"spec 什么时候冻结，历史版本能改吗", []int{14}},
	{"language preference and LLM base url settings", []int{15}},
	{"sidebar menu visibility for unauthorized users", []int{16}},
}

type backend struct {
	name    string
	dim     int
	embed   func(text string) ([]float32, error)
	closeFn func()
	loadT   time.Duration
}

func main() {
	ctx := context.Background()
	modelRef := envOr("EMBEDLAB_MODEL", "intfloat/multilingual-e5-small")

	results := []report{}

	local := backend{name: "local-hash", embed: nil}
	l := embed.NewLocal(384)
	local.embed = l.Embed
	local.dim = l.Dim()
	results = append(results, runBackend(local))

	// e5 symmetric: the exact path RembedEmbedder would take in prod
	// (store.Embedder embeds queries and documents with one method).
	var loadOpts []rembed.Option
	int8 := os.Getenv("EMBEDLAB_INT8") != ""
	if int8 {
		loadOpts = append(loadOpts, rembed.WithInt8())
	}
	t0 := time.Now()
	m, err := rembed.Load(modelRef, loadOpts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "rembed load %s: %v\n", modelRef, err)
		os.Exit(1)
	}
	loadT := time.Since(t0)
	fmt.Fprintf(os.Stderr, "loaded %s dim=%d quantized=%v in %s\n", m.Model(), m.Dim(), m.Quantized(), loadT)

	symName := "e5-symmetric"
	if int8 {
		symName = "e5-symmetric-int8"
	}
	sym := backend{
		name:  symName,
		dim:   m.Dim(),
		embed: embedWith(m, "query: "),
		closeFn: func() {
			_ = m.Close()
		},
		loadT: loadT,
	}
	results = append(results, runBackend(sym))

	asym := asymmetricBackend{m: m}
	asymRep := runAsymmetric(asym)
	asymRep.loadT = loadT
	if int8 {
		asymRep.name = "e5-asymmetric-int8"
	}
	results = append(results, asymRep)

	sym.closeFn()

	printReports(results)
	_ = ctx
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func embedWith(m *rembed.Embedder, prefix string) func(string) ([]float32, error) {
	return func(text string) ([]float32, error) {
		vecs, err := m.Embed(context.Background(), []string{prefix + text})
		if err != nil {
			return nil, err
		}
		return vecs[0], nil
	}
}

type asymmetricBackend struct{ m *rembed.Embedder }

func runAsymmetric(a asymmetricBackend) report {
	r := report{name: "e5-asymmetric", dim: a.m.Dim()}
	t0 := time.Now()
	docVecs := make([][]float32, len(corpus))
	for i, d := range corpus {
		v, err := embedWith(a.m, "passage: ")(d.kind + " " + d.text)
		if err != nil {
			fmt.Fprintf(os.Stderr, "asym embed doc: %v\n", err)
			os.Exit(1)
		}
		docVecs[i] = v
	}
	r.indexT = time.Since(t0)

	qLat := []time.Duration{}
	for _, q := range queries {
		tq := time.Now()
		qv, err := embedWith(a.m, "query: ")(q.text)
		if err != nil {
			fmt.Fprintf(os.Stderr, "asym embed query: %v\n", err)
			os.Exit(1)
		}
		qLat = append(qLat, time.Since(tq))
		rank(queryScores(docVecs, qv), q, &r)
	}
	r.qLat = qLat
	return r
}

type report struct {
	name    string
	dim     int
	loadT   time.Duration
	indexT  time.Duration
	qLat    []time.Duration
	recall5 float64
	mrr10   float64
}

func runBackend(b backend) report {
	r := report{name: b.name, dim: b.dim, loadT: b.loadT}
	t0 := time.Now()
	docVecs := make([][]float32, len(corpus))
	for i, d := range corpus {
		v, err := b.embed(d.kind + " " + d.text)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s embed doc: %v\n", b.name, err)
			os.Exit(1)
		}
		docVecs[i] = v
	}
	r.indexT = time.Since(t0)

	qLat := []time.Duration{}
	for _, q := range queries {
		tq := time.Now()
		qv, err := b.embed(q.text)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s embed query: %v\n", b.name, err)
			os.Exit(1)
		}
		qLat = append(qLat, time.Since(tq))
		rank(queryScores(docVecs, qv), q, &r)
	}
	r.qLat = qLat
	return r
}

type scored struct {
	id    int
	score float64
}

func queryScores(docVecs [][]float32, qv []float32) []scored {
	out := make([]scored, len(docVecs))
	for i, dv := range docVecs {
		out[i] = scored{id: corpus[i].id, score: cosine(dv, qv)}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].score > out[j].score })
	return out
}

func rank(ranked []scored, q query, r *report) {
	rel := map[int]bool{}
	for _, id := range q.relevant {
		rel[id] = true
	}
	var hit5 int
	for i, s := range ranked {
		if i >= 5 {
			break
		}
		if rel[s.id] {
			hit5++
		}
	}
	r.recall5 += float64(hit5) / float64(len(q.relevant))
	for i, s := range ranked {
		if i >= 10 {
			break
		}
		if rel[s.id] {
			r.mrr10 += 1.0 / float64(i+1)
			break
		}
	}
}

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func printReports(rs []report) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	fmt.Println()
	fmt.Printf("%-14s %5s %10s %10s %10s %10s %9s %9s\n",
		"backend", "dim", "load", "index20", "q-avg", "q-p99", "recall@5", "MRR@10")
	for _, r := range rs {
		fmt.Printf("%-14s %5d %10s %10s %10s %10s %8.1f%% %8.1f%%\n",
			r.name, r.dim, r.loadT.Round(time.Millisecond), r.indexT.Round(time.Millisecond),
			avg(r.qLat).Round(time.Microsecond), p99(r.qLat).Round(time.Microsecond),
			100*r.recall5/float64(len(queries)), 100*r.mrr10/float64(len(queries)))
	}
	fmt.Printf("\nheap-in-use: %d MB, goroutines: %d\n", ms.HeapInuse>>20, runtime.NumGoroutine())

	// Two worked examples for eyeballing semantic quality.
	for _, qi := range []int{0, 1} {
		q := queries[qi]
		qv, err := embed.NewLocal(384).Embed(q.text)
		if err != nil {
			continue
		}
		fmt.Printf("\nquery %q [local-hash top-3]\n", q.text)
		ranked := queryScores(mustLocalIndex(), qv)
		for i := 0; i < 3 && i < len(ranked); i++ {
			fmt.Printf("  %.3f  #%d %s\n", ranked[i].score, ranked[i].id, preview(corpus[ranked[i].id-1].text))
		}
	}
}

var localIndex [][]float32

func mustLocalIndex() [][]float32 {
	if localIndex != nil {
		return localIndex
	}
	l := embed.NewLocal(384)
	localIndex = make([][]float32, len(corpus))
	for i, d := range corpus {
		v, _ := l.Embed(d.kind + " " + d.text)
		localIndex[i] = v
	}
	return localIndex
}

func preview(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 48 {
		return s[:48] + "…"
	}
	return s
}

func avg(ds []time.Duration) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	var sum time.Duration
	for _, d := range ds {
		sum += d
	}
	return sum / time.Duration(len(ds))
}

func p99(ds []time.Duration) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[(len(s)-1)*99/100]
}
