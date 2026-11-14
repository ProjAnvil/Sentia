# SCV 结构图 / 代码档案扫描链路前端规划（P1 综合规格）

| 字段 | 值 |
| --- | --- |
| 日期 / 状态 | 2026-11-14 / 供评审 |
| 输入 | PM 产品规格（11 用户故事+状态机+重试矩阵）、UIUX 设计规格（Vue 3 勘误+行内线框+轮询判例+选择器清单）、system-architect 架构裁决（5 决策点+P0 缺陷） |
| 事实基线 | P0 已落地（internal/scvrun + internal/codeprofile + 7 错误码 + SenseRepo 接线，e2e 全通）；前端实为 Vue 3 + daisyUI 5.7.50（非 Svelte，UIUX 勘误） |
| 上游红线 | 禁「知识库」三字（用「结构图/代码档案」）；不新增页面/菜单/按钮；查询面板只 4 类模板问题；一 repo 一目录一张图 |

## 0. P0 遗留缺陷（必须先修，一切的前置）

**skip/HEAD 组合死锁**：外层 skip（server.go:1481-1483）短路发生在 runScvStructure 之前——HEAD 未变时 SCV 步骤不执行；而 SCV 失败时 HEAD 又不回写。组合效果二选一皆坏：SCV 一旦失败，该仓要么每 10 分钟全链重跑（native 白做），要么（若改回写 HEAD）SCV 永不重试。

**修法（架构裁决 1 的联动重构）**：
- native 链成功即回写 HEAD（回到 P0 前语义，不再以 SCV 成败为条件）。
- 外层 skip 只短路 native 链，命中时**仍调用 runScvStructure**——引擎内层 `--skip-unchanged` 是图新鲜度的权威判定（metadata commit 比对）。图缺失/失败 → 内层不匹配自动重建；图已新 → scv 秒回 skipped。代价：skip 命中时多一次 scv spawn（秒级）。
- 环境永久坏（ENV_INCOMPLETE）→ 每仓每 10 分钟一次失败 spawn，靠 D-2 状态可见性让用户修环境，不做退避（记入风险）。

## 1. 五项架构裁决

### 1.1 部分成功替代整体失败（核心 API 变更）

SCV 步骤失败时文件索引/KB 四件套/向量索引已落库——现状 HTTP 整体报错是最差组合。改为：

- `POST /repos/:id/scan` 恒 200，`result.scv = {available, job, state, skipped, skip_reason, stages, analysis_dir, graph, degraded, error?:{code, message}}`。`error` 是可序列化结构（code ∈ SCV_* 七码），不是 Go error 字符串。
- SCV_* 域码保留：读面端点（D-3）、MCP、未来 fail-fast 场景；只是不再从 SenseRepo 升级到传输层。
- 409 锁同样并入部分成功：`scv.error.code=SCV_RUN_LOCKED` + 前端 adopt 正在跑的扫描（对齐 AI perceive 的 409-adopt 判例）。
- agent.go:326-334：SCV 失败不再 Respond，log 后继续（pipeline 只消费 head+文件快照，不读图；native 链失败仍致命 INTERNAL_ERROR）。注释记录隐性耦合：未来流水线消费结构图时必须收紧。
- 审计：result map 整体序列化已含 scv.state/code，零额外工作。

**权衡声明**：部分成功降低失败可见性，由前端警告级 toast + D-2 角标承接展示责任（§4）。

### 1.2 进度端点 `GET /repos/:id/scan/progress`（同步 POST + 只读 GET，不做 202 任务化）

- 数据源：Server 侧 `scanProgress map[int64]*scanState`（mutex），native 段人造 stage（cloning/indexing/docs）+ scv 段把 scvrun `onEvent`（现传 nil）直通引擎 stage 名。**不读 jobs/events.jsonl**（只覆盖 scv 段、无 repoID 反查、缺 native 段）。
- 响应：`{state: "idle"|"running"|"done"|"failed"|"skipped", repo_id, stage?, stages?, started_at?, force?, head?, job_id?, degraded?, error?}`。终态保留为"最近一次完成"（下轮扫描清除），POST 断线后轮询仍能拿到结局。**无活动任务恒 200 {state:"idle"}**（404 会污染 errcode 拦截器）。
- 权限：登录读侧（feature:read，同 /repos/:id/kb）。
- 孤儿 run（Sentia 重启后 scv 仍在跑）：map 空时对 `<home>/analysis/r<id>/.scv-lock` 做非阻塞 flock 试探（scvrun 新增 `LockHeld(home, project)`），命中返回 `{state:"running"}`——引擎 flock 跨进程语义保证探测有效。
- 不任务化的理由：避免与既有 AI perceive 任务队列产生第二个"任务"概念；渐进增强（不轮询也能用）符合现状 useLongTask 形态；长请求风险由 docgen 默认 off + Runner.Timeout 20min 控制。

