# Agent 执行层 MVP(执行流水线 + 插件中心)Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 main 上落地 SPEC-AE Phase 1 MVP(E-1~E-6):冻结 spec → 隔离分支下发 → agent 编码 → 测试 → 人工审核回填,外加配置台插件中心;后端 + 前端全部完成。

**Architecture:** 新增 `internal/agent` 业务包(Executor 接口 + Claude 执行器适配 + runner 轮询认领),实体进 `internal/model`、持久化进 `internal/store/agent.go`、HTTP handler 进 `internal/server/agent.go`(同包新文件);agent 运行器是 `cmd/sentia` 新子命令 `agent`(同进程家族、独立进程运行),DB 表轮询队列,git worktree 每任务一分支。前端新增 `/pipelines` 列表/向导/详情三页 + `/settings/plugins` 插件中心,5s 轮询日志流。

**Tech Stack:** Go 1.27.3(stdlib testing,无 testify/cobra)、Fiber v2、GORM + ncruces gormlite、go-git v5(worktree shell 出系统 git)、claude-agent-sdk-go(本地 replace)、Vue 3 + Tailwind v4 + daisyUI 5(零新增 UI 库)。

**Spec:** `docs/specs/2026-11-11-agent-execution-layer-spec.md`(SPEC-AE v0.1)。执行者同时读 spec 与本计划。

## Global Constraints

- 后端验证命令:`go build ./... && go vet ./...` 必须零输出通过;包测试用 `go test ./internal/<pkg>/ -run <Name> -v`。
- 测试只用标准库 `testing` + 临时文件库:`gorm.Open(gormlite.Open(t.TempDir()+"/x.db"), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})`,样板抄 `internal/store/repo_groups_test.go:19-35`。
- API:前缀 `/api`、无响应包装、Sentia 原生域字段 snake_case、错误 `fiber.Map{"error": ...}`、写权限 `s.require(c, "entity:write")`、审计 `s.St.Audit(u.ID, u.Name, "<域>.<动作>", "<entityType>", id, detail)`。
- 所有实体显式 `TableName()`;新表注册在 `internal/store/store.go:77-91` 的 `migrate()` AutoMigrate 清单。
- 不引入 cobra:子命令 = `cmd/sentia/main.go` switch 加 case + `flag.NewFlagSet`。
- 前端:不用 Element Plus(已移除);modal 用 `<dialog class="modal" :open="...">` 模式(抄 `web/src/views/APIs.vue:219-245`);即时反馈只用 `src/ui/feedback.ts`;HTTP 错误由 `src/api/http.ts` 拦截器自动 toast,页面不重复弹错;UI 文案中文。
- go.mod 加 `replace github.com/ProjAnvil/claude-agent-sdk-golang => ../claude_agent_sdk_port/claude-agent-sdk-go`(projanvil 同机工作区)。
- 提交:直接提交 main,中文 conventional 风格(对照 `git log --oneline -5`),每个 Task 一次提交。
- 范围红线:P0 不做 approval_wait 审批卡片、不做 PR 创建、不做多 repo(task 表预留结构即可)、不做自动修复循环。

## Review Focus

1. **双 runner 抢同一任务**:认领必须是单语句条件更新,并发认领恰好一个赢家 → T7 集成测试 `TestClaimRace`。
2. **本地路径 repo(无 remote)**:push 阶段必须跳过而不是报错,diff 照常产出;cancel/pause 路径不 panic → T7 `TestRunnerLocalRepoNoPush`。
3. **CLI 不在位**:执行器 Available()=false 时,建流水线在向导层就被挡(executors 端点),runner 认领后 30s 内转 failed 而非挂死 → T6 `TestClaudeExecutorUnavailable` + T7 超时路径。
4. **日志游标不重不漏**:`after` 严格递增,runner 重启不产生重复事件(seq 由 DB 自增,单管道内单调)→ T3 `TestAppendEventSeqMonotonic`。
5. **feature 状态完整性**:review approve 只允许从 `implementing` 推进到 `in_test`;feature 被人手动移走后 review 必须报错而不是强推;`AdvanceFeature(to==current)` 幂等 → T2 `TestCanTransitionSkip`/`TestAdvanceNoop`、T9 依赖该行为。
6. **不可信 spec 文本**:Claude 执行器选项装配必须含 `VerbatimPrompts` 开启与 `SettingSources` 收紧,防 @file 注入 → T6 `TestOptionAssembly`。

---

### Task 1: 文档落库(ADR + PRD 0.7 + 既有 docs 提交)

**Files:**
- Create: `docs/adr/0004-agent-executor-and-runner.md`、`docs/adr/0005-worktree-dispatch-and-test-layering.md`
- Modify: `docs-PRD.md`(0.6 → 0.7)
- Commit 现有未跟踪 `docs/investigation/`、`docs/specs/`

**Interfaces:**
- Produces: 无代码接口;ADR 0004 固化"claude-agent-sdk-go 为主执行器 + AgentExecutor 接口 + sentia-agent 子命令 + DB 轮询队列";ADR 0005 固化"worktree 每任务一分支(shell git)、双层测试、workflow 引擎不动"。

