// Package demo 预置 Jiade 银行微缩系统演示数据（PRD 生态映射：Jiade 开箱演示）。
// 生成 7 个微服务示例仓库（可扫描感知）、API、数据库（可 DDL 快照）、缓存设计、
// 一组用户和一个带 PRD 的 feature（workflow 已跑到 B1 gate）。
package demo

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	_ "github.com/ncruces/go-sqlite3/driver"

	"sentia/internal/knotapi"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
	"sentia/internal/workflow"
)

// 服务清单对齐 Jiade bank 模板（github.com/ProjAnvil/Jiade templates/bank）。
var services = []struct {
	Name        string
	Description string
}{
	{"core-banking", "核心账务：活期/定存、复式记账、余额、过账/冲正、资金冻结（hold/place/release/capture）"},
	{"customer", "客户中心：客户信息、账户关系、KYC、gRPC 查询服务"},
	{"payment", "支付：转账、商户、消费、durable 支付工作流引擎（saga 前向+补偿）"},
	{"reward", "权益：积分、优惠券、活动"},
	{"risk", "风控：规则、事件、黑名单、支付授权（authorize/void）"},
	{"loan", "信贷：借据、还款、逾期、余额快照"},
	{"wealth", "财富：产品、净值、持仓、订单、收益"},
}

// 服务调用拓扑（Jiade bank ARCHITECTURE.md）：grpc = 同步只读，mq = RabbitMQ 异步。
var serviceCalls = []struct {
	From, To, Kind, Note string
}{
	{"customer", "core-banking", "grpc", "CustomerQueryService 只读查询"},
	{"payment", "core-banking", "grpc", "AccountQueryService 余额/冻结查询"},
	{"payment", "customer", "grpc", "CustomerReader 客户校验"},
	{"reward", "customer", "grpc", "CustomerReader"},
	{"risk", "customer", "grpc", "CustomerReader 黑名单/评分"},
	{"loan", "customer", "grpc", "CustomerReader"},
	{"wealth", "customer", "grpc", "CustomerReader"},
	{"payment", "risk", "mq", "bank.commands 支付授权（saga forward）"},
	{"payment", "core-banking", "mq", "bank.commands saga 前向 + 冲正补偿"},
	{"core-banking", "payment", "mq", "bank.events core.* 结果事件"},
	{"risk", "payment", "mq", "bank.events risk.* 结果事件"},
	{"reward", "payment", "mq", "bank.events payment.completed 消费"},
}

