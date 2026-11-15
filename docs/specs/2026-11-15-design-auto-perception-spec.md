# 设计自动探查规格(Design Auto-Perception Spec)

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-15 |
| 状态 | v1.2 冻结(PM+UIUX 开工确认五项修补并入;执行流程=writing-plans→subagent 审计→subagent 实施,单测+e2e+coverage 门禁) |
| 关联 | docs/specs/2026-11-11-ai-perception-and-design-materials-spec.md(C0-C1 已落地)、SCV 扫描前端 plan spec(轮询判例)、错误码体系 spec、RBAC v2 |
| 诉求来源 | 用户:「设计管理的每一个页面,允许对所有或单独的 repo 进行设计自动探查;前端探查中轮询展示;探查完成后每个设计需人工在页面上确认,或允许全部确认」 |

## 1. 背景与目标

感知层 C1 已在 main:入口在 Repos.vue 行下拉,单仓派遣、2s 轮询、跳设计页逐条确认。本 spec 把入口前移到三个设计管理页,补全仓批量、轮询展示与批量确认。

**目标**:
- G1 页面即入口:EnumDesigns / DatabaseDesigns / RedisKeys 三页工具栏可发起探查(单仓或全部仓)。
- G2 批量编排:全部仓 = N 个 perception_task 带 batch_id,逐仓排队、独立成败、部分失败可重试。
- G3 轮询展示:探查中每仓状态条 + 总进度,页面保持可操作。
- G4 确认闭环:逐条确认(现状)+「全部确认」(仅本次探查产出的本页类型草稿)。

**非目标**:
- 不做统一待办收件箱(归 workflow HITL 线)。
- APIs 页不纳入:无草稿语义、无稳定自然键(重探堆重复草稿),SenseRepo+Knot 静态提取已覆盖结构化主路径;P2 重估。
- 不做感知执行器更换(见 D1)。
- 不做探查定时化、质量反馈闭环(P2)。

## 2. 决策记录

**用户点名调研,三角色(PM/架构/UIUX)报告裁决**:

- **D1 执行器维持 `prebuilt.CreateReactAgent`,不换**(架构师,证据充分):
  - 自造 internal/llm 循环:弃——丢事件记录/递归限流/ToolCallLimit 全套已验证面,纯倒退。
  - deepagents(v0.14.0 已移植):弃——增量仅虚拟文件系统(`deepagents/backends/state.go`,与 sentia_repo_* MCP 读工具重复)、subagent-as-tool(每仓多倍模型调用)、中断式 HITL(`WithInterruptOn` 需 checkpointer,与本任务「产出后批量人审」错配)。
  - 多仓=编排层循环 N 次单仓任务;SummarizationMiddleware/TodoListMiddleware 均为独立可挂中间件(`langchain_golang/deepagents/agent.go:239`、`langchain/agents/middleware/todo.go:38`),未来单仓超长再挂,仍无需换执行器。
