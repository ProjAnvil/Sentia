# Sentia 产品需求文档（PRD）

| 字段 | 值 |
| --- | --- |
| 产品名 | Sentia（拉丁语 sentire，感知） |
| 版本 | 0.7 |
| 日期 | 2026-11-11 |
| Owner | projanvil |
| 状态 | 待评审 |

修订记录：

| 版本 | 日期 | 内容 |
| --- | --- | --- |
| 0.1 | 2026-11-09 | 初稿。三维度功能 + 生态复用草案 |
| 0.2 | 2026-11-09 | 架构定稿：单二进制内嵌 Web + SQLite/向量插件；弃用 WoCA，改用 langchain-golang 搭建；SCV 负责代码库感知/Vectra/KB；新增机器环境探测 |
| 0.3 | 2026-11-09 | A3 复刻 Knot 并评估 library 引入；A4 支持 DB DDL 自动感知（sqlite/mysql/pg）；缓存改为手动 Redis key 设计 |
| 0.4 | 2026-11-09 | 新增 D 节 Chatbot：全物料 RAG + 按组定制回答；参考 Porto chatbot 设计范式 |
| 0.5 | 2026-11-09 | Knot 方案改定：不修改 Knot 代码，只借鉴功能与代码实现 |
| 0.6 | 2026-11-09 | 感知引擎 Go 原生（SCV 不再作为依赖）；补用户画像与 JTBD；补全用户故事与验收标准；增设架构组（AI 串联、人类只审核）；全模块 MoSCoW 优先级 |
| 0.7 | 2026-11-11 | 新增 B5.5 agent 执行层节点（SPEC-AE）：下发隔离分支由 agent 编码并快测，产出 PR diff + 测试报告，架构/开发确认；feature 状态机增 `implementing`；非目标澄清"不自建 CI runner"（agent 执行层的单次验证性执行除外，持续集成仍对接外部 CI）与"不做代码托管"（agent 写操作仅限 `sentia/feature-*` 授权分支）；非功能新增执行器可插拔与 runner 侧 Claude Code CLI 例外；非目标补"不做缺陷跟踪模块"（质量闭环由「用例 fail → B7 验收矩阵 → 驳回 B6/B4」承接）；§3 测试组 chatbot 视角"历史缺陷"改为"失败用例与验收记录"；gate 机制收录待办通知（P1：Dashboard 站内"待我确认的 gate"聚合，外发 IM webhook 多目标二期） |

## 0. 一句话定义

Sentia 是一个内嵌 Web 的 Go 单二进制程序。在服务端直接启动。AI 感知公司整套研发物料和运行环境，把 PRD → spec → plan → 测试 → 验收 → 发布串成一条 workflow，关键节点由人确认。全员可用内置 RAG chatbot，回答方向按所属组定制。

## 1. 背景与机会

SDD 赛道已经爆发，但选手都有缺口：

- GitHub Spec Kit（约 140k stars）、OpenSpec（约 72k）、BMAD-METHOD（约 54k）都是 CLI 方法论。产物是 markdown 文件，流程止步于"写出代码"。测试、验收、发布无人覆盖。
- Kiro（AWS）、Tessl 是闭源商业产品。Kiro 是 IDE 形态，Tessl 是 spec-as-source 平台。
- 开源世界缺一个"平台层"：轻量单二进制，单页 Web 应用，从 PRD 到发布全链路闭环，人工节点内置。

Sentia 占这个空位。目标用户是 10–200 人、已微服务化的研发团队。

### 目标用户画像

- **画像 A（决策人）——技术负责人 / 工程效能负责人**。现状：Jira/飞书 + GitLab + Confluence 拼起来的流程，PRD 到上线靠人肉串联。痛点：进度不可见、文档与代码脱节、新人上手慢、交付周期无法度量。决策动因：能否在不替换现有工具的前提下，用一个自托管轻量平台把全流程串起来。
- **画像 B（重度用户）——开发组长 / 架构师**。现状：PRD 到手先自己拆影响面，spec 手写，接口文档散落各处。痛点：影响面靠脑补、跨服务改动易漏、审核标准不一。
- **画像 C（终端用户）——产品 / 测试 / 运维**。核心诉求是不追着开发问状态：我要的信息在平台里直接查得到。

