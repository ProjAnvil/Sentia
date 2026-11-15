# AI 感知与设计物料规格（AI Perception & Design Materials Spec）

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-11 |
| 状态 | Draft v1（待 builder check + 用户拍板） |
| 关联 | docs-PRD.md v0.7、ADR 0004/0005（agent 执行层）、material-relations-spec v2、RBAC v2（菜单注册表/项目叠加）、i18n spec（DB 英文基准 + vue-i18n） |
| 诉求来源 | 用户：「查看 repo 里面的代码，渲染语法高亮」「缓存设计、数据库设计、枚举设计」「派遣 AI 去感知系统的设计……通过调用 Sentia 自己的 MCP 工具……并不是由人手动录入，而是 AI 能够感知的一个平台」 |

## 1. 背景与目标

**背景**：Sentia 的设计物料（缓存 key 设计 `redis_keys` 已有，数据库设计/枚举设计缺失）目前靠人工手动录入。repo 的静态感知（`SenseRepo`）只产 API/DB 计数与 KBDoc 四件套，看不了源码本身，也写不回设计物料。用户要的终态：**Sentia 是 AI 可感知的平台**——AI 经 MCP 工具读 repo、理解设计、把设计写回平台成草稿，人只做确认；外部 AI（ZCode/Claude 等）与平台内置派遣共用同一套 MCP 工具。

**目标**：
- G1 代码可读：repo 文件内容在平台内可浏览，Shiki 语法高亮。
- G2 设计物料补全：`EnumDesign`（枚举设计）、`DatabaseDesign`（数据库设计）独立实体；`redis_keys` 补草稿语义。
- G3 MCP 工具面：Sentia 内嵌 MCP server（HTTP），暴露读 repo + 读写设计物料的工具集。
- G4 感知派遣：平台内一键「AI 感知设计」→ agent 读 repo 产出草稿（status=draft）→ 人工确认入库（HITL）。

**非目标**：
- 不做统一待办收件箱（归 workflow-HITL spec；本 spec 草稿确认只在各设计页内联）。
- 不做代码在线编辑/保存回 repo。
- 不做 stdio transport（工具实现不变，后续需要再包装）。
- 不动 B 链（B1–B8）与 PRD/spec 既有机制。
- 感知目标 v1 只覆盖 enum / database / redis_key 三类设计（API 感知已有 `SenseRepo`）。

## 2. 决策记录

