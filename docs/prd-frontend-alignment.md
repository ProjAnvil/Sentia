# Sentia PRD 与前端实现对齐分析报告

| 字段 | 值 |
| --- | --- |
| 依据 PRD | `docs-PRD.md` v0.6（2026-11-09，待评审） |
| 前端代码基线 | `web/src/`（18 个视图，约 3000 行；router 见 `web/src/router.ts`） |
| 后端代码基线 | `internal/server/server.go`（路由注册 L155–L322）、`internal/knotapi/`、`internal/workflow/engine.go` |
| 分析日期 | 2026-11-10 |
| 分析范围 | 只做分析，未改任何代码 |
| **落地记录** | 2026-11-10 实施：**A2-3 API 分组 ↔ repo 挂靠管理已完成**（设置页「服务与代码库」主入口 + APIs 页轻入口/徽标/孤儿警示；新增 `GET /api/repo-groups` 全量映射端点）；**A1-2/C3 项目成员管理已完成**（Projects 页成员弹窗）；**§3 IA 建议已实施**（设置页分区制 ①–⑧，主页 9 项，旧路径全部 redirect）。Gherkin 两条场景经 UI+API 双侧验证通过。 |

判定口径：

- **已完成**：PRD 要求的功能点在前端有可用交互，且所依赖的后端 API 已接通。
- **部分完成**：主流程可用，但 PRD 验收标准中有明确缺口（缺字段、缺编辑、缺自动化等）。
- **缺失**：前端完全没有对应交互（后端可能已就绪）。

---

## 1. 功能清单与对齐表

### 1.1 平台通用

| 编号 | 功能点 | PRD 位置 | 判定 | 前端证据 | 缺口说明 |
| --- | --- | --- | --- | --- | --- |
| P-1 | 登录 / 鉴权 / 路由守卫 | §3、§5 | 已完成 | `web/src/views/Login.vue`、`web/src/router.ts` L32-35、`web/src/stores/auth.ts` | — |
| P-2 | 仪表盘：状态分布、北极星与过程指标、首次使用引导 | §2 成功指标 L70-73 | 已完成 | `web/src/views/Dashboard.vue`（`/stats/dashboard` + `/onboarding`） | — |
| P-3 | 审计日志查看（append-only 全量） | §5 L237 | 已完成 | `web/src/views/Audit.vue`（`GET /audit`） | 无分页/筛选，量大后不可用（次要） |
| P-4 | 影响面图谱（物料连接可视化） | §4-A L95、G1 | 已完成 | `web/src/views/FeatureDetail.vue` L495-511（`GET /graph/impact` + 跳转） | — |

### 1.2 A 层：物料管理与连接（知识层）

PRD §4-A 总表 L97-109；分模块细则 L111-156。

