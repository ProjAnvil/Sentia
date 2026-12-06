// claude.go implements the Claude CLI executor: SDK option assembly (buildClaudeOptions),
// availability probing (Available), the CanUseTool safety policy (canUseToolPolicy), and
// pipeline-level interruption (Interrupt). Run's real execution path needs a local claude CLI,
// outside unit-test scope (covered by the T15 smoke test).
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

// Execution-layer settings keys (T10 registers them into KnownSettings; this file only defines constants and reads them).
const (
	SettingAgentCLIPath      = "agent.cli_path"       // claude CLI path; default "claude"
	SettingAgentModel        = "agent.model"          // model name; empty = CLI default
	SettingAgentMaxBudgetUSD = "agent.max_budget_usd" // per-execution budget cap (USD); default "5"
)

// v1 defaults.
const (
	defaultAgentCLIPath      = "claude"
	defaultAgentMaxBudgetUSD = 5.0
	defaultAgentMaxTurns     = 200
	cliProbeTimeout          = 10 * time.Second
)

// ClaudeExecutor executes tasks through the local claude CLI (driven via claude-agent-sdk).
type ClaudeExecutor struct {
	get func(key string) string // settings reader (store.GetSetting injected; nil = all defaults)

	mu      sync.Mutex
	cancels map[int64]*runCancel // pipelineID -> cancel registration of the in-flight Run
	nextTok uint64               // monotonically increasing registration token
}

// runCancel is the cancel registration of one in-flight Run. The token keeps concurrent/
// resumed registrations of the same pipelineID from deleting each other: a Run that ends first only removes its own entry.
type runCancel struct {
	token  uint64
	cancel context.CancelFunc
}

// NewClaudeExecutor builds the claude executor. get comes from *store.Store's
// GetSetting (tests pass a map closure); nil means all settings default.
func NewClaudeExecutor(get func(key string) string) *ClaudeExecutor {
	return &ClaudeExecutor{get: get, cancels: make(map[int64]*runCancel)}
}

// Name implements Executor.
func (e *ClaudeExecutor) Name() string { return "claude" }

// setting reads a setting and TrimSpaces; without an injected getter it returns an empty string (defaults apply).
func (e *ClaudeExecutor) setting(key string) string {
	if e.get == nil {
		return ""
	}
	return strings.TrimSpace(e.get(key))
}

// cliPath returns agent.cli_path, falling back to "claude" when empty.
func (e *ClaudeExecutor) cliPath() string {
	if v := e.setting(SettingAgentCLIPath); v != "" {
		return v
	}
	return defaultAgentCLIPath
}

// modelName returns agent.model; empty = CLI default (returns an empty string).
func (e *ClaudeExecutor) modelName() string { return e.setting(SettingAgentModel) }

// maxBudgetUSD parses agent.max_budget_usd; empty/invalid/non-positive falls back to fallback.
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

// Available probes CLI availability: first exec.LookPath(cliPath); a miss returns
// (false, "claude CLI not on PATH: <cliPath>"); then runs `<cliPath> --version`
// (10s timeout) to verify executability; non-zero exit -> (false, reason).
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
		if r := []rune(reason); len(r) > 200 { // truncate by rune to avoid cutting UTF-8 mid-sequence
			reason = string(r[:200])
		}
		return false, fmt.Sprintf("claude CLI 探测失败(%s --version): %s", cliPath, reason)
	}
	return true, ""
}

