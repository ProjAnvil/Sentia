// runner.go 实现执行层编排核心 Runner（SPEC-AE T7）：轮询认领 queued 流水线，
// 依次推进 dispatching（repo 解析 + worktree + 快照下发）→ coding（插件物化 +
// 执行器）→ testing → reporting（diff 统计 + 推送 + 结果回填），全程心跳与
// pause/cancel 看门狗，事件流经 store.AppendEvent 落库。
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"sentia/internal/gitutil"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
)

// heartbeatInterval 心跳周期；pauseWatchInterval 是 pause/cancel 看门狗的
// 轮询周期。
const (
	heartbeatInterval   = 15 * time.Second
	pauseWatchInterval  = 2 * time.Second
	defaultPollInterval = 5 * time.Second

	// runnerID P0 单执行器的认领者标识（暂不落列，SPEC-AE §4.1）。
	runnerID = "sentia-runner-1"
)

// RunStore 收窄 runner 对 store 的依赖为实际消费的方法集：生产装配传
// *store.Store（下方编译期断言保证方法集吻合）；测试传假实现——store.Open
// 在测试二进制里因 vec0 迁移不可用，且 Store 字段不可导出、无法直接构造带
// 测试库的实例，接口化是唯一可控注入点（设计说明见任务报告）。
type RunStore interface {
	ClaimPipeline(runnerID string) (*model.AgentPipeline, error)
	GetPipeline(id int64) (*model.AgentPipeline, error)
	UpdatePipelineStatus(id int64, status, stage, errMsg string) error
	SetPipelineSession(id int64, sessionID string) error
	TouchPipelineHeartbeat(id int64) error
	SavePipelineResult(id int64, testReport, diffStat string, pushed bool) error
	AppendEvent(pipelineID int64, channel, payload string) (int64, error)
	GetRepo(id int64) (*model.Repo, error)
	RepoTokenEnc(id int64) (string, error)
	UpdateRepoLocalPath(id int64, localPath string) error
}

// 编译期校验生产 store 满足 runner 依赖。
var _ RunStore = (*store.Store)(nil)

// Runner 是执行层编排核心：v1 单执行器，串行消费 queued 流水线（同管道的
// 插件物化也依赖该串行性，见 plugins.go 前提注释）。
type Runner struct {
	St       RunStore        // 流水线/事件/repo 持久化依赖
	Executor Executor        // v1 单执行器
	Vault    *secrets.Vault  // repo 访问 token 解密；nil = 不带认证克隆/推送
	DataDir  string          // 数据根目录：<DataDir>/agent/{worktrees,plugins}、<DataDir>/repos/<repoID>
	Interval time.Duration   // 无任务时的轮询间隔，<=0 取 5s
}

// NewRunner 构造 Runner（vault 传 nil 则克隆/推送不带认证）。
func NewRunner(st RunStore, ex Executor, vault *secrets.Vault, dataDir string) *Runner {
	return &Runner{
		St: st, Executor: ex, Vault: vault, DataDir: dataDir,
		Interval: defaultPollInterval,
	}
}