### JTBD

- 作为产品经理，我上传 PRD 后想知道需求被拆成了什么、开发到什么程度，以便周报不用挨个问人。
- 作为开发组长，我想从 PRD 直接得到涉及的服务和 spec 草案，以便不用手动梳理影响面。
- 作为测试，我想从 spec 直接得到用例草案，以便用例设计不遗漏边界。
- 作为运维，我想在发布前拿到完整的变更与回滚说明，以便发布不翻车。
- 作为技术负责人（画像 A），我想看到 feature 全生命周期状态机与发布记录，以便度量交付周期（北极星指标的基线来源）。

## 2. 目标与非目标

**目标**

- G1 公司全部研发物料接入平台，互相连接成图。
- G2 一条 PRD 到发布的完整 workflow，人工确认节点内置。
- G3 组织、人员、权限、项目组内置管理，不依赖外部系统。
- G4 服务端单二进制部署：内嵌 Web、SQLite + 向量插件、可探测宿主机工具链。
- G5 全员 RAG chatbot：所有物料可问答，回答方向按用户所属组定制。

**非目标**

- 不做代码托管（agent 写操作仅限 `sentia/feature-*` 授权分支）。对接 GitHub / GitLab / Gitea。
- 不自建 CI runner（agent 执行层的单次验证性执行除外，持续集成仍对接外部 CI）。对接已有 CI，发 webhook、收回调。
- 不引入独立向量数据库（Qdrant / Milvus / pgvector 集群）。向量检索走 SQLite 插件。
- 不依赖 SCV 等 Python 组件。感知能力 Go 原生实现（v0.6 决策）。
- 第一版不做多租户。单组织部署。
- 不做 Jira 替代品。周期管理是最小可用集。
- 不做缺陷跟踪模块（v0.7）。质量闭环由「用例 fail → B7 验收矩阵 → 驳回 B6/B4」承接，不建 bug 实体。
- chatbot 第一期只读。不能改物料、不能触发 workflow 动作。写操作留二期。

**成功指标**

- 北极星：feature 从 PRD 到发布的平均周期，对比接入前缩短 40% 以上。基线取平台自身数据：接入后第 N 个 feature 的平均周期 vs 前 N 个（A9/A10 记录，无需外部采集）。
- 过程指标：gate 一次通过率、平台内活跃物料数、workflow 月均完成数、chatbot 周活跃用户与引用点击率。

## 3. 角色

五个内置组 + 系统管理员。组对应确认责任人与 chatbot 回答视角：

| 组 | 职责 | 关键动作 | chatbot 回答视角 |
| --- | --- | --- | --- |
| 产品 | 需求入口 | 上传 PRD、确认需求条目、验收 | 需求覆盖、验收标准、feature 进度 |
| 开发 | spec 与实现 | 挂靠微服务、确认 spec / plan | spec、接口定义、DB schema、DDL diff、影响面 |
| 测试 | 质量 | 确认测试用例、执行验收 | 用例覆盖、边界条件、失败用例与验收记录 |
| 运维 | 发布 | 确认发布文档、执行上线 | 发布单、变更记录、回滚、机器环境（A11） |
| 架构 | 变更架构审核（人工审核角色） | 审核 spec / plan 的架构合理性、跨服务影响 | 跨服务影响、依赖关系、技术债、变更串联审计 |

架构组定位（v0.6 明确）：AI 承担从需求到发布的全生命周期变更串联，即实际执行架构师角色。架构组人类成员只做人工审核：看 spec/plan 的架构合理性，通过或驳回。人类不替代 AI 做变更串联。

另设系统管理员，管平台配置和权限。

## 4. 功能需求

### A. 物料管理与连接（知识层）

十一种物料，统一抽象为 Entity。物料之间的关系是一等公民，存图。