var apis = []struct {
	Repo   string
	Name   string
	Method string
	Path   string
	Group  string
	Doc    string
	Req    string
	Resp   string
}{
	{"payment", "网关路由转发", "ANY", "/api/v1/**", "网关", "统一入口，按路径前缀路由到下游服务。", `{"type":"object","properties":{"path":{"type":"string"}}}`, `{"type":"object"}`},
	{"core-banking", "查询余额", "GET", "/api/v1/accounts/{id}/balance", "账户", "查询账户余额，支持多币种。", `{"type":"object","properties":{"currency":{"type":"string"}}}`, `{"type":"object","properties":{"balance":{"type":"string"},"currency":{"type":"string"}}}`},
	{"core-banking", "账户开户", "POST", "/api/v1/accounts", "账户", "对公/对私账户开户。", `{"type":"object","properties":{"customer_id":{"type":"string"},"type":{"type":"string"}}}`, `{"type":"object","properties":{"account_id":{"type":"string"}}}`},
	{"core-banking", "冻结账户", "POST", "/api/v1/accounts/{id}/freeze", "账户", "风控命中后冻结账户。", `{"type":"object","properties":{"reason":{"type":"string"}}}`, `{"type":"object"}`},
	{"payment", "创建支付单", "POST", "/api/v1/payments", "支付", "收单主流程。", `{"type":"object","properties":{"account_id":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"payment_id":{"type":"string"}}}`},
	{"payment", "支付回调", "POST", "/api/v1/payments/callback", "支付/回调", "渠道回调，幂等处理。", `{"type":"object"}`, `{"type":"object"}`},
	{"loan", "贷款申请", "POST", "/api/v1/loans", "贷款", "贷款申请受理，TBD 额度上限待确认。", `{"type":"object","properties":{"customer_id":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"loan_id":{"type":"string"}}}`},
	{"loan", "贷款审批", "POST", "/api/v1/loans/{id}/approve", "贷款", "审批流，调用风控评分。", `{"type":"object","properties":{"decision":{"type":"string"}}}`, `{"type":"object"}`},
	{"risk", "风控评分", "POST", "/api/v1/risk/score", "风控", "实时评分，RPC 供贷款/支付调用。", `{"type":"object","properties":{"customer_id":{"type":"string"}}}`, `{"type":"object","properties":{"score":{"type":"number"}}}`},
	{"risk", "黑名单检查", "POST", "/api/v1/risk/blacklist", "风控", "名单筛查。", `{"type":"object","properties":{"id_card":{"type":"string"}}}`, `{"type":"object","properties":{"hit":{"type":"boolean"}}}`},
	{"reward", "积分发放", "POST", "/api/v1/notifications", "通知", "异步通知下发。", `{"type":"object","properties":{"channel":{"type":"string"},"content":{"type":"string"}}}`, `{"type":"object"}`},
	{"customer", "客户详情", "GET", "/api/v1/customers/{id}", "客户", "客户 360 视图。", `{"type":"object"}`, `{"type":"object","properties":{"name":{"type":"string"},"kyc_status":{"type":"string"}}}`},
	{"customer", "KYC 提交", "POST", "/api/v1/customers/{id}/kyc", "客户", "KYC 材料提交与核验。", `{"type":"object","properties":{"materials":{"type":"array","items":{"type":"string"}}}}`, `{"type":"object"}`},
}

var redisKeys = []struct {
	Repo    string
	Pattern string
	TTL     string
	Struct  string
	Ser     string
	Scene   string
}{
	{"core-banking", "core:balance:{account_id}", "300s", "string", "json", "余额缓存，支付/查询共用"},
	{"core-banking", "core:hold:{account_id}", "-1", "string", "json", "冻结标记"},
	{"payment", "pay:idemp:{order_no}", "24h", "string", "json", "支付幂等键"},
	{"risk", "risk:score:{customer_id}", "600s", "hash", "json", "评分缓存"},
	{"loan", "loan:limit:{customer_id}", "3600s", "string", "json", "贷款额度缓存"},
}

var users = []struct {
	Email, Name, Pass, Group string
}{
	{"pm@jiade.demo", "产品经理", "demo123", "product"},
	{"dev@jiade.demo", "开发组长", "demo123", "development"},
	{"qa@jiade.demo", "测试工程师", "demo123", "testing"},
	{"ops@jiade.demo", "运维工程师", "demo123", "operations"},
	{"arch@jiade.demo", "架构师", "demo123", "architect"},
	// sidebar IA §3/D4：project_admin 组（项目管理）持有 material:write——
	// 物料管理组（projects/repos/databases 菜单+CRUD）唯一非 admin 可见角色，e2e 物料可见性断言依赖此用户。
	{"padmin@jiade.demo", "项目管理", "demo123", "project_admin"},
}

const prd = `# 对公账户余额查询（PRD 示例）

## 背景
对公客户需要在网银与柜面查询实时余额。当前余额来自 core-banking，缓存命中率低。

## 功能要求
1. 提供按账户 ID 查询余额的 HTTP 接口，P99 < 200ms
2. 余额缓存 300s，支付成功必须即时失效（支付走 payment 的 saga，最终扣账在 core-banking）（TBD：是否采用 binlog 推送或双删，待架构评审）
3. 多币种支持：CNY/USD/HKD，币种范围可能扩展，暂不确定

## 非功能
- 并发 1000 QPS 不降级
- 审计日志记录每次查询

## 验收标准
- 缓存命中与回源结果一致
- 支付后 1s 内余额刷新`

const repoStub = `package main

// %s — %s（Jiade 演示桩代码）

func main() {}
`