- [ ] **Step 1: 写 ADR 0004** — 结构对照 `docs/adr/0003`(状态/背景/决策/后果);决策内容照 spec §7 表 1–3 行。
- [ ] **Step 2: 写 ADR 0005** — 决策内容照 spec §7 表 4–7 行;含 go-git 无 worktree 的权衡与 worktree GC 约定。
- [ ] **Step 3: PRD 0.7 修订** — 按 spec §9.2 五项:B 层表加 B5.5 行(输入 plan+spec/产出 PR diff+测试结果/确认人 架构)、状态机串加 `implementing`、"不自建 CI"措辞澄清、"不做代码托管"补"agent 写操作仅限 `sentia/feature-*` 分支"、非功能加"执行器可插拔"与"runner 侧 CLI 例外";修订记录表加 0.7 行。
- [ ] **Step 4: 提交** — `git add docs-PRD.md docs/adr docs/investigation docs/specs docs/superpowers/plans && git commit -m "docs: SPEC-AE 规格、三份调查报告与 ADR 0004/0005、PRD 0.7(B5.5 执行层)"`

### Task 2: 实体 + feature 状态机 `implementing`

**Files:**
- Modify: `internal/model/types.go`(实体追加在文件尾部区域,约 :465 后;`FeatureStates` :409、`CanTransition` :412、`NextState` :427)
- Modify: `internal/store/store.go:77-91`(migrate 追加 5 个模型)
- Test: `internal/store/agent_state_test.go`

**Interfaces:**
- Produces(后续任务依赖的精确类型):

```go
// internal/model/types.go
type AgentPipeline struct {
    ID          int64  `json:"id" gorm:"primaryKey"`
    FeatureID   int64  `json:"feature_id"`
    RepoID      int64  `json:"repo_id"`
    SpecVersion int    `json:"spec_version"`
    SpecSnapshot string `json:"spec_snapshot" gorm:"type:text"`   // 冻结 spec 全文
    PlanSnapshot  string `json:"plan_snapshot" gorm:"type:text"`
    PluginSnapshot string `json:"plugin_snapshot" gorm:"type:text"` // JSON:[{name,rev,path}]
    BaseBranch  string `json:"base_branch"`
    BranchName  string `json:"branch_name"`                        // sentia/feature-{fid}-{ts}
    Executor    string `json:"executor"`                           // "claude"
    RepoHead    string `json:"repo_head"`                          // 下发时 HEAD
    SessionID   string `json:"session_id"`                         // CLI 会话,pause/resume 用
    Status      string `json:"status"`  // queued|dispatching|coding|testing|reporting|waiting_review|success|failed|paused|cancelled|rejected
    Stage       string `json:"stage"`    // dispatching|coding|testing|reporting|""(终态)
    Error       string `json:"error" gorm:"type:text"`
    ReviewComment string `json:"review_comment" gorm:"type:text"`
    ReviewBy    string `json:"review_by"`
    TestReport  string `json:"test_report" gorm:"type:text"`       // JSON:TestReport
    DiffStat    string `json:"diff_stat" gorm:"type:text"`         // JSON:[{path,add,del}]
    Pushed      bool   `json:"pushed"`
    BudgetUSD   float64 `json:"budget_usd"`
    CreatedBy   string `json:"created_by"`
    HeartbeatAt time.Time `json:"heartbeat_at"`
    CreatedAt, StartedAt, FinishedAt time.Time
}
func (AgentPipeline) TableName() string { return "agent_pipelines" }

type AgentPipelineTask struct { // 多 repo 预留,P0 一管道一任务
    ID int64 `json:"id" gorm:"primaryKey"`
    PipelineID int64 `json:"pipeline_id"`
    RepoID int64 `json:"repo_id"`
    BranchName string `json:"branch_name"`
    DispatchStatus string `json:"dispatch_status"` // pending|done|failed
}
func (AgentPipelineTask) TableName() string { return "agent_pipeline_tasks" }

type AgentPipelineEvent struct {
    ID int64 `json:"-" gorm:"primaryKey"`
    PipelineID int64 `json:"pipeline_id"`
    Seq int64 `json:"seq" gorm:"index:idx_pipeline_seq,unique"`
    Channel string `json:"channel"` // dispatch|agent|plugin|test|system
    Payload string `json:"payload" gorm:"type:text"` // JSON:{text:..., data:...}
    CreatedAt time.Time `json:"created_at"`
}
func (AgentPipelineEvent) TableName() string { return "agent_pipeline_events" }

type PluginRegistry struct {
    ID int64 `json:"id" gorm:"primaryKey"`
    Name string `json:"name"`
    GitURL string `json:"git_url"`
    AddedBy string `json:"added_by"`
    CreatedAt time.Time `json:"created_at"`
}
func (PluginRegistry) TableName() string { return "plugin_registries" }

type PluginItem struct {
    ID int64 `json:"id" gorm:"primaryKey"`
    Name string `json:"name"`
    RegistryID int64 `json:"registry_id"` // 0=本地
    SourceType string `json:"source_type"` // market|git|local
    Version string `json:"version"`
    Rev string `json:"rev"`               // pin 的 commit
    Enabled bool `json:"enabled"`
    InstalledBy string `json:"installed_by"`
    OriginRunID int64 `json:"origin_run_id"` // 0=管理员安装
    CreatedAt, UpdatedAt time.Time
}
func (PluginItem) TableName() string { return "plugin_items" }
```

