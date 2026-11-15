# AI 感知与设计物料 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Sentia 成为 AI 可感知平台——内嵌 MCP server（外部 AI 与内置感知 agent 共用工具）、repo 代码浏览（Shiki 高亮）、枚举/数据库设计物料实体、感知派遣产草稿+人工确认。

**Architecture:** fiber 同进程挂 `/mcp`（mark3labs/mcp-go，HTTP 面 Bearer 鉴权 + InProcess 面供感知 agent 直连）；感知循环 = langchain-golang `prebuilt.CreateReactAgent`（ChatModel 吃 Settings 大模型配置）+ `partners/mcp` InProcess 工具 + middleware 事件记录；设计物料独立实体（EnumDesign/DatabaseDesign），redis_keys 加列承载草稿语义；文件读取单一真源 `internal/sense` reader。

**Tech Stack:** Go 1.27 + Fiber v2 + GORM/SQLite；`github.com/projanvil/langchain-golang`（remote tag ≥v0.13.0）、`github.com/mark3labs/mcp-go`（langchain-golang 依赖树内）；Vue 3 + daisyUI 5 + Shiki + vue-i18n + Playwright。

**Spec:** `docs/specs/2026-11-11-ai-perception-and-design-materials-spec.md`（D1–D4 决策已拍板，实施前必读）

## Global Constraints

- go.mod **零 replace**，全部 remote URL；langchain-golang = `github.com/projanvil/langchain-golang`（latest v0.13.0 已验证可解析）。
- MCP server 用 **mark3labs/mcp-go**（与 partners/mcp 同源），同一实例双面：HTTP `/mcp`（Bearer session）+ InProcess。
- 文件读取单一真源：UI API 与 MCP `repo_read_file` 共用 `internal/sense` 的 reader。
- UI file API：全文件，1MB 上限，超出 truncated；MCP 工具：行窗口，默认 500 行、单次上限 2000 行。
- 路径安全：根限定 + `..`/绝对路径/symlink 逃逸拒绝；二进制检测（NUL 字节）拒绝。
- `redis_keys` AutoMigrate 加列 `Status`/`Source`，存量回填 `confirmed`/`manual`；加唯一索引前先查存量重，有重则退化为查询式 upsert。
- upsert 语义：自然键 enum=(RepoID,Code)、database=(RepoID,Name)、redis_key=(RepoID,KeyPattern)；同键 draft 原位替换；同键 confirmed 跳过（返回 `skipped_confirmed`）；拒绝=硬删，下轮可重提。
- `perception_tasks` 独立表 + 单语句条件 UPDATE 认领；同 repo 运行中感知再派 → 409。
- RBAC：读=登录即可；写（CRUD/confirm/perceive/MCP 写工具）=`entity:write`（含项目叠加限定）；审计动作 `mcp.tool`/`design.confirm`/`design.reject`/`repo.perceive`。
- 菜单 label 英文基准（Enum Designs / Database Designs）+ vue-i18n 双语字典 + labels 双语化机制。
- 提交纪律：每任务一 commit， conventional commits（feat/test/chore），中文描述与仓内风格一致。

## Review Focus

1. **路径逃逸**（`..`、绝对路径、symlink 指向根外）→ 必须拒绝，不能读到 repo 根外文件。测试钉在 Task 1。
2. **二进制文件**（NUL 字节/图片扩展名）→ UI API 与 MCP 工具都返回明确错误，不能把乱码灌给模型。测试钉在 Task 1。
3. **confirmed 覆盖**：感知重跑不得覆盖人工 confirmed 行。测试钉在 Task 5（upsert 幂等）。
4. **MCP 未授权访问**：无/错 token 调 `/mcp` 必须 401，工具不可枚举。测试钉在 Task 2。
5. **感知重复派遣**：同 repo queued/running 期间再派 → 409，不产生第二个任务。测试钉在 Task 8。

---

### Task 1 (C0): 文件读取器 `internal/sense/fileread.go`

