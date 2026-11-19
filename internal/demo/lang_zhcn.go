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
	sprintAName: "迭代 1 · 支付账务基线",
	sprintBName: "迭代 2 · 财富信贷与体验",

	users: []userSeed{
		{Email: "pm@jiade.demo", Name: "林晓岚", Pass: "demo123", Group: "product"},
		{Email: "dev@jiade.demo", Name: "周明远", Pass: "demo123", Group: "development"},
		{Email: "qa@jiade.demo", Name: "吴倩文", Pass: "demo123", Group: "testing"},
		{Email: "ops@jiade.demo", Name: "郑凯", Pass: "demo123", Group: "operations"},
		{Email: "arch@jiade.demo", Name: "沈立群", Pass: "demo123", Group: "architect"},
		// sidebar IA §3/D4：project_admin 组（项目管理）持有 material:write——
		// 物料管理组（projects/repos/databases 菜单+CRUD）唯一非 admin 可见角色，e2e 物料可见性断言依赖此用户。
		{Email: "padmin@jiade.demo", Name: "方雨桐", Pass: "demo123", Group: "project_admin"},
		// volume pass 承接账号——新分片指派给王浩然而非周明远（implementation 页/kanban mine=1
		// 的 dev 视角契约钉死在 showcase 三分片），陈思远承接缺陷注册与评论。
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
	mainShardSpec: `# core-banking 分片：余额查询与缓存失效

## 接口
- GET /api/v1/accounts/{id}/balance：返回 balance/currency，P99 < 200ms。

## 缓存
- key：core:balance:{account_id}，TTL 300s，string+json。
- 支付落账成功后删除该 key（saga 补偿顺序：先落账后删 key）。

## 数据
- accounts：余额快照来源；ledger_entries 复式记账；holds 冻结扣减可用余额。`,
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
			Spec: "# payment 分片：转账限额校验\n\n## 接口\n- POST /api/v1/transfers 前置校验 single_limit / daily_limit。\n\n## 数据\n- transfer_limits：客户等级 × 限额类型；当日累计取 transfers 聚合。",
			Plan: "# payment 分片计划\n\n- Phase 1：限额表迁移与种子数据\n- Phase 2：校验切面 + 超限转人工事件\n- Phase 3：单测与回归"},
		{ReqIdx: 0, Repo: "risk", Title: "超限人工审核", Desc: "risk 接收超限事件落审核工单，审批结果回写支付。",
			Spec: "# risk 分片：超限人工审核\n\n## 流程\n- 消费 transfers.over_limit 事件 → 落 review_orders\n- 审批通过/拒绝后回调 payment 继续/终止。\n\n## 数据\n- review_orders、authorizations。",
			Plan: "# risk 分片计划\n\n- Phase 1：事件消费与工单落库\n- Phase 2：审批回调\n- Phase 3：对账用例"},
		{ReqIdx: 1, Repo: "customer", Title: "限额参数配置", Desc: "customer 提供客户等级与限额参数配置，变更次日生效。",
			Spec: "# customer 分片：限额参数配置\n\n## 接口\n- GET /api/v1/customers/{id}/limits\n- PUT /api/v1/customers/{id}/limits（次日生效）。\n\n## 数据\n- customers.kyc_level；customer_limits 快照表（生效日期）。",
			Plan: "# customer 分片计划\n\n- Phase 1：参数表与生效日期语义\n- Phase 2：配置接口 + 变更审计\n- Phase 3：缓存失效"},
	},
	showcaseCases: []caseSeed{
		{ReqIdx: 0, ShardIdx: 0, Title: "[P1][US1] 转账限额校验 — 单笔未超限放行", Pre: "Given 客户单笔限额 50 万", Steps: "When 转账 30 万", Expected: "Then 转账正常发起", Result: "pass"},
		{ReqIdx: 0, ShardIdx: 0, Title: "[P2][US1] 转账限额校验 — 单笔超限转人工", Pre: "Given 客户单笔限额 50 万", Steps: "When 转账 60 万", Expected: "Then 生成人工审核工单，支付挂起", Result: "pass"},
		{ReqIdx: 0, ShardIdx: 1, Title: "[P1][US1] 超限人工审核 — 拒绝后终止支付", Pre: "Given 存在待审核超限工单", Steps: "When 审核员拒绝", Expected: "Then 支付终止并通知客户", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P1][US2] 限额参数配置 — 变更次日生效", Pre: "Given 金卡客户日累计限额 100 万", Steps: "When 调整为 200 万当日转账", Expected: "Then 当日仍按 100 万校验，次日按 200 万", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P2][US2] 限额参数配置 — 等级缺失回退默认", Pre: "Given 客户等级字段为空", Steps: "When 查询限额", Expected: "Then 回退普通客户默认限额并告警", Result: ""},
	},
	showcaseExploration: "# 探索报告：行内转账限额管理\n\n- payment：transfers 表已有 amount/status；无限额表，需新增。\n- risk：review_orders 缺事件消费入口；authorizations 可复用。\n- customer：kyc_level 已有；限额配置需快照表支持次日生效。\n- 接口变更：payment +1（校验切面内部）、customer +2。",
	showcaseAcceptance:  "# 验收报告：系统需求 × 用例矩阵\n\n## 微服务 payment\n### 转账限额校验\n2/2 通过\n## 微服务 risk\n### 超限人工审核\n1/1 通过\n## 微服务 customer\n### 限额参数配置\n1/2（等级缺失回退待执行）\n\n未覆盖系统需求数：0",
	showcaseRelNote:     "Feature: 行内转账限额管理 发布 v1.1.0。限额校验上线，超限转人工，参数按客户等级配置次日生效。",
	showcaseRelRollback: "回滚切面开关 limit_check_enabled；工单数据保留。",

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
2. 复核工单 SLA 30 分钟，超时升级值班经理（TBD：升级渠道用电话还是 IM）

