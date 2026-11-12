# 规格：跨栈错误码体系——后端码值出口 + 前端 i18n 渲染 + 测试断码化

日期：2026-11-12 ｜ 状态：Implemented（P0+P1+P2 全量交付）2026-11-12

| 元信息 | |
|---|---|
| 关联规格 | 2026-11-11-i18n-spec（DR6 缓期项由本规格承接：后端错误消息英文化 + 错误文案翻译） |
| 影响面 | internal/errcode（新增）、internal/server（server.go 148 出口 + agent.go 33 出口 + mcpserver.go 22 出口）、internal/store 等 11 个包 191 处中文错误串、web/src/api/http.ts、web/src/ui/feedback.ts + FeedbackHost.vue、web/src/i18n/{zh-CN,en-US}.ts、18 处 Go 测试断言、e2e auth.spec.ts |
| 不做 | HTTP 状态码变更、MCP result schema 变更、views UI 文案英文化（归 i18n 规格 P1）、audit 记录格式变更 |

## 0. 背景与目标

1. 后端错误当前以中文/英文混杂的裸字符串直出（`fiber.Map{"error": ...}`），前端 `errMsg()` 原样 toast，无机器可判定的语义标识；测试（Go 18 处、e2e 1 处）只能断言文案文本，脆弱且与 i18n 冲突。
2. 目标：
   - **串联**：每个错误响应带稳定 `code`，后端→http.ts→toast/ErrorState→e2e 全链可按码分支；
   - **复用**：两层码表（通用 + 域），~40 个码覆盖 ~400 个落点，规则明确何时开新码；
   - **语言分工**：响应 `message` 恒为英文；中文只存在于前端 zh-CN.ts 翻译层；
   - **测试断码**：Go 断 `errcode.CodeOf`/`errors.Is`，e2e 断 `data-code`；
   - **代码英文化**：Go 与 TS/Vue 源码注释、日志、错误串全部英文（边界见 §7）。

## 1. 决策记录

- **DR1 响应契约：平铺兼容渐进** `{"error": "<EN message>", "code": "<CODE>"}`。`error` 保持 string 不变（http.ts 拦截器、errMsg 的 71 处调用、Login.vue:40 / Audit.vue:122 直读、存量 e2e 均不破），`code` 纯新增。**否决**结构化 `{"error":{code,message}}`：破坏所有现有 string 读取方，收益仅省一个字段，迁移成本不成比例。
- **DR2 码形态**：SCREAMING_SNAKE 字符串，两层——通用码（跨域复用）+ 域码（`<资源>_` 前缀）。i18n 键直接派生：`err.<CODE>`。HTTP status 是码的注册属性（同码同 status），站点级 status 迁移前后不变。
- **DR3 Go 落地**：新增纯协议包 `internal/errcode`（不 import store/sense）；typed error 携带 code + EN message + status，`Unwrap` 保留 cause（`errors.Is/As` 全兼容）。store 层 sentinel **不改导出名与语义**（`store.ErrNotFound` 仍为 `gorm.ErrRecordNotFound` 别名），由 server 包启动时 `errcode.RegisterSentinel` 挂码——依赖方向 store→errcode 反向依赖被切断。
- **DR4 单一出口 + 双形态迁移**：ErrorHandler 统一解包输出（`require`/`bodyErr`/panic 已走 error 通道）；181 处直写站点迁移为 `errcode.Fail(c, CODE, args...)` / `errcode.FailWrap(c, err, CODE)` 一行替换，不改函数错误流（最小 diff、逐站点可验收）。
- **DR5 复用裁定四规则**（何时通用 vs 域码）：
  - R1 同 HTTP status + 同客户端处置（仅 toast）→ 通用码 + 英文 message 带参数区分细节。例：589/630「只能改自己」与 3234/3258「仅管理员」并入 `PERM_DENIED`，不开 `PERM_SELF_OR_ADMIN`/`PERM_ADMIN_ONLY`。
  - R2 资源身份缺失或业务状态机拒绝，且客户端/测试需要按码分支（跳转引导、专属 UI、e2e 断言）→ 域码。例：`FEATURE_NOT_FOUND` vs `REPO_NOT_FOUND`。
  - R3 外部依赖（LLM、CI、marketplace）失败 → `UPSTREAM_*`。
  - R4 500 透传默认 `INTERNAL_ERROR` 单码——不为每个 handler 开 `X_INTERNAL`（~98 个出口同码，message 由 cause 决定），避免码表膨胀。