**Files:**
- Create: `internal/sense/fileread.go`
- Test: `internal/sense/fileread_test.go`

**Interfaces:**
- Produces:
  - `type FileContent struct { Path, Content, Language string; Size int64; Truncated bool; TotalLines, Offset, Limit int }`
  - `type LineWindow struct { Offset, Limit int }`（零值 = 全文件模式）
  - `func ReadRepoFile(root, relPath string, win LineWindow) (FileContent, error)`
  - `func DetectLanguage(ext string) string`（白名单：go/ts/tsx/vue/sql/yaml/yml/json/md/java/py/rs/sh/js/css/html/xml/proto/toml，未知返回 ""）
  - 哨兵错误：`ErrTraversal`、`ErrBinary`、`ErrTooLarge`（>10MB 直接拒绝，1MB–10MB 全文件模式返回 truncated）

- [ ] **Step 1: 写失败测试** — `TestReadRepoFileTraversal`（`../escape`、`/etc/passwd`、`sub/../../out` 均 ErrTraversal）；`TestReadRepoFileBinary`（含 NUL 字节文件 → ErrBinary）；`TestReadRepoFileFullMode`（正常文本 → Content 全量、Language="go"）；`TestReadRepoFileTruncate`（1.5MB 文本 → Truncated=true 且 len(Content)≤1MB）；`TestReadRepoFileWindow`（60 行文件，win{Offset:10, Limit:20} → 返回第 11–30 行、TotalLines=60）；`TestReadRepoFileSymlinkEscape`（root 内 symlink 指向 root 外 → ErrTraversal）；`TestDetectLanguage`（表驱动）
- [ ] **Step 2: 跑测试确认失败** — `go test ./internal/sense/ -run 'ReadRepoFile|DetectLanguage' -v`，期望编译失败（函数未定义）
- [ ] **Step 3: 实现** — `filepath.Clean` + `filepath.IsAbs` 前置拒绝；拼接后 `filepath.EvalSymlinks` 校验结果仍在 root 内；读前 8KB 探 NUL 判二进制；行窗口模式按 `\n` 切分计数，窗口结果带行号语义数据（Content 仅含窗口行）
- [ ] **Step 4: 跑测试确认通过** — 同 Step 2 命令，期望 PASS
- [ ] **Step 5: Commit** — `git add internal/sense/fileread.go internal/sense/fileread_test.go && git commit -m "feat(sense): repo 文件读取器——穿越/二进制防护、1MB 截断、行窗口、语言映射"`

### Task 2 (C0): MCP server 骨架 `internal/server/mcpserver.go`

**Files:**
- Create: `internal/server/mcpserver.go`
- Modify: `internal/server/server.go`（路由注册，挂 `/mcp` 于 authMiddleware 后）
- Test: `internal/server/mcpserver_test.go`

**Interfaces:**
- Consumes: Task 1 `sense.ReadRepoFile`/`DetectLanguage`；现有 `s.St.ListRepoFiles`、`ListKBDocs`、repo root 解析（复用 SenseRepo 的本地路径定位，抽成 `repoRoot(repoID) (string, error)` 助手，SenseRepo 与 file API 与 MCP 共用）
- Produces:
  - `func (s *Server) buildMCPServer() *mcpserver.MCPServer`（注册工具 `sentia_repo_list_files`/`sentia_repo_read_file`/`sentia_repo_get_kb`/`sentia_context_overview`）
  - `sentia_repo_read_file` 入参 `{repo_id int, path string, offset int?, limit int?}`（limit 默认 500、上限 2000），出参即 FileContent JSON
  - `/mcp` HTTP 面：复用 authMiddleware（Bearer），经 fiber adaptor 挂 mark3labs StreamableHTTP handler

