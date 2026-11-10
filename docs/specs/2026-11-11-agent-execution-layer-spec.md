# SPEC-AE:Agent 执行层与插件中心 需求规格说明书

| 字段 | 值 |
| --- | --- |
| 编号 | SPEC-AE(Agent Execution) |
| 版本 | 0.1(草案,待评审) |
| 日期 | 2026-11-11 |
| Owner | projanvil |
| 上游文档 | `docs-PRD.md` v0.6、ADR 0001–0003 |
| 调查依据 | `docs/investigation/2026-11-10-agent-execution-layer-product-investigation.md`(下称【PM 报告】)、`docs/investigation/2026-11-10-agent-execution-layer-architecture.md`(下称【架构报告】)、`docs/investigation/2026-11-10-agent-pipeline-and-plugin-center-design.md`(下称【UI 报告】) |
| 关联修订 | 本 spec 通过后驱动 PRD 0.7 修订(见 §9.2)与 ADR 0004/0005(见 §7) |

修订记录:

| 版本 | 日期 | 内容 |
| --- | --- | --- |
| 0.1 | 2026-11-11 | 初稿。综合三份调查报告成文;裁决两处报告分歧(见 §4.5、§4.6) |

---

## 1. 一句话定义

在 B5(plan)与 B6(测试用例)之间插入 **B5.5 Agent 执行节点**:把冻结的 spec 下发到目标 repo 的隔离分支,由可插拔执行器(claude-agent-sdk-go 先行)驱动 agent 编码并运行快速测试,产出以 PR/diff + 测试报告形式经人工 gate 审核后回填 feature;agent 运行环境的插件(skills/hooks/MCP/子 agent)由 Sentia 配置台集中管理,agent 自装默认禁止、后续以"提议—审批"受控开放。

## 2. 背景与目标

- PRD §1 指出的赛道缺口("流程止步于写出代码")同样存在于 Sentia 自身:B5 产出 plan 后直接跳 B6,中间的实现环节是空白。B5.5 补上这段,并完全复用既有 gate 原语(暂停、驳回、分叉、快照、审计)。
- 硬性需求:执行层必须能加载 Codex / Claude Code 风格插件(MindForge 已实证三端共用同一 marketplace 格式)。该需求直接决定执行器选型(§7.1)。
- 目标:
  - G-AE1 spec 冻结后一键下发到隔离分支,主分支零变更。
  - G-AE2 agent 执行全过程步骤级可见(事件流 + 全量审计)。
  - G-AE3 插件装配确定可复现(每次 run 记录插件清单快照,版本 pin)。
  - G-AE4 执行器可插拔,供应商锁定以架构承诺对冲(对齐 PRD "LLM provider 可插拔"先例)。

## 3. 范围

| 维度 | P0(MVP 包含) | 明确排除(推迟) |
| --- | --- | --- |
| 触发 | 单 feature、单 repo、spec 已冻结,人工触发 | 多 repo 编排、自动触发、周期批处理 |
| 下发 | 隔离分支 `sentia/feature-{id}-{ts}` + spec/plan 快照写入 | 直接写主分支、issue/PR 评论形态 |
| 编码 | 一次完整执行(spec→编码→测试→报告),支持人工暂停/终止 | 自动修复循环(E-8)、plan 任务级编排(E-9)、并行方案对比(E-7) |
| 测试 | 执行 feature 关联用例一次,结果回填 B6 | 自建 CI、定时回归、容器化隔离环境 |
| 审核 | 产出 diff + 测试报告,人工 gate 通过/驳回 | 自动合并、自动发布(发布仍走 B8) |
| 插件 | 配置台集中管理:marketplace 源白名单 + 插件清单(版本 pin) | agent 自装、社区市场、插件灰度 |
| 执行器 | 单执行器(Claude 执行器)+ 执行器抽象接口同步落地 | 多执行器路由、按项目选执行器 |
| 可观测 | 步骤级进度流 + 全量审计 | token/成本看板(E-11)、回放录屏级粒度 |
| 安全 | repo token 沿用加密存储;仅授权分支可写;命令白名单基线 | 沙箱容器、网络隔离、密钥临时下发机制 |

## 4. 功能需求

### 4.1 对象模型与状态机

流水线(pipeline)是 B5.5 的运行实例。P0 一条流水线绑定一个 repo(数据模型与 UI 按 1:N 预留,多 repo 放开为 P3,见 §4.6 裁决)。

流水线状态机(权威定义;【UI 报告】§3.3.2 同源):