- **DR6 前端**：http.ts 解析 `code` 挂到 `err.code`；`errMsg` 升级为 code→i18n（`err.<CODE>`）→ 回退英文原文（复用 i18n 规格 tKey 的「无词条回退」模式）；toast 与 ErrorState 携带 `data-code` 供 e2e 断言。
- **DR7 MCP 面**：`mcp.NewToolResultErrorf` 文本通道不变，错误文本改为 `[CODE] english message` 前缀格式，码复用同一注册表；不改 CallToolResult 结构。
- **DR8 注释/日志英文化**：Go（internal/ + cmd/）与 web/src 的 TS/Vue **源码注释、日志、错误串**全部英文；**排除** views/*.vue 用户可见 UI 文案（i18n 体系管辖，中文界面是产品本体）、labels.ts 与 zh-CN.ts 的中文值（翻译表本体）、docs/、internal/demo 业务样例数据、e2e 断言用的中文 UI 文案。

## 2. 现状判定（2026-11-12 实测）

| 项 | 实测值 | 依据 |
|---|---|---|
| server.go 错误出口 | 148 处 `fiber.Map{"error"}` | 逐行提取；其中硬编码中文字面量 ~60 处，500 透传 err.Error() 79 处 |
| agent.go 错误出口 | 33 处（字面量中文 ~20，Sprintf 包装 11） | 同上 |
| SSE 错误事件 | 1 处 `send("error", ...)` | server.go:2983 |
| MCP 错误出口 | 22 处 `NewToolResultErrorf`（全中文），无 errors.New/Errorf | mcpserver.go |
| 中文错误构造（internal 非测试） | 191 处：server 56 / store 47 / agent 47 / knotapi 14 / prddoc 8 / perception 7 / llm 5 / sense 3 / workflow 2 / graph 1 / ddl 1 | grep errors.New\|fmt.Errorf + Han |
| 中文注释行 | Go 非测试 1597 行（含中文总行 2479）；Go 测试 1783 行；web/src 注释 711 行（总 1845） | perl -CSD 统计 |
| Go 测试 err.Error() 文本断言 | 18 处（清单见 §6.3） | grep |
| e2e 后端错误文案断言 | **仅 1 处**：auth.spec.ts:25 `toContainText('邮箱或密码错误')` | 全量扫描 |
| 前端错误读取点 | http.ts 拦截器 + errMsg（71 处调用）+ Login.vue:40 + Audit.vue:122；toast 渲染于 FeedbackHost.vue，状态源 feedback.ts | — |
| 纠正 | 任务书所述 perception.spec.ts:39「感知失败」**不存在该文件**：`感知失败` 是前端轮询超时文案（zh-CN.ts:61 `perceive.failed`），非后端错误直出，不在断码范围 | grep 证实 |

## 3. 错误码全量初版枚举

### 3.1 通用码（跨域复用，11 个）

| 码 | HTTP | 英文 message 模板 | 落点（file:line） |
|---|---|---|---|
| `INTERNAL_ERROR` | 500 | `internal error: {err}` | server.go 79 处 500 透传：500,526,534,557,604,620,639,667,675,683,698,709,747,760,771,791,805,821,856,926,942,1066,1070,1083,1138,1347,1368,1399,1409,1434,1465,1489,1512,1520,1530,1539,1548,1580,1657,1670,1784,1808,1831,1862,1911,1924,1937,1978,2029,2070,2083,2093,2152,2167,2204,2223,2329,2338,2350,2371,2385,2403,2461,2479,2549,2570,2596,2617,2696,2714,2849,2918,2931,2940,2961,3007,3092,3128,3167,3183,3202；agent.go 18 处：91,105,153,179(diff 解析),309,328,359,619,649,673,692,813,864,867,900,903,925,928；SSE server.go:2983；store 类型断言 9 处 designs.go:63,85,107,214,227,240,262,271,280 |
| `UPSTREAM_UNAVAILABLE` | 502 | `upstream service error: {err}` | server.go:1304(ScanRepo),1422(GenKB),1516(Snapshot BadGateway),3266(TestLLM)；agent.go:766,849 |
| `AUTH_UNAUTHENTICATED` | 401 | `authentication required or session expired` | server.go:475；store/auth.go:180(会话已过期) |
| `AUTH_INVALID_CREDENTIALS` | 401 | `invalid email or password` | server.go:496；e2e auth.spec.ts:25 断言点 |
| `PERM_DENIED` | 403 | `permission denied: {action}` / `only self or admin` / `admin only` | server.go:149(require),161(requireProject),589,630,3234,3258；store/auth.go:216 |
| `VALIDATION_INVALID_BODY` | 400 | `invalid request body: {err}` | server.go:186(bodyErr),1324 |
| `VALIDATION_MISSING_PARAM` | 400 | `missing required parameter: {name}` | server.go:904,959(目录路径),1380(path),2505,2542(repo_id) |
| `VALIDATION_INVALID_PARAM` | 400 | `invalid parameter: {detail}` | server.go:909,911,914,922,963,966(目录扫描类),1135(分组 ID),1332(感知类型),1340(kinds),2458(repo ID)；store/perception.go:34,37,41；store/designs.go 未知设计类型 7 处(49,127,176,203,251,287,317)；MCP 参数无效类 |
| `NOT_FOUND` | 404 | `resource not found` | server.go:416(SPA 兜底)；`store.ErrNotFound` sentinel 全局兜底绑定 |
| `CONFLICT` | 409 | `conflict` | 预留通用兜底（域冲突码优先） |
| `RATE_LIMITED` | 429 | `rate limited` | 预留（当前无落点） |

### 3.2 域码（37 个）

| 码 | HTTP | 英文 message 模板 | 落点 |
|---|---|---|---|
| `FEATURE_NOT_FOUND` | 404 | `feature not found` | agent.go:266；server.go:2109,2419,2446,2475,2502,2592 |
| `FEATURE_STATE_INVALID` | 409 | `feature state {from} does not allow {to}` | store/entities.go:534 |
| `REPO_NOT_FOUND` | 404 | `repo not found` | server.go:1097,1123,1385(含本地副本不可用,R1 并入),2508,2545；agent.go:287；MCP mcpserver.go:275 |
| `REPO_FILE_NOT_FOUND` | 404 | `file not found` | server.go:1397 |
| `REPO_FILE_PATH_TRAVERSAL` | 404 | `path escapes repository root` | server.go:1391；sense/fileread.go:23 |
| `REPO_FILE_BINARY` | 415 | `binary file not supported` | server.go:1393；sense/fileread.go:24 |
| `REPO_FILE_TOO_LARGE` | 413 | `file exceeds 10MB limit` | server.go:1395；sense/fileread.go:25 |
| `PIPELINE_NOT_FOUND` | 404 | `pipeline not found` | agent.go:617,626 |
| `PIPELINE_ALREADY_RUNNING` | 409 | `repo already has running pipeline #{id}` | agent.go:312 |
| `PIPELINE_STATE_INVALID` | 409 | `pipeline {id} status is {status}, expect {expect}` | store/agent.go:38；agent.go:628(conflictErr 透传) |
| `PIPELINE_STAGE_ADVANCE_FAILED` | 500 | `pipeline advanced but feature stage failed: {err}` | agent.go:365,575(复合成功),607 |
| `PERCEPTION_RUNNING` | 409 | `perception already queued or running for repo` | server.go:1345；store/perception.go:18（sentinel `ErrPerceptionRunning` 挂码） |
| `PERCEPTION_NOT_FOUND` | 404 | `no perception task for repo` | server.go:1359 |
| `KB_NOT_FOUND` | 404 | `no knowledge base docs for repo (run perception first)` | MCP mcpserver.go:250,252 |
| `DESIGN_NOT_FOUND` | 404 | `design not found` | server.go:1655,1756,1806 |
| `DESIGN_DUPLICATE_KEY` | 409 | `design with same key exists in repo` | server.go:1717,1759 |
| `TEMPLATE_NOT_FOUND` | 404 | `template not found` | server.go:1976,2008 |
| `SPRINT_NOT_FOUND` | 404 | `sprint not found` | server.go:2613 |
| `SYSREQ_NOT_FOUND` | 404 | `system requirement not found` | server.go:2539,3120,3159 |
| `SPEC_VERSION_NOT_FOUND` | 404 | `spec version not found` | store/agent.go:494 |
| `SPEC_NOT_FROZEN` | 409 | `shard has no frozen spec` | store/agent.go:514 |
| `ARTIFACT_REPORT_MISSING` | 409 | `stage report missing: {kind}` | store/entities.go:783(探索),804(验收) |
| `ARTIFACT_SPEC_MISSING` | 409 | `spec artifact missing` | store/entities.go:890 |
| `ARTIFACT_PLAN_MISSING` | 409 | `plan artifact missing` | store/entities.go:938,947 |
| `RUN_NOT_FOUND` | 404 | `run/gate node not found` | server.go:2705,2728,2759,2833；store/workflow.go:123 |
| `RUN_STATE_INVALID` | 409 | `run {id} status {status} not pausable` | store/workflow.go:194 |
| `GATE_ROLE_REQUIRED` | 403 | `gate {node} requires role {role} to confirm` | server.go:2731,2762 |
| `GATE_NOT_WAITING` | 409 | `node {id} not in gate-waiting state` / `fork only from gate` | store/workflow.go:234,318 |
| `GATE_REASON_REQUIRED` | 400 | `rejection reason required` | store/workflow.go:237 |
| `SNAPSHOT_NOT_FOUND` | 404 | `snapshot not found` | server.go:1504,1508 |
| `PRD_NOT_FOUND` | 404 | `PRD not found` | server.go:3063 |
| `PLUGIN_REGISTRY_NOT_FOUND` | 404 | `plugin registry not found` | agent.go:689,762 |
| `PLUGIN_NOT_FOUND` | 404 | `plugin not found` | agent.go:898,923 |
| `PLUGIN_MARKETPLACE_INVALID` | 502 | `marketplace.json invalid: {err}` | agent.go:772,783 |
| `GROUP_NOT_FOUND` | 404 | `group not found: {name}` | store/auth.go:115 |
| `SETTING_UNKNOWN_KEY` | 400 | `unknown setting key: {key}` | store/entities.go:1115 |
| `GRAY_PERCENT_INVALID` | 400 | `gray percent must be 0-100` | store/entities.go:366,418 |

（注：域码节按前缀族组织共 20 族、37 码；与通用码 11 个合计 **48 码覆盖 148+33+22+191 个落点**。上表覆盖 server.go 全部 148 处与 agent.go 全部 33 处，逐行核对无遗漏。终局码数以 `internal/errcode/codes.go` 注册表为准——48 码；初版叙事按 49 计，系尾注「38 码」与上表实际 37 行不自洽所致，表为事实。）

落点补注（T7 落地、T12 回写）：`GATE_NOT_WAITING` 的 fork 变体落点（store/workflow.go `BranchFromGate`「fork only from gate」）在 T7 经 store 导出 sentinel `ErrGateNotWaiting` 挂码；server 侧 handleBranch 现对非 forkable 节点返 409 `GATE_NOT_WAITING`（`errors.Is` 分支后 `FailWrap`）。branch 的 missing-run 仍走 bodyErr 400——§3.2 上表 `RUN_NOT_FOUND` 的 server.go:2833 落点未覆盖该分支（落点表缺口，此处记录；genuine body errors keep the 400 exit）。

### 3.3 命名治理

1. 通用前缀白名单：`AUTH_ / PERM_ / VALIDATION_ / NOT_FOUND / CONFLICT / RATE_LIMITED / INTERNAL_ / UPSTREAM_`——新增通用码须入本表修订。
2. 域前缀须注册于 §3.2（现有：`FEATURE_ REPO_ REPO_FILE_ PIPELINE_ PERCEPTION_ KB_ DESIGN_ TEMPLATE_ SPRINT_ SYSREQ_ SPEC_ ARTIFACT_ RUN_ GATE_ SNAPSHOT_ PRD_ PLUGIN_ GROUP_ SETTING_ GRAY_`）。
3. `<资源>_NOT_FOUND` 是域码模式；裸 `NOT_FOUND` 仅作无法归域的兜底。
4. 新增错误先过 R1（能否通用码 + message 参数）→ 再考虑域码；禁止一次性码（只用一处的码优先并码）。

## 4. Go 侧设计

### 4.1 `internal/errcode` 包 API

```go
package errcode

type Code string

// 注册表：code → 默认 HTTP status + 英文消息模板（含 {placeholder}）
// 启动期由 init/单测校验：模板占位与 args 数量一致、码不重复注册。

func Register(code Code, status int, msgTemplate string) // 包内常量定义处调用
func RegisterSentinel(sentinel error, code Code)         // server 启动时挂 store/sense sentinel（DR3）

type Error struct {
    Code    Code
    Message string // 英文，已格式化
    Status  int
    cause   error  // 可为 nil；Unwrap 暴露给 errors.Is/As
}

func New(code Code, args ...any) *Error            // 消息取注册表模板格式化
func Wrap(err error, code Code, args ...any) *Error // cause 保留（errors.Is 穿透）
func (e *Error) Error() string                     // "PIPELINE_NOT_FOUND: pipeline 42 not found"
func (e *Error) Unwrap() error

func Of(err error) *Error      // errors.As 封装，未挂码返回 nil
func CodeOf(err error) Code    // 未挂码返回 ""
func HTTPStatus(err error) int // 未挂码返回 500

// fiber 出口（两形态，DR4）
func Fail(c *fiber.Ctx, code Code, args ...any) error         // 字面量站点一行替换
func FailWrap(c *fiber.Ctx, err error, code Code, args ...any) error // 透传站点一行替换
func Respond(c *fiber.Ctx, err error) error                   // ErrorHandler 终点，输出 {"error","code"}
```

### 4.2 `Respond` 解码顺序（单一出口）

1. `errors.As(err, &*Error)` → 用其 code/status/message；
2. sentinel 表 `errors.Is`（server 启动注册：`store.ErrNotFound→NOT_FOUND`、`store.ErrPerceptionRunning→PERCEPTION_RUNNING`、`sense.ErrTraversal/Binary/TooLarge→REPO_FILE_*`）→ 升格为带码 Error（原 err 作 cause，message 用 cause 的英文文本）；
3. `*fiber.Error` → 保留 status，code 按 status 映射：401→`AUTH_UNAUTHENTICATED`、403→`PERM_DENIED`、404→`NOT_FOUND`、其余→`INTERNAL_ERROR`（覆盖 require/bodyErr/panic 通道）；
4. 兜底 `INTERNAL_ERROR` 500。
   输出恒为 `{"error": "<EN>", "code": "<CODE>"}`；Respond 内附 `fmt.Printf("[error] %s %s code=%s: %v", method, path, code, cause)` 结构化日志（现状仅 panic 有日志）。

### 4.3 ErrorHandler 改造（server.go:198）

```go
ErrorHandler: func(c *fiber.Ctx, err error) error { return errcode.Respond(c, err) },
```
启动注册（server.New 内）：`errcode.RegisterSentinel(store.ErrNotFound, errcode.NOT_FOUND)` 等 5 条。

### 4.4 与既有 sentinel / errors.Is 分支的关系

- handler 现存 11 处 `errors.Is(err, store.ErrNotFound)` 分支（server.go 6 + agent.go 5）**迁移期原样保留**（红线），P1 改为 `return errcode.FailWrap(c, err, errcode.X_NOT_FOUND)` 后删除分支——分支删除是行为等价替换（同 status、message 由注册表英文模板生成）。
- store 层不感知 HTTP 与 errcode；其中文错误串 P1 全部英文化（如 `fmt.Errorf("store: pipeline %d status is %s, expect %s", ...)`），其中状态机守卫 6 处（agent.go:38/494/514、workflow.go:194/234/237、entities.go:534）升格为导出 sentinel 并挂域码，其余保持普通 error 由 handler 落码。

### 4.5 MCP 面（mcpserver.go 22 处）

`mcp.NewToolResultErrorf("[REPO_NOT_FOUND] repo %d not found", id)`——码前缀 + 英文消息，码复用注册表（参数无效→`VALIDATION_INVALID_PARAM`，repo 缺→`REPO_NOT_FOUND`，KB 缺→`KB_NOT_FOUND`，读取失败→`INTERNAL_ERROR`/`REPO_FILE_*`，经 `mcpReadErrMessage` 的 sentinel 分支改查 `errcode.CodeOf`）。MCP 客户端（agent CLI）按前缀解析；schema 不变。

## 5. 前端设计

### 5.1 http.ts（web/src/api/http.ts）

```ts
// 拦截器：
const code: string | undefined = err.response?.data?.code
if (code) (err as any).code = code
// 401 处理不变；toast 改为 errText(err, code)
export function errText(e: any, code?: string): string {
  const c = code || e?.code || e?.response?.data?.code
  if (c) { const t = i18n.global.t(`err.${c}`); if (t !== `err.${c}`) return t }
  return e?.response?.data?.error || e?.message || i18n.global.t('common.requestFailed')
}
// errMsg 保留为 errText 别名（71 处调用零改动）
```
回退链：`err.<CODE>` 词条 → 后端英文原文 → axios message → 通用失败文案（该兜底串迁入 i18n common）。

### 5.2 i18n（web/src/i18n/{zh-CN,en-US}.ts）

新增顶层 `err` 命名空间，键 = 码原样：
```ts
err: {
  'AUTH_INVALID_CREDENTIALS': '邮箱或密码错误',
  'AUTH_UNAUTHENTICATED': '未登录或会话过期',
  'PERCEPTION_RUNNING': '该仓库已有感知任务排队或执行中',
  // ... §3 全量 48 码 P1 补齐；P0 先入高频 ~15 码
}
```
en-US.ts 同步（值 = 英文消息，与注册表模板一致）。zh 缺词条回退英文原文（i18n 规格 tKey 模式复用）。

### 5.3 toast / ErrorState 带 data-code

- feedback.ts：`Toast` 增 `code?: string`；`toast(msg, type, code?)` 第三参可选（旧签名兼容）。
- FeedbackHost.vue：toast 节点渲染 `:data-code="t.code || undefined"`。
- http.ts 拦截器 toast 调用透传 code。
- ErrorState.vue：容器加 `:data-code="error?.code || error?.response?.data?.code"`；其固定中文后缀「。请检查网络连接后重试。」与默认标题「加载失败」属 UI 文案，移交 i18n 规格 P1 抽取（本规格不强制）。
- Login.vue:40、Audit.vue:122 直读 `data.error` 处改用 `errMsg`（自动获得 i18n 能力）。

## 6. 测试改造规范

### 6.1 Go 测试新规

1. 断言码：`require.Equal(t, errcode.PIPELINE_NOT_FOUND, errcode.CodeOf(err))`；断言包裹：`errors.Is(err, store.ErrNotFound)`（保留既有习惯）。
2. **禁止新增**对错误中文/英文文案的断言；既有 err.Error() 断言 P1 清零。
3. errcode 包自带单测：注册表完整性（48 码齐、status 与 §3 表一致）、Respond 四级解码顺序、Unwrap 穿透。

### 6.2 e2e 新规

1. 后端错误断言一律断码：`await expect(page.locator('.toast [data-code="AUTH_INVALID_CREDENTIALS"]')).toBeVisible()`。
2. auth.spec.ts:25 `toContainText('邮箱或密码错误')` → 上式替换（P0）。
3. 纯前端状态文案（如 `perceive.failed` 轮询超时）不是后端错误码，断言保持 UI 文案不变。
4. 其余全部中文 UI 断言（interactions-*/pages/navigation/permission 等）**零改动**（zh-CN 默认 locale 保证）。