- 状态机改动:`FeatureStates` 在 `"planned"` 后插入 `"implementing"`;`CanTransition` 改为基于 `FeatureStates` 下标比较(`idx(from) < idx(to)` 即合法,支持 planned→in_test 跳过 implementing);`NextState` 语义不变。

- [ ] **Step 1: 写失败测试** `internal/store/agent_state_test.go`:`TestCanTransitionSkip`(planned→in_test 合法、in_test→planned 非法、planned→implementing 合法)、`TestAdvanceNoop`(`AdvanceFeature(id, sameState)` 返回 nil 不报错)、`TestMigrateAgentTables`(open 临时库后对 5 张新表各插一行读回)。
- [ ] **Step 2: 跑测试确认失败** — `go test ./internal/store/ -run 'TestCanTransitionSkip|TestAdvanceNoop|TestMigrateAgentTables' -v`,期望 FAIL(类型未定义)。
- [ ] **Step 3: 实现** — 加实体、改 `FeatureStates/CanTransition`、migrate 追加;`AdvanceFeature`(`internal/store/entities.go:401`)入口加 `if 当前==to return nil` 幂等守卫。
- [ ] **Step 4: 跑测试通过** — 同命令,期望 PASS;再跑 `go test ./internal/store/ -v` 确认无回归。
- [ ] **Step 5: 提交** — `git add -A && git commit -m "feat(agent): 执行流水线实体与 implementing 状态(SPEC-AE T2)"`

### Task 3: store 领域方法(流水线 + 插件 + spec 快照源)

**Files:**
- Create: `internal/store/agent.go`
- Modify: `internal/store/agent.go` 内若 specs/plans 现有 getter 不满足则补 `GetSpecVersion`/`GetLatestPlan`(先 grep `internal/store` 现有 specs/plans 读函数)
- Test: `internal/store/agent_store_test.go`

**Interfaces:**
- Consumes: Task 2 实体。
- Produces(`*Store` 方法,签名精确):

```go
func (s *Store) CreatePipeline(p *model.AgentPipeline) error                       // 连同 task 行一起建,事务
func (s *Store) GetPipeline(id int64) (*model.AgentPipeline, error)
func (s *Store) ListPipelines(limit int) ([]model.AgentPipeline, error)            // id DESC
func (s *Store) PipelineSummaries() (running, waitingReview, failedToday, doneToday int64, err error)
func (s *Store) ClaimPipeline(runnerID string) (*model.AgentPipeline, error)       // 单语句: UPDATE agent_pipelines SET status='dispatching', started_at=now WHERE id=(SELECT id WHERE status='queued' ORDER BY id LIMIT 1) RETURNING ...;影响行数 0 → nil,nil
func (s *Store) UpdatePipelineStatus(id int64, status, stage, errMsg string) error // 空串不覆盖
func (s *Store) SetPipelineSession(id int64, sessionID string) error
func (s *Store) TouchPipelineHeartbeat(id int64) error
func (s *Store) SavePipelineResult(id int64, testReport, diffStat string, pushed bool) error
func (s *Store) ReviewPipeline(id int64, approve bool, comment, by string) error   // approve→waiting_review 由 runner 先行设置;此处写 success/rejected + review 字段 + finished_at
func (s *Store) PausePipeline(id int64) error                                      // status='paused'(仅 running 态可)
func (s *Store) ResumePipelineToQueued(id int64) error                             // paused→queued
func (s *Store) CancelPipeline(id int64) error
func (s *Store) AppendEvent(pipelineID int64, channel, payload string) (seq int64, err error) // seq = max(seq)+1,同事务插入
func (s *Store) ListEventsAfter(pipelineID, afterSeq int64, limit int) ([]model.AgentPipelineEvent, error)
// 插件
func (s *Store) ListRegistries() ([]model.PluginRegistry, error)
func (s *Store) CreateRegistry(r *model.PluginRegistry) error
func (s *Store) DeleteRegistry(id int64) error
func (s *Store) ListPlugins() ([]model.PluginItem, error)
func (s *Store) UpsertPlugin(p *model.PluginItem) error
func (s *Store) TogglePlugin(id int64, enabled bool) error
func (s *Store) DeletePlugin(id int64) error
func (s *Store) EnabledPlugins() ([]model.PluginItem, error)
```

- [ ] **Step 1: 写失败测试** — `TestAppendEventSeqMonotonic`(同管道插 3 事件 seq=1,2,3;跨管道各自从 1 起;`ListEventsAfter(2)` 只回第 3 条)、`TestClaimPipelineOnce`(插 2 条 queued,两次 Claim 各得一条,第三次得 nil)、`TestPipelineLifecycleStatus`(queued→dispatching→…→waiting_review→ReviewPipeline(true)→success 且 FinishedAt 非零)。
- [ ] **Step 2: 跑测试确认失败** — `go test ./internal/store/ -run 'TestAppendEvent|TestClaimPipeline|TestPipelineLifecycle' -v`,期望 FAIL。
- [ ] **Step 3: 实现** — 全部用现有惯例(`s.db.Transaction`、`Updates` map、raw SQL 仅 ClaimPipeline 允许)。
- [ ] **Step 4: 跑测试通过 + 全量无回归**。
- [ ] **Step 5: 提交** — `git commit -m "feat(agent): 流水线/事件/插件 store 方法与认领原语(T3)"`

