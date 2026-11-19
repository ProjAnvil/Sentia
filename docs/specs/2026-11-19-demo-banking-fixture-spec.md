# Demo 演示 Banking Fixture 数据集规格（加厚版）

日期：2026-11-19 ｜ 状态：Draft ｜ 作者：PM
一句话：在不动 e2e 契约的前提下，把 Jiade 银行 demo 从「1 project / 2 feature / 1 个 B1 run」加厚到侧栏 17 个功能页每页 ≥5-10 条真实感数据，并用两个不同阶段的 sprint + 三板全列非空的 kanban 支撑演示叙事。

---

## §0 背景与目标

### 0.1 现状（事实）
- `internal/demo/demo.go`：1 project（Jiade 银行微缩系统）、1 sprint（迭代 1）、7 repos、13 条 API（Knot）、5 条 redis key、7 组 KB（SCV 四件套）、6 枚举 + 7 库表设计、6 用户。
- Feature 仅 2 个：「对公账户余额查询」（run 真跑 `eng.Resume` 停 B1 gate）与「行内转账限额管理」（B1..B8 全 done 的 showcase，released）。
- 无 defect、无 agent pipeline、sprint 单一、API 分组冷热不均（wealth/reward 各 1 条）。

### 0.2 目标
1. 侧栏 main 区 17 个菜单（sprints / features / system-requirements / specs / plans / implementation / test-cases / defects / releases / apis / redis-keys / database-designs / enum-designs / projects / repos / databases / knowledge-base）每页可数行数达 §4 下限。
2. Kanban 三板每列非空：PM 板 11 列（no_run、B1..B8、done、blocked）、Dev 板 7 列、QA 板 6 列（见 `internal/store/kanban.go` 列判定）。
3. 两个 sprint 叙事：Sprint A 已收尾（features 全 released、runs done、releases archived、知识归档），Sprint B 进行中（B4/B5 waiting_gate、paused、rejected、done 并存）。
4. 所有新增数据保持 Jiade 财富/银行域语境，repo 只用现有 7 个（core-banking / customer / payment / reward / risk / loan / wealth），不新增项目。

### 0.3 不动清单（现有种子契约，实现者先背熟）
| # | 契约 | 锁定方 |
|---|---|---|
| C1 | Feature「对公账户余额查询」的 run 停在 B1 `waiting_gate`（`eng.Resume` 产物） | e2e `pages.spec.ts:22,148`、kanban spec §7.2 |
| C2 | 该 feature 恰好 1 条 SystemRequirement（余额查询与缓存失效）+ 1 个 frozen shard + 恰好 2 条 KnowledgeRecord（frozen_spec + release_pkg），标题/校验和格式不变 | `internal/demo/demo_archive_test.go:84-145` |
| C3 | release_pkg v1.0.0 保持 raw insert（`indexed_at NULL`），是全局唯一待补偿行 | demo.go:492-505 注释、e2e 补偿扫描 |
| C4 | showcase「行内转账限额管理」3 条 SR 的 `AssigneeID = dev@jiade.demo`（mine=1 只见自己 SR 的 e2e） | kanban spec §7.3 |
| C5 | 每 repo KB 恰好 4 kinds（README/SUMMARY/ARCHITECTURE/FILE_INDEX）、≥5 个已索引文件、SUMMARY 含 internal/ 目录概览 | `demo_fixture_test.go:33-66` |
| C6 | 枚举「1 draft + 5 confirmed/ai」、库表设计「2 draft + 5 confirmed/ai」、draft 行 `Source=ai` 且保留 `database_id` 链接 | `demo_fixture_test.go:70-122`（计数随本 spec 调整，见 §5 风险 R1） |
| C7 | 6 个既有用户与项目成员角色不变（e2e 登录账号、padmin 物料可见性） | `e2e/tests/helpers.ts:5`、demo.go:103-217 |

---

## §1 Sprint 两阶段总体设计