### 6.3 受影响 Go 测试清单（18 处 err.Error() 断言）

| 文件:行 |
|---|
| internal/store/workflow_state_test.go:71,87 |
| internal/store/agent_store_test.go:553,556,559 |
| internal/server/agent_test.go:101 |
| internal/server/agent_shard_test.go:68,74,94 |
| internal/perception/agent_test.go:276 |
| internal/agent/plugins_test.go:215,230,243,254,281,350 |
| internal/agent/executor_test.go:43,299 |
| internal/server/filecontent_test.go（初版清单遗漏，T12 补录；断言已码化——`body.Code` 断 `REPO_FILE_*`） |

改造方式：断言目标从 `err.Error()` 文本改为 `errcode.CodeOf(err)`（store 返回的 sentinel 已挂码）或 `errors.Is`。

补录（T12 回写）：
- `internal/server/filecontent_test.go` 为 §2 现状清点遗漏文件，其 REPO_FILE_* 断言随出口码化一并改为码断言。
- **11 处无码留存**：agent_shard_test.go:68/74/94、agent_test.go:101、plugins_test.go:215/230/243/254/281/350、executor_test.go:43 保留英文子串断言（`strings.Contains(err.Error(), "english substring")`）——这些错误源（worktree push、插件市场 clone、shard 一致性等）无逐项域码，需先补后端码才能断码化（§11.3）。另 worktree_test.go:233 为 token 泄漏安全检查（读 `err.Error()` 判敏感串，非文案断言），executor_test.go:297、perception/agent_test.go:265 为注释提及。门禁 `make lint-error-codes` 检查 [3] 以「err.Error() 行零中文」封口增量。

