# Plan: SCV P1a 扫描体验闭环（后端+前端+测试）

Spec（binding authority）: `docs/specs/2026-11-14-scv-scan-frontend-plan-spec.md`
分支: `feat/scv-p1a-scan-experience`（P0 已提交 02403cf）

## Global Constraints（每个任务都受约束）

- 注释一律英文；错误串不得中文；不得裸 `fiber.Map{"error"}`（lint-error-codes 四查）。
- i18n 新词条 zh-CN.ts 与 en-US.ts 成对（i18n.spec 强制双侧 key 集合一致）。
- 用户可见命名禁「知识库」三字（用「结构图/代码档案/感知索引」）；用户层禁「降级」字样（用"未生成/部分能力未产出"）。
- 不新增页面/菜单/按钮入口；一切并入 Repos.vue 既有交互与既有 dropdown。
- e2e 默认路径不得依赖本机 `~/.scv` 或 `<DataDir>/scv`（无引擎=静默降级是默认路径）。
- `go test ./...` 全绿 + `make lint-error-codes` 4/4 + `gofmt -l` 干净是每个后端任务的退出条件；前端任务加 `cd web && bun run build`（或 npm run build）与既有单测绿。
- 时间文案禁"1–2 分钟"绝对值。
- 提交信息英文 conventional commits；每任务完成后提交。

## Task 1（后端·主干手术）: 部分成功 + skip/HEAD 联动重构

修 P0 死锁缺陷（spec §0）并改 API 为部分成功（spec §1.1）。

改动：
1. `internal/server/server.go` `runScvStructure`：失败不再返回 `{"error": err}`，改为返回 `{"available":true,"state":"failed","error":{"code":"SCV_...","message":"..."}}`。code 从 `errcode.CodeOf(err)` 取；message 用 `err.Error()` 但**必须剥除 stderr 尾巴的多行内容**（截 300 字符单行化，防 JSON 噪音）——实现一个 `scvErrorDetail(err) map[string]any` 辅助。
2. `SenseRepo`：
   - 外层 skip 命中时（repoSenseSkip true）不再短路 return，改为：跳过 native 段（walk/KBDocs/IndexEntity），**仍调用 runScvStructure**，返回 `{"files": <现有索引文件数>, "head": head, "incremental": true, "skipped": true, "scv": <scvStats>}`。
   - native 链成功即 `_ = s.St.UpdateRepoHead(repoID, head)`（回到 scv 步骤之前的时序：HEAD 回写不再以 SCV 成败为条件，但仍在 scv 步骤之后执行——顺序：native 落库 → scv → UpdateRepoHead → return）。
   - scv 失败不再 `return nil, err`；stats["scv"] 携带错误结构，函数恒返回 nil error（除 native 段错误）。
3. `internal/server/agent.go` SCV 失败分支：由于 SenseRepo 不再返回 SCV 错误，agent.go 的 SenseRepo 错误处理回归 INTERNAL_ERROR wrap（删除 SCV 相关注释与 passthrough 分支中已无意义的部分——保留 CodeOf passthrough 用于 store sentinels，但加注释：SCV 失败现在内嵌在 sensed["scv"] 里，pipeline 只消费 head+files，不读图；未来消费图须检查 scv.error）。agent 侧对 `sensed["scv"]` 的 error 结构 log 一行（`log.Printf("agent: scv structure failed for repo %d: %v", ...)`）后继续。
4. `handleScanRepo`/`handleGenKB`：保留 CodeOf passthrough（native 错误仍可能带 store sentinel），但 SCV 码不再从这两个 handler 出现——不改逻辑，只更新注释。
5. 测试 `internal/server/` 新增/更新（参考 perceive_test.go 的测试基建）：
   - skip 命中（LastHead==head 且有文件索引）时 scv stub 仍被调用（用 scvrun stub 二进制或注入 fake Runner——Server.scv 是具体类型指针，测试可用真实 scvrun.Runner 指向 stub 脚本，模式抄 internal/scvrun/scvrun_test.go 的 stubScript）。
   - SCV 失败时 POST /repos/:id/scan 返回 200 且 body.scv.state=="failed"、body.scv.error.code=="SCV_ENV_INCOMPLETE"（stub 退出 9）。
   - HEAD 回写：native 成功+scv 失败后 repo.LastHead 已更新（断言 store 状态）。
   - 既有 perceive_test.go/errcode_wiring_test.go 回归。

验收：spec §1.1 全部生效；`go test ./...` 绿；lint 4/4。

## Task 2（后端）: scvrun.LockHeld + 进度端点

