// volume.go: the 2026-11-19 fixture thickening pass (spec 2026-11-19-demo-banking-fixture).
// Seeds a two-phase sprint narrative and enough rows that every sidebar page carries
// 5+ realistic items, with the three kanban boards full-column (spec §1.3/§4).
//
// Contract guardrails baked into the shapes below (demo spec §0.3 + architect report):
//   - waiting_gate runs park only on architect/testing/operations gates (B4/B6/B8) — the
//     dashboard e2e pins PM todos at exactly 1 (the untouched B1 run) and DEV at 0.
//     product/development stages (B2/B3/B5/B7) park as run=running with the node done.
//   - every new shard is assigned to dev2@jiade.demo, never dev@jiade.demo (the
//     implementation page + kanban mine=1 e2e views stay pinned to the showcase trio).
//   - archived knowledge for the new done features goes through saveAndIndexKnowledge so
//     the single raw-insert pending release_pkg (v1.0.0) stays globally unique.
package demo

import (
	"encoding/json"
	"fmt"
	"time"

	"sentia/internal/knotapi"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

// at builds a fixture timestamp inside the demo narrative windows
// (sprint A: 2026-10-26..11-08, sprint B: 2026-11-16..11-29).
func at(month, day int) time.Time { return time.Date(2026, time.Month(month), day, 10, 0, 0, 0, time.UTC) }

// volReq is one business-requirement entry with its repo spread (B2 shape).
type volReq struct {
	title, desc, ambiguity string
	repos                  []string // repo names for requirement_repos
}

// volShard is one system-requirement shard with its spec/plan/pipeline dressing.
type volShard struct {
	title, desc, spec, plan string
	repo                    string
	// pipeline: "" = none; otherwise a status from the pipeline domain.
	pipeline  string
	pipelineE string // Error text for failed pipelines
	assignee  string // user email; empty = unassigned
}

// volFeature is one fabricated feature: BRs, shards, cases, run shape, release, archive.
type volFeature struct {
	title, prd string
	month, day int // creation timestamp (narrative ordering)
	sprintB    bool
	endState   string // final feature state ("draft" stays put)
	// run shape: "done" | "waiting" | "running" | "paused" | "rejected" | "none"
	runMode string
	runNode string // the parking node for waiting/running/paused; the reject gate for "rejected"
	reqs    []volReq
	shards  []volShard
	cases   []model.TestCase
	// release, non-nil → a release row; archived only when endState == released.
	releaseVersion, releaseNote, rollbackNote string
	archiveKnowledge                          bool // frozen_spec per shard + release_pkg, all indexed
}

// volAPIs / volRedis / volEnums / volDBDesigns: the volume additions to the meta pages.
var volAPIs = []struct {
	Repo, Name, Method, Path, Group, Doc, Req, Resp string
}{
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
}

var volRedis = []struct {
	Repo, Pattern, TTL, Struct, Ser, Scene string
}{
	{"wealth", "wealth:nav:{product_id}", "600s", "string", "json", "净值缓存，日终重估后失效"},
	{"payment", "pay:daily_used:{customer_id}", "86400s", "string", "json", "日累计限额计数（自然日滚动）"},
	{"loan", "loan:overdue:{due_date}", "-1", "set", "json", "逾期借据集合，日批扫描"},
	{"customer", "cust:risk_assess:{customer_id}", "720h", "string", "json", "风险测评结果（问卷版本号随值）"},
	{"reward", "reward:points:{customer_id}", "3600s", "string", "json", "积分余额读缓存"},
}

// volDefects: one row per QA kanban column + all three severities (spec §2.7).
var volDefects = []struct {
	Title, Severity, EndStatus, Feature, Repo, Reason string
	Transitions                                       []string // path after create (open → …)
	Reporter                                          string
	Assignee                                          string // email, "" = unassigned
	Comments                                          []struct{ Author, Body string }
}{
	{"支付回调重复入账", "blocker", "open", "支付失败原因码治理", "payment", "", nil, "陈测试", "dev2@jiade.demo", nil},
	{"余额多币种小数位显示不一致", "minor", "open", "对公账户余额查询", "core-banking", "", nil, "陈测试", "", nil},
	{"限额校验误拦日累计未超限转账", "major", "in_progress", "行内转账限额管理", "payment", "", []string{"in_progress"}, "测试工程师", "dev2@jiade.demo",
		[]struct{ Author, Body string }{{"王开发", "当日累计窗口跨零点重置的边界问题，修复中。"}}},
	{"对账单 CSV 金额列错位", "major", "fixed", "商户收单对账单下载", "payment", "", []string{"in_progress", "fixed"}, "陈测试", "dev2@jiade.demo",
		[]struct{ Author, Body string }{{"王开发", "千分位分隔符解析错误，已修复待验证。"}}},
	{"KYC 材料重复提交未幂等", "minor", "verified", "跨境汇款 KYC 强化", "customer", "", []string{"in_progress", "fixed", "verified"}, "陈测试", "dev2@jiade.demo",
		[]struct{ Author, Body string }{{"陈测试", "回归通过，关闭。"}}},
	{"持仓收益夜间重估金额跳变", "major", "rejected", "理财持仓收益展示", "wealth", "预期行为：日终重估窗口内收益滚动刷新，非缺陷；建议在页面加时间戳说明。", []string{"rejected"}, "陈测试", "",
		[]struct{ Author, Body string }{{"王开发", "重估窗口 23:50-00:10 属正常批处理，退回注册人确认。"}}},
	{"积分过期提醒短信重复两条", "minor", "wont_fix", "积分清零规则透明化", "reward", "渠道侧重试机制导致，短信平台已修复重试策略，本系统不修。", []string{"wont_fix"}, "测试工程师", "",
		[]struct{ Author, Body string }{{"陈测试", "与短信平台确认，渠道侧已修复。"}}},
	{"结清证明金额大小写不一致", "major", "open", "贷款结清证明自动开具", "loan", "", nil, "陈测试", "", nil},
}

// volFeatures: the full fabricated matrix (spec §1/§2). Order = creation order.
var volFeatures = []volFeature{
	// ---- Sprint A: closed, released, archived ----
	{
		title: "大额支付人工复核", month: 10, day: 28,
		prd: `# 大额支付人工复核（PRD）

## 背景
单笔 50 万以上的支付目前直接放行，监管要求大额交易必须留痕复核。

## 功能要求
1. 单笔 ≥50 万的支付创建后进入人工复核工单，复核通过才继续扣账
2. 复核工单 SLA 30 分钟，超时升级值班经理（TBD：升级渠道用电话还是 IM）

## 验收标准
- 超额支付生成工单且支付挂起
- 复核拒绝后支付终止并通知客户`,
		endState: "released", runMode: "done",
		releaseVersion: "v1.2.0",
		releaseNote:   "Feature: 大额支付人工复核 发布 v1.2.0。50 万门槛拦截、复核工单 SLA 上线。",
		rollbackNote:  "关闭 big_payment_review_enabled 开关直连扣账；工单数据保留。",
		archiveKnowledge: true,
		reqs: []volReq{
			{title: "大额支付转人工复核", desc: "单笔 50 万以上支付创建后生成复核工单，挂起扣账。", ambiguity: "金额门槛按客户等级浮动还是统一 50 万，待监管口径确认", repos: []string{"payment"}},
			{title: "复核工单 SLA 30 分钟", desc: "工单 30 分钟未处理升级值班经理。", repos: []string{"risk"}},
		},
		shards: []volShard{
			{title: "支付前置人工复核拦截", desc: "payment 支付创建链路前置复核拦截，挂起与放行回调。", repo: "payment", assignee: "dev2@jiade.demo",
				spec: "# payment 分片：大额支付复核拦截\n\n## 接口\n- POST /api/v1/payments 金额 ≥ 500,000 时落 review 状态。\n- 复核回调放行后续跑 saga。\n\n## 数据\n- review_orders（工单号/SLA/状态）。",
				plan: "# payment 分片计划\n\n- Phase 1：拦截切面 + 工单落库\n- Phase 2：复核回调续跑\n- Phase 3：SLA 超时升级事件",
				pipeline: "success"},
			{title: "复核工单流转与回调", desc: "risk 承接复核工单，审批结论回写 payment。", repo: "risk", assignee: "dev2@jiade.demo",
				spec: "# risk 分片：复核工单流转\n\n## 流程\n- 消费 payment.review_requested → 落 review_orders\n- 审批结论（approve/reject）回调 payment。\n\n## 数据\n- review_orders、authorizations。",
				plan: "# risk 分片计划\n\n- Phase 1：工单消费与落库\n- Phase 2：审批回调 + SLA 升级\n- Phase 3：对账用例",
				pipeline: "success"},
		},
		cases: []model.TestCase{
			{Title: "[P1][US1] 大额支付人工复核 — 50 万整额触发工单", Preconditions: "Given 客户单笔无免复核额度", Steps: "When 支付 50 万", Expected: "Then 生成复核工单且支付挂起", EnvRuntime: "预发", Result: "pass"},
			{Title: "[P2][US1] 大额支付人工复核 — 复核拒绝终止支付", Preconditions: "Given 存在待复核工单", Steps: "When 复核员拒绝", Expected: "Then 支付终止并通知客户", EnvRuntime: "预发", Result: "pass"},
			{Title: "[P1][US1] 大额支付人工复核 — 49.9 万直接放行", Preconditions: "Given 客户普通等级", Steps: "When 支付 49.9 万", Expected: "Then 不生成工单，支付直连扣账", EnvRuntime: "预发", Result: "pass"},
		},
	},
	{
		title: "商户收单对账单下载", month: 11, day: 3,
		prd: `# 商户收单对账单下载（PRD）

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
		endState: "released", runMode: "done",
		releaseVersion: "v1.3.0",
		releaseNote:   "Feature: 商户收单对账单下载 发布 v1.3.0。T+1 对账文件 + 差异自动标记。",
		rollbackNote:  "停用对账文件定时任务；门户下载入口下线。",
		archiveKnowledge: true,
		reqs: []volReq{
			{title: "T+1 对账文件生成", desc: "每日 07:00 前生成商户维度对账 CSV。", repos: []string{"payment"}},
			{title: "对账差异自动标记与补单", desc: "渠道/账务金额不一致自动打标并生成补单单据。", repos: []string{"payment", "core-banking"}},
		},
		shards: []volShard{
			{title: "对账文件生成任务", desc: "payment 侧对账文件生成与门户下载接口。", repo: "payment", assignee: "dev2@jiade.demo",
				spec: "# payment 分片：对账文件生成\n\n## 任务\n- 日批聚合商户交易 → CSV（含差异标记列）。\n\n## 接口\n- GET /api/v1/merchants/{id}/statements?date=。",
				plan: "# payment 分片计划\n\n- Phase 1：日批聚合任务\n- Phase 2：文件落对象存储 + 下载签名\n- Phase 3：重拉与对账用例"},
			{title: "对账差异标记与流水核对", desc: "core-banking 流水与渠道订单核对，差异落补单。", repo: "core-banking", assignee: "dev2@jiade.demo",
				spec: "# core-banking 分片：差异核对\n\n## 流程\n- 渠道订单 × ledger_entries 逐笔核对\n- 差异行落 reconcile_diffs 并生成补单单据。\n\n## 数据\n- reconcile_diffs（diff_type: amount_missing/amount_mismatch）。",
				plan: "# core-banking 分片计划\n\n- Phase 1：核对任务 + 差异表\n- Phase 2：补单单据生成\n- Phase 3：月度对账回溯"},
		},
		cases: []model.TestCase{
			{Title: "[P1][US1] 商户对账单 — T+1 文件按日生成", Preconditions: "Given 昨日有交易", Steps: "When 日批执行", Expected: "Then 07:00 前生成 CSV 可下载", EnvRuntime: "预发", Result: "pass"},
			{Title: "[P1][US1] 商户对账单 — 金额不一致行打标", Preconditions: "Given 渠道金额与账务金额差 1 分", Steps: "When 对账执行", Expected: "Then 该行 amount_mismatch 打标并生成补单", EnvRuntime: "预发", Result: "pass"},
		},
	},
	// ---- Sprint B: in flight, the kanban matrix ----
	{
		title: "借据逾期提醒通知", month: 11, day: 16, sprintB: true,
		prd: `# 借据逾期提醒通知（PRD）

## 背景
逾期借据目前仅 T+3 催收短信，客户体验差、M1 期流失高。

## 功能要求
1. M1/M3 分级提醒：M1 短信 + App 推送，M3 增加欠费明细与还款入口
2. 提醒渠道偏好：客户可设置短信/推送/免打扰

## 验收标准
- M1 提醒当日 10:00 前送达
- 免打扰客户不发送但留站内信`,
		endState: "released", runMode: "done",
		releaseVersion: "v2.0.0",
		releaseNote:   "Feature: 借据逾期提醒通知 发布 v2.0.0。M1/M3 分级提醒、渠道偏好。",
		rollbackNote:  "关闭分级提醒任务，回退 T+3 统一短信。",
		archiveKnowledge: true,
		reqs: []volReq{
			{title: "M1/M3 分级提醒", desc: "逾期等级驱动提醒内容与渠道组合。", repos: []string{"loan"}},
			{title: "提醒渠道偏好", desc: "客户级渠道偏好设置，免打扰降级站内信。", repos: []string{"reward"}},
		},
		shards: []volShard{
			{title: "逾期分级提醒引擎", desc: "loan 侧日批扫描逾期借据，产出分级提醒指令。", repo: "loan", assignee: "dev2@jiade.demo",
				spec: "# loan 分片：逾期分级提醒\n\n## 任务\n- 日批扫描 overdue 借据 → 按 M1/M3 组装提醒 payload。\n\n## 数据\n- loan:overdue:{due_date} 集合缓存；remind_logs。",
				plan: "# loan 分片计划\n\n- Phase 1：日批扫描与分级\n- Phase 2：提醒指令队列\n- Phase 3：扫描游标与重跑",
				pipeline: "success"},
			{title: "提醒渠道分发", desc: "reward 侧渠道偏好解析与多渠道分发。", repo: "reward", assignee: "dev2@jiade.demo",
				spec: "# reward 分片：渠道分发\n\n## 流程\n- 消费 remind 指令 → 解析渠道偏好 → 短信/推送/站内信分发。\n\n## 数据\n- channel_prefs（customer_id × channel × enabled）。",
				plan: "# reward 分片计划\n\n- Phase 1：偏好解析\n- Phase 2：多渠道适配器\n- Phase 3：送达回执"},
		},
		cases: []model.TestCase{
			{Title: "[P1][US1] 逾期提醒 — M1 短信+推送双渠道", Preconditions: "Given 借据逾期 5 天且未设偏好", Steps: "When 日批执行", Expected: "Then 短信与推送各一条", EnvRuntime: "预发", Result: "pass"},
			{Title: "[P1][US1] 逾期提醒 — M3 含欠费明细", Preconditions: "Given 借据逾期 95 天", Steps: "When 日批执行", Expected: "Then 提醒含欠费明细与还款链接", EnvRuntime: "预发", Result: "pass"},
			{Title: "[P2][US2] 逾期提醒 — 免打扰降级站内信", Preconditions: "Given 客户设免打扰", Steps: "When 日批执行", Expected: "Then 不发短信，仅站内信", EnvRuntime: "预发", Result: ""},
		},
	},
	{
		title: "理财持仓收益展示", month: 11, day: 17, sprintB: true,
		prd: `# 理财持仓收益展示（PRD）

## 背景
客户在持仓页只能看到昨日收益数字，缺少持仓维度拆解。

## 功能要求
1. 持仓收益聚合展示：昨日/本周/本月收益 + 按产品拆解
2. 净值缓存 600s，日终重估后失效（TBD：当日收益是否含在途份额）

## 验收标准
- 持仓页收益与账务日结一致
- 净值更新后 10 分钟内页面刷新`,
		endState: "draft", runMode: "waiting", runNode: "B4",
		reqs: []volReq{
			{title: "持仓收益聚合展示", desc: "昨日/本周/本月收益 + 产品维度拆解。", ambiguity: "当日收益是否含在途份额待产品定", repos: []string{"wealth"}},
			{title: "净值缓存失效策略", desc: "净值缓存 600s，日终重估后主动失效。", repos: []string{"wealth"}},
		},
		shards: []volShard{
			{title: "持仓收益聚合接口", desc: "wealth 收益聚合接口与产品拆解。", repo: "wealth", assignee: "dev2@jiade.demo",
				spec: "# wealth 分片：收益聚合\n\n## 接口\n- GET /api/v1/wealth/holdings/{customerId} 返回 yesterday/week/month + 产品拆解。\n\n## 数据\n- holdings × nav_history 聚合。",
				pipeline: "failed", pipelineE: "单测 2 处失败：净值舍入精度（4 位 vs 2 位）"},
			{title: "净值缓存失效", desc: "净值读缓存 600s + 日终重估主动失效。", repo: "wealth", assignee: "dev2@jiade.demo",
				spec: "# wealth 分片：净值缓存\n\n## 缓存\n- wealth:nav:{product_id} TTL 600s。\n- 日终重估完成后批量删除当日 key。\n\n## 一致性\n- 回源读 nav_history 最新快照。"},
		},
	},
	{
		title: "信贷还款计划展期", month: 11, day: 17, sprintB: true,
		prd: `# 信贷还款计划展期（PRD）

## 背景
客户临时资金紧张时只能整笔提前还款，缺少展期手段。

## 功能要求
1. 展期规则：最多展期 2 次、每次 3 个月，展期费率按剩余本金计
2. 展期后扣款日调整：顺延至展期后首期，代扣协议同步更新

## 验收标准
- 展期后还款计划重排无遗漏期次
- 展期费试算与实收一致`,
		endState: "specified", runMode: "running", runNode: "B5",
		reqs: []volReq{
			{title: "展期规则与费用计算", desc: "展期次数/期限/费率规则与试算。", repos: []string{"loan"}},
			{title: "展期后扣款日调整", desc: "扣款日顺延与代扣协议同步。", repos: []string{"payment"}},
		},
		shards: []volShard{
			{title: "展期规则引擎", desc: "loan 展期规则校验、费用计算与计划重排。", repo: "loan", assignee: "dev2@jiade.demo",
				spec: "# loan 分片：展期规则引擎\n\n## 规则\n- 展期 ≤2 次、每次 3 个月；费率 = 剩余本金 × 0.3%。\n\n## 数据\n- repayments 重排（期次/金额/到期日）。",
				plan: "# loan 分片计划\n\n- Phase 1：规则校验与试算\n- Phase 2：计划重排事务\n- Phase 3：展期台账与对账",
				pipeline: "coding"},
			{title: "展期扣款日调整", desc: "payment 代扣协议扣款日同步更新。", repo: "payment", assignee: "dev2@jiade.demo",
				spec: "# payment 分片：扣款日调整\n\n## 流程\n- 展期成功事件 → 更新代扣协议扣款日 → 通知渠道方。\n\n## 数据\n- deduction_agreements.next_due_date。",
				plan: "# payment 分片计划\n\n- Phase 1：事件消费\n- Phase 2：协议更新 + 渠道同步\n- Phase 3：失败补偿",
				pipeline: "waiting_review"},
		},
	},
	{
		title: "支付失败原因码治理", month: 11, day: 16, sprintB: true,
		prd: `# 支付失败原因码治理（PRD）

## 背景
支付失败原因码各渠道各说各话，客服与商户都看不懂。

## 功能要求
1. 失败码字典统一：渠道码 → 平台标准码 → 用户文案 三级映射
2. 未映射码降级为「其他」并落监控告警

## 验收标准
- 字典覆盖 ≥95% 渠道码
- 商户侧可读文案 100% 输出`,
		endState: "planned", runMode: "waiting", runNode: "B6",
		reqs: []volReq{
			{title: "失败码字典统一", desc: "渠道码→标准码→文案三级映射与降级。", repos: []string{"payment"}},
		},
		cases: []model.TestCase{
			{Title: "[P1][US1] 失败码治理 — 标准码映射查询", Preconditions: "Given 字典已配置", Steps: "When 查询渠道码 BAL_003", Expected: "Then 返回标准码 BALANCE_INSUFFICIENT 与文案", EnvRuntime: "预发", Result: ""},
			{Title: "[P2][US1] 失败码治理 — 未映射码降级", Preconditions: "Given 渠道新增未知码", Steps: "When 查询该码", Expected: "Then 返回「其他」并触发告警", EnvRuntime: "预发", Result: ""},
			{Title: "[P1][US2] 失败码治理 — 商户侧文案输出", Preconditions: "Given 商户拉取支付结果", Steps: "When 结果含失败码", Expected: "Then 响应携带可读文案字段", EnvRuntime: "预发", Result: ""},
		},
	},
	{
		title: "贷款结清证明自动开具", month: 11, day: 16, sprintB: true,
		prd: `# 贷款结清证明自动开具（PRD）

## 背景
结清证明目前人工开具，T+2 送达，客户投诉多。

## 功能要求
1. 结清后自动生成 PDF 证明并电子签
2. 金额大小写必须一致（防篡改校验）

## 验收标准
- 结清后 5 分钟内可下载
- 大小写金额校验通过`,
		endState: "accepted", runMode: "waiting", runNode: "B8",
		releaseVersion: "v2.1.0",
		releaseNote:   "Feature: 贷款结清证明自动开具 发布 v2.1.0（填写中）。自动 PDF + 电子签。",
		rollbackNote:  "关闭自动开具开关，回退人工工单。",
		reqs: []volReq{
			{title: "结清证明 PDF 电子签", desc: "结清事件驱动 PDF 生成与电子签章。", repos: []string{"loan"}},
		},
	},
	{
		title: "积分清零规则透明化", month: 11, day: 15, sprintB: true,
		prd: `# 积分清零规则透明化（PRD）

## 背景
积分年底一次性清零，客户感知差、投诉集中。

## 功能要求
1. 清零前 30/7/1 天三档提醒
2. 积分明细页展示获取与过期时间轴

## 验收标准
- 提醒送达率 ≥99%
- 时间轴与账务口径一致`,
		endState: "in_test", runMode: "running", runNode: "B7",
		reqs: []volReq{
			{title: "清零前 30 天提醒", desc: "按过期批次三档提醒（30/7/1 天）。", repos: []string{"reward"}},
		},
	},
	{
		title: "客户风险测评升级", month: 11, day: 16, sprintB: true,
		prd: `# 客户风险测评升级（PRD）

## 背景
测评问卷 2019 版已过期，监管要求 2026 新版问卷与适当性匹配。

## 功能要求
1. 测评问卷版本化，旧版结果过渡期内有效
2. 适当性校验：产品风险等级 ≤ 客户等级

## 验收标准
- 过渡期内旧结果可交易低风险产品
- 新问卷分数与等级映射正确`,
		endState: "draft", runMode: "running", runNode: "B2",
		reqs: []volReq{
			{title: "测评问卷版本化", desc: "问卷版本管理与过渡期策略。", repos: []string{"customer"}},
		},
	},
	{
		title: "信用卡账单分期费率透明化", month: 11, day: 16, sprintB: true,
		prd: `# 信用卡账单分期费率透明化（PRD）

## 背景
分期手续费口径（近似折算 APR）展示缺失，监管要求明示年化利率。

## 功能要求
1. 分期页展示近似折算 APR（IRR 口径）
2. 手续费试算表：期数 × 每期手续费 × 总成本

## 验收标准
- APR 计算与监管口径一致（保留 2 位小数）
- 试算表与账单实收一致`,
		endState: "draft", runMode: "running", runNode: "B3",
		reqs: []volReq{
			{title: "APR 展示口径", desc: "IRR 口径近似折算年化利率展示。", repos: []string{"core-banking"}},
		},
	},
	{
		title: "跨境汇款 KYC 强化", month: 11, day: 15, sprintB: true,
		prd: `# 跨境汇款 KYC 强化（PRD）

## 背景
跨境汇款收款方核验依赖人工抽查，反洗钱要求全量核验。

## 功能要求
1. 收款人名单核验：白名单 + 首次收款人强核验
2. 制裁名单筛查：汇款前全量筛查（TBD：名单源与更新频率待合规定）

## 验收标准
- 制裁名单命中拦截率 100%
- 白名单收款人秒级放行`,
		endState: "draft", runMode: "paused", runNode: "B3",
		reqs: []volReq{
			{title: "收款人名单核验", desc: "白名单 + 首次收款人强核验流程。", repos: []string{"customer"}},
			{title: "制裁名单筛查", desc: "汇款前全量制裁名单筛查。", ambiguity: "名单源（官方/第三方）与更新频率待合规确认", repos: []string{"risk"}},
		},
		shards: []volShard{
			{title: "收款人名单核验", desc: "customer 收款人档案与白名单核验。", repo: "customer", assignee: "dev2@jiade.demo"},
			{title: "制裁名单筛查接入", desc: "risk 制裁名单服务接入与命中拦截。", repo: "risk", assignee: "dev2@jiade.demo"},
		},
	},
	{
		title: "贵金属定投计划", month: 11, day: 15, sprintB: true,
		prd: `# 贵金属定投计划（PRD）

## 背景
客户希望按周/月定投黄金积存，平滑价格波动。

## 功能要求
1. 定投扣款按计划日自动执行，失败重试 2 次
2. 定投份额与持仓合并展示

## 验收标准
- 扣款失败自动重试且不重复扣款
- 份额 T+1 入持仓`,
		endState: "draft", runMode: "rejected", runNode: "B2",
		reqs: []volReq{
			{title: "定投扣款与失败重试", desc: "计划日自动扣款，失败重试 2 次。", repos: []string{"wealth"}},
		},
	},
	{
		title: "财富产品详情页聚合", month: 11, day: 18, sprintB: true,
		prd: `# 财富产品详情页聚合（PRD）

## 背景
产品要素在产品库、持仓、净值三处分散展示，详情页信息不全。

## 功能要求
1. 详情页聚合产品要素 + 当前净值 + 我的持仓
2. 净值走势图（近 30 天）

## 验收标准
- 三数据源一致
- 走势图加载 <1s`,
		endState: "draft", runMode: "none",
		reqs: []volReq{
			{title: "产品要素与持仓合并展示", desc: "详情页三数据源聚合。", repos: []string{"wealth", "customer"}},
		},
	},
	{
		title: "积分兑换商城", month: 11, day: 18, sprintB: true,
		prd: `# 积分兑换商城（PRD）

## 背景
积分只能抵扣账单，兑换品类单一。

## 功能要求
1. 积分 + 现金混合支付兑换商品
2. 兑换库存扣减与超卖防护

## 验收标准
- 库存零超卖
- 混合支付金额计算正确`,
		endState: "draft", runMode: "none",
		reqs: []volReq{
			{title: "积分抵扣与库存扣减", desc: "混合支付与库存超卖防护。", repos: []string{"reward"}},
		},
	},
}

// seedVolume is the thickening pass entry: users, volume entities, runs, defects,
// meta-page additions and chat history (spec §2).
func seedVolume(st *store.Store, projectID, sprintAID, sprintBID int64, repoIDs map[string]int64, dbIDs map[string]int64) error {
	ids, err := volUserIDs(st)
	if err != nil {
		return err
	}
	featByTitle := map[string]*model.Feature{}
	for i := range volFeatures {
		fx := &volFeatures[i]
		f, err := forgeFeature(st, fx, projectID, sprintAID, sprintBID, repoIDs, ids)
		if err != nil {
			return fmt.Errorf("volume feature %s: %w", fx.title, err)
		}
		featByTitle[fx.title] = f
	}
	// Defect anchors may reference the two original features (main + showcase) —
	// resolve them from the DB by title.
	for _, title := range []string{"对公账户余额查询", "行内转账限额管理"} {
		var f model.Feature
		if err := st.DB().Where("title = ?", title).First(&f).Error; err == nil {
			fc := f
			featByTitle[title] = &fc
		}
	}
	if err := seedVolumePipelines(st, featByTitle, repoIDs, ids); err != nil {
		return err
	}
	if err := seedVolumeDefects(st, featByTitle, repoIDs, ids); err != nil {
		return err
	}
	if err := seedVolumeMeta(st, repoIDs, dbIDs); err != nil {
		return err
	}
	if err := seedVolumePerception(st, repoIDs); err != nil {
		return err
	}
	seedVolumeChat(st, ids)
	logx.L().Info(fmt.Sprintf("demo: volume pass done — features=%d defects=%d apis=+%d redis=+%d", len(volFeatures), len(volDefects), len(volAPIs), len(volRedis)))
	return nil
}

// volUserIDs resolves the demo accounts the volume rows reference (assignees, reporters).
func volUserIDs(st *store.Store) (map[string]int64, error) {
	out := map[string]int64{}
	for _, email := range []string{"pm@jiade.demo", "dev@jiade.demo", "qa@jiade.demo", "ops@jiade.demo", "arch@jiade.demo", "dev2@jiade.demo", "qa2@jiade.demo"} {
		u, err := st.GetUserByEmail(email)
		if err != nil {
			return nil, err
		}
		out[email] = u.ID
	}
	return out, nil
}

// forgeFeature lands one volFeature: BRs → shard SRs (+spec/plan) → cases → run →
// release → archive. Feature timestamps ride the narrative windows.
func forgeFeature(st *store.Store, fx *volFeature, projectID, sprintAID, sprintBID int64, repoIDs map[string]int64, ids map[string]int64) (*model.Feature, error) {
	sprintID := sprintAID
	if fx.sprintB {
		sprintID = sprintBID
	}
	f := &model.Feature{ProjectID: projectID, Title: fx.title, Description: fx.prd, IterationID: sprintID, CreatedBy: "产品经理"}
	if err := st.CreateFeature(f); err != nil {
		return nil, err
	}
	ts := at(fx.month, fx.day)
	if err := st.DB().Model(f).Updates(map[string]any{"created_at": ts, "updated_at": ts}).Error; err != nil {
		return nil, err
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID, Title: "Feature: " + fx.title, Text: fx.title + "\n" + fx.prd})

	// B1 entries + B2 spreads.
	reqs := make([]model.Requirement, len(fx.reqs))
	for i, r := range fx.reqs {
		reqs[i] = model.Requirement{FeatureID: f.ID, Title: r.title, Description: r.desc, Ambiguity: r.ambiguity, CreatedAt: ts}
	}
	if len(reqs) > 0 {
		if err := st.ReplaceRequirements(f.ID, reqs); err != nil {
			return nil, err
		}
	}
	repoSet := map[int64]bool{}
	for i, r := range fx.reqs {
		rr := []model.RequirementRepo{}
		for _, name := range r.repos {
			rr = append(rr, model.RequirementRepo{RequirementID: reqs[i].ID, RepoID: repoIDs[name], RepoName: name, Reason: "演示种子：需求条目挂靠 " + name})
			repoSet[repoIDs[name]] = true
		}
		if len(rr) > 0 {
			if err := st.SetRequirementRepos(reqs[i].ID, rr); err != nil {
				return nil, err
			}
		}
	}
	if len(repoSet) > 0 {
		flat := make([]int64, 0, len(repoSet))
		for id := range repoSet {
			flat = append(flat, id)
		}
		if err := st.SetFeatureRepos(f.ID, flat); err != nil {
			return nil, err
		}
	}

	// Shards + spec/plan dressing (RequirementID=0: the volume shards ride as technical
		// requirements — the pairing tables live on the two original features).
	srIDs := make([]int64, len(fx.shards))
	for i, sh := range fx.shards {
		sr := &model.SystemRequirement{FeatureID: f.ID, RepoID: repoIDs[sh.repo], RequirementID: 0,
			Title: sh.title, Description: sh.desc, SortOrder: i + 1, CreatedBy: "demo"}
		if sh.assignee != "" {
			sr.AssigneeID = ids[sh.assignee]
		}
		if err := st.CreateSystemRequirement(sr); err != nil {
			return nil, err
		}
		srIDs[i] = sr.ID
		if sh.spec != "" {
			if _, err := st.SaveSpec(f.ID, sr.ID, sh.spec, false); err != nil {
				return nil, err
			}
			if fx.runMode == "done" || fx.runMode == "running" {
				// completed/in-flight past B4: the gate-frozen history (frozen v1 + draft v2)
				if _, err := st.SaveSpec(f.ID, sr.ID, sh.spec, true); err != nil {
					return nil, err
				}
			}
			if sh.plan != "" {
				if _, err := st.SavePlan(f.ID, sr.ID, sh.plan); err != nil {
					return nil, err
				}
			}
		}
	}
	// Exploration report for anything at/past B3.
	if fx.runMode == "done" || fx.runNode == "B3" || fx.runNode == "B4" || fx.runNode == "B5" || fx.runNode == "B6" || fx.runNode == "B7" || fx.runNode == "B8" {
		report := fmt.Sprintf("# 探索报告：%s\n\n", fx.title)
		for _, sh := range fx.shards {
			report += fmt.Sprintf("- %s：%s 相关模块已定位，改动面收敛。\n", sh.repo, sh.title)
		}
		if err := st.SaveExplorationReport(f.ID, report); err != nil {
			return nil, err
		}
	}
	for i := range fx.cases {
		c := fx.cases[i]
		c.FeatureID = f.ID
		if len(fx.shards) > 0 && c.SystemRequirementID == 0 {
			c.SystemRequirementID = srIDs[len(srIDs)-1] // anchor to the last shard (B6 sharded shape)
		}
		if err := st.CreateTestCase(&c); err != nil {
			return nil, err
		}
	}

	// The run.
	if err := forgeRun(st, fx, f, srIDs, repoIDs, ids); err != nil {
		return nil, err
	}

	// Release + archive (done features only archive knowledge).
	if fx.releaseVersion != "" {
		rel := &model.Release{FeatureID: f.ID, Version: fx.releaseVersion, ReleaseNote: fx.releaseNote,
			RollbackNote: fx.rollbackNote, Status: "draft"}
		if fx.endState == "released" {
			rel.Status = "archived"
		}
		if err := st.CreateRelease(rel); err != nil {
			return nil, err
		}
		if err := st.DB().Model(rel).Update("created_at", ts.Add(48*time.Hour)).Error; err != nil {
			return nil, err
		}
		if fx.archiveKnowledge {
			frozen, err := st.LatestFrozenSpecShards(f.ID)
			if err != nil {
				return nil, err
			}
			for i := range frozen {
				sh := frozen[i]
				rec := &model.KnowledgeRecord{SourceType: "frozen_spec", SourceID: sh.SystemRequirementID, FeatureID: f.ID,
					Title:       fmt.Sprintf("[%s] spec 冻结 v%d", fx.title, sh.Version),
					Content:     sh.Content, Checksum: contentChecksum(sh.Content), EmbedderVer: store.LocalEmbedderVersion}
				if err := saveAndIndexKnowledge(st, rec); err != nil {
					return nil, err
				}
			}
			relContent := rel.ReleaseNote + "\n\n" + rel.RollbackNote + fmt.Sprintf("\n\n## 用例执行\n- 通过 %d\n- 失败 0\n", len(fx.cases))
			relRec := &model.KnowledgeRecord{SourceType: "release_pkg", SourceID: rel.ID, FeatureID: f.ID,
				Title:       fmt.Sprintf("[%s] 发布 %s", fx.title, rel.Version),
				Content:     relContent, Checksum: contentChecksum(relContent), EmbedderVer: store.LocalEmbedderVersion}
			if err := saveAndIndexKnowledge(st, relRec); err != nil {
				return nil, err
			}
		}
	}
	return f, nil
}

// forgeRun lands the workflow run in the feature's parked shape (spec §2.9).
func forgeRun(st *store.Store, fx *volFeature, f *model.Feature, srIDs []int64, repoIDs map[string]int64, ids map[string]int64) error {
	if fx.runMode == "none" {
		return nil
	}
	run, err := st.CreateRun(f.ID, 0, "demo")
	if err != nil {
		return err
	}
	ts := at(fx.month, fx.day).Add(6 * time.Hour)
	defer func() {
		_ = st.DB().Model(&model.WorkflowRun{}).Where("id = ?", run.ID).
			Updates(map[string]any{"created_at": ts, "updated_at": ts}).Error
	}()

	nodeOutput := func(node string) string {
		switch node {
		case "B1", "B2":
			return fmt.Sprintf(`{"requirement_count":%d}`, len(fx.reqs))
		case "B3":
			return fmt.Sprintf(`{"report_chars":%d}`, 120)
		case "B4":
			specs := ""
			for i, sid := range srIDs {
				if i > 0 {
					specs += ","
				}
				specs += fmt.Sprintf(`{"system_requirement_id":%d,"repo_id":%d,"spec_version":1}`, sid, shardRepoID(fx, i, repoIDs))
			}
			return fmt.Sprintf(`{"sharded":true,"specs":[%s],"template":"Spec Default","template_version":1}`, specs)
		case "B5":
			plans := ""
			for i, sid := range srIDs {
				if i > 0 {
					plans += ","
				}
				plans += fmt.Sprintf(`{"system_requirement_id":%d,"repo_id":%d,"plan_version":1}`, sid, shardRepoID(fx, i, repoIDs))
			}
			return fmt.Sprintf(`{"sharded":true,"plans":[%s],"template":"Plan Default","template_version":1}`, plans)
		case "B6":
			return fmt.Sprintf(`{"case_count":%d,"sharded":true,"template":"Testcase Default","template_version":1}`, len(fx.cases))
		case "B7":
			return fmt.Sprintf(`{"uncovered":0,"system_requirement_count":%d}`, len(srIDs))
		case "B8":
			return fmt.Sprintf(`{"release_version":%q,"release_id":0}`, fx.releaseVersion)
		}
		return "{}"
	}
	gateUser := func(node string) int64 {
		for _, s := range model.WorkflowSteps {
			if s.NodeID == node {
				switch s.GateRole {
				case "product":
					return ids["pm@jiade.demo"]
				case "development":
					return ids["dev@jiade.demo"]
				case "testing":
					return ids["qa@jiade.demo"]
				case "operations":
					return ids["ops@jiade.demo"]
				case "architect":
					return ids["arch@jiade.demo"]
				}
			}
		}
		return 0
	}
	allDone := func(last string) error {
		for _, s := range model.WorkflowSteps {
			if s.NodeID == last || s.Step > stepOf(last) {
				break
			}
			if _, err := st.SetNodeStatus(run.ID, s.NodeID, "waiting_gate", "", ""); err != nil {
				return err
			}
			if err := st.DecideGate(run.ID, s.NodeID, true, "demo 预置：通过", "demo", 1, ""); err != nil {
				return err
			}
			if _, err := st.SetNodeStatus(run.ID, s.NodeID, "done", nodeOutput(s.NodeID), ""); err != nil {
				return err
			}
		}
		return nil
	}

	switch fx.runMode {
	case "done":
		if err := allDone("B8"); err != nil {
			return err
		}
		if err := st.SetRunStatus(run.ID, "done", ""); err != nil {
			return err
		}
		for _, to := range []string{"specified", "planned", "in_test", "accepted", "released"} {
			if err := st.AdvanceFeature(f.ID, to, "demo", 1); err != nil {
				return err
			}
		}
	case "waiting":
		// Only architect/testing/operations gates may wait — PM/DEV dashboard todo
		// contracts (dashboard.spec) pin at 1/0.
		if err := allDone(prevNode(fx.runNode)); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, fx.runNode, "waiting_gate", nodeOutput(fx.runNode), ""); err != nil {
			return err
		}
		if uid := gateUser(fx.runNode); uid != 0 {
			if err := st.SetNodeAssignee(run.ID, fx.runNode, uid); err != nil {
				return err
			}
		}
		if err := st.SetRunStatus(run.ID, "waiting_gate", fx.runNode); err != nil {
			return err
		}
		// Feature state: the passed gates advance the state chain up to the parked stage.
		for _, to := range featureStatesUpTo(prevNode(fx.runNode)) {
			if err := st.AdvanceFeature(f.ID, to, "demo", 1); err != nil {
				return err
			}
		}
	case "running":
		if err := allDone(fx.runNode); err != nil {
			return err
		}
		if err := st.SetRunStatus(run.ID, "running", fx.runNode); err != nil {
			return err
		}
		for _, to := range featureStatesUpTo(fx.runNode) {
			if err := st.AdvanceFeature(f.ID, to, "demo", 1); err != nil {
				return err
			}
		}
	case "paused":
		if err := allDone(prevNode(fx.runNode)); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, fx.runNode, "running", "", ""); err != nil {
			return err
		}
		if err := st.SetRunStatus(run.ID, "paused", fx.runNode); err != nil {
			return err
		}
	case "rejected":
		if err := allDone("B1"); err != nil {
			return err
		}
		if _, err := st.SetNodeStatus(run.ID, fx.runNode, "waiting_gate", nodeOutput(fx.runNode), ""); err != nil {
			return err
		}
		if err := st.DecideGate(run.ID, fx.runNode, false, "合规评估未通过：定投类目需先完成合规评审再立项", "demo", 1, "B1"); err != nil {
			return err
		}
	}
	return nil
}

// seedVolumePipelines lands the agent pipelines (+ task rows) referenced by shards.
func seedVolumePipelines(st *store.Store, featByTitle map[string]*model.Feature, repoIDs map[string]int64, ids map[string]int64) error {
	type pl struct {
		feature, shard, status, stage, errText string
	}
	pls := []pl{
		{"大额支付人工复核", "支付前置人工复核拦截", "success", "", ""},
		{"大额支付人工复核", "复核工单流转与回调", "success", "", ""},
		{"借据逾期提醒通知", "逾期分级提醒引擎", "success", "", ""},
		{"理财持仓收益展示", "持仓收益聚合接口", "failed", "", "单测 2 失败：净值舍入精度（4 位 vs 2 位）"},
		{"信贷还款计划展期", "展期规则引擎", "coding", "coding", ""},
		{"信贷还款计划展期", "展期扣款日调整", "waiting_review", "reporting", ""},
	}
	for _, p := range pls {
		f := featByTitle[p.feature]
		if f == nil {
			continue
		}
		var sr model.SystemRequirement
		if err := st.DB().Where("feature_id = ? AND title = ?", f.ID, p.shard).First(&sr).Error; err != nil {
			return err
		}
		now := store.Now()
		ap := &model.AgentPipeline{
			FeatureID: f.ID, RepoID: sr.RepoID, SystemRequirementID: sr.ID,
			SpecVersion: 1, SpecSnapshot: sr.Description, PlanSnapshot: sr.Description,
			PluginSnapshot: "[]", BaseBranch: "main",
			BranchName: fmt.Sprintf("sentia/feature-%d-demo", f.ID),
			Executor:   "claude", Status: p.status, Stage: p.stage, Error: p.errText,
			CreatedBy: "demo", HeartbeatAt: now.Add(24 * time.Hour), CreatedAt: now,
		}
		if p.status == "success" || p.status == "failed" {
			ap.StartedAt = now.Add(-2 * time.Hour)
			ap.FinishedAt = now.Add(-30 * time.Minute)
			ap.DiffStat = `[{"path":"internal/service/x.go","add":42,"del":3},{"path":"internal/service/x_test.go","add":88,"del":0}]`
			if p.status == "success" {
				ap.TestReport = `{"passed":6,"failed":0,"skipped":0}`
			}
		} else {
			ap.StartedAt = now.Add(-20 * time.Minute)
		}
		if err := st.DB().Create(ap).Error; err != nil {
			return err
		}
		task := &model.AgentPipelineTask{PipelineID: ap.ID, RepoID: sr.RepoID, SystemRequirementID: sr.ID,
			BranchName: ap.BranchName, DispatchStatus: "done"}
		if p.status == "coding" || p.status == "waiting_review" {
			task.DispatchStatus = "done"
		}
		if err := st.DB().Create(task).Error; err != nil {
			return err
		}
	}
	_ = ids
	return nil
}

// seedVolumeDefects lands the QA board rows: create (open) → transitions → reason
// backfill → comments. Events+audit ride TransitionDefect (spec §3.4).
func seedVolumeDefects(st *store.Store, featByTitle map[string]*model.Feature, repoIDs map[string]int64, ids map[string]int64) error {
	for i, d := range volDefects {
		f := featByTitle[d.Feature]
		if f == nil {
			return fmt.Errorf("defect %s: feature %s not found", d.Title, d.Feature)
		}
		row := &model.Defect{Title: d.Title, Severity: d.Severity, FeatureID: f.ID, RepoID: repoIDs[d.Repo],
			Description: "演示种子缺陷：" + d.Title, Preconditions: "-", Steps: "-", Expected: "-",
			CreatedBy: d.Reporter}
		if d.Assignee != "" {
			row.AssigneeID = ids[d.Assignee]
		}
		if err := st.CreateDefect(row); err != nil {
			return err
		}
		ts := at(11, 17+i%3)
		for _, to := range d.Transitions {
			if err := st.TransitionDefect(row.ID, to, "demo", 1); err != nil {
				return fmt.Errorf("defect %s → %s: %w", d.Title, to, err)
			}
		}
		upd := map[string]any{"created_at": ts, "updated_at": ts}
		if d.Reason != "" {
			upd["reject_reason"] = d.Reason
		}
		if err := st.DB().Model(row).Updates(upd).Error; err != nil {
			return err
		}
		for _, cm := range d.Comments {
			authorID := ids["dev2@jiade.demo"]
			if cm.Author == "陈测试" {
				authorID = ids["qa2@jiade.demo"]
			} else if cm.Author == "测试工程师" {
				authorID = ids["qa@jiade.demo"]
			}
			if err := st.CreateDefectComment(&model.DefectComment{DefectID: row.ID, AuthorID: authorID,
				Author: cm.Author, Body: cm.Body}); err != nil {
				return err
			}
		}
	}
	return nil
}

// seedVolumeMeta lands the API / redis / enum / db-design volume rows.
func seedVolumeMeta(st *store.Store, repoIDs, dbIDs map[string]int64) error {
	for i, a := range volAPIs {
		ka, err := knotapi.ImportLegacyAPI(st.DB(), knotapi.LegacyAPIInput{
			GroupName: a.Repo, Name: a.Name, Method: a.Method, Endpoint: a.Path,
			Type: "http", GroupPath: a.Group, Doc: a.Doc,
			RequestSchema: a.Req, ResponseSchema: a.Resp, Order: 20 + i,
		})
		if err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "api", EntityID: int64(ka.ID), Title: "接口 " + a.Name,
			Text: fmt.Sprintf("%s %s %s\n%s", ka.Type, ka.Method, ka.Endpoint, a.Doc)})
	}
	for _, k := range volRedis {
		design := &model.RedisKeyDesign{RepoID: repoIDs[k.Repo], KeyPattern: k.Pattern, TTL: k.TTL,
			ValueStruct: k.Struct, Serialization: k.Ser, Scenario: k.Scene}
		if err := st.CreateRedisKey(design); err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "redis_key", EntityID: design.ID, Title: "Redis key " + k.Pattern,
			Text: fmt.Sprintf("key=%s ttl=%s value=%s 序列化=%s 场景=%s", k.Pattern, k.TTL, k.Struct, k.Ser, k.Scene)})
	}
	// Enum additions: 2 confirmed + 1 draft (loan overdue_level, M3 以上委外催收口径待定).
	for _, e := range []struct {
		Repo, Code, Name, Desc, Values string
		Confirmed                      bool
	}{
		{"wealth", "nav_frequency", "净值披露频率", "产品净值披露节奏", `{"DAILY":1,"WEEKLY":2}`, true},
		{"payment", "transfer_channel", "转账渠道", "行内转账发起渠道", `{"MOBILE":1,"COUNTER":2,"OPEN_API":3}`, true},
		{"loan", "overdue_level", "逾期等级", "催收分级口径（M3 以上委外催收口径待定）", `{"M1":1,"M2":2,"M3":3,"M4":4,"M5":5,"M6":6}`, false},
	} {
		row := &model.EnumDesign{RepoID: repoIDs[e.Repo], ProjectID: projectIDOf(st), Code: e.Code,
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
	// Database-design thickening: (repo, name) is unique, so the sprint-B volume tables
	// MERGE into the two existing rows' TablesJSON instead of landing new rows — wealth_db
	// (confirmed) gains orders/nav_history, loan_db (draft) gains the certificate/batch
	// tables. Row counts stay 5 confirmed + 2 draft (demo_fixture_test contract).
	dbExt := map[string]map[string]any{
		"wealth_db": {
			"orders":      map[string]any{"columns": []string{"id", "customer_id", "product_id", "direction", "status", "amount"}, "primary_key": "id", "note": "申赎订单状态机（TBD 分红再投子状态）"},
			"nav_history": map[string]any{"columns": []string{"product_id", "nav_date", "nav", "cumulative_nav"}, "primary_key": "product_id,nav_date"},
		},
		"loan_db": {
			"settlement_certificates": map[string]any{"columns": []string{"id", "loan_id", "pdf_url", "signed_at"}, "primary_key": "id", "note": "电子签结清证明"},
			"overdue_batches":         map[string]any{"columns": []string{"batch_date", "scanned_until", "status"}, "primary_key": "batch_date", "note": "日批扫描游标"},
		},
	}
	for name, tables := range dbExt {
		var row model.DatabaseDesign
		if err := st.DB().Where("name = ?", name).First(&row).Error; err != nil {
			return err
		}
		merged := map[string]any{}
		if err := json.Unmarshal([]byte(row.TablesJSON), &merged); err != nil {
			return err
		}
		for k, v := range tables {
			merged[k] = v
		}
		raw, err := json.Marshal(merged)
		if err != nil {
			return err
		}
		if err := st.DB().Model(&row).Updates(map[string]any{
			"tables_json": string(raw),
			"description": row.Description + "（迭代 2 扩展：见新增表）",
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedVolumePerception backfills one done perception task per demo repo. The seed writes
// design materials (confirmed enum/database rows) directly, bypassing the perception
// pipeline — without a task row the repos page's latest-perception probe 404s on every
// visit (expected-state noise in the log) and the 探查 status stays blank even though the
// designs exist. The Result mirrors RunPerception's summary shape (agent.go:126-131):
// drafts maps kind → the seeded design ids.
func seedVolumePerception(st *store.Store, repoIDs map[string]int64) error {
	for _, repoID := range repoIDs {
		drafts := map[string][]int64{}
		var enums []model.EnumDesign
		if err := st.DB().Where("repo_id = ?", repoID).Find(&enums).Error; err != nil {
			return err
		}
		for _, e := range enums {
			drafts["enum"] = append(drafts["enum"], e.ID)
		}
		var dbs []model.DatabaseDesign
		if err := st.DB().Where("repo_id = ?", repoID).Find(&dbs).Error; err != nil {
			return err
		}
		for _, d := range dbs {
			drafts["database"] = append(drafts["database"], d.ID)
		}
		kinds := "enum,database"
		result, _ := json.Marshal(map[string]any{
			"repo_id": repoID, "kinds": kinds, "model_calls": 6, "tool_calls": 14, "drafts": drafts,
		})
		task := &model.PerceptionTask{
			RepoID: repoID, Kinds: kinds, Status: "done", Result: string(result),
			CreatedAt: at(11, 2), StartedAt: at(11, 2), FinishedAt: at(11, 2),
		}
		if err := st.DB().Create(task).Error; err != nil {
			return err
		}
	}
	return nil
}

// projectIDOf resolves the Jiade project id (single-project demo).
func projectIDOf(st *store.Store) int64 {
	var p model.Project
	if err := st.DB().Where("name = ?", "Jiade 银行微缩系统").First(&p).Error; err != nil {
		return 0
	}
	return p.ID
}

// seedVolumeChat lands two pm-side chat histories so /chat is not bare on first login.
func seedVolumeChat(st *store.Store, ids map[string]int64) {
	pm := ids["pm@jiade.demo"]
	sessions := []struct {
		title, summary string
		msgs           [][2]string // role, content
	}{
		{"限额配置讨论", "讨论了转账限额按客户等级配置与次日生效的口径。",
			[][2]string{
				{"user", "转账限额是按客户等级配置吗？变更后什么时候生效？"},
				{"assistant", "根据平台内物料：行内转账限额按客户等级（普通/金卡/私行）配置，通过 customer 服务的限额参数接口管理，变更次日生效 [1]。"},
			}},
		{"余额缓存策略", "",
			[][2]string{
				{"user", "余额查询的缓存策略是什么？支付成功后会失效吗？"},
				{"assistant", "core-banking 余额查询使用 core:balance:{account_id} 缓存，TTL 300s；支付落账成功后按 saga 补偿顺序删除该 key（先落账后删 key）[1]。"},
			}},
	}
	for i, s := range sessions {
		sess := &model.ChatSession{UserID: pm, Title: s.title, Summary: s.summary, CreatedAt: at(11, 17+i)}
		if err := st.DB().Create(sess).Error; err != nil {
			continue
		}
		for j, m := range s.msgs {
			msg := &model.ChatMessage{SessionID: sess.ID, Role: m[0], Content: m[1],
				CreatedAt: at(11, 17+i).Add(time.Duration(j) * time.Minute)}
			if err := st.DB().Create(msg).Error; err == nil {
				sess.LastMessageID = msg.ID
			}
		}
		_ = st.DB().Model(sess).Update("last_message_id", sess.LastMessageID).Error
	}
}

// shardRepoID resolves the repo id of shards[i] (node outputs reference repo ids).
func shardRepoID(fx *volFeature, i int, repoIDs map[string]int64) int64 {
	if i < len(fx.shards) {
		return repoIDs[fx.shards[i].repo]
	}
	return 0
}

// stepOf / prevNode / featureStatesUpTo: WorkflowSteps helpers for the run forger.
func stepOf(node string) int {
	for _, s := range model.WorkflowSteps {
		if s.NodeID == node {
			return s.Step
		}
	}
	return 0
}
func prevNode(node string) string {
	for _, s := range model.WorkflowSteps {
		if s.NodeID == node {
			if s.Step > 1 {
				for _, p := range model.WorkflowSteps {
					if p.Step == s.Step-1 {
						return p.NodeID
					}
				}
			}
		}
	}
	return ""
}
// featureStatesUpTo maps a parked node to the feature states its PASSED gates grant
// (NodeAdvancesState): B4→specified, B5→planned, B6→in_test, B7→accepted, B8→accepted+.
func featureStatesUpTo(node string) []string {
	switch node {
	case "B4":
		return []string{"specified"}
	case "B5":
		return []string{"specified", "planned"}
	case "B6":
		return []string{"specified", "planned", "in_test"}
	case "B7", "B8":
		return []string{"specified", "planned", "in_test", "accepted"}
	}
	return nil
}
