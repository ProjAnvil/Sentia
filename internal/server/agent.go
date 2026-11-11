// agent.go 实现 agent 执行层的 HTTP API（SPEC-AE T9）：流水线建立/列表/
// 详情/日志/diff、审核 gate 与动作、执行器可用性、插件与 registry 管理。
// 路由挂载见 mountAgentRoutes（由 Handler() 调用）；响应惯例与 server.go
// 一致：无包装直出实体、写成功 fiber.Map{"ok":true}、错误 bodyErr /
// fiber.NewError(404/409/502)。
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/agent"
	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/model"
	"sentia/internal/store"
)

// pipelineStaleHeartbeat 心跳超时阈值：运行态超过该时长无心跳视为 stale
// （与 runner 侧 90s 无心跳转 paused 的口径一致）。
const pipelineStaleHeartbeat = 90 * time.Second

// pipelineRunningSet 运行态集合（与 store.pipelineRunningStatuses 同口径；
// store 侧为私有变量，此处独立维护判定 stale 心跳）。
var pipelineRunningSet = map[string]bool{
	"dispatching": true, "coding": true, "testing": true, "reporting": true,
}

// defaultPipelineBudgetUSD 与 ClaudeExecutor 默认预算一致（agent/claude.go）。
const defaultPipelineBudgetUSD = 5.0

// mountAgentRoutes 挂载 agent 执行层路由（E 层）。GET 走 api 组统一的
// feature:read 读侧校验；写操作均为 entity:write。
func (s *Server) mountAgentRoutes(api fiber.Router) {
	// 执行器注册（幂等）：注册读 store 设置的 claude 实例。Executors() 对
	// 空表有默认实例回退（FindExecutor("claude") 永远命中），不能作为幂等
	// 判据，改用 Server 级标志防 Handler() 重复调用导致重复注册。
	if !s.agentExecutorsMounted {
		agent.RegisterExecutor(agent.NewClaudeExecutor(s.St.GetSetting))
		s.agentExecutorsMounted = true
	}

	// 流水线
	api.Get("/pipelines", s.handlePipelines)
	api.Post("/pipelines", s.handleCreatePipeline)
	api.Get("/pipelines/:id", s.handleGetPipeline)
	api.Get("/pipelines/:id/logs", s.handlePipelineLogs)
	api.Get("/pipelines/:id/diff", s.handlePipelineDiff)
	api.Post("/pipelines/:id/actions", s.handlePipelineAction)
	api.Post("/pipelines/:id/review", s.handlePipelineReview)
	api.Post("/pipelines/:id/backfill", s.handlePipelineBackfill)

	// 执行器 / 插件 registry / 插件清单
	api.Get("/agent/executors", s.handleExecutors)
	api.Get("/plugin-registries", s.handlePluginRegistries)
	api.Post("/plugin-registries", s.handleCreatePluginRegistry)
	api.Delete("/plugin-registries/:id", s.handleDeletePluginRegistry)
	api.Post("/plugin-registries/:id/refresh", s.handleRefreshPluginRegistry)
	api.Get("/plugins", s.handlePlugins)
	api.Post("/plugins", s.handleInstallPlugin)
	api.Patch("/plugins/:id", s.handleTogglePlugin)
	api.Delete("/plugins/:id", s.handleDeletePlugin)
}

// ---------- 流水线 ----------

// sweepStalePipelines 心跳超时 sweep（读入口顺带调用，阈值 now-90s）：把
// runner 崩溃后心跳枯竭的运行态流水线转 paused，否则 resume/retry 守卫只认
// paused|failed，会永久卡运行态。best-effort，失败不阻断读路径。
func (s *Server) sweepStalePipelines() {
	s.St.StalePausePipelines(time.Now().Add(-pipelineStaleHeartbeat))
}

// handlePipelines 流水线列表（id 倒序）+ 看板汇总。
func (s *Server) handlePipelines(c *fiber.Ctx) error {
	s.sweepStalePipelines()
	limit, _ := strconv.Atoi(c.Query("limit"))
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	list := []model.AgentPipeline{}
	if all {
		l, err := s.St.ListPipelines(limit, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		list = l
	} else {
		for _, id := range ids { // DR4：非系统管理员收敛为成员项目合集
			l, _ := s.St.ListPipelines(limit, id)
			list = append(list, l...)
		}
		if limit > 0 && len(list) > limit {
			list = list[:limit]
		}
	}
	running, waiting, failedToday, doneToday, err := s.St.PipelineSummaries()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{
		"pipelines": list,
		"summary": fiber.Map{
			"running":        running,
			"waiting_review": waiting,
			"failed_today":   failedToday,
			"done_today":     doneToday,
		},
	})
}