**用户拍板**：
- D1 三个子项目合一个 spec，**C（AI 感知）优先**：实施顺序 C0（MCP 骨架）→ A（代码查看）→ B（设计物料）→ C1（派遣闭环）。
- D2 数据库设计 + 枚举设计**独立实体**建模（仿 `RedisKeyDesign` 先例），不做通用 DesignDoc。
- D3 MCP server **内嵌 HTTP**（fiber 同进程挂 `/mcp`），不做 stdio 子命令。
- D4 感知执行器用 **ProjAnvil/langchain-golang（自家移植包）的 `prebuilt.CreateReactAgent`**（用户拍板：所有 langchain/langgraph 基于自家包）。依赖直接 `require github.com/projanvil/langchain-golang`（远端 tag，当前 latest v0.13.0 已验证可解析）——**不用 replace 本地路径**（用户要求：所有项目一律 remote URL 引包；本地 langchain_port 工作树如有领先提交，先推仓打 tag 再引用）。否掉 claude-agent-sdk-go（每台机装 Claude CLI + Anthropic 认证，保留给编码流水线，ADR 0004 分工不变）与 tmc/langchaingo 上游（无 CreateReactAgent/MCP/middleware，v0.1.14 仅有文本 ReAct 老循环）。已核实的包能力：`CreateReactAgent(model, []coretools.Tool, opts...)`（langgraph/prebuilt）、`partners/mcp`（stdio/HTTP/**InProcess** 三传输 + LoadTools，底层 mark3labs/mcp-go）、middleware 体系（HumanInTheLoop/ToolCallLimit/model_retry/redaction，`WithAgentMiddleware` 挂载）、`WithAgentRecursionLimit`（轮次上限）、`WithAgentSystemPrompt`（prompt 模板）、`WithAgentResponseFormat`。skills 无对应抽象（prompt 模板承载）；hooks = middleware。ChatModel 走 OpenAI 兼容实现（包内 chatmodels/partners，配置取 Settings 大模型设置；实现位置 C0 首日确认，自家包缺则补）。

**设计者 call（builder 可调整，需在 plan 里显式继承）**：
- 前端高亮库选 **Shiki**（不是 highlight.js）：VS Code 同引擎、按语言 dynamic import、双主题跟 daisyUI 明暗切换。
- MCP SDK 用 `github.com/modelcontextprotocol/go-sdk`（v1.7.0 已作为 claude-agent-sdk-golang 的 indirect 依赖在依赖树，转直接依赖零新增拉取）；其 handler 是 `net/http`，经 fiber `adaptor` 挂载。
- MCP 鉴权复用 **session token（Bearer）**，不另造 PAT。
- `redis_keys` 用 GORM AutoMigrate **加列**（Status/Source）承载草稿语义，不建新表。
- 感知任务**独立 `perception_tasks` 表**（builder check 后定）：`agent_pipelines` 是 B 链编码流水线（runner 硬绑 spec 快照/worktree/编码阶段，v1 串行单消费），塞感知任务进去会互相阻塞且牵连 Pipelines.vue 展示；感知走同款「单语句条件 UPDATE 认领」模式但独立表独立循环。executor 的 MCP client 回连本机 `/mcp`（吃狗粮，鉴权链完整）。
- **upsert 语义**（builder check 后定）：自然键——枚举=RepoID+Code、库设计=RepoID+Name、缓存=RepoID+KeyPattern；重感知**原位替换 status=draft 的同键草稿**；同键已有 confirmed 行**跳过不覆盖**（人工确认数据 AI 永不动，工具返回 `skipped_confirmed`）；拒绝=硬删，下轮感知可重提（人可再拒）。`redis_keys` 存量数据加唯一索引前先查重，有重则退化为查询式 upsert 不加索引。
- **MCP read_file 分窗**（builder check 后定）：工具加 `offset/limit`（行窗口，默认 500 行、单次上限 2000 行），与 UI 的 1MB 全文件 API 契约分开——AI 与人的读取形态不同。

## 3. 现状判定（先读代码后判定）

| # | 事项 | 判定 | 证据 |
| --- | --- | --- | --- |
| ① | repo 文件清单 | 已有 | `GET /repos/:id/files` → `ListRepoFiles`（entities.go:157，读 `repo_files` 表） |
| ② | 单文件内容读取 | **缺失** | server.go 无对应路由；sense 只入库存清单/KB |
| ③ | 前端代码查看器 | **缺失** | web 依赖无 shiki/prism/highlight.js；Repos.vue 无浏览入口 |
| ④ | 缓存设计 | 已有 | `RedisKeyDesign`（types.go:213，手动录入，无草稿语义） |
| ⑤ | 数据库设计/枚举设计 | **缺失** | `database` 是挂 DSN 的实例物料，无表结构设计文档；无枚举实体 |
| ⑥ | agent 执行层 | 已有 | ADR 0004/0005，claude-agent-sdk-go 执行器 + 独立 runner + DB 轮询队列（SPEC-AE Phase 1 已在 main） |
| ⑦ | MCP 能力 | **半缺** | `claude.go:129` StrictMCPConfig 是 agent **作为 client** 的配置；Sentia 对外 **MCP server 不存在** |
| ⑧ | 鉴权 | 已有 | session token（store/auth.go:160，hex、7 天），`authMiddleware` 支持 Bearer/cookie |
| ⑨ | 菜单/RBAC/i18n 机制 | 已有 | MenuRegistry + role_matrix 推导可见性；vue-i18n 双语、labels 双语化机制现成 |
| ⑩ | 图谱 | 已有 | internal/graph，`USES/REFERENCES` 等边 + `/graph/impact` |

## 4. 架构总图

```mermaid
graph LR
    subgraph Web
        UI[Repos/设计页/Drawer]
    end
    subgraph Sentia Server (fiber 同进程)
        API["/api/* (authMiddleware)"]
        MCP["/mcp (MCP over HTTP)"]
        PERC[感知循环 goroutine<br/>CreateReactAgent + InProcess MCP]
        SENSE[sense 引擎]
        STORE[(store/SQLite)]
        GRAPH[graph]
    end
    EXT[外部 AI 客户端<br/>ZCode / Claude 等]
    LLM[LLM API<br/>Settings 所配 OpenAI 兼容端点]

    UI --> API
    EXT -- "Bearer session" --> MCP
    PERC -- "function calling" --> LLM
    PERC --> STORE
    PERC --> SENSE
    API --> STORE
    API --> SENSE
    MCP --> STORE
    MCP --> SENSE
    STORE --> GRAPH
```

读文件单一真源：A 的 file API 与 MCP `repo.read_file` 共用同一个 reader（路径解析复用 `SenseRepo` 的本地工作副本定位），限制策略一致。

## 5. 分项设计

### 5.1 C0：MCP server 骨架 + 读工具

- **端点**：`POST /mcp`（JSON-RPC，Streamable HTTP transport；SSE 若 fiber adaptor 不兼容则降级纯 POST 轮询，工具语义不变）。
- **鉴权**：`Authorization: Bearer <session token>` → `UserBySession` → 工具级 RBAC：读工具要求登录（与 GET 读侧一致），写工具要求 `entity:write`（含项目叠加限定，见 5.3）。未授权 401，无 403 信息泄漏（工具枚举按登录态返回，调用时校验细粒度）。
- **工具清单 v1**（命名 `sentia.*`，全部 handler 直调 store/sense 内部函数，不走 HTTP 自环）：
  - `sentia.repo_list_files(repo_id, subdir?)` → 文件清单（path/type/size）。
  - `sentia.repo_read_file(repo_id, path, offset?, limit?)` → `{content, language, size, total_lines, offset}`；行窗口读取，默认 500 行、单次上限 2000 行；路径归一/二进制拒绝同 A（5.2），返回结构给 AI 足够信息续窗。
  - `sentia.repo_get_kb(repo_id)` → KBDoc 四件套（README/SUMMARY/ARCHITECTURE/FILE_INDEX）。
  - `sentia.context_overview(project_id?)` → 项目/repo/设计物料概览（帮 AI 定位，读侧）。
  - （C1 再加）`sentia.design_upsert_draft` / `sentia.design_list_drafts`。
- **审计**：每次工具调用 `audit(action="mcp.tool", detail=user/tool/args 摘要)`。
- **依赖与实现**：MCP server 用 **mark3labs/mcp-go**（与 langchain-golang `partners/mcp` 同源，已在其依赖树）——同一 server 实例**双面暴露**：HTTP `/mcp`（外部 AI，Bearer 鉴权）+ InProcess 直连（感知 agent，见 5.4，进程内零网络零鉴权）。HTTP 面经 fiber `adaptor` 包装 net/http handler。（原选型 modelcontextprotocol/go-sdk 弃用：避免与 mark3labs 双 MCP SDK 并存。）

### 5.2 A：代码查看器

- **API**：`GET /api/repos/:id/file?path=` → `{path, language, size, truncated, content}`。
  - 路径归一 + 根限定（根=该 repo 本地工作副本，与 SenseRepo 同一解析），拒绝 `..`/绝对路径/symlink 逃逸 → 404/400。
  - 大小上限 1MB，超出 truncated + 只返回前 1MB；二进制检测（NUL 字节 + 扩展名判断）→ 415。
  - language 按扩展名映射（Go/TS/Vue/SQL/YAML/JSON/MD/Java/Python/Shell 等 v1 白名单）。
- **前端**：Repos.vue 行操作「浏览代码」（KBDoc FILE_INDEX 亦可跳入）→ 全屏 drawer：
  - 左：文件树（复用 `repo_files` 清单构建，子目录懒加载）。
  - 右：Shiki 高亮 + 行号，语言按需 dynamic import（v1 白名单 ~15 语言）；主题 `github-light/github-dark` 跟 daisyUI 明暗切换。
  - 外壳用 daisyUI card/menu，不用 `mockup-code`（其 `pre preline` 样式与 Shiki 输出冲突，Shiki 自带 `<pre>` 结构）。
- **权限**：读侧，登录即可（与 `GET /repos/:id/files` 同级）。

### 5.3 B：设计物料（枚举设计 + 数据库设计 + 缓存设计补语义）

**新实体**（AutoMigrate，表名 `enum_designs` / `database_designs`）：

```go
EnumDesign{ ID, RepoID, ProjectID, Name, Code, Description,
  ValuesJSON string // [{label, value, description}]（A. 物料层同级，存 JSON 文本）
  Status string // draft | confirmed
  Source string // manual | ai
  CreatedAt, UpdatedAt }

DatabaseDesign{ ID, RepoID, DatabaseID(可空，挂实例), Name, Description,
  TablesJSON string // [{name, comment, columns:[{name,type,nullable,default,comment}], indexes:[{name,columns,unique}]}]
  Status, Source, CreatedAt, UpdatedAt }
```

- `redis_keys` AutoMigrate 加列 `Status`/`Source`；存量行回填 `confirmed`/`manual`（一次性迁移，仿 i18n.backfill 模式）。
- **API**：CRUD + `POST /api/enum-designs/:id/confirm`、`/reject`（reject=硬删，简单明确）；database-designs 同。confirm 要求 `entity:write`。
- **图谱**：确认后加边 `DEFINES(repo → enum_design|database_design|redis_key)`，属性 `kind`；`/graph/impact` 自动可答「这个 repo 定义了哪些设计/改枚举影响哪个服务」。
- **UI**：两个新页面仿 RedisKeys.vue（DataTable + 表单 modal）；ValuesJSON/TablesJSON v1 用 JSON textarea + 校验（结构化表格编辑器后置）；草稿行 status badge（`草稿`/`AI 生成`）+ 确认/拒绝按钮。
- **菜单/RBAC/i18n**：MenuRegistry 增 `enum-designs`、`database-designs`（label 英文基准 Enum Designs / Database Designs）；role_matrix 对齐 redis_keys 现有矩阵（写：development/architect；读：全员）；vue-i18n 字典 + labels 双语化照既有机制。

### 5.4 C1：感知派遣 + 草稿确认闭环

- **入口**：Repos.vue 行操作「AI 感知设计」→ `POST /api/repos/:id/perceive` body `{kinds: ["enum","database","redis_key"]}`；运行中防重入（同 repo 感知任务 queued/running 时 409）。
- **后端**：**独立 `perception_tasks` 表**（status: queued|running|done|failed、repo_id、kinds、result 摘要、事件走既有事件表，entity_type=perception）；认领用与 agent_pipelines 同款的「单语句条件 UPDATE 抢占」模式。**消费循环跑在 server 进程内后台 goroutine**（无子进程/CLI 依赖，v1 单消费者；崩溃任务标 failed 可重派），不占编码 runner。
- **感知 agent = `prebuilt.CreateReactAgent`**（langchain-golang）：ChatModel（OpenAI 兼容，配置取 Settings 大模型设置）；工具 = `partners/mcp` 以 **InProcessServer** 连 5.1 的同一 MCP server 实例，`LoadTools` 后传入（狗粮保真：感知工具与外部 AI 工具同一实现，零 HTTP/零鉴权）；`WithAgentRecursionLimit`（轮次上限）+ `WithAgentMiddleware`（自定义事件记录 middleware 写事件表 + `ToolCallLimitMiddleware` 双保险）；`WithAgentSystemPrompt`（模板中心版本化 prompt：目标 repo、感知 kinds、产出要求）。
- **读取面**：感知循环经工具函数读共享 clone（`DataDir/repos/<id>`），只读不建 worktree；与 `CloneOrPull` 并发竞态按读侧容忍处理（读失败工具返回错误，AI 重试）。
- **进度**：Repos.vue 行内状态轮询（queued/running/done + 结果摘要）；详情不进 Pipelines.vue（那是编码流水线页）。
- **prompt**：模板中心版本化模板（复用既有模板版本化基建）：目标 repo、感知 kinds、产出要求（每类设计调 `sentia.design_upsert_draft`，payload 结构见 5.3，RepoID=目标 repo）。
- **产出**：草稿 `status=draft, source=ai`；任务事件流沿用 SPEC-AE 步骤事件（可回看读了哪些文件、调了哪些工具）。
- **确认**：各设计页草稿 badge + 确认（draft→confirmed，进图谱）/拒绝（删除）。不做统一收件箱（非目标）。
- **权限**：派遣要求 `entity:write`（且经项目叠加限定 repo 所属项目）。

## 6. 测试与验收

- **go test**：file reader 边界（穿越/二进制/截断/语言映射/行窗口）；MCP 工具集成（httptest 起 server，走 JSON-RPC 调工具 + 鉴权 401/403）；草稿状态机（含 upsert 幂等：同键草稿替换/confirmed 跳过）；迁移幂等（加列回填）；perceive 防重入与独立认领。
- **e2e（Playwright，注意 page.request 需 authHeaders 的既有坑）**：浏览代码高亮渲染（断言 Shiki 输出 token 节点）；枚举设计 CRUD + 双语；感知派遣（mock executor 产草稿）→ 确认入库 → 图谱可见。
- **用户演示验收**：
  1. 外部 AI 客户端连 `/mcp`：列工具、读一个 repo 文件。
  2. 平台内打开 repo 文件，见语法高亮。
  3. 派遣感知 → 设计页出现 AI 草稿 → 确认入库 → `/graph/impact` 查到 DEFINES 边。

## 7. 分期交付（每期独立可提交）

| 期 | 内容 | 交付物 |
| --- | --- | --- |
| C0 | `/mcp` 骨架 + 鉴权 + 三个读工具 + 审计 | go test + curl 演示 |
| A | file API + 浏览 drawer + Shiki | e2e 1 例 |
| B | 两实体 CRUD/菜单/双语/图谱 + redis_keys 迁移 | go test + e2e 2 例 |
| C1 | 写工具 + perceive 派遣 + 草稿确认 | 集成测试 + e2e 1 例 + 演示 |

## 8. 风险与开放问题

- **fiber 挂 net/http MCP handler**：adaptor 对 POST JSON-RPC 无坑；若 StreamableHTTP 的 SSE 流不兼容，降级纯 POST（MCP 协议允许）。C0 首日验证。
- **langchain-golang ChatModel 的 OpenAI 兼容实现位置**（chatmodels/partners 下具体构造）C0 首日确认；自家包，缺则补齐（不影响接口契约）。感知 agent 的 InProcessServer 直连依赖 partners/mcp 的 InProcess 通路（examples/mcp-tools 已验证该路径）。
- **Shiki 体积**：dynamic import + v1 语言白名单控制。
- **感知质量**：依赖 Settings 所配模型的 tool calling 能力与 prompt 模板；预算/轮次上限沿用既有配置。模型不支持 function calling 时派遣前置校验直接拒绝（明确报错，不降级）。
- **开放**：`DatabaseDesign.DatabaseID` 是否必填（挂实例才能对快照 diff）——v1 可空，后置对齐 A4 快照链。