| 编号 | 功能点 | PRD 位置 | 优先级 | 判定 | 前端证据 | 缺口说明 |
| --- | --- | --- | --- | --- | --- | --- |
| A1-1 | 项目建档 CRUD（归属组、周期起止） | L99 | Must | 已完成 | `web/src/views/Projects.vue` | — |
| A1-2 / C3 | 人员 ↔ 项目多对多、项目内角色 | L203（C3）、后端 `GET/POST/DELETE /projects/:id/members`（server.go L208-212） | Must | **缺失** | 无任何视图调用 members 端点 | gate 路由与物料权限解析依赖此数据；后端就绪、前端零接线 |
| A2-1 | 代码库接入 CRUD（地址/token/分支策略/默认分支） | L100 | Must | 已完成 | `web/src/views/Repos.vue` L30-55 | token 编辑时留空即不换，符合加密存储 |
| A2-2 | 代码库感知：文件索引、KB、感知触发 | L148（A2 验收）、L173（B3） | Must | 部分完成 | `Repos.vue`（`POST /repos/:id/scan`、`/files`、`/kb`） | 只有手动「感知索引」；PRD 验收要求"注册后 10 分钟内自动产出、HEAD 变化后自动增量更新"，前端无自动触发/状态提示 |
| A2-3 | API 分组 ↔ repo 挂靠管理（建立、展示、换绑） | ADR 0003（`docs/adr/0003-repo-group-association-owned-by-sentia.md`）；后端 `GET/PUT /api/repos/:id/groups`（server.go L234-235、L798-840） | Must（图谱/B3 依赖） | **缺失** | 全 `web/src` 无 `repos/:id/groups` 调用；`APIs.vue` L314-331 建组/改名仅提交 name；`Repos.vue` 无关联管理 | 详见第 5 节专项评估。新建分组默认为"孤儿"，不进图谱、不进 B3 探索 |
| A3-1 | API 分组 CRUD（分组 → 接口两级组织） | L114 | Must | 已完成 | `web/src/views/APIs.vue` L313-339（`/knot/groups` 增改删） | — |
| A3-2 | 接口 CRUD（HTTP/RPC、方法、路径、备注） | L113 | Must | 已完成 | `APIs.vue` L341-393（`/knot/apis` 增改删 + duplicate） | — |
| A3-3 | 请求/响应参数 schema（支持嵌套） | L114 | Must | 已完成 | `APIs.vue` L395-467（JSON Schema ↔ 参数树互转，`PUT /knot/apis/:id/parameters`） | — |
| A3-4 | 接口示例（examples） | L114（"示例"，借鉴 Knot 功能集） | Must | **缺失** | 表单与接口定义中无 example 字段 | — |
| A3-5 | 模糊搜索（跨分组） | L114 | Must | 已完成 | `APIs.vue` L255-294（`GET /knot/apis?keyword=` 服务端搜索 + 防抖 + 过期响应丢弃 + 分组跳转） | — |
| A3-6 | Markdown 文档 | L114 | Must | 部分完成 | `APIs.vue` L119（note 以 Markdown 文本存储） | 仅纯文本 textarea，无渲染预览、无独立文档页 |
| A3-7 | OpenAPI 导入（含预览） | L115、L149 | Must | 已完成 | `APIs.vue` L138-168、L469-495（`POST /knot/import` + dryRun 预览；另支持 Postman/Knot JSON） | — |
| A3-8 | OpenAPI 导出（无损往返） | L115、L149 | Must | 已完成 | `APIs.vue` L170-204、L497-520（`POST /knot/export`，openapi/html/postman/json 四格式、分组/勾选范围） | — |
| A4-1 | DB 注册（SQLite/MySQL/PG，DSN 挂 repo） | L120 | Must | 已完成 | `web/src/views/Databases.vue` L27-52 | 无编辑（注册后 DSN 不可改，只能删重建，次要） |
| A4-2 | DDL 自动感知（快照） | L121、L150 | Must | 已完成 | `Databases.vue`（`POST /databases/:id/snapshot`、快照历史弹窗） | — |
| A4-3 | DDL diff（定时/手动刷新、版本化） | L122（diff Should） | Should | 部分完成 | `Databases.vue`（Diff 历史弹窗，v→v 展示） | 仅随手动快照产生 diff；PRD 的"定时刷新"无；"差异进 feature 上下文"属后端逻辑 |
| A4-4 | Redis key 设计（key 模式/TTL/value 结构/序列化/场景，挂 feature） | L123、L150 | Must | 部分完成 | `web/src/views/RedisKeys.vue`（录入/删除/列表，关联 repo 与 feature） | 无编辑、无检索（PRD 验收"可录入、检索、挂到 feature"中的检索缺失） |
| A5-1 | 用例 CRUD（前置/步骤/预期） | L103 | Must | 部分完成 | `web/src/views/TestCases.vue` | 无编辑；手动新建只填 feature_id，不能直接挂需求条目（挂靠仅来自 B6 自动生成） |
| A5-2 | 用例 ↔ 需求条目关联与覆盖数展示 | L151 | Must | 已完成 | `FeatureDetail.vue` L74-90（需求条目表显示 case_count 与挂靠 repo） | — |
| A6-1 | 内置默认模板开箱可用 | L152 | Must | 已完成 | `web/src/views/Templates.vue`（列表含默认标记；内置模板由后端 seed） | — |
| A6-2 | 模板版本化（修改产生新版本、版本列表） | L152 | Should | **缺失** | `Templates.vue` 仅新建 + 预览；后端也只有 `GET/POST /templates`（server.go L258-259），无 PUT/版本接口 | 需后端补版本化接口后前端跟进 |
| A6-3 | 灰度 / 默认切换 | L106 | Should | 部分完成 | `Templates.vue`（新建时可设 rollout 与 is_default，列表展示灰度徽标） | 存量模板不可调整灰度/默认 |
| A6-4 | workflow 执行可指定模板版本 | L152 | Should | **缺失** | 启动 workflow（`FeatureDetail.vue` L338-344）无模板选择参数 | — |
| A7-1 | 角色 × 动作矩阵配置 | L153、L199（C2） | Must | 已完成 | `web/src/views/Org.vue` L35-52（`GET/PUT /matrix`，toggle 即时生效） | — |
| A7-2 | 无权限读写被拒绝并记审计 | L153 | Must | 已完成 | 后端 `server.go` L181-196 读侧 RBAC 中间件 + 写侧 `require()`；前端统一 toast（`web/src/api/http.ts`） | — |
| A8-1 | sprint 管理：建/删、feature 挂迭代、状态列表导出 | L108、L154 | Could | 已完成 | `web/src/views/Sprints.vue`（展开看 feature、导出 CSV）；`Features.vue` 新建时选迭代 | 无迭代编辑/改期（次要） |
| A9-1 | feature 状态机展示 + 推进（非法跳转拒绝） | L133、L147 | Must | 已完成 | `FeatureDetail.vue` L15-19、L308-311、L378-384（advance 仅允许向后逐级） | — |
| A9-2 | 状态变更时间与操作人可查 | L147 | Must | 已完成 | `web/src/views/Audit.vue` | — |
| A10-1 | 发布记录归档、查看、编辑 | L108、L155 | Must | 已完成 | `web/src/views/Releases.vue` + `FeatureDetail.vue` L134-145、L483-492 | — |
| A10-2 | 发布单含关联 feature、用例结果、代码 diff，可按时间回放 | L155 | Must | 部分完成 | Releases.vue 查看 release note / 回滚说明 | 无"代码 diff 摘要"与"用例结果矩阵"的回放视图（B8 产物有 note/rollback，diff 维度未呈现） |
| A10-3 | CI webhook 触发与重发 | L191（B8、M4） | Must | 已完成 | `Releases.vue` resend-webhook；`Settings.vue` L39-48 配置地址 | — |
| A11-1 | 探测结果展示（版本/路径）+ 手动刷新 | L128、L156 | Must | 已完成 | `web/src/views/Probes.vue`（`GET /probes`、`POST /probes/refresh`） | — |
| A11-2 | 探测可整体/单项关闭 | L131、L156 | Must | 已完成 | `Settings.vue` L50-62（probe.disabled 开关） | — |