### 1.1 Sprint A —— 已收尾（改造现有「迭代 1」行）
- **Sprint 行**：复用现有 `Sprint`（SP0001，不新增行），Name 改「迭代 1 · 支付账务基线」，StartDate `2026-10-26`、EndDate `2026-11-08`（演示日 11-19 视角已收尾两周）。⚠️ 这是「调整现有种子」项。
- 挂 3 个 feature，全部 released、run done、release archived：
  1. **行内转账限额管理**（现有 F0002，v1.1.0 已归档）——IterationID 不动。
  2. **大额支付人工复核**（新 F0003，payment+risk）：单笔 ≥50 万转人工复核工单。
  3. **商户收单对账单下载**（新 F0004，payment+core-banking）：T+1 对账文件生成与差异标记。
- 每个 feature 补齐 B1..B8 全套产物（BR / SR / spec v1+v2 / plan / 用例 / 验收报告 / 归档知识），伪造手法照抄 `seedCompletedShowcase`（CreateRun → SetNodeStatus(waiting_gate) → DecideGate(true) → SetNodeStatus(done, output) → SetRunStatus(done) → AdvanceFeature 链到 released）。

### 1.2 Sprint B —— 进行中（新建 SP0002）
- **Sprint 行**：新 CreateSprint，Name「迭代 2 · 财富信贷与体验」，`2026-11-16` ~ `2026-11-29`。
- 挂 13 个 feature（1 现有 + 12 新），run 状态矩阵即 Kanban PM 板的 demo 效果：

| Feature（业务标题） | repo 域 | run 状态 | PM 列 | feature state |
|---|---|---|---|---|
| 对公账户余额查询（现有 F0001，⚠️ IterationID 从 SP0001 改挂 SP0002） | core-banking | waiting_gate @ B1（不动） | B1 | draft |
| 理财持仓收益展示 F0006 | wealth | waiting_gate @ B4（spec draft 已生成待冻结） | B4 | draft |
| 信贷还款计划展期 F0007 | loan+payment | waiting_gate @ B5（plan 已生成待评审） | B5 | specified |
| 借据逾期提醒通知 F0009 | loan+reward | done + release v2.0.0 archived | done | released |
| 跨境汇款 KYC 强化 F0008 | customer+risk | paused @ B3（等合规反馈） | blocked | draft |
| 贵金属定投计划 F0010 | wealth | rejected（B2 gate 驳回：合规评估未通过） | blocked | draft |
| 客户风险测评升级 F0013 | customer | running @ B2 | B2 | draft |
| 信用卡账单分期费率透明化 F0014 | core-banking | running @ B3 | B3 | draft |
| 支付失败原因码治理 F0015 | payment | waiting_gate @ B6（用例已生成待评审） | B6 | planned |
| 积分清零规则透明化 F0016 | reward | waiting_gate @ B7（验收中） | B7 | in_test |
| 贷款结清证明自动开具 F0017 | loan | waiting_gate @ B8（发布文档填写中，挂 draft release） | B8 | accepted |
| 财富产品详情页聚合 F0011 | wealth+customer | 无 run | no_run | draft |
| 积分兑换商城 F0012 | reward | 无 run | no_run | draft |

- 伪造 run 的节点历史：目标节点之前各节点 done（带 engine-shaped OutputJSON，字段对照 showcase 的 nodeOutputs），目标节点置 waiting_gate / running；paused 用 `SetRunStatus(id,"paused","B3")`；rejected 用 `DecideGate(run,"B2",false,"合规评估未通过","demo",1,"B1")`。gate 节点的 `AssigneeID` 按 `WorkflowSteps` 的 GateRole 指到对应组用户（pm/dev/arch/qa/ops），workflows 页抽屉更真实。