// buildClaudeOptions assembles ExecInput into SDK options (pure function; reads no settings,
// does no I/O): CWD=Worktree, Plugins->local PluginConfig, Skills whitelist,
// "all", StrictMCPConfig, VerbatimPrompts, SettingSources=["project"],
// MaxBudgetUSD, MaxTurns (fallback 200), ResumeSessionID. The CLIPath/Model/
// budget setting fallbacks are completed by Run using settings; the CanUseTool policy needs
// the worktree's current branch resolved first, also assembled inside Run.
func buildClaudeOptions(in ExecInput) *claude.ClaudeAgentOptions {
	opts := claude.DefaultOptions()
	opts.CWD = in.Worktree
	opts.SystemPrompt = in.SystemPrompt
	opts.StrictMCPConfig = true
	opts.VerbatimPrompts = true
	opts.SettingSources = []claude.SettingSource{claude.SettingSourceProject}
	opts.Skills = "all"
	// Permission mode (2026-11-22 ruling): acceptEdits makes the file-edit auto-accept
	// explicit and deterministic — a headless pipeline must never stall on an edit the
	// "auto" classifier might intercept ("auto" suits interactive sessions). Edits skip
	// the CanUseTool callback under acceptEdits anyway; Bash still prompts, so the policy
	// assembled in Run keeps its git-push / cloud-metadata guard. bypassPermissions is
	// banned: it shadows the callback entirely (SDK warnings.go), disarming the only
	// Bash defense on the server.
	opts.PermissionMode = claude.PermissionModeAcceptEdits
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

// Run executes the task inside in.Worktree via the claude CLI; the message stream is mapped item by item to
// OnEvent (assistant text/tool calls -> "agent", system -> "system"), and result frames aggregate into
// ExecResult. When ctx carries WithPipelineID it is registered for Interrupt and unregistered when Run ends.
// The real execution path needs a local claude CLI and is not unit-tested.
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
	// Permission mode (2026-11-22 ruling): acceptEdits makes the file-edit auto-accept
	// explicit and deterministic — a headless pipeline must never stall on an edit the
	// "auto" classifier might intercept ("auto" suits interactive sessions). Edits skip
	// the callback under acceptEdits anyway; Bash still prompts, so the CanUseTool policy
	// above keeps its git-push / cloud-metadata guard. bypassPermissions is banned: it
	// shadows the callback entirely (SDK warnings.go), disarming the only Bash defense.
	opts.PermissionMode = claude.PermissionModeAcceptEdits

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
	// notifySession fires on the first session_id seen in the message stream (not only at the end) —
	// the runner persists it before Run finishes, so a resume after pause-during-run keeps the session.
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
					res.SessionID = m.SessionID // fallback when the result frame lacks a session id
				}
				notifySession(m.SessionID)
			case *claude.SystemMessage:
				emit("system", m.Subtype, m.Data)
			case *claude.ResultMessage:
				res.SessionID = m.SessionID
				res.FinalText = m.Result
				res.TotalCostUSD = m.TotalCostUSD
				res.NumTurns = m.NumTurns
				res.DurationMS = m.DurationMS
				res.StopReason = m.StopReason
				res.TerminalReason = m.TerminalReason
				res.Usage = m.Usage
				resultIs = m.IsError
				notifySession(m.SessionID)
				emit("agent", "usage", map[string]any{
					"total_cost_usd":  m.TotalCostUSD,
					"num_turns":       m.NumTurns,
					"duration_ms":     m.DurationMS,
					"stop_reason":     m.StopReason,
					"terminal_reason": m.TerminalReason,
					"usage":           m.Usage,
				})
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

// Interrupt cancels the in-flight Run of a pipelineID (no-op when unregistered). With multiple
// in-flight registrations of the same ID, cancels the newest (v1 is a single serial runner; same-ID concurrency is itself anomalous).
func (e *ClaudeExecutor) Interrupt(pipelineID int64) {
	e.mu.Lock()
	rc := e.cancels[pipelineID]
	e.mu.Unlock()
	if rc != nil {
		rc.cancel()
	}
}

// registerCancel registers a cancel function and returns a unique token; Run unregisters by token when it ends.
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

// unregisterCancel removes its own registration: when the entry's token does not match (already
// superseded by a newer registration of the same ID) it is not deleted, avoiding killing a later Run's Interrupt ability.
func (e *ClaudeExecutor) unregisterCancel(pipelineID int64, token uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if rc, ok := e.cancels[pipelineID]; ok && rc.token == token {
		delete(e.cancels, pipelineID)
	}
}

// currentBranch returns the currently checked-out branch of the repo at dir (detached HEAD normalizes to
// "HEAD"). The policy uses it to allow push in the "push current branch" form.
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

// ---- CanUseTool safety policy v1 ----
//
// Only Bash commands are intercepted; other tools pass through to the SDK PermissionMode:
//  1. git push to a non-task branch is denied: parse the refspec in the push arguments; the destination
//     branch (after stripping the refs/heads/ prefix) must equal the task branch; HEAD/current-branch
//     forms are allowed; forms that cannot be proven to push only the task branch — no refspec,
//     --all, --mirror, --tags — are denied outright.
//  2. curl/wget reaching 169.254.* or 100.100.* (AWS/Aliyun metadata ranges) is denied.
//
// Parsing is based on whitespace tokenization and segmentation by ; && || | newlines — no full shell
// grammar analysis: quote-wrapped tokens are checked after unquoting; quote variants like `git "push"`
// are re-checked via a normalized text (quotes->spaces) as a fallback; command substitution $(git push …)
// also gets caught by the post-segmentation tokenization. False denials are acceptable (conservative); keep the missed-denial surface minimal.

// commandSegmentSeps splits a compound command into single command segments.
const commandSegmentSeps = ";\n|&"