### 1.3 B 层：Workflow（核心卖点）

PRD §4-B L158-192。后端 `internal/workflow/engine.go` L80（B1→B8 LangGraph 全图 + gate Interrupt）。

| 编号 | 功能点 | PRD 位置 | 判定 | 前端证据 | 缺口说明 |
| --- | --- | --- | --- | --- | --- |
| B-0 | 一键 kickoff：上传 PRD → 建 feature → 启动 workflow | L164（B1） | 已完成 | `Features.vue` L137-167（三步串联调用） | — |
| B-1 | B1 需求条目：解析、歧义标注、编辑/删除 | L184 | 已完成 | `FeatureDetail.vue` L72-91、L414-430 | — |
| B-2 | B2 挂靠微服务：候选推荐可改/可拒 + 理由 + 审计 | L185 | 已完成 | `FeatureDetail.vue` L185-204、L431-450（复选 repo + 理由；全部取消 = 拒绝） | — |
| B-3 | B3 探索报告展示 | L186 | 已完成 | `FeatureDetail.vue` L115（exploration tab） | 引用链接是否逐条可点取决于后端产出内容 |
| B-4 | B4 spec：AI 初稿 + 版本列表 + 冻结标记 + 人工编辑 | L187 | 已完成 | `FeatureDetail.vue` L96-117、L452-480（版本切换、保存新版本、冻结徽标） | — |
| B-5 | B5 plan：生成 + 编辑 + 版本 | L188 | 已完成 | `FeatureDetail.vue` L469-480 | — |
| B-6 | B6 用例：生成 + 结果回填（标注运行时） | L189 | 已完成 | `FeatureDetail.vue` L119-133（cases tab 结果下拉）；`TestCases.vue` 列显示 env_runtime | — |
| B-7 | B7 验收报告：需求 × 用例矩阵、未覆盖高亮、驳回到 B6 | L190 | 部分完成 | `FeatureDetail.vue` L116（acceptance tab 文本展示）；驳回机制见 B-10 | 报告以纯文本呈现，无"矩阵 + 未覆盖项高亮"结构化视图 |
| B-8 | B8 发布单：生成、编辑、归档 | L191 | 已完成 | `FeatureDetail.vue` L134-145、L482-492 | — |
| B-9 | gate 通过 / 驳回（意见必填）/ 驳回目标步 | L175-180、L192 | 已完成 | `FeatureDetail.vue` L47-55、L346-363（驳回意见必填、可选目标步） | — |
| B-10 | gate 分叉新分支（并行方案对比） | L179 | 已完成 | `FeatureDetail.vue` L54、L370-376 | — |
| B-11 | 重跑单步 / 失败重试 | L179、L184 | 已完成 | `FeatureDetail.vue` L56-58、L365-368 | — |
| B-12 | workflow 主动暂停 / 恢复 | L179 | Must | 部分完成 | 失败自动 paused 可重试；后端有 `POST /runs/:id/resume`（server.go L300） | 无"暂停"按钮，resume 端点前端未接 |