### Task 4: internal/agent — worktree 管理(shell git)

**Files:**
- Create: `internal/agent/worktree.go`、`internal/agent/agent.go`(包 doc + 常量)
- Test: `internal/agent/worktree_test.go`

**Interfaces:**
- Produces:

```go
package agent
const BranchPrefix = "sentia/feature-"
func BranchName(featureID int64) string            // sentia/feature-{fid}-{unix秒}
type Worktree struct{ Dir, Branch string }
func AddWorktree(repoPath, branch, destDir string) (*Worktree, error)   // exec git worktree add -b <branch> <destDir> <base>;repoPath 是已克隆工作副本
func RemoveWorktree(wt *Worktree, force bool) error                    // git worktree remove [--force] + 分支保留
func DiffNumstat(worktreeDir, base string) ([]FileStat, error)          // git diff --numstat <base>…HEAD,解析 "add\tdel\tpath"
type FileStat struct{ Path string; Add, Del int }
func CommitAll(worktreeDir, msg string) (bool, error)                   // git add -A && git commit(无变更返回 false)
func PushBranch(worktreeDir, remoteURL, token, branch string) error     // 无 remoteURL 返回 nil(跳过);URL 形如 https://x-access-token:<tok>@host/…
func HeadOf(dir string) (string, error)                                 // git rev-parse HEAD
```

- [ ] **Step 1: 写失败测试** — fixture:测试内用 `exec.Command("git","init",bare)` + clone 建本地远端与工作副本(git 可用是环境前提,`testing.Short()` 跳过);断言 `AddWorktree` 后目录存在且分支名正确、`CommitAll` 在写入文件后返回 true、`DiffNumstat` 统计正确、`PushBranch` 到本地 bare 远端后远端有该分支。
- [ ] **Step 2: 跑测试确认失败** — `go test ./internal/agent/ -run TestWorktree -v`,FAIL。
- [ ] **Step 3: 实现** — 全部 `exec.Command("git", ...)`,错误输出并入 error;超时 `context.WithTimeout(60s)`。
- [ ] **Step 4: 跑测试通过**。
- [ ] **Step 5: 提交** — `git commit -m "feat(agent): worktree 分支下发与 diff/push shell git 封装(T4)"`

### Task 5: internal/agent — 插件物化

**Files:**
- Create: `internal/agent/plugins.go`
- Test: `internal/agent/plugins_test.go`

**Interfaces:**
- Consumes: `model.PluginItem`(T2)、`gitutil.CloneOrPull`。
- Produces:

```go
type MaterializedPlugin struct{ Name, Rev, Path string }
func MaterializePlugins(pluginsDir string, items []model.PluginItem) ([]MaterializedPlugin, error)
// 每个 market/git 项:目标 <pluginsDir>/<name>@<rev>;已存在且 plugin.json 在位则跳过 clone;否则 CloneOrPull(浅)+ checkout rev(git 命令);local 项直接校验 path。
// 校验:<path>/.claude-plugin/plugin.json 存在且可 JSON 解析出 name;失败返回带插件名的错误。
func ValidatePluginDir(path string) error
```

- [ ] **Step 1: 写失败测试** — fixture 本地 git 仓含 `.claude-plugin/plugin.json` + `skills/x/SKILL.md`;Materialize 后路径存在、rev 正确;坏插件(无 plugin.json)报错含插件名;二次调用幂等(不重新 clone,断言目录 mtime 不变或用调用计数)。
- [ ] **Step 2: 失败确认** → **Step 3: 实现** → **Step 4: 通过** → **Step 5: 提交** `feat(agent): 插件物化与 plugin.json 校验(T5)`(步骤模式同 Task 4)。

### Task 6: internal/agent — Executor 接口 + Claude 执行器

**Files:**
- Create: `internal/agent/executor.go`(接口 + Registry + FakeExecutor)、`internal/agent/claude.go`
- Modify: `go.mod`/`go.sum`(`require github.com/ProjAnvil/claude-agent-sdk-golang` + `replace` 指向 `../claude_agent_sdk_port/claude-agent-sdk-go`;SDK 的确切选项构造名以 `../claude_agent_sdk_port/claude-agent-sdk-go/options.go` 为准,不凭记忆写)
- Test: `internal/agent/executor_test.go`

**Interfaces:**
- Produces:

```go
type ExecInput struct {
    Ctx        context.Context
    Worktree   string            // CWD
    SystemPrompt string          // spec 模板拼装产物(含 spec 全文 + plan + repo API 上下文)
    UserPrompt string            // 任务指令:按 plan 实施,提交到当前分支
    Plugins    []MaterializedPlugin
    BudgetUSD  float64
    MaxTurns   int               // 默认 200
    ResumeSessionID string       // 非空 = 恢复会话
    OnEvent    func(channel, text string, data map[string]any) // 事件桥:assistant 文本/工具调用→"agent",系统→"system"
}
type ExecResult struct{ SessionID string; FinalText string }
type Executor interface {
    Name() string
    Available() (bool, string)                       // false + 原因(CLI 不在位/版本过低)
    Run(in ExecInput) (ExecResult, error)
    Interrupt(pipelineID int64)                      // 给 runner 的暂停钩子;claude 实现里 v1 直接 cancel context
}
func Executors() []Executor                          // 注册表,v1 仅 claude
func FindExecutor(name string) (Executor, error)
```

