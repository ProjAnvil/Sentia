# SCV agent-mode 文档生成集成设计（Sentia × scv/engine v0.14.x）

## 2026-12-13 兼容更新：SCV v0.15.0 后的 main

Sentia 的 `go.mod` 通过 `tool github.com/projanvil/scv/cmd/scv` 锁定 `e557c6b46209`（Go 解析为 `v0.15.1-0.20261213150637-e557c6b46209`）。新版 `internal/core/sdk` 和 supervisor 不允许外部 Go 模块导入，因此新版通过 `scv run` 的 NDJSON 协议接入。仅 Unix 旧版 Python 运行时的宿主 Agent 注入仍用最后公开的 `scv/engine v0.14.4`，保留原来的四文档能力；仅安装原生包不会自动启用此注入路径。

将完整的 SCV 原生包安装在 `<Sentia 启动数据目录>/scv`，包括 `bin/scv`、`perception/dist/scv-perception` 和 `perception/dist/loader/perception-loader`。如需使用锁定提交的 CLI，在 Sentia 仓库执行 `go build -o <启动数据目录>/scv/bin/scv github.com/projanvil/scv/cmd/scv`；仅编译 CLI 不会安装分析器和加载器。`SENTIA_SCV_BIN` 只覆盖程序路径。Sentia 将 `SCV_HOME` 和 `--scv-home` 固定在实例目录；不必修改用户的 shell 配置。

`storage.dataDir` 切换或迁移不再移动 `scv/`。若旧版本已将其迁走，请停服并备份两个目录，确认目标为空后再将旧目录恢复到启动目录下；若两边都有数据，先按仓库核对，不自动覆盖。独立安装的 `~/.scv` 仅用于只读发现，不是扫描输出目录。

以下为原设计记录。

- 日期：2026-11-15
- 状态：P0 已实施（2026-11-15；ADR-2 经 v0.14.2/v0.14.3/v0.14.4 三个引擎补丁版落地，见 §3 实施记录）
- 范围：Sentia 在 scan 链中接入 SCV v0.14.1 引入的 agent-mode doc generation——宿主把自己的 langchain-golang agent 注入引擎，由引擎在 generating 阶段产出 README / SUMMARY / ARCHITECTURE / FILE_INDEX 四份文档；模型、system prompt、tools、凭据全部留在宿主 agent 内。
- 阅读前置：`docs/specs/2026-11-14-scv-scan-frontend-plan-spec.md`（scan 链/进度端点现状）、`docs/specs/2026-11-12-error-code-system-spec.md`（错误码体系）。

---

## 0. 事实核实（设计输入，全部经代码验证）