// pipelineDetail 单条流水线响应：实体字段 + 派生的 stale_heartbeat。
type pipelineDetail struct {
	model.AgentPipeline
	StaleHeartbeat bool `json:"stale_heartbeat"`
}

// handleGetPipeline 流水线详情（附加 stale_heartbeat：运行态且心跳>90s）。
// 入口顺带跑一次心跳 sweep——详情页 5s 轮询是卡死流水线被发现的主要入口。
func (s *Server) handleGetPipeline(c *fiber.Ctx) error {
	s.sweepStalePipelines()
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	stale := pipelineRunningSet[p.Status] && time.Since(p.HeartbeatAt) > pipelineStaleHeartbeat
	return c.JSON(pipelineDetail{AgentPipeline: *p, StaleHeartbeat: stale})
}

// handlePipelineLogs 事件流（seq 升序，after 增量拉取）+ 当前状态。
func (s *Server) handlePipelineLogs(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	after, _ := strconv.ParseInt(c.Query("after"), 10, 64)
	events, err := s.St.ListEventsAfter(id, after, 500)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"events": events, "status": p.Status})
}

// diffFile 与 runner 写入的 DiffStat JSON 同构：[{path,add,del}]。
type diffFile struct {
	Path string `json:"path"`
	Add  int    `json:"add"`
	Del  int    `json:"del"`
}