- Claude 适配要求(装配映射,全部在 `Run` 内):CWD=Worktree、Plugins→`[]PluginConfig{Type:"local",Path}`、`Skills:"all"`、`StrictMCPConfig:true`、`SettingSources:["project"]`、`VerbatimPrompts:true`、`MaxBudgetUSD`、`MaxTurns`、Session Resume(ResumeSessionID 非空时)、消息流逐条映射 OnEvent。命令白名单 v1 用 SDK 自带 PermissionMode + `CanUseTool` 回调拒绝 `git push` 到非任务分支与 `curl http://169.254`(元数据段)。
- [ ] **Step 1: 写失败测试** — `TestFindExecutor`(找不到报错、找到 "claude")、`TestClaudeExecutorUnavailable`(PATH 无 claude 时 Available=false 且原因含 "claude")、`TestOptionAssembly`(把装配逻辑抽成纯函数 `buildOptions(in ExecInput)`,断言返回值含 local 插件路径、strict MCP、verbatim、setting sources=project、budget 数值;需要断言 SDK 选项结构体字段,以 SDK 源码为准)、`TestFakeExecutor`(假执行器按脚本发事件并成功)。
- [ ] **Step 2: 失败确认** → **Step 3: 实现** → **Step 4: `go build ./... && go vet ./...` + 测试通过** → **Step 5: 提交** `feat(agent): AgentExecutor 接口与 Claude 执行器适配(T6)`。

### Task 7: internal/agent — Runner(编排核心)

**Files:**
- Create: `internal/agent/runner.go`
- Test: `internal/agent/runner_test.go`

**Interfaces:**
- Consumes: T3 store 方法、T4 worktree、T5 物化、T6 Executor/FakeExecutor。
- Produces:

```go
type Runner struct {
    St        *store.Store
    Executor  Executor        // v1 单执行器
    DataDir   string           // <data>/agent/{worktrees,plugins}
    Interval  time.Duration    // 轮询 5s
}
func NewRunner(st *store.Store, ex Executor, dataDir string) *Runner
func (r *Runner) Loop(ctx context.Context)             // 认领→执行→回报;panic recover 每轮
func (r *Runner) runOne(ctx context.Context, p *model.AgentPipeline) error   // 测试入口
```

`runOne` 编排(每步发事件、状态推进):
1. `dispatching`:repo 本地路径解析(复用 server 的克隆语义:远程 repo 先 `gitutil.CloneOrPull` 到 `<DataDir>/repos/<repoID>`——Server 已有该逻辑,把 `internal/server/server.go:865-884` 的 `repoLocalPath` 逻辑抽成 `internal/agent` 可用的函数或直接重写 20 行,不反向依赖 server 包);`AddWorktree`;写 `sentia/spec-v{N}.md` + `sentia/plan.md` 并 `CommitAll("sentia: 下发 spec 快照")`。
2. `coding`:`MaterializePlugins`(快照写入 pipeline)→ 拼SystemPrompt(spec 全文 + plan + `ListAPIsByGroupIDs` 上下文若 feature 有 repo_groups;不强依赖,空则省略)→ `Executor.Run`;成功记 SessionID。
3. `testing`:`RunTests`(T8)。
4. `reporting`:`CommitAll`(agent 未提交的兜底)→ `DiffNumstat` → `PushBranch`(本地 repo 跳过)→ `SavePipelineResult` → status `waiting_review`。
- 全程心跳 goroutine 每 15s `TouchPipelineHeartbeat`;pause 信号:轮询 pipeline 状态变 `paused` 时 cancel ctx → `PausePipeline` 已由 API 侧写好,runner 尊重之;resume = 新一轮认领(queued)带 SessionID 恢复;error 路径 status `failed` + Error + 事件 `system`。
- worktree GC:`RemoveWorktree` 在终态(success/failed 保留 diff 已入库;cancelled 保留)——v1 统一不删(人工排查),仅记录目录;磁盘治理留 TODO。

- [ ] **Step 1: 写失败测试**(全部用 FakeExecutor + 临时库 + 本地 git fixture):
  - `TestRunnerHappyPath`:queued→waiting_review,断言事件含 dispatch/coding agent 文本/test/reporting 各通道、DiffStat JSON 非空、status 推进序列。
  - `TestClaimRace`:goroutine×5 并发 `ClaimPipeline`,同一 pipeline 恰被认领一次。
  - `TestRunnerLocalRepoNoPush`:本地路径 repo → Pushed=false 但 success 路径完整。
  - `TestRunnerExecutorError`:Fake 报错 → failed + Error 非空 + system 事件。
  - `TestRunnerUnavailableExecutor`:Available=false → 认领后立即 failed,原因进 Error。
