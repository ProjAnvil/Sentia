// Package demo 预置 Jiade 银行微缩系统演示数据（PRD 生态映射：Jiade 开箱演示）。
// 生成 7 个微服务示例仓库（含分层源码桩，供感知索引）、API、数据库（可 DDL 快照）、缓存设计、
// SCV 格式四件套知识库（生产同款 sense.KBDocs 管道生成）、枚举/库表设计物料（AI 草稿+人工确认态）、
// 一组用户和一个带 PRD 的 feature（workflow 已跑到 B1 gate）。
package demo

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"path/filepath"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	_ "github.com/ncruces/go-sqlite3/driver"

	"sentia/internal/knotapi"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/sense"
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
	// volume pass (2026-11-19)：加厚种子的承接账号——新分片指派给王开发而非开发组长
	// （implementation 页/kanban mine=1 的 dev 视角契约钉死在 showcase 三分片），陈测试承接缺陷注册与评论。
	{"dev2@jiade.demo", "王开发", "demo123", "development"},
	{"qa2@jiade.demo", "陈测试", "demo123", "testing"},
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

// serviceFiles: per-service layered source stubs (cmd + internal/{domain,service}) so the
// perception four-piece (SUMMARY 目录概览 / ARCHITECTURE 入口与模块) carries real banking
// structure instead of a bare main.go. Paths are slash-form; contents stay compilable stubs.
var serviceFiles = map[string][][2]string{
	"core-banking": {
		{"internal/domain/account.go", "package domain\n\n// Account 活期账户：余额快照 + 可用额 = 余额 - 冻结。\ntype Account struct {\n\tID         int64\n\tCustomerID string\n\tCurrency   string\n\tBalance    int64\n}\n"},
		{"internal/domain/ledger.go", "package domain\n\n// LedgerEntry 复式记账分录（借贷双向），冲正写反向分录。\ntype LedgerEntry struct {\n\tID        int64\n\tAccountID int64\n\tAmount    int64\n\tDirection string // DEBIT | CREDIT\n}\n"},
		{"internal/domain/hold.go", "package domain\n\n// Hold 资金冻结：place → capture（扣账）/ release（解冻）。\ntype Hold struct {\n\tID        int64\n\tAccountID int64\n\tAmount    int64\n\tStatus    string // placed | captured | released\n}\n"},
		{"internal/service/posting.go", "package service\n\n// PostingService 过账：事务内写 ledger_entries 并更新 accounts 余额；冲正走反向分录。\ntype PostingService struct{}\n"},
		{"internal/service/balance_query.go", "package service\n\n// BalanceQueryService 余额查询：accounts + holds 聚合可用余额，供网关与 payment 调用。\ntype BalanceQueryService struct{}\n"},
	},
	"customer": {
		{"internal/domain/customer.go", "package domain\n\n// Customer 客户主档：KYC 状态与证件信息。\ntype Customer struct {\n\tID         int64\n\tName       string\n\tIDCard     string\n\tKYCStatus  string // pending | approved | rejected\n}\n"},
		{"internal/service/kyc.go", "package service\n\n// KYCService 材料提交与核验流转。\ntype KYCService struct{}\n"},
		{"internal/service/customer_reader.go", "package service\n\n// CustomerReader gRPC 只读查询：供 core-banking/payment/risk 等下游消费。\ntype CustomerReader struct{}\n"},
	},
	"payment": {
		{"internal/domain/payment.go", "package domain\n\n// Payment 支付单：saga 前向（创建→授权→扣账）+ 补偿（冲正）。\ntype Payment struct {\n\tID          int64\n\tFromAccount int64\n\tToAccount   int64\n\tAmount      int64\n\tStatus      string // created | authorized | captured | failed | reversed\n\tIdemKey     string\n}\n"},
		{"internal/domain/merchant.go", "package domain\n\n// Merchant 收单商户（MCC 分类）。\ntype Merchant struct {\n\tID   int64\n\tName string\n\tMCC  string\n}\n"},
		{"internal/service/saga.go", "package service\n\n// SagaEngine durable 支付工作流：bank.commands 前向，失败走 core 冲正补偿。\ntype SagaEngine struct{}\n"},
		{"internal/service/authorize.go", "package service\n\n// AuthorizeHandler 消费 risk 授权结果（bank.events risk.*）推进支付状态。\ntype AuthorizeHandler struct{}\n"},
		{"internal/service/reconciliation.go", "package service\n\n// ReconciliationService 对账：渠道订单 × 账务流水核对，差异打标与补单。\ntype ReconciliationService struct{}\n"},
	},
	"risk": {
		{"internal/domain/rule.go", "package domain\n\n// RiskRule 风控规则（表达式引擎）。\ntype RiskRule struct {\n\tID      int64\n\tName    string\n\tExpr    string\n\tEnabled bool\n}\n"},
		{"internal/service/scoring.go", "package service\n\n// ScoringService 实时评分：规则命中 + 黑名单，供贷款/支付 RPC 调用，结果落 authorizations。\ntype ScoringService struct{}\n"},
		{"internal/service/authorization.go", "package service\n\n// AuthorizationService 支付授权：approve / void，事件回写 payment。\ntype AuthorizationService struct{}\n"},
	},
	"loan": {
		{"internal/domain/loan.go", "package domain\n\n// Loan 借据：本金、状态机（放款→ active → overdue/settled）。\ntype Loan struct {\n\tID         int64\n\tCustomerID string\n\tPrincipal  int64\n\tStatus     string\n}\n"},
		{"internal/domain/repayment.go", "package domain\n\n// Repayment 还款计划（到期日与金额）。\ntype Repayment struct {\n\tID     int64\n\tLoanID int64\n\tAmount int64\n\tDueAt string\n}\n"},
		{"internal/service/approval.go", "package service\n\n// ApprovalService 贷款审批：调用风控评分后落审批结论。\ntype ApprovalService struct{}\n"},
		{"internal/service/overdue.go", "package service\n\n// OverdueService 逾期日批：按到期日扫描借据，M1/M3 分级产出提醒指令。\ntype OverdueService struct{}\n"},
	},
	"reward": {
		{"internal/domain/points.go", "package domain\n\n// PointsAccount 积分账户（事件驱动累加）。\ntype PointsAccount struct {\n\tCustomerID string\n\tBalance    int64\n}\n"},
		{"internal/service/earning.go", "package service\n\n// EarningService 消费 bank.events payment.completed 发放积分/券。\ntype EarningService struct{}\n"},
	},
	"wealth": {
		{"internal/domain/holding.go", "package domain\n\n// Holding 持仓（产品 × 份额，净值日终重估）。\ntype Holding struct {\n\tID         int64\n\tCustomerID string\n\tProductID  string\n\tUnits      float64\n}\n"},
		{"internal/service/order.go", "package service\n\n// OrderService 申赎订单：T+1 确认，收益日终结算。\ntype OrderService struct{}\n"},
		{"internal/service/pricing.go", "package service\n\n// PricingService 净值定价与收益聚合：昨日/本周/本月口径，日终重估后刷新缓存。\ntype PricingService struct{}\n"},
	},
}