```
draft(向导) → dispatching → coding → testing → reporting → success
                   │            │          │
                   │            └─ approval_wait(插件审批 Interrupt,P2 起)
                   ├─ failed(任一阶段) → 阶段级重试 → 回到该阶段 running
                   ├─ paused(用户暂停/心跳超时 90s) → resume → 回到暂停前阶段
                   └─ cancelled(用户终止,不可恢复)
```

- 阶段(stage)枚举:`dispatching / coding / testing / reporting`,加 draft 与终态。UI 阶段条展示四阶段(下发/编码/测试/回传)。
- feature 状态机新增 `implementing`:进入 `draft → specified → planned → implementing → in_test → …`。`planned → implementing` 由流水线 dispatching 成功驱动,`implementing → in_test` 由人工 gate 通过驱动;状态推进仍只能由 workflow 节点或 gate 驱动(A9 约束不变)。
- 同一 repo 同时至多一条运行中流水线(服务端锁;下发确认时前端预警)。

### 4.2 用户故事(承自【PM 报告】§1.2,验收标准以 Gherkin 摘要为准)

| 编号 | 用户故事 | 优先级 | 验收标准摘要 |
| --- | --- | --- | --- |
| E-1 | 开发组长:把已冻结 spec 一键下发到目标 repo 隔离分支,agent 在不影响主分支的环境编码 | **P0** | Given spec 已冻结且 feature 已挂 repo;When 触发执行;Then 目标 repo 出现 `sentia/feature-{id}` 分支,含 spec 快照与 plan 任务清单;主分支无任何变更 |
| E-2 | 开发:看到 agent 执行实时进度(当前步骤、已改文件、正在执行的命令) | **P0** | 执行中在流水线详情流式展示事件(≥步骤级颗粒度);刷新页面进度不丢;暂停/失败状态可见 |
| E-3 | 开发:agent 编码完成后自动运行测试并回传结果 | **P0** | 编码完成后自动执行 feature 关联用例(运行时按 A11 探测结果选择);结果回填 B6 用例(`env_runtime` 标注);测试命令与退出码进审计 |
| E-4 | 架构组:agent 产出的完整 diff 经审核通过后才可离开执行节点 | **P0** | 产出 diff + 测试报告 + 逐文件说明;驳回必须填意见并回到 E-1 重跑(历史快照保留);通过后 feature 进入 in_test |
| E-5 | 系统管理员:在配置台登记插件 marketplace 源并维护插件清单(含版本) | **P0** | agent 运行环境按清单装配(版本固定);清单变更写审计;未登记插件对 agent 不可用 |
| E-6 | 技术负责人:agent 每个写动作(文件改动、shell 命令、插件装配)进 append-only 审计 | **P0** | 审计含动作类型、目标、diff 摘要、关联 run;不可篡改 |
| E-7 | 开发:执行失败一键重试或切换方案分叉重跑 | P1 | 失败 run 保留现场;重试产生新 run;分叉互不影响且可对比 |
| E-8 | 开发:测试失败后 agent 限次自动修复再测 | P1 | 修复循环上限可配(默认 ≤3);每次循环 diff 与结果独立留档;超限转人工并高亮未解决项 |
| E-9 | 开发组长:agent 按 plan 任务分解逐任务执行并汇报 | P1 | 执行事件映射 plan 任务 ID;详情页可按任务过滤 |
| E-10 | 系统管理员:agent 可"提议安装"新插件并走审批流 | P2 | 提议生成审批任务;仅管理员批准后插件入清单;全程审计(交互见 §4.5) |
| E-11 | 技术负责人:每次执行的 token/时长/成本统计 | P2 | per-run 成本展示;支持按 feature 汇总 |
| E-12 | 开发组长:多 feature 并行执行时检出同 repo 冲突并提示 | P2 | 同 repo 并行冲突时后者等待并提示;不自动合并 |

### 4.3 AgentExecutor 接口契约(产品层稳定承诺)

执行器是产品概念,不绑定具体 SDK。接口为公共承诺,任何执行器不得绕过 Sentia 的 gate/审计/插件清单。

```
输入:  冻结 spec 快照 + repo/分支 + 插件清单(plugin_set 快照)+ 模板版本 + 预算/轮次上限
输出:  事件流(步骤级,含 plugin/test/system 通道)
        + 变更 diff(逐文件说明)
        + 快速测试结果(用例 × 结果)
        + 成本记录(token/时长/USD,字段预留,E-11 消费)
```