// Seed 写入演示数据并启动示例 feature 的 workflow。
func Seed(st *store.Store, eng *workflow.Engine, vault *secrets.Vault, dataDir string) error {
	repoDir := filepath.Join(dataDir, "demo-repos")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		return err
	}
	// 1. 项目与迭代
	project := &model.Project{Name: "Jiade 银行微缩系统", Description: "预置 7 微服务银行系统，演示 Sentia 感知一家公司", GroupName: "development"}
	if err := st.CreateProject(project); err != nil {
		return err
	}
	sprint := &model.Sprint{ProjectID: project.ID, Name: "迭代 1", StartDate: "2026-11-09", EndDate: "2026-11-22"}
	if err := st.CreateSprint(sprint); err != nil {
		return err
	}
	// 2. 用户
	for _, u := range users {
		if _, err := st.CreateUser(u.Email, u.Name, u.Pass, false, []string{u.Group}, model.CredentialStateNormal); err != nil {
			return err
		}
	}
	// 2.1 项目成员（RBAC v2）：产品 owner / 开发·架构 maintainer / 测试·运维 member
	projectRoles := map[string]string{
		"pm@jiade.demo": "owner", "dev@jiade.demo": "maintainer", "arch@jiade.demo": "maintainer",
		"qa@jiade.demo": "member", "ops@jiade.demo": "member",
	}
	for email, role := range projectRoles {
		mu, err := st.GetUserByEmail(email)
		if err != nil {
			return err
		}
		if err := st.SetProjectMember(project.ID, mu.ID, role); err != nil {
			return err
		}
	}
	// 3. 7 个微服务仓库（本地演示目录 + 桩代码）
	repoIDs := map[string]int64{}
	for _, svc := range services {
		dir := filepath.Join(repoDir, svc.Name)
		if err := os.MkdirAll(filepath.Join(dir, "cmd", svc.Name), 0o755); err != nil {
			return err
		}
		stub := fmt.Sprintf(repoStub, svc.Name, svc.Description)
		_ = os.WriteFile(filepath.Join(dir, "cmd", svc.Name, "main.go"), []byte(stub), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module jiade/"+svc.Name+"\n\ngo 1.23\n"), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+svc.Name+"\n\n"+svc.Description+"\n"), 0o644)
		repo := &model.Repo{ProjectID: project.ID, Name: svc.Name, URL: dir, BranchStrategy: "trunk-based", DefaultBranch: "main", Description: svc.Description}
		if err := st.CreateRepo(repo, ""); err != nil {
			return err
		}
		repoIDs[svc.Name] = repo.ID
		initGit(dir, svc.Name)
	}
	// 3.5 服务调用拓扑（repo_calls → 图谱 CALLS 边），按调用方聚合写入
	byFrom := map[string][]model.RepoCall{}
	for _, call := range serviceCalls {
		byFrom[call.From] = append(byFrom[call.From], model.RepoCall{
			ToRepoID: repoIDs[call.To], Kind: call.Kind, Note: call.Note,
		})
	}
	for from, calls := range byFrom {
		_ = st.ReplaceRepoCalls(repoIDs[from], calls)
	}

	// 4. API 接口：直接写 Knot 表（分组名沿用服务名，schema 转参数树，映射与迁移一致）
	for i, a := range apis {
		ka, err := knotapi.ImportLegacyAPI(st.DB(), knotapi.LegacyAPIInput{
			GroupName: a.Repo, Name: a.Name, Method: a.Method, Endpoint: a.Path,
			Type: "http", GroupPath: a.Group, Doc: a.Doc,
			RequestSchema: a.Req, ResponseSchema: a.Resp, Order: i,
		})
		if err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "api", EntityID: int64(ka.ID), Title: "接口 " + a.Name,
			Text: fmt.Sprintf("%s %s %s\n%s", ka.Type, ka.Method, ka.Endpoint, a.Doc)})
	}
	// 4.5 repo ↔ Knot 分组关联：显式写关联表（ADR 0003，不依赖「分组名 = repo 名」）。
	for _, svc := range services {
		g, err := knotapi.GetOrCreateGroup(st.DB(), svc.Name)
		if err != nil {
			return err
		}
		if err := st.SetRepoGroups(repoIDs[svc.Name], []uint{g.ID}); err != nil {
			return err
		}
	}
	// 5. 数据库（SQLite 演示库）+ 快照
	dbs := []struct {
		Repo, Name, File string
		DDL              []string
	}{
		{"core-banking", "core_db", "core.db", []string{
			"CREATE TABLE accounts (id INTEGER PRIMARY KEY, customer_id TEXT NOT NULL, currency TEXT NOT NULL, balance INTEGER NOT NULL DEFAULT 0)",
			"CREATE TABLE ledger_entries (id INTEGER PRIMARY KEY, account_id INTEGER NOT NULL, amount INTEGER NOT NULL, direction TEXT NOT NULL, created_at TEXT)",
			"CREATE TABLE holds (id INTEGER PRIMARY KEY, account_id INTEGER NOT NULL, amount INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'placed')",
		}},
		{"customer", "cust_db", "cust.db", []string{
			"CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT NOT NULL, id_card TEXT NOT NULL, kyc_status TEXT NOT NULL DEFAULT 'pending')",
			"CREATE TABLE account_relations (customer_id INTEGER NOT NULL, account_id INTEGER NOT NULL)",
		}},
		{"payment", "pay_db", "pay.db", []string{
			"CREATE TABLE payments (id INTEGER PRIMARY KEY, from_account INTEGER NOT NULL, to_account INTEGER NOT NULL, amount INTEGER NOT NULL, status TEXT NOT NULL, idem_key TEXT UNIQUE)",
			"CREATE TABLE merchants (id INTEGER PRIMARY KEY, name TEXT NOT NULL, mcc TEXT)",
		}},
		{"risk", "risk_db", "risk.db", []string{
			"CREATE TABLE risk_rules (id INTEGER PRIMARY KEY, name TEXT NOT NULL, expr TEXT NOT NULL, enabled INTEGER DEFAULT 1)",
			"CREATE TABLE blacklist (id_card TEXT PRIMARY KEY, level INTEGER)",
			"CREATE TABLE authorizations (id INTEGER PRIMARY KEY, payment_id INTEGER NOT NULL, decision TEXT NOT NULL)",
		}},
		{"loan", "loan_db", "loan.db", []string{
			"CREATE TABLE loans (id INTEGER PRIMARY KEY, customer_id TEXT NOT NULL, principal INTEGER NOT NULL, status TEXT NOT NULL)",
			"CREATE TABLE repayments (id INTEGER PRIMARY KEY, loan_id INTEGER NOT NULL, amount INTEGER NOT NULL, due_date TEXT)",
		}},
		{"reward", "reward_db", "reward.db", []string{
			"CREATE TABLE points_accounts (customer_id TEXT PRIMARY KEY, balance INTEGER NOT NULL DEFAULT 0)",
		}},
		{"wealth", "wealth_db", "wealth.db", []string{
			"CREATE TABLE holdings (id INTEGER PRIMARY KEY, customer_id TEXT NOT NULL, product_id TEXT NOT NULL, units REAL NOT NULL)",
		}},
	}
	for _, d := range dbs {
		path := filepath.Join(dataDir, "demo-db", d.File)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		raw, err := sql.Open("sqlite3", "file:"+path)
		if err != nil {
			return err
		}
		for _, ddl := range d.DDL {
			if _, err := raw.Exec(ddl); err != nil {
				raw.Close()
				return err
			}
		}
		raw.Close()
		db := &model.Database{RepoID: repoIDs[d.Repo], Name: d.Name, DBType: "sqlite"}
		dsnEnc, err := vault.Encrypt(path)
		if err != nil {
			return err
		}
		if err := st.CreateDatabase(db, dsnEnc); err != nil {
			return err
		}
	}
	// 6. Redis key 设计
	for _, k := range redisKeys {
		design := &model.RedisKeyDesign{RepoID: repoIDs[k.Repo], KeyPattern: k.Pattern, TTL: k.TTL, ValueStruct: k.Struct, Serialization: k.Ser, Scenario: k.Scene}
		if err := st.CreateRedisKey(design); err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "redis_key", EntityID: design.ID, Title: "Redis key " + k.Pattern,
			Text: fmt.Sprintf("key=%s ttl=%s value=%s 序列化=%s 场景=%s", k.Pattern, k.TTL, k.Struct, k.Ser, k.Scene)})
	}
	// 7. 示例 feature + workflow 跑到 B1 gate
	feature := &model.Feature{ProjectID: project.ID, Title: "对公账户余额查询", Description: prd, IterationID: sprint.ID, CreatedBy: "demo"}
	if err := st.CreateFeature(feature); err != nil {
		return err
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: feature.ID, Title: "Feature: " + feature.Title, Text: feature.Title + "\n" + prd})
	run, err := st.CreateRun(feature.ID, 0, "demo")
	if err != nil {
		return err
	}
	if err := eng.Resume(context.Background(), run.ID); err != nil {
		logx.L().Warn("demo: workflow B1 执行告警: " + err.Error())
	}
	// 8. Knowledge-archive prerequisite (e2e / dev instances): the demo run stops at the B1 gate, so
	// the engine archive trigger points (B4 freeze / B8 publish) never fire. Fabricate the "frozen +
	// released" deliverable history with direct store primitives instead: one system requirement
	// shard on core-banking, frozen specs for both the legacy NULL group and the shard, one archived
	// release, and three knowledge records — the shard frozen_spec and the release_pkg go through
	// SaveKnowledgeRecord + IndexKnowledgeRecord (the production vec0 binary backfills indexed_at),
	// while one frozen_spec (NULL group) is inserted raw so it stays indexed_at NULL: the pending
	// row the e2e compensation sweep consumes.
	sr := &model.SystemRequirement{
		FeatureID: feature.ID, RepoID: repoIDs["core-banking"], RequirementID: 0,
		Title:       "余额查询与缓存失效",
		Description: "core-banking 提供按账户 ID 的余额查询接口；支付落账成功后失效 core:balance 缓存。",
		SortOrder:   1, CreatedBy: "demo",
	}
	if err := st.CreateSystemRequirement(sr); err != nil {
		return err
	}
	fullSpec := `# 对公账户余额查询 技术方案

## 背景
对公客户在网银与柜面查询实时余额。余额来自 core-banking，缓存命中率低，支付成功后存在短暂脏读窗口。

## 方案
1. core-banking 提供 GET /api/v1/accounts/{id}/balance，多币种（CNY/USD/HKD），P99 < 200ms。
2. 余额写 core:balance:{account_id}（TTL 300s）；支付 saga 落账成功后删除该 key（TBD：binlog 推送或双删，待架构评审）。
3. 查询回源走复式记账余额快照；审计日志记录每次查询。

## 非功能
- 并发 1000 QPS 不降级；审计日志全量落盘。`
	shardSpec := `# core-banking 分片：余额查询与缓存失效

## 接口
- GET /api/v1/accounts/{id}/balance：返回 balance/currency，P99 < 200ms。

## 缓存
- key：core:balance:{account_id}，TTL 300s，string+json。
- 支付落账成功后删除该 key（saga 补偿顺序：先落账后删 key）。

## 数据
- accounts：余额快照来源；ledger_entries 复式记账；holds 冻结扣减可用余额。`
	// SaveSpec(freeze=true) freezes prior versions in scope and lands the new row as the next
	// draft, so each scope is seeded as a draft v1 followed by a freeze pass (the regenerate-at-gate
	// flow): the frozen history coexists with a newer draft row.
	for _, scope := range []struct {
		srID    int64
		content string
	}{{0, fullSpec}, {sr.ID, shardSpec}} {
		if _, err := st.SaveSpec(feature.ID, scope.srID, scope.content, false); err != nil {
			return err
		}
		if _, err := st.SaveSpec(feature.ID, scope.srID, scope.content, true); err != nil {
			return err
		}
	}
	rel := &model.Release{
		FeatureID: feature.ID, Version: "v1.0.0",
		ReleaseNote:  "Feature: 对公账户余额查询 发布 v1.0.0。余额查询接口上线，缓存 300s，支付成功即时失效。",
		RollbackNote: "恢复上一版本；按发布单反向执行。",
		Status:       "archived",
	}
	if err := st.CreateRelease(rel); err != nil {
		return err
	}
	// Archive exactly like the engine's B4 trigger: one frozen_spec record per shard off
	// LatestFrozenSpecShards. The shard record goes through save+index; the legacy NULL-group
	// record is a raw insert (no vector index write) so it stays indexed_at NULL.
	frozen, err := st.LatestFrozenSpecShards(feature.ID)
	if err != nil {
		return err
	}
	for i := range frozen {
		sh := frozen[i]
		srcID := int64(0) // legacy feature-level NULL shard archives under identity 0
		if sh.SystemRequirementID != nil {
			srcID = *sh.SystemRequirementID
		}
		rec := &model.KnowledgeRecord{
			SourceType: "frozen_spec", SourceID: srcID, FeatureID: feature.ID,
			Title:       fmt.Sprintf("[%s] spec 冻结 v%d", feature.Title, sh.Version),
			Content:     sh.Content,
			Checksum:    contentChecksum(sh.Content),
			EmbedderVer: store.LocalEmbedderVersion,
		}
		if srcID == 0 {
			if err := st.DB().Create(rec).Error; err != nil {
				return err
			}
			continue
		}
		if err := saveAndIndexKnowledge(st, rec); err != nil {
			return err
		}
	}
	// Release package record, mirroring the engine's B8 trigger content format.
	relContent := rel.ReleaseNote + "\n\n" + rel.RollbackNote + "\n\n## 用例执行\n- 通过 0\n- 失败 0\n"
	relRec := &model.KnowledgeRecord{
		SourceType: "release_pkg", SourceID: rel.ID, FeatureID: feature.ID,
		Title:       fmt.Sprintf("[%s] 发布 %s", feature.Title, rel.Version),
		Content:     relContent,
		Checksum:    contentChecksum(relContent),
		EmbedderVer: store.LocalEmbedderVersion,
	}
	if err := saveAndIndexKnowledge(st, relRec); err != nil {
		return err
	}
	logx.L().Info(fmt.Sprintf("demo: 项目=%d 服务=%d API=%d 用户=%d feature=%d run=%d", project.ID, len(services), len(apis), len(users), feature.ID, run.ID))
	return nil
}

