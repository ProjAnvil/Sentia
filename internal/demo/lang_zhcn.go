// lang_zhcn.go: the Simplified-Chinese seed bundle (--lang=zhcn). Content moved
// verbatim from the pre-i18n fixture (demo.go/volume.go, 2026-11-19 volume pass)
// with one deliberate change: the eight demo accounts carry real personal names
// instead of role titles (2026-11-19 ruling — hardcoded real people, no random
// generation). Emails/passwords/groups are language-neutral and shared.
package demo

var zhCN = &seedContent{
	adminName:   "系统管理员",
	projectName: "Jiade 银行微缩系统",
	projectDesc: "预置 7 微服务银行系统，演示 Sentia 感知一家公司",
	sprintAName: "版本规划 1 · 支付账务基线",
	sprintBName: "版本规划 2 · 财富信贷与体验",

	users: []userSeed{
		{Email: "pm@jiade.demo", Name: "林晓岚", Pass: "demo123", Group: "product"},
		{Email: "dev@jiade.demo", Name: "周明远", Pass: "demo123", Group: "development"},
		{Email: "qa@jiade.demo", Name: "吴倩文", Pass: "demo123", Group: "testing"},
		{Email: "ops@jiade.demo", Name: "郑凯", Pass: "demo123", Group: "operations"},
		{Email: "arch@jiade.demo", Name: "沈立群", Pass: "demo123", Group: "architect"},
		// sidebar IA section 3/D4: the project_admin group (project management) holds material:write:
		// It is the only non-admin role that can see the material management group; the e2e material visibility assertions depend on this user.
		{Email: "padmin@jiade.demo", Name: "方雨桐", Pass: "demo123", Group: "project_admin"},
		// volume pass account assignment: new shards go to Wang Haoran instead of Zhou Mingyuan (implementation page / kanban mine=1
		// dev-view contract pinned to the three showcase shards); Chen Siyuan takes defect registration and comments.
		{Email: "dev2@jiade.demo", Name: "王浩然", Pass: "demo123", Group: "development"},
		{Email: "qa2@jiade.demo", Name: "陈思远", Pass: "demo123", Group: "testing"},
	},

	services: []serviceSeed{
		{"core-banking", "核心账务：活期/定存、复式记账、余额、过账/冲正、资金冻结（hold/place/release/capture）"},
		{"customer", "客户中心：客户信息、账户关系、KYC、gRPC 查询服务"},
		{"payment", "支付：转账、商户、消费、durable 支付工作流引擎（saga 前向+补偿）"},
		{"reward", "权益：积分、优惠券、活动"},
		{"risk", "风控：规则、事件、黑名单、支付授权（authorize/void）"},
		{"loan", "信贷：借据、还款、逾期、余额快照"},
		{"wealth", "财富：产品、净值、持仓、订单、收益"},
	},

	serviceCalls: []callSeed{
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
	},

	serviceFiles: map[string][][2]string{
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
			{"internal/domain/repayment.go", "package domain\n\n// Repayment 还款计划（到期日与金额）。\ntype Repayment struct {\n\tID     int64\n\tLoanID int64\n\tAmount int64\n\tDueAt  string\n}\n"},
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
	},

	stubNote:      "（Jiade 演示桩代码）",
	gitCommitNote: "演示桩",

	apis: []apiSeed{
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
	},

	redisKeys: []redisSeed{
		{"core-banking", "core:balance:{account_id}", "300s", "string", "json", "余额缓存，支付/查询共用"},
		{"core-banking", "core:hold:{account_id}", "-1", "string", "json", "冻结标记"},
		{"payment", "pay:idemp:{order_no}", "24h", "string", "json", "支付幂等键"},
		{"risk", "risk:score:{customer_id}", "600s", "hash", "json", "评分缓存"},
		{"loan", "loan:limit:{customer_id}", "3600s", "string", "json", "贷款额度缓存"},
	},

	enums: []enumSeed{
		{"core-banking", "account_status", "账户状态", "活期账户生命周期", `{"ACTIVE": 1, "FROZEN": 2, "CLOSED": 3}`, true},
		{"core-banking", "currency", "币种", "ISO 4217 数字代码，PRD 要求 CNY/USD/HKD 起步可扩展", `{"CNY": 156, "USD": 840, "HKD": 344}`, true},
		{"payment", "payment_status", "支付状态", "saga 前向 + 补偿的状态机", `{"CREATED": 1, "AUTHORIZED": 2, "CAPTURED": 3, "FAILED": 4, "REVERSED": 5}`, true},
		{"customer", "kyc_status", "KYC 状态", "材料提交后的核验流转", `{"PENDING": 0, "APPROVED": 1, "REJECTED": 2}`, true},
		{"risk", "risk_decision", "风控决策", "授权引擎三态结论", `{"APPROVE": 1, "REVIEW": 2, "REJECT": 3}`, true},
		{"loan", "loan_status", "借据状态", "放款到结清的状态机（草稿：逾期细分子状态待定）", `{"DISBURSING": 1, "ACTIVE": 2, "OVERDUE": 3, "SETTLED": 4, "WRITTEN_OFF": 5}`, false},
	},

	dbDesigns: []dbDesignSeed{
		{"core-banking", "core_db", "核心账务库：账户/分录/冻结", `{"accounts": {"columns": ["id", "customer_id", "currency", "balance"], "primary_key": "id", "note": "余额快照，可用额需减 holds"}, "ledger_entries": {"columns": ["id", "account_id", "amount", "direction", "created_at"], "primary_key": "id", "note": "复式记账，冲正写反向分录"}, "holds": {"columns": ["id", "account_id", "amount", "status"], "primary_key": "id", "note": "placed → captured/released"}}`, true},
		{"customer", "cust_db", "客户中心库：主档与账户关系", `{"customers": {"columns": ["id", "name", "id_card", "kyc_status"], "primary_key": "id"}, "account_relations": {"columns": ["customer_id", "account_id"], "primary_key": "customer_id,account_id"}}`, true},
		{"payment", "pay_db", "支付库：支付单/商户/saga", `{"payments": {"columns": ["id", "from_account", "to_account", "amount", "status", "idem_key"], "primary_key": "id", "unique": ["idem_key"], "note": "幂等键防重"}, "merchants": {"columns": ["id", "name", "mcc"], "primary_key": "id"}, "saga_states": {"columns": ["payment_id", "step", "state"], "primary_key": "payment_id,step", "note": "durable 工作流游标"}}`, true},
		{"risk", "risk_db", "风控库：规则/黑名单/授权", `{"risk_rules": {"columns": ["id", "name", "expr", "enabled"], "primary_key": "id"}, "blacklist": {"columns": ["id_card", "level"], "primary_key": "id_card"}, "authorizations": {"columns": ["id", "payment_id", "decision"], "primary_key": "id"}}`, true},
		{"loan", "loan_db", "信贷库：借据/还款（草稿：逾期表拆分待评审）", `{"loans": {"columns": ["id", "customer_id", "principal", "status"], "primary_key": "id"}, "repayments": {"columns": ["id", "loan_id", "amount", "due_date"], "primary_key": "id"}}`, false},
		{"reward", "reward_db", "权益库：积分账户", `{"points_accounts": {"columns": ["customer_id", "balance"], "primary_key": "customer_id", "note": "事件驱动累加"}}`, false},
		{"wealth", "wealth_db", "财富库：持仓", `{"holdings": {"columns": ["id", "customer_id", "product_id", "units"], "primary_key": "id", "note": "净值日终重估"}}`, true},
	},

	mainTitle: "对公账户余额查询",
	mainPRD: `# 对公账户余额查询（PRD 示例）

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
- 支付后 1s 内余额刷新`,
	mainSRTitle: "余额查询与缓存失效",
	mainSRDesc:  "core-banking 提供按账户 ID 的余额查询接口；支付落账成功后失效 core:balance 缓存。",
	mainShardSpecV1: `# 系统需求规格：余额查询与缓存失效（core-banking）

**所属功能**：对公账户余额查询
**来源需求**：PRD「对公账户余额查询」§功能要求 1/2
**微服务**：core-banking
**文档状态**：定稿（v1）

## 1. 背景与目标

对公客户在网银与柜面查询实时余额，当前余额读路径直连账务库，缓存命中率低，
高峰期 P99 已接近 500ms。本系统需求将余额查询收敛为 core-banking 的标准读接口，
并引入短 TTL 缓存与支付落账联动失效，使 P99 稳定在 200ms 以内。

## 2. 用户场景

- US-1 作为对公客户，我在网银查看账户余额时，希望 1 秒内看到与账务一致的数字，以便安排当日资金头寸。
- US-2 作为柜员，我在为客户办理业务时查询余额，希望结果标注币种与冻结金额，避免口头换算出错。
- US-3 作为运维值班，我希望余额接口有独立监控与降级开关，缓存故障时能一键回源直查。

### 边界场景

- EC-1 支付落账与缓存删除之间存在至多 1s 窗口，期间读到旧余额属可接受语义（与 PRD 验收一致）。
- EC-2 多币种账户按账户主币种返回，不做跨币种折算。
- EC-3 账户被全额冻结（holds 覆盖余额）时仍返回余额与可用额两个字段，由调用方决定展示。

## 3. 功能需求

- FR-001 MUST 提供 GET /api/v1/accounts/{id}/balance，返回 balance、currency、available_balance、held_amount，P99 < 200ms。
- FR-002 MUST 余额读缓存 key 为 core:balance:{account_id}，TTL 300s，string+json 序列化。
- FR-003 MUST 支付 saga 落账成功后删除对应缓存 key（补偿顺序：先落账、后删 key，与复式记账事务同批提交删除指令）。
- FR-004 MUST 每次查询写审计日志（账户、渠道、耗时、命中标记），保留 180 天。
- FR-005 SHOULD 缓存组件故障时自动降级为直查账务库并告警，接口不整体不可用。
- FR-006 MUST 币种集合遵循 currency 枚举（CNY/USD/HKD 起步可扩展），未知币种账户返回 ENUM_INVALID。

### 关键实体

- accounts：余额快照来源（balance 为主账余额）。
- ledger_entries：复式记账流水，冲正写反向分录；余额以流水累计值与快照对账。
- holds：在途冻结，available_balance = balance - Σ placed 冻结额。

## 4. 接口契约

### GET /api/v1/accounts/{id}/balance

| 参数 | 位置 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- | --- |
| id | path | string | 是 | 账户号 |

响应（200）：

~~~json
{
  "account_id": "622200001111",
  "currency": "CNY",
  "balance": "1000000.00",
  "available_balance": "940000.00",
  "held_amount": "60000.00",
  "as_of": "2026-11-20T10:00:00Z"
}
~~~

错误码：ACCOUNT_NOT_FOUND（404）、ENUM_INVALID（422）。

## 5. 数据与缓存设计

| 缓存 key | TTL | 结构 | 失效触发 |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s | string(json) | 支付落账成功后主动删除 |

- 回源路径：accounts 快照 + holds 聚合，单账户 QPS 上限按 1000 设计（PRD 非功能）。
- 缓存删除失败时重试 3 次并落补偿队列，不阻塞 saga 主流程。

## 6. 验收标准

- SC-101 缓存命中与回源直查结果一致（含 available_balance 口径）。
- SC-102 支付成功后 1s 内余额刷新（旧值窗口 ≤1s）。
- SC-103 1000 QPS 压测下 P99 < 200ms，无降级。
- SC-104 每次查询可在审计日志检索到对应记录。

## 7. 假设与依赖

- 依赖 payment 的 saga 落账事件（先落账后失效的顺序约束）。
- 假设柜面与网银共用本接口，渠道差异由网关层补充请求头。
- TBD（沿自 PRD）：失效通道采用 binlog 推送还是双删，待架构评审；当前按同步删除+补偿实现。`,
	mainShardSpecV2: `# 系统需求规格：余额查询与缓存失效（core-banking）

**所属功能**：对公账户余额查询
**来源需求**：PRD「对公账户余额查询」§功能要求 1/2
**微服务**：core-banking
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后试点反馈三项修订——新增批量余额查询（FR-107）、
> TTL 引入随机抖动防雪崩（FR-102 调整）、审计日志增加渠道透传字段（FR-104 调整）。

## 1. 背景与目标

对公客户在网银与柜面查询实时余额，当前余额读路径直连账务库，缓存命中率低，
高峰期 P99 已接近 500ms。本系统需求将余额查询收敛为 core-banking 的标准读接口，
并引入短 TTL 缓存与支付落账联动失效，使 P99 稳定在 200ms 以内。

## 2. 用户场景

- US-1 作为对公客户，我在网银查看账户余额时，希望 1 秒内看到与账务一致的数字，以便安排当日资金头寸。
- US-2 作为柜员，我在为客户办理业务时查询余额，希望结果标注币种与冻结金额，避免口头换算出错。
- US-3 作为运维值班，我希望余额接口有独立监控与降级开关，缓存故障时能一键回源直查。
- US-4 作为财资客户经理，我在客户汇报前需要一次拉取客户名下多账户余额（新增，v2）。

### 边界场景

- EC-1 支付落账与缓存删除之间存在至多 1s 窗口，期间读到旧余额属可接受语义（与 PRD 验收一致）。
- EC-2 多币种账户按账户主币种返回，不做跨币种折算。
- EC-3 账户被全额冻结（holds 覆盖余额）时仍返回余额与可用额两个字段，由调用方决定展示。
- EC-4 批量查询单次上限 50 个账户，超限返回 VALIDATION_INVALID_PARAM（新增，v2）。

## 3. 功能需求

- FR-101 MUST 提供 GET /api/v1/accounts/{id}/balance，返回 balance、currency、available_balance、held_amount，P99 < 200ms。
- FR-102 MUST 余额读缓存 key 为 core:balance:{account_id}，TTL 300s±30s 随机抖动（v2：防集中过期雪崩），string+json 序列化。
- FR-103 MUST 支付 saga 落账成功后删除对应缓存 key（补偿顺序：先落账、后删 key，与复式记账事务同批提交删除指令）。
- FR-104 MUST 每次查询写审计日志（账户、渠道、耗时、命中标记、渠道透传号），保留 180 天。
- FR-105 SHOULD 缓存组件故障时自动降级为直查账务库并告警，接口不整体不可用。
- FR-106 MUST 币种集合遵循 currency 枚举（CNY/USD/HKD 起步可扩展），未知币种账户返回 ENUM_INVALID。
- FR-107 MUST 提供 POST /api/v1/accounts/balances:batch 批量余额查询，单次 ≤50 账户（新增，v2）。

### 关键实体

- accounts：余额快照来源（balance 为主账余额）。
- ledger_entries：复式记账流水，冲正写反向分录；余额以流水累计值与快照对账。
- holds：在途冻结，available_balance = balance - Σ placed 冻结额。

## 4. 接口契约

### GET /api/v1/accounts/{id}/balance

| 参数 | 位置 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- | --- |
| id | path | string | 是 | 账户号 |

响应（200）：

~~~json
{
  "account_id": "622200001111",
  "currency": "CNY",
  "balance": "1000000.00",
  "available_balance": "940000.00",
  "held_amount": "60000.00",
  "as_of": "2026-11-20T10:00:00Z"
}
~~~

### POST /api/v1/accounts/balances:batch（v2 新增）

请求：{"account_ids": ["622200001111", "622200001112"]}；响应为同结构数组，单账户失败不阻塞整批（错误项带 code）。

错误码：ACCOUNT_NOT_FOUND（404）、ENUM_INVALID（422）、VALIDATION_INVALID_PARAM（422）。

## 5. 数据与缓存设计

| 缓存 key | TTL | 结构 | 失效触发 |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s±30s | string(json) | 支付落账成功后主动删除 |

- 回源路径：accounts 快照 + holds 聚合，单账户 QPS 上限按 1000 设计（PRD 非功能）。
- 缓存删除失败时重试 3 次并落补偿队列，不阻塞 saga 主流程。

## 6. 验收标准

- SC-101 缓存命中与回源直查结果一致（含 available_balance 口径）。
- SC-102 支付成功后 1s 内余额刷新（旧值窗口 ≤1s）。
- SC-103 1000 QPS 压测下 P99 < 200ms，无降级。
- SC-104 每次查询可在审计日志检索到对应记录。
- SC-105 批量接口 50 账户内一次返回，整批 P99 < 500ms（新增，v2）。

## 7. 假设与依赖

- 依赖 payment 的 saga 落账事件（先落账后失效的顺序约束）。
- 假设柜面与网银共用本接口，渠道差异由网关层补充请求头。
- TBD（沿自 PRD）：失效通道采用 binlog 推送还是双删，待架构评审；当前按同步删除+补偿实现。`,
	mainRelNote:     "Feature: 对公账户余额查询 发布 v1.0.0。余额查询接口上线，缓存 300s，支付成功即时失效。",
	mainRelRollback: "恢复上一版本；按发布单反向执行。",

	showcaseTitle: "行内转账限额管理",
	showcasePRD: `# 行内转账限额管理

## 背景
个人客户行内转账单笔/日累计超限时需风控复核；当前限额校验逻辑散落在各服务，口径不一致。

## 需求
- 转账发起时校验单笔与日累计限额，超限自动转人工审核
- 限额参数按客户等级配置，变更次日生效`,
	showcaseReasons: []string{"转账发起入口，落限额校验切面", "超限转人工审核，风控工单落库", "客户等级来源；限额参数挂客户维度配置"},
	showcaseReqs: []reqSeed{
		{Title: "转账限额校验", Desc: "转账发起时校验单笔与日累计限额；超限不直接拒绝，转人工审核。"},
		{Title: "限额参数配置", Desc: "限额按客户等级（普通/金卡/私行）配置，变更次日生效。", Ambiguity: "客户等级与核心客户系统的等级字段是否同源待确认"},
	},
	showcaseShards: []shardSeed{
		{ReqIdx: 0, Repo: "payment", Title: "转账限额校验", Desc: "payment 转账发起前校验单笔与日累计限额，超限转人工。",
			Spec: `# 系统需求规格：转账限额校验（payment）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

个人客户行内转账需校验单笔与日累计限额，超限不直接拒绝而是转人工审核。限额校验
逻辑当前散落在各服务、口径不一；本系统需求将校验收敛到 payment 转账发起链路的
前置切面，统一以 transfer_limits 为唯一口径来源。

## 2. 用户场景

- US-1 作为个人客户，我发起转账时希望超限后被转入人工审核而非直接失败，审核通过后继续完成转账。
- US-2 作为风控审核员，我希望超限事件自动带全客户等级、金额、日累计等上下文，避免审核时手工拼信息。

### 边界场景

- EC-1 日累计跨自然日清零（以 transfers 当日成功+在途聚合，UTC+8 自然日）。
- EC-2 客户等级缺失时回退普通客户默认限额并告警（与 customer 侧契约一致）。
- EC-3 审核期间转账单挂起超过 24h 自动终止并通知客户。

## 3. 功能需求

- FR-001 MUST POST /api/v1/transfers 发起前依次校验 single_limit / daily_limit，任一超限即转入人工审核流程。
- FR-002 MUST 限额口径唯一来自 transfer_limits（客户等级 × 限额类型），当日累计从 transfers 聚合（成功+在途）。
- FR-003 MUST 超限时发出 transfers.over_limit 事件（携带客户等级、单笔/日累计、差额），并置支付单为 review 状态。
- FR-004 MUST 审核回调（approve/reject）驱动 saga 续跑或终止。
- FR-005 SHOULD 校验切面耗时 P99 < 15ms，不成为转账链路瓶颈。

### 关键实体

- transfer_limits：客户等级 × 限额类型（single/daily）配置表。
- transfers：转账单；日累计聚合口径「当日成功+在途」。
- pay:daily_used:{customer_id}：日累计计数缓存（自然日滚动）。

## 4. 接口契约

### POST /api/v1/transfers（限额相关字段）

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| from_account / to_account / amount | string | 是 | 原有字段不变 |

限额相关响应：超限时 status=review，附 review_order_id；余额不足等原错误码不变。

## 5. 数据与缓存设计

- transfer_limits 迁移：tier、limit_type、limit_value、effective_date；种子数据覆盖普通/金卡/私行 × single/daily。
- 日累计计数：Redis pay:daily_used:{customer_id}，TTL 86400s，自然日滚动；与 transfers 聚合每日对账。

## 6. 验收标准

- SC-101 单笔未超限转账正常发起；超限生成审核工单且支付挂起。
- SC-102 日累计按自然日滚动，跨日清零。
- SC-103 等级缺失回退默认限额并告警。
- SC-104 审核拒绝后支付终止并通知客户。

## 7. 假设与依赖

- 依赖 customer 提供 kyc_level（等级来源）；依赖 risk 承接 over_limit 事件。
- 假设限额参数变更次日生效（与 customer 侧快照表契约一致）。`,
			SpecV2: `# 系统需求规格：转账限额校验（payment）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：payment
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后试运行反馈——新增大额绿色通道（FR-106，
> 白名单客户单笔上限上浮 50%）、审核挂起时限从 24h 收敛到 4h（FR-104 调整）。

## 1. 背景与目标

个人客户行内转账需校验单笔与日累计限额，超限不直接拒绝而是转人工审核。限额校验
逻辑当前散落在各服务、口径不一；本系统需求将校验收敛到 payment 转账发起链路的
前置切面，统一以 transfer_limits 为唯一口径来源。

## 2. 用户场景

- US-1 作为个人客户，我发起转账时希望超限后被转入人工审核而非直接失败，审核通过后继续完成转账。
- US-2 作为风控审核员，我希望超限事件自动带全客户等级、金额、日累计等上下文，避免审核时手工拼信息。
- US-3 作为私行客户经理，我服务的白名单客户希望大额转账有绿色通道，不必每次人工审核（新增，v2）。

### 边界场景

- EC-1 日累计跨自然日清零（以 transfers 当日成功+在途聚合，UTC+8 自然日）。
- EC-2 客户等级缺失时回退普通客户默认限额并告警（与 customer 侧契约一致）。
- EC-3 审核期间转账单挂起超过 4h 自动终止并通知客户（v2：由 24h 收敛）。
- EC-4 绿色通道仅上浮单笔限额，日累计口径不变（新增，v2）。

## 3. 功能需求

- FR-101 MUST POST /api/v1/transfers 发起前依次校验 single_limit / daily_limit，任一超限即转入人工审核流程。
- FR-102 MUST 限额口径唯一来自 transfer_limits（客户等级 × 限额类型），当日累计从 transfers 聚合（成功+在途）。
- FR-103 MUST 超限时发出 transfers.over_limit 事件（携带客户等级、单笔/日累计、差额），并置支付单为 review 状态。
- FR-104 MUST 审核回调（approve/reject）驱动 saga 续跑或终止；挂起超 4h 自动终止（v2 调整）。
- FR-105 SHOULD 校验切面耗时 P99 < 15ms，不成为转账链路瓶颈。
- FR-106 MUST 白名单客户单笔限额上浮 50%，白名单由风控侧维护、变更实时生效（新增，v2）。

### 关键实体

- transfer_limits：客户等级 × 限额类型（single/daily）配置表。
- transfers：转账单；日累计聚合口径「当日成功+在途」。
- pay:daily_used:{customer_id}：日累计计数缓存（自然日滚动）。

## 4. 接口契约

### POST /api/v1/transfers（限额相关字段）

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| from_account / to_account / amount | string | 是 | 原有字段不变 |

限额相关响应：超限时 status=review，附 review_order_id；绿色通道命中时响应附 green_channel=true（v2）。

## 5. 数据与缓存设计

- transfer_limits 迁移：tier、limit_type、limit_value、effective_date；种子数据覆盖普通/金卡/私行 × single/daily。
- 日累计计数：Redis pay:daily_used:{customer_id}，TTL 86400s，自然日滚动；与 transfers 聚合每日对账。

## 6. 验收标准

- SC-101 单笔未超限转账正常发起；超限生成审核工单且支付挂起。
- SC-102 日累计按自然日滚动，跨日清零。
- SC-103 等级缺失回退默认限额并告警。
- SC-104 审核拒绝后支付终止并通知客户；挂起 4h 自动终止（v2）。
- SC-105 白名单客户大额转账免审直通，日累计仍受控（新增，v2）。

## 7. 假设与依赖

- 依赖 customer 提供 kyc_level（等级来源）；依赖 risk 承接 over_limit 事件与白名单维护。
- 假设限额参数变更次日生效（与 customer 侧快照表契约一致）。`,
			Plan: `# 实施方案：转账限额校验（payment）

**规格基线**：系统需求规格「转账限额校验」v1（定稿）
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 概要

在 POST /api/v1/transfers 链路前置限额校验切面：先落 transfer_limits 配置与
日累计计数，再实现超限转人工事件与审核回调续跑，最后补齐单测与回归。

## 2. 技术上下文

- 语言/框架：Go（gin），演示桩仓库 payment（cmd/payment + internal/{domain,service}）。
- 关键依赖：transfer_limits 表、transfers 聚合、Redis pay:daily_used:{customer_id}。
- 切面形态：独立 middleware，开关 limit_check_enabled 一键降级。

## 3. 任务分解

### Phase 1：数据迁移与种子数据（估 3 点）

- [T-101] P1 transfer_limits 迁移脚本（tier/limit_type/limit_value/effective_date）+ 回滚脚本。
- [T-102] P2 种子数据：普通/金卡/私行 × single/daily 六行；日累计计数初始化任务。

### Phase 2：校验切面 + 超限转人工事件（估 5 点）

- [T-103] P1 限额校验 middleware（single → daily 顺序），超限置 review 并发 transfers.over_limit 事件。
- [T-104] P1 日累计计数读写（Redis INCR + 当日 transfers 聚合对账任务）。
- [T-105] P2 审核回调端点：approve 续跑 saga / reject 终止并通知。

### Phase 3：测试与回归（估 2 点）

- [T-106] P1 单测：限额边界（等额/超 1 分）、跨日清零、等级缺失回退。
- [T-107] P2 回归：转账主链路加切面后 P99 变化 <5ms；全量回归通过。

## 4. 依赖关系

- T-103 依赖 T-101（表结构先行）；T-104 依赖 T-102。
- T-105 依赖 risk 侧工单回调契约（外部联调，提前 2 天提测）。

## 5. 风险与回退

- 切面故障：limit_check_enabled 关闭直连原链路（回退预案）。
- 计数漂移：以 transfers 聚合为准每日对账，差异告警人工核对。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 5 |
| Phase 3 | 2 |
| 合计 | 10 |`},
		{ReqIdx: 0, Repo: "risk", Title: "超限人工审核", Desc: "risk 接收超限事件落审核工单，审批结果回写支付。",
			Spec: `# 系统需求规格：超限人工审核（risk）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：risk
**文档状态**：定稿（v1）

## 1. 背景与目标

超限转账由 risk 承接人工审核：消费 payment 的 over_limit 事件落审核工单，
审核员给出结论后回调 payment 续跑或终止。目标是超限件 100% 留痕、SLA 内出结论。

## 2. 用户场景

- US-1 作为风控审核员，我在审核台看到超限工单时，希望一次看到客户等级、单笔/日累计与差额，直接给结论。
- US-2 作为合规审计，我希望每张工单的结论、操作人、耗时可回溯。

### 边界场景

- EC-1 事件重复投递：以 (transfer_id, attempt) 幂等去重。
- EC-2 回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。
- EC-3 审核结论与支付单状态竞态：以工单状态机为准，迟到回调丢弃并留痕。

## 3. 功能需求

- FR-001 MUST 消费 transfers.over_limit 事件落 review_orders 工单（含客户等级、金额、累计、差额快照）。
- FR-002 MUST 审核结论 approve/reject 回调 payment 对应转账单，结论落 authorizations。
- FR-003 MUST 工单状态机 open → decided → callback_done；全程留痕（操作人、时间、备注）。
- FR-004 MUST 事件消费幂等（transfer_id + attempt 去重）。
- FR-005 SHOULD 审核台列表按 SLA 剩余时间排序。

### 关键实体

- review_orders：审核工单（工单号、transfer_id、快照、状态、SLA）。
- authorizations：审核结论留痕（decision、操作人、时间）。

## 4. 接口契约

### 内部回调 payment

approve → POST payment 内部端点 /internal/transfers/{id}/resume；reject → /internal/transfers/{id}/terminate。

### 审核台列表（既有端点扩展）

列表项新增：tier、single_limit、daily_used、over_amount、sla_deadline。

## 5. 数据与缓存设计

- review_orders 迁移：order_no、transfer_id、snapshot(json)、status、sla_deadline、decided_by、decided_at。
- authorizations 复用既有表，新增 transfer_id 关联列。

## 6. 验收标准

- SC-101 超限事件 100% 落工单，重复事件不重复建单。
- SC-102 审核结论正确驱动支付续跑/终止。
- SC-103 工单全生命周期可审计回溯。

## 7. 假设与依赖

- 依赖 payment 的事件契约与内部回调端点。
- 假设审核员在 SLA 内处理；超时升级策略沿用工单系统既有值班机制。`,
			SpecV2: `# 系统需求规格：超限人工审核（risk）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：risk
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：与 payment v2 联动——挂起时限 24h→4h 对齐（FR-103 调整）、
> 白名单客户不落工单只留事件流水（FR-106 新增）。

## 1. 背景与目标

超限转账由 risk 承接人工审核：消费 payment 的 over_limit 事件落审核工单，
审核员给出结论后回调 payment 续跑或终止。目标是超限件 100% 留痕、SLA 内出结论。

## 2. 用户场景

- US-1 作为风控审核员，我在审核台看到超限工单时，希望一次看到客户等级、单笔/日累计与差额，直接给结论。
- US-2 作为合规审计，我希望每张工单的结论、操作人、耗时可回溯。

### 边界场景

- EC-1 事件重复投递：以 (transfer_id, attempt) 幂等去重。
- EC-2 回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。
- EC-3 审核结论与支付单状态竞态：以工单状态机为准，迟到回调丢弃并留痕。
- EC-4 白名单客户命中绿色通道：不建工单，仅落事件流水（新增，v2）。

## 3. 功能需求

- FR-001 MUST 消费 transfers.over_limit 事件落 review_orders 工单（含客户等级、金额、累计、差额快照）。
- FR-002 MUST 审核结论 approve/reject 回调 payment 对应转账单，结论落 authorizations。
- FR-003 MUST 工单状态机 open → decided → callback_done；挂起超 4h 未决自动终止并通知（v2 调整）。
- FR-004 MUST 事件消费幂等（transfer_id + attempt 去重）。
- FR-005 SHOULD 审核台列表按 SLA 剩余时间排序。
- FR-006 MUST 白名单客户（payment v2 绿色通道）事件仅落流水不建工单（新增，v2）。

### 关键实体

- review_orders：审核工单（工单号、transfer_id、快照、状态、SLA）。
- authorizations：审核结论留痕（decision、操作人、时间）。

## 4. 接口契约

### 内部回调 payment

approve → POST payment 内部端点 /internal/transfers/{id}/resume；reject → /internal/transfers/{id}/terminate。

### 审核台列表（既有端点扩展）

列表项新增：tier、single_limit、daily_used、over_amount、sla_deadline、green_channel。

## 5. 数据与缓存设计

- review_orders 迁移：order_no、transfer_id、snapshot(json)、status、sla_deadline、decided_by、decided_at。
- authorizations 复用既有表，新增 transfer_id 关联列。

## 6. 验收标准

- SC-101 超限事件 100% 落工单，重复事件不重复建单。
- SC-102 审核结论正确驱动支付续跑/终止。
- SC-103 工单全生命周期可审计回溯。
- SC-104 白名单客户不产生工单但事件流水可查（新增，v2）。

## 7. 假设与依赖

- 依赖 payment 的事件契约与内部回调端点（含绿色通道标记）。
- 假设审核员在 SLA 内处理；超时升级策略沿用工单系统既有值班机制。`,
			Plan: `# 实施方案：超限人工审核（risk）

**规格基线**：系统需求规格「超限人工审核」v1（定稿）
**微服务**：risk
**文档状态**：定稿（v1）

## 1. 概要

risk 侧三步走：事件消费与工单落库 → 审批结论回调 → 对账与用例收尾。

## 2. 技术上下文

- 语言/框架：Go（演示桩仓库 risk：cmd/risk + internal/{domain,service}）。
- 关键依赖：transfers.over_limit 事件、review_orders/authorizations 表、payment 内部回调端点。

## 3. 任务分解

### Phase 1：事件消费与工单落库（估 3 点）

- [T-111] P1 over_limit 消费者（幂等：transfer_id+attempt）、工单状态机 open→decided→callback_done。
- [T-112] P2 快照字段冗余落库（tier/限额/累计/差额），审核台免二次查询。

### Phase 2：审批回调（估 3 点）

- [T-113] P1 审核结论端点：approve/reject → 回调 payment resume/terminate。
- [T-114] P2 回调失败补偿（callback_pending + 重试 5 次 + 人工介入告警）。

### Phase 3：对账用例（估 2 点）

- [T-115] P1 消费对账任务（事件数 vs 工单数）。
- [T-116] P2 审核回归用例：重复事件、竞态回调、SLA 排序。

## 4. 依赖关系

- T-113 依赖 payment 内部端点联调（契约先行）。
- T-115 依赖 T-111/T-113 全量上线后取数。

## 5. 风险与回退

- 消费积压：消费者水平扩容；工单落库失败进死信人工重放。
- 回调竞态：以工单状态机为唯一事实源。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| 合计 | 8 |`},
		{ReqIdx: 1, Repo: "customer", Title: "限额参数配置", Desc: "customer 提供客户等级与限额参数配置，变更次日生效。",
			Spec: `# 系统需求规格：限额参数配置（customer）

**所属功能**：行内转账限额管理
**来源需求**：BR「限额参数配置」
**微服务**：customer
**文档状态**：定稿（v1）

## 1. 背景与目标

限额参数按客户等级配置、变更次日生效。customer 是客户等级（kyc_level）与
限额参数的管理方：提供查询与配置接口，并以快照表支撑「次日生效」语义，
避免配置漂移导致的口径不一致。

## 2. 用户场景

- US-1 作为运营人员，我调整某等级限额后希望当日存量转账仍按旧限额校验、次日自动切新口径。
- US-2 作为下游服务（payment），我希望一次查询拿到某客户当前生效的完整限额集，不需要自己拼等级映射。

### 边界场景

- EC-1 客户等级字段为空：查询回退普通客户默认限额并返回 fallback=true 标记。
- EC-2 同日多次变更：仅最后一次进入次日快照。
- EC-3 等级调整与限额变更同日发生：按生效日快照合并，等级以当日终值为准。

## 3. 功能需求

- FR-001 MUST GET /api/v1/customers/{id}/limits 返回该客户当前生效限额集（single/daily）与等级来源。
- FR-002 MUST PUT /api/v1/customers/{id}/limits 保存变更并进入次日快照（effective_date = 变更日+1）。
- FR-003 MUST customer_limits 快照表按生效日期版本化，查询按「≤当日的最大生效日」取值。
- FR-004 MUST 配置变更写审计（操作人、旧值、新值、生效日）。
- FR-005 SHOULD 配置读路径提供 60s 短缓存，变更后主动失效。

### 关键实体

- customers.kyc_level：客户等级来源。
- customer_limits：限额快照表（tier、limit_type、limit_value、effective_date）。

## 4. 接口契约

### GET /api/v1/customers/{id}/limits

响应（200）：{"tier": "gold", "fallback": false, "limits": {"single": "500000.00", "daily": "1000000.00"}, "effective_date": "2026-11-19"}

### PUT /api/v1/customers/{id}/limits

请求：{"limits": {"single": "800000.00", "daily": "2000000.00"}}；响应 200 {"effective_date": "2026-11-21"}。

## 5. 数据与缓存设计

- customer_limits 唯一约束 (tier, limit_type, effective_date)；查询走 (tier, ≤today 最大 effective_date)。
- 读缓存 cust:limits:{tier}，TTL 60s，PUT 后主动删除。

## 6. 验收标准

- SC-101 变更次日生效，当日仍按旧值。
- SC-102 等级缺失回退默认并带 fallback 标记。
- SC-103 同日多次变更仅最后一次生效。
- SC-104 全部配置变更有审计记录。

## 7. 假设与依赖

- payment 为限额查询的主要消费方（其 FR-102 口径以本快照为准）。
- 假设等级主数据在核心客户系统，本服务只做镜像读取。`,
			SpecV2: `# 系统需求规格：限额参数配置（customer）

**所属功能**：行内转账限额管理
**来源需求**：BR「限额参数配置」
**微服务**：customer
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后评审意见——新增配置灰度（按客户尾号分批生效，
> FR-106）、等级变更事件推送（FR-107）；快照语义不变。

## 1. 背景与目标

限额参数按客户等级配置、变更次日生效。customer 是客户等级（kyc_level）与
限额参数的管理方：提供查询与配置接口，并以快照表支撑「次日生效」语义，
避免配置漂移导致的口径不一致。

## 2. 用户场景

- US-1 作为运营人员，我调整某等级限额后希望当日存量转账仍按旧限额校验、次日自动切新口径。
- US-2 作为下游服务（payment），我希望一次查询拿到某客户当前生效的完整限额集，不需要自己拼等级映射。
- US-3 作为运营负责人，我希望大范围调限额能按尾号灰度分批生效，出问题可只回滚灰度批次（新增，v2）。

### 边界场景

- EC-1 客户等级字段为空：查询回退普通客户默认限额并返回 fallback=true 标记。
- EC-2 同日多次变更：仅最后一次进入次日快照。
- EC-3 等级调整与限额变更同日发生：按生效日快照合并，等级以当日终值为准。
- EC-4 灰度批次与全量配置并存时，灰度口径优先（新增，v2）。

## 3. 功能需求

- FR-101 MUST GET /api/v1/customers/{id}/limits 返回该客户当前生效限额集（single/daily）与等级来源。
- FR-102 MUST PUT /api/v1/customers/{id}/limits 保存变更并进入次日快照（effective_date = 变更日+1）。
- FR-103 MUST customer_limits 快照表按生效日期版本化，查询按「≤当日的最大生效日」取值。
- FR-104 MUST 配置变更写审计（操作人、旧值、新值、生效日）。
- FR-105 SHOULD 配置读路径提供 60s 短缓存，变更后主动失效。
- FR-106 MUST 支持按客户尾号灰度分批生效（1/3、2/3、全量三档），灰度批次独立回滚（新增，v2）。
- FR-107 MUST 等级变更（kyc_level 变化）推送 tier.changed 事件，下游缓存自失效（新增，v2）。

### 关键实体

- customers.kyc_level：客户等级来源。
- customer_limits：限额快照表（tier、limit_type、limit_value、effective_date、gray_batch）。

## 4. 接口契约

### GET /api/v1/customers/{id}/limits

响应（200）：{"tier": "gold", "fallback": false, "limits": {"single": "500000.00", "daily": "1000000.00"}, "effective_date": "2026-11-19", "gray_batch": "full"}

### PUT /api/v1/customers/{id}/limits

请求：{"limits": {"single": "800000.00", "daily": "2000000.00"}, "gray": "tail-3"}；响应 200 {"effective_date": "2026-11-21", "gray_batch": "tail-3"}。

## 5. 数据与缓存设计

- customer_limits 唯一约束 (tier, limit_type, effective_date, gray_batch)；查询走 (tier, ≤today 最大 effective_date, 灰度优先)。
- 读缓存 cust:limits:{tier}，TTL 60s，PUT 后主动删除。

## 6. 验收标准

- SC-101 变更次日生效，当日仍按旧值。
- SC-102 等级缺失回退默认并带 fallback 标记。
- SC-103 同日多次变更仅最后一次生效。
- SC-104 全部配置变更有审计记录。
- SC-105 灰度批次可独立回滚，不影响全量口径（新增，v2）。
- SC-106 等级变更事件 5s 内触达下游并失效缓存（新增，v2）。

## 7. 假设与依赖

- payment 为限额查询的主要消费方（其 FR-102 口径以本快照为准）。
- 假设等级主数据在核心客户系统，本服务只做镜像读取。`,
			Plan: `# 实施方案：限额参数配置（customer）

**规格基线**：系统需求规格「限额参数配置」v1（定稿）
**微服务**：customer
**文档状态**：定稿（v1）

## 1. 概要

先立快照表与生效日语义，再落配置接口与变更审计，最后补缓存失效与回归。

## 2. 技术上下文

- 语言/框架：Go（演示桩仓库 customer：cmd/customer + internal/{domain,service}）。
- 关键依赖：customers.kyc_level、customer_limits 快照表、审计日志管道。

## 3. 任务分解

### Phase 1：参数表与生效日期语义（估 3 点）

- [T-121] P1 customer_limits 迁移（唯一约束 tier+limit_type+effective_date）与查询「≤当日最大生效日」DAO。
- [T-122] P2 种子数据：三等级 × single/daily 基线配置。

### Phase 2：配置接口 + 变更审计（估 3 点）

- [T-123] P1 GET/PUT /api/v1/customers/{id}/limits（含 fallback 语义与审计）。
- [T-124] P2 同日多次变更合并（仅最后一次进次日快照）。

### Phase 3：缓存失效（估 2 点）

- [T-125] P1 cust:limits:{tier} 读缓存（TTL 60s）+ PUT 后主动删除。
- [T-126] P2 回归：次日生效、fallback、审计三组用例。

## 4. 依赖关系

- T-123 依赖 T-121；T-125 依赖 T-123。
- payment 侧限额校验（其 Phase 2）消费本接口，契约先行。

## 5. 风险与回退

- 快照查询走错生效日：DAO 单测覆盖边界（当日无快照回退最近历史快照）。
- 缓存不一致：PUT 成功后删缓存失败进补偿队列。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| 合计 | 8 |`},
	},
	showcaseCases: []caseSeed{
		{Title: "[P1][US1] 转账限额校验 — 单笔未超限放行", Pre: "金卡客户单笔限额 50 万元、日限额 100 万元，当日已转 20 万元，余额充足。",
			Steps:    "1. 查询客户当日限额和已用额度。\n2. 向行内收款人转账 30 万元。\n3. 按转账号查询状态、累计额度和审核队列。",
			Expected: "转账成功，日累计为 50 万元，未产生审核工单。", Result: "pass"},
		{Title: "[P2][US1] 转账限额校验 — 单笔超限转人工", Pre: "单笔限额 50 万元，日剩余额度 100 万元，账户余额 80 万元，无特殊豁免。",
			Steps:    "1. 记录转出账户余额。\n2. 提交 60 万元行内转账。\n3. 核对审核工单的原因、关联转账号及扣账流水。",
			Expected: "单笔超限产生一张审核单，支付挂起，审核前不扣账。", Result: "pass"},
		{ShardIdx: 1, Title: "[P1][US1] 超限人工审核 — 拒绝后终止支付", Pre: "60 万元超限转账已挂起，审核员有待办，测试客户可接收通知。",
			Steps:    "1. 按转账号打开审核单。\n2. 填写拒绝理由并提交，等待回调。\n3. 核对转账终态、借方流水和客户通知。",
			Expected: "审核单记录拒绝理由，转账终止，未发生扣款，客户收到一次拒绝通知。", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P1][US2] 限额参数配置 — 变更次日生效", Pre: "金卡日限额 100 万元，单笔 50 万元，测试时钟可跨日，已有配置员权限。",
			Steps:    "1. 将金卡日限额调整为 200 万元并保存。\n2. 当日模拟已用 80 万元，再校验 30 万元转账。\n3. 次日重建相同用量，重复校验。",
			Expected: "当日仍按 100 万元转审核；次日按 200 万元放行，单笔限额不变。", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P2][US2] 限额参数配置 — 等级缺失回退默认", Pre: "客户等级为空且开启免打扰，普通等级已配置单笔及日限额，告警接收器为空。",
			Steps:    "1. 读取普通客户两项默认值。\n2. 查询缺少等级的客户限额。\n3. 比较返回值并检查内部告警及外发通知。",
			Expected: "两项均回退至普通等级，内部记录等级缺失告警，不向客户发送短信。"},
	},
	showcaseExploration: "# 探索报告：行内转账限额管理\n\n- payment：transfers 表已有 amount/status；无限额表，需新增。\n- risk：review_orders 缺事件消费入口；authorizations 可复用。\n- customer：kyc_level 已有；限额配置需快照表支持次日生效。\n- 接口变更：payment +1（校验切面内部）、customer +2。",
	showcaseAcceptance:  "# 验收报告：系统需求 × 用例矩阵\n\n## 微服务 payment\n### 转账限额校验\n2/2 通过\n## 微服务 risk\n### 超限人工审核\n1/1 通过\n## 微服务 customer\n### 限额参数配置\n1/2（等级缺失回退待执行）\n\n未覆盖系统需求数：0",
	showcaseRelNote:     "Feature: 行内转账限额管理 发布 v1.1.0。限额校验上线，超限转人工，参数按客户等级配置次日生效。",
	showcaseRelRollback: "回滚切面开关 limit_check_enabled；工单数据保留。",

	docComments: []docCommentSeed{
		{Target: "feature-showcase", AuthorEmail: "pm@jiade.demo", Body: "验收口径再确认一下：绿色通道只上浮单笔限额，日累计口径不变，我把这条补进了 PRD 备注。"},
		{Target: "feature-showcase", AuthorEmail: "qa@jiade.demo", Body: "等级缺失回退默认限额的用例还差一个免打扰客户的通知断言，明天补跑。"},
		{Target: "spec-main", AuthorEmail: "arch@jiade.demo", Body: "v2 修订稿的 TTL 抖动方案同意，但批量接口要补一个整批失败回滚的边界场景（EC-5）。"},
		{Target: "plan-showcase0", AuthorEmail: "dev@jiade.demo", Body: "Phase 2 的审核回调联调需要 risk 侧提前两天提测，已同步给对应同学。"},
	},

	volAPIs: []apiSeed{
		{"wealth", "理财产品列表", "GET", "/api/v1/wealth/products", "理财", "在售理财产品分页列表，含风险等级与期限。", `{"type":"object","properties":{"risk_level":{"type":"string"}}}`, `{"type":"object","properties":{"items":{"type":"array"}}}`},
		{"wealth", "持仓查询", "GET", "/api/v1/wealth/holdings/{customerId}", "理财", "客户持仓与昨日收益聚合。", `{"type":"object"}`, `{"type":"object","properties":{"total_units":{"type":"number"},"yesterday_profit":{"type":"string"}}}`},
		{"wealth", "申赎下单", "POST", "/api/v1/wealth/orders", "理财", "申购/赎回下单，T+1 确认。", `{"type":"object","properties":{"product_id":{"type":"string"},"direction":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"order_id":{"type":"string"}}}`},
		{"wealth", "最新净值", "GET", "/api/v1/wealth/nav/{productId}", "理财", "产品最新单位净值与累计净值。", `{"type":"object"}`, `{"type":"object","properties":{"nav":{"type":"string"},"cumulative_nav":{"type":"string"}}}`},
		{"loan", "还款计划查询", "GET", "/api/v1/loans/{id}/repayment-schedule", "贷款", "借据还款计划（期次/应还/剩余）。", `{"type":"object"}`, `{"type":"object","properties":{"schedule":{"type":"array"}}}`},
		{"loan", "提前还款", "POST", "/api/v1/loans/{id}/repay", "贷款", "提前还款试算与提交。", `{"type":"object","properties":{"amount":{"type":"string"}}}`, `{"type":"object","properties":{"fee":{"type":"string"}}}`},
		{"loan", "结清证明开具", "GET", "/api/v1/loans/{id}/settlement-certificate", "贷款", "结清后自动开具 PDF 证明（电子签）。", `{"type":"object"}`, `{"type":"object","properties":{"certificate_url":{"type":"string"}}}`},
		{"payment", "行内转账", "POST", "/api/v1/transfers", "转账", "行内转账发起，限额校验前置。", `{"type":"object","properties":{"from_account":{"type":"string"},"to_account":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"transfer_id":{"type":"string"}}}`},
		{"payment", "支付单状态查询", "GET", "/api/v1/payments/{id}", "支付", "支付单状态与失败原因码。", `{"type":"object"}`, `{"type":"object","properties":{"status":{"type":"string"},"fail_code":{"type":"string"}}}`},
		{"payment", "商户对账单下载", "GET", "/api/v1/merchants/{id}/statements", "对账", "T+1 商户对账单文件下载。", `{"type":"object","properties":{"date":{"type":"string"}}}`, `{"type":"object","properties":{"file_url":{"type":"string"}}}`},
		{"customer", "风险测评提交", "PUT", "/api/v1/customers/{id}/risk-assessment", "客户", "测评问卷提交，问卷版本化。", `{"type":"object","properties":{"answers":{"type":"array"},"version":{"type":"string"}}}`, `{"type":"object","properties":{"level":{"type":"string"}}}`},
		{"customer", "客户限额查询", "GET", "/api/v1/customers/{id}/limits", "客户", "客户等级 × 限额类型查询。", `{"type":"object"}`, `{"type":"object","properties":{"single_limit":{"type":"string"},"daily_limit":{"type":"string"}}}`},
		{"risk", "风控事件上报", "POST", "/api/v1/risk/events", "风控", "业务侧风控事件上报（异步评审）。", `{"type":"object","properties":{"kind":{"type":"string"},"payload":{"type":"object"}}}`, `{"type":"object"}`},
		{"risk", "规则列表", "GET", "/api/v1/risk/rules", "风控", "风控规则分页列表（启用态过滤）。", `{"type":"object","properties":{"enabled":{"type":"boolean"}}}`, `{"type":"object","properties":{"items":{"type":"array"}}}`},
		{"core-banking", "账户流水查询", "GET", "/api/v1/accounts/{id}/statements", "账户", "月度账户流水分页（借贷方向）。", `{"type":"object","properties":{"month":{"type":"string"}}}`, `{"type":"object","properties":{"entries":{"type":"array"}}}`},
		{"reward", "积分余额查询", "GET", "/api/v1/rewards/points/{customerId}", "权益", "积分余额与最近过期批次。", `{"type":"object"}`, `{"type":"object","properties":{"balance":{"type":"number"},"expiring":{"type":"number"}}}`},
	},

	volRedis: []redisSeed{
		{"wealth", "wealth:nav:{product_id}", "600s", "string", "json", "净值缓存，日终重估后失效"},
		{"payment", "pay:daily_used:{customer_id}", "86400s", "string", "json", "日累计限额计数（自然日滚动）"},
		{"loan", "loan:overdue:{due_date}", "-1", "set", "json", "逾期借据集合，日批扫描"},
		{"customer", "cust:risk_assess:{customer_id}", "720h", "string", "json", "风险测评结果（问卷版本号随值）"},
		{"reward", "reward:points:{customer_id}", "3600s", "string", "json", "积分余额读缓存"},
	},

	volEnums: []enumSeed{
		{"wealth", "nav_frequency", "净值披露频率", "产品净值披露节奏", `{"DAILY":1,"WEEKLY":2}`, true},
		{"payment", "transfer_channel", "转账渠道", "行内转账发起渠道", `{"MOBILE":1,"COUNTER":2,"OPEN_API":3}`, true},
		{"loan", "overdue_level", "逾期等级", "催收分级口径（M3 以上委外催收口径待定）", `{"M1":1,"M2":2,"M3":3,"M4":4,"M5":5,"M6":6}`, false},
	},

	volDBExt: map[string]map[string]tableSpec{
		"wealth_db": {
			"orders":      {Columns: []string{"id", "customer_id", "product_id", "direction", "status", "amount"}, PrimaryKey: "id", Note: "申赎订单状态机（TBD 分红再投子状态）"},
			"nav_history": {Columns: []string{"product_id", "nav_date", "nav", "cumulative_nav"}, PrimaryKey: "product_id,nav_date"},
		},
		"loan_db": {
			"settlement_certificates": {Columns: []string{"id", "loan_id", "pdf_url", "signed_at"}, PrimaryKey: "id", Note: "电子签结清证明"},
			"overdue_batches":         {Columns: []string{"batch_date", "scanned_until", "status"}, PrimaryKey: "batch_date", Note: "日批扫描游标"},
		},
	},

	volFeatures: []volFeatureSeed{
		// ---- Sprint A: closed, released, archived ----
		{
			Title: "大额支付人工复核", Month: 10, Day: 28,
			PRD: `# 大额支付人工复核（PRD）

## 背景
单笔 50 万以上的支付目前直接放行，监管要求大额交易必须留痕复核。

## 功能要求
1. 单笔 ≥50 万的支付创建后进入人工复核工单，复核通过才继续扣账
2. 复核工单 SLA 30 分钟，超时由工单系统按值班配置通过电话或 IM 通知值班经理

## 验收标准
- 超额支付生成工单且支付挂起
- 复核拒绝后支付终止并通知客户`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v1.2.0",
			RelNote:          "Feature: 大额支付人工复核 发布 v1.2.0。50 万门槛拦截、复核工单 SLA 上线。",
			RelRollback:      "关闭 big_payment_review_enabled 开关直连扣账；工单数据保留。",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "大额支付转人工复核", Desc: "各等级客户统一按单笔 50 万元（含）触发复核，审批通过后才能扣账，拒绝即终止支付。", Repos: []string{"payment"}},
				{Title: "复核工单 SLA 30 分钟", Desc: "工单 30 分钟未处理升级值班经理。", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "支付前置人工复核拦截", Desc: "payment 支付创建链路前置复核拦截，挂起与放行回调。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：支付前置人工复核拦截（payment）

**所属功能**：大额支付人工复核
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

单笔 50 万以上的支付按监管要求必须留痕复核。支付创建链路前置拦截：金额达标即落
复核工单并挂起扣账，复核结论回调后续跑或终止 saga。门槛可配置（big_payment_review_threshold），
默认 500,000。

## 2. 用户场景

- US-1 作为支付客户，我的大额支付进入人工复核时希望明确看到「复核中」状态与预计时限，而不是超时报错。
- US-2 作为复核员，我希望工单自动携带金额、渠道、收款方摘要，免去人工翻查支付单。

### 边界场景

- EC-1 恰好等于门槛金额（50 万整）触发复核（含等值）。
- EC-2 复核期间支付单挂起超 30 分钟（SLA）自动升级，不自动终止。
- EC-3 重复回调幂等：同一工单第二次 approve/reject 只留痕不重放 saga。

## 3. 功能需求

- FR-001 MUST POST /api/v1/payments 金额 ≥ 门槛值时置 status=review 并生成复核工单。
- FR-002 MUST 复核回调 approve 后从断点续跑 saga；reject 终止并通知客户。
- FR-003 MUST 工单号幂等，重复结论只留痕。
- FR-004 SHOULD 拦截切面 P99 < 10ms。

### 关键实体与数据

- payments：支付单状态机新增 review 态。
- review_orders（跨服务共管）：工单号、SLA、状态；payment 侧只写挂起与回调字段。

## 4. 验收标准

- SC-101 50 万整额触发工单且支付挂起；49.9 万直接放行。
- SC-102 复核拒绝后支付终止并通知。
- SC-103 重复回调不产生二次扣账。

## 5. 假设与依赖

- 依赖 risk 承接工单流转（其「复核工单流转」系统需求）。
- 假设门槛调整低频，走配置发布即可。`,
					Plan: `# 实施方案：支付前置人工复核拦截（payment）

**规格基线**：系统需求规格「支付前置人工复核拦截（payment）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

三步：拦截切面 + 工单落库 → 复核回调续跑 → SLA 超时升级事件。

## 2. 技术上下文

- Go（gin）middleware 拦截，开关 big_payment_review_enabled 一键直连扣账。
- 依赖 payments 状态机与 review_orders 工单表。

## 3. 任务分解

### Phase 1：拦截切面 + 工单落库（估 3 点）
- [T-201] P1 金额门槛 middleware（≥500,000 落 review）
- [T-202] P2 工单快照字段（金额/渠道/收款方摘要）
### Phase 2：复核回调续跑（估 3 点）
- [T-203] P1 approve 从断点续跑 saga
- [T-204] P1 reject 终止 + 客户通知
### Phase 3：SLA 超时升级事件（估 2 点）
- [T-205] P1 30 分钟未决升级事件（值班经理）
- [T-206] P2 幂等与回归用例

## 4. 依赖关系

T-203 依赖 risk 回调契约；T-205 依赖值班通知通道。

## 5. 风险与回退

切面故障：开关关闭直连扣账；工单数据保留。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：拦截切面 + 工单落库 | 3 |
| Phase 2：复核回调续跑 | 3 |
| Phase 3：SLA 超时升级事件 | 2 |`, Pipeline: "success"},
				{ReqIdx: 1, Repo: "risk", Title: "复核工单流转与回调", Desc: "risk 承接复核工单，审批结论回写 payment。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：复核工单流转（risk）

**所属功能**：大额支付人工复核
**微服务**：risk
**文档状态**：定稿（v1）

## 1. 背景与目标

risk 承接大额支付复核工单：消费 payment.review_requested 事件落单，复核员给出
approve/reject 结论回调 payment；SLA 30 分钟，超时升级值班经理（升级渠道沿用工单
系统既有机制，电话或 IM 由值班侧自选）。

## 2. 用户场景

- US-1 作为复核员，我在复核队列按剩余 SLA 排序处理工单，一次看到金额、渠道、收款方摘要。
- US-2 作为值班经理，我希望超时工单自动升级到我，而不是静默过期。

### 边界场景

- EC-1 事件重复投递按 (payment_id, attempt) 幂等。
- EC-2 结论回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。

## 3. 功能需求

- FR-001 MUST 消费 payment.review_requested 落 review_orders（快照齐备）。
- FR-002 MUST 结论 approve/reject 回调 payment 并落 authorizations。
- FR-003 MUST 工单 30 分钟未决自动升级（事件 + 队列置顶标记）。
- FR-004 MUST 消费与结论全链路留痕（操作人、时间、备注）。

### 关键实体与数据

- review_orders：状态机 open → decided → callback_done。
- authorizations：结论留痕（decision、操作人、时间、备注）。

## 4. 验收标准

- SC-101 事件 100% 落单，重复事件不重复建单。
- SC-102 结论正确驱动支付续跑/终止。
- SC-103 超时工单 30 分钟整点升级且可见。

## 5. 假设与依赖

- 依赖 payment 的事件契约与回调端点；升级通道沿用工单系统值班机制。`,
					Plan: `# 实施方案：复核工单流转（risk）

**规格基线**：系统需求规格「复核工单流转（risk）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

事件消费与工单落库 → 审批回调 + SLA 升级 → 对账用例。

## 2. 技术上下文

- Go；依赖 review_orders/authorizations 表与 payment 内部回调端点。

## 3. 任务分解

### Phase 1：工单消费与落库（估 2 点）
- [T-211] P1 消费者（幂等 payment_id+attempt）与状态机
### Phase 2：审批回调 + SLA 升级（估 3 点）
- [T-212] P1 approve/reject 回调 payment
- [T-213] P2 30 分钟超时升级（事件 + 置顶）
### Phase 3：对账用例（估 2 点）
- [T-214] P1 事件/工单对账任务
- [T-215] P2 重复事件与回调失败回归

## 4. 依赖关系

T-212 依赖 payment 回调端点联调。

## 5. 风险与回退

消费积压：水平扩容 + 死信重放；回调失败走补偿。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：工单消费与落库 | 2 |
| Phase 2：审批回调 + SLA 升级 | 3 |
| Phase 3：对账用例 | 2 |`, Pipeline: "success"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 大额支付人工复核 — 50 万整额触发工单", Pre: "复核门槛 50 万元，客户无豁免，可用余额 120 万元，复核回调已接通。",
					Steps:    "1. 创建 50 万元支付单。\n2. 审批前查看复核队列、支付状态和余额。\n3. 通过工单后核对支付流水。",
					Expected: "触发一张复核单，审批前挂起不扣款，正常回调后仅扣一次，余额 70 万元。", Result: "pass"},
				{ShardIdx: 1, Title: "[P2][US1] 大额支付人工复核 — 复核拒绝终止支付", Pre: "一笔 55 万元支付处于待复核状态，工单未超时，通知通道接入测试收件箱。",
					Steps:    "1. 复核员按订单号领取工单。\n2. 填写拒绝理由并提交决定。\n3. 检查回调结果、账务流水与收件箱。",
					Expected: "工单关闭，支付终止，未扣账，收到一条拒绝通知。", Result: "pass"},
				{Title: "[P1][US1] 大额支付人工复核 — 49.9 万直接放行", Pre: "普通客户余额 60 万元，门槛 50 万元，模拟扣账通道正常。",
					Steps:    "1. 创建 49.9 万元支付单。\n2. 等待扣账响应并重新查询订单。\n3. 核对工单队列和账户余额。",
					Expected: "无需复核即完成一次扣账，余额为 10.1 万元，队列无该订单。", Result: "pass"},
			},
		},
		{
			Title: "商户收单对账单下载", Month: 11, Day: 3,
			PRD: `# 商户收单对账单下载（PRD）

## 背景
商户目前通过邮件接收日对账单，时效差且易丢失。

## 功能要求
1. T+1 生成商户对账文件（CSV），商户门户自助下载
2. 对账差异自动标记：渠道金额与账务金额不一致的行打标并生成补单单据

## 非功能
- 文件生成截止每日 07:00

## 验收标准
- 差异行 100% 打标
- 文件可按日期重拉`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v1.3.0",
			RelNote:          "Feature: 商户收单对账单下载 发布 v1.3.0。T+1 对账文件 + 差异自动标记。",
			RelRollback:      "停用对账文件定时任务；门户下载入口下线。",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "T+1 对账文件生成", Desc: "每日 07:00 前生成商户维度对账 CSV。", Repos: []string{"payment"}},
				{Title: "对账差异自动标记与补单", Desc: "渠道/账务金额不一致自动打标并生成补单单据。", Repos: []string{"payment", "core-banking"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "对账文件生成任务", Desc: "payment 侧对账文件生成与门户下载接口。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：对账文件生成（payment）

**所属功能**：商户收单对账单下载
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

商户日对账文件由邮件改自助下载：每日 07:00 前生成 T+1 商户维度 CSV（含差异标记
列），商户门户按日期拉取与重拉；差异行自动打标并联动 core-banking 补单。

## 2. 用户场景

- US-1 作为商户财务，我每天 07:00 后在门户下载昨日对账 CSV，差异行一眼可辨。
- US-2 作为运营，我希望文件生成失败自动告警并支持按日期重跑。

### 边界场景

- EC-1 当日无交易：仍生成仅含表头的空文件（可下载）。
- EC-2 重拉按日期幂等：同日期重复下载返回同一文件签名。

## 3. 功能需求

- FR-001 MUST 日批聚合商户交易生成 CSV，截止每日 07:00。
- FR-002 MUST GET /api/v1/merchants/{id}/statements?date= 返回下载签名 URL。
- FR-003 MUST 差异行携带 diff 标记列（amount_missing / amount_mismatch）。
- FR-004 MUST 生成失败告警并支持按日期重跑（幂等覆盖）。

### 关键实体与数据

- 商户交易聚合（payments × merchants）。
- 对账文件落对象存储，签名 URL 有效期 15 分钟。

## 4. 验收标准

- SC-101 07:00 前文件可下载；差异行 100% 打标。
- SC-102 同日期重拉内容一致。
- SC-103 空交易日仍有表头文件。

## 5. 假设与依赖

- 差异判定依赖 core-banking「对账差异标记与流水核对」的核对结论回流。`,
					Plan: `# 实施方案：对账文件生成（payment）

**规格基线**：系统需求规格「对账文件生成（payment）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

日批聚合任务 → 文件落对象存储 + 下载签名 → 重拉与对账用例。

## 2. 技术上下文

- Go 定时任务；对象存储签名 URL；CSV 模板含差异标记列。

## 3. 任务分解

### Phase 1：日批聚合任务（估 3 点）
- [T-221] P1 商户维度聚合与 CSV 渲染（含表头空文件）
- [T-222] P2 差异标记列写入（对接 core 核对结论）
### Phase 2：文件落对象存储 + 下载签名（估 3 点）
- [T-223] P1 上传与 15 分钟签名 URL
- [T-224] P1 门户下载端点 GET /statements?date=
### Phase 3：重拉与对账用例（估 2 点）
- [T-225] P1 按日期重跑（幂等覆盖）+ 失败告警
- [T-226] P2 回归：空日、重拉一致性

## 4. 依赖关系

T-222 依赖 core-banking 差异回流契约。

## 5. 风险与回退

批任务失败：告警 + 手动重跑；文件幂等覆盖。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：日批聚合任务 | 3 |
| Phase 2：文件落对象存储 + 下载签名 | 3 |
| Phase 3：重拉与对账用例 | 2 |`},
				{ReqIdx: 1, Repo: "core-banking", Title: "对账差异标记与流水核对", Desc: "core-banking 流水与渠道订单核对，差异落补单。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：对账差异标记与流水核对（core-banking）

**所属功能**：商户收单对账单下载
**微服务**：core-banking
**文档状态**：定稿（v1）

## 1. 背景与目标

渠道订单与账务流水逐笔核对：channel_orders × ledger_entries 对账，差异行落
reconcile_diffs（amount_missing / amount_mismatch）并生成补单单据，结论回流 payment
写入对账文件差异列。

## 2. 用户场景

- US-1 作为账务运营，我希望差异自动分类（缺账/金额不符）并生成补单草稿，我只做确认。
- US-2 作为商户客服，处理投诉时我能按日期查到差异明细与补单状态。

### 边界场景

- EC-1 跨日到账的渠道订单：归属按渠道完成日核对，T+1 夜批覆盖 T+2 上午补核。
- EC-2 差一分钱的金额不符：按最小记账单位比较，不做容差抹零。

## 3. 功能需求

- FR-001 MUST 渠道订单 × ledger_entries 逐笔核对，输出差异分类。
- FR-002 MUST 差异落 reconcile_diffs 并生成补单草据（待人工确认）。
- FR-003 MUST 差异结论回流 payment（差异列数据源）。
- FR-004 SHOULD 单日百万笔内 03:00 前完成核对。

### 关键实体与数据

- reconcile_diffs（diff_type、金额、两侧单号、补单状态）。
- 补单单据：草据 → 确认 → 入账，确认后写 ledger_entries 反向/正向分录。

## 4. 验收标准

- SC-101 差一分钱的金额不符 100% 打标 amount_mismatch。
- SC-102 缺账行生成补单草据并可确认入账。
- SC-103 差异明细按日期可查。

## 5. 假设与依赖

- 依赖 payment 提供渠道订单完成数据；补单入账走既有分录通道。`,
					Plan: `# 实施方案：对账差异标记与流水核对（core-banking）

**规格基线**：系统需求规格「对账差异标记与流水核对（core-banking）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

核对任务 + 差异表 → 补单生成 → 月度对账回溯。

## 2. 技术上下文

- Go；ledger_entries 复式记账为核对基准；核对窗口 T+1 夜批。

## 3. 任务分解

### Phase 1：核对任务 + 差异表（估 3 点）
- [T-231] P1 逐笔核对与 diff 分类（missing/mismatch）
- [T-232] P2 reconcile_diffs 迁移与按日期查询
### Phase 2：补单生成（估 3 点）
- [T-233] P1 补单草据生成与人工确认入账
- [T-234] P2 回流 payment 差异列
### Phase 3：月度对账回溯（估 2 点）
- [T-235] P2 月度汇总报表与重跑窗口

## 4. 依赖关系

T-234 依赖 payment 文件生成批次；核对先于文件生成完成。

## 5. 风险与回退

核对超时：告警并缩窗重跑；补单确认前不入账。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：核对任务 + 差异表 | 3 |
| Phase 2：补单生成 | 3 |
| Phase 3：月度对账回溯 | 2 |`},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 商户对账单 — T+1 文件按日生成", Pre: "商户 M210 昨日入账 99 元和 200 元，今日另有一笔 10 元交易，已开通下载权限。",
					Steps:    "1. 执行昨日业务日的 T+1 日批。\n2. 记录生成时间并按商户和日期下载 CSV。\n3. 核对表头、交易笔数和金额合计，再次下载比对。",
					Expected: "07:00 前可下载，只有昨日两行，合计 299 元，两次内容一致。", Result: "pass"},
				{ShardIdx: 1, Title: "[P1][US1] 商户对账单 — 金额不一致行打标", Pre: "同一订单渠道金额 100.00 元、账务金额 99.99 元，另备一笔金额一致的对照订单。",
					Steps:    "1. 导入两笔渠道记录。\n2. 执行账务核对并读取差异行。\n3. 按订单号查询补单队列及差额。",
					Expected: "仅差异行标记 amount_mismatch，产生一张差额 1 分的补单。", Result: "pass"},
			},
		},
		// ---- Sprint B: in flight, the kanban matrix ----
		{
			Title: "借据逾期提醒通知", Month: 11, Day: 16, SprintB: true,
			PRD: `# 借据逾期提醒通知（PRD）

## 背景
逾期借据目前仅 T+3 催收短信，客户体验差、M1 期流失高。

## 功能要求
1. M1/M3 分级提醒：M1 短信 + App 推送，M3 增加欠费明细与还款入口
2. 提醒渠道偏好：客户可设置短信/推送/免打扰

## 验收标准
- M1 提醒当日 10:00 前送达
- 免打扰客户不发送但留站内信`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v2.0.0",
			RelNote:          "Feature: 借据逾期提醒通知 发布 v2.0.0。M1/M3 分级提醒、渠道偏好。",
			RelRollback:      "关闭分级提醒任务，回退 T+3 统一短信。",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "M1/M3 分级提醒", Desc: "逾期等级驱动提醒内容与渠道组合。", Repos: []string{"loan"}},
				{Title: "提醒渠道偏好", Desc: "客户级渠道偏好设置，免打扰降级站内信。", Repos: []string{"reward"}},
			},
			Shards: []shardSeed{
				{Repo: "loan", Title: "逾期分级提醒引擎", Desc: "loan 侧日批扫描逾期借据，产出分级提醒指令。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：逾期分级提醒引擎（loan）

**所属功能**：借据逾期提醒通知
**微服务**：loan
**文档状态**：定稿（v1）

## 1. 背景与目标

逾期借据从 T+3 统一短信升级为 M1/M3 分级提醒：日批扫描 overdue 借据，按等级组装
提醒指令（M1 短信+推送、M3 加欠费明细与还款入口），M1 当日 10:00 前送达。

## 2. 用户场景

- US-1 作为逾期客户，我在 M1 期收到温和提醒（短信+推送），M3 期收到含欠费明细与还款入口的提醒。
- US-2 作为催收运营，我希望提醒指令产出可回溯（谁在何时被什么渠道触达）。

### 边界场景

- EC-1 同一借据同日只发一轮提醒，多借据合并为一条汇总。
- EC-2 借据当日结清：当日批扫描排除，不产生提醒。

## 3. 功能需求

- FR-001 MUST 日批扫描 overdue 借据并按 M1/M3 组装分级提醒指令。
- FR-002 MUST M1 提醒当日 10:00 前产出指令；M3 附欠费明细与还款链接。
- FR-003 MUST 提醒产出落 remind_logs（借据、等级、渠道组合、指令号）。
- FR-004 MUST 扫描游标可重跑（overdue_batches 语义）。

### 关键实体与数据

- loans/repayments：逾期等级判定来源（M1/M3 口径沿 overdue_level 枚举）。
- loan:overdue:{due_date}：扫描集合缓存；remind_logs 留痕。

## 4. 验收标准

- SC-101 M1 双渠道指令 10:00 前产出；M3 含明细与链接。
- SC-102 免打扰客户不产短信指令（由 reward 侧偏好过滤）。
- SC-103 同日多借据合并一条汇总提醒。

## 5. 假设与依赖

- 依赖 reward「提醒渠道分发」执行指令与偏好过滤。`,
					Plan: `# 实施方案：逾期分级提醒引擎（loan）

**规格基线**：系统需求规格「逾期分级提醒引擎（loan）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

日批扫描与分级 → 提醒指令队列 → 扫描游标与重跑。

## 2. 技术上下文

- Go 日批；逾期等级 M1/M3；指令经队列交 reward 分发。

## 3. 任务分解

### Phase 1：日批扫描与分级（估 3 点）
- [T-241] P1 overdue 扫描（集合缓存）与 M1/M3 分级
- [T-242] P2 多借据合并汇总
### Phase 2：提醒指令队列（估 3 点）
- [T-243] P1 分级 payload 组装（M3 含明细+还款链接）
- [T-244] P2 remind_logs 留痕与 10:00 截止控制
### Phase 3：扫描游标与重跑（估 2 点）
- [T-245] P1 游标推进与按日重跑
- [T-246] P2 回归用例

## 4. 依赖关系

T-243 依赖 reward 指令消费契约。

## 5. 风险与回退

扫描失败：游标不推进，次日补扫；指令重复由消费侧幂等。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：日批扫描与分级 | 3 |
| Phase 2：提醒指令队列 | 3 |
| Phase 3：扫描游标与重跑 | 2 |`, Pipeline: "success"},
				{ReqIdx: 1, Repo: "reward", Title: "提醒渠道分发", Desc: "reward 侧渠道偏好解析与多渠道分发。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：提醒渠道分发（reward）

**所属功能**：借据逾期提醒通知
**微服务**：reward
**文档状态**：定稿（v1）

## 1. 背景与目标

reward 承接提醒指令的渠道分发：解析客户渠道偏好（短信/推送/站内信/免打扰），
按偏好组合多渠道发送并回收送达回执；免打扰客户降级站内信。

## 2. 用户场景

- US-1 作为客户，我设置的渠道偏好被尊重——免打扰时不被短信打扰，但站内信可见。
- US-2 作为运营，我希望送达回执可统计，识别渠道失败率。

### 边界场景

- EC-1 渠道发送失败：同渠道重试 2 次后降级站内信并告警。
- EC-2 偏好为空：按渠道默认组合（M1 短信+推送）发送。

## 3. 功能需求

- FR-001 MUST 消费提醒指令并按 channel_prefs 解析渠道组合。
- FR-002 MUST 免打扰客户仅发站内信。
- FR-003 MUST 多渠道适配器（短信/推送/站内信）统一送达回执落库。
- FR-004 SHOULD 单指令分发 P99 < 3s。

### 关键实体与数据

- channel_prefs（customer_id × channel × enabled）。
- 送达回执表（指令号、渠道、状态、时间）。

## 4. 验收标准

- SC-101 M1 双渠道送达；免打扰仅站内信。
- SC-102 渠道失败重试 2 次后降级且告警。
- SC-103 送达回执可按日统计失败率。

## 5. 假设与依赖

- 依赖 loan「逾期分级提醒引擎」产出指令；渠道网关由既有三方通道承接。`,
					Plan: `# 实施方案：提醒渠道分发（reward）

**规格基线**：系统需求规格「提醒渠道分发（reward）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

偏好解析 → 多渠道适配器 → 送达回执。

## 2. 技术上下文

- Go；channel_prefs 表；短信/推送/站内信三适配器统一接口。

## 3. 任务分解

### Phase 1：偏好解析（估 2 点）
- [T-251] P1 指令消费与 channel_prefs 解析（空偏好默认组合）
### Phase 2：多渠道适配器（估 3 点）
- [T-252] P1 三渠道适配器与免打扰降级
- [T-253] P2 失败重试 2 次后降级站内信
### Phase 3：送达回执（估 2 点）
- [T-254] P1 回执落库与按日统计
- [T-255] P2 回归用例

## 4. 依赖关系

T-251 依赖 loan 指令契约。

## 5. 风险与回退

渠道网关抖动：重试+降级兜底；回执缺失走补偿对账。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：偏好解析 | 2 |
| Phase 2：多渠道适配器 | 3 |
| Phase 3：送达回执 | 2 |`},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 逾期提醒 — M1 短信+推送双渠道", Pre: "借据逾期 5 天且未还款，客户未配置渠道偏好，手机和推送设备均可达。",
					Steps:    "1. 09:00 启动逾期日批。\n2. 按借据号核对分级指令。\n3. 对照短信和推送回执及送达时间。",
					Expected: "命中 M1，10:00 前短信与推送各送达一条。", Result: "pass"},
				{Title: "[P1][US1] 逾期提醒 — M3 含欠费明细", Pre: "借据已归入 M3，未还本金 1000 元、利息 30 元，测试客户可查看还款页。",
					Steps:    "1. 运行逾期日批并找到该借据指令。\n2. 打开提醒核对本金和利息。\n3. 点击还款入口并核对借据号和应还合计。",
					Expected: "明细分别为 1000 元和 30 元，链接指向同一借据，应还 1030 元。", Result: "pass"},
				{ShardIdx: 1, Title: "[P2][US2] 逾期提醒 — 免打扰降级站内信", Pre: "一笔 M1 借据待提醒，客户已开启免打扰，三个渠道收件记录均为空。",
					Steps:    "1. 运行当日日批。\n2. 按客户号查看渠道选择记录。\n3. 比对站内信、短信及推送投递数。",
					Expected: "站内信保留一条该笔借据提醒，短信与推送均为零。"},
			},
		},
		{
			Title: "理财持仓收益展示", Month: 11, Day: 17, SprintB: true,
			PRD: `# 理财持仓收益展示（PRD）

## 背景
客户在持仓页只能看到昨日收益数字，缺少持仓维度拆解。

## 功能要求
1. 持仓收益聚合展示：昨日/本周/本月收益 + 按产品拆解
2. 净值缓存 600s，日终重估后失效（TBD：当日收益是否含在途份额）

## 验收标准
- 持仓页收益与账务日结一致
- 净值更新后 10 分钟内页面刷新`,
			EndState: "draft", RunMode: "waiting", RunNode: "B4",
			Reqs: []reqSeed{
				{Title: "持仓收益聚合展示", Desc: "昨日/本周/本月收益 + 产品维度拆解。", Ambiguity: "当日收益是否含在途份额待产品定", Repos: []string{"wealth"}},
				{Title: "净值缓存失效策略", Desc: "净值缓存 600s，日终重估后主动失效。", Repos: []string{"wealth"}},
			},
			Shards: []shardSeed{
				{Repo: "wealth", Title: "持仓收益聚合接口", Desc: "wealth 收益聚合接口与产品拆解。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：持仓收益聚合接口（wealth）

**所属功能**：理财持仓收益展示
**微服务**：wealth
**文档状态**：评审中（v1）

## 1. 背景与目标

持仓页从单一昨日收益数字升级为收益聚合：昨日/本周/本月收益 + 按产品拆解，
与账务日结口径一致。净值舍入精度统一 4 位（展示层再取 2 位），消除 2/4 位混用。

## 2. 用户场景

- US-1 作为理财客户，我在持仓页看到三档周期收益与产品拆解，数字与日结单一致。
- US-2 作为客户经理，向客户解释收益构成时按产品拆解逐项可核。

### 边界场景

- EC-1 在途份额（今日申购未确认）不计入当日收益（TBD：是否计入待产品定）。
- EC-2 无持仓客户返回空聚合而非报错。

## 3. 功能需求

- FR-001 MUST GET /api/v1/wealth/holdings/{customerId} 返回 yesterday/week/month 收益与产品拆解。
- FR-002 MUST 收益计算基于 holdings × nav_history，净值统一 4 位精度。
- FR-003 MUST 与账务日结口径对齐（日终重估后一致）。
- FR-004 SHOULD 聚合接口 P99 < 300ms（缓存命中）。

### 关键实体与数据

- holdings：持仓（customer_id、product_id、units）。
- nav_history：净值历史（product_id、nav_date、nav）。

## 4. 验收标准

- SC-101 三档收益与账务日结一致。
- SC-102 产品拆解合计等于总额。
- SC-103 在途份额不计入当日收益。

## 5. 假设与依赖

- 依赖净值缓存失效（同功能另一系统需求）保障净值新鲜度。`,
					Pipeline: "failed", PipelineErr: "单测 2 处失败：净值舍入精度（4 位 vs 2 位）"},
				{ReqIdx: 1, Repo: "wealth", Title: "净值缓存失效", Desc: "净值读缓存 600s + 日终重估主动失效。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：净值缓存失效（wealth）

**所属功能**：理财持仓收益展示
**微服务**：wealth
**文档状态**：评审中（v1）

## 1. 背景与目标

净值读缓存 wealth:nav:{product_id} TTL 600s；日终重估完成后批量删除当日 key，
保障「净值更新后 10 分钟内页面刷新」。回源读 nav_history 最新快照。

## 2. 用户场景

- US-1 作为理财客户，日终重估后 10 分钟内持仓页净值已是新值。
- US-2 作为运维，我希望缓存与库内净值有对账手段，防长期漂移。

### 边界场景

- EC-1 重估批量删除部分失败：失败 key 落补偿队列，TTL 自然过期兜底（≤10 分钟）。
- EC-2 回源期间并发请求：单飞（singleflight）合并回源。

## 3. 功能需求

- FR-001 MUST 净值读缓存 TTL 600s，回源读 nav_history 最新快照。
- FR-002 MUST 日终重估完成后批量删除当日涉及 key。
- FR-003 MUST 删除失败补偿（队列重试 + TTL 兜底）。
- FR-004 SHOULD 回源单飞合并并发。

### 关键实体与数据

- wealth:nav:{product_id}（string+json）。
- nav_history 为唯一事实源。

## 4. 验收标准

- SC-101 重估后 10 分钟内读到新净值。
- SC-102 缓存与库内净值每日对账一致。
- SC-103 回源并发被单飞合并。

## 5. 假设与依赖

- 依赖日终重估任务的完成事件作为失效触发。`},
			},
		},
		{
			Title: "信贷还款计划展期", Month: 11, Day: 17, SprintB: true,
			PRD: `# 信贷还款计划展期（PRD）

## 背景
客户临时资金紧张时只能整笔提前还款，缺少展期手段。

## 功能要求
1. 展期规则：最多展期 2 次、每次 3 个月，展期费率按剩余本金计
2. 展期后扣款日调整：顺延至展期后首期，代扣协议同步更新

## 验收标准
- 展期后还款计划重排无遗漏期次
- 展期费试算与实收一致`,
			EndState: "specified", RunMode: "running", RunNode: "B5",
			Reqs: []reqSeed{
				{Title: "展期规则与费用计算", Desc: "展期次数/期限/费率规则与试算。", Repos: []string{"loan"}},
				{Title: "展期后扣款日调整", Desc: "扣款日顺延与代扣协议同步。", Repos: []string{"payment"}},
			},
			Shards: []shardSeed{
				{Repo: "loan", Title: "展期规则引擎", Desc: "loan 展期规则校验、费用计算与计划重排。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：展期规则引擎（loan）

**所属功能**：信贷还款计划展期
**微服务**：loan
**文档状态**：定稿（v1）

## 1. 背景与目标

借据支持还款计划展期：最多 2 次、每次 3 个月，展期费 = 剩余本金 × 0.3%；
展期后还款计划重排（期次/金额/到期日），无遗漏期次。

## 2. 用户场景

- US-1 作为贷款客户，我资金紧张时申请展期，试算页看到费用与新计划再确认。
- US-2 作为信贷运营，我希望展期次数与费率由引擎硬校验，杜绝超限展期。

### 边界场景

- EC-1 已展期 2 次的借据再次申请：直接拒绝（RULE_EXCEEDED）。
- EC-2 展期与当期逾期并存：须先结清逾期再展期。
- EC-3 展期确认与扣款并发：以借据行锁串行化。

## 3. 功能需求

- FR-001 MUST 展期规则校验（≤2 次、每次 3 个月、费率 0.3%）。
- FR-002 MUST 展期费试算与实收一致（保留 2 位）。
- FR-003 MUST 展期确认后 repayments 重排（期次/金额/到期日）事务内完成。
- FR-004 MUST 展期台账留痕（次数、费率、操作渠道）。

### 关键实体与数据

- loans：展期次数字段。
- repayments：重排目标（期次、金额、到期日）。

## 4. 验收标准

- SC-101 第三次展期被拒；费用试算=实收。
- SC-102 重排后期次无遗漏、到期日顺延正确。
- SC-103 逾期借据须先结清再展期。

## 5. 假设与依赖

- 展期成功事件驱动 payment 侧扣款日调整（其「展期扣款日调整」系统需求）。`,
					SpecV2: `# 系统需求规格：展期规则引擎（loan）

**所属功能**：信贷还款计划展期
**微服务**：loan
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后评审意见——新增线上自主展期入口（FR-105，
> 柜面+App 双渠道）、重排增加宽限期 3 天（FR-103 调整）；费率与次数规则不变。

## 1. 背景与目标

借据支持还款计划展期：最多 2 次、每次 3 个月，展期费 = 剩余本金 × 0.3%；
展期后还款计划重排（期次/金额/到期日），无遗漏期次。

## 2. 用户场景

- US-1 作为贷款客户，我资金紧张时申请展期，试算页看到费用与新计划再确认。
- US-2 作为信贷运营，我希望展期次数与费率由引擎硬校验，杜绝超限展期。
- US-3 作为 App 用户，我希望不用跑柜面就能在线完成展期申请与确认（新增，v2）。

### 边界场景

- EC-1 已展期 2 次的借据再次申请：直接拒绝（RULE_EXCEEDED）。
- EC-2 展期与当期逾期并存：须先结清逾期再展期。
- EC-3 展期确认与扣款并发：以借据行锁串行化。
- EC-4 线上入口仅开放 M1 以内逾期借据（新增，v2）。

## 3. 功能需求

- FR-101 MUST 展期规则校验（≤2 次、每次 3 个月、费率 0.3%）。
- FR-102 MUST 展期费试算与实收一致（保留 2 位）。
- FR-103 MUST 展期确认后 repayments 重排（期次/金额/到期日 + 3 天宽限期）事务内完成（v2 调整）。
- FR-104 MUST 展期台账留痕（次数、费率、操作渠道）。
- FR-105 MUST App 线上展期申请/试算/确认入口，与柜面同规则（新增，v2）。

### 关键实体与数据

- loans：展期次数字段。
- repayments：重排目标（期次、金额、到期日、宽限期标志）。

## 4. 验收标准

- SC-101 第三次展期被拒；费用试算=实收。
- SC-102 重排后期次无遗漏、到期日顺延正确、宽限期 3 天生效（v2）。
- SC-103 逾期借据须先结清再展期。
- SC-104 线上与柜面展期同规则、台账同留痕（新增，v2）。

## 5. 假设与依赖

- 展期成功事件驱动 payment 侧扣款日调整（其「展期扣款日调整」系统需求）。`,
					Plan: `# 实施方案：展期规则引擎（loan）

**规格基线**：系统需求规格「展期规则引擎」v1（定稿）
**文档状态**：评审中（v1）

## 1. 概要

规则校验与试算先行，计划重排事务收口，展期台账与对账收尾。

## 2. 技术上下文

- Go；loans/repayments 表；重排走事务 + 借据行锁。
- 展期成功事件经事件总线驱动 payment 扣款日调整。

## 3. 任务分解

### Phase 1：规则校验与试算（估 3 点）

- [T-261] P1 次数/期限/费率校验（RULE_EXCEEDED 拒绝路径）。
- [T-262] P2 展期费试算（2 位精度，与实收一致性用例）。

### Phase 2：计划重排事务（估 4 点）

- [T-263] P1 repayments 重排（期次/金额/到期日）事务 + 行锁串行化。
- [T-264] P2 逾期并存校验（先结清再展期）。

### Phase 3：展期台账与对账（估 2 点）

- [T-265] P1 台账留痕（次数/费率/渠道）。
- [T-266] P2 重排结果对账（期次无遗漏扫描）。

## 4. 依赖关系

- T-263 依赖 T-261；payment 侧扣款日调整消费本侧事件（契约先行）。

## 5. 风险与回退

- 重排半途失败：事务回滚；台账记录失败尝试。
- 超限展期：引擎硬校验 + 台账对账双保险。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 4 |
| Phase 3 | 2 |
| 合计 | 9 |`, Pipeline: "coding"},
				{ReqIdx: 1, Repo: "payment", Title: "展期扣款日调整", Desc: "payment 代扣协议扣款日同步更新。", Assignee: "dev2@jiade.demo",
					Spec: `# 系统需求规格：展期扣款日调整（payment）

**所属功能**：信贷还款计划展期
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

展期成功后代扣协议的扣款日同步调整：消费 loan.extension_granted 事件，更新
deduction_agreements.next_due_date 并通知渠道方，保证后续代扣按新计划日执行。

## 2. 用户场景

- US-1 作为贷款客户，展期后我的代扣日自动顺延，不需要去渠道方重新签约。
- US-2 作为渠道对接运维，我希望协议更新失败有补偿与告警，而不是静默漂移。

### 边界场景

- EC-1 渠道方同步失败：协议置 pending_sync，补偿重试 3 次，仍失败转人工。
- EC-2 事件重复投递：按 (loan_id, extension_seq) 幂等。

## 3. 功能需求

- FR-001 MUST 消费 loan.extension_granted 更新 deduction_agreements.next_due_date。
- FR-002 MUST 渠道方同步通知（新扣款日），失败补偿重试 3 次。
- FR-003 MUST 消费幂等（loan_id + extension_seq）。
- FR-004 MUST 协议调整留痕（旧值/新值/事件号）。

### 关键实体与数据

- deduction_agreements：代扣协议（next_due_date、sync 状态）。
- 事件流水：extension_seq 对账。

## 4. 验收标准

- SC-101 展期后首次代扣按新计划日执行。
- SC-102 渠道同步失败 3 次后转人工并告警。
- SC-103 重复事件不产生二次调整。

## 5. 假设与依赖

- 依赖 loan「展期规则引擎」发出 extension_granted 事件。`,
					SpecV2: `# 系统需求规格：展期扣款日调整（payment）

**所属功能**：信贷还款计划展期
**微服务**：payment
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：与 loan v2 联动——宽限期 3 天语义同步到代扣（FR-103
> 调整）；新增渠道同步结果查询端点（FR-105）。

## 1. 背景与目标

展期成功后代扣协议的扣款日同步调整：消费 loan.extension_granted 事件，更新
deduction_agreements.next_due_date 并通知渠道方，保证后续代扣按新计划日执行。

## 2. 用户场景

- US-1 作为贷款客户，展期后我的代扣日自动顺延，不需要去渠道方重新签约。
- US-2 作为渠道对接运维，我希望协议更新失败有补偿与告警，而不是静默漂移。

### 边界场景

- EC-1 渠道方同步失败：协议置 pending_sync，补偿重试 3 次，仍失败转人工。
- EC-2 事件重复投递：按 (loan_id, extension_seq) 幂等。
- EC-3 宽限期内到账的扣款不视为逾期失败（新增，v2）。

## 3. 功能需求

- FR-101 MUST 消费 loan.extension_granted 更新 deduction_agreements.next_due_date。
- FR-102 MUST 渠道方同步通知（新扣款日），失败补偿重试 3 次。
- FR-103 MUST 宽限期（3 天）内的代扣尝试失败不标记违约，仅顺延重试（v2 调整）。
- FR-104 MUST 消费幂等（loan_id + extension_seq）与全量留痕（旧值/新值/事件号）。
- FR-105 MUST 提供渠道同步结果查询端点（按 loan_id 查 sync 状态与重试次数，新增 v2）。

### 关键实体与数据

- deduction_agreements：代扣协议（next_due_date、sync 状态、grace_flag）。
- 事件流水：extension_seq 对账。

## 4. 验收标准

- SC-101 展期后首次代扣按新计划日执行。
- SC-102 渠道同步失败 3 次后转人工并告警。
- SC-103 重复事件不产生二次调整。
- SC-104 宽限期内失败不违约、结果可查询（新增，v2）。

## 5. 假设与依赖

- 依赖 loan「展期规则引擎」发出 extension_granted 事件（含宽限期标志）。`,
					Plan: `# 实施方案：展期扣款日调整（payment）

**规格基线**：系统需求规格「展期扣款日调整」v1（定稿）
**文档状态**：评审中（v1）

## 1. 概要

事件消费与协议更新先行，渠道同步与失败补偿收口。

## 2. 技术上下文

- Go；deduction_agreements 表；渠道方同步走既有网关。
- 事件幂等键 loan_id + extension_seq。

## 3. 任务分解

### Phase 1：事件消费（估 2 点）

- [T-271] P1 extension_granted 消费者（幂等）与协议更新事务。

### Phase 2：协议更新 + 渠道同步（估 3 点）

- [T-272] P1 next_due_date 更新与渠道通知。
- [T-273] P2 pending_sync 补偿重试 3 次 + 人工转办。

### Phase 3：失败补偿（估 2 点）

- [T-274] P1 补偿队列与告警。
- [T-275] P2 回归：重复事件、渠道失败、留痕完整性。

## 4. 依赖关系

- T-271 依赖 loan 侧事件契约；渠道通知依赖网关联调。

## 5. 风险与回退

- 渠道长时间不同步：人工通道兜底；协议数据以本地为准。
- 事件丢失：对账任务按 extension_seq 扫描补发。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 2 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| 合计 | 7 |`, Pipeline: "waiting_review"},
			},
		},
		{
			Title: "支付失败原因码治理", Month: 11, Day: 16, SprintB: true,
			PRD: `# 支付失败原因码治理（PRD）

## 背景
企业网银商户看到「交易失败」就重复提交。客服需要区分余额不足、授权拒绝和结果不明，又不能暴露内部规则。

## 功能要求
1. US1 仅对失败订单展示标准码和处理建议；结果不明先查单，禁止自动重扣。
2. US2 核心按可用余额判断资金不足，冻结额不能用于支付。
3. US3 授权拒绝只输出通用原因，超时不算拒绝。
本期交付三个独立的 Go 服务方法，以固定输入联调，不接真实渠道、不改账务状态。

## 验收标准
- 回放 20 笔失败订单（12 笔 BAL_003、7 笔 RISK_DENIED、1 笔未知），已知码覆盖 95%，全部有文案。
- 未知码标记告警，不回显渠道原文。若出现误导重试，撤回展示层变更。`,
			EndState: "planned", RunMode: "waiting", RunNode: "B6",
			Reqs: []reqSeed{
				{Title: "失败码字典统一", Desc: "渠道码→标准码→文案三级映射与降级。", Repos: []string{"payment"}},
				{Title: "可用余额预检", Desc: "冻结资金不参与支付，返回统一余额不足原因。", Repos: []string{"core-banking"}},
				{Title: "授权原因脱敏", Desc: "区分拒绝与结果不明，隐藏规则和评分。", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "商户失败原因与处理建议", Desc: "将核心和授权输出投影为商户提示。", Assignee: "dev@jiade.demo",
					Spec: `# US1 · payment 失败结果契约
SagaEngine.FailureAdvice(status, code string) 返回含 Code、Message 字符串及 Alert 布尔值的结构。非 failed 返回零值，不改变状态。
## 映射
- BAL_003 → BALANCE_INSUFFICIENT / 余额不足，请补足后重试
- RISK_DENIED → DECLINED / 交易未获批准，请联系银行
- 其余含空码 → OTHER / 其他，请先查询订单状态，Alert=true；已知码不告警。
禁止透传输入、写账或调用重试。`,
					Plan: `# payment · 实施与回退
1. 在 internal/service/saga_test.go 用表驱动覆盖已知码、含敏感文本的未知码和 captured。
2. 在 internal/service/saga.go 添加只读映射；由调用方消费告警标记。
3. go test ./...；回放 12/7/1 样本，断言一次告警且无空文案。回退时撤销新方法及测试。`},
				{ReqIdx: 1, Repo: "core-banking", Title: "扣款前可用额判定", Desc: "根据账户快照与有效冻结生成 BAL_003。", Assignee: "dev@jiade.demo",
					Spec: `# US2 · core-banking 资金判定
BalanceQueryService.CheckFunds(account domain.Account, holds []domain.Hold, amount int64) (string, error)。同币种最小货币单位，不使用浮点。
仅减本账户 placed 冻结；逐笔扣减，超过剩余额时归零。可用额等于请求额通过（空码），不足返回 BAL_003。
非正请求、负余额或负有效冻结返回错误。不得更改输入或写分录。`,
					Plan: `# core-banking · 预检
1. 对照 internal/domain/account.go、hold.go，在 internal/service/balance_query_test.go 固定余额 10000、冻结 2500。
2. 在 internal/service/balance_query.go 实现只读检查，排除其他账户和已释放冻结，避免累计溢出。
3. go test ./...；覆盖超额冻结、非法输入与重复调用。回退只撤销预检，不触及过账。`},
				{ReqIdx: 2, Repo: "risk", Title: "授权结果对外投影", Desc: "将拒绝原因收敛为 RISK_DENIED，不暴露内部决策。", Assignee: "dev@jiade.demo",
					Spec: `# US3 · risk 授权边界
AuthorizationService.PublicCode(decision string) string：approve → 空码，deny → RISK_DENIED，timeout、空串或任何其他值 → UNKNOWN。
UNKNOWN 由支付侧提示先查单；不得返回原文、记录评分或触发新的授权。`,
					Plan: `# risk · 授权投影
1. 在 internal/service/authorization_test.go 构造 approve、deny、timeout 和夹带规则编号的未知值。
2. 在 internal/service/authorization.go 增加白名单映射，不引入网络依赖，不修改 ScoringService。
3. go test ./...；断言输出仅为约定三值，未知值不能放行。回退时撤销投影方法。`},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 失败码治理 — 标准码映射查询", Pre: "准备 19 笔 failed 订单，其中 12 笔 BAL_003、7 笔 RISK_DENIED，告警计数为零。",
					Steps:    "1. 逐笔调用 FailureAdvice。\n2. 按返回标准码统计数量并核对商户文案。\n3. 汇总 Alert 标志并比对订单原始状态。",
					Expected: "12 笔 BALANCE_INSUFFICIENT 提示补足余额，7 笔 DECLINED 提示联系银行，均不告警、不改状态。"},
				{Title: "[P2][US1] 失败码治理 — 未映射码降级", Pre: "准备 failed 订单，渠道返回未收录的 CHANNEL_X42，并备空码作为对照。",
					Steps:    "1. 用未知码调用 FailureAdvice。\n2. 传入空码重试查询。\n3. 检查两次返回的 Code、Message、Alert 及自动重试记录。",
					Expected: "均返回 OTHER，提示先查单，Alert=true；不回显原文，不触发支付重试。"},
				{Title: "[P1][US1] 成功订单不提示失败", Pre: "订单已 captured，历史失败码为 BAL_003，已记录成功扣款流水。",
					Steps:    "1. 读取订单当前状态。\n2. 携带历史码调用 FailureAdvice 两次。\n3. 核对提示、告警与原流水。",
					Expected: "两次 Code 和 Message 均为空，Alert=false，订单和扣款流水不变。"},
				{ShardIdx: 1, Title: "[P1][US2] 冻结边界", Pre: "账户 A 余额 10000 分，有效冻结 2500 分，另有已释放冻结 500 分及账户 B 的有效冻结 800 分。",
					Steps:    "1. 保存账户与冻结快照。\n2. 用同一快照分别调用 CheckFunds 检查 7500 和 7501 分。\n3. 重复第一笔检查并比对快照。",
					Expected: "7500 分两次均通过，7501 分返回 BAL_003，输入和账务流水不变。"},
				{ShardIdx: 2, Title: "[P1][US3] 授权超时", Pre: "准备授权结果样本 approve、deny、timeout、空串和未知值 RULE_42，记录授权调用次数。",
					Steps:    "1. 对批准和拒绝结果调用 PublicCode。\n2. 依次传入超时、空串和未知值。\n3. 比较返回码并核对授权调用次数。",
					Expected: "批准返回空码，拒绝返回 RISK_DENIED，其余均为 UNKNOWN；无规则原文，不重新授权。"},
			},
		},
		{
			Title: "贷款结清证明自动开具", Month: 11, Day: 16, SprintB: true,
			PRD: `# 贷款结清证明自动开具（PRD）

## 背景
结清证明目前人工开具，T+2 送达，客户投诉多。

## 功能要求
1. 结清后自动生成 PDF 证明并电子签
2. 金额大小写必须一致（防篡改校验）

## 验收标准
- 结清后 5 分钟内可下载
- 大小写金额校验通过`,
			EndState: "accepted", RunMode: "waiting", RunNode: "B8",
			RelVersion:  "v2.1.0",
			RelNote:     "贷款结清证明 v2.1.0 候选版：按结清版本生成并签署 PDF。发布前须复验角位为零的金额大写，核对通过前保留人工开具。",
			RelRollback: "关闭自动开具开关，回退人工工单。",
			Reqs: []reqSeed{
				{Title: "结清证明 PDF 电子签", Desc: "结清事件驱动 PDF 生成与电子签章。", Repos: []string{"loan"}},
			},
			Shards: []shardSeed{{Repo: "loan", Title: "结清事件幂等出证", Desc: "按借据和结清版本唯一出证。", Assignee: "dev2@jiade.demo",
				Spec: "# 结清证明\n仅 settled 且未偿本金为零可出证；借据号和结清版本相同则复用原件。金额大小写不符时禁止签章。",
				Plan: "# 出证流程\n在 internal/service 校验还款快照，按版本去重后调用签章适配器。go test ./... 验证重放与金额差异；超时转人工。"}},
			Cases: []caseSeed{{Title: "重复结清通知", Pre: "借据 L207 已结清，未偿本金为零，结清金额 1200.50 元，签章模拟器调用次数为零。",
				Steps:    "1. 发送 v1 结清事件并记录首次签章时间和证明编号。\n2. 重放同一版本并下载证明。\n3. 对比编号、金额大小写与签章次数。",
				Expected: "5 分钟内可下载，编号一致，仅签章一次，数字 1200.50 与壹仟贰佰元伍角一致。", Result: "pass"}},
		},
		{
			Title: "积分清零规则透明化", Month: 11, Day: 15, SprintB: true,
			PRD: `# 积分清零规则透明化（PRD）

## 背景
积分年底一次性清零，客户感知差、投诉集中。

## 功能要求
1. 清零前 30/7/1 天三档提醒
2. 积分明细页展示获取与过期时间轴

## 验收标准
- 提醒送达率 ≥99%
- 时间轴与账务口径一致`,
			EndState: "in_test", RunMode: "waiting", RunNode: "B7",
			Reqs: []reqSeed{
				{Title: "清零前 30 天提醒", Desc: "按过期批次三档提醒（30/7/1 天）。", Repos: []string{"reward"}},
			},
			Shards: []shardSeed{{Repo: "reward", Title: "积分过期提醒去重", Desc: "按批次计算剩余积分并分档提醒。", Assignee: "dev2@jiade.demo",
				Spec: "# 过期提醒\n按上海自然日计算，剩余 30、7、1 天且未用积分大于零时通知。同客户、批次、档位仅发送一次，明细展示批次起止日。",
				Plan: "# 分档日批\n在 internal/service 按批次汇总可用积分，用客户、批次和档位作为幂等键。go test ./... 覆盖跨年、重复日批和已用尽批次。"}},
			Cases: []caseSeed{{Title: "跨年提醒去重", Pre: "批次 E7 发放 100 积分、已用 40 积分，次年 1 月 1 日过期，短信通道正常应答。",
				Steps:    "1. 将上海业务日期设为 12 月 25 日。\n2. 连续运行两次过期日批。\n3. 按客户和批次核对发件记录、收件箱及积分时间轴。",
				Expected: "仅一条 7 天提醒，短信和时间轴均显示剩余 60 积分及次年 1 月 1 日到期。", Result: "pass"}},
		},
		{
			Title: "客户风险测评升级", Month: 11, Day: 16, SprintB: true,
			PRD: `# 客户风险测评升级（PRD）

## 背景
测评问卷 2019 版已过期，监管要求 2026 新版问卷与适当性匹配。

## 功能要求
1. 测评问卷版本化，旧版结果过渡期内有效
2. 适当性校验：产品风险等级 ≤ 客户等级

## 验收标准
- 过渡期内旧结果可交易低风险产品
- 新问卷分数与等级映射正确`,
			EndState: "draft", RunMode: "running", RunNode: "B2",
			Reqs: []reqSeed{
				{Title: "测评问卷版本化", Desc: "记录问卷版本、得分和风险等级；过渡期内旧结果仅可购买等级不高于客户等级的低风险产品，过期须重新测评。", Repos: []string{"customer"}},
			},
		},
		{
			Title: "信用卡账单分期费率透明化", Month: 11, Day: 16, SprintB: true,
			PRD: `# 信用卡账单分期费率透明化（PRD）

## 背景
分期手续费口径（近似折算 APR）展示缺失，监管要求明示年化利率。

## 功能要求
1. 分期页展示近似折算 APR（IRR 口径）
2. 手续费试算表：期数 × 每期手续费 × 总成本

## 验收标准
- APR 计算与监管口径一致（保留 2 位小数）
- 试算表与账单实收一致`,
			EndState: "draft", RunMode: "running", RunNode: "B3",
			Reqs: []reqSeed{
				{Title: "APR 展示口径", Desc: "按账单本金、各期还款日期与含手续费现金流计算 IRR，年化后保留两位小数；逐期费用之和须与账单实收一致。", Repos: []string{"core-banking"}},
			},
		},
		{
			Title: "跨境汇款 KYC 强化", Month: 11, Day: 15, SprintB: true,
			PRD: `# 跨境汇款 KYC 强化（PRD）

## 背景
跨境汇款收款方核验依赖人工抽查，反洗钱要求全量核验。

## 功能要求
1. 收款人名单核验：白名单 + 首次收款人强核验
2. 制裁名单筛查：汇款前全量筛查（TBD：名单源与更新频率待合规定）

## 验收标准
- 制裁名单命中拦截率 100%
- 白名单收款人秒级放行`,
			EndState: "draft", RunMode: "paused", RunNode: "B3",
			Reqs: []reqSeed{
				{Title: "收款人名单核验", Desc: "白名单 + 首次收款人强核验流程。", Repos: []string{"customer"}},
				{Title: "制裁名单筛查", Desc: "汇款前全量制裁名单筛查。", Ambiguity: "名单源（官方/第三方）与更新频率待合规确认", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "customer", Title: "收款人名单核验", Desc: "customer 收款人档案与白名单核验。", Assignee: "dev2@jiade.demo"},
				{ReqIdx: 1, Repo: "risk", Title: "制裁名单筛查接入", Desc: "risk 制裁名单服务接入与命中拦截。", Assignee: "dev2@jiade.demo"},
			},
		},
		{
			Title: "贵金属定投计划", Month: 11, Day: 15, SprintB: true,
			PRD: `# 贵金属定投计划（PRD）

## 背景
客户希望按周/月定投黄金积存，平滑价格波动。

## 功能要求
1. 定投扣款按计划日自动执行，失败重试 2 次
2. 定投份额与持仓合并展示

## 验收标准
- 扣款失败自动重试且不重复扣款
- 份额 T+1 入持仓`,
			EndState: "draft", RunMode: "rejected", RunNode: "B2",
			Reqs: []reqSeed{
				{Title: "定投扣款与失败重试", Desc: "合规放行后按周或月执行，按计划号与扣款日去重；明确失败最多重试两次，成功后 T+1 合并份额。", Repos: []string{"wealth"}},
			},
		},
		{
			Title: "财富产品详情页聚合", Month: 11, Day: 18, SprintB: true,
			PRD: `# 财富产品详情页聚合（PRD）

## 背景
产品要素在产品库、持仓、净值三处分散展示，详情页信息不全。

## 功能要求
1. 详情页聚合产品要素 + 当前净值 + 我的持仓
2. 净值走势图（近 30 天）

## 验收标准
- 三数据源一致
- 走势图加载 <1s`,
			EndState: "draft", RunMode: "none",
			Reqs: []reqSeed{
				{Title: "产品要素与持仓合并展示", Desc: "按产品号汇总期限、风险等级和最新净值，按当前客户展示确认份额；无持仓也可查看近 30 天走势。", Repos: []string{"wealth", "customer"}},
			},
		},
		{
			Title: "积分兑换商城", Month: 11, Day: 18, SprintB: true,
			PRD: `# 积分兑换商城（PRD）

## 背景
积分只能抵扣账单，兑换品类单一。

## 功能要求
1. 积分 + 现金混合支付兑换商品
2. 兑换库存扣减与超卖防护

## 验收标准
- 库存零超卖
- 混合支付金额计算正确`,
			EndState: "draft", RunMode: "none",
			Reqs: []reqSeed{
				{Title: "积分抵扣与库存扣减", Desc: "提交前列明消耗积分与现金差额，按订单预留库存；支付失败释放预留，最后一件商品并发兑换只能成功一单。", Repos: []string{"reward"}},
			},
		},
		{
			Title: "理财申购手续费积分试算", Month: 11, Day: 20, SprintB: true,
			PRD: `# 理财申购手续费积分试算
## 场景与范围
客户在确认页看不到最终手续费，反复撤单。试点仅对人民币申购展示估算，既不扣积分也不发起交易。
## 规则
US1 积分服务按 100 积分抵 1 元，仅使用整百积分。US2 理财服务最多抵手续费的一半，向下取整元，不得抵本金。两端交换整数分。
## 验收与退出
399 积分、599 分手续费应显示抵 200 分、实付 399 分。积分不可用则显示原费并标记未试算，不能阻断下单。若试算与账单不符，关闭预览，原申购流程不变。`,
			EndState: "planned", RunMode: "waiting", RunNode: "B6",
			Reqs: []reqSeed{
				{Title: "可兑换额度", Desc: "只读快照，保留不足整百的尾数。", Repos: []string{"reward"}},
				{Title: "申购费用预览", Desc: "展示抵扣、实付和降级状态。", Repos: []string{"wealth"}},
			},
			Shards: []shardSeed{
				{Repo: "reward", Title: "积分整百兑换报价", Desc: "以分返回可抵金额，不冻结积分。", Assignee: "dev@jiade.demo",
					Spec: `# US1 · reward 报价
EarningService.QuoteCents(a domain.PointsAccount) (int64, error) 返回 Balance/100*100 分。客户号为空或余额为负返回错误，余额不足 100 正常返回零。不得改变账户、写流水或发送事件。`,
					Plan: `# reward · 报价实现
1. 基于 internal/domain/points.go 在 internal/service/earning_test.go 编写 99、100、399 和负数用例。
2. 在 internal/service/earning.go 校验快照并先除后乘；不依赖理财仓库。
3. go test ./...；重复调用验证余额不变，回退时删除报价方法。`},
				{ReqIdx: 1, Repo: "wealth", Title: "申购手续费半价上限", Desc: "仅以手续费为基数计算实付。", Assignee: "dev@jiade.demo",
					Spec: `# US2 · wealth 费用明细
OrderService.PreviewFee(fee int64, quote *int64) 返回 Discount、Due（整数分）、Estimated 及错误。nil 报价返回原费、零抵扣、Estimated=false。有效报价取 min(报价, fee/200*100)，Due=fee-Discount，Estimated=true。负数或报价非整百报错，不修改订单。`,
					Plan: `# wealth · 试算实现
1. 在 internal/service/order_test.go 用本地报价 300 分覆盖 599、600 分边界及 nil。
2. 在 internal/service/order.go 新增纯计算方法，不请求积分服务，不触发申购。
3. go test ./...；验证抵扣与实付之和等于原费。回退时移除预览，原订单逻辑不变。`},
			},
			Cases: []caseSeed{
				{Title: "保留尾数", Pre: "有效客户账户余额为 399 积分，无在途兑换，已记录初始流水笔数。",
					Steps:    "1. 读取积分账户快照。\n2. 对同一快照连续两次调用 QuoteCents。\n3. 比对报价、余额与流水笔数。",
					Expected: "均报价 300 分，99 积分尾数不计价，余额仍为 399 积分且无新流水。"},
				{Title: "兑换下限", Pre: "为同一有效客户准备余额分别为 99、100 和 -1 积分的独立快照。",
					Steps:    "1. 用 99 积分快照调用 QuoteCents。\n2. 换用 100 积分快照。\n3. 传入负余额并核对错误与余额。",
					Expected: "前两次分别返回 0 分和 100 分且无错误，负余额报错，快照均不变。"},
				{ShardIdx: 1, Title: "半价取整", Pre: "人民币申购单未提交，本地积分报价为 300 分，手续费可切换为 599 或 600 分。",
					Steps:    "1. 调用 PreviewFee 试算 599 分。\n2. 报价不变，改为 600 分再次试算。\n3. 核对抵扣与实付之和、试算标记及订单状态。",
					Expected: "分别抵扣 200、300 分，实付 399、300 分；均标记已试算，不改本金、不提交订单。"},
				{ShardIdx: 1, Title: "积分不可用", Pre: "申购手续费 600 分，模拟积分服务无报价，另备有效的零分报价。",
					Steps:    "1. 用 nil 报价调用 PreviewFee。\n2. 换用零分报价再次调用。\n3. 比较 Estimated、实付金额及错误。",
					Expected: "均零抵扣、实付 600 分且不报错；缺失报价标记未试算，零分报价标记已试算。"},
			},
		},
	},

	volDefects: []volDefectSeed{
		{Title: "支付回调重复入账", Severity: "blocker", EndStatus: "open", FeatureKey: 0, Repo: "payment", Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			CaseNo: 1, Description: "大额支付复核通过后，回执超时引起的重复通知让同一笔付款再次扣账。",
			Pre:      "付款账户可用 120 万元，订单 P501 金额 50 万元，已挂起待复核。回调模拟器可延迟应答。",
			Steps:    "1. 审核通过 P501，记录决策号 R501。\n2. 首次扣账后延迟应答，让模拟器重送同一决策。\n3. 按订单号核对借方流水与可用余额。",
			Expected: "同一决策只恢复支付一次，借方仅一笔 50 万元，余额 70 万元。",
			Actual:   "P501 对应两笔不同流水号的 50 万元借记，可用余额仅余 20 万元。", Env: "预发 · payment v1.2.0 · risk 回调模拟器 / 核心账务沙箱"},
		{Title: "余额多币种小数位显示不一致", Severity: "minor", EndStatus: "open", FeatureKey: featMain, Repo: "core-banking", Reporter: "qa2@jiade.demo",
			Description: "缓存命中时外币余额丢失末尾零，企业网银同一账户刷新前后的显示精度不同。",
			Pre:         "人民币、美元和港币测试户各有 120.50，无冻结；三个账户的余额缓存均为空。",
			Steps:       "1. 分别查询三个账户的余额并保存响应。\n2. 在 300 秒内再次查询并确认缓存命中。\n3. 对比两轮 balance 和 available_balance 字符串。",
			Expected:    "三种币种两轮均返回 120.50，余额和可用额均保留两位小数。",
			Actual:      "第二轮美元和港币的可用额变为 120.5，人民币仍为 120.50。", Env: "联调 · core-banking v1.0.0 · Redis 余额缓存"},
		{Title: "限额校验误拦日累计未超限转账", Severity: "major", EndStatus: "in_progress", FeatureKey: featShowcase, Repo: "payment", Transitions: []string{"in_progress"}, Reporter: "qa@jiade.demo", Assignee: "dev2@jiade.demo",
			CaseNo: 1, Description: "上海时间跨日后的首笔转账仍占用昨日额度，客户被错误转入人工审核。",
			Pre:      "金卡客户单笔限额 50 万元、日限额 100 万元，当日无流水，余额充足。",
			Steps:    "1. 23:55 前完成两笔各 40 万元的行内转账。\n2. 次日 00:01 再发起 30 万元转账。\n3. 查看校验记录中的交易日、累计金额和工单。",
			Expected: "新交易日累计 30 万元，未超任一限额，直接放行。",
			Actual:   "校验沿用昨日 80 万元，累计值为 110 万元，新订单被挂起。", Env: "预发 · payment v1.1.0 · Asia/Shanghai 可控时钟",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "当日累计窗口跨零点重置的边界问题，修复中。"}}},
		{Title: "对账单 CSV 金额列错位", Severity: "major", EndStatus: "fixed", FeatureKey: 1, Repo: "payment", Transitions: []string{"in_progress", "fixed"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			CaseNo: 1, Description: "带千分位的金额在商户日对账文件中被拆列，财务导入程序无法读取差异标记。",
			Pre:      "商户 M210 昨日有 99.00 元和 1,234.56 元两笔已入账交易，渠道与账务金额一致。",
			Steps:    "1. 运行 T+1 文件生成任务。\n2. 在商户门户按昨日日期下载原始 CSV。\n3. 用逗号分隔解析，比较每行字段数及金额后的差异列。",
			Expected: "两行列数与表头一致，第二笔金额解析为 1234.56，差异列为空。",
			Actual:   "修复前第二行多一列，金额被拆成 1 和 234.56，差异列右移。", Env: "预发 · payment v1.3.0 · UTF-8 CSV 导出",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "千分位分隔符解析错误，已修复待验证。"}}},
		{Title: "KYC 材料重复提交未幂等", Severity: "minor", EndStatus: "verified", FeatureKey: 10, Repo: "customer", Transitions: []string{"in_progress", "fixed", "verified"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			Description: "首次收款人核验材料提交后页面未及时返回，重复提交产生两张人工核验单。",
			Pre:         "收款人 B17 尚未核验，准备同一套模拟材料与申请号 K17，核验队列为空。",
			Steps:       "1. 提交 K17 并延迟首个响应。\n2. 在首个响应返回前再次提交原申请。\n3. 按收款人和申请号查询核验队列。",
			Expected:    "两次提交返回同一核验单，队列中只有一条待办。",
			Actual:      "原版本生成两张待办；修复后重放 K17 仅保留一张，回归通过。", Env: "联调 · customer 现有收款人核验接口 · 模拟材料库",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "回归通过，关闭。"}}},
		{Title: "持仓收益夜间重估金额跳变", Severity: "major", EndStatus: "rejected", FeatureKey: 3, Repo: "wealth", Reason: "预期行为：日终重估窗口内收益滚动刷新，非缺陷；建议在页面加时间戳说明。", Transitions: []string{"rejected"}, Reporter: "qa2@jiade.demo",
			Description: "日终批处理中，持仓份额不变但收益分两次更新，页面未标注重估进度。",
			Pre:         "客户持有两只产品，当日无申赎，重估任务分两批发布净值。",
			Steps:       "1. 23:49 记录持仓收益合计。\n2. 23:55 首批发布后刷新详情。\n3. 00:10 再查合计并与两只产品明细核对。",
			Expected:    "按提报人理解，应在全部产品重估结束后一次展示新合计。",
			Actual:      "合计由 120 元变为 135 元，再变为 142 元；每次均等于当时的明细之和。", Env: "联调 · wealth 持仓页 · 23:50–00:10 重估窗口",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "重估窗口 23:50-00:10 属正常批处理，退回注册人确认。"}}},
		{Title: "积分过期提醒短信重复两条", Severity: "minor", EndStatus: "wont_fix", FeatureKey: 7, Repo: "reward", Reason: "渠道侧重试机制导致，短信平台已修复重试策略，本系统不修。", Transitions: []string{"wont_fix"}, Reporter: "qa@jiade.demo",
			CaseNo: 1, Description: "积分到期前七天，客户收到两条相同通知，需区分日批重跑与渠道重投。",
			Pre:      "批次 E7 剩余 60 积分，1 月 1 日过期；测试号码开通短信，网关使用旧版重试策略。",
			Steps:    "1. 12 月 25 日运行提醒日批。\n2. 首次送达后延迟网关回执至重试结束。\n3. 对照 reward 发件记录、网关投递记录与收件箱。",
			Expected: "同一客户、批次和档位只送达一条 60 积分到期提醒。",
			Actual:   "业务侧仅一条发送记录，网关同一消息号投递两次，手机收到两条短信。", Env: "预发 · reward 日批 · 短信网关联调通道",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "与短信平台确认，渠道侧已修复。"}}},
		{Title: "结清证明金额大小写不一致", Severity: "major", EndStatus: "open", FeatureKey: 6, Repo: "loan", Reporter: "qa2@jiade.demo",
			CaseNo: 1, Description: "结清金额角位为零时，大写金额漏掉分位，签章前的一致性检查未拦截。",
			Pre:      "借据 L208 已结清，未偿本金为零，结清金额 1002.05 元，尚未签发证明。",
			Steps:    "1. 发送 L208 的 v1 结清事件。\n2. 重放同一版本并下载返回的证明。\n3. 对照还款快照核验 PDF 两处金额和签章状态。",
			Expected: "大写为壹仟零贰元零伍分，数字为 1002.05；不一致时禁止签章并转人工。",
			Actual:   "两次取得同一份已签章 PDF，数字为 1002.05，大写却为壹仟零贰元整。", Env: "预发 · loan v2.1.0 候选版 · PDF 模板 / 模拟签章服务"},
	},

	volPipelines: []volPipelineSeed{
		{FeatureKey: 0, ShardIdx: 0, Status: "success", ServiceFile: "saga"},
		{FeatureKey: 0, ShardIdx: 1, Status: "success", ServiceFile: "authorization"},
		{FeatureKey: 2, ShardIdx: 0, Status: "success", ServiceFile: "overdue"},
		{FeatureKey: 3, ShardIdx: 0, Status: "failed", ServiceFile: "pricing", ErrText: "单测 2 失败：净值舍入精度（4 位 vs 2 位）"},
		{FeatureKey: 4, ShardIdx: 0, Status: "coding", Stage: "coding"},
		{FeatureKey: 4, ShardIdx: 1, Status: "waiting_review", Stage: "reporting"},
	},

	volChat: []chatSessionSeed{
		{Title: "限额配置讨论", Summary: "讨论了转账限额按客户等级配置与次日生效的口径。",
			Msgs: [][2]string{
				{"user", "转账限额是按客户等级配置吗？变更后什么时候生效？"},
				{"assistant", "根据平台内物料：行内转账限额按客户等级（普通/金卡/私行）配置，通过 customer 服务的限额参数接口管理，变更次日生效 [1]。"},
			}},
		{Title: "余额缓存策略",
			Msgs: [][2]string{
				{"user", "余额查询的缓存策略是什么？支付成功后会失效吗？"},
				{"assistant", "core-banking 余额查询使用 core:balance:{account_id} 缓存，TTL 300s；支付落账成功后按 saga 补偿顺序删除该 key（先落账后删 key）[1]。"},
			}},
	},

	gatePassComment:  "已核对本阶段交付范围及下游依赖，同意进入下一阶段。",
	rejectReason:     "合规评估未通过：定投类目需先完成合规评审再立项",
	reqRepoReasonFmt: "%s 负责以下业务范围：%s",
	defectDescFmt:    "%s\n\n实际结果：%s\n\n环境：%s",
	exploreTitleFmt:  "# 探索报告：%s\n\n",
	exploreLineFmt:   "- %s/internal/service · %s：%s\n",
	kbSpecFinalFmt:   "[%s] spec 定稿 v%d",
	kbReleaseFmt:     "[%s] 发布 %s",
	kbCaseSummaryFmt: "\n\n## 用例执行\n- 通过 %d\n- 待执行 %d\n- 失败 0\n",
	casePass:         "通过",
	casePending:      "待执行",
	acceptanceFmt:    "# 验收记录：%s\n\n",
	testEnv:          "预发",
	dbDescExtSuffix:  "（版本规划 2 扩展：见新增表）",
}