- v1 执行器:`claude-agent-sdk-go`(本地移植,模块 `github.com/ProjAnvil/claude-agent-sdk-golang`)。
- v2 候补:`langchain_golang` CreateReactAgent 路线(面向本地/开源模型与去 CLI 依赖场景),skills/marketplace 物化代码两执行器复用。
- Codex 引擎(`codex exec` + config.toml)为第三执行器候选:插件格式已兼容,仅当锁定风险(R2)触发时评估。

### 4.4 插件中心(配置台集中管理)

原则:**状态归 Sentia,引擎零宿主耦合**(与 ADR 0003 同哲学)。

概念模型:

- **plugin_registries(marketplace 源)**:name、git URL、凭据(加密存储)。仅管理员可增删;源即白名单,未登记源的插件不可安装。
- **plugin_sets(插件清单)**:name@rev/version(pin)、skills 白名单、hooks 启用位、MCP 配置。每次 run 持有清单快照;升级 = 改 rev → 新任务自动用新版,回滚同路径。
- 安装动作 = clone/checkout pin 的 rev 到 runner 侧 `<runner>/plugins/<name>@<rev>` + 内容物校验(plugin.json 存在、skills frontmatter 可解析)。运行时以 local plugin 注入(`Plugins{type:local,path}` + `Skills` 白名单 + `StrictMCPConfig:true` + `SettingSources:[project]`),每次执行全量可重配,两次运行零隐式状态。
- 插件格式直接兼容 Claude Code / Codex marketplace manifest(`.claude-plugin/marketplace.json` + `plugin.json`),不自创格式。

权限声明双轨制:manifest 显式声明(有则展示,标"作者声明")+ 内容物推导(hooks 事件 / MCP 工具数 / db 读写 / 网络·文件写,标"由内容物推导"),按低/中/高风险分级展示。推导规则与后端协议评审敲定(【UI 报告】§4.3)。

hooks 类插件在 P0 仅允许平台预置、经审查的;社区 hooks 后续按"审查后上架"流程处理。

UI(承【UI 报告】§4,落设置页 `/settings/plugins`,Tab 已安装 / 市场):

- 已安装:来源徽标(本地/市场/git)、版本、启停 toggle、权限展开(只读回显)、卸载(使用中阻止)、更新(走安装确认流,含版本 diff)。
- 市场:来源选择 + 目录卡片 + 安装确认 modal(展示"将获得的权限")。
- agent 提议安装并被批准的插件入列表,标"由 agent 安装"徽标,可追溯来源 run。

### 4.5 分歧裁决一:插件审批的生效时机

【PM 报告】与【架构报告】一致主张:批准后入 plugin_set,**下次运行生效**,不做当前会话热插拔(可复现性 + CLI 会话中段加载插件语义不明)。【UI 报告】§5 按"批准安装并继续(当次生效)"设计交互。

**裁决:P2 的审批流按两段式落地——批准动作 = 安装入 plugin_set + 尝试通过 session resume 重启当前 run 使其生效;若 SDK 验证 resume 路径不可行,降级为"下次运行生效",agent 当次收到'已批准,将在下次运行生效'。** 【UI 报告】§5 的卡片交互(日志流内嵌、拒绝不中断、顶栏徽标召回)两种模式通用,直接沿用。本裁决项需在 Phase 2 初做 SDK spike 验证后定稿。

### 4.6 分歧裁决二:单 repo 与多 repo

【PM 报告】P0 限单 repo;【UI 报告】向导按多 repo 设计(Step 2 多选、dispatch 逐 repo ✓/✗、部分失败可单repo重试)。

**裁决:P0 后端限单 repo;UI 向导与数据模型(pipeline 1:N task)按多 repo 结构实现,向导在 P0 限制最多选 1 个(repo 选择器单选语义),P3 连同 E-12 冲突策略一起放开。** 这样避免 P1 改 UI 结构。

### 4.7 下发流程与交互契约(承【UI 报告】§3,关键项)