| 编号 | 模块 | 干什么 | 连接对象 | 优先级 |
| --- | --- | --- | --- | --- |
| A1 | 项目管理 | 项目建档，归属组与周期 | 全部物料 | Must |
| A2 | 代码库管理 | 接入 git repo，记录分支策略 | A1、A3、A4 | Must |
| A3 | API 接口管理 | HTTP / RPC 接口的全生命周期管理。借鉴 Knot | A2、A5、B3 | Must |
| A4 | 数据库/缓存设计管理 | DB 自动感知 DDL；Redis key 设计（手动） | A2、B3 | Must（快照 Must，diff Should） |
| A5 | 测试用例管理 | 用例 CRUD、与需求条目关联 | B6、B7 | Must |
| A6 | 生成模板管理 | prompt 模板版本化、灰度 | B 全链、D | Should（内置默认模板 Must） |
| A7 | 用户权限管理 | RBAC，角色 × 动作矩阵 | C2、D4 | Must |
| A8 | 周期管理 | sprint / 迭代，挂 feature | A1、A9 | Could |
| A9 | 功能生命周期管理 | feature 状态机（见下） | 全链 | Must |
| A10 | 发布记录管理 | release 归档，可回放 diff | B8、A5 | Must |
| A11 | 机器环境感知 | 探测宿主机工具链（见下） | B3、B6、D | Must |

**A3 API 接口管理**（借鉴 Knot）：

- 接口类型：HTTP 与 RPC 两类。与 Knot 数据模型一致（`type` 字段）。
- 功能集借鉴 Knot：分组层级组织、模糊搜索、markdown 文档、请求/响应参数 schema（支持嵌套参数）、示例。
- OpenAPI / Swagger 导入导出：Knot roadmap 未实现，Sentia 直接做。
- 实现方式：不修改 Knot 仓库。借鉴其功能与代码，在 Sentia 代码库内重写实现。界面在 Vue 里复刻 Knot 交互，不走 Knot 的 Svelte 前端。

**A4 数据库/缓存设计管理**：

- DB 注册：创建或接入微服务时填数据库。支持 SQLite（文件路径）、MySQL、PostgreSQL（DSN）。
- DDL 自动感知：对已注册的 DB 做只读 introspection——MySQL/PG 走 information_schema，SQLite 读 sqlite_master。产出 schema 快照。
- DDL diff：定时或手动刷新，与上一快照比对，生成 diff 并版本化。差异进 feature 上下文，影响 spec 与测试生成。M1 先做快照，diff 可后置。
- 缓存设计：用户手动填入 Redis key 设计。字段：key 模式、TTL、value 结构、序列化格式、使用场景。不做自动探测。
- 连接凭证加密存储，探测全程只读。

**A11 机器环境感知**：

- 探测项（只读，可关）：uv 安装与 venv 目录、python3 解释器路径与版本（含 conda / venv）、`JAVA_HOME` 与 JDK 版本。
- 探测注册表可扩展。后续可加 node、go、maven。
- 探测结果存为环境物料，进 feature 上下文：workflow 的探索、测试执行知道机器上有哪些运行时可用。
- 触发时机：服务启动时、每日定时、手动刷新。

feature 状态机：`draft → specified → planned → implementing → in_test → accepted → released → archived`。状态只能由 workflow 节点或人工 gate 推进。

核心链路图（文字版）：

```
feature ↔ repo ↔ API ↔ DB/缓存 schema ↔ test case ↔ release
   ↑                                                    |
 PRD 文档 —————————— 周期 ———————————————— 发布记录 ——————
                    ↑
             机器环境（A11）
```

**A 层用户故事与验收标准**：