## 7. 注释英文化边界与量级

| 范围 | 量级（中文行） | 处理 |
|---|---|---|
| Go 非测试注释（internal/ + cmd/） | 1597 | P2 全部英文化 |
| Go 非测试非注释中文（错误串/日志/字面量） | 882 | 错误串 191 处归 P1；日志与杂项字面量归 P2；internal/demo 业务样例数据**排除** |
| Go 测试文件（注释+断言串） | 1783 | 断言串 18 处归 P1；注释归 P2 |
| web/src TS/Vue 注释 | 711 | P2 全部英文化 |
| **排除**（红线） | — | views/*.vue 用户可见 UI 文案（i18n P1 管辖）；web/src/ui/labels.ts 与 zh-CN.ts 中文值（翻译表本体）；docs/**；e2e 断言用中文 UI 文案；audit detail 业务文本 |

**实际交付量级**（T12 终盘复核，git `cc68f18..HEAD` 21 commits）：Go 非测试注释 1745 行；Go 测试注释 788+13 行；web/src 注释 823 行，另 style.css 17 行由 T12 补译（历次清点只扫 .vue/.ts，.css 全数漏检）；Go 日志串 56 处；MCP `[CODE]` 前缀 22 站点；错误串 191 处（首轮）+ server 残留 56 处（复扫补译）。

## 8. 迁移分期（每期独立交付、全绿）

### P0（本次，~1 天）
1. `internal/errcode` 包 + 48 码注册表 + 单测。
2. ErrorHandler 改造 + sentinel 注册（5 条）——全量错误响应立即获得 code（未迁移站点经 3/4 级解码得到通用码）。
3. 高频路径显式挂码 ~20 站点：475/496（auth）、186/1324（body）、require/requireProject（149/161）、589/630、1345、1655/1717、266/287（feature/repo 404）、2731/2762、3234/3258。
4. 前端：http.ts code 解析 + errText + toast 三参 + FeedbackHost data-code + zh/en `err.*` 高频 ~15 码。
5. e2e auth.spec.ts:25 改 data-code 断言。
6. 验收：`go test ./...` 全绿；e2e 22 例全绿；curl 登录失败返回 `{"error":"invalid email or password","code":"AUTH_INVALID_CREDENTIALS"}`。

### P1（~2-3 天）
1. 181 处出口全量迁移（`Fail`/`FailWrap` 一行替换），删除已覆盖的 errors.Is 手写分支。
2. internal 全部 191 处中文错误串英文化（server/store/agent/knotapi/prddoc/perception/llm/sense/workflow/graph/ddl）；6 处状态机守卫升格 sentinel 挂码。
3. MCP 22 处 `[CODE]` 前缀英文化。
4. Go 18 处测试断言改码；`err.*` 字典全量 48 码；ErrorState data-code。
5. 验收：`grep -rn 'fmt\.Errorf\|errors\.New' internal --include='*.go' | grep -v _test | perl -CSD -ne 'print if /\p{Han}/'` 零输出；测试无 err.Error() 断言。

### P2（~1-2 天，机械批量）
1. Go 注释英文化 1597 + 1783 行、web 注释 711 行（perl 逐文件人工过审，禁止盲翻工具直出）。
2. Go 日志/Printf 中文串英文化。
3. 可选收敛：直写站点统一为 return error 形态（纯重构，行为不变）。

## 9. 验收

1. 任一错误端点响应形如 `{"error":"<EN>","code":"<CODE>"}`；`error` 恒英文，`code` ∈ §3 表。
2. zh-CN 下 toast 展示 `err.<CODE>` 中文；切 en-US 展示英文原文；缺词条回退英文不露键名。
3. 每站点 HTTP status 与迁移前一致（如 REPO_FILE_PATH_TRAVERSAL 仍 404、REPO_FILE_TOO_LARGE 仍 413；§3 落点表显式重分类的站点除外，见 §10.2）。
4. §8 各期验收命令通过；存量 e2e 非错误断言零改动全绿。
5. ~~CI 可加 grep 门禁（可选）~~ 已固化（T12）：`make lint-error-codes` 四查零容忍（裸 fiber.Map 出口 / 中文错误串 / err.Error() 中文断言 / 注释中文表意字符），并挂入 `make test`；余量白名单见目标注释与 §11。

## 10. 风险红线

1. **契约兼容**：`error` 字段类型（string）与语义不变，`code` 纯新增；P0 上线前后旧前端/旧 e2e 均可工作（无部署顺序耦合）。
2. **HTTP status 冻结**：码化不改任何站点 status，避免破坏按 status 分支的调用方与监控。**除 §3 落点表显式重分类外**（sysreq GetRepo 400→404、advance 复合失败 409→500、sense-repo 502→500 等，落地时逐项核录）。
3. **sentinel 兼容**：store 导出 sentinel 名与 `errors.Is` 语义不变；`ErrNotFound` 仍为 `gorm.ErrRecordNotFound` 别名。
4. **e2e 非错误断言不破**：UI 中文断言依赖 zh-CN 默认 locale，本规格不触碰 UI 文案。
5. **MCP 契约**：CallToolResult 结构与文本通道不变，码仅作 `[CODE]` 文本前缀。
6. **audit 兼容**：审计 detail 格式不变（rbac.denied 仍记 action/method/project 英文串），码不强制入审计。
7. **SSE**：`error` 事件仅增 `code` 字段（additive）。
8. **英文化边界**：views UI 文案、labels.ts/zh-CN.ts 值、docs、demo 数据、e2e UI 断言不在范围——越界即破坏产品中文界面。
9. **迁移期混排**：P0 后未迁移站点的 message 可能仍是中文（经 3/4 级解码），属已知过渡态；P1 完成后由门禁 grep 封口。

## 11. 后续跟进（T12 登记，不在本规格范围）

1. **占位模板 i18n 参数化**：`err.<CODE>` 词条无参数通道，带参 message（如 `PIPELINE_ALREADY_RUNNING` 的 `#{id}`）在 zh-CN 下只能整句英文直出；需评估 code+params 契约（响应加 `params` 字段 vs 词条模板插值）。
2. **产品中文串决策**：CLI banner/用法文本（cmd/sentia/main.go）、admin 初始显示名「系统管理员」等为产品文案性质中文，保留待产品裁定，不默认英文化。
3. **11 处无码测试断言留存**：见 §6.3 补录——错误源（worktree push、插件市场 clone、shard 一致性等）无逐项域码，先补后端码再断码化。
4. ~~**全角标点残留 ~12 行注释**~~ 已收敛（终审顺修）：、。「」等（U+3000/U+FF00 段）终审实测 12 行 / 18 处、9 个文件（rbac_helpers.go、claude.go、model/types.go 等），已全部替换为对应半角；门禁检查 [4] 随之从表意区间 `[\x{4E00}-\x{9FFF}]` 收紧为 `[\p{Han}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]`。
5. **源码类型盲区**：注释清点历次只扫 .vue/.ts，style.css 17 行全漏（T12 补译）；后续新增源码类型（.scss/.html 等）需同步扩门禁 [4b] 的 find 范围。
6. **GetRepo 任意 DB 错误归 404**：server.go:1112/1138（handleRepoGroups / handleSetRepoGroups 前置存在性检查）对 `s.St.GetRepo(id)` 返回的任意错误一律 `FailWrap` 为 `REPO_NOT_FOUND`(404)——非 record-not-found 的 DB 故障同样被归 404；改判需按 `errors.Is` 分流（not-found→404、其余→500），属行为变更另办（本规格 §10.2 status 冻结红线内不动）。
7. **web/src/ui/ 共享组件产品文案**：~110 行中文（DataTable、RepoBrowser、ScanImportDialog 等）为用户可见产品文案，归 i18n 规格 P1 管辖（DR8 边界补记：views/*.vue 之外，web/src/ui/ 共享组件的 UI 文案同样不在本规格英文化范围）。