## 验收标准
- 超额支付生成工单且支付挂起
- 复核拒绝后支付终止并通知客户`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v1.2.0",
			RelNote:          "Feature: 大额支付人工复核 发布 v1.2.0。50 万门槛拦截、复核工单 SLA 上线。",
			RelRollback:      "关闭 big_payment_review_enabled 开关直连扣账；工单数据保留。",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "大额支付转人工复核", Desc: "单笔 50 万以上支付创建后生成复核工单，挂起扣账。", Ambiguity: "金额门槛按客户等级浮动还是统一 50 万，待监管口径确认", Repos: []string{"payment"}},
				{Title: "复核工单 SLA 30 分钟", Desc: "工单 30 分钟未处理升级值班经理。", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "支付前置人工复核拦截", Desc: "payment 支付创建链路前置复核拦截，挂起与放行回调。", Assignee: "dev2@jiade.demo",
					Spec: "# payment 分片：大额支付复核拦截\n\n## 接口\n- POST /api/v1/payments 金额 ≥ 500,000 时落 review 状态。\n- 复核回调放行后续跑 saga。\n\n## 数据\n- review_orders（工单号/SLA/状态）。",
					Plan: "# payment 分片计划\n\n- Phase 1：拦截切面 + 工单落库\n- Phase 2：复核回调续跑\n- Phase 3：SLA 超时升级事件", Pipeline: "success"},
				{Repo: "risk", Title: "复核工单流转与回调", Desc: "risk 承接复核工单，审批结论回写 payment。", Assignee: "dev2@jiade.demo",
					Spec: "# risk 分片：复核工单流转\n\n## 流程\n- 消费 payment.review_requested → 落 review_orders\n- 审批结论（approve/reject）回调 payment。\n\n## 数据\n- review_orders、authorizations。",
					Plan: "# risk 分片计划\n\n- Phase 1：工单消费与落库\n- Phase 2：审批回调 + SLA 升级\n- Phase 3：对账用例", Pipeline: "success"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 大额支付人工复核 — 50 万整额触发工单", Pre: "Given 客户单笔无免复核额度", Steps: "When 支付 50 万", Expected: "Then 生成复核工单且支付挂起", Result: "pass"},
				{Title: "[P2][US1] 大额支付人工复核 — 复核拒绝终止支付", Pre: "Given 存在待复核工单", Steps: "When 复核员拒绝", Expected: "Then 支付终止并通知客户", Result: "pass"},
				{Title: "[P1][US1] 大额支付人工复核 — 49.9 万直接放行", Pre: "Given 客户普通等级", Steps: "When 支付 49.9 万", Expected: "Then 不生成工单，支付直连扣账", Result: "pass"},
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
					Spec: "# payment 分片：对账文件生成\n\n## 任务\n- 日批聚合商户交易 → CSV（含差异标记列）。\n\n## 接口\n- GET /api/v1/merchants/{id}/statements?date=。",
					Plan: "# payment 分片计划\n\n- Phase 1：日批聚合任务\n- Phase 2：文件落对象存储 + 下载签名\n- Phase 3：重拉与对账用例"},
				{Repo: "core-banking", Title: "对账差异标记与流水核对", Desc: "core-banking 流水与渠道订单核对，差异落补单。", Assignee: "dev2@jiade.demo",
					Spec: "# core-banking 分片：差异核对\n\n## 流程\n- 渠道订单 × ledger_entries 逐笔核对\n- 差异行落 reconcile_diffs 并生成补单单据。\n\n## 数据\n- reconcile_diffs（diff_type: amount_missing/amount_mismatch）。",
					Plan: "# core-banking 分片计划\n\n- Phase 1：核对任务 + 差异表\n- Phase 2：补单单据生成\n- Phase 3：月度对账回溯"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 商户对账单 — T+1 文件按日生成", Pre: "Given 昨日有交易", Steps: "When 日批执行", Expected: "Then 07:00 前生成 CSV 可下载", Result: "pass"},
				{Title: "[P1][US1] 商户对账单 — 金额不一致行打标", Pre: "Given 渠道金额与账务金额差 1 分", Steps: "When 对账执行", Expected: "Then 该行 amount_mismatch 打标并生成补单", Result: "pass"},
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
					Spec: "# loan 分片：逾期分级提醒\n\n## 任务\n- 日批扫描 overdue 借据 → 按 M1/M3 组装提醒 payload。\n\n## 数据\n- loan:overdue:{due_date} 集合缓存；remind_logs。",
					Plan: "# loan 分片计划\n\n- Phase 1：日批扫描与分级\n- Phase 2：提醒指令队列\n- Phase 3：扫描游标与重跑", Pipeline: "success"},
				{Repo: "reward", Title: "提醒渠道分发", Desc: "reward 侧渠道偏好解析与多渠道分发。", Assignee: "dev2@jiade.demo",
					Spec: "# reward 分片：渠道分发\n\n## 流程\n- 消费 remind 指令 → 解析渠道偏好 → 短信/推送/站内信分发。\n\n## 数据\n- channel_prefs（customer_id × channel × enabled）。",
					Plan: "# reward 分片计划\n\n- Phase 1：偏好解析\n- Phase 2：多渠道适配器\n- Phase 3：送达回执"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 逾期提醒 — M1 短信+推送双渠道", Pre: "Given 借据逾期 5 天且未设偏好", Steps: "When 日批执行", Expected: "Then 短信与推送各一条", Result: "pass"},
				{Title: "[P1][US1] 逾期提醒 — M3 含欠费明细", Pre: "Given 借据逾期 95 天", Steps: "When 日批执行", Expected: "Then 提醒含欠费明细与还款链接", Result: "pass"},
				{Title: "[P2][US2] 逾期提醒 — 免打扰降级站内信", Pre: "Given 客户设免打扰", Steps: "When 日批执行", Expected: "Then 不发短信，仅站内信", Result: ""},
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
					Spec:     "# wealth 分片：收益聚合\n\n## 接口\n- GET /api/v1/wealth/holdings/{customerId} 返回 yesterday/week/month + 产品拆解。\n\n## 数据\n- holdings × nav_history 聚合。",
					Pipeline: "failed", PipelineErr: "单测 2 处失败：净值舍入精度（4 位 vs 2 位）"},
				{Repo: "wealth", Title: "净值缓存失效", Desc: "净值读缓存 600s + 日终重估主动失效。", Assignee: "dev2@jiade.demo",
					Spec: "# wealth 分片：净值缓存\n\n## 缓存\n- wealth:nav:{product_id} TTL 600s。\n- 日终重估完成后批量删除当日 key。\n\n## 一致性\n- 回源读 nav_history 最新快照。"},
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
					Spec: "# loan 分片：展期规则引擎\n\n## 规则\n- 展期 ≤2 次、每次 3 个月；费率 = 剩余本金 × 0.3%。\n\n## 数据\n- repayments 重排（期次/金额/到期日）。",
					Plan: "# loan 分片计划\n\n- Phase 1：规则校验与试算\n- Phase 2：计划重排事务\n- Phase 3：展期台账与对账", Pipeline: "coding"},
				{Repo: "payment", Title: "展期扣款日调整", Desc: "payment 代扣协议扣款日同步更新。", Assignee: "dev2@jiade.demo",
					Spec: "# payment 分片：扣款日调整\n\n## 流程\n- 展期成功事件 → 更新代扣协议扣款日 → 通知渠道方。\n\n## 数据\n- deduction_agreements.next_due_date。",
					Plan: "# payment 分片计划\n\n- Phase 1：事件消费\n- Phase 2：协议更新 + 渠道同步\n- Phase 3：失败补偿", Pipeline: "waiting_review"},
			},
		},
		{
			Title: "支付失败原因码治理", Month: 11, Day: 16, SprintB: true,
			PRD: `# 支付失败原因码治理（PRD）