- **A1/A9**：作为技术负责人，我希望 feature 有唯一状态机，以便进度不靠口头同步。验收：状态只能沿状态机前进；非法跳转被拒绝并记审计；状态变更时间与操作人可查。
- **A2**：作为开发组长，我希望注册 git repo 后被自动感知结构，以便不写项目说明书。验收：注册后 10 分钟内产出文件索引与结构图；HEAD 变化后自动增量更新。
- **A3**：作为开发，我希望按 HTTP/RPC 管理接口并导入 OpenAPI，以便接口定义不散落。验收：OpenAPI 3.x 导入生成接口与嵌套参数；导出回 OpenAPI 无损往返。
- **A4**：作为开发，我希望平台自动发现 DB schema 变化，以便 spec 不基于过期表结构。验收：注册三类连接后生成首份快照；加列/加表被 diff 检出并版本化；Redis key 设计可录入、检索、挂到 feature。
- **A5**：作为测试，我希望用例与需求条目关联，以便验收能核对覆盖。验收：用例可挂需求条目；验收报告列出每条需求的覆盖用例数。
- **A6**：作为管理员，我希望生成模板可版本化，以便 B 链产出风格可控。验收：模板修改产生新版本；workflow 执行可指定模板版本；内置默认模板开箱可用。
- **A7**：作为系统管理员，我希望按角色 × 动作授权，以便物料不越权。验收：无权限用户的读写请求被拒绝并记审计。
- **A8**：作为产品经理，我希望 feature 挂迭代，以便按周期看进度。验收：迭代下 feature 状态可列表导出。
- **A10**：作为运维，我希望每次发布可回放，以便追溯线上变更。验收：发布单归档含关联 feature、用例结果、代码 diff；可按时间回放查看。
- **A11**：作为运维，我希望平台自动发现服务器运行时，以便测试执行选对环境。验收：探测到 uv / python3 / JAVA_HOME 并展示版本与路径；探测可整体关闭。

### B. 功能串联（Workflow 层，核心卖点）

一条主 workflow，八步，四道人工 gate。每步的产出落库为物料，可被后续步骤引用。B1–B8 全部为 Must。v0.7 增 B5.5 执行节点（半步编号，人工 gate 增至五道）。

| 步 | 名称 | 输入 | AI 动作 | 产出 | 确认人 |
| --- | --- | --- | --- | --- | --- |
| B1 | 上传产品文档 | PRD 文件 / 链接 | 解析、需求条目化、歧义标注 | 需求条目清单 | 产品 |
| B2 | 挂靠微服务 | 需求条目 | 按 repo 元数据推荐候选服务 | feature ↔ repo 关联 | 开发负责人 |
| B3 | 探索 | 关联 repo + A3 + A4 + A11 | 读代码、API 文档、DB/缓存设计，生成上下文报告 | 探索报告 | 开发 |
| B4 | 生成 spec | 探索报告 + 需求条目 | 按 A6 模板生成微服务 spec（AI 初稿） | spec 文档 | 架构（人工审核） |
| B5 | 生成 plan | spec | 拆任务、排依赖、估点 | 实施 plan | 开发 |
| B5.5 | Agent 执行 | spec + plan | 下发隔离分支、agent 编码、快速测试 | PR diff + 测试报告 | 架构/开发 |
| B6 | 生成测试用例 | spec + plan | 生成测试 spec 与用例（执行参考 A11 运行时） | 用例集（入 A5） | 测试 |
| B7 | 验收 | 用例结果 + 需求条目 | 逐条核验覆盖率，标注未覆盖项 | 验收报告 | 产品 |
| B8 | 发布文档填写 | 验收报告 + diff 摘要 | 生成 release note，填充发布单 | 发布单（入 A10） | 运维 |

B3 的感知底座是 Sentia 原生感知引擎：深度分析代码库产出结构图与分析文档，向量索引（Vectra）与 knowledge base 一并生成，写入 Sentia 的 SQLite（详见第 6 节）。A4 的 DDL diff 也是 B3 的输入。

gate 机制（每道节点统一定义）：

- 字段：确认角色、通过条件、驳回目标步、快照版本。
- 驳回不是失败。打回后从目标步重跑，历史快照保留。
- workflow 可暂停、可重跑单步、可从任一 gate 分叉出新分支（并行方案对比）。
- gate 确认动作全量写审计日志。
- gate 待办通知（P1，v0.7）：Dashboard 站内「待我确认的 gate」聚合（后端 `GET /gates/pending` 已实现，前端待接）；外发 IM webhook 多目标通知为二期。

**B 层用户故事与验收标准**（Gherkin）：