// gitPushRe locates "git push" in a command segment (left boundary is a non-identifier character,
// accommodating command substitution / subshell forms like "$(git push", "(git push").
var gitPushRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])git\s+push\b`)

// canUseToolPolicy returns the permission callback whose sole allowed push target is taskBranch.
func canUseToolPolicy(taskBranch string) claude.CanUseToolFunc {
	task := normalizeBranch(taskBranch)
	return func(toolName string, input map[string]any, _ claude.ToolPermissionContext) (claude.PermissionResult, error) {
		if !strings.EqualFold(toolName, "Bash") {
			return allow(), nil // non-Bash tools go to the SDK PermissionMode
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

// inspectSegment checks one command segment and returns a denial reason (empty = allow). The git push check runs
// on both the raw segment text and the quote-normalized text (quote variants like `git "push" origin main`
// miss gitPushRe on the raw text; normalization replaces `"`/`'` with spaces and re-checks —
// belt and braces: any pass yielding a denial reason denies; only both allowing means allow).
func inspectSegment(seg string, task string) string {
	fields := tokenize(seg)

	// curl/wget metadata ranges.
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

// checkPushSegment locates "git push" in a command segment and validates the following arguments;
// a miss returns an empty string (the caller decides whether to re-check on normalized text).
func checkPushSegment(seg string, task string) string {
	loc := gitPushRe.FindStringIndex(seg)
	if loc == nil {
		return ""
	}
	return checkPushRefspec(tokenize(seg[loc[1]:]), task)
}

// normalizeQuotes replaces quote characters in a segment with spaces, as a fallback for command variants:
// `git "push"` -> `git  push `. Tokenization is whitespace-based; tokens are unchanged after normalization.
func normalizeQuotes(s string) string {
	return strings.NewReplacer(`"`, " ", `'`, " ").Replace(s)
}

// checkPushRefspec validates the arguments after "git push"; returns a denial reason (empty = allow).
func checkPushRefspec(args []string, task string) string {
	var positional []string
	for _, tok := range args {
		switch tok {
		case "--all", "-all", "--mirror", "-mirror", "--tags", "-tags":
			return "git push --all/--mirror/--tags 无法限定任务分支,拒绝"
		}
		if strings.HasPrefix(tok, "-") {
			continue // flags (including --repo=…) skipped
		}
		positional = append(positional, tok)
	}
	if len(positional) == 0 {
		return "git push 未显式指定任务分支 refspec,拒绝"
	}
	refspecs := positional
	if len(positional) > 1 {
		refspecs = positional[1:] // first positional argument is the remote
	}
	for _, rs := range refspecs {
		dst := rs
		if i := strings.Index(rs, ":"); i >= 0 {
			dst = rs[i+1:]
			if dst == "" {
				dst = rs[:i] // "main:" empty dst = push to the same-named branch
			}
		}
		dst = normalizeBranch(dst)
		if strings.EqualFold(dst, "HEAD") {
			continue // HEAD (any case) = current (task) branch
		}
		if dst != task {
			return fmt.Sprintf("git push 目标分支 %q 非任务分支 %q,拒绝", dst, task)
		}
	}
	return ""
}

// normalizeBranch canonicalizes a branch name: strip quotes and the refs/heads/ prefix. git refs are
// case-sensitive, no case normalization — pushing MAIN while the task branch is main must be denied (it
// would create MAIN on the remote); HEAD's "current branch" semantics is decided by the caller's EqualFold.
func normalizeBranch(b string) string {
	b = strings.Trim(b, `"'`)
	return strings.TrimPrefix(b, "refs/heads/")
}

// splitCommand splits a compound command into segments by ; && || | and newlines.
func splitCommand(cmd string) []string {
	return strings.FieldsFunc(cmd, func(r rune) bool {
		return strings.ContainsRune(commandSegmentSeps, r)
	})
}

// tokenize splits on whitespace and strips surrounding quotes.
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

// isCurlLike reports whether a token is curl/wget (absolute paths like /usr/bin/curl accepted).
func isCurlLike(tok string) bool {
	name := tokenBasename(tok)
	return name == "curl" || name == "wget"
}

// tokenBasename takes the last path segment of a token.
func tokenBasename(tok string) string {
	if i := strings.LastIndex(tok, "/"); i >= 0 {
		return tok[i+1:]
	}
	return tok
}

// isMetadataHost reports whether a token points at 169.254.* / 100.100.* (cloud metadata ranges).
// Tolerates scheme, userinfo, port, path, and wrapping quotes.
func isMetadataHost(tok string) bool {
	tok = strings.Trim(tok, `"'`)
	tok = strings.TrimPrefix(tok, "https://")
	tok = strings.TrimPrefix(tok, "http://")
	if i := strings.IndexAny(tok, "/?#"); i >= 0 {
		tok = tok[:i]
	}
	if i := strings.LastIndex(tok, "@"); i >= 0 { // strip userinfo
		tok = tok[i+1:]
	}
	if i := strings.Index(tok, ":"); i >= 0 { // strip port
		tok = tok[:i]
	}
	return strings.HasPrefix(tok, "169.254.") || strings.HasPrefix(tok, "100.100.")
}

func allow() claude.PermissionResult { return &claude.PermissionResultAllow{} }

func deny(reason string) claude.PermissionResult {
	return &claude.PermissionResultDeny{Behavior: "deny", Message: reason}
}