### 1.4 C 层：组织

PRD §4-C L194-205。

| 编号 | 功能点 | PRD 位置 | 判定 | 前端证据 | 缺口说明 |
| --- | --- | --- | --- | --- | --- |
| C-1 | 人员管理：增删改查、组归属、重置密码 | L198（C1） | 已完成 | `web/src/views/Org.vue` L8-33（"邮箱邀请"为表单建号，非发邮件，可接受） | — |
| C-2 | 五组配置、一人多组、激活组切换 | L205（C4）、L216（D2 前提） | 已完成 | `Org.vue` 编辑组；`Layout.vue` L21-28 顶栏切组 | — |

（C2 权限矩阵与 A7-1 同一实现，见 1.2；C3 项目成员见 A1-2，判缺失。）

### 1.5 D 层：Chatbot

PRD §4-D L207-226。

| 编号 | 功能点 | PRD 位置 | 判定 | 前端证据 | 缺口说明 |
| --- | --- | --- | --- | --- | --- |
| D-1 | 全物料 RAG 问答（SSE 流式） | L213、L234 | 已完成 | `web/src/views/Chat.vue` L100-153（fetch 流式解析 session/delta/done 事件） | — |
| D-2 | 按组定制回答（界面切组） | L214 | Should | 已完成 | 回答视角跟随顶栏激活组（`Chat.vue` L60 提示 + `Layout.vue` 切组） | — |
| D-3 | 引用溯源可点击跳转 | L215 | Must | 已完成 | `Chat.vue` L26-33、L164-176（citations + impacts 双通道跳转） | — |
| D-4 | 权限内检索（引用不越权） | L216 | Must | 已完成 | 由后端 RBAC 约束（§1.2 A7-2）；前端无越权展示路径 | — |
| D-5 | 会话记忆（会话列表 + 历史加载） | L217 | Should | 已完成 | `Chat.vue` L80-92（sessions + messages） | 历史消息回放不带回引用（次要） |
| D-6 | 优雅降级提示 | L218 | Must | 已完成 | `Chat.vue` L144（degraded 时 toast"返回检索片段"）；`Layout.vue` 顶栏常驻 LLM 状态徽标 | — |

### 1.6 统计

