# Sentia 产品形态缺口分析（Gap Analysis）

| 字段 | 值 |
| --- | --- |
| 分析日期 | 2026-11-11 |
| 依据文档 | `docs-PRD.md` v0.7、`docs/specs/2026-11-11-agent-execution-layer-spec.md`（SPEC-AE）、`docs/adr/0001–0005`、`docs/prd-frontend-alignment.md` |
| 代码基线 | 后端 `internal/server/server.go`（92 条路由）+ `internal/server/agent.go`（17 条 agent/plugin 路由）、`internal/model/types.go`；前端 `web/src/views/`（24 视图，含流水线与插件中心） |
| 勘误 | 2026-11-11 晚间修订：P0-1 初版"路由 / runner / 前端全部为零"经核实有误（`internal/server/agent.go` 路由、`cmd/sentia/agent.go` 的 `sentia agent` 子命令、`web/src/views/` 流水线与插件中心视图均已在 main，SPEC-AE T9–T15），本版按 SPEC-AE §8/§9 重判已落地与余缺；P0-2 四项欠账当日已由后端清偿；"93 条路由 / 0 条 agent / cmd 仅 sentia / 18 视图"等事实陈述一并修正 |
| 对标产品 | 禅道（ZenTao）、Jira——覆盖完整研发生命周期的 ALM |
| 判定口径 | 已覆盖 / 部分覆盖 / 缺失（沿用 `docs/prd-frontend-alignment.md` 口径） |
| 证据标注 | 【事实】代码/文档可直接验证；【推断】基于证据的产品判断；【假设】需数据或干系人确认 |

---

## 0. 产品定位摘要（判定缺口的前提）

**一句话定位**（README）：研发物料感知与交付平台——单 Go 二进制，内嵌 Vue SPA + SQLite（sqlite-vec），AI 串联「PRD → 需求条目 → spec → plan → agent 编码 → 测试 → 验收 → 发布单」八步 workflow（B1–B8，含 B5.5），四道以上人工 gate，全物料成图 + 全员 RAG chatbot。

**PRD 明确的非目标**（docs-PRD.md §2）——这些是"可明确不做"的判定依据：

- 不做代码托管（agent 写操作仅限 `sentia/feature-*` 授权分支），对接 GitHub / GitLab / Gitea
- 不自建 CI runner（agent 执行层的单次验证性执行除外，持续集成仍对接外部 CI）
- 不做 Jira 替代品，周期管理是最小可用集
- 不做缺陷跟踪模块（v0.7 补录，质量闭环由「用例 fail → B7 验收矩阵 → 驳回 B6/B4」承接）
- 不引入独立向量数据库；第一版不做多租户；chatbot 第一期只读

**结论先行**【推断】：Sentia 不是、也不应是对标禅道/Jira 的全功能 ALM。它的覆盖重心在「需求→交付的 AI 生产线」与「物料知识层」；ALM 中的缺陷跟踪、任务看板/燃尽、代码托管、CI/CD 属于超出定位，PRD 已明确排除（缺陷跟踪于 v0.7 补录）。初版识别的两项 P0 缺口已于 2026-11-11 收敛：**B5.5 Agent 执行层 MVP 已落地 main**（路由 / runner / 前端齐备，见 P0-1 修订），**SPEC-AE Phase 0 硬依赖四项已由后端清偿**（见 P0-2 修订）；当前余缺收敛为 Phase 1 端到端验收（Jiade 演示环境）与 Phase 2 增强项（E-8/E-9/E-10/E-11 等）。

---

## 1. 生命周期覆盖矩阵

对标禅道/Jira 的环节划分，逐环判定：