- 入口双轨:FeatureDetail「下发执行」按钮(spec 未冻结 disabled + tooltip)→ `/pipelines/new?feature=ID&spec=vN` 向导;主导航「执行流水线」列表页 `/pipelines`。不做 FeatureDetail 新 tab(已有 8 tab,过载)。
- 向导四步:选 spec 版本(默认冻结版,未冻结版带 warning)→ 选 repo 与分支(B2 挂靠预选;分支脏标 error)→ 选运行器(P0 仅 Claude 执行器,结构按多执行器预留,不可用置灰显示原因)→ 下发确认 modal(破坏性二次确认:repo × 分支 × 运行器 × spec 版本汇总)。
- 详情页:左栏 `steps steps-vertical` 四阶段条(失败阶段行内重试);右栏终端式日志流(时间戳 + 通道标签 dispatch/agent/plugin/test;自动跟随,上滚 ≥40px 暂停跟随;单次增量 >200 行虚拟滚动折叠)。
- 刷新契约(新增基础设施约定):v1 轮询 5s(`GET /api/pipelines/:id` 全量状态 + `GET /api/pipelines/:id/logs?after=<cursor>` 增量),`document.hidden` 降 30s,回前台立即拉;契约按"日志游标 + 事件序列"设计,留 SSE 平滑升级路径。轮询失败顶部细条提示,不 toast 轰炸。
- 心跳:90s 无心跳转 paused + "连接中断"告警,恢复后补拉。
- 测试结果页签:用例 × 结果矩阵 + 失败详情展开(断言 + 日志 + [重跑] [交给 agent 修复]);顺带补齐对齐报告 B-7 结构化矩阵缺口。
- 变更与回传页签(终态):PR 链接、diff 摘要、测试通过率、产物清单;唯一 primary CTA「回填到 Feature B6/B7」。
- spec 在下发后被解冻/修改:流水线持有版本快照,不受源变更影响。
- 无障碍与视觉:全部映射 daisyUI 语义 token,零新增 UI 库;细节见【UI 报告】§3.4/§6。

### 4.8 API 契约(资源与关键端点,命名以实现评审为准)

```
POST   /api/pipelines                     创建并下发(幂等键防重复触发)
GET    /api/pipelines?status=             列表 + 汇总
GET    /api/pipelines/:id                 详情(状态、阶段、spec/plugin_set 快照引用)
GET    /api/pipelines/:id/logs?after=     增量事件流(cursor)
POST   /api/pipelines/:id/actions         {action: pause|resume|cancel|retry, stage?}
GET    /api/pipelines/:id/diff            变更 diff
POST   /api/pipelines/:id/backfill        回填 B6/B7
GET/POST        /api/plugin-registries    marketplace 源管理
GET/POST/PATCH  /api/plugins              已安装清单(启停/卸载/更新走 PATCH 语义)
POST   /api/plugins/:id/approvals         (P2)审批动作
```

权限:插件中心与流水线管理复用 `entity:write` 权限模型(与 ADR 0003 管理接口同风格);审批仅系统管理员(开放问题 3 可扩架构组)。

## 5. 非功能需求

安全基线(runner 最小清单,承【架构报告】§6.3):

1. 每任务独立 worktree + 独立临时 HOME;`SettingSources` 收紧到 project,杜绝 runner 宿主 `~/.claude` / `~/.codex` 泄入。
2. `StrictMCPConfig: true`,MCP 只来自 plugin_set;Sentia 自有工具(如查 Knot API 清单)优先用进程内 SDK MCP server。
3. Sandbox 开启(网络按 repo 需要配白名单);`MaxBudgetUSD` + `MaxTurns` 双上限。
4. `CanUseTool` 回调接 Sentia 策略:Bash 命令黑名单、git push 仅允许任务分支。
5. 仓库凭据走 `internal/secrets` 加密,按任务注入 Env,不落 runner 磁盘。
6. `VerbatimPrompts: true`(spec 文本来自外部需求,防 @file 注入展开)。
7. transcript 经 SessionStore 全量回 Sentia 入库(审计 + 回放)。

其他:

- 审计:全量 append-only,含动作类型/目标/diff 摘要/关联 run/操作人。
- 可复现:每 run 落 spec 快照 + plugin_set 快照 + 模板版本,报告可回答"当时用了什么"。
- 性能:下发到 dispatching 完成 < 30s(repo 已克隆场景);日志事件端到端可见延迟 ≤ 轮询周期(5s);冷启动不受影响(独立 runner 进程)。
- 部署:runner 为同仓库子命令 `sentia agent`(cmd/sentia switch 分发,非 cobra),同一二进制,可同机可分机部署。

## 6. 数据模型(表级草案,字段以实现评审为准)