## 背景
支付失败原因码各渠道各说各话，客服与商户都看不懂。

## 功能要求
1. 失败码字典统一：渠道码 → 平台标准码 → 用户文案 三级映射
2. 未映射码降级为「其他」并落监控告警

## 验收标准
- 字典覆盖 ≥95% 渠道码
- 商户侧可读文案 100% 输出`,
			EndState: "planned", RunMode: "waiting", RunNode: "B6",
			Reqs: []reqSeed{
				{Title: "失败码字典统一", Desc: "渠道码→标准码→文案三级映射与降级。", Repos: []string{"payment"}},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] 失败码治理 — 标准码映射查询", Pre: "Given 字典已配置", Steps: "When 查询渠道码 BAL_003", Expected: "Then 返回标准码 BALANCE_INSUFFICIENT 与文案", Result: ""},
				{Title: "[P2][US1] 失败码治理 — 未映射码降级", Pre: "Given 渠道新增未知码", Steps: "When 查询该码", Expected: "Then 返回「其他」并触发告警", Result: ""},
				{Title: "[P1][US2] 失败码治理 — 商户侧文案输出", Pre: "Given 商户拉取支付结果", Steps: "When 结果含失败码", Expected: "Then 响应携带可读文案字段", Result: ""},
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
			RelNote:     "Feature: 贷款结清证明自动开具 发布 v2.1.0（填写中）。自动 PDF + 电子签。",
			RelRollback: "关闭自动开具开关，回退人工工单。",
			Reqs: []reqSeed{
				{Title: "结清证明 PDF 电子签", Desc: "结清事件驱动 PDF 生成与电子签章。", Repos: []string{"loan"}},
			},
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
			EndState: "in_test", RunMode: "running", RunNode: "B7",
			Reqs: []reqSeed{
				{Title: "清零前 30 天提醒", Desc: "按过期批次三档提醒（30/7/1 天）。", Repos: []string{"reward"}},
			},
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
				{Title: "测评问卷版本化", Desc: "问卷版本管理与过渡期策略。", Repos: []string{"customer"}},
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
				{Title: "APR 展示口径", Desc: "IRR 口径近似折算年化利率展示。", Repos: []string{"core-banking"}},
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
				{Repo: "risk", Title: "制裁名单筛查接入", Desc: "risk 制裁名单服务接入与命中拦截。", Assignee: "dev2@jiade.demo"},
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
				{Title: "定投扣款与失败重试", Desc: "计划日自动扣款，失败重试 2 次。", Repos: []string{"wealth"}},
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
				{Title: "产品要素与持仓合并展示", Desc: "详情页三数据源聚合。", Repos: []string{"wealth", "customer"}},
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
				{Title: "积分抵扣与库存扣减", Desc: "混合支付与库存超卖防护。", Repos: []string{"reward"}},
			},
		},
	},

	volDefects: []volDefectSeed{
		{Title: "支付回调重复入账", Severity: "blocker", EndStatus: "open", FeatureKey: 5, Repo: "payment", Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo"},
		{Title: "余额多币种小数位显示不一致", Severity: "minor", EndStatus: "open", FeatureKey: featMain, Repo: "core-banking", Reporter: "qa2@jiade.demo"},
		{Title: "限额校验误拦日累计未超限转账", Severity: "major", EndStatus: "in_progress", FeatureKey: featShowcase, Repo: "payment", Transitions: []string{"in_progress"}, Reporter: "qa@jiade.demo", Assignee: "dev2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "当日累计窗口跨零点重置的边界问题，修复中。"}}},
		{Title: "对账单 CSV 金额列错位", Severity: "major", EndStatus: "fixed", FeatureKey: 1, Repo: "payment", Transitions: []string{"in_progress", "fixed"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "千分位分隔符解析错误，已修复待验证。"}}},
		{Title: "KYC 材料重复提交未幂等", Severity: "minor", EndStatus: "verified", FeatureKey: 10, Repo: "customer", Transitions: []string{"in_progress", "fixed", "verified"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "回归通过，关闭。"}}},
		{Title: "持仓收益夜间重估金额跳变", Severity: "major", EndStatus: "rejected", FeatureKey: 3, Repo: "wealth", Reason: "预期行为：日终重估窗口内收益滚动刷新，非缺陷；建议在页面加时间戳说明。", Transitions: []string{"rejected"}, Reporter: "qa2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "重估窗口 23:50-00:10 属正常批处理，退回注册人确认。"}}},
		{Title: "积分过期提醒短信重复两条", Severity: "minor", EndStatus: "wont_fix", FeatureKey: 7, Repo: "reward", Reason: "渠道侧重试机制导致，短信平台已修复重试策略，本系统不修。", Transitions: []string{"wont_fix"}, Reporter: "qa@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "与短信平台确认，渠道侧已修复。"}}},
		{Title: "结清证明金额大小写不一致", Severity: "major", EndStatus: "open", FeatureKey: 6, Repo: "loan", Reporter: "qa2@jiade.demo"},
	},

	volPipelines: []volPipelineSeed{
		{FeatureKey: 0, ShardIdx: 0, Status: "success"},
		{FeatureKey: 0, ShardIdx: 1, Status: "success"},
		{FeatureKey: 2, ShardIdx: 0, Status: "success"},
		{FeatureKey: 3, ShardIdx: 0, Status: "failed", ErrText: "单测 2 失败：净值舍入精度（4 位 vs 2 位）"},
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

	gatePassComment:  "demo 预置：通过",
	rejectReason:     "合规评估未通过：定投类目需先完成合规评审再立项",
	reqRepoReasonFmt: "演示种子：需求条目挂靠 %s",
	defectDescPrefix: "演示种子缺陷：",
	exploreTitleFmt:  "# 探索报告：%s\n\n",
	exploreLineFmt:   "- %s：%s 相关模块已定位，改动面收敛。\n",
	kbSpecFrozenFmt:  "[%s] spec 冻结 v%d",
	kbReleaseFmt:     "[%s] 发布 %s",
	kbCaseSummaryFmt: "\n\n## 用例执行\n- 通过 %d\n- 失败 0\n",
	testEnv:          "预发",
	dbDescExtSuffix:  "（迭代 2 扩展：见新增表）",
}