| # | 生命周期环节 | 禅道/Jira 典型能力 | Sentia 现状 | 判定 | 关键证据 |
| --- | --- | --- | --- | --- | --- |
| 1 | 产品/需求管理 | 需求池、优先级、评审流、版本规划 | PRD 上传→B1 需求条目化（歧义标注/编辑/合并）；feature 八态状态机；挂 sprint。无需求池/优先级字段/独立评审流 | **部分覆盖**（PRD 内已基本达成；池化/评审流为 PRD 外） | `POST /features/:id/prd`（server.go:275）、`/requirements` 路由组（294–297）、`Requirement`/`Feature` 模型 |
| 2 | 计划/任务/开发跟踪 | 任务分配到人、看板、燃尽图、迭代报告 | B5 生成 plan（任务分解/依赖/估点，文档形态非任务实体）；workflow run 可重跑/分叉；sprint 列表 + feature 挂迭代 + CSV 导出。无看板/燃尽/指派 | **部分覆盖**（sprint 最小集已达 PRD 定位；看板/燃尽/任务实体为 PRD 外） | `Sprints.vue`（仅列表+CSV）、`/sprints` 路由（264–266）、`/runs/:id/nodes/:node/rerun`（306） |
| 3 | 代码与评审 | repo 关联、分支/PR/MR、code review | A2 repo CRUD/克隆/感知/KB；repo↔API 分组挂靠（前后端已闭环）；B5.5 worktree 分支下发 + PR diff + gate 审核 **MVP 已落地**（路由、runner、前端齐备，2026-11-11）。无 PR/MR 实体与 review 工作流 | **部分覆盖**（B5.5 MVP 已落地、Phase 1 端到端验收待做；PR/review 流为 PRD 外） | `internal/server/agent.go` 17 条 agent/plugin 路由（pipelines/review/backfill/plugins 等）；`cmd/sentia/agent.go`（`sentia agent` runner 子命令）；`Pipelines.vue`/`PipelinesNew.vue`/`PipelineDetail.vue`/`settings/Plugins.vue` |
| 4 | 测试管理 | 测试用例、测试执行（轮次/套件）、测试报告 | A5 用例后端 CRUD 全、前端无编辑且手动新建不能挂需求条目；B6 AI 生成用例（Given/When/Then，挂需求条目，标注 env_runtime）；结果回填 pass/fail；B7 验收报告前端纯文本呈现。无测试计划/轮次/套件概念 | **部分覆盖** | `/test-cases` 路由（254–257）、`TestCases.vue`（结果下拉+执行环境列）、`FeatureDetail.vue` cases/acceptance tab；对齐报告 B-7 判"部分完成" |
| 5 | 构建/部署/发布 | CI/CD、环境管理、发布单、版本 | A10 发布单（release note/关联 feature/回滚说明）、归档、CI webhook 投递+状态+重发；A11 机器工具链探测（非部署环境）。无 CI/CD、无 dev/staging/prod 环境管理 | **部分覆盖**（PRD 范围内已达成；CI/CD/环境管理为 PRD 外非目标） | `/releases` 路由（284–287）、`handleResendWebhook`、gate.pending/release 事件外发（server.go:85–110）、`/probes`（290–291） |
| 6 | 缺陷/Bug 跟踪 | bug 生命周期、指派、severity、统计 | **无 bug 实体**。唯一"失败"记录是 `TestCase.result=fail`。无生命周期/指派/统计 | **缺失**（判定为超出定位，见 §3） | `types.go` 45 个模型无 Bug/Issue；PRD A1–A11 无此模块 |
| 7 | 横切：通知/权限/报表/审计/搜索 | 站内通知、RBAC、自定义报表、操作日志、全局搜索 | 权限：RBAC 角色×动作矩阵+组切换+拒绝记审计（**已覆盖**）；审计：append-only 全量、`before_id` keyset 分页（**已覆盖**）；报表：Dashboard 北极星+过程指标（**已覆盖**，无自定义报表）；通知：站内 `GET /gates/pending` 待办聚合端点已实现（前端 Dashboard 卡片待接，P1-3），gate.pending/release 事件外发仍为单一 CI webhook URL（**部分**）；搜索：API 模糊搜索+RAG 问答+图谱影响面，无全局统一搜索框（**部分**，RAG 为差异化替代） | **部分覆盖** | `/matrix`、`/audit`、`/stats/dashboard`、`/gates/pending`（server.go:312）、`Dashboard.vue`（avg_cycle_days、gate_pass_rate）、server.go:76–99（gate 事件外发）、`Layout.vue` 无搜索框 |

**总量结论**【推断】：7 环节中 0 个完全缺失且属 PRD 内该做的；Sentia 在自己划定的定位内完成度高（前端对齐 76% 为 11-10 基线，11-10 又闭环 repo 挂靠与项目成员，11-11 落地 B5.5 MVP 与插件中心）。相对禅道/Jira 的"缺失"绝大多数是**主动的定位裁剪**而非欠账；真正的欠账已收敛为 B5.5 的 Phase 1 端到端验收（Jiade 演示环境）与 Phase 2 增强项。

---

## 2. PRD 内该补的缺口（按 P0/P1/P2）