- **B1**：作为产品经理，我希望上传 PRD 得到需求条目。Given 已上传 PRD 文档；When 执行 B1；Then 产出需求条目清单，每条含标题、描述、歧义标注；产品可编辑合并条目；LLM 不可用时节点进入失败暂停，可重试。
- **B2**：作为开发组长，我希望系统推荐需求涉及的微服务。Given 已上传 PRD 且完成 B1；When 执行 B2；Then 每个需求条目给出候选服务推荐（≥1 个，附推荐理由）；开发负责人可修改或拒绝；每次确认写审计日志。
- **B3**：作为开发，我希望自动拿到相关代码与文档上下文。Given feature 已挂靠 repo；When 执行 B3；Then 产出探索报告：涉及模块、接口、表结构、缓存 key 引用，每条结论附源码或文档引用链接。
- **B4**：作为架构组成员，我希望 spec 由 AI 初稿、我只审架构合理性。Given 探索报告已确认；When 执行 B4；Then 按当前模板版本生成 spec 草案；架构可附意见驳回，驳回后从 B4 重跑；通过后 spec 冻结版本。
- **B5**：作为开发，我希望 spec 自动拆成可执行 plan。Given spec 已冻结；When 执行 B5；Then plan 含任务分解、依赖关系、估点；开发可编辑任务与依赖；LLM 不可用时节点失败暂停可重试。
- **B6**：作为测试，我希望从 spec/plan 得到用例草案。Given spec 与 plan 已确认；When 执行 B6；Then 用例含前置条件、步骤、预期结果，并挂到需求条目；执行环境标注 A11 探测到的可用运行时；测试确认后入 A5。
- **B7**：作为产品经理，我希望逐条核验需求覆盖。Given 用例已执行并回填结果；When 执行 B7；Then 产出需求条目 × 用例结果矩阵，未覆盖项高亮；产品可对未覆盖项驳回至 B6。
- **B8**：作为运维，我希望发布单自动成型。Given 验收报告已确认；When 执行 B8；Then 发布单含 release note、关联 feature、回滚说明；运维确认后归档 A10 并触发 CI webhook（M4）。
- **gate 机制**：作为任何确认人，我希望驳回有据可查。验收：驳回必须填意见；重跑后快照可对比；分叉分支互不影响。

### C. 内部管理（组织层）

| 编号 | 模块 | 需求 | 优先级 |
| --- | --- | --- | --- |
| C1 | 人员管理 | 增删改查，邮箱邀请，对接 OIDC（预留） | Must |
| C2 | 权限登记 | 角色 × 动作矩阵，按 A7 执行 | Must |
| C3 | 所属项目 | 人员 ↔ 项目多对多，设项目内角色 | Must |
| C4 | 所属组 | 产品 / 开发 / 测试 / 运维 / 架构 五组，一人可属多组 | Must |

**C 层用户故事与验收标准**：

- 作为系统管理员，我希望登记人员、组、项目权限，以便 gate 路由和物料权限可解析。验收：五组可配置；一人可属多组（chatbot 视角按当前激活组切换）；角色 × 动作矩阵对物料读写即时生效。

### D. Chatbot（全员 RAG 助手）

参考 Porto chatbot 设计范式（见第 6 节）。

| 编号 | 模块 | 需求 | 优先级 |
| --- | --- | --- | --- |
| D1 | 全物料 RAG | 所有物料统一入 sqlite-vec 索引。感知引擎的 Vectra/KB 与 chatbot 共用同一索引层。workflow B3 的检索与 chatbot 问答同源 | Must |
| D2 | 按组定制回答 | 回答视角按用户当前组切换（见第 3 节表格）。双层定制：检索侧重加权 + system prompt 角色定义。一人多组时界面可切组 | Should |
| D3 | 引用溯源 | 每条回答附物料引用，可点击跳到对应 spec / API / DDL diff / 用例 / 发布单 | Must |
| D4 | 权限内检索 | 检索受 A7 RBAC 约束。用户只能搜到权限内物料，引用不越权 | Must |
| D5 | 会话记忆 | 三层存储（消息原文 / 向量 / 摘要缓存）+ 超阈值 compaction。缓存键用 last_message_id，复用摘要不重复调 LLM | Should |
| D6 | 优雅降级 | 每个 LLM 调用有降级路径（Porto 范式）。LLM 不可用时返回检索片段列表；intent 判断走规则。模型是质量放大器，不是功能开关 | Must |