| 判定 | 数量 | 占比 |
| --- | --- | --- |
| 已完成 | 44 | 76% |
| 部分完成 | 9 | 15% |
| 缺失 | 5 | 9% |
| 合计 | 58 | — |

缺失 5 项：A1-2/C3 项目成员管理、A2-3 API 分组 ↔ repo 挂靠、A3-4 接口示例、A6-2 模板版本化、A6-4 workflow 指定模板版本。
部分完成 9 项：A2-2、A3-6、A4-3、A4-4、A5-1、A6-3、A10-2、B-7、B-12。

---

## 2. 缺失与半成品功能优先级排序

排序依据：RICE 简化版——PRD 优先级（Must > Should）× 阻塞面（是否卡住图谱/B3/权限等下游）× 后端就绪度（就绪则前端投入即产出）。

| 优先级 | 功能 | 理由 | 备注 |
| --- | --- | --- | --- |
| **P0** | A2-3 API 分组 ↔ repo 挂靠管理 UI | 后端 `GET/PUT /api/repos/:id/groups` 已就绪（ADR 0003 落地完毕，明确标注"前端任务"）；不做则新建分组永远是孤儿——图谱 PROVIDES 边断、B3 探索丢接口、repo 的 api_count 不计，且用户无感知 | 用户核心诉求，见第 5 节 |
| **P1** | A1-2/C3 项目成员管理 UI | 后端 members 端点齐备（server.go L208-212）；PRD C3 为 Must，gate 路由与物料权限解析依赖"人员 ↔ 项目 + 项目内角色"数据 | 建议随设置页改版一并做进"组织与权限"分区 |
| **P1** | A6-2 + A6-4 模板版本化与 workflow 指定版本 | PRD A6 验收标准两条均未达；B 链产出风格可控性的前提 | 需后端先补 PUT/版本接口，前端再接（后端欠账在先） |
| P2 | A3-4 接口示例字段 | "借鉴 Knot 功能集"清单中的遗漏项，API 文档完整性问题，不阻塞主链 | 前后端都需补 |
| P2 | B-7 验收矩阵结构化呈现（未覆盖高亮 + 一键驳回到 B6） | B7 是产品经理（画像 A/C）的核心页面，纯文本报告削弱"不追着开发问状态"的价值主张 | 前端为主 |
| P2 | A2-2 注册后自动感知 + HEAD 增量更新提示 | PRD A2 验收明确要求"10 分钟内自动产出"；现状手动 scan | 后端调度 + 前端状态提示 |
| P3 | A10-2 发布单 diff/用例结果回放、A4-4 Redis key 编辑与检索、A5-1 用例编辑与手动挂需求、A6-3 灰度调整、B-12 主动暂停 | 长尾补齐，单点投入小 | 按迭代顺手做 |

---

## 3. 信息架构（IA）建议：主页 vs 设置页

用户主张：**主页只保留物料 CRUD（API、API group 等）；配置类功能（Knot 地址、环境、repo/微服务注册管理等）收敛到独立设置页。** 按此主张逐条判定现有 16 个主导航项：

