// claude.go 实现 Claude CLI 执行器:SDK 选项装配(buildClaudeOptions)、
// 可用性探测(Available)、CanUseTool 安全策略(canUseToolPolicy)与
// pipeline 级中断(Interrupt)。Run 的真实执行路径需本机 claude CLI,
// 不在单测范围(T15 冒烟覆盖)。
package agent

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	claude "github.com/ProjAnvil/claude-agent-sdk-golang"
)

// 执行层设置键(T10 注册进 KnownSettings;本文件只定义常量并读取)。
const (
	SettingAgentCLIPath      = "agent.cli_path"       // claude CLI 路径,默认 "claude"
	SettingAgentModel        = "agent.model"          // 模型名,空 = CLI 默认
	SettingAgentMaxBudgetUSD = "agent.max_budget_usd" // 单次执行预算上限(USD),默认 "5"
)

// v1 默认值。
const (
	defaultAgentCLIPath      = "claude"
	defaultAgentMaxBudgetUSD = 5.0
	defaultAgentMaxTurns     = 200
	cliProbeTimeout          = 10 * time.Second
)

// ClaudeExecutor 通过本地 claude CLI(经 claude-agent-sdk 驱动)执行任务。
type ClaudeExecutor struct {
	get func(key string) string // 设置读取(store.GetSetting 注入;nil = 全默认)

	mu      sync.Mutex
	cancels map[int64]*runCancel // pipelineID → 在途 Run 的取消注册
	nextTok uint64               // 注册 token 自增序号
}

// runCancel 是一个在途 Run 的取消注册。token 让同 pipelineID 的并发/
// 续跑注册互不误删:先结束的 Run 注销时只删自己的条目。
type runCancel struct {
	token  uint64
	cancel context.CancelFunc
}

// NewClaudeExecutor 构造 claude 执行器。get 来自 *store.Store 的
// GetSetting(测试传 map 闭包);nil 视为全部设置缺省。
func NewClaudeExecutor(get func(key string) string) *ClaudeExecutor {
	return &ClaudeExecutor{get: get, cancels: make(map[int64]*runCancel)}
}

// Name 实现 Executor。
func (e *ClaudeExecutor) Name() string { return "claude" }

// setting 读设置并 TrimSpace;get 未注入时返回空串(走默认)。
func (e *ClaudeExecutor) setting(key string) string {
	if e.get == nil {
		return ""
	}
	return strings.TrimSpace(e.get(key))
}

// cliPath 返回 agent.cli_path,空回退 "claude"。
func (e *ClaudeExecutor) cliPath() string {
	if v := e.setting(SettingAgentCLIPath); v != "" {
		return v
	}
	return defaultAgentCLIPath
}

// modelName 返回 agent.model,空 = CLI 默认(返回空串)。
func (e *ClaudeExecutor) modelName() string { return e.setting(SettingAgentModel) }

// maxBudgetUSD 解析 agent.max_budget_usd;空/非法/非正数回退 fallback。
func (e *ClaudeExecutor) maxBudgetUSD(fallback float64) float64 {
	v := e.setting(SettingAgentMaxBudgetUSD)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return fallback
	}
	return f
}

// Available 探测 CLI 可用性:先 exec.LookPath(cliPath),找不到 →
// (false, "claude CLI 不在位: <cliPath>");再跑 `<cliPath> --version`
// (10s 超时)验证可执行,非零退出 → (false, 原因)。
func (e *ClaudeExecutor) Available() (bool, string) {
	cliPath := e.cliPath()
	if _, err := exec.LookPath(cliPath); err != nil {
		return false, fmt.Sprintf("claude CLI 不在位: %s", cliPath)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cliProbeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, cliPath, "--version").CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return false, fmt.Sprintf("claude CLI 探测超时(%s --version, %s)", cliPath, cliProbeTimeout)
	}
	if err != nil {
		reason := strings.TrimSpace(string(out))
		if reason == "" {
			reason = err.Error()
		}
		if r := []rune(reason); len(r) > 200 { // 按 rune 截断,防切断 UTF-8
			reason = string(r[:200])
		}
		return false, fmt.Sprintf("claude CLI 探测失败(%s --version): %s", cliPath, reason)
	}
	return true, ""
}