// Loop 认领→执行→回报的主循环；每轮 runOne 包 panic recover，单条任务崩溃
// 不拖垮循环。ctx 取消即退出。
func (r *Runner) Loop(ctx context.Context) {
	interval := r.Interval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	for {
		if ctx.Err() != nil {
			return
		}
		p, err := r.St.ClaimPipeline(runnerID)
		if err != nil {
			log.Printf("[runner] 认领流水线失败: %v", err)
		} else if p != nil {
			r.runClaimed(ctx, p)
			continue // 立即尝试认领下一条（可能还有排队）
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// RunOnce 跑一轮认领即退（cmd `agent --once` 模式，供测试/冒烟）：认领一条
// queued 流水线，认领到则完整执行（含 panic recover）并返回 true；无任务或
// 认领失败返回 false。与 Loop 共用 runnerID，同一流水线不会被双进程重复认领。
func (r *Runner) RunOnce(ctx context.Context) bool {
	p, err := r.St.ClaimPipeline(runnerID)
	if err != nil {
		log.Printf("[runner] 认领流水线失败: %v", err)
		return false
	}
	if p == nil {
		return false
	}
	r.runClaimed(ctx, p)
	return true
}

// runClaimed 包一轮执行的 panic recover：panic 落 failed + system 事件。
func (r *Runner) runClaimed(ctx context.Context, p *model.AgentPipeline) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[runner] 流水线 %d panic: %v\n%s", p.ID, rec, debug.Stack())
			msg := fmt.Sprintf("runner panic: %v", rec)
			_ = r.St.UpdatePipelineStatus(p.ID, "failed", "", msg)
			r.emit(p.ID, "system", msg, nil)
		}
	}()
	if err := r.runOne(ctx, p); err != nil {
		log.Printf("[runner] 流水线 %d 执行失败: %v", p.ID, err)
	}
}