- **D2 「全部确认」范围 = 仅本次探查产出的本页类型草稿**。builder check 修正:草稿表无任务溯源列、run Result 现只记 model/tool 计数——**严格归属靠消费链路回集**:感知 run 收尾把本次 upsert 产出的 draft id 按 kind 记入 task Result JSON(不加表列),batch 端点的 draft_ids 从 Result 读、附当前状态(仍 draft 才进「全部确认」范围;运行中被手工处理过的 id 自然剔除)。弃「扫该仓现存全部 draft」近似——弹窗承诺「页面其他草稿不受影响」必须为真。
- **D3(用户拍板 2026-11-15)「全部仓库」= 当前项目下全部 repos**。选了项目=该项目全部仓;未选项目=实例内全部仓。enqueue 逐仓做 entity:write(项目叠加)预检,无权限或已在跑的仓跳过并显式列明。已知口径事实(builder check):三设计页列表不在 PROJECT_SCOPED_LISTS、不随项目切换器过滤——工具栏按项目圈仓而表格全量,接受此不一致;三页列表接入项目过滤列 P1 可选。
- **D6(用户拍板 2026-11-15,升级为注册即克隆)repo 存储与生命周期统一**:
  - **注册=同步 clone**:远程仓在 POST /repos 时同步 CloneOrPull 到 `<DataDir>/repos/<id>`,超时(默认 5min,可配)→ 添加失败(HTTP 报错,新错误码),不再把 clone 推迟到首次扫描。
  - **本机仓=链接**:非远程 URL 的仓在 `<DataDir>/repos/<id>` 建链接指原目录(弃现在的原地直读),所有消费方(感知/文件 API/agent/SCV)只见统一根。**跨平台**:macOS/Linux 用 symlink;**Windows 用 directory junction**(symlink 要管理员/开发者模式,junction 不用;实现封在 internal/gitutil,消费方不感知)。
  - **默认 DataDir `./data` → `~/.sentia`**:repos 默认即 `~/.sentia/repos/<id>`;不写死绝对路径,`--data`/SENTIA_DATA 覆盖保留(e2e 与多实例隔离靠它,数字 ID 会撞目录)。
  - **SCV 单一目录**:scvrun 已收 Sentia 解析路径,本机仓变 symlink 后 SCV 源即统一目录;`~/.scv/repos` 仅为 SCV 引擎内部缓存层。
  - **存量回填**:已注册未扫描的仓首次被触到时补 clone(repoLocalPath 现路径降级为回填通道);此后正常流程探查/扫描永不 clone。
  - **D7(修订,弃 boot.json/维护态/回滚)DataDir=SQLite 设置,库位置固定**:settings 通用 tab 增「数据目录」卡;settings 键 `storage.dataDir`(**空=默认跟随启动根 `~/.sentia`**;`--data`/SENTIA_DATA 覆盖时 UI 只读+说明,测试/多实例靠它)。**sentia.db 永不随设置搬**——库永远在启动根(`--data` > env > 默认),设置只管数据子树(`repos/ scv/ materials.vg`;structure.vg 随 `scv/` 一并搬,`embedlab-cache/` 为开发工具缓存、非服务端消费,不迁),「settings 在库里、库在 DataDir 里」的自举环不存在。修改流程:输入/选新绝对路径→预检(父目录存在/可写/剩余空间/目标目录非空拒)→**后台搬数据子树**(v1.2 修订:跨卷 copy 分钟级,同步 HTTP 必超时——照 D9 后台槽先例,Server 内存迁移槽+`GET /settings/storage-migration` 恒 200 `{state: idle|running|done|failed, phase?, moved/total items, bytes?}`,设置卡轮询展示;os.Rename 快路径;跨卷退 copy+校验+删;在跑的扫描/感知不锁迁移,失败下轮自愈——单用户应用不做维护态)→完成→更新设置→**立即生效**(Server 内存根句柄重指向)。旧部署 `./data` 无升级迁移(应用无存量用户,手动挪一次即可)。
  - **D8(用户要求)Windows 兼容**:目标平台=Windows+macOS+Linux 三端可跑。①路径一律 `filepath.Join`+`os.UserHomeDir`,禁字面 `~/` 与手拼正斜杠;②本机仓挂载 macOS/Linux=symlink、**Windows=junction**(见 D6);③跨卷 rename→copy fallback(盘符/挂载点通用);④Windows 长路径:文件 API/MCP 读工具遇深层路径用 `\\?\` 前缀(v1 允许记为已知限);⑤迁移搬移兼容只读属性与被占用文件(报错文案给人看,不 panic);⑥e2e 在 macOS 跑,Windows 列手工验收清单(注册即克隆/junction/DataDir 迁移)。
  - **D9(用户要求)配置热加载为默认原则+模型下载可观测**:重启生效视为例外,逐项清零。
    - 原则:settings PUT 即时生效,内存句柄重指向;启动期解析的配置必须有 reload 路径或显式标注「需重启例外」。现状盘点:LLM=已热(`llm.NewDynamic` 每请求读库);embedder=已热(`store.SetEmbedder` 换注入);DataDir=D7 已即时;`SENTIA_REPO_SENSE_INTERVAL`/`SENTIA_CI_WEBHOOK` 等 env 迁 settings 键(热)。
    - **rembed 模型下载后台化+进度**:现状=首次 `rembed.Load` 同步从 HuggingFace 下权重、阻塞调用方、零可观测(rembed.go:11-13)。改为:settings 切到 rembed/换模型 ref 时起**后台下载任务**(Server 内存槽,仿 scanProgress 先例),`GET /settings/embed-model` 恒 200 `{state: idle|downloading|done|failed, percent?, bytes, total?, model}`;下载完成才 `SetEmbedder` 原子换入(EmbedderVer 版本域已备,旧向量按版本惰性重嵌);下载期间向量任务沿用旧 provider 不阻塞。rembed 若无进度回调则自家预下权重进 cache 再 Load(实现期确认 API)。
    - 前端:Settings 模型卡 progress bar(有 total=determinate+percent,无=indeterminate+已下载字节),role=status aria-live=polite;失败显原因+重试。轮询节奏(v1.2 补):PUT 切换/换模型后即起 2s 轮询,终态即停。env→settings 迁移键(repo.senseInterval 等)配 settings.general 高级组 UI,复用既有设置卡形态。
  - 交付形态:独立 PR 先行(P0 前置),动 handleCreateRepo/repoLocalPath/DataDir 解析链与默认值/设置卡+数据子树迁移/链接层/模型下载槽(e2e 注册夹具改本机路径,零网络)。
- **D4 设计页入口的 kinds = 本页类型**(枚举页派 enum、库表页派 database、缓存页派 redis_key):页面即意图,成本最小;全三类派遣仍走 Repos.vue 既有入口(不动)。批量端点 kinds 为数组,留扩展。
- **D5(修订)RedisKeys 补齐 = 前后端都要**。builder check 纠错:后端根本没有 redis_key 草稿端点——mountDesignRoutes 只挂 enum/database,legacy `/redis-keys` 只有 GET/POST/DELETE。裁决:**保留 legacy 路由族,补齐端点**(PUT /:id 编辑、POST /:id/confirm、POST /:id/reject),沿用 IndexEntity/RemoveIndex 嵌入索引副作用并补项目叠加校验;不并入 mountDesignRoutes(避免路由迁移与索引丢同步风险)。前端接 useDesignsCrud(apiBase 映射 /redis-keys)+ Status/Source 列。

**设计者 call(builder 可调整,plan 里显式继承)**:
- 批量不建聚合任务表:batch 状态由成员行派生(SCV spec 否决第二套任务概念的先例);`perception_tasks` 仅加 `batch_id` 列。
- 批量确认 API 收前端显式 id 列表(按 kind 分组),弃 task_id 圈定(草稿表无任务溯源列,加列+映射重)与 SQL 范围圈定(会误收确认后新跑出的草稿)。
- 轮询上限从 useRepoScan 的 150 次改为时间基准(默认约 30min,可配):N 仓串行可达小时级,次数上限会提前 gaveUp。
- 单仓派遣也走批量端点(batch of 1):前端一条通路,409/防重入语义统一在 enqueue 内处理。

## 3. 现状判定

| # | 事项 | 判定 | 证据 |
| --- | --- | --- | --- |
| ① | 单仓感知派遣 | 已有 | `POST /repos/:id/perceive`(server.go:2102)、perception_tasks 队列+消费者 |
| ② | 草稿确认/拒绝 | 已有(2/3 页) | EnumDesigns/DatabaseDesigns 经 useDesignsCrud+DraftActionsCell;RedisKeys 未接 |
| ③ | 批量派遣/批量状态 | 缺失 | 无 batch 概念 |
| ④ | 批量确认 | 缺失 | 仅逐条 confirm/reject |
| ⑤ | 设计页探查入口 | 缺失 | 入口仅在 Repos.vue |
| ⑥ | 图谱写入 | 已有 | 单条 confirm 后 DEFINES 边(server.go:2691-2712 同构可复制) |

## 4. 后端设计

### 4.1 数据模型

- `perception_tasks` 加列 `batch_id INTEGER NULL` + 索引(AutoMigrate/HasColumn 守卫,仿 plans 分片先例)。零新表。
- 新错误码 3 个(D6/D7 共另加 3 个,合计 6 个;注册进 specTable + i18n 双语):
  - `PERCEPTION_BATCH_EMPTY`(400):无可探查仓(全部被跳过/无权限)。
  - `PERCEPTION_BATCH_NOT_FOUND`(404)。
  - `DESIGN_CONFIRM_BATCH_EMPTY`(400):确认列表为空。
  - `STORAGE_DATADIR_INVALID`(400):新路径预检失败(不可写/空间不足/目标非空)。
  - `REPO_CLONE_TIMEOUT`(504):注册即克隆超时(D6)。
  - `STORAGE_MIGRATION_FAILED`(500):数据子树搬移失败(报原始错误,不做自动回滚)。

### 4.2 API

**`POST /api/perceive-batch`**(entity:write + 项目叠加)body:
```json
{ "repo_ids": [1,2] , "all": false, "project_id": 3, "kinds": ["enum"], "batch_id": null }
```
- 可选 `batch_id`:**重试失败仓时并入原批续批**(v1.2,PM 确认补)——首批成功仓的草稿不因重试失去「全部确认」入口;GET batch/:id 聚合新旧全部成员行。
- repo_ids 与 all 二选一;all=true 时按 project_id 圈仓(D3:选了项目=该项目全部仓,缺省=实例全部仓)。
- 单事务逐仓 `INSERT..WHERE NOT EXISTS`(同仓 queued/running 跳过)。
- 未克隆仓统一 clone-on-demand(D6),无 not_cloned 跳过。
- 响应 202:`{ batch_id, accepted: [repo_id], skipped: [{repo_id, reason}] }`——skipped 只因运行中/无权限,部分接受是正常态。

**`GET /api/perception/batch/:id`**(登录即可)派生聚合:
```json
{ "state": "running|done|partial_failed",
  "total": 7, "by_state": {"queued":2,"running":1,"done":3,"failed":1},
  "repos": [ { "repo_id": 1, "name": "repo-a", "status": "done", "task_id": 42,
               "drafts": {"enum": 7},
               "draft_ids": {"enum": [101,102]},
               "started_at": "...", "finished_at": "...", "error": null } ],
  "kinds": ["enum"] }