// buildClaudeOptions 把 ExecInput 装配成 SDK 选项(纯函数,不读设置、
// 不做 I/O):CWD=Worktree、Plugins→local PluginConfig、Skills 白名单
// "all"、StrictMCPConfig、VerbatimPrompts、SettingSources=["project"]、
// MaxBudgetUSD、MaxTurns(兜底 200)、ResumeSessionID。CLIPath/Model/
// 预算设置的兜底由 Run 结合设置补齐;CanUseTool 策略需先解析 worktree
// 的当前分支,也在 Run 内装配。
func buildClaudeOptions(in ExecInput) *claude.ClaudeAgentOptions {
	opts := claude.DefaultOptions()
	opts.CWD = in.Worktree
	opts.SystemPrompt = in.SystemPrompt
	opts.StrictMCPConfig = true
	opts.VerbatimPrompts = true
	opts.SettingSources = []claude.SettingSource{claude.SettingSourceProject}
	opts.Skills = "all"
	opts.MaxBudgetUSD = in.BudgetUSD
	opts.MaxTurns = in.MaxTurns
	if opts.MaxTurns <= 0 {
		opts.MaxTurns = defaultAgentMaxTurns
	}
	if in.ResumeSessionID != "" {
		opts.Resume = in.ResumeSessionID
	}
	for _, p := range in.Plugins {
		opts.Plugins = append(opts.Plugins, claude.PluginConfig{Type: "local", Path: p.Path})
	}
	return opts
}

// Run 在 in.Worktree 内经 claude CLI 执行任务,消息流逐条映射 OnEvent
// (assistant 文本/工具调用 → "agent",system → "system"),结果帧聚合成
// ExecResult。ctx 携带 WithPipelineID 时注册进 Interrupt 表,Run 结束
// 注销。真实执行路径需本机 claude CLI,单测不覆盖。
func (e *ClaudeExecutor) Run(in ExecInput) (ExecResult, error) {
	if in.Ctx == nil {
		in.Ctx = context.Background()
	}
	if in.Worktree == "" {
		return ExecResult{}, fmt.Errorf("ExecInput.Worktree is empty, refusing to execute")
	}
	ctx, cancel := context.WithCancel(in.Ctx)
	defer cancel()
	if id, ok := PipelineIDFromContext(in.Ctx); ok {
		token := e.registerCancel(id, cancel)
		defer e.unregisterCancel(id, token)
	}

	opts := buildClaudeOptions(in)
	opts.CLIPath = e.cliPath()
	if m := e.modelName(); m != "" {
		opts.Model = m
	}
	if opts.MaxBudgetUSD <= 0 {
		opts.MaxBudgetUSD = e.maxBudgetUSD(defaultAgentMaxBudgetUSD)
	}
	taskBranch, err := currentBranch(in.Worktree)
	if err != nil {
		return ExecResult{}, fmt.Errorf("failed to resolve worktree current branch: %w", err)
	}
	opts.CanUseTool = canUseToolPolicy(taskBranch)

	var (
		res      ExecResult
		runErr   error
		resultIs bool
	)
	emit := func(channel, text string, data map[string]any) {
		if in.OnEvent != nil {
			in.OnEvent(channel, text, data)
		}
	}
	// notifySession 在消息流中首次拿到 session_id 时回调(不止结尾)——
	// runner 据此在 Run 结束前落库,pause-during-run 后 resume 不丢会话。
	var sessionNotified bool
	notifySession := func(id string) {
		if id == "" || sessionNotified || in.OnSession == nil {
			return
		}
		sessionNotified = true
		in.OnSession(id)
	}

	msgs, errs := claude.Query(ctx, in.UserPrompt, opts)
	for msgs != nil || errs != nil {
		select {
		case msg, ok := <-msgs:
			if !ok {
				msgs = nil
				continue
			}
			switch m := msg.(type) {
			case *claude.AssistantMessage:
				for _, b := range m.Content {
					switch blk := b.(type) {
					case *claude.TextBlock:
						emit("agent", blk.Text, nil)
					case *claude.ToolUseBlock:
						emit("agent", blk.Name, map[string]any{"id": blk.ID, "input": blk.Input})
					}
				}
				if res.SessionID == "" && m.SessionID != "" {
					res.SessionID = m.SessionID // 结果帧缺 session 时的兜底
				}
				notifySession(m.SessionID)
			case *claude.SystemMessage:
				emit("system", m.Subtype, m.Data)
			case *claude.ResultMessage:
				res.SessionID = m.SessionID
				res.FinalText = m.Result
				resultIs = m.IsError
				notifySession(m.SessionID)
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if err != nil {
				runErr = err
			}
		case <-ctx.Done():
			return res, fmt.Errorf("claude execution interrupted: %w", ctx.Err())
		}
	}
	if runErr != nil {
		return res, fmt.Errorf("claude execution error: %w", runErr)
	}
	if resultIs {
		return res, fmt.Errorf("claude execution failed: %s", res.FinalText)
	}
	if res.SessionID == "" && res.FinalText == "" {
		return res, fmt.Errorf("claude execution returned no result frame")
	}
	return res, nil
}

// Interrupt 取消 pipelineID 对应的在途 Run(未注册时 no-op)。同 ID
// 多个在途注册时取消最新的一个(v1 单 runner 串行,同 ID 并发本身异常)。
func (e *ClaudeExecutor) Interrupt(pipelineID int64) {
	e.mu.Lock()
	rc := e.cancels[pipelineID]
	e.mu.Unlock()
	if rc != nil {
		rc.cancel()
	}
}

// registerCancel 注册取消函数并返回唯一 token;Run 结束时凭 token 注销。
func (e *ClaudeExecutor) registerCancel(pipelineID int64, cancel context.CancelFunc) uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cancels == nil {
		e.cancels = make(map[int64]*runCancel)
	}
	e.nextTok++
	e.cancels[pipelineID] = &runCancel{token: e.nextTok, cancel: cancel}
	return e.nextTok
}