| # | 事实 | 出处 |
|---|---|---|
| F1 | Sentia `go.mod` 已是 `github.com/projanvil/langchain-golang v0.14.0`（本任务前提中的"v0.13.0 待升级"已过时，无需改动） | `Sentia/go.mod:18` |
| F2 | Sentia `go` 指令为 1.27.3 ≥ engine 要求的 1.27.2，满足 | `Sentia/go.mod:3`、`SCV/engine/go.mod:3` |
| F3 | engine 依赖 `langchain-golang v0.13.0`、`fiber v2.52.9`、`cobra v1.10.2`；MVS 会提升到 Sentia 已有的 v0.14.0 / v2.52.16，cobra 为新增传递依赖 | `SCV/engine/go.mod` |
| F4 | `supervisor.New(ctx, cfg config.Config)`、`RunWithDocs(ctx, req run.RunRequest, docs run.DocGenerator)` 的参数类型全部位于 `engine/internal/{config,run}` 下；**外部模块（module `sentia`）既不能 import 这些包、也不能构造参数值**。已用最小探针模块实证：`use of internal package github.com/projanvil/scv/engine/internal/config not allowed`；`supervisor.New(ctx, nil)` 报 `cannot use nil as config.Config value`。目前仅 `AgentInvoker` 以别名导出（`supervisor.go:51`） | `SCV/engine/supervisor/supervisor.go` + 编译探针 |
| F5 | run pipeline 中 `docgenOn := cfg.LLM != nil`（run.go:170），generating 阶段仅在 `docgenOn && docs != nil` 时进入（run.go:230）——**agent 模式也必须让 config 携带 llm 节**（command 字段被忽略），否则 silent structure-only | `SCV/engine/internal/run/run.go` |
| F6 | pipeline 无条件调用 `SetProcessGroup()`（run.go:135）→ **in-process 运行会把宿主进程移入自己的进程组**（pgid == 宿主 pid），此后终端 Ctrl-C / 外部组信号不再到达宿主（engine README known issue #4）。效果持续于进程生命周期，不会自动恢复 | `SCV/engine/internal/run/run.go`、README |
| F7 | `JobHandle.Cancel` 走派生 context 取消（不会像外部 `jobs cancel` 那样杀宿主进程组）；`Events(since)` 游标轮询返回 `[]job.Event`；`job.Event`/`job.EventError` 字段与 `scvrun.Event`/`scvrun.EventError` 完全同构（id/seq/ts/type/stage/detail/error{code,message,retryable,log_tail}），转换即逐字段直拷 | `supervisor.go:274-333`、`internal/job/events.go:30-48` |
| F8 | `AgentDocGenerator(invoker, lang)`：lang 空默认 `"zh"`（映射 zh-cn 资产目录）；`cfg.LLM.TimeoutS>0` 时覆盖 per-attempt 超时、`cfg.LLM.Retry` 覆盖重试、command 忽略；`env.Discover` 失败或无 perception root 是**显式 error**（agent 模式绝不静默降级为 structure-only） | `supervisor.go:211-234` |
| F9 | docgen agent 模式：4 份文档固定顺序 readme→summary→architecture→file_index；payload = `taskHeader`（command 模式环境契约的等价块）+ analyzer skill + structure summary + 模板，**单条 Human 消息**；取回复中**最后一条 assistant 消息**写入；每 attempt 发 `stage_started/stage_finished`（detail.doc / detail.attempt）；失败类型化 `*docgen.Failure{Code: DOCGEN_FAILED \| STAGE_TIMEOUT}`；`Retry` = 额外尝试次数；超时默认 600s | `SCV/engine/internal/docgen/docgen.go` |
| F10 | `agents.CreateAgent(model, toolList, opts...)`（create_agent.go:670）；`(*Agent).Invoke(ctx, []messages.Message) ([]messages.Message, error)`（:963），结构满足 `AgentInvoker`；v0.14.0 新增顶层 `deepagents` 包（本任务不用）；v0.13.0→v0.14.0 `core/messages` 的 `RoleHuman/RoleAI/Human/AI/Text` 稳定 | langchain-golang v0.14.0 模块缓存 |
| F11 | `scvrun.Runner` 成熟能力：per-project in-flight map、跨进程 flock 探针 `LockHeld`（孤儿 run 判定）、子进程组信号 + WaitDelay、exit-code→sentinel 映射、`Detect()`（binary 缺失→nil→静默降级）、`ensureConfig`（config.json 不含 llm 节，structure-only） | `Sentia/internal/scvrun/scvrun.go` |
| F12 | scan 链：`POST /repos/:id/scan`（body `{force}`）**同步**调 `SenseRepo`；SCV 步骤 `runScvStructure` 是 partial-success（失败进 stats map，scan 恒 200）；进度走 `GET /repos/:id/scan/progress`（词汇 running/done/failed/skipped/idle + engine 孤儿探针）；前端 `useRepoScan`/`ScanStatusInline` 轮询 | `Sentia/internal/server/server.go:1653-1689,1873-1893` |
| F13 | native 链恒产 kb 四件套（`sense.KBDocs`→`SaveKBDoc`+`IndexEntity`）；`FILE_INDEX` 机器生成保护（D-KB1，PUT kb 拒绝手工创建该 kind） | `server.go:1605-1611,2164-2183` |
| F14 | errcode 现有 62 码，SCV_ 族 8 码已注册并绑定 scvrun sentinels（`server.go:120-126`）；i18n `err.SCV_*` zh/en 双侧已有（zh-CN.ts:125-132）；`make lint-error-codes` 四查零容忍（裸出口/中文错误串/中文断言/**中文注释**） | `internal/errcode/codes.go`、`web/src/i18n/` |
| F15 | `perception.NewChatModel(st)`：从 Settings 读 `llm.base/llm.model/llm.key`（key 走 vault 解密），OpenAI-compatible，HTTP 超时 120s；`llm.base` 空 → 显式 error。Settings 无 llm 超时/重试键 | `internal/perception/agent.go:57-72`、`internal/store/entities.go:1187-1204` |
| F16 | 测试手法可借鉴：SCV 的 `fakeInvoker`/`stubAgent`（实现 `Invoke` 即可注入）+ `SCV_DOCGEN_ASSETS` 固定资产；Sentia `make test` = 编译 + lint-error-codes，`make cover` = `go test -cover` 报告（无硬性数字门槛；engine 自身门槛 ≥80%） | `docgen_agent_test.go`、`supervisor_agent_test.go`、两仓 Makefile |

---

## 1. 目标与非目标

**目标（P0 最小闭环）**
1. LLM settings 已配置（`llm.base` 非空）且 perception runtime 就位的部署上，`POST /repos/:id/scan` 自动走 in-process agent-mode：一次引擎运行同时产出结构图与四份 AI 文档，落盘 `<DataDir>/scv/analysis/r<repoID>/`。
2. 降级链完整：agent-mode 不满足条件时行为与现状完全一致（subprocess structure-only → native sense），零配置部署不引入新失败。
3. 进度可见：现有 progress 端点与前端组件不改契约即可显示 generating 阶段。
4. 失败可诊断：docgen 失败进 partial-success stats（带错误码），scan 仍 200；新增 2 个错误码并进 i18n。
5. 凭据不出宿主：引擎只见 agent 接口，`llm.key` 不进引擎 config、不进子进程环境。

**非目标（P1 或更晚）**
- 文档读回展示 / KB 摄取（见 §8 P1）。
- `llm.timeout_s`/`retry` 的 Settings 化（P0 用固定预算，见 ADR-3）。
- deepagents / 带 tools 的文档 agent（README 明确建议 tool-less；YAGNI）。
- scan POST 异步化、UI e2e。

---

## 2. ADR-1：进程模型——并存，不替换

**决策**：新增窄路径 in-process agent-mode（`internal/scvembed`），**保留** `scvrun` subprocess structure-only 路径与 native sense 兜底。每次 scan 恰好选一条 SCV 路径，由条件决定：

```
runScvStructure(repoID, root, force, lang)          // server.go，扩展为三选一
  ├─ s.scvembed != nil && s.scvembed.Active()  →  scvembed.Run(...)     【P0 新增，engine:"agent"】
  ├─ s.scv != nil && s.scv.Available()         →  scvrun.Run(...)       【现状不变】
  └─ else                                      →  {"available": false} 【现状不变】
```

**激活条件（Active()，廉价 FS 探测，无引擎调用）**
- `llm.base` 非空（经 `NewModel()` 成功判定——settings 页改动即时生效，与 perception `Deps.NewModel` 同理由）；
- `<DataDir>/scv/perception/perceive.py` 存在（runtime 就位）；
- **不要求 scv binary**——in-process 直接 import engine 模块，binary 缺失不影响 agent-mode（这是对 `scvrun.Available()` 条件的刻意收窄）。

**降级链**（每层静默落到下一层，与现状语义一致）：
```
in-process agent-mode（structure + 4 docs）
  └─ 条件不满足 → subprocess structure-only（scvrun 现状，binary+runtime 就位时）
       └─ 引擎整体缺席 → native sense（恒在的基线：kb 四件套 + 向量索引）
```

**理由与权衡**
- agent-mode **只能** in-process：`AgentInvoker` 是进程内接口，无法跨进程注入；命令模式替代方案会把 `llm.key` 泄入引擎继承环境（违背引擎 key-custody 原则），否决。
- 替换（全面 in-process 化）被否决：丢失 scvrun 的子进程隔离、exit-code 映射、`Detect()` 零配置降级、孤儿 run 探针的既有语义；且 F6 的进程组副作用会波及所有 scan。
- 并存的代价：同一 scan 入口出现两条引擎路径、共享 `<DataDir>/scv` home 与 per-analysis-dir flock。**互斥性由引擎 flock 跨进程保证**（两路径用同一 `<home>/analysis/<project>/.scv-lock`），进程内再由各自 in-flight map 兜 spawn 前窗口；`LockHeld` 孤儿探针对 in-process 运行同样有效（flock 由 Sentia 进程持有→探针报 running；Sentia 崩溃→flock 自动释放→idle）。
- 未配 LLM 的存量部署行为零变化——这是最小风险分布：新能力只出现在"新条件成立"的部署上。

## 3. ADR-2：前置依赖——需要 engine v0.14.2 补门面别名（P0 阻塞项）

**背景（F4，实证）**：v0.14.1 的 `supervisor` 门面参数类型（`config.Config`、`run.RunRequest`、`run.DocGenerator`）定义在 `engine/internal/` 下，Go 的 internal 可见性规则使外部模块无法 import 也无法构造——**README 宣称的外部宿主嵌入 API 在 v0.14.1 上实际不可调用**（仅 `AgentInvoker` 已别名导出）。

**决策**：向引擎提 5 行补丁（追加到 `engine/supervisor/supervisor.go`，纯增量、不破坏 v0.14.1 行为），以 **v0.14.2** tag 发布；Sentia `go.mod` 直接依赖 v0.14.2：

```go
// façade type re-exports: external hosts cannot import engine internal
// packages, so the embedding surface must be nameable at this package.
type Config = config.Config
type RunRequest = run.RunRequest
type DocGenerator = run.DocGenerator
type Event = job.Event
```

Sentia 侧全部经 `supervisor.Config{...}` / `supervisor.RunRequest{...}` / `supervisor.AgentInvoker` 构造与传递；`handle.Events` 返回的 `[]job.Event` 以 `:=` 推断使用（配合 `supervisor.Event` 别名可命名），逐字段拷成 `scvrun.Event`（F7，字段同构）。

**被否决的替代方案**
- 本地 fork + `replace`：路径相同的 internal 规则不变，且引入长期维护漂移。
- `go:linkname` / 反射构造：不可维护，直接排除。
- 退回命令模式（引擎 llm.command 指向 Sentia 提供的 helper 子命令）：API key 须进引擎环境并被整个 perceive 子树继承，key custody 倒退；且多一个待分发二进制。

**后果/风险**：P0 被引擎补丁发布节奏阻塞（预计成本极低：别名 + tag）；若引擎短期不发版，fallback 是临时 `replace` 指向含别名的引擎 commit（仅本地/CI，合入主干前移除）——设计上不允许长期 replace。

**实施记录（2026-11-15）**：补丁实际分了三刀发布——
- **v0.14.2**：`Config`/`LLM`/`RunRequest`/`DocGenerator`/`Event` 五个别名（外部探针模块实证可构造、可调 `AgentDocGenerator`）；
- **v0.14.3**：`RunResult` —— `JobHandle.Wait` 的返回类型不具名则宿主侧无法给 fake handle 写签名（coverage seam 需要）；
- **v0.14.4**：`EventError` —— 测试要能脚本化构造失败的 `job_result` 事件。
每版均过引擎全套测试 + 双 tag（`vX` / `engine/vX`）。经验教训：嵌入门面上"跨 API 边界的类型"必须全部具名导出，否则宿主测试性直接受限。

## 4. ADR-3：agent 构建与预算

**构建**（新包 `internal/scvembed`）：

```go
// internal/scvembed/agent.go
// NewDocAgent builds the host-side doc agent: tool-less (the document
// payload is self-contained; tools only burn turns — engine README) and
// checkpoint-free (a checkpointer would share thread state across the
// four per-document Invoke calls and let documents pollute each other).
func NewDocAgent(model language.ChatModel) (*agents.Agent, error)
    // agents.CreateAgent(model, nil) — no system prompt, no tools, no checkpointer;
    // the engine delivers analyzer skill + structure summary + template as the
    // single Human message per document (F9). The perception agent (MCP tools,
    // event middleware) is NOT reused here by design.
```

- model 复用 `perception.NewChatModel(st)`（P0 不加新 Settings 键）。每次 scan 新建 model + agent——settings 改动即时生效，构建成本可忽略。
- **模型不可用的两层语义**：
  - `llm.base` 为空 → `Active()==false` → 路径选择直接落到 subprocess/native（**不是错误**——未配置是零配置默认，与 `scvrun.ErrUnavailable` 的"absence is the zero-configuration default"语义对齐）；
  - 已配置但模型故障（HTTP 4xx/5xx、超时）→ agent-mode 已激活，docgen 按 attempt 重试后以 `DOCGEN_FAILED` 失败 → partial success，scan 仍 200，stats.scv.error 携带 `SCV_DOCGEN_FAILED`。
- **透传与否**：`llm` 节 timeout_s/retry **不**从 Sentia Settings 透传（P0 无对应键），由 scvembed 以**内存 Config** 固定给出（不落 `<DataDir>/scv/config.json`，避免与 `scvrun.ensureConfig` 的 structure-only 配置互相污染）：

| 参数 | 值 | 依据 |
|---|---|---|
| `LLM.Mode` | `"agent"`（语义标注，command 为空） | F5：pipeline 要求 `cfg.LLM != nil` 才进 generating |
| `LLM.TimeoutS` | 300 | 单 attempt = tool-less agent 一次模型调用（HTTP 120s 上限，F15），300s 充裕；600s 默认值对无工具 agent 过宽 |
| `LLM.Retry` | 1（共 2 attempts/文档） | 吸收瞬时模型抖动；引擎重试语义已被 `docgen_agent_test.go` 覆盖 |
| 整 run 墙钟 | 60 min（scvembed 侧定时器） | 上界 = perceive（沿用 scvrun 20 min 经验值）+ 4 文档 × 2 attempts × 300s = 40 min，留余量 |

P1 若需可调，再增设 Settings 键（`llm.docgen_timeout_s` 等，进 `KnownSettings` + 设置页），本设计预留但不在 P0 实现。

## 5. ADR-4：进程组副作用治理（F6）

**决策**：`scvembed.Runner` 在 `New` 时捕获基线 `os.Getpgrp()`；每次 agent-mode run 结束且 **in-flight 归零**后，best-effort `syscall.Setpgid(0, baselinePgid)` 恢复原组（失败仅记日志——原组 leader 退出等边缘场景下恢复不可能，不升级为错误）。unix 构建 tag 拆分（`proc_unix.go`/`proc_other.go`，与 engine/scvrun 同款做法）。

**安全性论证**：in-process 取消走派生 context（`JobHandle.Cancel`，F7），与组信号无关；恢复组不干扰引擎自身的取消路径。并发多项目 run 重叠期间进程停留自有组（窗口期 Ctrl-C 失效），是已文档化的残余风险。

**权衡**：接受"运行期间终端组信号不可达"比"永久不可达"（v0.14.1 现状）严格更优；彻底修复需引擎把 `SetProcessGroup` 改为可配（列入 §11 开放问题，不阻塞 P0）。部署侧须知：服务管理器应按 PID 而非组发信号（systemd `KillMode=process/mixed`、docker 默认即如此）。

## 6. 组件设计与接线

### 6.1 新包 `internal/scvembed`

```go
// internal/scvembed/embed.go — 关键签名
type Deps struct {
    Root     context.Context                       // server 生命周期（supervisor 根 ctx；关闭即 unwind 全部 run）
    Home     string                                // <DataDir>/scv，与 scvrun 共用
    NewModel func() (language.ChatModel, error)    // 复用 perception.NewChatModel
    Timeout  time.Duration                         // 整 run 墙钟，0 → 60min
}
func New(d Deps) *Runner                 // Supervisor 懒构建（sync.Once），不在此探测环境
func (r *Runner) Active() bool           // §2 激活条件；nil-safe
func (r *Runner) Run(ctx context.Context, source, project string, force bool,
                      lang string, onEvent func(scvrun.Event)) (*Result, error)

type Result struct {                     // 与 scvrun.Result 对齐 + 文档产物
    JobID, State            string
    Skipped                 bool
    SkippedReason           string
    AnalysisDir             string
    Stages, Degraded        []string
    Docs                    []string    // 四份文档绝对路径（引擎 RunResult.Docs 透传）
    Lang                    string
}

// internal/scvembed/errors.go — 仅两个新 sentinel；其余复用 scvrun 家族（见 §7）
var (
    ErrDocGenFailed = errors.New("scvembed: agent doc generation failed") // DOCGEN_FAILED
    ErrStageTimeout = errors.New("scvembed: doc stage timed out")         // STAGE_TIMEOUT
)
```

**Run 流程**（序贯步骤，非完整代码）：
1. per-project in-flight guard（命中 → `fmt.Errorf("%w: %s", scvrun.ErrLocked, project)`，复用既有 sentinel 与 409 语义）。
2. `NewDocAgent(r.NewModel())`；`supervisor.Config{ScvHome: Home, StructureAnalysisEnabled: true, DeepAnalysisEnabled: false, LLM: &supervisor.ConfigLLM{Mode:"agent", TimeoutS:300, Retry:1}}`（别名落地后即 `supervisor.Config`/其内嵌 llm 结构；Structure/Deep 与 `scvrun.ensureConfig` 写盘值一致，行为面不漂移）。
3. `sup.AgentDocGenerator(agent, lang)`——`env.Discover` 失败在此显式报错（F8），映射为 `scvrun.ErrEnvIncomplete`。
4. `sup.RunWithDocs(ctx, supervisor.RunRequest{Source: source, Project: project, Lang: lang, SkipUnchanged: true, Force: force}, docs)`（对应现 subprocess 参数 `--skip-unchanged`/`--force`；skip 语义引擎侧已 docgen 感知，F5）。
5. 进度泵 goroutine：`since:=0` 循环 `handle.Events(ctx, since)` → 每条 `job.Event` 逐字段拷为 `scvrun.Event` → `onEvent` → `since=last Seq`；2s 间隔，`Wait` 返回后收尾排空一次。**事件词汇与 NDJSON 流完全一致**（stage_started/stage_finished/degraded/job_result），server 端现有 `scanStage/scanDegraded/scanJob` 接线零改动（F12）。
6. 墙钟定时器触发 `handle.Cancel`（幂等，终态后调用报错可忽略）。
7. `res, err := handle.Wait(ctx)`；错误映射见 §7；成功时从终态事件 detail 取 `analysis_dir`、`perception_status`，从 `res.Docs` 取文档路径。
8. defer：in-flight 释放后触发 §5 的组恢复。

### 6.2 server 接线（`internal/server/server.go`）

```
POST /repos/:id/scan（handleScanRepo，同步，body {force}）        【不变】
 └─ SenseRepo
     ├─ native sense 链（file index + kb 四件套 + 向量索引）        【不变，恒为基线】
     └─ runScvStructure(repoID, root, force, lang)                【扩展为路径选择器】
         ├─ agent-mode → scvembed.Run → stats{engine:"agent", job, state, stages,
         │                analysis_dir, graph, graph_path, docs:[...4 paths], lang,
         │                degraded?, skip_reason?, error?{code,message}}
         ├─ subprocess → scvrun.Run → stats（现状字段，engine 缺省不新增）
         └─ 引擎缺席 → {"available": false}
 GET /repos/:id/scan/progress                                      【契约不变】
 GET /repos/:id/structure                                          【不变】
```

- `Server` 增加 `scvEmbed *scvembed.Runner` 字段；`New()` 中与 `scvrun.Detect` 并列构建（`Deps{Root: serverCtx, Home: <DataDir>/scv, NewModel: func() (language.ChatModel, error){ return perception.NewChatModel(st) }, Timeout: 60*time.Minute}`）。
- `New()` 注册两个新 sentinel：`errcode.RegisterSentinel(scvembed.ErrDocGenFailed, errcode.SCV_DOCGEN_FAILED)`、`...ErrStageTimeout, errcode.SCV_STAGE_TIMEOUT)`（紧随现有 scvrun 家族注册块 server.go:120-126）。
- **lang 解析（ADR，任务问题 4）**：P0 在 `handleScanRepo` 入口按 `Accept-Language` 解析（`c.AcceptsLanguages("zh", "en")`，命中 `zh*` → `"zh"`，`en*` → `"en"`，无匹配/缺省 `"zh"` 与引擎默认及 Sentia zh 优先的 i18n 姿态一致），沿调用链传入 `runScvStructure`；不新增请求参数、不落库。**实施修正**：fiber 的 `c.Accepts` 不可用于语言——它对任何不匹配的 header 都回退到第一个参数（实测 en-US 头也返回 "zh"），必须用 `AcceptsLanguages`（前缀匹配 en-US→en，无匹配返回 ""，由 scanLang 落回 "zh"）。P1 若引入用户级 locale 设置（i18n spec 演进），替换为用户偏好优先。
- stats `scv` map 的 agent 路径新增键 `engine:"agent"`、`docs`、`lang`；subprocess 路径不新增键（前端可按 `docs` 存在性展示徽标，i18n 见 §9）。

### 6.3 产物落盘与读回边界（任务问题 3 的 P0/P1 切分）

- P0：四份文档由引擎写至 `<DataDir>/scv/analysis/r<repoID>/{README,SUMMARY,ARCHITECTURE,FILE_INDEX}.md`，scan 响应 stats 携带路径；**不做读回端点、不摄取进 KB**——native 链仍恒写 kb 四件套（F13），agent 文档与 KB 手工编辑（`PUT /repos/:id/kb/:kind`）互不覆盖，规避前端 spec 已识别的"恒 force 覆盖手工编辑"隐患。
- P1（§8）：只读端点 `GET /repos/:id/scvdocs`（列表：kind/mtime/size）+ `GET /repos/:id/scvdocs/:kind`（markdown 正文，复用 sense 读侧的 traversal 防护），以及可选 KB 摄取策略（仅覆盖"非手工编辑过"的 kind；`FILE_INDEX` 维持 D-KB1 机器生成保护）。

---

## 7. 错误码与事件映射（任务问题 5）

**新增 2 码**（62 → 64，均注册 + i18n 双侧）：

| Code | HTTP | 模板 | 绑定 sentinel |
|---|---|---|---|
| `SCV_DOCGEN_FAILED` | 502 | `"SCV agent document generation failed: {err}"` | `scvembed.ErrDocGenFailed` |
| `SCV_STAGE_TIMEOUT` | 504 | `"SCV document stage exceeded its time budget"` | `scvembed.ErrStageTimeout` |

**引擎事件/错误码 → sentinel 映射表**（scvembed 内实现，替代 scvrun 的 exit-code 映射；来源 = `Wait` err + 终态事件的 `error.code`，后者携带精确码如 `STAGE_TIMEOUT`，F9/run.go:237-249）：

| 引擎事件码 | sentinel（复用） | errcode | 备注 |
|---|---|---|---|
| `ENV_INCOMPLETE` | `scvrun.ErrEnvIncomplete` | SCV_ENV_INCOMPLETE | 含 AgentDocGenerator 的 Discover 失败 |
| `WORKFLOW_LOCKED` | `scvrun.ErrLocked` | SCV_RUN_LOCKED | 跨路径 flock 冲突 |
| `VERSION_INCOMPATIBLE` | `scvrun.ErrVersionIncompatible` | SCV_VERSION_INCOMPATIBLE | in-process 下模块与 runtime 同仓发布，概率低但保留 |
| `CANCELLED` / `context.Canceled` | `scvrun.ErrCancelled` | SCV_CANCELLED | run 被取消（`handle.Cancel`/server 关闭） |
| 墙钟触发（scvembed 定时器） | `scvrun.ErrTimeout` | SCV_TIMED_OUT | 我们主动 Cancel，语义按预算超限归类 |
| `DOCGEN_FAILED` | `scvembed.ErrDocGenFailed`（新） | SCV_DOCGEN_FAILED | 消息含 doc/attempt/引擎文本 |
| `STAGE_TIMEOUT` | `scvembed.ErrStageTimeout`（新） | SCV_STAGE_TIMEOUT | 单文档 attempt 预算耗尽 |
| 其余（`CLONE_FAILED`/`ANALYZER_FAILED`/`FINALIZE_FAILED`/未识别） | `scvrun.ErrRunFailed` | SCV_RUN_FAILED | 消息保留引擎事件码与 log_tail |

所有失败经 `scvErrorDetail`（server.go:1704）进 partial-success stats——**scan 永不因 SCV 步骤变成非 200**（F12 既有约定不变），错误码供前端 `err.*` 词典渲染。注意实现约束：引擎错误类型（`*docgen.Failure`、run sentinels）均在 internal 包，**映射只能基于事件字符串码与 Wait err 文本**，字符串常量在 scvembed 内集中定义并由单测钉死（防引擎改名漂移）。

---

## 8. P0 / P1 划分

**P0（本轮，最小闭环）**
1. 引擎侧 v0.14.2 门面别名（ADR-2，外部阻塞项）。
2. go.mod 变更（§10）。
3. `internal/scvembed`：Deps/Runner/Active/Run、NewDocAgent、事件转换、错误映射、进程组守护、墙钟（§4-§7）。
4. server 接线：字段构建、sentinel 注册 ×2、`runScvStructure` 路径选择、lang 解析、stats 扩展（§6.2）。
5. errcode ×2 + i18n zh/en ×2（§9）。
6. 单测 + opt-in 集成测试（§测试）。

**P1（后续迭代，按序）**
1. `GET /repos/:id/scvdocs(/:kind)` 只读端点 + 前端展示位（Repo 详情或 KB 页新 tab，UI 归属见开放问题）；向量摄取（IndexEntity，EntityType 区分 `scvdoc`）。
2. KB 摄取策略（尊重手工编辑标记；FILE_INDEX 保护不变）。
3. Settings 化 docgen 预算键（`llm.docgen_timeout_s`/`llm.docgen_retry`，进 KnownSettings + 设置页 + 校验）。
4. 进度粒度增强：`ScanStatusInline` 将 generating 阶段渲染为 `generating:readme`（detail.doc 直通，需前端词典加 4 个 doc 名键）。
5. 用户级 locale 设置替代 Accept-Language。
6. scan POST 异步化评估（agent 模式拉长同步请求时长）。
7. 引擎侧：`SetProcessGroup` 可配化 / supervisor 暴露 sink 直通（省掉 2s 轮询）——上游提案，非 Sentia 仓工作。

---

## 9. i18n（任务问题 7）

`web/src/i18n/zh-CN.ts` / `en-US.ts` 双侧同步（parity 测试强制）：

| 键 | zh-CN | en-US |
|---|---|---|
| `err.SCV_DOCGEN_FAILED` | AI 文档生成失败（SCV agent 模式） | AI document generation failed (SCV agent mode) |
| `err.SCV_STAGE_TIMEOUT` | 单份文档生成超时 | A document exceeded its generation budget |
| `scan.scv.docs`（P0 可选，stats 徽标） | 已生成 4 份 AI 文档 | 4 AI documents generated |

P1 的 doc 名键（readme/summary/architecture/file_index）随进度粒度增强一并加入。

---

## 10. go.mod 改动（任务约束项）

```diff
 module sentia
 go 1.27.3                                   // F2：≥ engine 的 1.27.2，不动
 require (
+   github.com/projanvil/scv/engine v0.14.4  // ADR-2：v0.14.1 门面参数类型在 internal/ 下外部不可构造；v0.14.2/3/4 三版补齐别名（Config/LLM/RunRequest/RunResult/DocGenerator/Event/EventError）
    github.com/projanvil/langchain-golang v0.14.0  // F1：已在 v0.14.0，无需升级；deepagents 顶层包不引入使用
 )
```

- `go mod tidy` 影响：新增传递依赖 `spf13/cobra v1.10.2`（+`spf13/pflag`）；engine 的 `fiber v2.52.9`/`langchain v0.13.0` 下限被 MVS 提升至现有 v2.52.16 / v0.14.0（探针模块已验证 co-resolve 编译通过）；`google/uuid` 等已在图中。
- 不使用 `replace`（ADR-2 的临时 fork 场景除外，且不得合入主干）。

---

## 11. 测试策略（任务问题 6）

**单测（P0 必交，`internal/scvembed` + server 接线）**
- 激活矩阵表驱动：`llm.base` 空/非空 × runtime 在/缺 × NewModel 成功/失败 × Runner nil → 期望路径（agent/subprocess/native）；钉死"binary 缺失不影响 agent-mode"。
- 事件转换：`job.Event`(别名后可构造) → `scvrun.Event` 字段逐一断言；`stage_started/stage_finished/degraded/job_result` 四型 + error 载荷。
- 错误映射表：事件码 → sentinel → errcode（§7 全表）；未识别码落 `ErrRunFailed`；消息含引擎码与 log_tail 的截断行为。
- NewDocAgent：scripted ChatModel（沿用 perception 测试手法，F16）断言 tool-less/checkpoint-free 构建与 Invoke 通路；不触网、不触引擎 runtime。
- 进程组守护：unix tag 测试——`syscall.Setpgid(0,0)` 后 `Restore()` 断言 `os.Getpgrp()` 回到基线；in-flight 计数归零才恢复。
- server 接线：fake `*scvembed.Runner`（窄接口缝：`Active()/Run()` 两法即可）注入，断言 `runScvStructure` 三选一与 stats 键形状；`scvErrorDetail` 对新 sentinel 的解码。

**门禁线**：沿用 `make test`（编译 + lint-error-codes 四查——注意新代码注释必须英文，F14）；覆盖率以 `make cover` 为报告基线，**新增包 `internal/scvembed` 语句覆盖率 ≥80%**（对齐 engine 自身门禁；Sentia 仓无全局数字门槛，本 spec 把 80% 定为该包的评审门禁）。server 接线改动维持所在文件现有覆盖不回退。

**opt-in 集成测试（P0 交付但不默认跑）**：`//go:build` + 环境开关 `SENTIA_SCV_E2E=1` 且 `<DataDir>/scv/perception/perceive.py` 存在时执行——真实 `supervisor` + stub invoker（`supervisor_agent_test.go` 手法，F16）+ `SCV_DOCGEN_ASSETS` 固定资产，断言四份文档落盘与 generating 事件流；环境不满足自动 skip。价值：钉死门面用法（别名编译通过）与事件端到端通路，是 ADR-2 的回归探针。

**e2e（UI/Playwright）**：本轮不做——需真实 LLM 与 runtime，成本不成比例；P1 随读回展示一并补。

**明确不测**：引擎 docgen 内部语义（payload 组装/重试/超时/最后 AI 消息提取）已由 SCV 仓 `docgen_agent_test.go`/`supervisor_agent_test.go` 覆盖，Sentia 不重复测引擎内部（边界测试即可）。

---

## 12. 风险与开放问题

| 风险 | 缓解 |
|---|---|
| R1 引擎 v0.14.2 发布节奏阻塞 P0 | 补丁仅 5 行别名；期间可临时 replace 本地引擎 commit 验证，主干合入前移除 |
| R2 运行期进程组窗口（Ctrl-C 失效） | §5 恢复机制 + 部署文档（按 PID 发信号）；上游提案可配化 |
| R3 同步 scan POST 被拉长（+最多 40 min） | 进度端点契约不变可实时轮询；P1 异步化；预算表已封顶 |
| R4 模型输出质量（zh 资产 vs en 资产差异） | lang 显式传入；P1 观察，必要时调 Settings 模型 |
| R5 事件字符串码漂移（引擎改名） | 映射表单测钉死 + opt-in 集成测试回归 |
| R6 LLM 费用（4 docs × 2 attempts/scan） | tool-less 单次调用/文档；Retry 固定 1；P1 预算键可调 |

**开放问题**（评审定夺）：
1. agent-mode 是否需要一个显式总开关 Settings 键（默认"LLM 已配即启用"）？P0 倾向无开关（条件激活即语义），运维不可接受时 P1 提前。
2. scvdocs 展示位：Repo 详情页新 tab vs KB 页并列簇（P1 UI 依赖前端 spec 演进）。
3. `structure.vg`（codeprofile 读侧）与文档读侧是否共用一个 404 语义族（P1 增 `SCV_DOCS_NOT_FOUND` 与否）。