// runOne 编排单条流水线的完整执行（测试入口）。任一阶段失败：落 failed +
// 当前 stage + Error + system 事件，返回错误；pause/cancel 看门狗取消 ctx 时
// 尊重 API 已写的状态（不覆盖），发 system 事件后返回 nil。
func (r *Runner) runOne(ctx context.Context, p *model.AgentPipeline) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stage := "dispatching"
	// interrupted 处理 ctx 取消后的退出：API 已写的 paused/cancelled 不覆盖，
	// 只发事件；其余取消（如 runner 停机）按 failed 落库，避免流水线卡在
	// 运行态无人接管。
	interrupted := func(err error) error {
		if cur, gerr := r.St.GetPipeline(p.ID); gerr == nil &&
			(cur.Status == "paused" || cur.Status == "cancelled") {
			r.emit(p.ID, "system", "流水线已"+statusWord(cur.Status)+",runner 中断执行", nil)
			return nil
		}
		_ = r.St.UpdatePipelineStatus(p.ID, "failed", stage, "runner 中断: "+err.Error())
		r.emit(p.ID, "system", "runner 中断("+stage+"): "+err.Error(), nil)
		return fmt.Errorf("pipeline %d stage %s cancelled: %w", p.ID, stage, err)
	}
	// yield 在阶段流转与终态写之前复查执行资格：库内已被 API 置
	// paused/cancelled（不依赖 ctx——pause 可能落在看门狗 2s 轮询窗口内、
	// 或最后一次 ctx 感知点之后的 reporting 尾部），或 ctx 已取消时
	// stop=true 并按 interrupted 语义收尾（不覆盖库内状态，发 system 事件）。
	yield := func(cause error) (stop bool, retErr error) {
		if cur, gerr := r.St.GetPipeline(p.ID); gerr == nil &&
			(cur.Status == "paused" || cur.Status == "cancelled") {
			r.emit(p.ID, "system", "流水线已"+statusWord(cur.Status)+",runner 中断执行", nil)
			return true, nil
		}
		if ctx.Err() != nil {
			if cause == nil {
				cause = ctx.Err()
			}
			return true, interrupted(cause)
		}
		return false, nil
	}
	// fail 是统一错误出口：failed 写之前先 yield 复查（paused/cancelled 或
	// ctx 取消时不覆盖、走 interrupted 语义），否则 failed 状态 + system 事件。
	fail := func(err error) error {
		if stop, yerr := yield(err); stop {
			return yerr
		}
		_ = r.St.UpdatePipelineStatus(p.ID, "failed", stage, err.Error())
		r.emit(p.ID, "system", "执行失败("+stage+"): "+err.Error(), nil)
		return fmt.Errorf("pipeline %d stage %s failed: %w", p.ID, stage, err)
	}

	// 心跳 goroutine：周期刷新 heartbeat_at，runOne 返回即停。
	hbStop, hbDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(hbDone)
		tick := time.NewTicker(heartbeatInterval)
		defer tick.Stop()
		for {
			select {
			case <-hbStop:
				return
			case <-tick.C:
				_ = r.St.TouchPipelineHeartbeat(p.ID)
			}
		}
	}()
	defer func() { close(hbStop); <-hbDone }()

	// pause/cancel 看门狗：轮询库内状态，发现 paused/cancelled 即打断执行器
	// 并取消 ctx（API 侧 PausePipeline/CancelPipeline 已写好状态）。
	wdStop, wdDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(wdDone)
		tick := time.NewTicker(pauseWatchInterval)
		defer tick.Stop()
		for {
			select {
			case <-wdStop:
				return
			case <-tick.C:
				cur, err := r.St.GetPipeline(p.ID)
				if err != nil {
					continue
				}
				if cur.Status == "paused" || cur.Status == "cancelled" {
					r.Executor.Interrupt(p.ID)
					cancel()
					return
				}
			}
		}
	}()
	defer func() { close(wdStop); <-wdDone }()

	// ---------- dispatching ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	r.setStage(p, "dispatching", "dispatching")
	r.emit(p.ID, "dispatch", "已认领流水线,开始下发", map[string]any{
		"feature_id": p.FeatureID, "repo_id": p.RepoID, "branch": p.BranchName,
	})

	if ok, reason := r.Executor.Available(); !ok {
		return fail(fmt.Errorf("executor %s unavailable: %s", r.Executor.Name(), reason))
	}
	if p.BranchName == "" {
		return fail(fmt.Errorf("pipeline missing branch_name"))
	}
	repo, err := r.St.GetRepo(p.RepoID)
	if err != nil {
		return fail(fmt.Errorf("read repo %d: %w", p.RepoID, err))
	}
	localPath, err := r.repoLocalPath(repo)
	if err != nil {
		return fail(err)
	}
	// worktree 目录已存在时复用（paused→resume / failed→retry 的重下发：目录
	// 与分支按 ADR 0005 语义保留，AddWorktree 对已存在目录直接报错，不复用则
	// 重下发必炸）；同时跳过基线检出——续跑语义是从暂停/失败现场继续，不回拉
	// 基线。spec/plan 快照重写 + CommitAll 幂等（内容不变时 no-op）。
	wtDir := filepath.Join(r.DataDir, "agent", "worktrees", strconv.FormatInt(p.ID, 10))
	var wt *Worktree
	reused := false
	if fi, serr := os.Stat(wtDir); serr == nil && fi.IsDir() {
		wt, reused = &Worktree{Dir: wtDir, Branch: p.BranchName}, true
	} else {
		// 基线分支与当前 HEAD 不一致时先检出基线（worktree 从基线 HEAD 建分支）。
		if p.BaseBranch != "" {
			cur, berr := gitCurrentBranch(localPath)
			if berr != nil {
				return fail(berr)
			}
			if cur != p.BaseBranch {
				if _, err := runGit(localPath, "checkout", p.BaseBranch); err != nil {
					return fail(fmt.Errorf("checkout baseline branch %s: %w", p.BaseBranch, err))
				}
			}
		}
		wt, err = AddWorktree(localPath, p.BranchName, wtDir)
		if err != nil {
			return fail(err)
		}
	}
	// 提交身份由 CommitAll 以 git -c 命令级注入（不写共享配置,见 worktree.go）。
	if err := writeSnapshotFiles(wt.Dir, p); err != nil {
		return fail(err)
	}
	if _, err := CommitAll(wt.Dir, "sentia: 下发 spec 快照"); err != nil {
		return fail(err)
	}
	r.emit(p.ID, "dispatch", "spec/plan 快照已下发到分支 "+p.BranchName, map[string]any{
		"worktree": wt.Dir, "branch": p.BranchName, "base": p.BaseBranch,
		"worktree_reused": reused,
	})

	// ---------- coding ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	stage = "coding"
	r.setStage(p, "coding", "coding")
	r.emit(p.ID, "system", "进入 coding 阶段", nil)

	items, err := parsePluginSnapshot(p.PluginSnapshot)
	if err != nil {
		return fail(err)
	}
	plugins, err := MaterializePlugins(filepath.Join(r.DataDir, "agent", "plugins"), items)
	if err != nil {
		return fail(err)
	}
	if len(plugins) > 0 {
		names := make([]string, 0, len(plugins))
		for _, mp := range plugins {
			names = append(names, mp.Name)
		}
		r.emit(p.ID, "plugin", "插件已物化: "+strings.Join(names, ", "), map[string]any{"plugins": names})
	}

	res, err := r.Executor.Run(ExecInput{
		Ctx:             WithPipelineID(ctx, p.ID), // Run 前注入,否则 Interrupt no-op
		Worktree:        wt.Dir,
		SystemPrompt:    buildSystemPrompt(p),
		UserPrompt:      "按 plan 逐任务实施,完成后提交到当前分支",
		Plugins:         plugins,
		BudgetUSD:       p.BudgetUSD, // 0 = 执行器按设置兜底
		ResumeSessionID: p.SessionID, // 非空 = pause/resume 恢复会话
		OnEvent:         func(channel, text string, data map[string]any) { r.emit(p.ID, channel, text, data) },
		// 会话 ID 一到手就落库（执行中即回调,不等 Run 结束）——
		// pause-during-coding 后 resume 不丢会话。
		OnSession: func(sessionID string) {
			if err := r.St.SetPipelineSession(p.ID, sessionID); err != nil {
				log.Printf("[runner] 流水线 %d 会话即时落库失败: %v", p.ID, err)
			}
		},
	})
	if err != nil {
		return fail(err) // fail 内部先 yield:paused/cancelled/ctx 取消不落 failed
	}
	if res.SessionID != "" {
		if err := r.St.SetPipelineSession(p.ID, res.SessionID); err != nil {
			return fail(fmt.Errorf("record session ID: %w", err))
		}
	}

	// ---------- testing ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	stage = "testing"
	r.setStage(p, "testing", "testing")
	r.emit(p.ID, "system", "进入 testing 阶段", nil)

	var report *TestReport
	if cmd := DetectTestCmd(wt.Dir); cmd == "" {
		r.emit(p.ID, "test", "未探测到测试命令,跳过测试", nil)
		report = &TestReport{Cmd: "", Cases: []TestCase{}}
	} else {
		r.emit(p.ID, "test", "执行测试: "+cmd, nil)
		report, err = RunTests(ctx, wt.Dir, func(line string) { r.emit(p.ID, "test", line, nil) })
		if err != nil {
			return fail(err) // fail 内部先 yield:paused/cancelled/ctx 取消不落 failed
		}
	}

	// ---------- reporting ----------
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	stage = "reporting"
	r.setStage(p, "reporting", "reporting")
	r.emit(p.ID, "system", "进入 reporting 阶段", nil)

	// agent 未提交的变更兜底入库（已全部提交时 no-op）。
	if _, err := CommitAll(wt.Dir, "sentia: agent 变更兜底提交"); err != nil {
		return fail(err)
	}
	stats, err := DiffNumstat(wt.Dir, p.BaseBranch)
	if err != nil {
		return fail(fmt.Errorf("compute diff stats: %w", err))
	}
	// TODO(磁盘治理):worktree 终态统一不删（人工排查),v1 仅保留目录。
	pushed := false
	if gitutil.IsRemoteURL(repo.URL) {
		token, terr := r.repoToken(repo)
		if terr != nil {
			return fail(terr)
		}
		if err := PushBranch(wt.Dir, repo.URL, token, p.BranchName); err != nil {
			return fail(err)
		}
		pushed = true
	}
	testJSON, err := json.Marshal(report)
	if err != nil {
		return fail(fmt.Errorf("serialize test report: %w", err))
	}
	diffJSON, err := json.Marshal(stats)
	if err != nil {
		return fail(fmt.Errorf("serialize diff stats: %w", err))
	}
	if err := r.St.SavePipelineResult(p.ID, string(testJSON), string(diffJSON), pushed); err != nil {
		return fail(fmt.Errorf("backfill exec result: %w", err))
	}
	// 终态写之前的最后一次复查:reporting 尾部（CommitAll/diff/push 可达
	// 秒级）落进的 paused/cancelled 不得被 waiting_review 覆盖。
	if stop, yerr := yield(nil); stop {
		return yerr
	}
	if err := r.St.UpdatePipelineStatus(p.ID, "waiting_review", "reporting", ""); err != nil {
		return fail(fmt.Errorf("transition to waiting_review: %w", err))
	}
	pushWord := "未推送(本地 repo)"
	if pushed {
		pushWord = "已推送到远端"
	}
	r.emit(p.ID, "system", "执行完成:"+pushWord+",等待人工审核", map[string]any{
		"pushed": pushed, "files": len(stats),
	})
	return nil
}