1. `internal/scvrun/scvrun.go` 新增 `func (r *Runner) LockHeld(project string) bool`：对 `<Home>/analysis/<project>/.scv-lock` 打开并 `syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)`，成功=拿到（立即 Unlock+Close 返回 false），EWOULDBLOCK=被持（true），文件不存在=false。darwin/linux 构建（与现有 Setpgid 同平台假设）。附单测：持锁进程存在时 true（用子进程或同进程双 fd 持锁验证）。
2. `internal/server/server.go`：
   - Server 加 `scanMu sync.Mutex` + `scanProg map[int64]*scanProgress`（scanProgress: State string `json:"state"`, Stage string `json:"stage,omitempty"`, Stages []string `json:"stages,omitempty"`, StartedAt time.Time `json:"started_at,omitempty"`, Force bool `json:"force,omitempty"`, Head string `json:"head,omitempty"`, JobID string `json:"job_id,omitempty"`, Degraded []string `json:"degraded,omitempty"`, Err *scanErr `json:"error,omitempty"`）。
   - SenseRepo 进入时写 running（stage "cloning"→"indexing"→"docs"→scv 各 stage 透传）；runScvStructure 的 onEvent 参数接上：`job.Event` 中 `Type=="stage_started"` 时更新 Stage=ev.Stage、append Stages；`Type=="degraded"` append Degraded；结束写终态（done/skipped/failed）后保留（下一次该 repo 扫描开始时清除）。native 段错误也写 failed。
   - 路由 `api.Get("/repos/:id/scan/progress", s.handleScanProgress)`：登录读侧（与 /repos/:id/kb 同级权限——查现有 handler 用的 require 或 GET 门禁惯例，对齐之）；逻辑：map 有→返回；无→若 s.scv 可用且 `LockHeld(fmt.Sprintf("r%d", id))` → `{"state":"running","source":"engine"}`；否则 `{"state":"idle"}`。恒 200。
   - 新增 handleScanProgress 测试：running 期间 GET 返回 running+stage；结束后返回终态；无任务返回 idle；孤儿 flock（手工持锁文件）返回 running。

验收：spec §1.2 全部；go test 绿；lint 4/4。

## Task 3（后端）: D-2 列表四态 + D-3 structure 端点 + 第 8 码

1. `internal/codeprofile/codeprofile.go` 新增 `func Status(scvHome string, repoID int64, head string) string`：返回 `unavailable|none|fresh|stale`——判定顺序：`~/.scv` 布局无 structure.vg 时区分：引擎不可用如何得知？Runner.Available 在 server 侧判断——Status 只管磁盘：vg 不存在→"none"；存在→读 `<dir>/.scv_metadata.json` 的 `last_analyzed_commit`（小 JSON，容忍解析失败→stale）；head!="" 且 commit==head→"fresh"；否则 "stale"。"unavailable" 由 server 侧（Runner nil/!Available）覆盖。head=="" 且 vg 存在→"fresh"（弱语义）。附单测。
2. `internal/model/types.go` Repo 加 `StructureStatus string \`json:"structure_status,omitempty" gorm:"-"\``（FileCount 同款先例 L164-166）；`handleRepos` 循环填充：`s.scv` 不可用→"unavailable"（省略？不——三态都填，前端 badge 靠它）；可用→codeprofile.Status。
3. 路由 `api.Get("/repos/:id/structure", s.handleRepoStructure)`（feature:read 同 kb）：调 `codeprofile.Load`→未建 `errcode.Fail(c, errcode.SCV_GRAPH_NOT_FOUND)`（sentinel 已绑）；解析失败→`errcode.Fail(c, errcode.SCV_GRAPH_UNREADABLE, err)`；成功返回 `{summary:{nodes,edges}, stale, head, analyzed_commit, nodes:[{key,label,name}], edges:[{src,dst,label}]}`，`?label=` 过滤 edges。nodes/edges 全量（vectra Graph 遍历 API 自查：NodeByKey/Nodes 枚举方法需读 vectra 源确认——用 g.Nodes() 或 Cypher `MATCH (n) RETURN n`；以 vectra v0.14.4 实际 API 为准）。
4. `internal/errcode/codes.go` 注册 `SCV_GRAPH_UNREADABLE Code = "SCV_GRAPH_UNREADABLE"` 502 模板 `"SCV structure graph unreadable (engine/version skew): {err}"`；errcode_test specTable +1=61；i18n 两词典 `err.SCV_GRAPH_UNREADABLE`：zh「结构图数据无法读取（引擎版本可能不匹配），请重扫或检查 SCV 安装」/ en `"Structure graph unreadable (engine version skew); rescan or check the SCV install"`。
5. 测试：handleRepoStructure 三态（未建 404 码/坏文件 502 码/正常 200 含过滤）；handleRepos 填充四态。

验收：spec §1.4；go test 绿；lint 4/4。

## Task 4（前端）: 默认 force:false + 强制重建 dropdown