- [ ] **Step 1: 写失败测试** — httptest 起 fiber app（含 authMiddleware 与假 session）：`TestMCPToolsListUnauthorized`（无 token → 401）；`TestMCPToolsList`（带 token JSON-RPC `tools/list` → 含 4 个 `sentia_*` 工具）；`TestMCPRepoReadFileRoundtrip`（临时目录造 repo + 注册，`tools/call` 读 `main.go` → content/language/total_lines 正确）；`TestMCPReadFileWindow`（offset/limit 生效）；每次 tools/call 断言 audit 表新增 `mcp.tool` 记录
- [ ] **Step 2: 跑测试确认失败** — `go test ./internal/server/ -run MCP -v`
- [ ] **Step 3: 实现** — `go get github.com/mark3labs/mcp-go`（版本随 langchain-golang 依赖树，暂不引 langchain-golang 本体——C1 再引）；mark3labs `server.NewMCPServer("sentia","0.1.0")` + `AddTool` 各工具（handler 直调 store/sense 函数）；fiber `app.All("/mcp", adaptor.HTTPHandler(...))` 放 authMiddleware 组之后
- [ ] **Step 4: 跑测试确认通过** — 同 Step 2
- [ ] **Step 5: 手动冒烟** — `make run` 后 `curl -s -X POST localhost:PORT/mcp -H 'Authorization: Bearer <token>' -d '<tools/list JSON-RPC>'` 返回工具清单
- [ ] **Step 6: Commit** — `feat(server): 内嵌 MCP server（mark3labs）——/mcp HTTP 面 Bearer 鉴权+四读工具+审计`

### Task 3 (A): `GET /api/repos/:id/file` 路由

**Files:**
- Modify: `internal/server/server.go`（路由区，挨着 `handleRepoFiles`）
- Test: `internal/server/filecontent_test.go`

**Interfaces:**
- Consumes: Task 1/2 的 reader 与 `repoRoot`
- Produces: `GET /api/repos/:id/file?path=` → 200 `{path,language,size,truncated,content}`（全文件模式）；错误映射 ErrTraversal/ErrNotFound→404、ErrBinary→415、ErrTooLarge→413

- [ ] **Step 1: 写失败测试** — `TestHandleRepoFileOK`（txt+go 文件，语言/内容断言）、`TestHandleRepoFileTraversal404`、`TestHandleRepoFileBinary415`、`TestHandleRepoFileTruncated`（1.5MB → truncated=true）；沿用 server 包 httptest 直测 Server 方法模式（参照 scan_disk_test.go 头注的纯逻辑直测约定）
- [ ] **Step 2: 跑测试确认失败**
- [ ] **Step 3: 实现** — handler 解析 path 参数 → `sense.ReadRepoFile(root, path, LineWindow{})` → JSON；注册 `api.Get("/repos/:id/file", s.handleRepoFile)`（读侧，登录即可）
- [ ] **Step 4: 跑测试确认通过**
- [ ] **Step 5: Commit** — `feat(server): GET /repos/:id/file 单文件内容读取（1MB 截断/二进制 415/穿越 404）`

### Task 4 (A): 前端代码浏览 drawer + Shiki

**Files:**
- Create: `web/src/components/RepoBrowser.vue`（drawer：左文件树右代码）、`web/src/components/CodeViewer.vue`（Shiki 封装）
- Modify: `web/src/views/Repos.vue`（行操作「浏览代码」）、`web/src/router.js`（如需 query 传 repo）、`web/package.json`（+shiki）、i18n 字典
- Test: `e2e/code-browser.spec.ts`

**Interfaces:**
- Consumes: `GET /api/repos/:id/files`（文件清单，已有）、Task 3 file API
- Produces: `CodeViewer` props `{path, content}`，高亮渲染；`RepoBrowser` props `{repoId}`，open/close 由父控