// repoLocalPath 解析 repo 的本地工作副本路径（语义对照 server.repoLocalPath，
// 不反向依赖 server 包）：URL 非远端即本地路径（LocalPath 已有优先）；远端
// repo 无视 DB LocalPath 始终 CloneOrPull 到 <DataDir>/repos/<repoID> 并回写——
// 首次克隆回写的 LocalPath 若短路复用，基线将永不更新（每条流水线的下发
// 都应看到远端最新 HEAD）。
func (r *Runner) repoLocalPath(repo *model.Repo) (string, error) {
	if !gitutil.IsRemoteURL(repo.URL) {
		if repo.LocalPath != "" {
			return repo.LocalPath, nil
		}
		return repo.URL, nil
	}
	dir := filepath.Join(r.DataDir, "repos", strconv.FormatInt(repo.ID, 10))
	token, err := r.repoToken(repo)
	if err != nil {
		return "", err
	}
	if err := gitutil.CloneOrPull(dir, repo.URL, token); err != nil {
		return "", fmt.Errorf("clone/update repo %d(%s): %w", repo.ID, repo.URL, err)
	}
	if err := r.St.UpdateRepoLocalPath(repo.ID, dir); err != nil {
		return "", fmt.Errorf("write back repo %d local path: %w", repo.ID, err)
	}
	return dir, nil
}