- [ ] **Step 2: 失败确认** → **Step 3: 实现** → **Step 4: 通过 + `go build ./... && go vet ./...`** → **Step 5: 提交** `feat(agent): runner 编排——认领/worktree/执行/测试/回传(T7)`。

### Task 8: internal/agent — 测试执行层

**Files:**
- Create: `internal/agent/testrun.go`
- Test: `internal/agent/testrun_test.go`

**Interfaces:**
- Produces:

```go
type TestReport struct {
    Cmd     string       `json:"cmd"`
    ExitCode int         `json:"exit_code"`
    Passed, Failed, Skipped int `json:"passed"|"failed"|"skipped"`(tag 各自)
    Duration string      `json:"duration"`
    Cases   []TestCase   `json:"cases"`
    RawTail string       `json:"raw_tail"`  // 最后 4KB 原始输出
}
type TestCase struct{ Name, Result, Duration string } // result: pass|fail|skip
func DetectTestCmd(dir string) string  // go.mod→"go test ./... -json";package.json 含 test 脚本→"npm test -- --json"?(npm 不解析,只记录);否则 ""
func RunTests(ctx context.Context, dir string, onLine func(string)) (*TestReport, error) // go test -json 逐行解析 Action pass/fail/skip;非 go 命令整段输出进 RawTail,Passed/Failed=0
```

- [ ] **Step 1: 写失败测试** — `TestParseGoTestJSON`(内嵌 fixture 字符串解析计数)、`TestDetectTestCmd`(临时目录放 go.mod/package.json/都没有 三态)、`TestRunTestsGo`(fixture:临时 go module 含一个必过测试函数,真实执行 `go test`,断言 Passed≥1)。Step 2–5 同模式,提交 `feat(agent): 测试执行层——探测/go test -json 解析(T8)`。

### Task 9: server — HTTP API(流水线 + 插件 + 执行器可用性)

**Files:**
- Create: `internal/server/agent.go`(方法挂 `*Server`,同包新文件;路由注册在 `Handler()` 内 `internal/server/server.go` 的 api group 里加一行 `s.mountAgentRoutes(api)`)
- Modify: `internal/server/server.go`(挂载 + Server 若需 DataDir 已有)
- Test: 复用既有惯例,handler 层不建测试框架;本任务验证 = build + vet + `go test ./...` 全绿 + 手动 curl 冒烟可选

**Interfaces:**
- Consumes: T3/T6/T7 全部;`s.SenseRepo`(server.go:888)。
- Produces(路由,全部 `entity:write` 除 GET):

```
GET  /api/pipelines                     → 列表 + 汇总 {pipelines:[…], summary:{running,waiting_review,failed_today,done_today}}
GET  /api/pipelines/:id                 → pipeline(附加 stale_heartbeat bool:运行中且心跳>90s)
GET  /api/pipelines/:id/logs?after=N    → {events:[…], status}
GET  /api/pipelines/:id/diff            → {files:DiffStat, branch, pushed}
POST /api/pipelines                     → 建立并排队。body {feature_id, spec_version, repo_id, base_branch, executor}
     校验:spec 冻结(不冻结 400)、feature 状态∈{planned,implementing}、repo 归属该 feature(B2 挂靠)、执行器 Available;
     副作用:s.SenseRepo(repoID,false) 拿 HEAD、读 spec/plan 快照与 EnabledPlugins 快照、CreatePipeline、AdvanceFeature(planned→implementing)、审计 "pipeline.create"
POST /api/pipelines/:id/actions         → {action: pause|resume|cancel|retry} pause→PausePipeline+审计;resume→ResumeToQueued;cancel→CancelPipeline;retry=resume 语义同
POST /api/pipelines/:id/review          → {approve, comment}。approve:ReviewPipeline(true)+AdvanceFeature(implementing→in_test,失败则 409 报状态冲突)+审计 "pipeline.review"
                                          reject:comment 必填 → ReviewPipeline(false) 终态 rejected(重跑=新建流水线,历史保留)
POST /api/pipelines/:id/backfill        → 测试报告写入 feature 产物(复用 artifacts 写入路径,grep store 现有 SetArtifact/SaveArtifact)+审计
GET  /api/agent/executors               → [{name, available, reason}]
GET  /api/plugin-registries             POST /api/plugin-registries {name,git_url}   DELETE /api/plugin-registries/:id
GET  /api/plugins                       POST /api/plugins {name, registry_id, source_type, version, rev}
PATCH /api/plugins/:id                  {enabled}
DELETE /api/plugins/:id
POST /api/plugin-registries/:id/refresh → clone 源读 marketplace.json → {plugins:[{name,version,description}]}(市场目录浏览)
```

- [ ] **Step 1: 实现 handler + 路由挂载**(无既有 handler 测试先例,测试下沉 store/agent 层)。
- [ ] **Step 2: 验证** — `go build ./... && go vet ./... && go test ./...` 全绿;`./bin/sentia demo` 起服后 curl `GET /api/pipelines` 返回 `{"pipelines":[],...}`(手动,可选)。
- [ ] **Step 3: 提交** — `git commit -m "feat(agent): 流水线/插件/执行器 HTTP API 与审核 gate(T9)"`