- [ ] **Step 1: 装 Shiki** — `cd web && bun add shiki`（或 npm，按仓内 lockfile 惯例）；语言白名单 ~15 种按需 `import()`，主题 `github-light`/`github-dark` 双主题切换（跟 daisyUI `data-theme`）
- [ ] **Step 2: 实现 CodeViewer/RepoBrowser** — 文件树由 `repo_files` 清单构建（目录折叠、懒展开）；点文件拉 file API 塞 CodeViewer；truncated 显示截断提示；i18n 键中英双语
- [ ] **Step 3: 写 e2e** — 登录 → Repos → 浏览代码 → 点 `main.go` → 断言 `.shiki` 容器存在且含 token 节点（`[class*=shiki-]` 或 style 含 color）；截断文件显示提示（可后置断言）；**注意 page.request 需 authHeaders 的既有坑**
- [ ] **Step 4: 跑 e2e** — `cd web && npx playwright test e2e/code-browser.spec.ts`，期望 PASS
- [ ] **Step 5: Commit** — `feat(web): repo 代码浏览 drawer——Shiki 高亮/文件树/明暗双主题/i18n`

### Task 5 (B): 模型 + store + 迁移

**Files:**
- Modify: `internal/model/types.go`（EnumDesign/DatabaseDesign + RedisKeyDesign 加列）、`internal/store/entities.go` 或新建 `internal/store/designs.go`、AutoMigrate 清单与回填（沿用既有迁移模式）
- Test: `internal/store/designs_test.go`

**Interfaces:**
- Produces:
  - `model.EnumDesign{ID, RepoID, ProjectID, Name, Code, Description, ValuesJSON string, Status, Source string, CreatedAt, UpdatedAt}` 表 `enum_designs`；`model.DatabaseDesign{ID, RepoID, DatabaseID, Name, Description, TablesJSON string, Status, Source string, CreatedAt, UpdatedAt}` 表 `database_designs`
  - `type DesignKind string`（`enum`/`database`/`redis_key`）
  - `func (s *Store) UpsertDesignDraft(kind DesignKind, row any) (action string, err error)`（action ∈ `created`/`replaced`/`skipped_confirmed`；row 携带自然键字段）
  - `ListDesigns(kind, repoID)` / `GetDesign(kind, id)` / `CreateDesign` / `UpdateDesign` / `DeleteDesign` / `ConfirmDesign(kind, id)`（draft→confirmed + 触图谱边回填钩子由 server 层做）
  - redis_keys 存量回填：Status='confirmed'、Source='manual'；自然键查重（有重复则该表不加唯一索引，upsert 走查询式）

- [ ] **Step 1: 写失败测试** — `TestUpsertDraftCreatedThenReplaced`（同键两次 → created/replaced，行数仍 1）；`TestUpsertSkipsConfirmed`（confirm 后再 upsert 同键 → skipped_confirmed 且内容未变）；`TestConfirmDesign`（draft→confirmed）；`TestRedisKeyBackfill`（预插旧数据行 → 迁移后 status/source 回填）；`TestMigrationIdempotent`（跑两遍 Seed/Migrate 行数不变）
- [ ] **Step 2: 跑测试确认失败** — `go test ./internal/store/ -run 'Design|Backfill' -v`
- [ ] **Step 3: 实现** — GORM AutoMigrate 加表/列；upsert 按自然键 `Where(...).Where("status = ?","draft")` 查→替换；confirmed 存在即跳过
- [ ] **Step 4: 跑测试确认通过**
- [ ] **Step 5: Commit** — `feat(store): EnumDesign/DatabaseDesign 实体+草稿 upsert 幂等+redis_keys 加列回填`

### Task 6 (B): 设计 CRUD API + 图谱 + seed

**Files:**
- Modify: `internal/server/server.go`（路由）、`internal/graph/graph.go`（DEFINES 边）、seed（menu_registry/role_matrix/模板 label）、`internal/model/types.go`（MenuRegistry seed 列表）
- Test: `internal/server/designs_test.go`

**Interfaces:**
- Consumes: Task 5 store 方法
- Produces: REST：`GET/POST /api/enum-designs`、`PUT/DELETE /api/enum-designs/:id`、`POST /api/enum-designs/:id/confirm|reject`；`database-designs` 同构；写侧 `entity:write` + 项目叠加（repo 所属项目）；confirm 时写图谱边 `DEFINES(repo→design, attr kind)`，reject 删除行；审计 `design.create/update/confirm/reject`