// handlePipelineDiff 变更统计（DiffStat JSON 解析后直出）+ 分支 + 推送位。
func (s *Server) handlePipelineDiff(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	files := make([]diffFile, 0)
	if p.DiffStat != "" {
		if err := json.Unmarshal([]byte(p.DiffStat), &files); err != nil {
			// Coded exit: diff_stat is runner-written data, a parse failure is internal.
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	return c.JSON(fiber.Map{"files": files, "branch": p.BranchName, "pushed": p.Pushed})
}

// handleCreatePipeline 建立并排队流水线。校验链：spec 冻结 → feature 状态
// ∈{planned,implementing} → repo 挂靠（B2）→ 执行器可用；副作用：感知 repo
// 拿 HEAD → 冻结 spec/plan/插件快照 → CreatePipeline → AdvanceFeature
// （planned→implementing，幂等）→ 审计 pipeline.create。
// 分片时代（规格 §9.4 g）：spec/plan 快照改引用该 repo 下系统需求的冻结
// 分片——body.system_requirement_id 显式指定，或按 repo 唯一分片自动解析；
// feature 无系统需求（legacy）走原 feature 级全量 spec 路径，行为不变。
func (s *Server) handleCreatePipeline(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body struct {
		FeatureID           int64  `json:"feature_id"`
		SpecVersion         int    `json:"spec_version"`
		SystemRequirementID int64  `json:"system_requirement_id"`
		RepoID              int64  `json:"repo_id"`
		BaseBranch          string `json:"base_branch"`
		Executor            string `json:"executor"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// RBAC v2：经叠加授权时限定 feature 所属项目内下发
	if !s.St.Allowed(u, "entity:write") {
		if _, err := s.requireProject(c, "entity:write", s.projectOfFeature(body.FeatureID)); err != nil {
			return err
		}
	}
	if body.FeatureID <= 0 || body.RepoID <= 0 {
		return bodyErr(c, errors.New("feature_id and repo_id are required and must be positive integers"))
	}
	executorName := strings.TrimSpace(body.Executor)
	if executorName == "" {
		executorName = "claude"
	}

	// ⓪ 系统需求分片解析（§9.4 g）：分片引用 + repo 一致性校验。
	sr, err := s.resolvePipelineSystemRequirement(body.FeatureID, body.RepoID, body.SystemRequirementID)
	if err != nil {
		return bodyErr(c, err)
	}

	// ① spec 冻结：只有冻结版本才可作为下发基线（防执行中 spec 漂移）。
	// 分片引用时 spec_version 可缺省（取该分片最新冻结版）；legacy 路径必填。
	var specContent string
	specVersion := body.SpecVersion
	if sr != nil {
		if specVersion > 0 {
			var frozen bool
			specContent, frozen, err = s.St.GetSpecVersion(body.FeatureID, sr.ID, specVersion)
			if err != nil {
				return bodyErr(c, err)
			}
			if !frozen {
				return bodyErr(c, fmt.Errorf("spec shard not frozen (feature %d system requirement %d version %d), freeze it before dispatch",
					body.FeatureID, sr.ID, specVersion))
			}
		} else {
			specContent, specVersion, err = s.St.LatestFrozenSpecShard(body.FeatureID, sr.ID)
			if err != nil {
				return bodyErr(c, fmt.Errorf("system requirement %d has no frozen spec shard (pass the B4 gate first): %v", sr.ID, err))
			}
		}
	} else {
		if specVersion <= 0 {
			return bodyErr(c, errors.New("feature_id, spec_version and repo_id are required and must be positive integers"))
		}
		var frozen bool
		specContent, frozen, err = s.St.GetSpecVersion(body.FeatureID, 0, specVersion)
		if err != nil {
			return bodyErr(c, err)
		}
		if !frozen {
			return bodyErr(c, fmt.Errorf("spec not frozen (feature %d version %d), freeze it before dispatch", body.FeatureID, specVersion))
		}
	}

	// ② feature 状态：仅 planned（首次下发）/ implementing（重跑）可建。
	feat, err := s.St.GetFeature(body.FeatureID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	if feat.State != "planned" && feat.State != "implementing" {
		return bodyErr(c, fmt.Errorf("feature state is %s, only planned/implementing can be dispatched", feat.State))
	}

	// plan 快照：runner 据此拼装执行提示词，缺 plan 直接拒绝。分片引用取该
	// 分片 plan（无分片 plan 时 LatestPlan 内部回退 legacy 组，迁移窗口兼容）。
	var planContent string
	if sr != nil {
		planContent, err = s.St.LatestPlan(body.FeatureID, sr.ID)
	} else {
		planContent, err = s.St.LatestPlan(body.FeatureID, 0)
	}
	if err != nil {
		return bodyErr(c, err)
	}

	// ③ repo 挂靠（B2）：feature 需求条目挂靠的 repo 之内。
	repo, err := s.St.GetRepo(body.RepoID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	repoIDs, err := s.St.FeatureRepoIDs(body.FeatureID)
	if err == nil && len(repoIDs) > 0 {
		linked := false
		for _, rid := range repoIDs {
			if rid == body.RepoID {
				linked = true
				break
			}
		}
		if !linked {
			return bodyErr(c, fmt.Errorf("repo %d is not attached to this feature (attached repos: %v)", body.RepoID, repoIDs))
		}
	}
	// TODO(B2): feature 无挂靠数据时仅校验 repo 存在，待 B2 挂靠必填后收紧。

	// ③b 同 repo 运行中互斥（SPEC-AE §4.1「同一 repo 同时至多一条运行中
	// 流水线」）：已有排队/运行中的流水线时 409——双开标签/双击提交不再
	// 产出两条并发流水线（worktree/分支同名互踩）。
	if active, aerr := s.St.HasActivePipelineForRepo(body.RepoID, 0); aerr != nil {
		return errcode.FailWrap(c, aerr, errcode.INTERNAL_ERROR, aerr)
	} else if active != nil {
		// Coded exit: same-repo mutual exclusion, 409 carrying the active pipeline id.
		return errcode.Fail(c, errcode.PIPELINE_ALREADY_RUNNING, active.ID)
	}

	// ④ 执行器可用性：CLI 不在位等情况下尽早拒绝，避免排队后即失败。
	ex, err := agent.FindExecutor(executorName)
	if err != nil {
		return bodyErr(c, err)
	}
	if ok, reason := ex.Available(); !ok {
		return bodyErr(c, fmt.Errorf("executor %s unavailable: %s", executorName, reason))
	}

	// 副作用链：感知 repo（确保克隆 + 拿 HEAD）→ 快照冻结 → 建流水线。
	sensed, err := s.SenseRepo(body.RepoID, false)
	if err != nil {
		// Coded exit: spec 3.1 lands this site on INTERNAL_ERROR (was a bare 502).
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	head, _ := sensed["head"].(string)
	if head == "" {
		head = repo.LastHead
	}
	pluginSnapshot, err := s.buildPluginSnapshot()
	if err != nil {
		return bodyErr(c, err)
	}
	baseBranch := strings.TrimSpace(body.BaseBranch)
	if baseBranch == "" {
		baseBranch = repo.DefaultBranch
	}
	p := &model.AgentPipeline{
		FeatureID:           body.FeatureID,
		RepoID:              body.RepoID,
		SystemRequirementID: systemRequirementIDOf(sr),
		SpecVersion:         specVersion,
		SpecSnapshot:        specContent,
		PlanSnapshot:        planContent,
		PluginSnapshot:      pluginSnapshot,
		BaseBranch:          baseBranch,
		BranchName:          agent.BranchName(body.FeatureID),
		Executor:            executorName,
		RepoHead:            head,
		BudgetUSD:           budgetFromSettings(s.St.GetSetting(agent.SettingAgentMaxBudgetUSD)),
		CreatedBy:           u.Name,
	}
	if err := s.St.CreatePipeline(p); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// planned→implementing（幂等：已是 implementing 时 no-op）；失败不回滚
	// 流水线（排队仍有效）。Coded exit: compound success — the pipeline row is
	// already queued, so the advance failure is a server-side partial failure:
	// 500 PIPELINE_STAGE_ADVANCE_FAILED per spec 3.2 (was a bare 409).
	if err := s.St.AdvanceFeature(body.FeatureID, "implementing", u.Name, u.ID); err != nil {
		return errcode.FailWrap(c, err, errcode.PIPELINE_STAGE_ADVANCE_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "pipeline.create", "pipeline", p.ID,
		fmt.Sprintf("feature=%d repo=%d system_requirement=%d executor=%s branch=%s spec=v%d budget=%.2f",
			body.FeatureID, body.RepoID, p.SystemRequirementID, executorName, p.BranchName, p.SpecVersion, p.BudgetUSD))
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": p.ID, "system_requirement_id": p.SystemRequirementID})
}

// resolvePipelineSystemRequirement 解析流水线引用的系统需求分片（规格 §9.4 g）：
// 显式 system_requirement_id > 按 repo 唯一分片自动解析；校验分片属于该 feature
// 且 repo 一致（pipeline.RepoID == system_requirement.RepoID）。feature 无系统
// 需求返回 (nil, nil)——legacy feature 级全量 spec 路径。
func (s *Server) resolvePipelineSystemRequirement(featureID, repoID, srID int64) (*model.SystemRequirement, error) {
	if srID > 0 {
		sr, err := s.St.GetSystemRequirement(srID)
		if err != nil {
			return nil, fmt.Errorf("system requirement %d not found", srID)
		}
		if sr.FeatureID != featureID {
			return nil, fmt.Errorf("system requirement %d does not belong to feature %d", srID, featureID)
		}
		if sr.RepoID != repoID {
			return nil, fmt.Errorf("repo consistency check failed: system requirement %d is attached to repo %d, which does not match dispatched repo %d",
				srID, sr.RepoID, repoID)
		}
		return sr, nil
	}
	srs, err := s.St.ListSystemRequirements(featureID)
	if err != nil || len(srs) == 0 {
		return nil, nil // legacy：feature 无系统需求，走全量 spec 路径
	}
	var hit *model.SystemRequirement
	n := 0
	for i := range srs {
		if srs[i].RepoID == repoID {
			hit = &srs[i]
			n++
		}
	}
	switch {
	case n == 0:
		return nil, fmt.Errorf("repo %d has no system requirement shard under feature %d (B4 generates spec per system requirement shard; add system requirements or re-run B4 first)", repoID, featureID)
	case n > 1:
		return nil, fmt.Errorf("repo %d has %d system requirement shards under feature %d, system_requirement_id must be specified explicitly", repoID, featureID, n)
	}
	return hit, nil
}

// systemRequirementIDOf 取分片 ID（nil 安全，legacy 为 0）。
func systemRequirementIDOf(sr *model.SystemRequirement) int64 {
	if sr == nil {
		return 0
	}
	return sr.ID
}

// budgetFromSettings 解析 agent.max_budget_usd；空/非法/非正回退默认 5
// （与 ClaudeExecutor.maxBudgetUSD 同口径）。
func budgetFromSettings(v string) float64 {
	v = strings.TrimSpace(v)
	if v == "" {
		return defaultPipelineBudgetUSD
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return defaultPipelineBudgetUSD
	}
	return f
}

// pluginSnapshotItem 是 PluginSnapshot JSON 中的一项。契约键名固定
// （name/source_type/rev/git_url，T7 runner.parsePluginSnapshot 消费）；
// model.PluginItem.GitURL 带 json:"-"，不能直接序列化实体，须显式组装。
type pluginSnapshotItem struct {
	Name       string `json:"name"`
	SourceType string `json:"source_type"`
	Rev        string `json:"rev"`
	GitURL     string `json:"git_url"`
}

// buildPluginSnapshot 冻结启用插件的快照：market/git 项的 git_url 由
// RegistryID 查 registry 解析；local 项为本地插件目录（约定
// <DataDir>/agent/plugins/<name>，物化时原地校验）。任一项无法解析即报错
// ——宁可建失败，也不下发注定在 coding 阶段物化失败的快照。
func (s *Server) buildPluginSnapshot() (string, error) {
	items, err := s.St.EnabledPlugins()
	if err != nil {
		return "", fmt.Errorf("failed to read enabled plugins: %w", err)
	}
	regs, err := s.St.ListRegistries()
	if err != nil {
		return "", fmt.Errorf("failed to read plugin registry: %w", err)
	}
	regURL := make(map[int64]string, len(regs))
	for _, r := range regs {
		regURL[r.ID] = r.GitURL
	}
	out := make([]pluginSnapshotItem, 0, len(items)) // 非-nil:空快照序列化为 []
	for _, it := range items {
		url := ""
		switch it.SourceType {
		case "market", "git":
			url = regURL[it.RegistryID]
			if url == "" {
				return "", fmt.Errorf("registry(%d) of plugin %s is not registered or was deleted, cannot resolve git_url", it.RegistryID, it.Name)
			}
			if it.Rev == "" {
				return "", fmt.Errorf("plugin %s (%s entry) missing rev pin", it.Name, it.SourceType)
			}
		case "local":
			url = filepath.Join(s.DataDir, "agent", "plugins", it.Name)
		default:
			return "", fmt.Errorf("plugin %s source type %q unsupported (must be market|git|local)", it.Name, it.SourceType)
		}
		out = append(out, pluginSnapshotItem{
			Name: it.Name, SourceType: it.SourceType, Rev: it.Rev, GitURL: url,
		})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("failed to serialize plugin snapshot: %w", err)
	}
	return string(b), nil
}

// handlePipelineAction 运行控制：pause（运行中→paused）/ resume（paused→queued，
// 保留 CLI 会话）/ retry（paused|failed→queued；failed 重试为全新执行并清会话）/
// cancel（非终态→cancelled）。状态不符（store 条件更新守卫）→ 409。
func (s *Server) handlePipelineAction(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetPipeline(id); err != nil {
		return pipelineErr(c, err)
	}
	switch strings.TrimSpace(body.Action) {
	case "pause":
		if err := s.St.PausePipeline(id); err != nil {
			return s.conflictErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "pipeline.pause", "pipeline", id, "")
	case "resume", "retry":
		if err := s.St.ResumePipelineToQueued(id); err != nil {
			return s.conflictErr(c, err)
		}
		auditAction := "pipeline.resume"
		if body.Action == "retry" {
			auditAction = "pipeline.retry"
		}
		s.St.Audit(u.ID, u.Name, auditAction, "pipeline", id, body.Action)
	case "cancel":
		if err := s.St.CancelPipeline(id); err != nil {
			return s.conflictErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "pipeline.cancel", "pipeline", id, "")
	default:
		return bodyErr(c, fmt.Errorf("unsupported action %q (must be pause|resume|cancel|retry)", body.Action))
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handlePipelineReview 人工审核 gate：approve → 流水线 success + feature 推进
// in_test；reject → 流水线 rejected 终态（重跑 = 新建流水线，历史保留）。
//
// 顺序选择（先 Review 后 Advance）：ReviewPipeline 的守卫（仅
// waiting_review）是严格条件更新，而 AdvanceFeature 幂等且宽松（已 in_test
// 时 no-op）——先提交人的裁决再推状态，失败窗口只剩「Review 已提交但
// feature 未推进」，可手动推进补齐；反序则可能出现 feature 已 in_test 而
// 流水线未过审的更差不一致。
func (s *Server) handlePipelineReview(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		Approve bool   `json:"approve"`
		Comment string `json:"comment"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if !body.Approve && strings.TrimSpace(body.Comment) == "" {
		return bodyErr(c, errors.New("rejection requires a comment"))
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	if err := s.St.ReviewPipeline(id, body.Approve, body.Comment, u.Name); err != nil {
		return s.conflictErr(c, err)
	}
	if body.Approve {
		if err := s.St.AdvanceFeature(p.FeatureID, "in_test", u.Name, u.ID); err != nil {
			// Coded exit: compound success — the review verdict is committed, only
			// the feature advance failed: 500 PIPELINE_STAGE_ADVANCE_FAILED per
			// spec 3.2 (was a bare 409).
			return errcode.FailWrap(c, err, errcode.PIPELINE_STAGE_ADVANCE_FAILED, err)
		}
	}
	verdict := "approve"
	if !body.Approve {
		verdict = "reject"
	}
	s.St.Audit(u.ID, u.Name, "pipeline.review", "pipeline", id, verdict+" "+body.Comment)
	return c.JSON(fiber.Map{"ok": true})
}

// handlePipelineBackfill 把流水线测试报告回填到 feature 产物（键 test_report，
// 幂等覆盖），供 B6 用例/验收侧消费。
func (s *Server) handlePipelineBackfill(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return pipelineErr(c, err)
	}
	if strings.TrimSpace(p.TestReport) == "" {
		return bodyErr(c, errors.New("pipeline has no test report yet, cannot backfill"))
	}
	if err := s.St.SetFeatureArtifact(p.FeatureID, "test_report", p.TestReport); err != nil {
		// Coded exit: spec 3.2 lands the artifact write failure here (500).
		return errcode.FailWrap(c, err, errcode.PIPELINE_STAGE_ADVANCE_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "pipeline.backfill", "pipeline", id,
		fmt.Sprintf("feature=%d test_report", p.FeatureID))
	return c.JSON(fiber.Map{"ok": true})
}

// pipelineErr 流水线读取错误映射：不存在 → 404，其余 → 500。
func pipelineErr(c *fiber.Ctx, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		// Coded exit: keep the errors.Is branch during migration (spec 4.4).
		return errcode.FailWrap(c, err, errcode.PIPELINE_NOT_FOUND)
	}
	return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
}

// conflictErr maps a conditional-update (state guard) failure to coded
// exits: not found → 404 PIPELINE_NOT_FOUND; a state mismatch arrives as a
// sentinel-wrapped store error (store.ErrPipelineStateInvalid carrying the
// live status and expected-set wording) and is decoded through the startup
// sentinel binding, so the 409 keeps the store guard's authoritative message;
// anything else falls back to INTERNAL_ERROR. The provisional caller-side
// expect literals were retired with the T7 sentinel upgrade (spec 8-P1.2).
func (s *Server) conflictErr(c *fiber.Ctx, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		// Coded exit: keep the errors.Is branch during migration (spec 4.4).
		return errcode.FailWrap(c, err, errcode.PIPELINE_NOT_FOUND)
	}
	if errors.Is(err, store.ErrPipelineStateInvalid) {
		// Sentinel decode: code/status from the registry binding, message
		// from the store guard's English wording.
		return errcode.Respond(c, err)
	}
	return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
}

// ---------- 执行器 ----------

// handleExecutors 执行器清单 + 可用性探测。注意 Available() 会实际探测 CLI
// （LookPath + --version，最坏 ~10s/执行器），属管理端低频接口。
func (s *Server) handleExecutors(c *fiber.Ctx) error {
	out := make([]fiber.Map, 0)
	for _, ex := range agent.Executors() {
		ok, reason := ex.Available()
		out = append(out, fiber.Map{"name": ex.Name(), "available": ok, "reason": reason})
	}
	return c.JSON(out)
}

// ---------- 插件 registry ----------

func (s *Server) handlePluginRegistries(c *fiber.Ctx) error {
	list, err := s.St.ListRegistries()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleCreatePluginRegistry 登记插件源（marketplace/git 白名单条目）。
func (s *Server) handleCreatePluginRegistry(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body struct {
		Name   string `json:"name"`
		GitURL string `json:"git_url"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	body.Name, body.GitURL = strings.TrimSpace(body.Name), strings.TrimSpace(body.GitURL)
	if body.Name == "" || body.GitURL == "" {
		return bodyErr(c, errors.New("name and git_url are required"))
	}
	r := &model.PluginRegistry{Name: body.Name, GitURL: body.GitURL, AddedBy: u.Name}
	if err := s.St.CreateRegistry(r); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "registry.add", "plugin_registry", r.ID, r.Name+" "+r.GitURL)
	return c.Status(fiber.StatusCreated).JSON(r)
}

func (s *Server) handleDeletePluginRegistry(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.findRegistry(id); err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_REGISTRY_NOT_FOUND)
	}
	if err := s.St.DeleteRegistry(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "registry.delete", "plugin_registry", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// cloneRegistryTemp 把 registry 源克隆到一次性临时目录并返回路径（调用方
// 负责 os.RemoveAll）。目录名由 os.MkdirTemp 生成——此前 refresh 用固定名
// <DataDir>/tmp/registry-<id>，install 侧解析 rev 复用同段逻辑后并发触发会
// 互踩，改唯一临时目录（此前 review 的 deferred minor 一并修复）。
func (s *Server) cloneRegistryTemp(reg *model.PluginRegistry) (string, error) {
	base := filepath.Join(s.DataDir, "tmp")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", fmt.Errorf("failed to create temp directory: %w", err)
	}
	tmp, err := os.MkdirTemp(base, fmt.Sprintf("registry-%d-", reg.ID))
	if err != nil {
		return "", fmt.Errorf("failed to create temp directory: %w", err)
	}
	// CloneOrPull 以「目录存在」判定为已有克隆走 Pull 分支，MkdirTemp 预建的
	// 空目录会被误判；这里只用 MkdirTemp 保证名字唯一，随即删除交由全新克隆。
	_ = os.Remove(tmp)
	if err := gitutil.CloneOrPull(tmp, reg.GitURL, ""); err != nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("failed to clone registry source: %w", err)
	}
	return tmp, nil
}

// resolveRegistryHead 克隆 registry 源并返回其当前 HEAD 的 commit hash，
// 供安装时把 rev="HEAD"/空 解析为可复现的 pin。失败与 refresh 克隆同口径
// （502 语义，由调用方映射）。
func (s *Server) resolveRegistryHead(reg *model.PluginRegistry) (string, error) {
	tmp, err := s.cloneRegistryTemp(reg)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	hash, err := gitutil.HeadHash(tmp)
	if err != nil {
		return "", fmt.Errorf("failed to resolve registry HEAD: %w", err)
	}
	return hash, nil
}

// resolvePluginRev 归一 market/git 插件的 rev pin：空或 "HEAD" 解析为该
// 插件所属 registry 当前 HEAD 的真实 hash（"HEAD" 直接落库会随上游推送
// 漂移，pin 不可复现），其余 rev（hash/tag）原样返回。
func (s *Server) resolvePluginRev(reg *model.PluginRegistry, rev string) (string, error) {
	rev = strings.TrimSpace(rev)
	if rev != "" && rev != "HEAD" {
		return rev, nil
	}
	return s.resolveRegistryHead(reg)
}

// handleRefreshPluginRegistry 拉取 registry 源读 .claude-plugin/
// marketplace.json，返回市场目录（浏览用，不落库）。克隆到一次性临时目录，
// 用后即删；克隆/读取失败 → 502 带原因。
func (s *Server) handleRefreshPluginRegistry(c *fiber.Ctx) error {
	// refresh 为只读浏览(不落库、不审计),仅做权限校验。
	if _, err := s.require(c, "entity:write"); err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	reg, err := s.findRegistry(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_REGISTRY_NOT_FOUND)
	}
	tmp, err := s.cloneRegistryTemp(reg)
	if err != nil {
		// Coded exit: registry clone is an upstream git dependency, 502 kept.
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	defer os.RemoveAll(tmp)
	data, err := os.ReadFile(filepath.Join(tmp, ".claude-plugin", "marketplace.json"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_MARKETPLACE_INVALID, err)
	}
	var manifest struct {
		Plugins []struct {
			Name        string `json:"name"`
			Version     string `json:"version"`
			Description string `json:"description"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return errcode.FailWrap(c, err, errcode.PLUGIN_MARKETPLACE_INVALID, err)
	}
	plugins := make([]fiber.Map, 0, len(manifest.Plugins))
	for _, p := range manifest.Plugins {
		plugins = append(plugins, fiber.Map{
			"name": p.Name, "version": p.Version, "description": p.Description,
		})
	}
	return c.JSON(fiber.Map{"plugins": plugins})
}

// findRegistry 按 id 定位 registry 条目（无专用 Get，列表内匹配）。
func (s *Server) findRegistry(id int64) (*model.PluginRegistry, error) {
	list, err := s.St.ListRegistries()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, store.ErrNotFound
}

// ---------- 插件清单 ----------

func (s *Server) handlePlugins(c *fiber.Ctx) error {
	list, err := s.St.ListPlugins()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleInstallPlugin 登记插件清单项（幂等：同名覆盖更新）。market/git 项
// 须指定已登记的 registry_id + rev pin：rev 为空或 "HEAD" 时克隆该 registry
// 解析当前 HEAD 的真实 hash 落库（"HEAD" 直接存库会随上游推送漂移，pin 不可
// 复现；非 tag 名的 rev 也会拖到运行期 checkout 才失败），其余 rev（hash/tag）
// 原样存；响应体回显解析后的 rev。local 项目录约定位于
// <DataDir>/agent/plugins/<name>（物化时校验），registry_id 强制归零、rev
// 语义保持调用方传入值（不经 registry 解析）。
func (s *Server) handleInstallPlugin(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var body model.PluginItem // GitURL 为 json:"-" 运行时字段，不随请求注入
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		return bodyErr(c, errors.New("name is required"))
	}
	switch body.SourceType {
	case "market", "git":
		if body.RegistryID <= 0 {
			return bodyErr(c, errors.New("market/git plugins must specify registry_id"))
		}
		reg, err := s.findRegistry(body.RegistryID)
		if err != nil {
			return bodyErr(c, fmt.Errorf("registry %d not found", body.RegistryID))
		}
		rev, err := s.resolvePluginRev(reg, body.Rev)
		if err != nil {
			// Coded exit: rev resolution clones the registry, upstream git dep, 502 kept.
			return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
		}
		body.Rev = rev
	case "local":
		body.RegistryID = 0
	default:
		return bodyErr(c, fmt.Errorf("source_type %q unsupported (must be market|git|local)", body.SourceType))
	}
	body.Enabled = true // 安装即启用；停用走 PATCH
	body.InstalledBy = u.Name
	// 就近判断新建/更新（同名即更新，与 UpsertPlugin 的 name 定位同口径）：
	// 新建 201、覆盖更新 200。安装语义按 name 定位，忽略请求携带的 id。
	body.ID = 0
	_, lookupErr := s.St.GetPluginByName(body.Name)
	if lookupErr != nil && !errors.Is(lookupErr, store.ErrNotFound) {
		return errcode.FailWrap(c, lookupErr, errcode.INTERNAL_ERROR, lookupErr)
	}
	if err := s.St.UpsertPlugin(&body); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plugin.install", "plugin", body.ID,
		fmt.Sprintf("%s(%s) rev=%s", body.Name, body.SourceType, body.Rev))
	status := fiber.StatusCreated
	if lookupErr == nil {
		status = fiber.StatusOK // 覆盖更新已有插件
	}
	return c.Status(status).JSON(body)
}

// handleTogglePlugin 启用/禁用插件（影响下一次流水线的插件快照）。
func (s *Server) handleTogglePlugin(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// 前置存在性检查：store.Toggle 对不存在 id 静默成功（0 行受影响），
	// 这里显式 404，与 registry delete 语义一致。
	if _, err := s.St.GetPlugin(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Coded exit: keep the errors.Is branch during migration (spec 4.4).
			return errcode.FailWrap(c, err, errcode.PLUGIN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.TogglePlugin(id, body.Enabled); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plugin.toggle", "plugin", id,
		fmt.Sprintf("enabled=%v", body.Enabled))
	return c.JSON(fiber.Map{"ok": true})
}

// handleDeletePlugin 卸载插件（清单移除；已下发流水线的快照不受影响）。
func (s *Server) handleDeletePlugin(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	// 前置存在性检查（同 toggle：store.Delete 对不存在 id 静默成功）。
	if _, err := s.St.GetPlugin(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Coded exit: keep the errors.Is branch during migration (spec 4.4).
			return errcode.FailWrap(c, err, errcode.PLUGIN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.DeletePlugin(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plugin.uninstall", "plugin", id, "")
	return c.JSON(fiber.Map{"ok": true})
}