// contentChecksum mirrors the engine archive checksum: hex(sha256(content)).
func contentChecksum(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// saveAndIndexKnowledge persists one knowledge record (idempotent on the dedupe triple) and, when a
// new row was created, writes it into the vector index. Index failures are warn-only: indexed_at
// stays NULL and the compensation sweep retries — mirroring the engine's saveAndIndexKnowledge.
func saveAndIndexKnowledge(st *store.Store, rec *model.KnowledgeRecord) error {
	created, err := st.SaveKnowledgeRecord(rec)
	if err != nil || !created {
		return err
	}
	if err := st.IndexKnowledgeRecord(rec); err != nil {
		logx.L().Warn(fmt.Sprintf("demo: 归档索引写入告警 (record %d): %v", rec.ID, err))
	}
	return nil
}

// initGit 把演示目录初始化为 git 仓库并提交一次（让 HEAD/diff 可用）。
func initGit(dir, name string) {
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		return
	}
	wt, err := repo.Worktree()
	if err != nil {
		return
	}
	files := []string{"go.mod", "README.md", "cmd/" + name + "/main.go"}
	for _, f := range files {
		if _, err := wt.Add(f); err != nil {
			return
		}
	}
	_, _ = wt.Commit("init: "+name+" 演示桩", &git.CommitOptions{
		Author: &object.Signature{Name: "Jiade Demo", Email: "demo@jiade.local"},
	})
}