```
- state:failed>0 且 done>0 → partial_failed;全 failed → 归 partial_failed 族(前端文案区分)。
- draft_ids 按 kind 分组,**源自各 task Result JSON 记录的本次产出 id**(D2 严格归属),响应时再过滤仍 status='draft' 的行(确认/拒绝过的自然消失)——「全部确认」的事实来源。

**`POST /api/designs/confirm-batch`**(entity:write,逐 item 项目叠加校验)body:
```json
{ "items": [ {"kind": "enum", "ids": [101,102]} ] }
```
- 单事务批量 `UPDATE ... SET status='confirmed' WHERE id IN (...) AND status='draft'`(幂等,已确认跳过),响应 `{confirmed, skipped}`。
- 成功后一次 touchGraph(),DEFINES 边经重建落盘——与单条 confirm 同构。
- 审计:逐 item 一条 `design.confirm` + 一条 `design.confirm_batch` 汇总(范围/条数/操作者)。

### 4.3 调度与产出回集

复用 ClaimNextPerception 条件 UPDATE 认领,v1 维持单消费者串行(一仓 fail 不阻塞下一仓,现有循环语义)。并发上限演进=起 2-3 个 consumer goroutine,claim 无需改(P1)。

**产出回集(D2 严格归属的落点)**:感知 run 的工具面 `sentia.design_upsert_draft` 产出的 id 经 MCP 工具返回值回传——consumer 收尾把本次产出 id 按 kind 写入 task Result JSON(现有 Result 已记 model/tool 计数,扩一个字段;不动草稿表)。

### 4.4 RedisKeys 后端补齐(D5)

legacy `/redis-keys` 路由族补三个端点:PUT /:id(全量替换编辑,同步 IndexEntity)、POST /:id/confirm(draft→confirmed + touchGraph DEFINES,同单条 confirm 同构)、POST /:id/reject(硬删 + RemoveIndex)。补项目叠加校验(对齐 generic design 路由)。URL 不迁、不并入 mountDesignRoutes。

## 5. 前端设计

新组件 `web/src/views/designs/`:`PerceiveToolbar.vue`(工具栏入口)+ `PerceiveStatusStrip.vue`(探查中/摘要条)+ `useDesignPerceive.ts`(状态机+轮询+批量确认封装)。DesignStatusCell/DraftActionsCell 零改动。

### 5.1 发起入口(DataTable #toolbar slot,与「新建」并排)

```
[🔍 搜索__________]                    [✦ AI 探查 ▾] [+ 新建]
                        ┌──────────────┐
                        │ 全部仓库 (7)  │
                        ├──────────────┤
                        │ repo-a       │ ← max-h-40 overflow-auto
                        │ repo-b …     │
                        └──────────────┘