### 1.3 Kanban 三板覆盖核对
- **PM 板（卡 = Requirement）**：11 列各 ≥1 卡，由 §2.3 的 BR 行 + §1.2 状态矩阵保证（paused/rejected/failed 一律落 blocked 列，`kanban.go:77-88`，所以 B3 列必须用 running 态的 F0014）。
- **Dev 板（卡 = SystemRequirement）**：7 列各 ≥1 卡，由 §2.4 SR 行的 spec/plan/pipeline 组合保证（`devColumn`：pipeline 存在时 pipeline 状态优先，`kanban.go:176-179`）。
- **QA 板（卡 = Defect）**：6 状态各 ≥1 卡（§2.7）。

---

## §2 数据清单（逐实体，新增行为主；⚠️ 标注调整现有行）

### 2.1 Sprint（2 行）
| 行 | Name | 日期 | 说明 |
|---|---|---|---|
| SP0001 | 迭代 1 · 支付账务基线 | 2026-10-26 ~ 2026-11-08 | ⚠️ 改造现有「迭代 1」行（Name/StartDate/EndDate） |
| SP0002 | 迭代 2 · 财富信贷与体验 | 2026-11-16 ~ 2026-11-29 | 新增，进行中 |

### 2.2 Feature（新增 14，总量 16）
Sprint A：大额支付人工复核、商户收单对账单下载（均 released）。
Sprint B：理财持仓收益展示、信贷还款计划展期、借据逾期提醒通知（released）、跨境汇款 KYC 强化、贵金属定投计划、客户风险测评升级、信用卡账单分期费率透明化、支付失败原因码治理、积分清零规则透明化、贷款结清证明自动开具、财富产品详情页聚合、积分兑换商城。
- 每条 Description 用 5-15 行 PRD 风格中文（背景/功能要求/非功能/验收标准，含 1-2 处 TBD 增加真实感，样式对齐现有 `prd` 常量）。
- `CreatedBy` 填「产品经理」（name 字符串，PM 板 mine 过滤按它匹配，kanban §4）；F0002/F0001 保持 "demo" 不动（⚠️ F0001 的 created_by 若改「产品经理」不破坏 e2e，可顺手统一，标注为可选调整）。

### 2.3 Requirement（BR，新增 ~17，总量 ~19）
每个有 run 的 feature 1-2 条 + 两个 no_run feature 各 1 条。标题示例（真实银行语汇，含 Ambiguity 字段内容）：
1. 大额支付人工复核 —— 单笔 50 万以上转人工（Ambiguity：金额门槛按客户等级浮动还是统一，待确认）
2. 大额支付人工复核 —— 复核工单 SLA 30 分钟
3. 商户收单对账单下载 —— T+1 对账文件生成
4. 商户收单对账单下载 —— 对账差异自动标记与补单
5. 理财持仓收益展示 —— 持仓收益聚合展示（TBD：当日收益是否含在途份额）
6. 理财持仓收益展示 —— 净值缓存失效策略
7. 信贷还款计划展期 —— 展期规则与费用计算
8. 信贷还款计划展期 —— 展期后扣款日调整
9. 借据逾期提醒通知 —— M1/M3 分级提醒
10. 借据逾期提醒通知 —— 提醒渠道偏好
11. 跨境汇款 KYC 强化 —— 收款人名单核验
12. 跨境汇款 KYC 强化 —— 制裁名单筛查（Ambiguity：名单源与更新频率待合规定）
13. 贵金属定投计划 —— 定投扣款与失败重试
14. 客户风险测评升级 —— 测评问卷版本化
15. 信用卡账单分期费率透明化 —— APR 展示口径
16. 支付失败原因码治理 —— 失败码字典统一
17. 积分清零规则透明化 —— 清零前 30 天提醒
18. 贷款结清证明自动开具 —— PDF 电子签
19. 财富产品详情页聚合 —— 产品要素与持仓合并展示（no_run）
20. 积分兑换商城 —— 积分抵扣与库存扣减（no_run）
- 配套 `SetRequirementRepos`（每条 1-2 repo + Reason）与 `SetFeatureRepos`。
- ⚠️ F0001（余额查询）实现时先查是否已有 requirement 行（`eng.Resume` 真跑产物）：有则不动，无则补 1 条「对公余额多币种展示」，保证 PM 板 B1 列有卡。