### Task 10: cmd — `agent` 子命令 + 设置键

**Files:**
- Modify: `cmd/sentia/main.go`(switch 加 case `agent`)、`internal/store/entities.go:854` KnownSettings 加键
- Create: `cmd/sentia/agent.go`(同包新文件)

**Interfaces:**
- Produces:`sentia agent --data <dir> [--interval 5s] [--once]`;设置键:`agent.cli_path`(默认 `claude`)、`agent.model`(空=CLI 默认)、`agent.max_budget_usd`(默认 5,SafeFloat 解析);装配:store.Open → FindExecutor("claude") → NewRunner → `--once` 跑一轮认领即退(供测试/冒烟)否则 Loop;信号 SIGINT/SIGTERM 优雅退出。
- [ ] **Step 1: 实现**(装配顺序对照 main.go:89 serve() 的既有次序:secrets → store.Open → 设置读取)。
- [ ] **Step 2: 验证** — `go build ./... && go vet ./...`;`go run ./cmd/sentia agent --data /tmp/agent-smoke --once` 正常退出(CLI 不在位时打日志退出码 0)。
- [ ] **Step 3: 提交** — `git commit -m "feat(agent): sentia-agent 子命令与执行器设置键(T10)"`

### Task 11: 前端地基 — api 模块 + 路由 + 导航 + 流水线列表页

**Files:**
- Create: `web/src/api/pipelines.ts`、`web/src/api/plugins.ts`、`web/src/views/Pipelines.vue`
- Modify: `web/src/router.ts`(Layout children 加 `pipelines`、`pipelines/new`、`pipelines/:id`;settings children 加 `plugins`)、`web/src/views/Layout.vue:50-60`(menu 加 `{ path: '/pipelines', name: '执行流水线' }`,紧跟功能)、`web/src/views/Settings.vue:25-34`(menu 加 `{ path: '/settings/plugins', name: '插件中心' }`,生成配置后)
- Create(stub): `web/src/views/PipelinesNew.vue`、`web/src/views/PipelineDetail.vue`、`web/src/views/settings/Plugins.vue`(占位 card,后续任务填充)

**Interfaces:**
- Produces(`api/pipelines.ts` 导出,全部 snake_case 直传;`api/plugins.ts` 同风格):

```ts
export interface Pipeline { id:number; feature_id:number; repo_id:number; branch_name:string;
  status:string; stage:string; spec_version:number; executor:string; created_by:string;
  error:string; pushed:boolean; test_summary?:{passed:number;failed:number}; created_at:string }
export const listPipelines = () => api.get('/pipelines')
export const createPipeline = (b:{feature_id:number;spec_version:number;repo_id:number;base_branch:string;executor:string}) => api.post('/pipelines', b)
export const getPipeline = (id:number|string) => api.get(`/pipelines/${id}`)
export const pipelineLogs = (id:number|string, after:number) => api.get(`/pipelines/${id}/logs`, {params:{after}})
export const pipelineAction = (id:number|string, action:string) => api.post(`/pipelines/${id}/actions`, {action})
export const reviewPipeline = (id:number|string, approve:boolean, comment:string) => api.post(`/pipelines/${id}/review`, {approve, comment})
export const pipelineDiff = (id:number|string) => api.get(`/pipelines/${id}/diff`)
export const backfillPipeline = (id:number|string) => api.post(`/pipelines/${id}/backfill`)
export const executors = () => api.get('/agent/executors')
```

- Pipelines.vue:汇总条 4 卡(Dashboard.vue:24-37 风格)+ 表格(`table table-zebra`:流水线/Feature/阶段进度(4 圆点)/repo/状态徽标)+ 空态卡片(APIs.vue:4-8 风格)+ 过滤 select + [新建流水线] 按钮(→ `/pipelines/new`)+ 行点击进详情;状态色映射函数照 FeatureDetail.vue:298-301 模式。
- [ ] **Step 1: 实现**(无前端测试设施,验证=构建)。
- [ ] **Step 2: 验证** — `cd web && npm run build` 零错误;dev 起服人工看导航与空态(可选)。
- [ ] **Step 3: 提交** — `git commit -m "feat(web): 执行流水线导航/列表页与 api 模块地基(T11)"`

### Task 12: 前端 — 新建向导 + FeatureDetail 入口

**Files:**
- Modify: `web/src/views/PipelinesNew.vue`(填充)、`web/src/views/FeatureDetail.vue:12-20`(头部操作行加「下发执行」btn-primary btn-sm,`:disabled="!artifacts.spec_frozen"` + tooltip title;点击 `router.push('/pipelines/new?feature=' + fid)`)

**Interfaces:**
- Consumes: T11 api 模块;`GET /features/:id/specs`(版本列表,FeatureDetail.vue:101 同源)、`GET /features/:id`(挂靠 repos 来源,B2 关联——若 feature 详情响应无 repo 列表,则 `GET /repos` 全量让用户选,不新加后端端点)。
- 向导四步(daisyUI `steps` 横向):①spec 版本(默认最新 frozen,未冻结项带 `badge-warning`)②repo+分支(repo 单选 P0,分支默认 repo.DefaultBranch)③运行器(`executors()` 卡片单选,不可用置灰+原因)④确认 modal(`<dialog :open>` 内嵌表,抄 APIs.vue:219-245)→ `createPipeline` → toast + 跳 `/pipelines/:id`。
- [ ] **Step 1: 实现** → **Step 2: 验证** `npm run build` → **Step 3: 提交** `feat(web): 流水线新建向导与 FeatureDetail 下发入口(T12)`。