- [ ] **Step 1: 写失败测试** — `TestDesignCRUDAndConfirm`（建 draft → confirm → graph 查 DEFINES 边存在）；`TestDesignRejectDeletes`；`TestDesignWriteRequiresPermission`（无 entity:write 用户 POST → 403）；菜单 seed 断言（enum-designs/database-designs 在 registry，label 英文）
- [ ] **Step 2: 跑测试确认失败**
- [ ] **Step 3: 实现** — handler 一套泛化（kind 参数分派两张表）；graph.addEdge 复用现有模式
- [ ] **Step 4: 跑测试确认通过**（含全量 `go test ./internal/...` 确认无回归）
- [ ] **Step 5: Commit** — `feat(server): 枚举/数据库设计 CRUD+confirm/reject+图谱 DEFINES 边+菜单矩阵 seed`

### Task 7 (B): 前端两设计页 + 草稿确认 UI

**Files:**
- Create: `web/src/views/EnumDesigns.vue`、`web/src/views/DatabaseDesigns.vue`（仿 RedisKeys.vue）
- Modify: 路由、菜单 label i18n 字典、labels 双语
- Test: `e2e/designs.spec.ts`

**Interfaces:**
- Consumes: Task 6 REST
- Produces: 页面（DataTable+表单 modal；ValuesJSON/TablesJSON textarea+JSON.parse 校验；status badge 草稿/AI 生成；draft 行 确认/拒绝 按钮）

- [ ] **Step 1: 实现两页面+路由+菜单+i18n**（照 RedisKeys.vue 结构，抽公共处可少量复用但不强求）
- [ ] **Step 2: 写 e2e 2 例** — 创建枚举设计（中文界面）→ 列表可见 → 切英文 → label 变化；数据库设计 draft（seed 或 API 造）→ 确认 → badge 消失/状态变
- [ ] **Step 3: 跑 e2e** — 期望 PASS
- [ ] **Step 4: Commit** — `feat(web): 枚举/数据库设计页——CRUD/JSON 校验/草稿确认/双语`

### Task 8 (C1): perception_tasks 表 + 认领 + 防重入

**Files:**
- Create: `internal/perception/queue.go`（表模型放 model/types.go：`PerceptionTask{ID, RepoID, Kinds string, Status, Result, CreatedAt, StartedAt, FinishedAt}`）
- Modify: `internal/server/server.go`（`POST /api/repos/:id/perceive`）
- Test: `internal/perception/queue_test.go`

**Interfaces:**
- Produces: `func (s *Store) EnqueuePerception(repoID int64, kinds []string) (int64, error)`（同 repo 有 queued/running → `ErrPerceptionRunning`→ handler 409）；`ClaimNextPerception() (*PerceptionTask, error)`（单语句条件 UPDATE 抢占）；`FinishPerception(id, result string, failed bool)`
- 消费 goroutine：`internal/perception.StartConsumer(st, deps)`（v1 单消费者，进程内）

- [ ] **Step 1: 写失败测试** — `TestEnqueueDuplicate409`（同 repo 二次入队 ErrPerceptionRunning）；`TestClaimExclusive`（两条任务两 goroutine 认领互斥）；`TestFinish`（done/failed 状态与 Result 落库）
- [ ] **Step 2: 跑测试确认失败**
- [ ] **Step 3: 实现**（含 server handler：鉴权 entity:write+项目叠加、审计 repo.perceive）
- [ ] **Step 4: 跑测试确认通过**
- [ ] **Step 5: Commit** — `feat(perception): perception_tasks 独立队列——认领互斥/防重入 409/消费 goroutine`

### Task 9 (C1): 感知 agent + 写工具 + perceive 全链