### 2.4 SystemRequirement（SR，新增 12 + 手工 1，总量 17）
| 归属 | 标题 | repo | assignee | Dev 板落列 |
|---|---|---|---|---|
| F0003 | 支付前置人工复核拦截 | payment | dev2 | plan（有 plan 无 pipeline）→ 带 success pipeline 落 success |
| F0003 | 复核工单流转与回调 | risk | dev2 | success（success pipeline） |
| F0004 | 对账文件生成任务 | payment | dev2 | plan（无 pipeline） |
| F0004 | 对账差异标记与流水核对 | core-banking | dev2 | plan（无 pipeline） |
| F0006 | 持仓收益聚合接口 | wealth | dev2 | spec draft（B4 waiting，仅 SaveSpec draft）+ failed pipeline 落 failed |
| F0006 | 净值缓存失效 | wealth | dev2 | spec（无 pipeline，落 spec 列） |
| F0007 | 展期规则引擎 | loan | dev2 | plan + coding pipeline → implementing |
| F0007 | 展期扣款日调整 | payment | dev2 | plan + waiting_review pipeline → waiting_review |
| F0008 | 收款人名单核验 | customer | dev2 | no_spec（B2 产物，B4 未到） |
| F0008 | 制裁名单筛查接入 | risk | dev2 | no_spec |
| F0009 | 逾期分级提醒引擎 | loan | dev2 | plan + success pipeline → success |
| F0009 | 提醒渠道分发 | reward | dev2 | plan（无 pipeline） |
| 手工 | 产品净值计算精度修复 | wealth | dev2 | no_spec（无 feature run 的存量技术需求） |
- assignee 分配原则：**只指派给新增 dev2@jiade.demo**，C4 的 dev@jiade.demo 名下保持只有 showcase 3 SR（implementation 页与 mine=1 演示互不污染）。SortOrder/CreatedBy 同现有样式。

### 2.5 Spec / Plan 版本行（specs/plans 列表页）
- F0003/F0004/F0009 每照 showcase：SaveSpec(draft) + SaveSpec(freeze)（v1 冻结 + v2 draft 的 gate 再生成历史）+ SavePlan(v1)。
- F0006：仅 SaveSpec(…, false)（draft v1，B4 待冻结）。
- F0007：SaveSpec v1+v2 + SavePlan v1（B5 waiting 前产物齐全）。
- 预期行数：specs ≥ 20 行（14 个 SR 有版本 × v1/v2），plans ≥ 11 行（11 SR）。

### 2.6 TestCase（新增 11，总量 16）
- F0003：3 条（复核拦截放行 / 超额转工单 / 工单拒绝终止支付），Result 2 pass 1 pass。
- F0004：2 条（T+1 文件生成 / 差异标记），pass。
- F0009：3 条（M1 提醒 / M3 提醒含欠费明细 / 渠道偏好短信），2 pass + 1 Result=""（待执行）。
- F0015（B6 waiting，用例已产出）：3 条（失败码字典查询 / 映射降级 / 商户侧文案），Result 全 ""（待评审执行）。
- 标题格式沿用 `[P1][US1] 功能 — 场景` 现有样式，EnvRuntime=「预发」。

