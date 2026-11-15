# 设计自动探查 P0 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 三个设计页可对单仓/项目全部仓发起 AI 设计探查(批量编排+轮询展示+逐条/全部确认),前置清偿注册即克隆、DataDir 设置化迁移、配置热加载与模型下载进度。

**Architecture:** 复用既有感知层(CreateReactAgent+InProcess MCP+perception_tasks 队列),新增 batch_id 编排列与三个批量端点;执行器零改动。前置三 PR(D6-D9)先清平台债,主体 PR 落功能。

**Tech Stack:** Go fiber + GORM SQLite + langchain-golang v0.14.0(不动);Vue3 + TS + daisyUI 5 + vue-i18n;Playwright + vitest。

**Spec:** docs/specs/2026-11-15-design-auto-perception-spec.md(v1.2 冻结;执行者必读,本计划从 spec 立论)

## Global Constraints

- 注释一律英文(lint 门禁 4b:中文注释会挂——SCV P1a 教训)。
- 新错误码必须注册 `internal/errcode/codes.go` + `errcode_test.go` specTable 同步 + i18n zh/en 双语,`make lint-error-codes` 4/4。
- 前端新文案全进词典,i18n 双语 parity 门禁;禁硬编码中文/英文句子。
- e2e 用 aria/role 定位,禁 data-testid;`page.request` 必须带 authHeaders(既有坑)。
- Go 测试用 `store.OpenPlain`(测试二进制无 vec0)。
- 覆盖率:新增/重构包 `go test -coverpkg=./internal/<pkg> -cover` ≥80%(scvembed 先例)。
- 路径处理一律 `filepath.Join` + `os.UserHomeDir()`,禁字面 `~/`(Windows 三端,D8)。
- 不动 agent_pipelines/B 链;执行器不改(spec D1)。
- 每任务独立提交;commit 风格 `feat(scope): ...`。

## Review Focus

1. 批次成员被启动 sweep 置 failed(崩溃残留)→ batch 派生态必须呈现 failed 可重试 — 测试进 T11。
2. confirm-batch 与逐条确认并发(同 id)→ 幂等 UPDATE `AND status='draft'`,confirmed/skipped 计数如实 — 测试进 T13。
3. 续批(重试带原 batch_id)→ GET 聚合新旧全部成员,首批草稿不丢「全部确认」入口 — 测试进 T11。
4. DataDir 迁移中目标卷满/文件被占用 → 返回 STORAGE_MIGRATION_FAILED 带原始错误,不 panic 不留半搬状态 — 测试进 T5。
5. 全仓批次选中「注册即克隆」尚未完成的仓(并发)→ 感知读侧容忍失败可重试,不传染批次 — 测试进 T12。

---

### Task 1: gitutil 链接层与超时克隆

**Files:**
- Modify: `internal/gitutil/gitutil.go`
- Test: `internal/gitutil/gitutil_test.go`

**Interfaces:**
- Produces: `func EnsureLink(dir, target string) error`(已存在且指向同 target=idempotent 返回 nil;unix symlink/Windows junction);`func CloneOrPullCtx(ctx context.Context, path, url, token string) error`(旧 `CloneOrPull` 委托 `context.Background()` 版,签名不变)。