chatbot 回答不做自动精修循环。evaluator-optimizer 循环保留给 B4 spec 生成使用；chatbot 只做单轮 RAG 问答加引用。

**D 层用户故事与验收标准**：

- **D1/D3/D4/D6**：作为任何组员，我希望用自然语言问物料并得到带来源的回答。验收：回答附 ≥1 条物料引用，可点击跳转；越权物料不出现在回答与引用中；LLM 不可用时返回检索片段列表。
- **D2**：作为测试，我希望和产品看到不同的回答重点。验收：同一问题（如"登录功能进展"），测试视角含用例覆盖与边界条件，产品视角含验收状态与需求覆盖。
- **D5**：作为用户，我希望长会话不丢上下文。验收：超阈值后旧消息压缩为摘要参与作答；摘要缓存按 last_message_id 复用，同一历史不重复消耗 token。

## 5. 非功能需求

- 交付形态：单个 Go 二进制。内嵌 Vue SPA 静态资源，一条命令启动（`sentia serve`）。
- 存储：SQLite + 向量插件（sqlite-vec）。不做独立向量库。暂不规划 PostgreSQL。
- 感知引擎：Sentia 原生 Go 实现，零外部进程依赖（v0.6 决策）。
- agent runner：runner 侧需安装 Claude Code CLI（执行器实现细节，例外于零外部进程依赖；v0.7）。
- API 模块：A3 在 Sentia 代码库内借鉴重写（见第 6 节），不依赖 Knot 模块。
- chatbot：SSE 流式输出。prep 阶段（意图/检索/记忆/拼 prompt）非流式，答案生成流式。
- 冷启动 < 3 秒（空库）。gate 状态切换 < 300ms。
- 探索一个中型 repo（< 500 文件）< 10 分钟。
- 审计：全量操作日志，append-only。
- LLM：provider 可插拔，OpenAI 兼容端点 / Claude / 本地模型均可。
- agent 执行器：可插拔，Claude 执行器为默认项而非唯一项（对齐 LLM provider 可插拔先例；v0.7）。
- 安全：repo token、DB DSN 落库前加密；LLM 出站请求脱敏规则可配；A4 探测账号只读。
- context 预算：chatbot 拼 prompt 有总字符预算，超限从检索片段侧截断（Porto `_trim_to_budget` 范式）。

## 6. 技术架构与生态复用

```
┌─────────────── 单个 Go 二进制 ───────────────┐
│  Vue 3 SPA（内嵌静态资源，单页应用）            │
│  ├─ A3 API 管理界面（复刻 Knot 交互）          │
│  └─ Chatbot 面板（SSE 流式 + 引用跳转）        │
├──────────────────────────────────────────────┤
│  Go 服务层：物料 / workflow / 组织 / 审计       │
│  ├─ A3：接口管理（借鉴 Knot 功能与代码实现）    │
│  ├─ A4：DDL 感知器（mysql/pg information_schema│
│  │        sqlite_master 只读 introspection）    │
│  ├─ D：Chatbot（intent → 检索 → 拼prompt → 流式）│
│  └─ 感知引擎（Go 原生）：代码库感知→Vectra→KB   │
├──────────────────────────────────────────────┤
│  langchain-golang（LangGraph 编排 + agent 运行时）│
├──────────────────────┬───────────────────────┤
│  感知引擎             │  环境探测（probe）      │
│  代码库感知→Vectra→KB │  uv / python3 / JAVA_HOME│
├──────────────────────┴───────────────────────┤
│  SQLite + sqlite-vec（物料图谱 + RAG 索引共用） │
└───────────────────────────────────────────────┘
```

关键决策：