| 现导航项 | 现位置 | 判定 | 理由 |
| --- | --- | --- | --- |
| 仪表盘 | 主页 | 主页（保留） | 状态概览与北极星指标，是工作台入口而非配置 |
| 功能（Feature）/ Feature 详情 | 主页 | 主页（保留） | 核心物料 + workflow 操作面，最高频 |
| API 接口（含分组） | 主页 | 主页（保留） | 用户主张点名保留的物料 CRUD |
| 缓存设计（RedisKeys） | 主页 | 主页（保留） | 物料 CRUD，日常录入并挂 feature |
| 测试用例 | 主页 | 主页（保留） | 物料 CRUD |
| 周期（Sprints） | 主页 | 主页（保留） | 交付物料（feature 挂迭代看进度），产品侧日常消费 |
| 发布记录 | 主页 | 主页（保留） | 物料归档与回放 |
| Chatbot | 主页 | 主页（保留） | 全员工具；后续可升级为全局侧边抽屉 |
| **代码库（Repos）** | 主页 | **设置页（放错位置）** | 用户主张点名：repo/微服务注册管理属配置类。低频管理员动作，含 token 凭证；且是 API 分组挂靠管理的自然载体 |
| **生成模板（Templates）** | 主页 | **设置页（放错位置）** | 控制 B 链生成风格的配置，仅管理员关心 |
| **机器环境（Probes）** | 主页 | **设置页（放错位置）** | 用户主张点名"环境"进设置；探测开关已在 Settings，查看/刷新应与开关同处"运行环境"分区 |
| **组织与权限（Org）** | 主页 | **设置页（放错位置）** | 人员/组/矩阵是典型系统管理配置 |
| 数据库（Databases） | 主页 | 设置页（建议迁移，中等强度） | 注册动作（DSN 凭证）属集成配置；快照/diff 历史是物料消费，可随迁或在 feature 上下文内查看 |
| 项目（Projects） | 主页 | 设置页（弱建议） | 低频结构建档，与组织/权限同层；若团队把项目当日常过滤入口，保留主页亦可接受 |
| 审计日志（Audit） | 主页 | 设置页（弱建议） | 管理员工具；如需保留独立入口给合规角色，可留主导航但仅 admin 可见 |
| 设置（Settings） | 设置页 | 设置页（位置正确） | 现有 LLM / CI Webhook / 探测开关三块本就属于此 |

放错位置结论：**强判定 4 项**——代码库、生成模板、机器环境、组织与权限应立即迁入设置页；**中等 1 项**（数据库拆分/迁移）；**弱建议 2 项**（项目、审计日志）。

建议的目标结构：

```
主导航（工作台，8 项）
  仪表盘 | 功能 | API 接口 | 缓存设计 | 测试用例 | 周期 | 发布记录 | Chatbot

设置页（/settings，分区制）
  ① 平台集成      LLM 配置（现 Settings）· CI 发布 Webhook（现 Settings）
  ② 服务与代码库  repo/微服务注册（现 Repos）· API 分组挂靠管理（P0 新增）· 感知索引状态
  ③ 数据源        DB 注册与快照/diff（现 Databases）
  ④ 运行环境      探测结果与刷新（现 Probes）· 探测开关（现 Settings）
  ⑤ 生成配置      模板管理（现 Templates）
  ⑥ 组织与权限    人员/组/矩阵（现 Org）· 项目成员管理（P1 新增）
  ⑦ 组织结构      项目建档（现 Projects，弱建议）
  ⑧ 审计日志      （现 Audit，弱建议）
```

关于"Knot 地址"配置的说明：当前架构中 Knot 以库形式内嵌（ADR 0001、0002），**不存在独立 Knot 地址**，设置页无需该字段；若未来 Knot 外置部署，应在"平台集成"分区增加地址与凭证项。用户主张中的这一条在现实现里无可落点，属于概念残留，建议在 PRD 中同步修订。

---

## 4. 三档统计与结论摘要

见 §1.6 统计表（44 / 9 / 5）与 §2 优先级排序。

---

## 5. 专项评估：API group 挂靠 repo（微服务）流程

### 5.1 后端能力（已就绪）

- 数据模型：`repo_groups` 关联表，复合主键 `(repo_id, group_id)`，多对多（一 repo 多分组、一分组多 repo），按 ID 关联与名字解耦（`internal/store/repo_groups.go`；ADR 0003）。
- 管理接口：`GET /api/repos/:id/groups` 返回 `{groupIds}`；`PUT /api/repos/:id/groups` body `{groupIds:[...]}` **全量替换式换绑**（空数组清空），校验分组存在，权限 `entity:write`，变更后防抖重建图谱（`internal/server/server.go` L234-235、L798-840）。
- 存量回填：升级时按"同名分组"一次性补关联（`knotapi.BackfillRepoGroups`，只补不删）。
- 级联：删除 repo 事务内清关联行，Knot 分组/接口数据不动。
- 下游已接线：repo 列表 `api_count` 走关联表 join；图谱 PROVIDES/REFERENCES 边用 `groupID → repo` 映射；B3 探索用 `ListAPIsByGroupIDs`。