// unregisterCancel 注销自己的注册:条目 token 不匹配(已被更新的
// 同 ID 注册覆盖)时不删除,避免误杀后续 Run 的 Interrupt 能力。
func (e *ClaudeExecutor) unregisterCancel(pipelineID int64, token uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if rc, ok := e.cancels[pipelineID]; ok && rc.token == token {
		delete(e.cancels, pipelineID)
	}
}

// currentBranch 返回 dir 所在仓库当前检出的分支名(detached HEAD 归一为
// "HEAD")。策略据此放行"推当前分支"形态的 push。
func currentBranch(dir string) (string, error) {
	out, err := runGit(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	b := strings.TrimSpace(out)
	if b == "" {
		return "HEAD", nil
	}
	return b, nil
}

// ---- CanUseTool 安全策略 v1 ----
//
// 只拦 Bash 命令,其余工具放行交 SDK PermissionMode:
//  1. git push 到非任务分支拒绝:解析 push 参数中的 refspec,目标分支
//     (去掉 refs/heads/ 前缀后)必须等于任务分支;HEAD/当前分支形态放行;
//     无 refspec、--all、--mirror、--tags 等无法证明只推任务分支的形态
//     一律拒绝。
//  2. curl/wget 访问 169.254.* 与 100.100.*(AWS/阿里云元数据段)拒绝。
//
// 解析基于空白分词与 ; && || | 换行 分段,不做完整 shell 语法分析:
// 引号包裹的 token 剥引号后检查;`git "push"` 这类引号变形经归一文本
// (引号→空格)重查兜底;命令替换 $(git push …) 经分段后的分词也能命中。
// 误拒可接受(保守),漏拒面尽量小。

// commandSegmentSeps 用于把复合命令拆成单条命令段。
const commandSegmentSeps = ";\n|&"

// gitPushRe 在一段命令文本中定位 "git push"(前界为非标识符字符,
// 兼顾 "$(git push"、"(git push" 等命令替换/子 shell 形态)。
var gitPushRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])git\s+push\b`)

// canUseToolPolicy 返回以 taskBranch 为唯一放行推送目标的权限回调。
func canUseToolPolicy(taskBranch string) claude.CanUseToolFunc {
	task := normalizeBranch(taskBranch)
	return func(toolName string, input map[string]interface{}, _ claude.ToolPermissionContext) (claude.PermissionResult, error) {
		if !strings.EqualFold(toolName, "Bash") {
			return allow(), nil // 非 Bash 工具交 SDK PermissionMode
		}
		cmd, _ := input["command"].(string)
		if strings.TrimSpace(cmd) == "" {
			return allow(), nil
		}
		for _, seg := range splitCommand(cmd) {
			if reason := inspectSegment(seg, task); reason != "" {
				return deny(reason), nil
			}
		}
		return allow(), nil
	}
}

// inspectSegment 检查单条命令段,返回拒绝原因(空 = 放行)。git push 检查在
// 原始段文本与引号归一文本上各跑一遍(`git "push" origin main` 这类引号
// 变形在原始文本上不命中 gitPushRe;归一把 `"`/`'` 替换为空格后重查兜底,
// 双保险——任一遍给出拒绝原因即拒绝,两遍都放行才放行)。
func inspectSegment(seg string, task string) string {
	fields := tokenize(seg)

	// curl/wget 元数据段。
	for i, tok := range fields {
		if isCurlLike(tok) {
			for _, rest := range fields[i+1:] {
				if isMetadataHost(rest) {
					return fmt.Sprintf("拒绝访问云元数据地址: %s", rest)
				}
			}
		}
	}

	if reason := checkPushSegment(seg, task); reason != "" {
		return reason
	}
	if norm := normalizeQuotes(seg); norm != seg {
		if reason := checkPushSegment(norm, task); reason != "" {
			return reason
		}
	}
	return ""
}