// repoToken 解密 repo 的访问 token；Vault 缺失或无密文时返回空串（按无认证
// 处理），解密失败报错。
func (r *Runner) repoToken(repo *model.Repo) (string, error) {
	if r.Vault == nil {
		return "", nil
	}
	enc, err := r.St.RepoTokenEnc(repo.ID)
	if err != nil {
		return "", fmt.Errorf("read repo %d token: %w", repo.ID, err)
	}
	if enc == "" {
		return "", nil
	}
	token, err := r.Vault.Decrypt(enc)
	if err != nil {
		return "", fmt.Errorf("decrypt repo %d token: %w", repo.ID, err)
	}
	return token, nil
}

// setStage 推进流水线状态；写库失败仅记日志不阻断（后续步骤会以正式错误暴露
// 库级故障）。
func (r *Runner) setStage(p *model.AgentPipeline, status, stage string) {
	if err := r.St.UpdatePipelineStatus(p.ID, status, stage, ""); err != nil {
		log.Printf("[runner] 流水线 %d 状态推进到 %s/%s 失败: %v", p.ID, status, stage, err)
	}
}

// emit 追加一条流水线事件（payload 形如 {"text":...,"data":...}）；事件写入
// 失败不阻断主流程。
func (r *Runner) emit(pipelineID int64, channel, text string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	payload, err := json.Marshal(map[string]any{"text": text, "data": data})
	if err != nil {
		payload = []byte(fmt.Sprintf(`{"text":%q,"data":{}}`, text))
	}
	if _, err := r.St.AppendEvent(pipelineID, channel, string(payload)); err != nil {
		log.Printf("[runner] 流水线 %d 写 %s 事件失败: %v", pipelineID, channel, err)
	}
}