### 5.2 前端现状（实现度：0，缺失）

- **建组无 repo 选择**：`APIs.vue` L314-323 `createGroup()` 仅 `promptDialog` 输入名字后 `POST /knot/groups`，没有任何 repo 挂靠步骤；改名（L324-331）同样只有名字。
- **挂靠关系无展示**：分组侧栏（L17-32）与接口表均不显示 repo 信息；`ApiGroup` 接口（L214）只有 `{id, name, apis}`。`Repos.vue` 表格只有"接口"计数列（`api_count`），看不到"哪个分组挂在这个 repo"。
- **不能换绑**：全 `web/src` 无一处调用 `repos/:id/groups`（grep 证实）；换绑只能直调 API。
- **无感知风险**：ADR 0003 明确"Knot 侧新建分组不会自动关联任何 repo"。现状用户新建分组后，该分组是孤儿——不产生图谱边、不进 B3 探索、不计入 repo 的接口数，前端无任何提示。
- 佐证：ADR 0003 末行原文——"后续：前端 repo 详情页接 `GET/PUT /api/repos/:id/groups`（前端任务）"。
- 区分说明：B2 的"需求条目 ↔ repo 挂靠"（`FeatureDetail.vue` L185-204）是另一条关联，已实现且可用；本专项指的是"API 分组 ↔ repo"。

### 5.3 建议方案

归属（回应"repo/微服务管理放设置页哪里"）：设 **设置页 → "服务与代码库"分区**（§3 之②）。repo 注册表 + 每行展开"关联的 API 分组"管理，即挂靠管理的主入口；这与"注册微服务时顺带挂分组"的心智一致。

交互建议（含双入口）：

1. 主入口（设置页）：repo 行展开或详情弹窗内，以复选/穿梭框列出全部 Knot 分组，读取 `GET /repos/:id/groups` 回显，保存时一次 `PUT` 全量提交（与后端替换语义天然匹配）。保存前提示影响面："将重建图谱边、影响 B3 探索接口范围与接口计数"。
2. 轻入口（主页 APIs 页，可选）：新建/重命名分组弹窗增加"挂靠 repo"多选；分组侧栏项显示 repo 徽标。注意：这需要后端在 `GET /knot/groups/with-apis` 响应中补充每组的 repo 信息（后端小改），否则前端需逐 repo 拉取关联反查。
3. 展示：`Repos.vue` 增加"API 分组"列（分组名 chips）；孤儿分组（未挂任何 repo）在 APIs 页给警示标记，避免静默断链。

验收标准（Gherkin）：

```gherkin
场景：新建分组时挂靠 repo
  Given 设置页已存在至少一个代码库
  When 管理员在设置页选择代码库 R 并勾选分组 G 保存
  Then GET /repos/R/groups 返回包含 G
  And 图谱中 R 与 G 下接口产生 PROVIDES 边
  And Repos 列表 R 的接口计数包含 G 下接口数

场景：换绑
  Given 分组 G 当前挂靠 repo R1
  When 管理员将 G 的挂靠改为 R2 并保存
  Then 关联全量替换为 R2（R1 关联消失）
  And 页面提示图谱重建与 B3 探索范围变化
```

---

## 6. 待决问题

1. 挂靠数据在 APIs 页的展示依赖后端聚合端点补字段（`/knot/groups/with-apis` 加 repo 信息），需与后端排期对齐。
2. 项目（Projects）与审计日志是否迁设置页：取决于是否有人把项目当日常过滤入口、审计是否有非 admin 合规角色消费——建议观察使用数据后定。
3. A6 模板版本化需后端先补接口（PUT / 版本列表 / 执行指定版本），前端排期应随后端。
4. PRD 中"Knot 地址"类配置与内嵌架构不符，建议 PRD 修订时删除或改为"预留外置 Knot 接入"。

---

## 7. 2026-11-11 执行层落地记录（SPEC-AE MVP）

对应 spec：`docs/specs/2026-11-11-agent-execution-layer-spec.md`（ADR 0004/0005）。E-1~E-6 全部完成：