// Seed 写入演示数据并启动示例 feature 的 workflow。
func Seed(st *store.Store, eng *workflow.Engine, vault *secrets.Vault, dataDir string) error {
	repoDir := filepath.Join(dataDir, "demo-repos")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		return err
	}
	// 1. 项目与迭代（volume pass：双 sprint——A 已收尾（10-26~11-08），B 进行中（11-16~11-29））
	project := &model.Project{Name: "Jiade 银行微缩系统", Description: "预置 7 微服务银行系统，演示 Sentia 感知一家公司", GroupName: "development"}
	if err := st.CreateProject(project); err != nil {
		return err
	}
	sprint := &model.Sprint{ProjectID: project.ID, Name: "迭代 1 · 支付账务基线", StartDate: "2026-10-26", EndDate: "2026-11-08"}
	if err := st.CreateSprint(sprint); err != nil {
		return err
	}
	sprintB := &model.Sprint{ProjectID: project.ID, Name: "迭代 2 · 财富信贷与体验", StartDate: "2026-11-16", EndDate: "2026-11-29"}
	if err := st.CreateSprint(sprintB); err != nil {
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
		"dev2@jiade.demo": "member", "qa2@jiade.demo": "member",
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
	// 3. 7 个微服务仓库（本地演示目录 + 分层桩代码）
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
		for _, f := range serviceFiles[svc.Name] {
			path := filepath.Join(dir, filepath.FromSlash(f[0]))
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			_ = os.WriteFile(path, []byte(f[1]), 0o644)
		}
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
	// 3.6 感知索引（SCV 格式四件套知识库）：每个演示库走生产同款管道——文件索引落 repo_files，
	// sense.KBDocs 生成 README/SUMMARY/ARCHITECTURE/FILE_INDEX 落 kb_docs 并入向量索引。
	// 演示知识库即真实感知产物；B2 系统解析的 kbExcerpt 消费同一份内容。
	for _, svc := range services {
		repo, err := st.GetRepo(repoIDs[svc.Name])
		if err != nil {
			return err
		}
		files := walkRepoFiles(filepath.Join(repoDir, svc.Name), repo.ID)
		if err := st.ReplaceRepoFiles(repo.ID, files); err != nil {
			return err
		}
		for kind, content := range sense.KBDocs(repo, files) {
			if err := st.SaveKBDoc(repo.ID, kind, content); err != nil {
				return err
			}
			st.IndexEntity(store.ChunkSource{EntityType: "kb", EntityID: fnvKB(repo.ID, kind),
				Title: fmt.Sprintf("KB %s: %s", kind, repo.Name), Text: content})
		}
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
	dbIDs := map[string]int64{}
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
		dbIDs[d.Repo] = db.ID
	}
	// 5.5 设计物料 v2（枚举/库表）：AI 感知产出的草稿经人工确认后的存量——大多数
	// confirmed/ai（列名与上方 DDL 快照同源），loan 的两组留 draft 演示「确认/拒绝」流转。
	enumSeeds := []struct {
		Repo, Code, Name, Desc, Values string
		Confirmed                      bool
	}{
		{"core-banking", "account_status", "账户状态", "活期账户生命周期", `{"ACTIVE": 1, "FROZEN": 2, "CLOSED": 3}`, true},
		{"core-banking", "currency", "币种", "ISO 4217 数字代码，PRD 要求 CNY/USD/HKD 起步可扩展", `{"CNY": 156, "USD": 840, "HKD": 344}`, true},
		{"payment", "payment_status", "支付状态", "saga 前向 + 补偿的状态机", `{"CREATED": 1, "AUTHORIZED": 2, "CAPTURED": 3, "FAILED": 4, "REVERSED": 5}`, true},
		{"customer", "kyc_status", "KYC 状态", "材料提交后的核验流转", `{"PENDING": 0, "APPROVED": 1, "REJECTED": 2}`, true},
		{"risk", "risk_decision", "风控决策", "授权引擎三态结论", `{"APPROVE": 1, "REVIEW": 2, "REJECT": 3}`, true},
		{"loan", "loan_status", "借据状态", "放款到结清的状态机（草稿：逾期细分子状态待定）", `{"DISBURSING": 1, "ACTIVE": 2, "OVERDUE": 3, "SETTLED": 4, "WRITTEN_OFF": 5}`, false},
	}
	for _, e := range enumSeeds {
		row := &model.EnumDesign{RepoID: repoIDs[e.Repo], ProjectID: project.ID, Code: e.Code,
			Name: e.Name, Description: e.Desc, ValuesJSON: e.Values, Source: "ai"}
		if e.Confirmed {
			row.Status = "confirmed"
			if err := st.CreateDesign(store.DesignKindEnum, row); err != nil {
				return err
			}
		} else if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, row); err != nil {
			return err
		}
	}
	dbDesignSeeds := []struct {
		Repo, Name, Desc, Tables string
		Confirmed                bool
	}{
		{"core-banking", "core_db", "核心账务库：账户/分录/冻结", `{"accounts": {"columns": ["id", "customer_id", "currency", "balance"], "primary_key": "id", "note": "余额快照，可用额需减 holds"}, "ledger_entries": {"columns": ["id", "account_id", "amount", "direction", "created_at"], "primary_key": "id", "note": "复式记账，冲正写反向分录"}, "holds": {"columns": ["id", "account_id", "amount", "status"], "primary_key": "id", "note": "placed → captured/released"}}`, true},
		{"customer", "cust_db", "客户中心库：主档与账户关系", `{"customers": {"columns": ["id", "name", "id_card", "kyc_status"], "primary_key": "id"}, "account_relations": {"columns": ["customer_id", "account_id"], "primary_key": "customer_id,account_id"}}`, true},
		{"payment", "pay_db", "支付库：支付单/商户/saga", `{"payments": {"columns": ["id", "from_account", "to_account", "amount", "status", "idem_key"], "primary_key": "id", "unique": ["idem_key"], "note": "幂等键防重"}, "merchants": {"columns": ["id", "name", "mcc"], "primary_key": "id"}, "saga_states": {"columns": ["payment_id", "step", "state"], "primary_key": "payment_id,step", "note": "durable 工作流游标"}}`, true},
		{"risk", "risk_db", "风控库：规则/黑名单/授权", `{"risk_rules": {"columns": ["id", "name", "expr", "enabled"], "primary_key": "id"}, "blacklist": {"columns": ["id_card", "level"], "primary_key": "id_card"}, "authorizations": {"columns": ["id", "payment_id", "decision"], "primary_key": "id"}}`, true},
		{"loan", "loan_db", "信贷库：借据/还款（草稿：逾期表拆分待评审）", `{"loans": {"columns": ["id", "customer_id", "principal", "status"], "primary_key": "id"}, "repayments": {"columns": ["id", "loan_id", "amount", "due_date"], "primary_key": "id"}}`, false},
		{"reward", "reward_db", "权益库：积分账户", `{"points_accounts": {"columns": ["customer_id", "balance"], "primary_key": "customer_id", "note": "事件驱动累加"}}`, false},
		{"wealth", "wealth_db", "财富库：持仓", `{"holdings": {"columns": ["id", "customer_id", "product_id", "units"], "primary_key": "id", "note": "净值日终重估"}}`, true},
	}
	for _, d := range dbDesignSeeds {
		row := &model.DatabaseDesign{RepoID: repoIDs[d.Repo], DatabaseID: dbIDs[d.Repo], Name: d.Name,
			Description: d.Desc, TablesJSON: d.Tables, Source: "ai"}
		if d.Confirmed {
			row.Status = "confirmed"
			if err := st.CreateDesign(store.DesignKindDatabase, row); err != nil {
				return err
			}
		} else if _, _, err := st.UpsertDesignDraft(store.DesignKindDatabase, row); err != nil {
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
	// shard on core-banking, its frozen spec, one archived release, and two knowledge records —
	// the frozen_spec goes through SaveKnowledgeRecord + IndexKnowledgeRecord (the production vec0
	// binary backfills indexed_at and the chatbot retrieval e2e asserts the archive chunk), while
	// the release_pkg is inserted raw so it stays indexed_at NULL: the pending row the e2e
	// compensation sweep consumes.
	sr := &model.SystemRequirement{
		FeatureID: feature.ID, RepoID: repoIDs["core-banking"], RequirementID: 0,
		Title:       "余额查询与缓存失效",
		Description: "core-banking 提供按账户 ID 的余额查询接口；支付落账成功后失效 core:balance 缓存。",
		SortOrder:   1, CreatedBy: "demo",
	}
	if err := st.CreateSystemRequirement(sr); err != nil {
		return err
	}
	shardSpec := `# core-banking 分片：余额查询与缓存失效

## 接口
- GET /api/v1/accounts/{id}/balance：返回 balance/currency，P99 < 200ms。

## 缓存
- key：core:balance:{account_id}，TTL 300s，string+json。
- 支付落账成功后删除该 key（saga 补偿顺序：先落账后删 key）。

## 数据
- accounts：余额快照来源；ledger_entries 复式记账；holds 冻结扣减可用余额。`
	// SaveSpec(freeze=true) freezes prior versions in the shard and lands the new row as the next
	// draft, so the shard is seeded as a frozen v1 followed by a newer draft v2 (the regenerate-at-gate
	// flow): the frozen history coexists with a newer draft row.
	if _, err := st.SaveSpec(feature.ID, sr.ID, shardSpec, false); err != nil {
		return err
	}
	if _, err := st.SaveSpec(feature.ID, sr.ID, shardSpec, true); err != nil {
		return err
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
	// LatestFrozenSpecShards, save+index (the chatbot retrieval e2e asserts the archive chunk).
	frozen, err := st.LatestFrozenSpecShards(feature.ID)
	if err != nil {
		return err
	}
	for i := range frozen {
		sh := frozen[i]
		rec := &model.KnowledgeRecord{
			SourceType: "frozen_spec", SourceID: sh.SystemRequirementID, FeatureID: feature.ID,
			Title:       fmt.Sprintf("[%s] spec 冻结 v%d", feature.Title, sh.Version),
			Content:     sh.Content,
			Checksum:    contentChecksum(sh.Content),
			EmbedderVer: store.LocalEmbedderVersion,
		}
		if err := saveAndIndexKnowledge(st, rec); err != nil {
			return err
		}
	}
	// Release package record, mirroring the engine's B8 trigger content format. A raw insert
	// (no vector index write) keeps indexed_at NULL — the pending row the e2e compensation
	// sweep consumes.
	relContent := rel.ReleaseNote + "\n\n" + rel.RollbackNote + "\n\n## 用例执行\n- 通过 0\n- 失败 0\n"
	relRec := &model.KnowledgeRecord{
		SourceType: "release_pkg", SourceID: rel.ID, FeatureID: feature.ID,
		Title:       fmt.Sprintf("[%s] 发布 %s", feature.Title, rel.Version),
		Content:     relContent,
		Checksum:    contentChecksum(relContent),
		EmbedderVer: store.LocalEmbedderVersion,
	}
	if err := st.DB().Create(relRec).Error; err != nil {
		return err
	}
	// 9. Showcase (2026-11-18 ruling): a SECOND feature whose workflow ran the whole
	// B1..B8 chain to completion — every stage carries real artifacts so the workflows
	// page's stage drawer shows concrete content at each step. Fabricated with direct
	// store primitives (same spirit as the archive prerequisite above): the run's eight
	// nodes land done with engine-shaped OutputJSON, gates carry decisions, the feature
	// ends released. The live demo run above stays untouched (B1 waiting) so the pending/
	// gate e2e data contracts hold.
	if err := seedCompletedShowcase(st, project.ID, sprint.ID, repoIDs); err != nil {
		return err
	}
	// 9.1 The in-flight main feature moves to sprint B (volume narrative: 迭代 2 picked up
	// the parked balance-query work); the two finished features stay in sprint A.
	if err := st.DB().Model(&model.Feature{}).Where("id = ?", feature.ID).Update("iteration_id", sprintB.ID).Error; err != nil {
		return err
	}
	// 10. Volume pass (2026-11-19-demo-banking-fixture spec): two-phase sprint narrative,
	// full-column kanban boards and 5-10+ rows per sidebar page.
	if err := seedVolume(st, project.ID, sprint.ID, sprintB.ID, repoIDs, dbIDs); err != nil {
		return err
	}
	logx.L().Info(fmt.Sprintf("demo: 项目=%d 服务=%d API=%d 用户=%d feature=%d run=%d 知识库=%d组 设计物料=枚举%d+库表%d（另：加厚批次 features+%d 缺陷+%d API+%d）",
		project.ID, len(services), len(apis)+len(volAPIs), len(users), feature.ID, run.ID, len(services),
		len(enumSeeds)+3, len(dbDesignSeeds)+2, len(volFeatures), len(volDefects), len(volAPIs)))
	return nil
}

// seedCompletedShowcase fabricates the fully-completed workflow showcase feature (transfer-limit management).
func seedCompletedShowcase(st *store.Store, projectID, sprintID int64, repoIDs map[string]int64) error {
	prd := `# 行内转账限额管理

## 背景
个人客户行内转账单笔/日累计超限时需风控复核；当前限额校验逻辑散落在各服务，口径不一致。

## 需求
- 转账发起时校验单笔与日累计限额，超限自动转人工审核
- 限额参数按客户等级配置，变更次日生效`
	feature := &model.Feature{ProjectID: projectID, Title: "行内转账限额管理", Description: prd, IterationID: sprintID, CreatedBy: "demo"}
	if err := st.CreateFeature(feature); err != nil {
		return err
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: feature.ID, Title: "Feature: " + feature.Title, Text: feature.Title + "\n" + prd})

	// B1 (requirements analysis): two requirement entries.
	reqs := []model.Requirement{
		{FeatureID: feature.ID, Title: "转账限额校验", Description: "转账发起时校验单笔与日累计限额；超限不直接拒绝，转人工审核。", Ambiguity: ""},
		{FeatureID: feature.ID, Title: "限额参数配置", Description: "限额按客户等级（普通/金卡/私行）配置，变更次日生效。", Ambiguity: "客户等级与核心客户系统的等级字段是否同源待确认"},
	}
	for i := range reqs {
		reqs[i].CreatedAt = store.Now()
	}
	if err := st.ReplaceRequirements(feature.ID, reqs); err != nil {
		return err
	}
	// B2 (system resolution): entry x repo assignments (payment+risk take the transfer check, customer owns config).
	if err := st.SetRequirementRepos(reqs[0].ID, []model.RequirementRepo{
		{RequirementID: reqs[0].ID, RepoID: repoIDs["payment"], RepoName: "payment", Reason: "转账发起入口，落限额校验切面"},
		{RequirementID: reqs[0].ID, RepoID: repoIDs["risk"], RepoName: "risk", Reason: "超限转人工审核，风控工单落库"},
	}); err != nil {
		return err
	}
	if err := st.SetRequirementRepos(reqs[1].ID, []model.RequirementRepo{
		{RequirementID: reqs[1].ID, RepoID: repoIDs["customer"], RepoName: "customer", Reason: "客户等级来源；限额参数挂客户维度配置"},
	}); err != nil {
		return err
	}
	if err := st.SetFeatureRepos(feature.ID, []int64{repoIDs["payment"], repoIDs["risk"], repoIDs["customer"]}); err != nil {
		return err
	}

	// System-requirement shards (one per assignment).
	type shardDef struct {
		reqID  int64
		repoID int64
		title  string
		desc   string
		spec   string
		plan   string
	}
	shards := []shardDef{
		{reqs[0].ID, repoIDs["payment"], "转账限额校验", "payment 转账发起前校验单笔与日累计限额，超限转人工。",
			"# payment 分片：转账限额校验\n\n## 接口\n- POST /api/v1/transfers 前置校验 single_limit / daily_limit。\n\n## 数据\n- transfer_limits：客户等级 × 限额类型；当日累计取 transfers 聚合。",
			"# payment 分片计划\n\n- Phase 1：限额表迁移与种子数据\n- Phase 2：校验切面 + 超限转人工事件\n- Phase 3：单测与回归"},
		{reqs[0].ID, repoIDs["risk"], "超限人工审核", "risk 接收超限事件落审核工单，审批结果回写支付。",
			"# risk 分片：超限人工审核\n\n## 流程\n- 消费 transfers.over_limit 事件 → 落 review_orders\n- 审批通过/拒绝后回调 payment 继续/终止。\n\n## 数据\n- review_orders、authorizations。",
			"# risk 分片计划\n\n- Phase 1：事件消费与工单落库\n- Phase 2：审批回调\n- Phase 3：对账用例"},
		{reqs[1].ID, repoIDs["customer"], "限额参数配置", "customer 提供客户等级与限额参数配置，变更次日生效。",
			"# customer 分片：限额参数配置\n\n## 接口\n- GET /api/v1/customers/{id}/limits\n- PUT /api/v1/customers/{id}/limits（次日生效）。\n\n## 数据\n- customers.kyc_level；customer_limits 快照表（生效日期）。",
			"# customer 分片计划\n\n- Phase 1：参数表与生效日期语义\n- Phase 2：配置接口 + 变更审计\n- Phase 3：缓存失效"},
	}
	// Implementation-page fixture: the dev lead (dev@jiade.demo) owns the showcase shards —
	// keyed by user id (2026-11-19 ruling).
	devLead, derr := st.GetUserByEmail("dev@jiade.demo")
	var devLeadID int64
	if derr == nil {
		devLeadID = devLead.ID
	}
	srIDs := make([]int64, len(shards))
	for i, d := range shards {
		sr := &model.SystemRequirement{
			FeatureID: feature.ID, RepoID: d.repoID, RequirementID: d.reqID,
			Title: d.title, Description: d.desc, SortOrder: i + 1, CreatedBy: "demo",
			AssigneeID: devLeadID,
		}
		if err := st.CreateSystemRequirement(sr); err != nil {
			return err
		}
		srIDs[i] = sr.ID
	}

	// B3 (code survey): exploration report.
	report := "# 探索报告：行内转账限额管理\n\n- payment：transfers 表已有 amount/status；无限额表，需新增。\n- risk：review_orders 缺事件消费入口；authorizations 可复用。\n- customer：kyc_level 已有；限额配置需快照表支持次日生效。\n- 接口变更：payment +1（校验切面内部）、customer +2。"
	if err := st.SaveExplorationReport(feature.ID, report); err != nil {
		return err
	}

	// B4/B5: frozen v1 + draft v2 per shard (regenerate-at-gate history).
	for i, d := range shards {
		if _, err := st.SaveSpec(feature.ID, srIDs[i], d.spec, false); err != nil {
			return err
		}
		if _, err := st.SaveSpec(feature.ID, srIDs[i], d.spec, true); err != nil {
			return err
		}
		if _, err := st.SavePlan(feature.ID, srIDs[i], d.plan); err != nil {
			return err
		}
	}

	// B6: test cases per shard with results.
	cases := []model.TestCase{
		{FeatureID: feature.ID, RequirementID: reqs[0].ID, SystemRequirementID: srIDs[0], Title: "[P1][US1] 转账限额校验 — 单笔未超限放行", Preconditions: "Given 客户单笔限额 50 万", Steps: "When 转账 30 万", Expected: "Then 转账正常发起", EnvRuntime: "预发", Result: "pass"},
		{FeatureID: feature.ID, RequirementID: reqs[0].ID, SystemRequirementID: srIDs[0], Title: "[P2][US1] 转账限额校验 — 单笔超限转人工", Preconditions: "Given 客户单笔限额 50 万", Steps: "When 转账 60 万", Expected: "Then 生成人工审核工单，支付挂起", EnvRuntime: "预发", Result: "pass"},
		{FeatureID: feature.ID, RequirementID: reqs[0].ID, SystemRequirementID: srIDs[1], Title: "[P1][US1] 超限人工审核 — 拒绝后终止支付", Preconditions: "Given 存在待审核超限工单", Steps: "When 审核员拒绝", Expected: "Then 支付终止并通知客户", EnvRuntime: "预发", Result: "pass"},
		{FeatureID: feature.ID, RequirementID: reqs[1].ID, SystemRequirementID: srIDs[2], Title: "[P1][US2] 限额参数配置 — 变更次日生效", Preconditions: "Given 金卡客户日累计限额 100 万", Steps: "When 调整为 200 万当日转账", Expected: "Then 当日仍按 100 万校验，次日按 200 万", EnvRuntime: "预发", Result: "pass"},
		{FeatureID: feature.ID, RequirementID: reqs[1].ID, SystemRequirementID: srIDs[2], Title: "[P2][US2] 限额参数配置 — 等级缺失回退默认", Preconditions: "Given 客户等级字段为空", Steps: "When 查询限额", Expected: "Then 回退普通客户默认限额并告警", EnvRuntime: "预发", Result: ""},
	}
	for i := range cases {
		if err := st.CreateTestCase(&cases[i]); err != nil {
			return err
		}
	}

	// B7: acceptance report.
	acceptance := "# 验收报告：系统需求 × 用例矩阵\n\n## 微服务 payment\n### 转账限额校验\n2/2 通过\n## 微服务 risk\n### 超限人工审核\n1/1 通过\n## 微服务 customer\n### 限额参数配置\n1/2（等级缺失回退待执行）\n\n未覆盖系统需求数：0"
	if err := st.SaveAcceptanceReport(feature.ID, acceptance); err != nil {
		return err
	}

	// B8: archived release.
	rel := &model.Release{
		FeatureID: feature.ID, Version: "v1.1.0",
		ReleaseNote:  "Feature: 行内转账限额管理 发布 v1.1.0。限额校验上线，超限转人工，参数按客户等级配置次日生效。",
		RollbackNote: "回滚切面开关 limit_check_enabled；工单数据保留。",
		Status:       "archived",
	}
	if err := st.CreateRelease(rel); err != nil {
		return err
	}

	// Run: all eight nodes done with engine-shaped outputs, gate decisions recorded.
	run, err := st.CreateRun(feature.ID, 0, "demo")
	if err != nil {
		return err
	}
	nodeOutputs := []struct {
		node   string
		output string
	}{
		{"B1", fmt.Sprintf(`{"requirement_count":%d}`, len(reqs))},
		{"B2", fmt.Sprintf(`{"requirement_count":%d}`, len(reqs))},
		{"B3", fmt.Sprintf(`{"report_chars":%d}`, len(report))},
		{"B4", fmt.Sprintf(`{"sharded":true,"specs":[{"system_requirement_id":%d,"repo_id":%d,"spec_version":2},{"system_requirement_id":%d,"repo_id":%d,"spec_version":2},{"system_requirement_id":%d,"repo_id":%d,"spec_version":2}],"template":"Spec Default","template_version":1}`,
			srIDs[0], repoIDs["payment"], srIDs[1], repoIDs["risk"], srIDs[2], repoIDs["customer"])},
		{"B5", fmt.Sprintf(`{"sharded":true,"plans":[{"system_requirement_id":%d,"repo_id":%d,"plan_version":1},{"system_requirement_id":%d,"repo_id":%d,"plan_version":1},{"system_requirement_id":%d,"repo_id":%d,"plan_version":1}],"template":"Plan Default","template_version":1}`,
			srIDs[0], repoIDs["payment"], srIDs[1], repoIDs["risk"], srIDs[2], repoIDs["customer"])},
		{"B6", fmt.Sprintf(`{"case_count":%d,"sharded":true,"template":"Testcase Default","template_version":1}`, len(cases))},
		{"B7", `{"uncovered":0,"system_requirement_count":3}`},
		{"B8", fmt.Sprintf(`{"release_version":"v1.1.0","release_id":%d}`, rel.ID)},
	}
	for _, n := range nodeOutputs {
		// Each stage walks waiting_gate → approved (DecideGate requires the waiting state
		// and lands done + gate comment), then the engine-shaped output snapshot rides the
		// done row (SetNodeStatus touches status/output/error only, comment survives).
		if _, err := st.SetNodeStatus(run.ID, n.node, "waiting_gate", "", ""); err != nil {
			return err
		}
		if err := st.DecideGate(run.ID, n.node, true, "demo 预置：通过", "demo", 1, ""); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, n.node, "done", n.output, ""); err != nil {
			return err
		}
	}
	if err := st.SetRunStatus(run.ID, "done", ""); err != nil {
		return err
	}
	// Feature ends released (the B8 publish state).
	for _, to := range []string{"specified", "planned", "in_test", "accepted", "released"} {
		if err := st.AdvanceFeature(feature.ID, to, "demo", 1); err != nil {
			return err
		}
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: feature.ID,
		Title: "Feature: " + feature.Title, Text: feature.Title + "\n" + prd})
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
	if _, err := wt.Add("."); err != nil {
		return
	}
	_, _ = wt.Commit("init: "+name+" 演示桩", &git.CommitOptions{
		Author: &object.Signature{Name: "Jiade Demo", Email: "demo@jiade.local"},
	})
}

// walkRepoFiles collects the file index for one demo repo (path/size/content-hash),
// mirroring the production scan walk (.git skipped; small files hashed by content).
func walkRepoFiles(root string, repoID int64) []model.RepoFile {
	files := []model.RepoFile{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		h := sha256.New()
		if info.Size() < 2<<20 {
			if b, rerr := os.ReadFile(p); rerr == nil {
				h.Write(b)
			} else {
				h.Write([]byte(rel))
			}
		} else {
			h.Write([]byte(rel))
		}
		files = append(files, model.RepoFile{
			RepoID: repoID, Path: filepath.ToSlash(rel), Size: info.Size(),
			ContentHash: hex.EncodeToString(h.Sum(nil))[:8],
		})
		return nil
	})
	return files
}

// fnvKB mirrors the server's kb entity-ID derivation (repo_id × kind) so demo KB
// chunks land on the same identity the production scan path writes.
func fnvKB(repoID int64, kind string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(fmt.Sprintf("%d:%s", repoID, kind)))
	return int64(h.Sum64() % (1 << 62))
}