> 排序依据：RICE 简化版——PRD/SPEC 优先级（Must > Should）× 阻塞面（是否卡核心卖点或下游链路）× 后端就绪度。

### P0（不做则核心卖点不成立）

| # | 缺口 | 现状证据 | 为什么重要 | 粗粒度建议 |
| --- | --- | --- | --- | --- |
| P0-1 | **B5.5 Agent 执行层 + 插件中心落地**【勘误后重判】：初版"路由、runner、事件流、前端全部为零"有误——SPEC-AE MVP（T9–T15 + T-final）已落地 main。余缺为 Phase 1 端到端验收与 Phase 2+ 增强 | 【事实·已落地】① 路由：`internal/server/agent.go` 17 条（pipelines CRUD/`logs`（cursor 增量事件流）/`diff`/`actions`（pause\|resume\|cancel\|retry）/`review`（审核 gate）/`backfill`（回填 B6/B7）、`/agent/executors`、plugin-registries 4 条、plugins 4 条）；② runner：`cmd/sentia/agent.go` `sentia agent` 子命令（`--interval`/`--once`，轮询认领；初版称"cmd 仅 sentia"系误解——SPEC §5 部署决策即同二进制子命令，非独立 `sentia-agent` 目录）；③ 执行器：`internal/agent/`（AgentExecutor 接口 + Claude 执行器 + worktree/testrun/plugins）；④ 前端：`Pipelines.vue`（列表）/`PipelinesNew.vue`（四步下发向导）/`PipelineDetail.vue`（阶段条+轮询日志流+测试与回传页签）/`settings/Plugins.vue`（已安装/市场/安装确认），`router.ts` 已挂对应路由；⑤ `implementing` 已入 feature 状态机。对照 SPEC §8：Phase 0 代码欠账见 P0-2，Phase 1 的 E-1~E-6、§4.4 插件中心、§4.7 流水线 UI P0 切片、Claude 执行器均已实现（v1 轮询刷新契约 + 心跳 sweep + 同库互斥亦就位）。【事实·余缺】Phase 1 验收项「Jiade 演示环境跑通真实 feature 全链路 + 两次 run 插件装配清单一致」尚无验收记录【假设：待执行确认】；Phase 2 的 E-8 修复循环、E-9 plan 任务级编排、E-10 插件审批（无 approvals 端点）、E-11 成本统计、暂停/恢复 UI、langchaingo 第二执行器未做；SSE 升级与多 repo 并行（E-12 完整策略）留 Phase 3 | 【推断】B5.5 是 PRD v0.7 与 SPEC-AE 的核心增量；MVP 落地后"feature 只能停在 plan"的结构性缺口已消除，北极星指标具备兑现路径。风险从"建不出来"转为"验收未走完 + 增强项未排期" | ① 用 Jiade 演示环境执行 Phase 1 端到端验收并归档记录（冻结 spec → 分支下发 → agent 编码 → 测试回填 → 架构审核 → in_test）；② Phase 2 按 E-8（限次修复循环）→ E-9（plan 任务映射）排序；③ E-10/E-11 随插件审批与成本可见需求排期 |
| P0-2 | **SPEC-AE Phase 0 硬依赖四项欠账——已清偿（2026-11-11，后端）** | 【事实】① A6-2/A6-4 模板版本化 + run 级 pin：`PUT /templates/:id` 版本化更新，workflow 触发支持 `template_versions`（TplPin：spec/plan/testcase/release 四 kind）随 run 落库、分叉继承 pin；② B-12 主动暂停：`POST /runs/:id/pause` 与既有 `/resume` 对称（server.go:310）；③ A2-2 自动感知 + HEAD 增量：注册后异步自动感知，后台周期增量感知间隔可配（设置 `repo.sense_interval` / 环境变量 `SENTIA_REPO_SENSE_INTERVAL`，默认 10m），远端 HEAD 未变自动跳过；④ A11 探测扩展：probe 注册表新增 claude/codex CLI 在位与版本探测。同批清偿：`GET /gates/pending` 待办聚合端点（P1-3 后端侧）、audit `before_id` keyset 分页 | 【推断】SPEC §9.1"否则 E-1/E-6 承诺不成立"的前置条件现已成立；run 级模板 pin 使 agent run 可回溯"当时用了哪个模板版本"（审计/可复现） | 状态：**已完成**。遗留为前端接线（FeatureDetail 暂停/恢复按钮、Dashboard 待办卡片），并入 P1-3 与 P1-1 迭代顺手交付 |