// checkPushSegment 在一段命令文本中定位 "git push" 并校验其后续参数;
// 未命中返回空串(交由调用方决定是否在归一文本上重查)。
func checkPushSegment(seg string, task string) string {
	loc := gitPushRe.FindStringIndex(seg)
	if loc == nil {
		return ""
	}
	return checkPushRefspec(tokenize(seg[loc[1]:]), task)
}

// normalizeQuotes 把段文本中的引号字符替换为空格,用于命令变形兜底:
// `git "push"` → `git  push `。tokenize 本身按空白分词,归一后 token 不变。
func normalizeQuotes(s string) string {
	return strings.NewReplacer(`"`, " ", `'`, " ").Replace(s)
}

// checkPushRefspec 校验 "git push" 之后的参数;返回拒绝原因(空 = 放行)。
func checkPushRefspec(args []string, task string) string {
	var positional []string
	for _, tok := range args {
		switch tok {
		case "--all", "-all", "--mirror", "-mirror", "--tags", "-tags":
			return "git push --all/--mirror/--tags 无法限定任务分支,拒绝"
		}
		if strings.HasPrefix(tok, "-") {
			continue // 旗帜(含 --repo=… 等)跳过
		}
		positional = append(positional, tok)
	}
	if len(positional) == 0 {
		return "git push 未显式指定任务分支 refspec,拒绝"
	}
	refspecs := positional
	if len(positional) > 1 {
		refspecs = positional[1:] // 首个位置参数是 remote
	}
	for _, rs := range refspecs {
		dst := rs
		if i := strings.Index(rs, ":"); i >= 0 {
			dst = rs[i+1:]
			if dst == "" {
				dst = rs[:i] // "main:" 空 dst = 推到同名分支
			}
		}
		dst = normalizeBranch(dst)
		if strings.EqualFold(dst, "HEAD") {
			continue // HEAD(任意大小写)= 当前(任务)分支
		}
		if dst != task {
			return fmt.Sprintf("git push 目标分支 %q 非任务分支 %q,拒绝", dst, task)
		}
	}
	return ""
}

// normalizeBranch 统一分支名:剥引号与 refs/heads/ 前缀。git ref 大小写
// 敏感,不做大小写归一——任务分支 main 时推 MAIN 必须被拒(会在远端
// 新建 MAIN);HEAD 的"当前分支"语义由调用方 EqualFold 判定。
func normalizeBranch(b string) string {
	b = strings.Trim(b, `"'`)
	return strings.TrimPrefix(b, "refs/heads/")
}

// splitCommand 把复合命令按 ; && || | 换行 拆段。
func splitCommand(cmd string) []string {
	return strings.FieldsFunc(cmd, func(r rune) bool {
		return strings.ContainsRune(commandSegmentSeps, r)
	})
}

// tokenize 按空白分词并剥首尾引号。
func tokenize(s string) []string {
	raw := strings.Fields(s)
	out := make([]string, 0, len(raw))
	for _, tok := range raw {
		tok = strings.Trim(tok, `"'`)
		if tok != "" {
			out = append(out, tok)
		}
	}
	return out
}

// isCurlLike 判断 token 是否 curl/wget(兼容绝对路径 /usr/bin/curl)。
func isCurlLike(tok string) bool {
	name := tokenBasename(tok)
	return name == "curl" || name == "wget"
}

// tokenBasename 取 token 最后一个路径段。
func tokenBasename(tok string) string {
	if i := strings.LastIndex(tok, "/"); i >= 0 {
		return tok[i+1:]
	}
	return tok
}

// isMetadataHost 判断 token 是否指向 169.254.* / 100.100.*(云元数据段)。
// 容忍 scheme、userinfo、端口、路径与包裹引号。
func isMetadataHost(tok string) bool {
	tok = strings.Trim(tok, `"'`)
	tok = strings.TrimPrefix(tok, "https://")
	tok = strings.TrimPrefix(tok, "http://")
	if i := strings.IndexAny(tok, "/?#"); i >= 0 {
		tok = tok[:i]
	}
	if i := strings.LastIndex(tok, "@"); i >= 0 { // 剥 userinfo
		tok = tok[i+1:]
	}
	if i := strings.Index(tok, ":"); i >= 0 { // 剥端口
		tok = tok[:i]
	}
	return strings.HasPrefix(tok, "169.254.") || strings.HasPrefix(tok, "100.100.")
}

func allow() claude.PermissionResult { return &claude.PermissionResultAllow{} }

func deny(reason string) claude.PermissionResult {
	return &claude.PermissionResultDeny{Behavior: "deny", Message: reason}
}