```
- btn-sm btn-outline(主 CTA 仍是「新建」);DeniedButton 语义(无权限=aria-disabled+toast);发起后真 disabled+spinner 防重入;无仓注册=disabled+tooltip。**菜单文案随项目上下文**(v1.2):选了项目=「项目内全部仓库 (N)」,未选=「全部仓库 (N)」。
- **数据来源与职责边界**(v1.2 补):useDesignPerceive 内拉 `GET /repos`(id/name,权限由 can()/entity:write 判定),Toolbar 纯 props+emit dispatch(repoIds|all);轮询/防重入/batch 状态全在 composable。
- 不做行多选「探查选定」(DataTable 无多选基建,越界)。

### 5.2 探查中(PerceiveStatusStrip,role=status aria-live=polite)

```
┌────────────────────────────────────────────────────┐
│ ⟳ 正在探查 3/7 仓 · 新草稿 5                 [✕]   │
│ [⟳repo-a][✓repo-b][✓repo-c][⟳repo-d][repo-e]…     │
│ ███████░░░░░  (progress, aria-hidden)              │
└────────────────────────────────────────────────────┘
```
- 全仓:每仓一枚 badge(spinner/success/error)+ 总进度 i/n + 本页类型新草稿计数;单仓:复用 stagePills 形态。
- **轮询期间页面完全可操作**(搜索/新建/逐条确认照常);列表不中途自动刷新(避免分页/行跳动),完成后一次性 reload。
- **strip [✕] 出口**(v1.2 补):dismiss=仅隐藏条,后台轮询照跑,完成仍 reload+toast;Toolbar spinner 态可点击恢复显示 strip。
- 轮询契约照 useRepoScan 判例(1.5s 首 poll/2s 固定/3 败退避 4s→8s/disposed/挂载 adopt)。**上限与收敛(builder check 裁决)**:时间基准默认 2h(覆盖 20 仓常态 60-100min);达上限后**不停止而是降频 30s 心跳直至终态**(纯异步无同步 POST 兜底,停止轮询=「完成后刷新」永不发生),strip 文案换「耗时较长,后台继续,完成后自动刷新」。
- **adopt 落地(builder check 裁决)**:batch_id 存 localStorage(键按页 kind + 用户);挂载时 GET batch/:id,running 则恢复 strip。他人/他页发起的运行不 adopt——skipped reason=运行中的仓仅显示 locked 文案(其任务可能属 Repos 单仓派遣或别人的 batch,无 batch 发现端点,不为此扩第四端点)。

### 5.3 完成态(摘要条 + 全部确认)

```
┌ alert alert-success ────────────────────────────────┐
│ ✓ 探查完成 [新草稿 12][跳过 3][失败 1]  [✕]        │
│   [▤ 仅看草稿 ◂aria-pressed]   [全部确认 (12)]      │
└─────────────────────────────────────────────────────┘
┌ 确认本次探查的全部草稿?                            ┐
│ 将确认本次探查产生的 12 条:repo-a×7 · repo-b×5     │
│ 页面其他草稿不受影响。                              │
│              [取消] [确认 12 条]                    │
└─────────────────────────────────────────────────────┘
```
- 摘要 badge 可点=过滤;「仅看草稿」chip 置 statusFilter='draft' 客户端过滤。
- 「全部确认」范围=终态 draft_ids(本页 kind);confirmDialog 默认 tone(非 danger);确认后 toast+reload;**toast 报 {confirmed, skipped} 双数**(v1.2:点击前手工 reject 会让 confirmed<按钮计数,如实报)。
- partial_failed:alert-warning,失败仓 tooltip 显后端文案,「重试失败仓库」btn-xs 只重发失败子集;全败:alert-error+「重试全部」。
- done 且 0 新草稿:隐藏「仅看草稿/全部确认」,仅摘要。
- 双会话并发:skipped reason=运行中,strip 呈现 locked 文案并 adopt 轮询。

### 5.4 RedisKeys.vue 补齐(P0 前置)

接入 useDesignsCrud(apiBase 映射 /redis-keys)+ DesignStatusCell/DraftActionsCell,对齐另两页(表列 Status/Source 已有;后端端点见 4.4)。

### 5.5 i18n / a11y / e2e

- i18n keys(designs.perceive.*,双语 parity 门禁):action / actionAll / running / runningCount / doneSummary / viewDrafts / filterDraft / confirmAll / confirmAllTitle / confirmAllText / confirmedAll / dismiss / retryFailed / failedPartial / noRepo / statusAria / deniedHint / pollGiveup / **lockedTip / allFailed / retryAll / pollSlowdown**(v1.2 补;pollSlowdown=降频「耗时较长…」文案,pollGiveup 保留给真停轮询场景)。
- e2e 定位注记(v1.2):「全部确认 (12)」等按钮名含动态计数,断言用 regex 匹配。
- a11y:strip role=status+aria-live=polite(播报一次);失败 role=alert;progress aria-hidden 文字承载数据;触发器双禁用语义照 DeniedButton 矩阵。
- e2e(aria/role 定位,无 data-testid;page.request 带 authHeaders 坑):派遣→轮询 mock→草稿出现→全部确认→confirmed;部分失败重试;RedisKeys 草稿确认。

## 6. 测试与验收

- go test:批量入队(去重/skipped 语义=all 按项目圈仓、clone-on-demand 统一)、batch 状态派生(含 partial_failed)、Result 产出回集(draft_ids 严格归属)、confirm-batch 幂等+权限+审计+图谱 touch、RedisKeys 三端点(嵌入索引副作用/项目叠加)、错误码三枚注册表同步。
- e2e:上述 5.5 三例 + RedisKeys 补齐回归。
- 用户演示验收:枚举页发起全仓探查→strip 逐仓亮绿→摘要条→仅看草稿→全部确认→图谱 DEFINES 可查;中途失败一仓→重试该仓。

## 7. 分期交付

| 期 | 内容 |
| --- | --- |
| 前置①(D6+D8) | 注册即克隆+本机仓链接(symlink/junction)+默认目录 ~/.sentia+存量回填+Windows 兼容基线(耦合最紧,不可再拆) |
| 前置②(D7,依赖①) | DataDir 设置卡+后台子树迁移+迁移进度端点 |
| 前置③(D9,独立可并行) | 配置热加载原则落地(env→settings 键)+rembed 模型下载后台槽+进度端点+设置卡进度条 |
| P0 主体 | RedisKeys 补齐(后端 4.4 三端点+前端接入);batch_id 迁移+产出回集+三端点(含续批参数)+5 码;PerceiveToolbar/StatusStrip/useDesignPerceive 三页接入;全部确认+重试失败仓;D3 口径文案;e2e |
| P1 | undo confirm(退回草稿+清图谱边);探查历史/结果摘要持久化;探查中实时草稿;并发消费者 2-3;三设计页列表接入项目过滤(可选,与批量口径对齐) |
| P2 | APIs 页纳入评估(先取 Knot 导入覆盖率数据);定时自动探查;拒绝率驱动 prompt 迭代 |

执行流程(用户定):每期独立 PR;单测(前后端)+前端 e2e+后端 coverage 门禁(仿 scvembed ≥80% 先例);subagent 审计+subagent 实施。

## 8. 风险

1. **串行时长/LLM 费用**:全仓 20 仓×3-5min(注册即克隆落地后探查时长不含 clone;仅存量回填仓首次偏慢);发起响应带 accepted 数,前端文案给预期;页面入口默认单类 kinds(省 2/3)。
2. **注册同步 clone 阻塞添加请求**:大仓/慢网在表单上等 5min——添加页给进行中反馈,超时报错文案指向网络/凭证;本机仓 symlink 即时零风险。
3. **轮询上限错配**:忘改 150 次上限会提前 gaveUp——契约显式参数化。
4. **草稿替换竞态**:UpsertDesignDraft 同键原位替换保留 ID,确认到的是较新内容——语义可接受,记录。
5. **LLM 429/超时**:消费循环无自动重试(防雪崩),单仓失败带原因,批量语义天然容忍+手动重试。
6. **批量确认放大误判**:二次确认计数 + upsert 不覆盖 confirmed + P1 undo 三层兜底。