**Files:**
- Create: `internal/perception/agent.go`（CreateReactAgent 组装）、`internal/perception/middleware.go`（事件记录 middleware）
- Modify: `internal/server/mcpserver.go`（追加 `sentia_design_upsert_draft`/`sentia_design_list_drafts` 两写工具）、server.go（consumer 启动注入）
- Test: `internal/perception/agent_test.go`

**Interfaces:**
- Consumes: langchain-golang `prebuilt.CreateReactAgent`、`partners/mcp`（InProcess 连 Task 2 同一 `*mcpserver.MCPServer` 实例）、`WithAgentMiddleware`/`WithAgentRecursionLimit`/`WithAgentSystemPrompt`；Task 5 `UpsertDesignDraft`
- Produces: `func RunPerception(ctx, task, deps) error`——组装 agent 跑一轮，草稿经 MCP 写工具落库，事件写既有事件表（entity_type=perception）
- ChatModel：langchain-golang 的 OpenAI 兼容实现（任务首步 `go doc github.com/projanvil/langchain-golang/langchain/chatmodels` 确认构造；缺则用 partners/openai 等价构造——两者都满足 `language.ChatModel`），baseURL/key/model 取 Settings `llm.base`+vault；不支持 function calling（BindTools 失败）→ 任务标 failed 并报明确错误
- prompt 模板：模板中心新增 Kind=`perception` 版本化模板（repo 名、kinds、产出要求：每类设计调 upsert 工具，payload 结构见 spec §5.3）

- [ ] **Step 1: 写失败测试**（仿 examples/mcp-tools 的 scriptedModel 离线双打）— 预设响应序列 [tool_call: list_files] → [tool_call: read_file] → [tool_call: design_upsert_draft] → [finish]；断言：草稿入库 status=draft source=ai；事件表按轮次记了 3 次工具调用；recursion limit 生效（超限序列 → 报错不崩）
- [ ] **Step 2: 跑测试确认失败**
- [ ] **Step 3: 实现** — `go get github.com/projanvil/langchain-golang@latest`（remote，无 replace）；partners/mcp `MCPConfig{InProcessServer: ...}` + LoadTools；自定义 middleware 实现 `AfterModel`/`WrapToolCall` 写事件表
- [ ] **Step 4: 跑测试确认通过 + 全量 `go test ./internal/...`**
- [ ] **Step 5: Commit** — `feat(perception): CreateReactAgent 感知循环——InProcess MCP 工具+事件 middleware+写工具 upsert 草稿`

### Task 10 (C1): Repos.vue 感知入口 + e2e + 回归

**Files:**
- Modify: `web/src/views/Repos.vue`（行操作「AI 感知设计」+ 状态轮询）、i18n 字典
- Test: `e2e/perception.spec.ts`

**Interfaces:**
- Consumes: `POST /api/repos/:id/perceive`、任务状态查询（`GET /api/repos/:id/perception/latest`，Task 8/9 顺手提供）

- [ ] **Step 1: 实现入口** — 行操作按钮（entity:write 才可用）→ POST → 行内 spinner + 定时轮询 → done 后提示「草稿已生成，去确认」（跳对应设计页）
- [ ] **Step 2: 写 e2e** — mock 感知（e2e 环境预置一条 done 任务或短路 consumer）→ 点击派遣 → 轮询到 done → 设计页见 draft badge
- [ ] **Step 3: 全量回归** — `go test ./...` + `cd web && npx playwright test`（全量 e2e）期望全绿
- [ ] **Step 4: Commit** — `feat(web): Repos 行内 AI 感知派遣+状态轮询+草稿跳转`

---

## 执行方式（已定）

用户已指定：**subagent-driven**——每任务派 builder subagent 实施（Go 任务先 `Skill(mindforge-zh-cn:go-development)`，前端任务先 `Skill(mindforge-zh-cn:frontend-vue)`），完成后派 reviewer subagent 验证（对照本任务测试与 Review Focus），通过才进下一任务。