- 不用 WoCA。WoCA 是 coding agent harness，与 Sentia 的平台定位不同级。workflow 的 agent 运行时用 langchain-golang 直接搭建。
- 人工 gate 不依赖 harness 的 mid-turn 接管。gate 是 Sentia 自己的工作流原语：节点暂停 → 通知确认人 → 恢复/驳回。
- LadyM 不进 v1 架构。代码感知与向量检索由感知引擎 + sqlite-vec 接管。通用记忆能力后续按需再评估。
- 感知引擎 Go 原生（v0.6 定稿）：SCV 目前是 python/java 技术栈，引入即破坏 Sentia 的 Go 单二进制与零依赖主张。v1 由 Sentia 原生 Go 实现感知（代码库结构分析、向量索引 Vectra、knowledge base 生成）。SCV 的分析文档四件套（README/SUMMARY/ARCHITECTURE/FILE_INDEX）作为 KB 输出格式参考。二期再评估 SCV 产物对接。
- Knot 复用方式：不修改 Knot 仓库一行代码，不做 module 依赖。借鉴其功能集与代码实现，在 Sentia 代码库内重写 A3。Knot 继续作为独立产品演进，两边不强制同步；Sentia 侧的重写经验可回流 Knot，但不构成义务。
- Chatbot 采用 Porto 设计范式：固定骨架 + agentic 节点；LLM 客户端抽象四种调用（complete / with_tools / structured / stream）；intent router（LLM 判断 + 规则降级）；evaluator-optimizer 循环只用于 B4 spec 生成；memory 三层存储 + compaction；context 预算保护；全链路优雅降级。

生态映射（尽量复用，不重造）：

| Sentia 模块 | projanvil 资产 | 复用方式 |
| --- | --- | --- |
| LLM 编排 + agent 运行时 | langchain-golang | 直接作为构建底座。LangGraph 忠实移植，workflow 图即 LangGraph 图 |
| 代码库感知（B3、D1） | 原生实现（格式参考 SCV） | v1 不用 SCV 代码。KB 文档四件套格式参考 SCV 产物 |
| API 接口管理（A3） | Knot | 借鉴功能与代码，在 Sentia 内重写实现。不修改 Knot、不依赖其模块。补 OpenAPI 导入导出 |
| PRD → spec 概念 + chatbot 范式 | Porto | 吸收 PRD→工程规格流水线设计；chatbot 架构范式（agent 分层、evaluator-optimizer、compaction、优雅降级）整体参考其 backend-agent-guide |
| 生成模板（A6） | MindForge + Belt | agents/skills 合集做模板库，Belt 做模板脚手架 |
| Demo 环境 | Jiade | 预置银行微缩系统（7 微服务）。开箱演示"Sentia 感知一家公司" |
| NL 查询（二期） | Bossy | 语义层 + SQL 守卫，做研发物料的自然语言查询 |
| 环境探测（A11） | 无现成资产 | 新写。Go 实现只读 probe |

技术选型：Go、Vue 3 + Vite + Pinia + Element Plus、SQLite + sqlite-vec、OpenAPI 优先（A3 规范即 API 规范）。

## 7. 里程碑（估）

| 里程碑 | 内容 | 周期 | 验证方式 |
| --- | --- | --- | --- |
| M0 骨架 | Go 二进制内嵌 Web 起服务；SQLite + sqlite-vec 落库；A 层 Must 物料 + C 层组织管理 | 4 周 | 手工录入一套物料并互相关联 |
| M1 感知 | 原生感知引擎（Vectra + KB）；环境探测 A11；A4 DDL 感知器（先快照） | 4 周 | 探测宿主机工具链；对一个 repo 生成 Vectra + KB；对测试库生成 schema 快照 |
| M2 主流程 | B1–B5 + gate 机制；A3 借鉴重写落地；chatbot v1（D1/D3/D4/D6） | 6 周 | 用 Jiade 银行系统跑通 PRD → plan；对着物料问"登录接口的 spec"并跳到正确引用 |
| M3 测试验收 | B6–B7 + A5 联动；chatbot 按组定制（D2）+ 会话记忆（D5）；A4 DDL diff | 4 周 | 测试组与产品组问同一问题，得到不同视角回答且均有权限内引用 |
| M4 发布闭环 | B8 + A10，对接 CI webhook | 3 周 | 端到端完成一次发布并归档 |

## 8. 开放问题

1. 向量插件细节：sqlite-vec 之外是否评估 brutus / vectorlite；embedding 模型与维度默认值。
2. 多 feature 并行改同一服务时，spec 冲突的合并策略。
3. 默认 LLM：商用 API 还是本地模型？影响 A6 模板写法与 D6 降级质量基线。