### P1（影响角色闭环与验收质量）

| # | 缺口 | 现状证据 | 为什么重要 | 粗粒度建议 |
| --- | --- | --- | --- | --- |
| P1-1 | **B7 验收报告结构化呈现**：需求条目 × 用例结果矩阵、未覆盖项高亮、一键驳回到 B6 | 【事实】对齐报告 B-7 判"部分完成"：`FeatureDetail.vue` acceptance tab 纯文本展示；后端 B7 引擎已产出覆盖矩阵 | 【推断】B7 是产品角色（PRD §3 关键动作"验收"）的核心页面；纯文本削弱"不追着开发问状态"的价值主张，且驳回路径不直观 | 前端为主：矩阵表格组件 + 未覆盖行高亮 + 行内"驳回至 B6"按钮（复用已有 reject 端点） |
| P1-2 | **A5 用例编辑 + 手动新建挂需求条目** | 【事实】对齐报告 A5-1 判"部分完成"：`TestCases.vue` 无编辑；手动新建只填 feature_id，挂靠仅来自 B6 自动生成 | 【推断】PRD A5 验收要求"用例 CRUD、与需求条目关联"；测试角色手工补充用例是常态，现在只能删了重建 | 前端为主：用例弹窗补编辑态 + 需求条目下拉（数据已有 `/features/:id/requirements`） |
| P1-3 | **gate 待办站内可见性**（"待我确认"聚合）——已裁定进 P1（PRD 0.7 gate 机制收录） | 【事实】后端 `GET /gates/pending` 已实现（server.go:312，按 waiting_gate 聚合）；gate.pending/release 事件外发仍为单一 CI webhook URL（server.go:76–99）；前端 Dashboard 尚无待办聚合卡片 | 【推断】四道人工 gate 的确认人是流程瓶颈；确认人若不主动打开 feature 详情页就不知道有待办，直接影响交付周期北极星 | 最小做法（P1）：Dashboard 加"待我确认的 gate"聚合卡片（数据源 `GET /gates/pending`，后端已就绪）；外发 IM webhook 多目标通知标注二期 |

### P2（长尾补齐，按迭代顺手做）

沿用对齐报告 §2 的 P2/P3 清单【事实】，不重复展开：A3-4 接口示例字段、A3-6 Markdown 渲染预览、A4-3 DDL 定时刷新、A4-4 Redis key 编辑与检索、A10-2 发布单 diff/用例结果回放增强、A6-3 模板灰度调整、chatbot 历史消息引用回放、A1-1 迭代编辑/改期。

**背景信息勘误**【事实】：任务背景中"已知 P0 缺口：分组挂靠 repo 前端 UI 为零"已过时——`docs/prd-frontend-alignment.md` 落地记录（2026-11-10）属实，`APIs.vue`（L285/364/402–424 挂靠管理+孤儿警示）与 `Repos.vue`（L140–141）均已调用 `GET/PUT /repos/:id/groups` 与 `GET /repo-groups`。该项已闭环，不列入本次缺口。

---

## 3. PRD 外：可明确不做 / 超出定位（对标禅道/Jira 的差距中"不该补"的部分)