// writeSnapshotFiles 把冻结的 spec/plan 快照写入 worktree 的 sentia/ 目录
// （spec-v{N}.md 与 plan.md），供执行器与人工审阅对照。
func writeSnapshotFiles(wtDir string, p *model.AgentPipeline) error {
	dir := filepath.Join(wtDir, "sentia")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	spec := filepath.Join(dir, fmt.Sprintf("spec-v%d.md", p.SpecVersion))
	if err := os.WriteFile(spec, []byte(p.SpecSnapshot), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", spec, err)
	}
	plan := filepath.Join(dir, "plan.md")
	if err := os.WriteFile(plan, []byte(p.PlanSnapshot), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", plan, err)
	}
	return nil
}

// statusWord 把 paused/cancelled 转成事件文案用词。
func statusWord(status string) string {
	if status == "cancelled" {
		return "取消"
	}
	return "暂停"
}

// gitCurrentBranch 返回 dir 当前 HEAD 的分支名（detached HEAD 报错）。
func gitCurrentBranch(dir string) (string, error) {
	out, err := runGit(dir, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read %s current branch: %w", dir, err)
	}
	return strings.TrimSpace(out), nil
}

// snapshotPlugin 是 PluginSnapshot JSON 中的一项。契约（progress.md）：快照为
// []model.PluginItem 的 JSON，market/git 项的 GitURL（实体侧 json:"-" 不随标准
// 序列化输出）由 T9 建管道时经 registry 解析后以 git_url 键写入快照。
type snapshotPlugin struct {
	Name       string `json:"name"`
	SourceType string `json:"source_type"`
	Rev        string `json:"rev"`
	GitURL     string `json:"git_url"`
}

// parsePluginSnapshot 解析快照 JSON；空串/null 返回空切片。
func parsePluginSnapshot(raw string) ([]model.PluginItem, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return nil, nil
	}
	var snaps []snapshotPlugin
	if err := json.Unmarshal([]byte(s), &snaps); err != nil {
		return nil, fmt.Errorf("parse plugin_snapshot: %w", err)
	}
	items := make([]model.PluginItem, 0, len(snaps))
	for _, sp := range snaps {
		items = append(items, model.PluginItem{
			Name: sp.Name, SourceType: sp.SourceType, Rev: sp.Rev, GitURL: sp.GitURL,
		})
	}
	return items, nil
}

// runnerPreamble 是发给执行器的固定前言：角色 + 安全约束。
const runnerPreamble = "你是 Sentia 派出的编码 agent,在一个独立的 worktree 分支上完成功能开发任务。" +
	"约束:仅修改当前分支检出目录内的文件;不要切换分支、不要执行 push、不要改动 git 远端配置;" +
	"严格按 spec 与 plan 实施;完成后把全部变更提交到当前分支。"

// buildSystemPrompt 拼装执行器 SystemPrompt：前言 + spec 全文 + plan 全文。
// TODO(P1):注入 repo API 上下文（knotapi.ListAPIsByGroupIDs，feature 关联
// repo_groups 时）；v1 不接 knotapi，留此占位。
func buildSystemPrompt(p *model.AgentPipeline) string {
	var b strings.Builder
	b.WriteString(runnerPreamble)
	b.WriteString("\n\n# Spec(v")
	b.WriteString(strconv.Itoa(p.SpecVersion))
	b.WriteString(")\n\n")
	b.WriteString(p.SpecSnapshot)
	b.WriteString("\n\n# Plan\n\n")
	b.WriteString(p.PlanSnapshot)
	b.WriteString("\n")
	return b.String()
}