### 2.7 Defect（新增 8）+ DefectEvent / DefectComment
| Key | 标题 | severity | 终态 status | feature/repo | 备注 |
|---|---|---|---|---|---|
| DF | 支付回调重复入账 | blocker | open | F0015 / payment | CreateDefect 即 open |
| DF | 余额多币种小数位显示不一致 | minor | open | F0001 / core-banking | |
| DF | 限额校验误拦日累计未超限转账 | major | in_progress | F0002 / payment | open→in_progress |
| DF | 对账单 CSV 金额列错位 | major | fixed | F0004 / payment | open→in_progress→fixed |
| DF | KYC 材料重复提交未幂等 | minor | verified | F0008 / customer | 全链 4 步 |
| DF | 持仓收益夜间重估金额跳变 | major | rejected | F0006 / wealth | open→rejected，RejectReason「预期行为：日终重估窗口，非缺陷」，退回注册人 |
| DF | 积分过期提醒短信重复两条 | minor | wont_fix | F0016 / reward | 终态，RejectReason 记录不修理由 |
| DF | 结清证明金额大小写不一致 | major | open | F0017 / loan | |
- 全部 `CreateDefect`（强制 open）后走 `TransitionDefect` 链产生 DefectEvent 历史；rejected/wont_fix 的 `reject_reason` 列在 Transition 后补一次列更新（TransitionDefect 不写该列）。每条附 1-2 条 `CreateDefectComment`（中文协作评论，作者 qa/dev2），共 ~10 条。

### 2.8 Release（新增 4，总量 7）
| Feature | Version | Status | ReleaseNote 要点 |
|---|---|---|---|
| F0003 大额支付人工复核 | v1.2.0 | archived | 50 万门槛拦截、工单 SLA 上线 |
| F0004 商户收单对账单下载 | v1.3.0 | archived | T+1 对账文件 + 差异标记 |
| F0009 借据逾期提醒通知 | v2.0.0 | archived | M1/M3 分级提醒、渠道偏好 |
| F0017 贷款结清证明自动开具 | v2.1.0 | draft | B8 填写中（WebhookStatus 留空） |
- 归档知识（KnowledgeRecord）：F0003/F0004/F0009 每条 SR 一条 frozen_spec（走 `LatestFrozenSpecShards` + `saveAndIndexKnowledge`，共 6 条）+ 每个 archived release 一条 release_pkg（3 条，**必须 saveAndIndexKnowledge 走索引**，保 C3 的唯一 pending 行）。知识记录总量 2+9=11。

### 2.9 WorkflowRun / WorkflowNode（新增 9 run × 各 2-9 节点）
§1.2 矩阵中 F0003/F0004/F0006/F0007/F0008/F0009/F0010/F0013~F0017 共 9 个伪造 run（F0003/F0004/F0009 done；其余按表）。节点 OutputJSON 字段名照抄 showcase（`requirement_count` / `report_chars` / `sharded.specs[].system_requirement_id,repo_id,spec_version` / `case_count` / `uncovered,system_requirement_count` / `release_version,release_id`）。Workflows 页总 run 数 ≥11。

### 2.10 AgentPipeline（新增 6，配套 AgentPipelineTask 自动生成）
| SR | Status | Stage | 说明 |
|---|---|---|---|
| F0003 复核工单流转 | success | ""（终态） | TestReport JSON + DiffStat 2 文件 |
| F0003 支付前置拦截 | success | "" | |
| F0006 持仓收益聚合 | failed | reporting→"" | Error「单测 2 失败：净值舍入」 |
| F0007 展期规则引擎 | coding | coding | ⚠️ HeartbeatAt 必须 = Now()（见 §3.8） |
| F0007 展期扣款日调整 | waiting_review | reporting | ReviewComment 留空待评审 |
| F0009 逾期分级提醒 | success | "" | |
- 全部带 `SystemRequirementID`（Dev 板卡片锚点）、`BranchName=sentia/feature-{fid}-demo`、`Executor="claude"`、SpecSnapshot/PlanSnapshot 摘自对应分片文本、`CreatedBy="demo"`。