### 1.3 扫描默认 force:false（后端零改动，依赖 §0 先落地）

- Repos.vue:366 `{force:true}` → false；「强制重建」移入既有「更多 ▾」dropdown + confirmDialog(danger)。
- 增量语义：HEAD 变→全链；HEAD 未变→native 秒跳 + scv 内层判定（§0 重构后成立；**重构前该提议不成立**——图缺失仓会永远秒回 skipped）。
- 附带修复数据丢失隐患：现状恒 force:true 每次扫描用 sense.KBDocs 覆盖 kb:write 手工编辑的四件套（仅 FILE_INDEX 受保护）。
- 文案边界：非 git 挂靠目录 head=="" 恒全量，"秒回"承诺只适用 git 仓。

### 1.4 D-2 列表状态字段 + D-3 读面端点

- **D-2**：`structure: "unavailable"|"none"|"fresh"|"stale"` 纯磁盘派生（unavailable=引擎未装；none=引擎在无图；fresh=.scv_metadata.json commit==LastHead；stale=其余）。"失败"是瞬时态不入列表。实现：`codeprofile.Status(scvHome, repoID, head)`，model.Repo 加 `gorm:"-"` 字段，handleRepos 循环填充（每行 stat+小 JSON，<1ms）。非 git 仓图存在按 fresh 弱语义（只说"已构建"不说 @HEAD）。
- **D-3**：`GET /repos/:id/structure` → `{summary:{nodes,edges}, stale, head, analyzed_commit, nodes:[{key,label,name}], edges:[{src,dst,label}]}`，`?label=` 过滤（v1 唯一参数），feature:read。未构建→SCV_GRAPH_NOT_FOUND(404)；**文件在但解析失败→新增第 8 域码 `SCV_GRAPH_UNREADABLE`(502)**（vectra 版本错位不是 not found，混用会误导"去扫描"动线）。

### 1.5 docgen setting（P1b）

- `KnownSettings["scv.docgen"]` 默认 off，admin-only 走既有 PUT /settings（审计齐备，零新端点）。
- `SenseRepo(repoID, opts ScanOptions{Force, Manual bool})` 签名一次到位（bool 第三参会造成两次 churn；context.WithValue 排除）。`wantDocs = opts.Manual && setting==on && LLM 配置`。
- 手动=handleScanRepo/handleGenKB；自动=agent 前置/注册异步/周期循环，永不 docgen（花费锁进显式用户动作）。
- P1b 其余：`sentia docgen` 子命令 shim（OpenAI 兼容 llm.* 经 env 注入，超时=timeout_s−60s）+ config llm 段 + 四件套存在即用 SCV 版。

## 2. 前端状态机（合并版，唯一改动面 Repos.vue）

```
idle ──start(force?)──▶ running ──POST 200──┬─ done（scv.state=done）
                    │                      ├─ skipped（外层或 scv.skipped）
                    │                      ├─ done+scv.error（部分成功：主链成功 toast + scv 警告呈现）
                    │                      └─ done_degraded_engine（available:false，静默）
                    ├─scv.error.code=RUN_LOCKED──▶ locked ──轮询 adopt──▶ running
                    └─网络断/非 SCV 错──────────▶ failed:<非SCV码>
终态摘要行内持久保留至该行下一次扫描；toast 瞬时。
running 子阶段：文件索引中 → 结构图构建中（引擎 stage 原文小字）→ [生成代码档案（docgen on 时）]
```

关键分寸（skipped/degraded 双刃）：
- skipped 是成功族：info 级 toast + `badge-ghost`「已跳过」+ 「强制重建」ghost 链接；绝不用警示色；仅本人触发弹 toast。
- 引擎缺位是安装态常态：**零警告 toast、零常驻 badge**，完成摘要留一行 muted「结构图未生成（SCV 引擎未安装）；文件索引与代码档案已照常生成」。
- 构建内部 degraded[] 是偶发异常：一条 warning toast（reasons 原样不翻译）+ `badge-warning`「部分降级」tooltip 收纳。
- scv.error（部分成功）：成功 toast 照发 + 行内 `text-error` 摘要 + 按码重试按钮（§3 矩阵）；附注「文件索引与感知 KB 已更新，仅结构图未生成」。