```
agent_pipelines      id, feature_id, spec_version, spec_snapshot_ref, repo_id, base_branch,
                     branch_name, executor, plugin_set_snapshot(json), budget_usd, status,
                     created_by, started_at, finished_at
agent_pipeline_tasks (多 repo 预留) id, pipeline_id, repo_id, branch_name, dispatch_status, retry_count
agent_pipeline_events id, pipeline_id, seq, channel(dispatch|agent|plugin|test|system),
                     payload(json), created_at        -- 日志流 + 审计双消费
plugin_registries    id, name, git_url, credentials_ref, added_by, audit…
plugin_sets          id, name, items(json: name@rev, skills白名单, hooks启用位, mcp配置),
                     version, updated_by              -- 变更历史即审计
```

## 7. 技术决策与约束(需落 ADR)

| # | 决策 | 内容 | ADR |
| --- | --- | --- | --- |
| 1 | 执行器选型 | **(b) claude-agent-sdk-go 为主执行器 + (a) langchain_golang 为备**(分工而非对赌:(b)=执行器,(a)/现有 langgraphdo=编排)。理由:插件/skills/hooks/MCP/子 agent/沙箱/预算在 (b) 全是一等公民,硬性需求零开发;(a) 无插件层需全自建且永久追赶格式。代价与缓解:CLI 版本 pin、Anthropic 锁定以执行器接口对冲 | **ADR 0004** |
| 2 | 进程模型 | agent 独立 runner(同仓库子命令 `sentia agent`,cmd/sentia switch 分发,非 cobra),不嵌 Sentia 进程 | ADR 0004 |
| 3 | 任务队列 | v1 DB 表 + 轮询认领(条件 UPDATE `WHERE status='queued'`);v2 视吞吐换 Redis Streams/NATS,`ClaimTask/Report` 抽象不变 | ADR 0004 |
| 4 | 下发方式 | git worktree 每任务一分支;go-git 不支持 worktree,shell 出系统 git;worktree 生命周期 GC 进 runner 职责 | ADR 0005 |
| 5 | 测试执行 | 双层:agent 沙箱内快速测试(自纠错信号,不作验收依据)+ 正式验收走已有 CI webhook(PRD"不自建 CI"边界:单次验证性执行) | ADR 0005 |
| 6 | 与 workflow 关系 | workflow Engine(langgraphdo)不动,agent 执行是它调用的外部步;B 层 gate/状态机/驳回回跳全复用 | ADR 0005 |
| 7 | repo 上下文注入 | spec + repo_groups → knotapi API 清单作 prompt 上下文(消费 `ListAPIsByGroupIDs`) | ADR 0005 |

## 8. 阶段划分与验收

**Phase 0 · 补基座(约 2–3 周,硬性前置)**

- 欠账补齐:A6-2/A6-4 模板版本化与 workflow 指定版本;B-12 主动暂停(resume 端点前端接通);A2-2 最小自动感知(执行前强制增量 + 展示 HEAD);A11 探测项扩展(go/node + Claude Code CLI 在位与版本探测)。
- 文档:PRD 0.7 修订(§9.2);ADR 0004/0005 评审通过;执行器抽象接口定稿(工程 + 架构联合评审)。

**Phase 1 · MVP(约 4–6 周)**

- E-1~E-6 全部 + §4.4 插件中心 + §4.7 流水线 UI(P0 切片:列表 + 详情骨架 + 下发确认 + 已安装插件管理,承【UI 报告】§8)。
- 接入 Claude 执行器,执行器接口先行落地。
- 验收:用 Jiade 演示环境跑通一个真实 feature——冻结 spec → 分支下发 → agent 编码 → 测试回填 → 架构审核通过 → 进入 in_test;全过程事件流与审计完整;两次 run 插件装配清单一致。

**Phase 2 · 受控增强(Phase 1 验证后)**

- E-7 重试/分叉、E-8 修复循环(限次)、E-9 plan 任务级编排;测试结果矩阵页签 + 暂停/恢复 UI;E-10 插件审批首版(含 §4.5 生效时机 spike);成本统计评估(E-11);langchaingo 第二执行器接入。

**Phase 3 · 规模化**

- 多 repo/多 feature 并行与冲突策略(E-12,放开 §4.6 单 repo 限制);执行产出与 B8/A10 发布闭环联动;插件灰度与团队级分发;市场 tab 多来源管理、SSE 升级。

## 9. 前置依赖与 PRD 修订

### 9.1 硬依赖欠账(Phase 0 必做,否则 E-1/E-6 承诺不成立)