### 2.11 API（Knot，新增 16，总量 29）
分组名沿用 7 个服务名（repo↔分组关联表已有），`knotapi.ImportLegacyAPI` 同款入参：
- wealth（4）：GET /api/v1/wealth/products 理财产品列表；GET /api/v1/wealth/holdings/{customerId} 持仓查询；POST /api/v1/wealth/orders 申赎下单（T+1 确认）；GET /api/v1/wealth/nav/{productId} 最新净值。
- loan（3）：GET /api/v1/loans/{id}/repayment-schedule 还款计划查询；POST /api/v1/loans/{id}/repay 提前还款；GET /api/v1/loans/{id}/settlement-certificate 结清证明开具。
- payment（3）：POST /api/v1/transfers 行内转账（限额校验前置）；GET /api/v1/payments/{id} 支付单状态查询；GET /api/v1/merchants/{id}/statements 商户对账单下载。
- customer（2）：PUT /api/v1/customers/{id}/risk-assessment 风险测评提交；GET /api/v1/customers/{id}/limits 客户限额查询。
- risk（2）：POST /api/v1/risk/events 风控事件上报；GET /api/v1/risk/rules 规则列表（分页）。
- core-banking（1）：GET /api/v1/accounts/{id}/statements 账户流水查询（月度分页）。
- reward（1）：GET /api/v1/rewards/points/{customerId} 积分余额查询。
- 每条带 Req/Resp JSON schema 与一句 Doc；全部跟 `IndexEntity`（chat 可检索）。

### 2.12 RedisKeyDesign（新增 5，总量 10）
| repo | key pattern | TTL | 场景 |
|---|---|---|---|
| wealth | wealth:nav:{product_id} | 600s | 净值缓存，日终重估后失效 |
| payment | pay:daily_used:{customer_id} | 86400s | 日累计限额计数（自然日滚动） |
| loan | loan:overdue:{due_date} | -1 | 逾期借据集合，日批扫描 |
| customer | cust:risk_assess:{customer_id} | 30d | 风险测评结果（问卷版本号随值） |
| reward | reward:points:{customer_id} | 3600s | 积分余额读缓存 |
均 `CreateRedisKey` + `IndexEntity`；Status=confirmed / Source=manual（对齐迁移回填默认）。

### 2.13 EnumDesign（新增 3，总量 9）与 DatabaseDesign（新增 2，总量 9）
枚举（confirmed/manual 2 条 + draft/ai 1 条，draft 数 1→2、confirmed 5→7，同步改 C6 断言）：
- wealth `nav_frequency` 净值披露频率 `{"DAILY":1,"WEEKLY":2}`（confirmed）
- payment `transfer_channel` 转账渠道 `{"MOBILE":1,"COUNTER":2,"OPEN_API":3}`（confirmed）
- loan `overdue_level` 逾期等级 `{"M1":1,"M2":2,"M3":3,"M4":4,"M5":5,"M6":6}`（draft/ai，备注「M3 以上委外催收口径待定」）
库表设计（draft 2→3、confirmed 5→6）：
- wealth `wealth_db` 扩展：orders（申赎订单状态机）/ nav_history（历史净值）两表（draft，`DatabaseID` 必须链接 dbIDs["wealth"]，C6）
- loan `loan_db` 扩展：settlement_certificates（结清证明）/ overdue_batches（日批扫描游标）（confirmed）

### 2.14 KBDoc（28 行不变，内容加厚）
- KB 行数保持 7 repo × 4 kinds；通过给 wealth（internal/service/pricing.go 净值定价）、loan（internal/service/overdue.go 逾期扫描）、payment（internal/service/reconciliation.go 对账）各补 1 个分层桩文件，重走 `walkRepoFiles → ReplaceRepoFiles → sense.KBDocs → SaveKBDoc + IndexEntity(fnvKB)` 管道，FILE_INDEX/SUMMARY 自然变厚且通过 C5。

### 2.15 用户与成员（新增 2）
- `dev2@jiade.demo`（王开发，development 组，项目 member）、`qa2@jiade.demo`（陈测试，testing 组，项目 member）。用途：新 SR 的 assignee、defect 的注册人/评论作者，避免污染 C4/C7 的 dev/qa 账号视角。