| # | ALM 能力 | 判定 | 依据与理由 |
| --- | --- | --- | --- |
| X-1 | **缺陷/Bug 跟踪模块**（禅道核心：bug 生命周期/指派/severity/统计） | 不做（PRD 0.7 已明确写入非目标） | 【事实】PRD A1–A11 无 bug 模块；PRD 0.7（2026-11-11）已将"不做缺陷跟踪模块"写入非目标，§3 测试组 chatbot 视角同步改为"失败用例与验收记录"，措辞与实现对齐。【推断】质量闭环已由「用例 fail → B7 验收矩阵 → 驳回 B6/B4」承接，自建 bug tracker 会滑向 Jira 替代品。**动作已完成**（PRD 0.7）；远期若需要，以"失败用例一键转需求条目"做轻量桥接 |
| X-2 | 任务分配到人、看板、燃尽图、工时（Jira 核心） | 不做 | 【事实】PRD 非目标明确"不做 Jira 替代品，周期管理是最小可用集"；sprint 已达成最小集（挂 feature + 状态列表 + CSV 导出）。B5 plan 的任务分解是 AI 产物文档，不是人的任务池 |
| X-3 | 代码托管、PR/MR 实体、code review 工作流（GitLab/Gitea 核心） | 不做 | 【事实】PRD 非目标明确"不做代码托管"；SPEC-AE 明确排除"自动合并、issue/PR 评论形态"。评审语义由 B5.5 gate（人工审 diff + 测试报告）承接 |
| X-4 | 自建 CI/CD、dev/staging/prod 环境管理、部署编排 | 不做 | 【事实】PRD 非目标明确"不自建 CI runner，对接外部 CI 发 webhook 收回调"；A11 探测的是宿主机工具链而非部署环境。现有 webhook 投递+重发已覆盖集成点 |
| X-5 | 多租户、OIDC/SSO、chatbot 写操作 | 二期后置 | 【事实】README"二期（PRD 明确后置）"清单明列；docs-PRD §2 亦载明 |
| X-6 | Wiki/文档协作（禅道文档模块） | 不做 | 【推断】文档诉求已由 A6 模板资产（版本化）+ repo 感知 KB（A2）+ OpenAPI 文档（A3）分侧承接；自建 wiki 与"物料连接成图"主线无关 |
| X-7 | 全局统一搜索框 | 可选、低优 | 【事实】Layout 无全局搜索；现有 API 模糊搜索 + chatbot RAG 问答 + 图谱影响面查询。【推断】RAG 是比关键词搜索更强的检索形态，全局搜索框仅作导航便利，不构成缺口 |

---

## 4. 与禅道/Jira 的差异化定位建议

1. **一句话区隔**【推断】：禅道/Jira 是"人驱动的过程记录系统"（人填单、人流转、人统计）；Sentia 是"AI 驱动的物料-交付管线"（AI 产出、人只做 gate 质检、物料自动成图）。两者是竞合而非替代——需求与排期可继续留在 Jira，Sentia 承接「PRD → PR diff + 测试报告」的生产段。

2. **护城河三件套，补缺口优先深化它们而非横向铺 ALM 功能**：
   - 物料图谱与影响面（`GET /graph/impact`、Vectra）——禅道/Jira 均无跨物料影响分析；
   - B 链 AI 串联（B1–B8 + B5.5）——P0-1/P0-2 的优先级判断已兑现（B5.5 MVP 落地、Phase 0 清欠完成），后续深化看 Phase 1 验收与 Phase 2 增强；
   - 按组定制 RAG（chatbot 视角随激活组切换）——ALM 产品的搜索/报表不可比。

3. **集成优先于自建**：对 Jira/GitHub/IM 的读写集成（导入需求、推送 gate 事件）比在 Sentia 内复刻 bug tracker/看板的性价比高一个量级，且不稀释"单二进制零依赖"的交付形态（PRD §5 非功能）。

4. **PRD 修订建议汇总**【推断】：①非目标补"不做缺陷跟踪模块"——已落地（PRD 0.7）；②§3 测试组 chatbot 视角"历史缺陷"改为"失败用例与验收记录"——已落地（PRD 0.7）；③gate 待办通知已裁定进 P1（PRD 0.7 gate 机制收录：Dashboard 站内"待我确认的 gate"聚合，外发 IM webhook 多目标二期，即本报告 P1-3）。

---

## 附：证据索引

| 主题 | 文件 |
| --- | --- |
| PRD | `docs-PRD.md`（§2 目标/非目标、§4 A/B/C/D 层、§7 里程碑） |
| SPEC-AE | `docs/specs/2026-11-11-agent-execution-layer-spec.md`（§3 范围、§9.1 硬依赖） |
| ADR | `docs/adr/0003`（repo 挂靠）、`0004`（执行器与 runner）、`0005`（worktree 与测试分层） |
| 前端对齐基线 | `docs/prd-frontend-alignment.md`（76%/15%/9% 三档统计、§2 优先级、落地记录） |
| 后端路由 | `internal/server/server.go`（92 条）+ `internal/server/agent.go`（17 条 agent/plugin 路由，全文核对） |
| 数据模型 | `internal/model/types.go`（AgentPipeline*/Plugin* 模型已由 agent.go 路由接线） |
| 前端视图 | `web/src/router.ts` + `web/src/views/`（24 视图，含 Pipelines/PipelinesNew/PipelineDetail/settings/Plugins） |
| 通知机制 | `internal/server/server.go` L76–99（gate.pending/release 外发 webhook）、L312（`GET /gates/pending` 站内待办聚合） |
| 仪表盘指标 | `web/src/views/Dashboard.vue`（avg_cycle_days、gate_pass_rate） |