## 3. 失败呈现与重试矩阵（按 scv.error.code / 读面码）

| 码 | 用户语义 | 主行动 | 次行动 | 附注 |
|---|---|---|---|---|
| SCV_RUN_FAILED | 构建失败 | 重试（force 重扫） | 展开引擎原文（折叠一行） | 主体产物已更新 |
| SCV_TIMED_OUT | 超时（20min 预算） | 重试 | 强制重建 | 二次超时联系管理员 |
| SCV_ENV_INCOMPLETE | 宿主缺依赖 | 查看环境问题 → /settings/probes | **不提供重试**（修前必败） | 联系系统管理员 |
| SCV_VERSION_INCOMPATIBLE | 版本错位 | 查看环境问题 | 重试（btn-ghost 降权） | 需管理员升级 |
| SCV_RUN_LOCKED | 进行中非失败 | 无按钮（自动 adopt 进度） | — | lockedWait 文案 |
| SCV_CANCELLED | 被取消（多服务重启） | 重新发起（info 级非 error） | — | — |
| SCV_GRAPH_NOT_FOUND（读面 404） | 无图 | 立即感知索引 → /materials/repos?focus={id} | — | 空态引导 |
| SCV_GRAPH_UNREADABLE（读面 502，新码） | 图版本错位 | 重扫 | 查看环境问题 | 需第 8 码注册+双语 |

共性：失败不干预也会下轮后台自愈（§0 重构后成立）——重试失败后展示此第二档提示，避免用户值守。

## 4. 交互与轮询规格

- **发起**：点击 100ms 内 spinner+禁用+行内槽位淡入（乐观运行态，1s 内无失败判定）；全表单飞（scanningId 单值锁保留）；无 entity:write 渲染但禁用+denied tooltip（现状先例）。
- **进度双形态**：POST 1.5s 未返回才启动 GET progress 轮询（快速扫描零轮询开销）；首个 progress 数据到达即从"不确定式 progress 条"原地升级为 StagePills（checking→preparing→finalizing，P1b 插 generating）+ 确定式进度（阶段 i/n）；端点 404→本会话锁 P0 兜底模式（spinner+hint 阶梯，现状即终稿）。
- **轮询参数**（perceive 判例优先，否决 PM 的 1s→2s→5s 分段）：固定 2000ms；连续 3 次失败退避 4s→8s 封顶，成功回 2s，全程 `_silent`；停止条件=POST resolve（唯一事实源，丢弃竞态 poll）/终态/404/组件卸载（disposed 哨兵）/上限 150 次（≈5min，之后 pollGiveup 文案但保持 await）；document.hidden 暂停回前台补一次。
- **adopt**：进页对可见行 `_silent` GET progress——running 恢复行内运行态（跨标签页/刷新/他人触发）；无端点时降级为仅 409 收养档。
- **慢提示分级**（替换现单档 slowHint，弃"1–2 分钟"绝对值）：>10s「任务较大，可能需要数分钟」；>60s「正在构建结构图（阶段：{stage}），可先处理其他页面」；A 形态补「扫描在后台进行，离开本页不影响」。
- **同步兜底超时**：前端 25min（对齐后端 20min+克隆），超时呈现「等待超时，扫描可能仍在后台进行」（非失败色）+ 探测动作。

## 5. 组件 / i18n / 选择器

- **新组件 1 个**：`web/src/ui/ScanStatusInline.vue`（从 Repos.vue L104-115 槽位提取），props repoId/state，事件 retry(force)/go-env；内含 StagePills 子块（完成 badge-success badge-xs badge-soft、当前 badge-info+loading-xs、未到 badge-ghost opacity-40）。行为契约 `useRepoScan(repoId)` per-repo Map（perceiveStates 同构）。
- **既有容器增强 3 处**：Repos.vue 行操作区（按钮/dropdown+强制重建菜单项/状态槽）；FeedbackHost toast（action 按钮 P1「查看结构图」）；RepoBrowser 抽屉头部 P1 预留 nodes/edges chips。
- **KnowledgeBase.vue 最小联动**：`GET /kb` doc 加 `origin:'native'|'scv'`（P1b），右栏 header tabs 右侧 origin badge，仅 scv 渲染（native 零噪音）。
- **i18n**：新增 `scv.*` 命名空间（stage 文案/结果族/badge/重试族/lockedWait/netUnknown/pollGiveup/forceConfirm）+ `graph.*`（结构图状态）+ `profile.*`（代码档案）+ `setting.scv.docgen`；err.SCV_GRAPH_UNREADABLE 补两词典；zh/en 成对（i18n.spec 强制）。术语表：感知索引/文件索引/感知 KB/结构图/代码档案/AI 深度档案；禁「知识库」「降级」（用户层）。
- **data-testid**（{area}-{element}-{id} kebab-case 判例，e2e 仍优先 getByRole/getByText）：`repo-scan-{id}`、`repo-scan-force-{id}`、`repo-scan-status-{id}`（data-state 属性）、`repo-scan-stage-{id}-{stage}`、`repo-scan-error-{id}`（data-code 透传）、`repo-scan-retry-{id}|retry-force|retry-env`、`repo-structure-badge-{id}`、`kb-origin-{repoId}-{kind}`。