### Task 13: 前端 — 流水线详情页(阶段条 + 日志流 + 页签)

**Files:**
- Modify: `web/src/views/PipelineDetail.vue`(填充)

**Interfaces:**
- Consumes: T11 api;轮询契约:5s `getPipeline`+`pipelineLogs(id, cursor)`;`document.hidden` 时降 30s,回前台立即拉;终态(status∈success/failed/cancelled/rejected/waiting_review)停轮询。cursor=最后一条 seq。
- 结构:头部卡(#id + Feature 链接 + spec 版本 + runner + 状态徽标 + 操作:暂停/恢复/终止(confirmDialog));左栏 `steps steps-vertical` 四阶段(复用 FeatureDetail.vue:302-307 stepClass 模式;失败阶段行内 [重试]);右栏终端日志流(`bg-neutral text-neutral-content rounded` 容器,行=时间戳+channel 徽标+text;自动跟随,距底 ≥40px 暂停跟随+「回到最新」吸附条;>200 行只渲染尾部 200 行+折叠提示)。页签:测试结果(test_report JSON 渲染汇总行+用例表+失败 RawTail pre)/变更与回传(DiffStat 表 + pushed/branch + [回填到 Feature] btn-primary → backfillPipeline + toast;`waiting_review` 时页签顶部审核卡:[通过](reviewPipeline true)/[驳回](promptDialog 必填意见 → false)。
- [ ] **Step 1: 实现** → **Step 2: 验证** `npm run build` → **Step 3: 提交** `feat(web): 流水线详情——阶段条/轮询日志流/测试与回传页签(T13)`。

### Task 14: 前端 — 插件中心

**Files:**
- Modify: `web/src/views/settings/Plugins.vue`(填充)

**Interfaces:**
- Consumes: T11 `api/plugins.ts`(`listRegistries/addRegistry/refreshRegistry/listPlugins/installPlugin/togglePlugin/uninstallPlugin` — 在本任务补齐 plugins.ts 导出)。
- 结构:Tab「已安装」(`table table-zebra`:插件/来源徽标 badge-info=市场 badge-ghost=本地·git/版本/状态 toggle/操作 [权限][卸载 confirmDialog]);权限展开行(colspan):内容物推导文案(读后端 plugin_snapshot 或本地常量表——v1 用注册时后端存的 `meta` 字段?**决定:v1 权限列直接展示 `rev + 来源 + 内容物计数(agents/skills/hooks 数,refresh 时后端数好存 registry 响应)**,不做完整权限推导模型,确认 modal 展示同数据);Tab「市场」(来源 select + refreshRegistry 目录卡片 + [安装] → 确认 modal「安装后此插件将获得:…」→ installPlugin);[+ 添加来源] modal(git URL + 名称,失败内联 error)。
- [ ] **Step 1: 实现** → **Step 2: 验证** `npm run build` → **Step 3: 提交** `feat(web): 插件中心——已安装/市场/安装确认流(T14)`。

### Task 15: 整装与收尾

**Files:**
- Modify: `internal/webui/dist`(重建)、`README.md`(新增 `sentia agent` 一段)、`docs/prd-frontend-alignment.md`(追加执行层完成记录)

**Interfaces:**
- Consumes: 全部。
- [ ] **Step 1: 全量验证** — `cd web && npm run build`;`go build ./... && go vet ./... && go test ./...`;`make build` 产出 bin/sentia。
- [ ] **Step 2: 冒烟** — `go run ./cmd/sentia demo --data /tmp/agent-e2e` + serve + `sentia agent --data 同目录 --once`;手动:建流水线(CLI 缺席场景断言向导置灰与 failed 路径文案);有 claude CLI 时跑真 feature(可选,记录结果)。
- [ ] **Step 3: 文档回写 + 提交** — `git add -A && git commit -m "feat(agent): 执行流水线 MVP 收尾——dist 重建与文档回写(T15)"`。

---

## 自审记录(写计划者已跑)

- 覆盖:E-1(T7/T9)、E-2(T9 logs/T13)、E-3(T8/T13)、E-4(T9 review/T13)、E-5(T3/T9/T14)、E-6(T3 事件+审计);§4.4 插件模型(T2/T5/T9/T14);§4.7 UI(T11–T13);§4.8 API(T9)。approval_wait/PR 创建/多 repo 明确出范围(红线)。
- 类型一致性:Pipeline.status 枚举值在 T2(实体注释)/T3(ReviewPipeline)/T13(终态停轮询)三处一致;`MaterializedPlugin` T5→T6→T7 传递链一致。
- 遗留已知偏差(记录给评审):plugin_sets 表合并为 plugin_items + 快照(spec §6 允许"字段以实现评审为准");PR 链接不做,展示 branch+diff;B-12 workflow 级 resume 前端接通不在本计划(pipeline 自有 pause/resume)。
