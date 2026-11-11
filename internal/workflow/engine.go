// Package workflow 实现 PRD B 层：八步主流程 + 四道人工 gate。
// 节点执行顺序：run → 节点完成 → 等 gate → 确认（推进 feature 状态机）→ 下一节点。
// LLM 不可用时每步走规则降级（D6：模型是质量放大器，不是功能开关）。
package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	lgraph "github.com/smallnest/langgraphgo/graph"

	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

type Engine struct {
	St  *store.Store
	LLM llm.Provider
	// OnGateWait 节点进入 gate 等待时的通知回调（可选，由 server 注入 webhook/审计）。
	OnGateWait func(featureID int64, nodeID, title string)
}

func New(st *store.Store, p llm.Provider) *Engine {
	return &Engine{St: st, LLM: p}
}

// Resume 从 run 当前位置继续执行，直到等待 gate 或全部完成。
// 编排底座为 langgraphgo（LangGraph 的 Go 移植）：workflow 图即 LangGraph 图，
// 节点状态以 workflow_nodes 表为准（幂等跳过已完成节点），gate 用 Interrupt 挂起等人。
func (e *Engine) Resume(ctx context.Context, runID int64) error {
	// 分片驳回（规格 §9.4 c）：ResetRejectedToTarget 会清除驳回标记，先取出
	// 带分片后缀的目标编码（如 B4:SR123），经 RunState 传给 B4——重跑只重生
	// 被驳回的分片，其余分片版本不动。
	focusSR := int64(0)
	if _, target, ok := e.St.PendingRejectTarget(runID); ok {
		if node, sr := model.ParseRejectTarget(target); node == "B4" && sr > 0 {
			focusSR = sr
		}
	}
	// 驳回回跳：存在带目标步的 rejected 节点时，先把目标步范围重置为 pending。
	if _, err := e.St.ResetRejectedToTarget(runID); err != nil {
		return err
	}
	// B-12：主动暂停的 run 恢复时，把状态还原到暂停前的等效位置（当前节点
	// 在 gate 等待 → waiting_gate，否则 running），再继续图执行——否则 run
	// 停留在 paused，看板会误判仍在暂停。
	if run, err := e.St.GetRun(runID); err == nil && run.Status == "paused" {
		restore := "running"
		if node, nerr := e.St.GetNode(runID, run.CurrentNode); nerr == nil && node.Status == "waiting_gate" {
			restore = "waiting_gate"
		}
		_ = e.St.SetRunStatus(runID, restore, run.CurrentNode)
	}
	return e.invoke(ctx, runID, focusSR)
}

// templateFor 取 kind 的执行模板（A6-4）：优先 run 创建时冻结的版本 pin
//（回溯"当时用了哪个版本"；pin 已被删时回退当前默认），无 pin 走 DefaultTemplate。
func (e *Engine) templateFor(runID int64, kind string) (name, content string, version int, err error) {
	if pin, ok := e.St.RunTemplatePins(runID)[kind]; ok {
		if t, terr := e.St.TemplateByNameVersion(pin.Name, pin.Version); terr == nil {
			return t.Name, t.Content, t.Version, nil
		}
	}
	return e.St.DefaultTemplate(kind)
}

// invoke 构建 LangGraph 图并执行；节点进入 gate 等待时返回 nil（人工介入点）。
// focusSR 是分片驳回透传的 B4 重跑焦点系统需求（0 = 全量重跑，规格 §9.4 c）。
func (e *Engine) invoke(ctx context.Context, runID int64, focusSR int64) error {
	run, err := e.St.GetRun(runID)
	if err != nil {
		return err
	}
	g := e.buildGraph()
	runnable, err := g.Compile()
	if err != nil {
		return err
	}
	_, err = runnable.Invoke(ctx, RunState{RunID: runID, FeatureID: run.FeatureID, B4FocusSR: focusSR})
	if err != nil {
		var interrupt *lgraph.GraphInterrupt
		if errors.As(err, &interrupt) {
			return nil // 节点在 gate 处 Interrupt 挂起，等待人工决策
		}
		return err
	}
	return nil
}

// RunState 是 LangGraph 图状态：run 上下文 + 驳回回跳路由。
type RunState struct {
	RunID     int64  `json:"run_id"`
	FeatureID int64  `json:"feature_id"`
	RouteTo   string `json:"route_to,omitempty"` // 驳回目标步（如 B6）
	Halt      bool   `json:"halt,omitempty"`     // 驳回到头：终止流程
	// B4FocusSR 分片驳回的 B4 重跑焦点（B4:SRn 编码的系统需求，规格 §9.4 c）；
	// 0 = 无焦点（全量重跑 B4）。
	B4FocusSR int64 `json:"b4_focus_sr,omitempty"`
}

// buildGraph 构建 B1→gate→B2→…→B8→END 的 LangGraph 状态图。
// 每道 gate 是 human-in-the-loop 挂起点（节点内 Interrupt），
// 驳回带目标步时经条件边回跳（如 B7 驳回至 B6）。
func (e *Engine) buildGraph() *lgraph.StateGraph[RunState] {
	g := lgraph.NewStateGraph[RunState]()
	steps := []string{"B1", "B2", "B3", "B4", "B5", "B6", "B7", "B8"}
	for i, nodeID := range steps {
		g.AddNode(nodeID, "workflow node "+nodeID, e.nodeFn(nodeID))
		if i == len(steps)-1 {
			g.AddEdge(nodeID, lgraph.END)
			continue
		}
		next := steps[i+1]
		g.AddConditionalEdge(nodeID, func(_ context.Context, state RunState) string {
			if state.Halt {
				return lgraph.END
			}
			if state.RouteTo != "" {
				to := state.RouteTo
				state.RouteTo = ""
				return to
			}
			return next
		})
	}
	g.SetEntryPoint("B1")
	return g
}

// nodeFn 返回 LangGraph 节点函数：执行业务逻辑 → 落库快照 → 置 waiting_gate →
// graph.Interrupt 挂起等待人工（human-in-the-loop）。已完成节点幂等跳过。
func (e *Engine) nodeFn(nodeID string) func(context.Context, RunState) (RunState, error) {
	return func(ctx context.Context, state RunState) (RunState, error) {
		runID := state.RunID
		node, err := e.St.GetNode(runID, nodeID)
		if err != nil {
			return state, err
		}
		switch node.Status {
		case "done":
			return state, nil // 已完成：幂等跳过（驳回回跳时目标步已被重置为 pending，会重跑）
		case "waiting_gate":
			// 已产出快照，直接挂起等人工。
		default:
			// pending / running / failed / rejected：执行业务逻辑。
			if _, err := e.St.SetNodeStatus(runID, nodeID, "running", "", ""); err != nil {
				return state, err
			}
			if err := e.St.SetRunStatus(runID, "running", nodeID); err != nil {
				return state, err
			}
			if err := e.execNode(ctx, nodeID, state.FeatureID, runID, node.InputJSON, state.B4FocusSR); err != nil {
				// 节点失败：run 进入 paused，可重试（B1/B5 验收标准要求）。
				_, _ = e.St.SetNodeStatus(runID, nodeID, "failed", "", err.Error())
				_ = e.St.SetRunStatus(runID, "paused", nodeID)
				return state, err
			}
			if _, err := e.St.SetNodeStatus(runID, nodeID, "waiting_gate", "", ""); err != nil {
				return state, err
			}
			if e.OnGateWait != nil {
				if run, err := e.St.GetRun(runID); err == nil {
					e.OnGateWait(run.FeatureID, nodeID, node.Title)
				}
			}
			if err := e.St.SetRunStatus(runID, "waiting_gate", nodeID); err != nil {
				return state, err
			}
		}
		// gate 挂起点：Interrupt 暂停图，人工经 DecideGate 落库决策后重入即继续。
		if _, ierr := lgraph.Interrupt(ctx, map[string]any{
			"node": nodeID, "title": node.Title, "gate_role": node.GateRole,
		}); ierr != nil {
			return state, ierr
		}
		return state, nil
	}
}