| 编号 | 完成项（实现位置） |
| --- | --- |
| E-1 隔离分支下发 | worktree 隔离（`internal/agent/worktree.go`）+ 建立流水线校验链（`internal/server/agent.go` handleCreatePipeline：spec 冻结/feature 状态/repo 挂靠/执行器可用）+ `/pipelines/new` 向导（终提冻结 plan 闸门） |
| E-2 实时进度 | 事件表 + `GET /api/pipelines/:id/logs` 增量拉取；详情页阶段条/日志流轮询（`web/src/views/PipelineDetail.vue`），刷新后 seq 续传不丢 |
| E-3 自动测试回传 | 沙箱测试执行与结果解析（`internal/agent/testrun.go`），测试报告页签 + 一键回填 feature 产物（`test_report` 键） |
| E-4 人工审核 gate | `POST /api/pipelines/:id/review`：approve → success + feature 进 in_test；reject 必填意见 → rejected 终态（重跑=新建流水线，历史保留）；详情页审核页签展示 diff + 报告 |
| E-5 插件中心 | registry 登记/refresh 浏览/安装确认流（`/settings/plugins`）；快照冻结进流水线（`buildPluginSnapshot`），运行期物化校验（`internal/agent/plugins.go`） |
| E-6 写动作审计 | 全量 append-only：`agent_pipeline_events`（系统侧）+ 动作级审计（`internal/agent/runner.go` 记录 shell 命令/文件改动/插件装配）；API 侧 pipeline.create/review/retry 等均入审计 |

已知边界（与 spec §8 排期一致）：

- P0 不含 approval_wait（B5.5 中途人工介入节点）、PR 创建（以 branch + diff 展示代替）、多 repo 下发（UI/数据模型按 1:N 预留，选择器单选）。
- retry 已支持 failed 流水线（T13 裁决后守卫为 paused|failed，failed 重试清 CLI 会话全新执行）。
- 插件 rev 在安装时解析：空或 `HEAD` 克隆 registry 解析真实 HEAD hash 落库（T14 修复），pin 可复现。
- 临时 HOME 缓期（spec §5.1 后半）：`SettingSources` 已收紧到 project，但「每任务独立临时 HOME」未实现，runner 宿主 `~/.claude` 仍可能泄入执行环境。
- Sandbox 网络白名单缓期（spec §5.3 前半）：Sandbox 未开启（网络按 repo 需要配白名单未落地），当前仅有 `MaxBudgetUSD` + `MaxTurns` 双上限与 `CanUseTool` Bash/git push 策略兜底。
- transcript 回传范围为 assistant 文本/工具名而非全量（spec §5.7）：SessionStore 全量回 Sentia 入库未接，事件流只含映射后的消息摘要，审计回放粒度受限。
- marketplace 子目录 `source` 字段未支持：一仓多插件布局（manifest 的 `source` 指向子目录）安装成功但运行期物化失败（插件根按 registry 根解析），P1 第一周修。
- Skills 传 `"all"` 而非白名单（spec §4.4）：插件级 skills 白名单未按 manifest 收敛，等 P1 插件审批流一并做。

---

## 附：证据文件索引

| 主题 | 文件 |
| --- | --- |
| 路由与导航 | `web/src/router.ts`、`web/src/views/Layout.vue`（L50-67 菜单） |
| API 管理 | `web/src/views/APIs.vue`（分组 L313-339、搜索 L255-294、导入导出 L469-520） |
| 代码库 | `web/src/views/Repos.vue` |
| Workflow | `web/src/views/Features.vue`、`web/src/views/FeatureDetail.vue` |
| 设置 | `web/src/views/Settings.vue` |
| 后端路由 | `internal/server/server.go`（L155-322 注册、L798-840 挂靠 handler） |
| 挂靠关联 | `internal/store/repo_groups.go`、`docs/adr/0003-repo-group-association-owned-by-sentia.md` |
| Workflow 引擎 | `internal/workflow/engine.go`（L80 B1-B8） |
| Knot 装配 | `internal/knotapi/knotapi.go`（挂载 `/api/knot`） |