| 项 | 现状 | 依赖原因 |
| --- | --- | --- |
| A6-2 + A6-4 模板版本化 / workflow 指定版本 | 缺失 | agent 的 system prompt/编码规范即模板资产;run 可回溯"当时用的哪个版本" |
| B-12 主动暂停/恢复 | 部分(无暂停按钮,resume 未接) | 长任务"急停"是安全底线 |
| A2-2 自动感知 + HEAD 增量 | 部分(仅手动 scan) | agent 基于过期索引编码会产出错误上下文 |
| A11 探测项扩展 | 已完成基础项 | 测试执行需更多运行时;还需探测 CLI 在位与版本 |

### 9.2 PRD 0.7 修订清单(五项)

1. B 层八步表新增 **B5.5 节点**(输入 plan+spec,输出 PR/diff + 测试结果,确认人 = 架构/开发);feature 状态机增 `implementing`。
2. 非目标"不自建 CI runner"措辞澄清:单次验证性执行 vs 持续集成边界;持续集成仍对接外部 CI webhook。
3. 非目标"不做代码托管"补充:agent 写操作仅限授权分支(`sentia/feature-*`)。
4. 非功能"LLM provider 可插拔"补"执行器可插拔"对冲条款:Claude 执行器为默认项而非唯一项。
5. 非功能"零外部进程依赖"标注例外:runner 侧 Claude Code CLI 为执行器实现细节。

## 10. 风险(承【PM 报告】§5 与【架构报告】§7,合并去重)

| # | 风险 | 等级 | 缓解 |
| --- | --- | --- | --- |
| R1 | Anthropic 锁定与成本不可控 | 高 | AgentExecutor 接口 + 双执行器路线承诺;per-run 成本可见(E-11 提前评估) |
| R2 | Claude Code CLI 升级破坏 SDK 协议 | 高 | runner pin CLI 版本(`CLIPath`),升级走灰度 runner;SDK 仓跟踪 Python 版本节奏 |
| R3 | 插件供应链:hooks = 任意 shell | 高 | 源白名单 + rev pin + 内容物校验;自装默认禁止,审批流 P2 |
| R4 | prompt injection 诱导危险命令/改无关文件 | 高 | 命令黑名单、仅授权分支可写、`VerbatimPrompts`、人工中止(B-12 前置) |
| R5 | agent 破坏目标 repo(误操作主分支/强推) | 高 | 隔离分支 + 最小权限 token + 服务端校验 ref;审计全量落库 |
| R6 | 与"不自建 CI"边界模糊,范围蔓延成 CI 平台 | 中 | PRD 0.7 明确"单次验证性执行"边界 |
| R7 | Phase 0 被跳过直接堆功能,76% 基线回退 | 中 | Phase 0 硬性前置,评审 gate |
| R8 | 长任务可见性/失败恢复(进程重启丢 run) | 中 | run 状态持久化(对齐 workflow 快照);事件实时上行;E-7 重试 P1 |
| R9 | go-git 无 worktree,shell 出系统 git 的错误面 | 中 | worktree 操作收敛 runner 单点 + 失败 GC;gitutil 纯 Go 兜底 fetch/diff |
| R10 | DB 轮询多 runner 竞争 | 低 | 认领用条件 UPDATE 单语句,无需队列件 |

## 11. 开放问题(待干系人拍板)

1. runner 部署拓扑:v1 单机(与 Sentia 同机)是否可接受,还是首日按 repo_group 分机(涉及 runner 注册与心跳设计)?【架构报告】
2. spec 下发物形态:仅 spec 快照,还是含 plan 任务清单 + 测试用例?(B6 产物顺序在执行之后,存在先后依赖——用例生成是否提前到执行前?)【PM 报告】
3. 插件审批角色:系统管理员独批,还是架构组参与审查 hooks 类插件?【PM/架构】
4. agent 测试执行的资源边界:复用宿主机(A11 探测环境)还是要求容器隔离?影响安全基线与部署要求。【PM 报告】
5. 成本归属:per-run token 费用按 feature/项目归集是否进 P1?【PM 报告】
6. §4.5 生效时机裁决的 SDK spike(resume 路径)排期在 Phase 2 初。【本 spec】
7. spec 模板版本与 plugin_set 是否绑定为"执行配置档位"(一次定义多 feature 复用)。【架构报告】

---

## 附录:调查证据索引

见三份上游调查报告各自的证据索引节。【架构报告】关键事实:两移植仓 2026-11-10 实测 `go build ./...` 均通过;claude-agent-sdk-go 跟踪 Python SDK v0.2.176,不捆绑 CLI;MindForge 实证 Claude Code / zcode / Codex 共用 `.claude-plugin/marketplace.json` 格式。