// execNode 执行单个节点的业务逻辑并把产出写入快照（节点定义见 model.WorkflowSteps）。
// focusSR 仅 B4 消费（分片驳回的重跑焦点）。
func (e *Engine) execNode(ctx context.Context, nodeID string, featureID, runID int64, inputJSON string, focusSR int64) error {
	var input map[string]any
	_ = json.Unmarshal([]byte(inputJSON), &input)

	var out map[string]any
	var err error
	switch nodeID {
	case "B1":
		out, err = e.b1ParsePRD(ctx, featureID, input)
	case "B2":
		out, err = e.b2RecommendRepos(ctx, featureID)
	case "B3":
		out, err = e.b3Explore(ctx, featureID)
	case "B4":
		out, err = e.b4Spec(ctx, featureID, runID, focusSR)
	case "B5":
		out, err = e.b5Plan(ctx, featureID, runID)
	case "B6":
		out, err = e.b6TestCases(ctx, featureID, runID)
	case "B7":
		out, err = e.b7Acceptance(ctx, featureID)
	case "B8":
		out, err = e.b8Release(ctx, featureID, runID)
	default:
		return fmt.Errorf("unknown node %s", nodeID)
	}
	if err != nil {
		return err
	}
	b, _ := json.Marshal(out)
	return e.St.SetNodeInput(runID, nodeID, string(b))
}

// ConfirmGate 确认 gate：推进 feature 状态机，继续执行下一节点。
func (e *Engine) ConfirmGate(ctx context.Context, runID int64, nodeID, comment, userName string, userID int64) error {
	if err := e.St.DecideGate(runID, nodeID, true, comment, userName, userID, ""); err != nil {
		return err
	}
	run, err := e.St.GetRun(runID)
	if err != nil {
		return err
	}
	// B4 架构审核通过：逐分片冻结 spec 当前版本（PRD 验收「通过后 spec 冻结
	// 版本」；规格 §9.4 b——分片时代冻结每个系统需求分片的最新版，legacy
	// feature 退化为冻结唯一 NULL 组最新版，行为不变）。
	if nodeID == "B4" {
		if err := e.St.FreezeAllSpecShards(run.FeatureID); err != nil {
			return err
		}
	}
	if to, ok := model.NodeAdvancesState[nodeID]; ok {
		if err := e.St.AdvanceFeature(run.FeatureID, to, userName, userID); err != nil {
			return err
		}
	}
	if nodeID == "B8" {
		return e.St.SetRunStatus(runID, "done", "")
	}
	return e.Resume(ctx, runID)
}

// RejectGate 驳回 gate：填意见，可指定驳回目标步（空=重跑本节点）。
func (e *Engine) RejectGate(runID int64, nodeID, comment, rejectTarget, userName string, userID int64) error {
	return e.St.DecideGate(runID, nodeID, false, comment, userName, userID, rejectTarget)
}

// ---------- B1 解析 PRD：需求条目化 + 歧义标注 ----------

func (e *Engine) b1ParsePRD(ctx context.Context, featureID int64, input map[string]any) (map[string]any, error) {
	prd := str(input["prd_text"])
	feat, err := e.St.GetFeature(featureID)
	if err != nil {
		return nil, err
	}
	if prd == "" {
		prd = feat.Title + "\n" + feat.Description
	}
	items := []model.Requirement{}
	if e.LLM.Available() {
		if parsed, err := e.llmParsePRD(ctx, prd); err == nil && len(parsed) > 0 {
			items = parsed
		}
	}
	if len(items) == 0 {
		items = ruleParsePRD(prd)
	}
	if err := e.St.ReplaceRequirements(featureID, items); err != nil {
		return nil, err
	}
	reqs, _ := e.St.ListRequirements(featureID)
	ids := []int64{}
	for _, r := range reqs {
		ids = append(ids, r.ID)
		e.St.IndexEntity(store.ChunkSource{
			EntityType: "requirement", EntityID: r.ID,
			Title: fmt.Sprintf("需求条目 #%d: %s", r.ID, r.Title),
			Text:  fmt.Sprintf("%s\n%s\n歧义: %s", r.Title, r.Description, r.Ambiguity),
		})
	}
	return map[string]any{"requirement_ids": ids, "count": len(ids)}, nil
}

