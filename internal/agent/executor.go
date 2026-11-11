// executor.go 定义执行层抽象:ExecInput/ExecResult/Executor 接口、
// 执行器注册表(Executors/FindExecutor)与测试用 FakeExecutor。
// Claude CLI 执行器的实现在 claude.go。
package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// ExecInput 是一次代理执行的完整输入。Ctx 携带取消信号与 pipeline 归属
// (WithPipelineID——执行器据此注册 Interrupt 取消函数);OnEvent 把执行
// 中的消息流桥接出去:assistant 文本/工具调用 → "agent",系统消息 →
// "system"。
type ExecInput struct {
	Ctx             context.Context
	Worktree        string // CWD(任务 worktree,已检出任务分支)
	SystemPrompt    string // spec 模板拼装产物(含 spec 全文 + plan + repo API 上下文)
	UserPrompt      string // 任务指令:按 plan 实施,提交到当前分支
	Plugins         []MaterializedPlugin
	BudgetUSD       float64 // 0 = 由执行器按设置兜底(默认 5)
	MaxTurns        int     // 默认 200
	ResumeSessionID string // 非空 = 恢复会话
	OnEvent         func(channel, text string, data map[string]any)
	// OnSession 把执行中首次获得的 CLI 会话 ID 即时回传调用方（T7 runner
	// 据此在 Run 结束前就落库——pause-during-run 后 resume 不丢会话）；
	// 可为 nil。执行器保证只回调一次（首个携带 session_id 的消息）。
	OnSession func(sessionID string)
}

// ExecResult 是一次成功执行的结果:会话 ID(供恢复)与最终回复文本。
type ExecResult struct {
	SessionID string
	FinalText string
}

// Executor 是一个可用的代理执行器(如 claude CLI)。
type Executor interface {
	// Name 返回执行器注册名(如 "claude")。
	Name() string
	// Available 探测执行器是否可用:false + 原因(CLI 不在位/版本过低)。
	Available() (bool, string)
	// Run 在 in.Worktree 内执行任务,消息流经 in.OnEvent 桥出。
	Run(in ExecInput) (ExecResult, error)
	// Interrupt 是给 runner 的暂停钩子:取消 pipelineID 对应的在途 Run。
	// claude 实现里 v1 直接 cancel context。
	Interrupt(pipelineID int64)
}

// 注册表。默认空表回退到内置 claude 执行器(全默认设置);装配期
// (server/agent 命令)可 RegisterExecutor 注入读 store 设置的实例。
var (
	executorsMu sync.RWMutex
	executors   []Executor
)

// RegisterExecutor 把执行器加入注册表(装配期调用;nil 忽略)。
// ExecInput 携带的设置来自构造期闭包,因此不同设置来源应注册各自的
// 实例;FindExecutor 取首个同名者。
func RegisterExecutor(ex Executor) {
	if ex == nil {
		return
	}
	executorsMu.Lock()
	defer executorsMu.Unlock()
	executors = append(executors, ex)
}

// Executors 返回注册表快照。v1 仅 claude;未显式注册时返回默认设置
// 的 claude 执行器(cli_path=claude、预算 5)。
func Executors() []Executor {
	executorsMu.RLock()
	list := make([]Executor, len(executors))
	copy(list, executors)
	executorsMu.RUnlock()
	if len(list) > 0 {
		return list
	}
	return []Executor{NewClaudeExecutor(nil)}
}

// FindExecutor 按名查找执行器;找不到报错(错误含可用名列表)。
func FindExecutor(name string) (Executor, error) {
	list := Executors()
	for _, ex := range list {
		if ex.Name() == name {
			return ex, nil
		}
	}
	names := make([]string, 0, len(list))
	for _, ex := range list {
		names = append(names, ex.Name())
	}
	return nil, fmt.Errorf("executor %q not registered (available: %s)", name, strings.Join(names, ", "))
}

// agentCtxKey 是本包 context key 的私有类型,避免与他包冲突。
type agentCtxKey int

const pipelineIDKey agentCtxKey = iota

// WithPipelineID 把 pipeline ID 放入 ctx。Executor.Run 据此把自身的
// 取消函数注册进 Interrupt 表;未携带时 Run 不注册(Interrupt 找不到
// 目标,no-op)。调用方(T7 runner)发起 Run 前应注入。
func WithPipelineID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, pipelineIDKey, id)
}

// PipelineIDFromContext 取出 WithPipelineID 放入的 pipeline ID。
func PipelineIDFromContext(ctx context.Context) (int64, bool) {
	if ctx == nil {
		return 0, false
	}
	id, ok := ctx.Value(pipelineIDKey).(int64)
	return id, ok
}

// FakeExecEvent 是 FakeExecutor 脚本里的一条事件。
type FakeExecEvent struct {
	Channel string
	Text    string
	Data    map[string]any
}

// FakeExecutor 是测试用假执行器:Run 按脚本顺序发 OnEvent、返回可配置
// 的结果/错误,并记录收到的 ExecInput 与 Interrupt 调用。实现 Executor
// 接口(测试替身,勿用于生产)。
type FakeExecutor struct {
	FakeName      string          // Name(),空 → "fake"
	Events        []FakeExecEvent // Run 时按序发出的 OnEvent
	Result        ExecResult      // Run 的返回值
	Err           error           // 非空时 Run 报错
	UnavailReason string          // 非空 → Available()=(false, 原因)
	Inputs        []ExecInput     // 记录每次 Run 收到的输入
	Interrupts    []int64         // 记录 Interrupt 调用的 pipelineID
}

func (f *FakeExecutor) Name() string {
	if f.FakeName != "" {
		return f.FakeName
	}
	return "fake"
}

func (f *FakeExecutor) Available() (bool, string) {
	return f.UnavailReason == "", f.UnavailReason
}

func (f *FakeExecutor) Run(in ExecInput) (ExecResult, error) {
	f.Inputs = append(f.Inputs, in)
	// Run 开始即回调会话（模拟 claude 首条消息携带 session_id 的即时性）。
	if in.OnSession != nil && f.Result.SessionID != "" {
		in.OnSession(f.Result.SessionID)
	}
	for _, ev := range f.Events {
		if in.OnEvent != nil {
			in.OnEvent(ev.Channel, ev.Text, ev.Data)
		}
	}
	return f.Result, f.Err
}

func (f *FakeExecutor) Interrupt(pipelineID int64) {
	f.Interrupts = append(f.Interrupts, pipelineID)
}