`web/src/views/Repos.vue`：
1. scan 调用 L366 附近 `{ force: true }` → `{ force: false }`。
2. 「更多 ▾」dropdown（既有菜单）新增菜单项「强制重建」（i18n `scv.forceAction`），置于 AI 感知项之前；点击弹既有 confirmDialog（danger）文案 `scv.forceConfirmTitle`/`scv.forceConfirm`（参数 {name}）；确认后走既有 scan 路径 force:true。
3. i18n 两词典加 `scv.forceAction/forceConfirmTitle/forceConfirm`（zh/en 成对；文案见 spec §5 术语）。
4. 验收：手动单测/类型检查通过；`bun run build` 绿；既有 e2e scan 相关断言不回归（默认 force 变化会影响依赖 force 行为的用例——跑 web e2e 里 repos 相关 spec 确认，必要时更新断言）。

## Task 5（前端）: ScanStatusInline + useRepoScan + 轮询/adopt + 重试矩阵

依赖 Task 1-3 的响应形状（已提交在分支上，读码为准）。
1. 新建 `web/src/ui/ScanStatusInline.vue`（从 Repos.vue L104-115 状态槽提取）+ `web/src/ui/useRepoScan.ts`（per-repo Map 状态机，模式对齐既有 perceive 轮询 L383-502：POST 后 1.5s 未返回才首 poll、GET /repos/:id/scan/progress 2s 固定、连续 3 失败退避 4s→8s、150 次上限、disposed 哨兵、POST 响应为唯一事实源、页面加载对可见行 _silent adopt）。
2. Repos.vue 行内状态槽换 ScanStatusInline：StagePills（checking→preparing→perceive→finalizing，docgen 阶段 generating 追加）+ 确定式 progress（阶段 i/n）+ useLongTask hint 阶梯（>10s「任务较大，可能需要数分钟」替换现 slowHint 文案中"1–2 分钟"）+ >60s 第二档带 stage。
3. 终态呈现（spec §2 分寸）：done 成功 toast（既有）+行内摘要含 scv.state；skipped 中性（badge-ghost+强制重建 ghost 链接，绝不用警示色）；available:false 完成摘要留 muted「结构图未生成（SCV 引擎未安装）…」；degraded[] warning toast+badge；scv.error 部分成功：成功 toast 照发+行内 text-error 摘要+按码重试按钮（矩阵 spec §3：SCV_ENV_INCOMPLETE→「查看环境问题」跳 /settings/probes 无重试；SCV_RUN_LOCKED→lockedWait 文案 adopt；SCV_CANCELLED→info 级重新发起；其余→重试）+附注「文件索引与感知 KB 已更新」。
4. 结构图 badge：行尾 `repo-structure-badge-{id}`（structure_status 字段 Task 3 已给）：fresh→badge-success「结构图」tooltip(nodes/edges 可后补)、stale→badge-warning tooltip、none/unavailable→不渲染。
5. i18n `scv.*` 全量词条（spec §5 清单：stage{5}/stageCount/resultDone/resultDoneNoGraph/degradedEngineNote/degradedPartialToast/skippedToast/resultSkipped/badgeGraph/badgeSkipped/badgeDegraded/retry/retryForce/goEnv/viewGraph/lockedWait/netUnknown/pollGiveup/partialNote「文件索引与感知 KB 已更新，仅结构图未生成」/cancelRerun）+ `graph.*`（stateFresh/stateStale/stateNone 供 badge tooltip）。zh/en 成对。
6. data-testid 清单（spec §5）：repo-scan-{id}/repo-scan-force-{id}/repo-scan-status-{id}(data-state)/repo-scan-stage-{id}-{stage}/repo-scan-error-{id}(data-code)/repo-scan-retry-{id}|retry-force|retry-env/repo-structure-badge-{id}。
7. 验收：`bun run build` 绿；组件单测（如有 vitest 组件测试先例则加最小状态机测试，无则跳过不强造）；手动冒烟可用（serve 模式）。

## Task 6（测试）: e2e 补齐

`web/e2e/`（Playwright，注意 memory：page.request 需 authHeaders）：
1. 默认降级路径回归：无 scv 环境（e2e webServer 数据目录天然无）——scan 成功、响应含 scv.available:false、行内完成摘要出现「结构图未生成（SCV 引擎未安装）」muted 行、无 error toast。
2. progress 端点：scan 进行中（用大仓或人为延迟不可靠——改测端点直接语义：无任务 GET → {"state":"idle"} 恒 200）。
3. force dropdown：强制重建菜单项存在+confirm 弹窗+确认后发起（断言请求体 force:true，可 intercept）。
4. skipped 呈现断言非 [role=alert]。
5. 门控用例（env `E2E_SCV=1` 才跑）：装 scv stub（测试内生成 shell stub 到临时目录+SENTIA_SCV_BIN env 给 webServer?——webServer env 传递受限，则改为：门控用例直接对 progress/scan 的 scv 段形状断言用 fixture mock——若不可行，记录为 P1b 缓期并在 ledger 注明，不强造）。
验收：`cd web && bun run e2e`（或既有命令，读 package.json）默认路径全绿。

## 顺序与依赖

T1 → T2 → T3（同文件串行）；T4 依赖 T1（force:false 语义成立）；T5 依赖 T1-T3（响应形状）；T6 最后。全程无并行 implementer。