func (e *Engine) llmParsePRD(ctx context.Context, prd string) ([]model.Requirement, error) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"items": map[string]any{"type": "array", "items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":       map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
					"ambiguity":   map[string]any{"type": "string"},
				},
			}},
		},
	}
	raw, err := e.LLM.Structured(ctx,
		"你是需求分析师。把 PRD 拆成需求条目。有歧义处写入 ambiguity，无歧义留空字符串。",
		"PRD 内容：\n"+prd, schema)
	if err != nil {
		return nil, err
	}
	var out struct {
		Items []model.Requirement `json:"items"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// ruleParsePRD 规则降级：按 markdown 标题与编号行拆条目；命中歧义词标注。
func ruleParsePRD(prd string) []model.Requirement {
	items := []model.Requirement{}
	var cur *model.Requirement
	flush := func() {
		if cur != nil && strings.TrimSpace(cur.Title) != "" {
			items = append(items, *cur)
		}
	}
	for _, line := range strings.Split(prd, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "#") {
			flush()
			cur = &model.Requirement{Title: strings.TrimSpace(strings.TrimLeft(t, "#")), Description: ""}
			continue
		}
		mark := ambiguityOf(t)
		if cur == nil {
			cur = &model.Requirement{Title: t}
			if mark != "" {
				cur.Ambiguity = mark
			}
			flush()
			cur = nil
			continue
		}
		cur.Description += t + "\n"
		if mark != "" {
			if cur.Ambiguity != "" {
				cur.Ambiguity += "; "
			}
			cur.Ambiguity += mark
		}
	}
	flush()
	if len(items) == 0 && strings.TrimSpace(prd) != "" {
		items = append(items, model.Requirement{Title: "整体需求", Description: prd})
	}
	return items
}

func ambiguityOf(line string) string {
	marks := []string{}
	for _, kw := range []string{"TBD", "待定", "待确认", "？", "?", "或者", "可能", "暂不确定"} {
		if strings.Contains(line, kw) {
			marks = append(marks, "含歧义词「"+kw+"」")
		}
	}
	return strings.Join(marks, "; ")
}

// ---------- B2 挂靠微服务：候选推荐 ----------

func (e *Engine) b2RecommendRepos(ctx context.Context, featureID int64) (map[string]any, error) {
	reqs, err := e.St.ListRequirements(featureID)
	if err != nil {
		return nil, err
	}
	repos, err := e.St.ListRepos(0)
	if err != nil {
		return nil, err
	}
	for _, r := range reqs {
		text := r.Title + " " + r.Description
		picked := []model.RequirementRepo{}
		if e.LLM.Available() && len(repos) > 0 {
			if sel, err := e.llmPickRepos(ctx, text, repos); err == nil && len(sel) > 0 {
				picked = sel
			}
		}
		if len(picked) == 0 {
			picked = rulePickRepos(text, repos)
		}
		if err := e.St.SetRequirementRepos(r.ID, picked); err != nil {
			return nil, err
		}
	}
	return map[string]any{"requirement_count": len(reqs)}, nil
}

func (e *Engine) llmPickRepos(ctx context.Context, reqText string, repos []model.Repo) ([]model.RequirementRepo, error) {
	names := []string{}
	for _, r := range repos {
		names = append(names, fmt.Sprintf("%d:%s(%s)", r.ID, r.Name, r.Description))
	}
	s, err := e.LLM.Complete(ctx, "你是架构师。为需求挑选最相关的微服务，每行输出 repo_id:理由。只输出相关项。",
		fmt.Sprintf("需求：%s\n候选服务：\n%s", reqText, strings.Join(names, "\n")))
	if err != nil {
		return nil, err
	}
	out := []model.RequirementRepo{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) < 2 {
			continue
		}
		var id int64
		if _, err := fmt.Sscanf(parts[0], "%d", &id); err != nil {
			continue
		}
		reason := parts[1]
		if len(parts) == 3 {
			reason = parts[1] + ":" + parts[2]
		}
		name := ""
		for _, r := range repos {
			if r.ID == id {
				name = r.Name
			}
		}
		out = append(out, model.RequirementRepo{RepoID: id, RepoName: name, Reason: reason})
	}
	return out, nil
}

// rulePickRepos 规则降级：需求关键词与 repo 名称/描述的重合度评分。
func rulePickRepos(text string, repos []model.Repo) []model.RequirementRepo {
	kws := keywords(text)
	type scored struct {
		repo model.Repo
		hits int
	}
	scores := []scored{}
	for _, r := range repos {
		hits := 0
		hay := strings.ToLower(r.Name + " " + r.Description)
		for _, k := range kws {
			if strings.Contains(hay, k) {
				hits += 2
			}
		}
		scores = append(scores, scored{r, hits})
	}
	out := []model.RequirementRepo{}
	for _, sc := range scores {
		if sc.hits > 0 {
			out = append(out, model.RequirementRepo{
				RepoID:   sc.repo.ID,
				RepoName: sc.repo.Name,
				Reason:   fmt.Sprintf("关键词重合度 %d", sc.hits),
			})
		}
	}
	if len(out) == 0 && len(repos) > 0 {
		out = append(out, model.RequirementRepo{
			RepoID:   repos[0].ID,
			RepoName: repos[0].Name,
			Reason:   "无重合信号，默认推荐首个服务（待人工调整）",
		})
	}
	return out
}

func keywords(text string) []string {
	stop := map[string]bool{"的": true, "了": true, "和": true, "与": true, "在": true, "是": true, "要": true, "the": true, "a": true, "to": true, "of": true}
	out := []string{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return r == ' ' || r == ',' || r == '，' || r == '。' || r == '\n' || r == '、' || r == '/'
	}) {
		w = strings.TrimSpace(w)
		if w != "" && !stop[w] && len(w) >= 2 {
			out = append(out, w)
		}
	}
	return out
}

// ---------- B3 探索：代码 + API + DB/缓存 + 环境 → 上下文报告 ----------

func (e *Engine) b3Explore(ctx context.Context, featureID int64) (map[string]any, error) {
	repoIDs, err := e.St.FeatureRepoIDs(featureID)
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	sb.WriteString("# 探索报告\n\n")
	for _, rid := range repoIDs {
		repo, err := e.St.GetRepo(rid)
		if err != nil {
			continue
		}
		fmt.Fprintf(&sb, "## 仓库 %s (%s)\n\n", repo.Name, repo.URL)
		files, _ := e.St.ListRepoFiles(rid)
		sb.WriteString("### 文件结构（前 50）\n\n")
		for i, f := range files {
			if i >= 50 {
				sb.WriteString(fmt.Sprintf("- … 共 %d 个文件\n", len(files)))
				break
			}
			sb.WriteString(fmt.Sprintf("- `%s` (%d bytes)\n", f.Path, f.Size))
		}
		// A3 数据面在 Knot：经 repo_groups 关联表按分组 ID 取该 repo 的接口（ADR 0003，改名不断链）。
		apis, _ := knotapi.ListAPIsByGroupIDs(e.St.DB(), e.St.ListRepoGroups(rid))
		if len(apis) > 0 {
			sb.WriteString("\n### 相关接口\n\n")
			for _, a := range apis {
				fmt.Fprintf(&sb, "- [%s] %s %s `%s` (api#%d)\n", a.Type, a.Method, a.Endpoint, a.Name, a.ID)
			}
		}
	}
	dbs, _ := e.St.ListDatabases()
	repoSet := map[int64]bool{}
	for _, rid := range repoIDs {
		repoSet[rid] = true
	}
	if len(dbs) > 0 {
		sb.WriteString("\n## 数据库快照\n\n")
		for _, d := range dbs {
			if d.LatestSnapshot == 0 || !repoSet[d.RepoID] {
				continue
			}
			fmt.Fprintf(&sb, "- %s [%s] 快照 v%d\n", d.Name, d.DBType, d.LatestSnapshot)
		}
	}
	// 优先取挂了本 feature 的 key；没有则退化为挂靠 repo 的 key。
	keys, _ := e.St.ListRedisKeysByFeature(featureID)
	if len(keys) == 0 {
		keys, _ = e.St.ListRedisKeysByRepos(repoIDs)
	}
	if len(keys) > 0 {
		sb.WriteString("\n## 缓存 key 引用\n\n")
		for _, k := range keys {
			fmt.Fprintf(&sb, "- `%s` TTL=%s 场景:%s\n", k.KeyPattern, k.TTL, k.Scenario)
		}
	}
	fmt.Fprintf(&sb, "\n## 可用运行时（A11 探测）\n\n- %s\n", e.St.ProbeSummary())
	report := sb.String()
	if e.LLM.Available() {
		if summarized, err := e.LLM.Complete(ctx,
			"你是架构师。把以下探索材料整理成结构化的探索报告：涉及模块、接口、表结构、缓存 key 引用。每条结论附来源引用。",
			report); err == nil && summarized != "" {
			report = summarized
		}
	}
	if err := e.St.SaveExplorationReport(featureID, report); err != nil {
		return nil, err
	}
	e.St.IndexEntity(store.ChunkSource{EntityType: "exploration", EntityID: featureID,
		Title: "探索报告", Text: report})
	return map[string]any{"report_chars": len(report)}, nil
}

// ---------- B4 生成 spec（SDD：User Stories + FR 编号 + SC，对齐 Spec Kit spec-template） ----------

// b4Spec 生成 spec（物料关联规格 §9.4 c/d）：feature 有系统需求 → 按系统需求
// 逐分片生成（每分片一份 spec 文档，version 分片内递增）；focusSR>0 时只重生
// 该分片（B4:SRn 驳回指定分片重跑，其余分片版本不动）。feature 无系统需求时
// 先触发默认拆分（惰性迁移 §9.4 h，幂等复用 GenerateDefaultSystemRequirements；
// 已过 B8 的 feature 永不迁移），拆分后仍无系统需求（空挂靠，§9.8）回退
// legacy feature 级全量文档路径（行为与分片前一致）。B4 gate 保持 feature 级
// 一次审（架构角色审全部分片）。
func (e *Engine) b4Spec(ctx context.Context, featureID, runID, focusSR int64) (map[string]any, error) {
	feat, err := e.St.GetFeature(featureID)
	if err != nil {
		return nil, err
	}
	srs, err := e.St.ListSystemRequirements(featureID)
	if err != nil {
		return nil, err
	}
	if len(srs) == 0 {
		srs = e.lazySplitSystemRequirements(feat)
	}
	report, _ := e.St.LatestExplorationReport(featureID)
	reqs, _ := e.St.ListRequirements(featureID)
	reqByID := map[int64]model.Requirement{}
	for _, r := range reqs {
		reqByID[r.ID] = r
	}
	tplName, tplContent, tplVer, _ := e.templateFor(runID, "spec")

	// 分片路径：每条系统需求一个 spec 文档。
	if len(srs) > 0 {
		targets := srs
		if focusSR > 0 {
			targets = nil
			for _, sr := range srs {
				if sr.ID == focusSR {
					targets = append(targets, sr)
				}
			}
			if len(targets) == 0 {
				return nil, fmt.Errorf("reject-target shard system_requirement %d does not belong to feature %d", focusSR, featureID)
			}
		}
		shards := make([]map[string]any, 0, len(targets))
		for _, sr := range targets {
			trace := reqByID[sr.RequirementID]
			srReq := model.Requirement{Title: sr.Title, Description: sr.Description, Ambiguity: trace.Ambiguity}
			spec := e.renderSpec(ctx, feat.Title, truncate(sr.Description, 200), map[string]string{
				"system_requirement_title": sr.Title,
				"repo_name":                sr.RepoName,
			}, []model.Requirement{srReq}, report, tplContent)
			ver, err := e.St.SaveSpec(featureID, sr.ID, spec, false)
			if err != nil {
				return nil, err
			}
			e.St.IndexEntity(store.ChunkSource{EntityType: "spec", EntityID: sr.ID,
				Title: fmt.Sprintf("Spec v%d: %s @ %s", ver, sr.Title, sr.RepoName), Text: spec})
			shards = append(shards, map[string]any{
				"system_requirement_id": sr.ID, "repo_id": sr.RepoID, "spec_version": ver,
			})
		}
		// 分片清单即 B4 节点产出快照（规格 §9.4 d）。
		return map[string]any{"sharded": true, "specs": shards,
			"template": tplName, "template_version": tplVer}, nil
	}

	// legacy 路径：feature 级全量文档（system_requirement_id=NULL，存量只读）。
	spec := e.renderSpec(ctx, feat.Title, truncate(feat.Description, 200), nil, reqs, report, tplContent)
	ver, err := e.St.SaveSpec(featureID, 0, spec, false)
	if err != nil {
		return nil, err
	}
	e.St.IndexEntity(store.ChunkSource{EntityType: "spec", EntityID: featureID,
		Title: fmt.Sprintf("Spec v%d: %s", ver, feat.Title), Text: spec})
	return map[string]any{"sharded": false, "spec_version": ver,
		"specs": []map[string]any{{"system_requirement_id": 0, "repo_id": 0, "spec_version": ver}},
		"template": tplName, "template_version": tplVer}, nil
}

// lazySplitSystemRequirements 惰性迁移（规格 §9.4 h）：feature 首次进入分片
// 时代的 B4 且尚无系统需求时，触发默认拆分（幂等复用 P0 的
// GenerateDefaultSystemRequirements）。已过 B8（released/archived）的 feature
// 永不迁移——历史只读；拆分失败（如空挂靠）也返回空，调用方回退 legacy 路径。
func (e *Engine) lazySplitSystemRequirements(feat *model.Feature) []model.SystemRequirement {
	if feat.State == "released" || feat.State == "archived" {
		return nil
	}
	if _, err := e.St.GenerateDefaultSystemRequirements(feat.ID, "b4-lazy-migration"); err != nil {
		return nil
	}
	srs, _ := e.St.ListSystemRequirements(feat.ID)
	return srs
}

// renderSpec 渲染一份 spec 文档（分片与 legacy 共用）：模板变量由需求单元集合
//（分片=单条系统需求，legacy=全量条目）+ 探索报告构成，LLM 可用时走
// polish + evaluator-optimizer 循环（PRD：只用于 B4 spec 生成）。input 为
// 该文档的需求输入摘要（分片=系统需求描述，legacy=feature 描述）。
func (e *Engine) renderSpec(ctx context.Context, featureTitle, input string, extra map[string]string,
	reqs []model.Requirement, report, tplContent string) string {
	vars := map[string]string{
		"feature_title":       featureTitle,
		"date":                time.Now().Format("2006-01-02"),
		"status":              "Draft（待架构组审核）",
		"input":               input,
		"user_stories":        buildUserStories(reqs),
		"edge_cases":          buildEdgeCases(reqs),
		"fr_list":             buildFRList(reqs),
		"entities":            buildEntities(report),
		"sc_list":             buildSCList(reqs),
		"assumptions":         buildAssumptions(reqs),
		"exploration_summary": report,
		"api_changes":         "（来自探索报告的接口变更，见上下文）",
		"schema_changes":      "（来自 A4 schema diff，见上下文）",
	}
	for k, v := range extra {
		vars[k] = v
	}
	spec := render(tplContent, vars)
	if e.LLM.Available() {
		if polished, err := e.LLM.Complete(ctx,
			"你是资深工程师。基于模板草稿与探索报告写出可评审的微服务 spec。严格遵守模板的 SDD 章节结构（User Scenarios / Functional Requirements FR-编号 / Success Criteria SC-编号 / Assumptions），不得删减章节。",
			spec); err == nil && polished != "" {
			spec = polished
		}
		// evaluator-optimizer 循环：生成 → 自评 → 按意见修订，最多 2 轮；
		// 评审通过（PASS）或 LLM 不可用时退出。
		for i := 0; i < 2; i++ {
			critique, err := e.LLM.Complete(ctx,
				"你是严格的架构评审。检查 spec 的完整性、与需求条目的一致性、可执行性。只输出问题列表；没有问题输出 PASS。",
				spec)
			if err != nil || critique == "" {
				break
			}
			if strings.Contains(strings.ToUpper(critique), "PASS") && len(critique) < 200 {
				break
			}
			revised, err := e.LLM.Complete(ctx,
				"按评审意见修订 spec，保持章节结构，输出完整修订版。",
				spec+"\n\n评审意见：\n"+critique)
			if err != nil || revised == "" {
				break
			}
			spec = revised
		}
	}
	return spec
}

// buildUserStories：每条需求条目 → 一个独立可测的用户故事（P1..Pn）。
func buildUserStories(reqs []model.Requirement) string {
	if len(reqs) == 0 {
		return "（B1 未产出需求条目，spec 待补）"
	}
	var sb strings.Builder
	for i, r := range reqs {
		p := fmt.Sprintf("P%d", i+1)
		fmt.Fprintf(&sb, "### User Story %d - %s (Priority: %s)\n\n", i+1, r.Title, p)
		fmt.Fprintf(&sb, "%s\n\n", firstLine(r.Description, r.Title))
		fmt.Fprintf(&sb, "**Why this priority**: %s\n\n", whyPriority(i, r))
		fmt.Fprintf(&sb, "**Independent Test**: 可通过验收矩阵中 US%d 对应的用例独立验证（%s）。\n\n", i+1, r.Title)
		sb.WriteString("**Acceptance Scenarios**:\n\n")
		fmt.Fprintf(&sb, "1. **Given** 前置条件已满足, **When** 执行「%s」主流程, **Then** 返回成功且结果符合预期\n", r.Title)
		fmt.Fprintf(&sb, "2. **Given** 构造边界输入（空值/最大长度/并发）, **When** 触发「%s」, **Then** 系统行为符合边界预期\n", r.Title)
		fmt.Fprintf(&sb, "3. **Given** 构造非法输入或依赖故障, **When** 触发「%s」, **Then** 返回明确错误码，不产生脏数据\n\n", r.Title)
		sb.WriteString("---\n\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

func whyPriority(i int, r model.Requirement) string {
	if r.Ambiguity != "" {
		return "核心价值待澄清（存在歧义标注），先按最高优先级推进以便尽早暴露问题"
	}
	if i == 0 {
		return "该故事是核心主流程，独立交付即构成最小可用价值（MVP）"
	}
	return fmt.Sprintf("在 P%d 之上的增量价值，可独立开发、独立测试、独立演示", i)
}

// buildFRList：FR-001 编号 + MUST 句式（NEEDS CLARIFICATION 标注歧义）。
func buildFRList(reqs []model.Requirement) string {
	var sb strings.Builder
	for i, r := range reqs {
		fmt.Fprintf(&sb, "- **FR-%03d**: System MUST %s", i+1, normFR(r.Title, r.Description))
		if r.Ambiguity != "" {
			fmt.Fprintf(&sb, " [NEEDS CLARIFICATION: %s]", r.Ambiguity)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func normFR(title, desc string) string {
	t := strings.TrimSpace(title)
	if d := strings.TrimSpace(firstLine(desc, "")); d != "" && !strings.Contains(d, t) {
		return fmt.Sprintf("支持「%s」——%s", t, d)
	}
	return fmt.Sprintf("支持「%s」", t)
}

func buildEdgeCases(reqs []model.Requirement) string {
	var sb strings.Builder
	for _, r := range reqs {
		fmt.Fprintf(&sb, "- 「%s」在边界条件（空值/上限/并发）下的行为？\n", r.Title)
		fmt.Fprintf(&sb, "- 「%s」在依赖故障（下游超时/DB 不可用）时如何降级？\n", r.Title)
		if r.Ambiguity != "" {
			fmt.Fprintf(&sb, "- 「%s」歧义未消除前的默认行为是什么？（%s）\n", r.Title, r.Ambiguity)
		}
	}
	return sb.String()
}

func buildEntities(report string) string {
	if report == "" {
		return "- （待探索报告确认涉及的数据实体）"
	}
	return "- 数据实体与表结构以探索报告的 A4 schema 快照为准；接口出入参见 A3 接口定义。"
}

func buildSCList(reqs []model.Requirement) string {
	var sb strings.Builder
	for i := range reqs {
		fmt.Fprintf(&sb, "- **SC-%03d**: 「%s」对应验收场景全部通过，用例覆盖率 100%%，P99 延迟达标\n", i+1, reqs[i].Title)
	}
	sb.WriteString("- **SC-999**: 发布后无 P1/P2 级线上问题（回滚说明可执行）\n")
	return sb.String()
}

func buildAssumptions(reqs []model.Requirement) string {
	var sb strings.Builder
	sb.WriteString("- 需求条目以 B1 解析结果为准；歧义条目在消除前按当前默认行为实现\n")
	for _, r := range reqs {
		if r.Ambiguity != "" {
			fmt.Fprintf(&sb, "- 「%s」存在待澄清点：%s\n", r.Title, r.Ambiguity)
		}
	}
	sb.WriteString("- 依赖服务与数据以探索报告（B3）与 A4 schema 快照为准\n")
	return sb.String()
}

func firstLine(s, def string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return def
}

// ---------- B5 生成 plan（SDD tasks-template：Phase 组织 + T 编号 + US 追溯） ----------

// b5Plan 生成 plan（规格 §9.4 g）：feature 有系统需求 → 与 B4 对称分片（每分片
// 一份 plan，引用该分片的最新 spec，version 分片内递增）；无系统需求回退
// legacy feature 级单文档路径（行为不变）。
func (e *Engine) b5Plan(ctx context.Context, featureID, runID int64) (map[string]any, error) {
	feat, err := e.St.GetFeature(featureID)
	if err != nil {
		return nil, err
	}
	reqs, _ := e.St.ListRequirements(featureID)
	tplName, tplContent, tplVer, _ := e.templateFor(runID, "plan")
	srs, _ := e.St.ListSystemRequirements(featureID)
	reqByID := map[int64]model.Requirement{}
	for _, r := range reqs {
		reqByID[r.ID] = r
	}

	// 分片路径：每条系统需求一份 plan（对应分片 spec）。
	if len(srs) > 0 {
		plans := make([]map[string]any, 0, len(srs))
		for _, sr := range srs {
			spec, specVer, _, _ := e.St.LatestSpec(featureID, sr.ID)
			trace := reqByID[sr.RequirementID]
			srReq := model.Requirement{Title: sr.Title, Description: sr.Description, Ambiguity: trace.Ambiguity}
			plan := e.renderPlan(ctx, featureID, feat.Title, []model.Requirement{srReq},
				[]string{sr.RepoName}, spec, specVer, tplContent)
			ver, err := e.St.SavePlan(featureID, sr.ID, plan)
			if err != nil {
				return nil, err
			}
			plans = append(plans, map[string]any{
				"system_requirement_id": sr.ID, "repo_id": sr.RepoID, "plan_version": ver,
			})
		}
		return map[string]any{"sharded": true, "plans": plans,
			"template": tplName, "template_version": tplVer}, nil
	}

	// legacy 路径：feature 级单文档。
	spec, specVer, _, _ := e.St.LatestSpec(featureID, 0)
	repoIDs, _ := e.St.FeatureRepoIDs(featureID)
	repos, _ := e.St.ListRepos(0)
	repoNames := []string{}
	for _, rid := range repoIDs {
		for _, r := range repos {
			if r.ID == rid {
				repoNames = append(repoNames, r.Name)
			}
		}
	}
	plan := e.renderPlan(ctx, featureID, feat.Title, reqs, repoNames, spec, specVer, tplContent)
	ver, err := e.St.SavePlan(featureID, 0, plan)
	if err != nil {
		return nil, err
	}
	return map[string]any{"sharded": false, "plan_version": ver,
		"plans":              []map[string]any{{"system_requirement_id": 0, "repo_id": 0, "plan_version": ver}},
		"template":           tplName,
		"template_version":   tplVer}, nil
}

// renderPlan 渲染一份 plan 文档（分片与 legacy 共用）：Phase 1/2 共享基建 +
// 按需求单元（分片=单条系统需求，legacy=全量条目）组织 Phase 3+ 任务。
func (e *Engine) renderPlan(ctx context.Context, featureID int64, featureTitle string,
	reqs []model.Requirement, repoNames []string, spec string, specVer int, tplContent string) string {
	// Phase 1/2：Setup + Foundational（共享基建）
	var tasks strings.Builder
	tasks.WriteString("### Phase 1: Setup (Shared Infrastructure)\n\n")
	tasks.WriteString("**Purpose**: 项目初始化与基本结构\n\n")
	fmt.Fprintf(&tasks, "- [ ] T001 按 spec v%d 建立分支与目录结构\n", specVer)
	fmt.Fprintf(&tasks, "- [ ] T002 [P] 更新接口文档（A3）与 DB schema 迁移（A4 快照对齐）\n\n")
	tasks.WriteString("### Phase 2: Foundational (Blocking Prerequisites)\n\n")
	tasks.WriteString("**Purpose**: 用户故事实现前必须完成的核心基建\n\n")
	fmt.Fprintf(&tasks, "- [ ] T003 契约先行：定义 %s 的接口契约与错误码\n", strings.Join(repoNames, " / "))
	tasks.WriteString("- [ ] T004 [P] 配置日志、监控与降级开关\n")
	tasks.WriteString("\n**Checkpoint**: 基建就绪，用户故事可并行开工\n\n")
	// Phase 3+：按用户故事组织
	tid := 5
	for i, r := range reqs {
		fmt.Fprintf(&tasks, "### Phase %d: User Story %d - %s (Priority: P%d) 🎯 %s\n\n", i+3, i+1, r.Title, i+1, map[bool]string{true: "MVP", false: ""}[i == 0])
		fmt.Fprintf(&tasks, "**Goal**: %s（追溯 FR-%03d / US%d）\n\n", firstLine(r.Description, r.Title), i+1, i+1)
		fmt.Fprintf(&tasks, "- [ ] T%03d [US%d] 实现「%s」主流程\n", tid, i+1, r.Title)
		tid++
		fmt.Fprintf(&tasks, "- [ ] T%03d [P] [US%d] 边界与异常路径处理（对齐 FR-%03d 的 Edge Cases）\n", tid, i+1, i+1)
		tid++
		fmt.Fprintf(&tasks, "- [ ] T%03d [P] [US%d] 契约测试与用例联调（对齐 SC-%03d）\n\n", tid, i+1, i+1)
		tid++
	}
	// 估点：按 T 编号
	var estimates strings.Builder
	for t := 1; t < tid; t++ {
		points := 1
		if t%3 == 0 {
			points = 2
		}
		fmt.Fprintf(&estimates, "- T%03d: %d 点\n", t, points)
	}

	plan := render(tplContent, map[string]string{
		"feature_title":     featureTitle,
		"feature_id":        fmt.Sprintf("%d", featureID),
		"date":              time.Now().Format("2006-01-02"),
		"spec_version":      fmt.Sprintf("%d", specVer),
		"summary":           firstLine(spec, "见 spec v"+fmt.Sprintf("%d", specVer)),
		"tech_language":     "Go 1.27（感知自仓库 go.mod / 探测结果）",
		"tech_dependencies": strings.Join(repoNames, ", ") + "（微服务，gRPC/RabbitMQ 见物料图谱 CALLS 边）",
		"tech_storage":      "各服务独占数据库（A4 快照为准）",
		"tech_testing":      "平台内用例集（B6/A5）+ 服务单测",
		"tech_platform":     "Linux 容器（Jiade 演示环境）",
		"tech_project_type": "微服务",
		"tech_performance":  "见 spec SC 指标（P99 延迟）",
		"tech_constraints":  "向后兼容；缓存一致性（Redis key 设计见 A4）",
		"tech_scale":        strings.Join(repoNames, " / ") + "，QPS 见 SC 指标",
		"source_tree":       strings.Join(repoNames, "/\n") + "/\n├── cmd/<svc>/main.go\n├── api/\n├── service/\n└── repo/",
		"structure_decision": "沿用各微服务现有 api → service → repo → domain 纵切分层",
		"complexity_rows":   "| - | - | - |",
		"tasks":             tasks.String(),
		"deps":              "- T001 → T002/T003/T004（Setup 先行）\n- 每个 US 的 T 编号连续，[P] 任务可并行\n- schema 变更先于代码变更",
		"estimates":         estimates.String(),
	})
	if e.LLM.Available() {
		if refined, err := e.LLM.Complete(ctx,
			"你是开发组长。把 spec 拆成可执行 plan，严格遵守模板的 SDD 结构：Technical Context 九字段、Constitution Check、Phase 组织的任务（T 编号、[P] 可并行、[US-n] 追溯）。",
			plan); err == nil && refined != "" {
			plan = refined
		}
	}
	return plan
}

// ---------- B6 生成测试用例（入 A5） ----------

// b6TestCases 生成测试用例（规格 §9.4 e）：feature 有系统需求 → 按系统需求
// 分片出用例，TestCase 挂 system_requirement_id 且 RequirementID 双填溯源
//（分片无条目对应时 RequirementID=0）；老 feature 无系统需求回退条目级
// 路径（行为不变，SystemRequirementID=0）。
func (e *Engine) b6TestCases(ctx context.Context, featureID, runID int64) (map[string]any, error) {
	reqs, err := e.St.ListRequirements(featureID)
	if err != nil {
		return nil, err
	}
	env := e.St.ProbeSummary()
	created := []int64{}
	// B6 规则降级时优先用 testcase 模板渲染（A6：模板接线，版本取 run pin）。
	tplName, testcaseTpl, tplVer, tplErr := e.templateFor(runID, "testcase")

	persist := func(cases []model.TestCase) error {
		for i := range cases {
			c := cases[i]
			c.FeatureID = featureID
			if c.EnvRuntime == "" {
				c.EnvRuntime = env
			}
			if err := e.St.CreateTestCase(&c); err != nil {
				return err
			}
			created = append(created, c.ID)
			e.St.IndexEntity(store.ChunkSource{EntityType: "testcase", EntityID: c.ID,
				Title: "用例: " + c.Title, Text: c.Preconditions + "\n" + c.Steps + "\n" + c.Expected})
		}
		return nil
	}

	srs, _ := e.St.ListSystemRequirements(featureID)
	if len(srs) > 0 {
		for i, sr := range srs {
			cases := e.genCasesForSource(ctx, i+1, sr.Title, sr.Description, env,
				sr.RequirementID, sr.ID, testcaseTpl, tplErr)
			if err := persist(cases); err != nil {
				return nil, err
			}
		}
		return map[string]any{"case_count": len(created), "sharded": true,
			"template": tplName, "template_version": tplVer}, nil
	}

	for i, r := range reqs {
		cases := e.genCasesForSource(ctx, i+1, r.Title, r.Description, env,
			r.ID, 0, testcaseTpl, tplErr)
		if err := persist(cases); err != nil {
			return nil, err
		}
	}
	return map[string]any{"case_count": len(created), "sharded": false,
		"template": tplName, "template_version": tplVer}, nil
}

// b6Kinds 规则降级用例三类型（Happy Path / Boundary / Error Path）。
var b6Kinds = []struct{ title, given, when, expected, priority string }{
	{"Happy Path", "前置条件已满足，环境与依赖可用", "执行主流程的标准输入", "返回成功，数据落库正确", "P1"},
	{"Boundary", "构造临界值输入（空/最大/最小/并发）", "触发边界条件", "系统行为符合边界预期，无异常", "P2"},
	{"Error Path", "构造非法输入或依赖故障", "触发校验失败/依赖超时/DB 不可用", "返回明确错误码，不产生脏数据", "P2"},
}

// genCasesForSource 为一个需求单元（条目或系统需求分片）生成用例：LLM 优先，
// 规则降级走 testcase 模板渲染；usID 为 User Story 序号；reqID/srID 为溯源
// 双填（规格 §9.4 e：分片路径 reqID=溯源条目（0=无），legacy 路径只填 reqID）。
func (e *Engine) genCasesForSource(ctx context.Context, usID int, title, desc, env string,
	reqID, srID int64, testcaseTpl string, tplErr error) []model.TestCase {
	var cases []model.TestCase
	if e.LLM.Available() {
		cases, _ = e.llmGenCases(ctx, title, desc, env)
	}
	if len(cases) == 0 {
		for _, k := range b6Kinds {
			pre, steps, exp := "Given "+k.given, "When "+k.when, "Then "+k.expected
			if tplErr == nil {
				doc := render(testcaseTpl, map[string]string{
					"requirement_title": title, "us_id": fmt.Sprintf("US%d", usID), "fr_id": fmt.Sprintf("FR%d", reqID),
					"priority": k.priority, "given": k.given, "when": k.when, "expected": k.expected, "env_runtime": env,
				})
				if p2, s2, e2, ok := extractScenario(doc); ok {
					pre, steps, exp = p2, s2, e2
				}
			}
			cases = append(cases, model.TestCase{
				Title: fmt.Sprintf("[%s][US%d] %s — %s", k.priority, usID, title, k.title),
				Preconditions: pre,
				Steps:         steps,
				Expected:      exp,
				EnvRuntime:    env,
			})
		}
	}
	for i := range cases {
		cases[i].RequirementID = reqID
		cases[i].SystemRequirementID = srID
	}
	return cases
}

func (e *Engine) llmGenCases(ctx context.Context, title, desc, env string) ([]model.TestCase, error) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"cases": map[string]any{"type": "array", "items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":         map[string]any{"type": "string"},
					"preconditions": map[string]any{"type": "string"},
					"steps":         map[string]any{"type": "string"},
					"expected":      map[string]any{"type": "string"},
				},
			}},
		},
	}
	raw, err := e.LLM.Structured(ctx, "你是测试专家。按 SDD Acceptance Scenario 格式设计用例：preconditions 以 Given 开头，steps 以 When 开头，expected 以 Then 开头；标题带 [优先级][US 编号] 前缀；覆盖 Happy Path / Boundary / Error Path 三类。",
		fmt.Sprintf("需求：%s\n描述：%s\n执行环境：%s", title, desc, env), schema)
	if err != nil {
		return nil, err
	}
	var out struct {
		Cases []model.TestCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Cases, nil
}

// ---------- B7 验收：需求 × 用例覆盖矩阵 ----------

// b7Acceptance 验收矩阵（规格 §9.4 f）：feature 有系统需求 → 聚合键改
// bySysReq[SystemRequirementID]，矩阵一级行 = 系统需求（按 repo 分组），
// 向上汇总 requirement 一级；无系统需求的老 feature 回退 byReq 兼容（行为不变）。
func (e *Engine) b7Acceptance(ctx context.Context, featureID int64) (map[string]any, error) {
	reqs, err := e.St.ListRequirements(featureID)
	if err != nil {
		return nil, err
	}
	cases, _ := e.St.ListTestCases(featureID, 0)
	srs, _ := e.St.ListSystemRequirements(featureID)

	var sb strings.Builder
	uncovered := 0
	if len(srs) > 0 {
		bySysReq := map[int64][]model.TestCase{}
		legacyCases := []model.TestCase{} // 未挂分片的存量用例（条目级，迁移窗口残留）
		for _, c := range cases {
			if c.SystemRequirementID > 0 {
				bySysReq[c.SystemRequirementID] = append(bySysReq[c.SystemRequirementID], c)
			} else {
				legacyCases = append(legacyCases, c)
			}
		}
		sb.WriteString("# 验收报告：系统需求 × 用例矩阵\n\n")
		// 一级行 = 系统需求，按 repo 分组（规格 §9.8：分片报告按 repo 分组）
		repoOrder := []string{}
		byRepo := map[string][]model.SystemRequirement{}
		for _, sr := range srs {
			name := sr.RepoName
			if name == "" {
				name = fmt.Sprintf("repo#%d", sr.RepoID)
			}
			if _, ok := byRepo[name]; !ok {
				repoOrder = append(repoOrder, name)
			}
			byRepo[name] = append(byRepo[name], sr)
		}
		for _, repoName := range repoOrder {
			fmt.Fprintf(&sb, "## 微服务 %s\n\n", repoName)
			for _, sr := range byRepo[repoName] {
				cs := bySysReq[sr.ID]
				trace := ""
				if sr.RequirementID > 0 {
					trace = fmt.Sprintf("（溯源条目 #%d %s）", sr.RequirementID, sr.RequirementTitle)
				}
				fmt.Fprintf(&sb, "### %s %s\n\n", sr.Title, trace)
				if len(cs) == 0 {
					uncovered++
					sb.WriteString("**未覆盖** ⚠️\n\n")
					continue
				}
				writeCaseLines(&sb, cs)
			}
		}
		// 向上汇总 requirement 一级
		sb.WriteString("## 需求条目汇总\n\n")
		srsByReq := map[int64][]model.SystemRequirement{}
		for _, sr := range srs {
			if sr.RequirementID > 0 {
				srsByReq[sr.RequirementID] = append(srsByReq[sr.RequirementID], sr)
			}
		}
		for _, r := range reqs {
			srOf := srsByReq[r.ID]
			if len(srOf) == 0 {
				fmt.Fprintf(&sb, "- %s：无系统需求分片\n", r.Title)
				continue
			}
			covered := 0
			for _, sr := range srOf {
				if len(bySysReq[sr.ID]) > 0 {
					covered++
				}
			}
			fmt.Fprintf(&sb, "- %s：系统需求 %d 条，已覆盖 %d 条\n", r.Title, len(srOf), covered)
		}
		if len(legacyCases) > 0 {
			sb.WriteString("\n## 条目级存量用例（未挂分片）\n\n")
			writeCaseLines(&sb, legacyCases)
		}
		fmt.Fprintf(&sb, "\n未覆盖系统需求数：%d\n", uncovered)
	} else {
		byReq := map[int64][]model.TestCase{}
		for _, c := range cases {
			byReq[c.RequirementID] = append(byReq[c.RequirementID], c)
		}
		sb.WriteString("# 验收报告：需求 × 用例矩阵\n\n")
		for _, r := range reqs {
			cs := byReq[r.ID]
			fmt.Fprintf(&sb, "## %s\n\n", r.Title)
			if len(cs) == 0 {
				uncovered++
				sb.WriteString("**未覆盖** ⚠️\n\n")
				continue
			}
			writeCaseLines(&sb, cs)
		}
		fmt.Fprintf(&sb, "\n未覆盖需求条目数：%d\n", uncovered)
	}
	report := sb.String()
	if e.LLM.Available() {
		if summarized, err := e.LLM.Complete(ctx,
			"你是产品经理。核对以下验收矩阵，输出结论与风险，未覆盖项高亮。", report); err == nil && summarized != "" {
			report = summarized
		}
	}
	e.St.IndexEntity(store.ChunkSource{EntityType: "acceptance", EntityID: featureID,
		Title: "验收报告", Text: report})
	e.St.SaveAcceptanceReport(featureID, report)
	return map[string]any{"uncovered": uncovered, "requirement_count": len(reqs),
		"system_requirement_count": len(srs)}, nil
}

// writeCaseLines 输出一组用例的执行结果行（矩阵行体，两种聚合共用）。
func writeCaseLines(sb *strings.Builder, cs []model.TestCase) {
	for _, c := range cs {
		res := c.Result
		if res == "" {
			res = "未执行"
		}
		fmt.Fprintf(sb, "- %s — 结果: %s\n", c.Title, res)
	}
	sb.WriteString("\n")
}

// ---------- B8 发布单（入 A10） ----------

func (e *Engine) b8Release(ctx context.Context, featureID int64, runID int64) (map[string]any, error) {
	feat, err := e.St.GetFeature(featureID)
	if err != nil {
		return nil, err
	}
	cases, _ := e.St.ListTestCases(featureID, 0)
	pass, fail := 0, 0
	for _, c := range cases {
		switch c.Result {
		case "pass":
			pass++
		case "fail":
			fail++
		}
	}
	// Changes 按需求条目 + FR/US 追溯（SDD release 结构）
	var changes strings.Builder
	reqs, _ := e.St.ListRequirements(featureID)
	for i, r := range reqs {
		fmt.Fprintf(&changes, "- **US%d / FR-%03d** %s：实现并验收\n", i+1, i+1, r.Title)
	}
	if changes.Len() == 0 {
		changes.WriteString("- 详见 spec 与探索报告\n")
	}
	var trace strings.Builder
	trace.WriteString("- Spec / Plan / 用例集：见 feature 产物物料（可按版本回放）\n")
	fmt.Fprintf(&trace, "- 用例执行：通过 %d，失败 %d，共 %d\n", pass, fail, len(cases))
	trace.WriteString("- 物料图谱：feature 节点双向关联可回放\n")
	note := fmt.Sprintf("Feature: %s\n用例执行：通过 %d，失败 %d，共 %d。",
		feat.Title, pass, fail, len(cases))
	tplName, tplContent, tplVer, _ := e.templateFor(runID, "release")
	version := fmt.Sprintf("v0.1.%d", time.Now().Unix()%100000)
	payload := map[string]any{"run_id": runID, "feature_id": featureID, "cases_pass": pass, "cases_fail": fail}
	rel := &model.Release{
		FeatureID: featureID,
		Version:   version,
		ReleaseNote: render(tplContent, map[string]string{
			"version": version, "date": time.Now().Format("2006-01-02"),
			"feature_title": feat.Title,
			"summary":       note,
			"changes":       changes.String(),
			"traceability":  trace.String(),
			"migration":     "按发布单步骤执行；schema 变更先行备份。",
			"release_note":  note,
			"rollback_note": "回滚：恢复上一发布版本，按复杂度追踪表反向执行，清理新增缓存 key。",
		}),
		RollbackNote: "恢复上一版本；按发布单反向执行。",
		Status:       "draft", PayloadJSON: mustJSONStr(payload),
	}
	if e.LLM.Available() {
		if rn, err := e.LLM.Complete(ctx, "你是运维。基于验收信息写 release note 与回滚说明。",
			note+"\n\n回滚要求：可执行、分步骤。"); err == nil && rn != "" {
			rel.ReleaseNote = rn
		}
	}
	if err := e.St.CreateRelease(rel); err != nil {
		return nil, err
	}
	e.St.IndexEntity(store.ChunkSource{EntityType: "release", EntityID: rel.ID,
		Title: "发布单 " + version, Text: rel.ReleaseNote + "\n" + rel.RollbackNote})
	return map[string]any{"release_id": rel.ID, "version": version,
		"template": tplName, "template_version": tplVer}, nil
}

// ---------- 工具 ----------

var scenarioRe = regexp.MustCompile(`(?m)- \*\*(Given|When|Then)\*\*\s*(.+)$`)

// extractScenario 从 testcase 模板渲染结果中提取 Given/When/Then 三要素。
func extractScenario(doc string) (pre, steps, exp string, ok bool) {
	m := map[string]string{}
	for _, mm := range scenarioRe.FindAllStringSubmatch(doc, -1) {
		m[mm[1]] = strings.TrimSpace(mm[2])
	}
	if m["Given"] == "" || m["When"] == "" || m["Then"] == "" {
		return "", "", "", false
	}
	return "Given " + m["Given"], "When " + m["When"], "Then " + m["Then"], true
}

func render(tpl string, vars map[string]string) string {
	out := tpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func mustJSONStr(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