### 2.16 可选项（P2，不阻塞验收）
- ChatSession 2 个 + ChatMessage 各 3-4 条（pm 与助手讨论限额配置/余额缓存，chat 页空态不再裸奔）。
- PRDDocument 1 条（F0006 的 md 源文件 + ParsedMarkdown）——需落盘 prd-files 目录，实现成本略高。

---

## §3 落库方式注意点（给实现者，不写代码）

1. **发号实体走 GORM Create**：12 个人类可读 key 实体（Project/Feature/Requirement/SystemRequirement/TestCase/Sprint/Release/WorkflowRun/Defect/Repo/Database/AgentPipeline，`internal/keys` registry）由 GORM create hook 自动发号（F0001/BR0001…）。store 函数或 `st.DB().Create` 皆可，**raw SQL insert 不发号**（靠 migrate 的 backfill 兜底会打乱编号顺序）。
2. **必须走 store 函数的**：`SaveSpec`（freeze 语义：冻结旧版+落新版 draft）、`SavePlan`、`SaveExplorationReport`、`SaveAcceptanceReport`、`CreateRun`（建 8 节点骨架）、`SetNodeStatus`/`DecideGate`/`SetRunStatus`（gate 决策自带 audit）、`AdvanceFeature`（状态机校验+audit，跳步报错）、`TransitionDefect`（状态机+DefectEvent+audit）、`CreateDefectComment`、`SetRequirementRepos`/`SetFeatureRepos`/`ReplaceRepoCalls`（关联表整体替换语义）、`CreateDefect`（注意：强制 status=open、source=manual，其他状态必须 Transition 链出来）。
3. **vec 索引必须手动跟**：feature / api / redis_key / kb / knowledge 五类写完紧跟 `IndexEntity` 或 `IndexKnowledgeRecord`，否则 chat 检索（e2e interactions-misc「余额查询功能的 spec」类问答）搜不到新数据。KB 的 EntityID 用 `fnvKB(repoID, kind)` 同款推导。
4. **audit 页数据是副产品**：伪造 run/缺陷流转全走 DecideGate/AdvanceFeature/TransitionDefect，audit_logs 自然 ≥30 条；不要直接 UPDATE 状态列，否则 audit 页变薄且状态机不变式丢失。唯一例外：rejected/wont_fix 缺陷的 `reject_reason` 列需 Transition 后补一次列更新（TransitionDefect 不写它）。
5. **KnowledgeRecord**：新增归档全走 `saveAndIndexKnowledge`（幂等 + 索引）；**不得再 raw insert release_pkg**——全局必须保持恰好 1 条 `indexed_at IS NULL`（现有 v1.0.0，契约 C3）。
6. **不走 `eng.Resume`**：所有新 run 用 store 原语伪造（showcase 手法），保证无 LLM 配置的环境（CI、离线 demo）可复现。
7. **时间戳要显式回填**：Sprint A 的 feature/run/release/spec 的 CreatedAt/UpdatedAt 回填到 10-26~11-08，Sprint B 回填 11-16~11-19（GORM 对非零时间不覆盖）。kanban 列内排序、repos/features 列表 updated_at DESC 都吃这个；全用 Now() 会导致 Sprint A 卡压在 Sprint B 上面，叙事穿帮。
8. **coding 状态 pipeline 的 HeartbeatAt=Now()**：`StalePausePipelines` 后台扫描会把心跳过旧的 coding pipeline 改成 paused，Dev 板 implementing 列会在演示中途消失。实现后验证 sweep 阈值与 demo 心跳的关系。
9. **F0001 改挂 IterationID** 是低风险 UPDATE（无 e2e 断言 sprint 归属），但 demo_archive_test 按 feature 标题查行——改挂时不得动该 feature 的 SR/知识记录数量（C2）。
10. **fixture test 同步改**：demo_fixture_test 的枚举/库表计数断言（C6）按 §2.13 新比例更新（enum: 2 draft + 7 confirmed/ai；db design: 3 draft + 6 confirmed/ai）；demo_archive_test 不需要动（feature 级 scope）。