- [ ] **Step 1: 写失败测试** — `TestEnsureLinkCreatesAndIdempotent`(tmpdir 建 target 目录,EnsureLink 后 `os.Readlink`/`filepath.EvalSymlinks` 解析回 target;二次调用 nil);`TestCloneOrPullCtxTimeout`(file:// 指向不存在路径 + 10ms 超时 ctx → 错误含 deadline)。
- [ ] **Step 2: 跑测试确认失败** — `go test ./internal/gitutil/ -run 'EnsureLink|CloneOrPullCtx' -v`,期望 undefined 报错。
- [ ] **Step 3: 实现** — unix 用 `os.Symlink`(已存在则 Readlink 比对);Windows 路径用 junction:`exec.Command("cmd", "/c", "mklink", "/J", dir, target)`(注释注明 symlink 需管理员,junction 不需要;darwin/linux 上该分支不编译或 runtime 判 GOOS)。CloneOrPullCtx=go-git 换 `PlainCloneContext`/`PullContext` 带 ctx(原 PlainClone/Pull 无 ctx 可套)。
- [ ] **Step 4: 跑测试通过** — 同 Step 2 命令,期望 PASS;`go build ./...` 过。
- [ ] **Step 5: Commit** — `git commit -m "feat(gitutil): EnsureLink (symlink/junction) + context-aware CloneOrPullCtx"`

### Task 2: repoLocalPath 链接化 + 默认目录 ~/.sentia + 存量回填

**Files:**
- Modify: `internal/server/server.go:1495-1514`(repoLocalPath)、`cmd/sentia/main.go` 与 `cmd/sentia/agent.go`(dataDir 默认值,共 3 处 `envOr("SENTIA_DATA", "./data")`)
- Test: `internal/server/repolocal_test.go`(新建)

**Interfaces:**
- Consumes: Task 1 的 `EnsureLink`。
- Produces: `repoLocalPath` 新语义——本地仓:确保 `<DataDir>/repos/<id>` 是指向原路径的链接(EnsureLink)并返回该链接路径(替换现在的原地直读;存量 LocalPath 行为同,首次触到即建链=回填);远程仓:不变(CloneOrPull 进 DataDir/repos/<id>)。

- [ ] **Step 1: 写失败测试** — `TestRepoLocalPathLocalRepoLinked`(OpenPlain 库插一条 URL=/tmp/fixture 的 repo,断言返回 `<dataDir>/repos/<id>` 且 EvalSymlinks==原路径;重复调用幂等);`TestDefaultDataDirHome`(dataDir 默认值 helper 返回 `~/.sentia`,即 `filepath.Join(home, ".sentia")`)。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run RepoLocalPath -v`。
- [ ] **Step 3: 实现** — repoLocalPath 本地分支改 EnsureLink;`--data` 默认值改 `defaultDataDir()` helper(os.UserHomeDir()+".sentia";cmd 三处共用,放 internal 或 cmd 内小函数)。注意 e2e webServer 命令链不传 --data 的行为变化——e2e 独立数据目录依赖显式 `--data web/.e2e-data`,不受默认值影响(实施时核对 playwright.config.ts)。
- [ ] **Step 4: 跑包全测** — `go test ./internal/server/ ./internal/gitutil/`,期望 PASS。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): link local repos under DataDir/repos (D6) + default data dir ~/.sentia"`

### Task 3: 注册即克隆(同步+超时)

**Files:**
- Modify: `internal/server/server.go:1166`(handleCreateRepo)、`internal/errcode/codes.go` + `errcode_test.go`、`internal/store/entities.go:1182`(KnownSettings 加 `repo.cloneTimeoutSeconds`)
- Test: `internal/server/create_repo_test.go`(新建)

**Interfaces:**
- Consumes: `CloneOrPullCtx`、`EnsureLink`。
- Produces: `REPO_CLONE_TIMEOUT` 错误码(504);settings 键 `repo.cloneTimeoutSeconds`(默认 "300")。

- [ ] **Step 1: 注册错误码+写失败测试** — `TestCreateRepoLocalLinks`(POST /repos body URL=本地 fixture 路径 → 200(现有契约返 200,非 201),DataDir/repos/<id> 为链接);`TestCreateRepoRemoteCloneTimeout`(URL=`http://127.0.0.1:1/x.git`(IsRemoteURL 认 http 为远程;file:// 会被当本地路径,勿用)+ cloneTimeoutSeconds=1 → 504 REPO_CLONE_TIMEOUT,repo 行不落库)。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run CreateRepo -v`。
- [ ] **Step 3: 实现** — handleCreateRepo:插行前,远程 URL→`CloneOrPullCtx`(超时取 settings,ctx `context.WithTimeout`);本地→EnsureLink;失败返回对应错误码(非超时 clone 失败复用既有 VALIDATION/UPSTREAM 码,实施时看 codes.go 现有最近似者,新增仅 REPO_CLONE_TIMEOUT)。
- [ ] **Step 4: 跑测+lint-error-codes** — `go test ./internal/errcode/ ./internal/server/ && make lint-error-codes`。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): synchronous clone-at-registration with timeout (D6) + REPO_CLONE_TIMEOUT"`

### Task 4: storage.dataDir 设置键 + StorageRoot 热解析

**Files:**
- Modify: `internal/store/entities.go`(KnownSettings 加 `storage.dataDir`)、`internal/server/server.go`(新增 `storageRoot()` 方法;消费点=repos(:1502)、scv home(:1160/:1751);**materials.vg 路径在 cmd/sentia/main.go:140 组装、Server 不持有——本任务把 vg 路径所有权收进 Server**:New 时从 storageRoot() 派生存字段,main.go 停止自行 Join)、`cmd/sentia/main.go:140`
- Test: `internal/server/storageroot_test.go`(新建)

**Interfaces:**
- Produces: `func (s *Server) storageRoot() string`(settings `storage.dataDir` 非空绝对路径 > 启动 DataDir;每调用读库,热);`s.graphPath` 字段+`reloadGraph()`(vg 路径变更时锁保护 Close+graph.New 重开)。embedlab-cache 非 server 消费点(cmd/embedlab 注释),不入本任务。

- [ ] **Step 1: 写失败测试** — `TestStorageRootDefaultsAndOverride`(无设置=DataDir;SetSetting("storage.dataDir","/tmp/x") → 返回 /tmp/x);`TestStorageRootHotSwap`(改设置后 repoLocalPath/scv home/材料 vg 全部落新根)。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run StorageRoot -v`。
- [ ] **Step 3: 实现** — server.go 内 `filepath.Join(s.DataDir,...)` 的四个消费点(repos/scv/embedlab-cache/materials.vg)改经 storageRoot();graph 持有 vg 句柄——加 `s.reloadGraph()`(锁保护 Close+graph.New(st, join(root,"materials.vg")))。
- [ ] **Step 4: 跑包全测** — `go test ./internal/server/`。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): storage.dataDir setting with hot storageRoot resolution (D7)"`

### Task 5: DataDir 后台迁移槽 + 两端点

**Files:**
- Create: `internal/server/storagemigrate.go`(预检+搬移+内存槽)
- Modify: `internal/server/server.go`(路由)、`internal/errcode/codes.go` + `errcode_test.go`
- Test: `internal/server/storagemigrate_test.go`

**Interfaces:**
- Consumes: Task 4 `storageRoot()`/`reloadGraph()`。
- Produces: `POST /api/settings/storage/migrate` body `{path}` → 预检(父目录存在/可写/磁盘余量/目标目录非空拒)→202 启动后台槽;预检失败 400 `STORAGE_DATADIR_INVALID`。`GET /api/settings/storage/migration` 恒 200 `{state: idle|running|done|failed, moved, total, bytes, error}`。搬移=os.Rename 快路径→跨卷(EXDEV)退逐项 copy+校验+删;完成后 SetSetting+reloadGraph;失败 500 `STORAGE_MIGRATION_FAILED` 带原始 error 字符串。同槽防重入(运行中再 POST 409 复用 LOCKED 语义或新返回 state)。

- [ ] **Step 1: 注册 2 码+写失败测试** — `TestMigrateSameVolume`(tmpdir→tmpdir2:建 repos/scv 子目录+假文件,POST migrate→轮询 GET 至 done→文件在新根、设置已写);`TestMigrateRejectsNonEmptyTarget`;`TestMigrateFailsCleanly`(目标只读 chmod → failed 态+error 非空+原文件未动)。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run Migrate -v`。
- [ ] **Step 3: 实现** — 内存槽照 scanProgress 先例(Server 字段+mutex);迁移 goroutine 逐项 `os.Rename`,errno EXDEV → copy(带 bytes 进度);清单=repos/scv/*.vg(存在才搬;vg 经 s.graphPath)。
- [ ] **Step 4: 跑测+lint-error-codes** — `go test ./internal/server/ && make lint-error-codes`。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): background storage-subtree migration with progress endpoint (D7)"`

### Task 6: Settings 通用 tab「数据目录」卡

**Files:**
- Modify: `web/src/views/settings/General.vue`(现有 settings.general 分组页)、`web/src/i18n/` 词典双侧
- Test: `web/src/views/settings/__tests__/` (vitest)

**Interfaces:**
- Consumes: Task 5 两端点;`--data`/env 覆盖时后端在 GET settings 里带 `storage.dataDirLocked: true`(实施:settings list 响应加派生字段)。
- Produces: DataDir 卡=当前路径只读+locked 时说明文案;「修改」开向导 modal(输入路径→确认→POST migrate→2s 轮询 GET 至终态;done=toast+刷新卡;failed=alert+error 文案)。

- [ ] **Step 1: 写失败测试** — 组件测试:locked 态无修改按钮+说明文案;向导流(mock http:POST→poll done→emit reload)。
- [ ] **Step 2: 确认失败** — `cd web && npx vitest run settings`。
- [ ] **Step 3: 实现** — daisyUI card+modal 判例;进度 determinate(moved/total)+bytes;i18n key 前缀 `settings.storage.*`(双语 parity)。
- [ ] **Step 4: 跑测+parity** — `npx vitest run`;词典 parity 靠 e2e i18n.spec.ts(无独立脚本)。
- [ ] **Step 5: Commit** — `git commit -m "feat(web): data directory card with migration wizard (D7)"`

### Task 7: 周期感知循环 + settings 热键

**Files:**
- Modify: `internal/store/entities.go`(KnownSettings 加 `repo.senseIntervalMinutes`,默认 "0"=关)、`internal/server/server.go`(新增周期循环 goroutine)、`web/src/views/settings/General.vue`(手写「周期感知间隔」卡,无自动机制)
- Test: `internal/server/sense_interval_test.go`

**Interfaces:**
- Produces: `senseInterval(st) time.Duration`(settings 键热读,0=禁用);Server 启动一个循环 goroutine:每轮重读间隔→对全部仓 `SenseRepo(id, false, "")`(HEAD-skip 已有);间隔变更下一轮生效。审计注:当前代码**无** SENTIA_REPO_SENSE_INTERVAL env 与周期循环(审计核实),本任务新建,spec D9 的「env 迁移」不适用。

- [ ] **Step 1: 写失败测试** — `TestSenseIntervalResolver`(settings 0→禁用;"5"→5min;改值即变);`TestSenseLoopSkipsUnchanged`(fake store 断言 SenseRepo 被调且 HEAD 未变仓走 skip——以可注入 seam 断言,不起真 ticker)。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run SenseInterval -v`。
- [ ] **Step 3: 实现** — 循环体 resolver 化可测;General.vue 加数字输入卡(分钟,0=关)+i18n 双语。
- [ ] **Step 4: 跑包全测+vitest** — `go test ./internal/server/ && cd web && npx vitest run settings`。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): periodic repo sense loop on hot settings key (D9)"`

### Task 8: rembed 模型下载后台槽 + 进度端点

**Files:**
- Create: `internal/server/modeldownload.go`(后台槽+进度)
- Modify: `internal/embed/rembed.go`(Load 加可选进度回调/或预下载函数)、settings PUT 处(检测 embed provider 切 rembed/模型 ref 变化→触发)
- Test: `internal/server/modeldownload_test.go`

**Interfaces:**
- Produces: `GET /api/settings/embed-model` 恒 200 `{state: idle|downloading|done|failed, percent?, bytes, total?, model, error?}`;下载完成→`st.SetEmbedder(NewRembed(ref,...))` 原子换入;下载期间向量任务沿用旧 provider。rembed 库若暴露进度 option 用之;否则自家 `DownloadToCache(ref, dir, progressFn)` 预下权重再 Load(实现期定,注释记录选择)。
- Consumes: `store.SetEmbedder`、`NewRembed`。

- [ ] **Step 1: 写失败测试** — `TestModelDownloadLifecycle`(seam 注入 fake downloadFn:downloading→done→embedder 已换(版本域 rembed:ref));`TestModelDownloadFailureKeepsOld`(failed→SetEmbedder 未调)。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run ModelDownload -v`。
- [ ] **Step 3: 实现** — 槽结构照 Task 5;startRunField seam 供测试注入(scvembed 判例)。
- [ ] **Step 4: 跑包全测** — `go test ./internal/server/ ./internal/embed/`。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): background rembed model download with progress endpoint (D9)"`

### Task 9: Settings 模型卡进度条

**Files:**
- Modify: `web/src/views/settings/`(嵌入设置所在卡)、词典双侧
- Test: 对应 vitest

**Interfaces:**
- Consumes: Task 8 端点;轮询=PUT 切换后即起 2s、终态停。

- [ ] **Step 1: 写失败测试** — downloading 显 progress(有 total=determinate percent;无=indeterminate+bytes);done→toast;failed→alert+重试按钮。
- [ ] **Step 2: 确认失败** — vitest。
- [ ] **Step 3: 实现** — role=status aria-live=polite;i18n `settings.embedModel.*`。
- [ ] **Step 4: 跑测** — vitest 全绿。
- [ ] **Step 5: Commit** — `git commit -m "feat(web): embed model download progress card (D9)"`

### Task 10: RedisKeys 后端三端点

**Files:**
- Modify: `internal/server/server.go`(路由 :394-396 区)、`internal/store/entities.go`(redis CRUD 若缺 Update)
- Test: `internal/server/rediskeys_endpoints_test.go`

**Interfaces:**
- Produces: `PUT /api/redis-keys/:id`(全量替换,同步 IndexEntity)、`POST /api/redis-keys/:id/confirm`(draft→confirmed+touchGraph DEFINES,同 handleConfirmDesign 同构)、`POST /api/redis-keys/:id/reject`(硬删+RemoveIndex);均 entity:write+项目叠加校验(对齐 generic design 路由先例)。

- [ ] **Step 1: 写失败测试** — upsert 后 confirm→status confirmed+图谱有 DEFINES 边;reject→行删+索引删;无权限 403;非 draft confirm 幂等跳过。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run RedisKeys -v`。
- [ ] **Step 3: 实现** — handler 委托既有 store 函数,补齐缺的 Update;审计 action=`design.confirm/reject`。
- [ ] **Step 4: 跑包全测** — `go test ./internal/server/`。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): redis-keys edit/confirm/reject endpoints with index+graph sync (D5)"`

### Task 11: batch 编排存储层 + draft id 回集

**Files:**
- Modify: `internal/model/types.go`(PerceptionTask 加 BatchID)、`internal/store/perception.go`、`internal/perception/queue.go`(**run 契约改造:consumer run 函数从 `error` 改返回 `(resultJSON string, err error)`,FinishPerception 落库——现成功时 Result 恒空串**）、`internal/perception/middleware.go`（rec 扩展）、`internal/perception/agent.go`（RunPerception 返回 drafts 摘要）、`internal/server/mcpserver.go`（design_upsert_draft 响应加 id）
- Test: `internal/store/perception_batch_test.go`、`internal/perception/draftsink_test.go`

**Interfaces:**
- Produces:
  - `EnqueuePerceptionBatch(repoIDs []int64, kinds []string, batchID int64) (newBatchID int64, accepted []int64, skipped []SkipReason, err error)`(batchID>0=续批;单事务逐仓 INSERT..WHERE NOT EXISTS,同仓 queued/running 跳过 reason="running")。
  - `BatchView(batchID int64)` → `{State, Total, ByState, Repos []RepoView{RepoID,Name,Status,TaskID,Drafts map[string]int, DraftIDs map[string][]int64, Error}}`(draft_ids 源=各 task ResultJSON `drafts` 字段,**解析防御:失败 task 的 Result 是纯文本非 JSON,unmarshal 失败按无 drafts 处理**;响应时过滤仍 status='draft')。
  - `UpsertDesignDraft` 返回值扩为 `(id int64, outcome string, err error)`(调用方同步改:mcpserver.go 三处 kind 分支+store/designs_test.go+server/designs_test.go 断言)。
  - rec(perception/middleware.go,非 agent.go)经 WrapToolCall 拿 ToolMessage——工具名带 `sentia_sentia_` 前缀,匹配用后缀 contains `design_upsert_draft`;mcpUpsertResult 现仅返 action,扩为 `{action, kind, id}`;RunPerception 返回值带 `"drafts":{"enum":[ids]}` 并经新 run 契约落 Result。

- [ ] **Step 1: 写失败测试** — 续批聚合(批1 两仓,重试一仓带原 id→BatchView total=2 含旧成员);sweep 后成员 failed→派生态 partial_failed;draft_ids 过滤(confirmed 的 id 不出现);UpsertDesignDraft 返回 id。
- [ ] **Step 2: 确认失败** — `go test ./internal/store/ ./internal/perception/ -run Batch -v`。
- [ ] **Step 3: 实现** — AutoMigrate HasColumn 守卫加列(plans 分片先例);ResultJSON 回集按 Interfaces 三点。
- [ ] **Step 4: 跑包全测** — `go test ./internal/store/ ./internal/perception/ ./internal/server/`。
- [ ] **Step 5: Commit** — `git commit -m "feat(perception): batch_id orchestration, append-retry aggregation, strict draft-id attribution"`

### Task 12: perceive-batch 两端点

**Files:**
- Modify: `internal/server/server.go`(路由+两 handler)、`internal/errcode` 两码
- Test: `internal/server/perceive_batch_test.go`

**Interfaces:**
- Consumes: Task 11 `EnqueuePerceptionBatch`/`BatchView`;`ListRepos`。
- Produces: `POST /api/perceive-batch` body `{repo_ids?, all?, project_id?, kinds, batch_id?}`(entity:write+项目叠加逐仓预检,无权限 skipped reason="forbidden";all=项目圈定,无 project_id=实例全部仓)→202 `{batch_id, accepted, skipped}`;全空 →400 `PERCEPTION_BATCH_EMPTY`。`GET /api/perception/batch/:id` 登录即可→BatchView 序列化;无此批 404 `PERCEPTION_BATCH_NOT_FOUND`。审计 action=`perception.batch`。

- [ ] **Step 1: 注册 2 码+写失败测试** — 单仓批(round-trip enqueue→view);all 按项目圈;权限 skipped;Review Focus 5:批内含「克隆未完成仓」→该仓 task 正常排队(不预检磁盘,clone-on-demand 语义)。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run PerceiveBatch -v`。
- [ ] **Step 3: 实现** — handler 编排,复用 handlePerceiveRepo 的 kinds 校验。
- [ ] **Step 4: 跑测+lint-error-codes** — `go test ./internal/server/ && make lint-error-codes`。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): perceive-batch dispatch + aggregate status endpoints"`

### Task 13: designs/confirm-batch

**Files:**
- Modify: `internal/server/server.go`、`internal/errcode` 一码
- Test: `internal/server/confirm_batch_test.go`

**Interfaces:**
- Produces: `POST /api/designs/confirm-batch` body `{items:[{kind, ids}]}`(kind∈enum|database|redis_key)→单事务批量 `UPDATE..SET status='confirmed' WHERE id IN(..) AND status='draft'`→`{confirmed, skipped}`;空列表 400 `DESIGN_CONFIRM_BATCH_EMPTY`;逐 item 项目叠加校验;成功后一次 touchGraph;审计逐 item `design.confirm`+汇总 `design.confirm_batch`。

- [ ] **Step 1: 注册 1 码+写失败测试** — Review Focus 2:批量+并发单条确认同 id→计数一致;图谱边齐;跨项目 id 403。
- [ ] **Step 2: 确认失败** — `go test ./internal/server/ -run ConfirmBatch -v`。
- [ ] **Step 3: 实现** — 事务包批量 UPDATE+rows affected 分 confirmed/skipped。
- [ ] **Step 4: 跑测+lint-error-codes**。
- [ ] **Step 5: Commit** — `git commit -m "feat(server): idempotent batch design confirmation with graph+audit"`

### Task 14: useDesignPerceive composable

**Files:**
- Create: `web/src/views/designs/useDesignPerceive.ts`
- Test: `web/src/views/designs/__tests__/useDesignPerceive.spec.ts`

**Interfaces:**
- Produces: `useDesignPerceive(kind: 'enum'|'database'|'redis_key', apiBase: string)` → `{ repos, reposLoading, dispatch(repoIds|'all'), retryFailed(), confirmAll(), phase, perRepo, summary, stripVisible, dismissStrip(), restoreStrip() }`。内部:GET /repos 拉清单+权限;POST perceive-batch;轮询(1.5s 首 poll/2s/3 败退避 4s→8s/时间上限 2h→降频 30s 心跳不停止);localStorage 键 `perceive.batch.<kind>` 存 batch_id,挂载 adopt(GET 至终态则清);confirmAll=终态 draft_ids[kind]→confirm-batch→返回 {confirmed,skipped};retryFailed=失败 repo_ids+原 batch_id 续批。dismiss=仅隐藏。

- [ ] **Step 1: 写失败测试** — vitest+fake timers:dispatch→poll running→done(0 草稿态);partial→retryFailed 带 batch_id;gaveUp 降频;adopt 恢复;dismiss 后轮询继续。
- [ ] **Step 2: 确认失败** — `npx vitest run useDesignPerceive`。
- [ ] **Step 3: 实现** — 轮询骨架抄 useRepoScan.ts(参数化上限与降频);HTTP 走既有 api client。
- [ ] **Step 4: 跑测** — vitest 绿。
- [ ] **Step 5: Commit** — `git commit -m "feat(web): useDesignPerceive state machine (dispatch/poll/retry/confirmAll)"`

### Task 15: PerceiveToolbar + PerceiveStatusStrip + 三页接入 + RedisKeys 草稿 UI

**Files:**
- Create: `web/src/views/designs/PerceiveToolbar.vue`、`PerceiveStatusStrip.vue`
- Modify: `web/src/views/EnumDesigns.vue`、`DatabaseDesigns.vue`、`RedisKeys.vue`(后者接 useDesignsCrud+DesignStatusCell+DraftActionsCell,apiBase=/redis-keys)
- Test: 两组件 vitest + 页面冒烟

**Interfaces:**
- Consumes: Task 14 全量;`DataTable` #toolbar slot;`DeniedButton`/`confirmDialog`/`FeedbackHost` 判例。
- Produces: Toolbar(props: repos/count/phase;emit dispatch)——dropdown「项目内全部仓库 (N)」/「全部仓库 (N)」随项目上下文+逐仓列表;Strip(props: perRepo/summary/phase)——每仓 badge+总进度+新草稿计数+dismiss;摘要条=alert-success/warning/error+可点 badge 过滤+「仅看草稿」aria-pressed chip+「全部确认 (N)」(confirmDialog 默认 tone,按仓枚举计数+「页面其他草稿不受影响」)+「重试失败仓库」/「重试全部」;失败 tooltip=后端文案。

- [ ] **Step 1: 写失败测试** — 组件测试三态+摘要交互;RedisKeys 页测试=useDesignsCrud 同构(EnumDesigns 既有 spec 抄参数)。
- [ ] **Step 2: 确认失败** — vitest。
- [ ] **Step 3: 实现** — 组件+三页接线;role=status/alert、aria-live=polite;动态计数按钮 e2e 靠 regex(注释注明)。
- [ ] **Step 4: 跑测+类型+构建** — `npx vitest run && npm run build`。
- [ ] **Step 5: Commit** — `git commit -m "feat(web): perceive toolbar/status strip on three design pages + redis-keys draft UI"`

### Task 16: i18n 全量 + e2e + coverage 门禁

**Files:**
- Modify: 词典双侧、`web/e2e/`(新 spec 文件)、Makefile(coverage target 若无)
- Test: e2e 4 例

**Interfaces:**
- Consumes: 全部前任务。
- Produces: i18n keys `designs.perceive.*`(spec §5.5 全清单含 lockedTip/allFailed/retryAll/pollSlowdown);e2e:①派遣(mock 感知任务产草稿)→strip→全部确认→confirmed;②partial_failed→重试失败仓;③RedisKeys 草稿确认/拒绝;④DataDir 卡 locked 只读态。coverage:`go test ./internal/... -coverpkg=./internal/perception,./internal/gitutil -cover` 报告 ≥80%(storagemigrate/modeldownload 一并)。

- [ ] **Step 1: 词典双侧补齐;parity 由 e2e i18n.spec.ts 承担(仓库无 i18n:check 脚本,勿引用)。**
- [ ] **Step 2: 写 4 例 e2e(aria/role+authHeaders;批量感知 mock 走 page.route stub `GET /api/perception/batch/:id` 响应序列,先例=perception.spec.ts:82;不直插库——e2e 只有 HTTP 面)。**
- [ ] **Step 3: 跑 `cd web && npm run test:e2e`,全绿且既有 131 例不破。**
- [ ] **Step 4: 跑 Go 全测+coverage(`go test ./internal/... -coverpkg=./internal/perception,./internal/gitutil,./internal/server -cover`,storagemigrate/modeldownload 在 internal/server 故必须含)+lint-error-codes+`go build ./...`+`go vet ./...`。**
- [ ] **Step 5: Commit** — `git commit -m "test: i18n parity, e2e coverage for design auto-perception, coverage gate"`