## 6. 无障碍与视觉 tokens

- 失败行 role=alert；运行/摘要容器 role=status + aria-live=polite（阶段变更播报一次）；progress aria-hidden（信息由文本承载）。
- 成功文案刻意去饱和 text-base-content/60（避免满屏绿）；动效 150ms ease-out 对齐 toast 判例，prefers-reduced-motion 归零；对比度 /50–/60 以上满足 AA。

## 7. 权限与审计

| 动作 | 权限 |
|---|---|
| 手动感知索引（Repos 行 / KB 页重新生成） | entity:write / kb:write（两入口共享 per-repo 锁与状态机，不新增权限点） |
| progress / 列表徽标 / structure 读面 | feature:read（登录读侧） |
| scv.docgen 开关 | admin-only（PUT /settings 现状） |
| 宿主环境/引擎安装 | 系统管理员（文案指路非按钮） |

审计：repo.scan detail 增补 force/files/head/scv.state/耗时；后台循环与注册异步不进审计表（防刷爆），失败走去抖徽标；KB 入口补 kb.regen 审计动作（待决）。

## 8. 分期

**P1a「扫描体验闭环」**（前端两份规格的全部后端依赖）：
1. §0 部分成功 + skip/HEAD 联动重构（**单独 PR 先行**——动 SenseRepo 主干，三消费方+两自动调用点全回归）；
2. 进度端点（含 scvrun.LockHeld 孤儿探测）；
3. 前端默认 force:false + 强制重建 dropdown（依赖 1）；
4. D-2 列表四态 + D-3 structure 端点 + SCV_GRAPH_UNREADABLE；
5. 前端 ScanStatusInline/轮询/adopt/重试矩阵全量。

**P1b「docgen」**（独立可切片）：scv.docgen setting + ScanOptions 签名（可与 P1a 并行开发，合并放 P1a 后避免 server.go 冲突）+ sentia docgen shim + 四件套替换 + origin badge。

**验收要点**：force:false 秒回且图缺失仓自动补图；scv 故障 200+scv.state=failed 且流水线可建；重启后孤儿 run 进度端点可见；列表四态与磁盘一致；skipped e2e 断言非 [role=alert]；七个码注入逐一走矩阵；e2e 默认路径（无 scv）不回归；grep 无「知识库」新增、无"1–2 分钟"残留。

**风险**：P1a-1 是主干手术（见分期）；环境永久坏时每仓每 10 分钟一次失败 spawn（不做退避，靠 D-2 可见性）；部分成功的可见性责任转移给前端（已由警告 toast+角标承接）。

## 9. 待决问题

- Q-1 手动扫描是否提供"仅增量"选项（倾向否：force 心智简单，增量交后台）。
- Q-2 失败态是否保留上一次成功图供读面/agent（影响 D-2 "stale" 细化）。
- Q-3 是否提供"取消构建"（后端无取消端点，P2）。
- Q-5 kb:write 经 KB 页间接触发 SCV 构建是否收紧权限（现不动，两入口共享锁已限并发）。
- Q-6 SCV_GRAPH_UNREADABLE 词条文案（走 error-code spec 流程注册第 61 码）。

---

关键源文件：internal/server/server.go（SenseRepo L1466-1557 / runScvStructure L1565-1587 / handleScanRepo L1595-1619）、internal/scvrun/scvrun.go、internal/codeprofile/codeprofile.go、web/src/views/Repos.vue（L70-115 槽位 / L363-381 scan / L383-502 perceive 判例）、web/src/ui/useLongTask.ts、web/src/ui/feedback.ts、web/src/i18n/{zh-CN,en-US}.ts、web/src/views/KnowledgeBase.vue、docs/investigation/2026-11-13-scv-code-knowledge-product-investigation.md。