---

## §4 验收清单（逐页行数下限）

| # | 侧栏菜单（main 区 17 个） | 下限 | 数据来源 |
|---|---|---|---|
| 1 | sprints | 2 | §2.1 |
| 2 | features | 16 | §2.2（3 released A + 13 B） |
| 3 | system-requirements | 17 | §2.4 |
| 4 | specs | ≥20 行（≥14 个 SR 有版本） | §2.5 |
| 5 | plans | ≥11 行 | §2.5 |
| 6 | implementation（dev@jiade.demo 登录） | 3（showcase SR 不变；dev2 登录 ≥10） | C4 + §2.4 |
| 7 | test-cases | 16 | §2.6 |
| 8 | defects | 8（6 状态 ×1 + severity 3 档覆盖） | §2.7 |
| 9 | releases | 7（archived 5 + draft 1 + 现有 1） | §2.8 |
| 10 | apis | 29（7 分组每组 ≥3） | §2.11 |
| 11 | redis-keys | 10 | §2.12 |
| 12 | database-designs | 9（draft 3 + confirmed 6） | §2.13 |
| 13 | enum-designs | 9（draft 2 + confirmed 7） | §2.13 |
| 14 | projects | 1（不新增，聚焦叙事） | — |
| 15 | repos | 7 | 现有 |
| 16 | databases | 7 | 现有 |
| 17 | knowledge-base | 28 KB docs（7 repo × 4 kinds，加厚版） | §2.14 |
| 旗舰 | kanban | PM 11 列 / Dev 7 列 / QA 6 列全非空 | §1.3 |
| 旗舰 | workflows | ≥11 run（含 B1 waiting、B4/B5 waiting、paused、rejected、done 多个） | §2.9 |
| 旗舰 | chat | （可选）2 会话；检索命中新增 API/redis/知识 | §2.16 |
| 设置 | audit | ≥30 条（gate/state/defect 事件） | §3.4 |

补充断言（人工 demo 走查）：dev@jiade.demo 开 kanban `mine=1` 恰好 3 张 SR 卡；pm@jiade.demo 开 PM 板 B1 列见「对公账户余额查询」卡且徽标「待评审」；知识库检索「逾期提醒」命中 F0009 的 frozen_spec。

---

## §5 风险

| # | 风险 | 缓解 |
|---|---|---|
| R1 | demo_fixture_test 计数断言被新增枚举/库表打破（CI 红） | §3.10 同步改断言；PR 内同 commit 提交 |
| R2 | e2e 补偿扫描对 pending release_pkg 的语义若是「恰好 1 条」 | 新增 release_pkg 全走索引（§3.5）；实现前先读 e2e sweep 断言确认 |
| R3 | StalePause 扫描把 coding pipeline 改 paused，Dev 板 implementing 列演示中途消失 | HeartbeatAt=Now()（§3.8）；验收时 dev server 跑 30 分钟复验 |
| R4 | F0001 的 `eng.Resume` 产物（requirements 是否已生成）在不同 LLM 配置下不一致，PM 板 B1 卡可能缺 | §2.3 末条：seed 末尾条件补行 |
| R5 | 时间戳未回填导致看板/列表排序穿帮（Sprint A 压过 Sprint B） | §3.7 显式回填；验收走查两 sprint 分组展示 |
| R6 | seed 数据量翻倍拉长启动时间 | 新增部分全是 DB 写（无 git init / 无 LLM），预计增量 <1s；如超时把 Sprint A 伪造拆成惰性函数 |
| R7 | 演示账号视角污染（dev 的 implementation 页混入新 SR） | 新 SR 只指派 dev2（§2.4）；C4/C7 不动 |
