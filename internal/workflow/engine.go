// Package workflow implements the PRD layer B: an eight-step main flow with four human gates.
// Node execution order: run -> node completes -> wait at gate -> approval (advancing the feature state machine) -> next node.
// When the LLM is unavailable, every step degrades to rules (D6: the model is a quality amplifier, not a feature switch).
package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sentia/internal/textutil"
	"strings"
	"time"

	lgraph "github.com/projanvil/langchain-golang/langgraph/graph"
	"github.com/projanvil/langchain-golang/langgraph/runtime"
	"github.com/projanvil/langchain-golang/langgraph/types"

	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

type Engine struct {
	St  *store.Store
	LLM llm.Provider // fallback for callers without a store; registry-backed nodes resolve per feature
	// OnGateWait: notification callback when a node enters gate waiting (optional; the server injects webhook/audit).
	OnGateWait func(featureID int64, nodeID, title string)
	// DocGen: the optional superpowers document generator (template-mgmt spec 2026-11-20
	// §D6). When non-nil and the run's pinned engine for the kind is "superpowers", B4/B5
	// generate shard documents through it; ANY failure degrades the whole node to the
	// built-in template-render path (never blocks — same degradation policy as the coding
	// runner's superpowers fallback).
	DocGen DocGenerator
}

// DocGenInput is one shard-document generation request (kind spec|plan). Context is
// fully self-contained text — the generator needs no store access.
type DocGenInput struct {
	Kind         string
	FeatureTitle string
	ShardTitle   string
	RepoName     string
	Requirements string // the shard's requirement-unit digest (title/description/ambiguity)
	Exploration  string // latest exploration report ("" when none)
	Spec         string // latest spec content (plan generation only; "" for specs)
}

// DocGenerator generates one document via the superpowers SDD path (server-side
// implementation; the engine package stays decoupled from the agent package).
type DocGenerator interface {
	GenerateDoc(ctx context.Context, in DocGenInput) (string, error)
}

// engineTemplateDegraded marks a superpowers-pinned node that fell back to the
// template-render path (node output "engine" field; spec §D6).
const engineTemplateDegraded = "template-degraded"

// genShardDocs runs the superpowers path over every shard target; all-or-nothing so a
// node never mixes engines across shards (spec §D6). specOf (plan generation) feeds each
// shard's latest spec as context; nil on the spec path. Returns the documents keyed by
// system-requirement id, or nil + the first failure cause.
func (e *Engine) genShardDocs(ctx context.Context, kind string, targets []model.SystemRequirement,
	featureTitle, report string, specOf func(model.SystemRequirement) string) (map[int64]string, string) {
	docs := make(map[int64]string, len(targets))
	for _, sr := range targets {
		in := DocGenInput{
			Kind: kind, FeatureTitle: featureTitle, ShardTitle: sr.Title, RepoName: sr.RepoName,
			Requirements: sr.Title + "\n" + sr.Description, Exploration: report,
		}
		if specOf != nil {
			in.Spec = specOf(sr)
		}
		doc, err := e.DocGen.GenerateDoc(ctx, in)
		if err != nil {
			return nil, fmt.Sprintf("shard %d: %v", sr.ID, err)
		}
		if strings.TrimSpace(doc) == "" {
			return nil, fmt.Sprintf("shard %d: empty document", sr.ID)
		}
		docs[sr.ID] = doc
	}
	return docs, ""
}

// taskLLM resolves the registry provider for one product function (B1→requirement,
// B4→spec, B5→plan, B6→testcase, B8→release). An unavailable registry degrades to
// Engine.LLM for callers without provider configuration; unknown features are errors.
func (e *Engine) taskLLM(featureID string) (llm.Provider, error) {
	if e.St != nil {
		p, err := llm.NewProviderFor(e.St, featureID)
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, llm.ErrUnavailable) {
			return nil, err
		}
	}
	if e.LLM != nil {
		return e.LLM, nil
	}
	return nil, llm.ErrUnavailable
}

func New(st *store.Store, p llm.Provider) *Engine {
	return &Engine{St: st, LLM: p}
}

// Resume continues execution from the run's current position until a gate wait or full completion.
// The orchestration substrate is projanvil/langchain-golang's LangGraph port: the workflow graph is a LangGraph graph,
// node state is owned by the workflow_nodes table (idempotent skip of completed nodes), gates suspend with Interrupt awaiting humans.
func (e *Engine) Resume(ctx context.Context, runID int64) error {
	// Shard rejection (spec §9.4 c): ResetRejectedToTarget clears the rejection marker, so first extract the
	// target encoding with the shard suffix (e.g. B4:SR123) and pass it to B4 via RunState — the re-run regenerates
	// only the rejected shard; other shards' versions stay untouched.
	focusSR := int64(0)
	if _, target, ok := e.St.PendingRejectTarget(runID); ok {
		if node, sr := model.ParseRejectTarget(target); node == "B4" && sr > 0 {
			focusSR = sr
		}
	}
	// Rejection back-jump: when a rejected node with a target step exists, first reset the target-step range to pending.
	if _, err := e.St.ResetRejectedToTarget(runID); err != nil {
		return err
	}
	// B-12: when an actively paused run resumes, restore the state to the equivalent pre-pause position (current node
	// waiting at a gate -> waiting_gate, otherwise running) before continuing the graph — otherwise the run stays
	// paused and the kanban misreads it as still paused.
	if run, err := e.St.GetRun(runID); err == nil && run.Status == "paused" {
		restore := "running"
		if node, nerr := e.St.GetNode(runID, run.CurrentNode); nerr == nil && node.Status == "waiting_gate" {
			restore = "waiting_gate"
		}
		_ = e.St.SetRunStatus(runID, restore, run.CurrentNode)
	}
	return e.invoke(ctx, runID, focusSR)
}

// templateFor returns the execution template of a kind (A6-4): prefer the version pin frozen at run creation
// (traceable to "which version was in effect"; fall back to the current default if the pin was deleted); no pin goes to DefaultTemplate.
func (e *Engine) templateFor(runID int64, kind string) (name, content string, version int, err error) {
	if pin, ok := e.St.RunTemplatePins(runID)[kind]; ok {
		if t, terr := e.St.TemplateByNameVersion(pin.Name, pin.Version); terr == nil {
			return t.Name, t.Content, t.Version, nil
		}
	}
	return e.St.DefaultTemplate(kind)
}

// invoke builds the LangGraph graph and executes; when a node enters a gate wait it returns nil (human intervention point).
// focusSR is the B4 re-run focus system requirement passed through by shard rejection (0 = full re-run, spec §9.4 c).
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
	// Interrupt() suspends inside the node; Invoke recovers it into Result.Interrupts
	// with a nil error. A nil error therefore covers both a completed graph and a
	// gate pause — the DB node/run status is the discriminator, unchanged from before.
	_, err = runnable.Invoke(ctx, (RunState{
		RunID: runID, FeatureID: run.FeatureID, B4FocusSR: focusSR,
	}).toMap())
	return err
}

// RunState is the LangGraph graph state: run context + rejection back-jump routing.
// LangGraph carries state as map[string]any; toMap/fromMap keep the typed view at the edges.
type RunState struct {
	RunID     int64  `json:"run_id"`
	FeatureID int64  `json:"feature_id"`
	RouteTo   string `json:"route_to,omitempty"` // rejection target step (e.g. B6)
	Halt      bool   `json:"halt,omitempty"`     // rejected to the top: terminate the flow
	// B4FocusSR: the B4 re-run focus of a shard rejection (the system requirement in the B4:SRn encoding, spec §9.4 c);
	// 0 = no focus (full B4 re-run).
	B4FocusSR int64 `json:"b4_focus_sr,omitempty"`
}

func (s RunState) toMap() map[string]any {
	m := map[string]any{"run_id": s.RunID, "feature_id": s.FeatureID}
	if s.RouteTo != "" {
		m["route_to"] = s.RouteTo
	}
	if s.Halt {
		m["halt"] = s.Halt
	}
	if s.B4FocusSR != 0 {
		m["b4_focus_sr"] = s.B4FocusSR
	}
	return m
}

func runStateFromMap(m map[string]any) RunState {
	s := RunState{RunID: stateInt64(m["run_id"]), FeatureID: stateInt64(m["feature_id"]), B4FocusSR: stateInt64(m["b4_focus_sr"])}
	if v, ok := m["route_to"].(string); ok {
		s.RouteTo = v
	}
	if v, ok := m["halt"].(bool); ok {
		s.Halt = v
	}
	return s
}

// stateInt64 reads an int64 state field that may have been through JSON (float64 /
// json.Number) when checkpointing is introduced later.
func stateInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

// buildGraph builds the LangGraph state graph B1->gate->B2->…->B8->END.
// Every gate is a human-in-the-loop suspension point (Interrupt inside the node);
// a rejection with a target step back-jumps via a conditional edge (e.g. B7 rejected to B6).
func (e *Engine) buildGraph() *lgraph.StateGraph {
	g := lgraph.NewStateGraph()
	steps := []string{"B1", "B2", "B3", "B4", "B5", "B6", "B7", "B8"}
	for i, nodeID := range steps {
		g.AddNode(nodeID, e.nodeFn(nodeID))
		if i == len(steps)-1 {
			g.AddEdge(nodeID, types.END)
			continue
		}
		next := steps[i+1]
		g.AddConditionalEdges(nodeID, func(_ runtime.Runtime, state map[string]any) ([]any, error) {
			s := runStateFromMap(state)
			if s.Halt {
				return lgraph.To(types.END), nil
			}
			if s.RouteTo != "" {
				return lgraph.To(s.RouteTo), nil
			}
			return lgraph.To(next), nil
		})
	}
	g.SetEntryPoint("B1")
	return g
}

// nodeFn returns a LangGraph node function: run business logic -> persist snapshot -> set waiting_gate ->
// graph.Interrupt suspends awaiting a human (human-in-the-loop). Completed nodes are skipped idempotently.
func (e *Engine) nodeFn(nodeID string) lgraph.NodeFunc {
	return func(rt runtime.Runtime, state map[string]any) (any, error) {
		// Runtime satisfies context.Context and shares the node context, so Interrupt(rt, ...)
		// reaches the per-task interrupt state installed by the executor.
		ctx := rt
		s := runStateFromMap(state)
		runID := s.RunID
		node, err := e.St.GetNode(runID, nodeID)
		if err != nil {
			return nil, err
		}
		switch node.Status {
		case "done":
			return nil, nil // already done: idempotent skip (the target step of a back-jump was reset to pending and will re-run)
		case "waiting_gate":
			// snapshot already produced: suspend directly and wait for the human.
		default:
			// pending / running / failed / rejected: run the business logic.
			if _, err := e.St.SetNodeStatus(runID, nodeID, "running", "", ""); err != nil {
				return nil, err
			}
			if err := e.St.SetRunStatus(runID, "running", nodeID); err != nil {
				return nil, err
			}
			if err := e.execNode(ctx, nodeID, s.FeatureID, runID, node.InputJSON, s.B4FocusSR); err != nil {
				// node failure: the run goes paused and can be retried (B1/B5 acceptance criteria).
				_, _ = e.St.SetNodeStatus(runID, nodeID, "failed", "", err.Error())
				_ = e.St.SetRunStatus(runID, "paused", nodeID)
				return nil, err
			}
			if _, err := e.St.SetNodeStatus(runID, nodeID, "waiting_gate", "", ""); err != nil {
				return nil, err
			}
			if e.OnGateWait != nil {
				if run, err := e.St.GetRun(runID); err == nil {
					e.OnGateWait(run.FeatureID, nodeID, node.Title)
				}
			}
			if err := e.St.SetRunStatus(runID, "waiting_gate", nodeID); err != nil {
				return nil, err
			}
		}
		// gate suspension point: Interrupt panics with *types.GraphInterrupt; Invoke recovers it
		// into Result.Interrupts. After a human decision lands via DecideGate, Resume re-enters the graph.
		lgraph.Interrupt(rt, map[string]any{
			"node": nodeID, "title": node.Title, "gate_role": node.GateRole,
		})
		return nil, nil
	}
}

// execNode runs a single node's business logic and writes its output into the snapshot (node definitions in model.WorkflowSteps).
// focusSR is consumed by B4 only (the re-run focus of a shard rejection).
func (e *Engine) execNode(ctx context.Context, nodeID string, featureID, runID int64, inputJSON string, focusSR int64) error {
	var input map[string]any
	_ = json.Unmarshal([]byte(inputJSON), &input)

	var out map[string]any
	var err error
	// Dispatch ledger (conformance spec D3): every stage records the agent that
	// executed it. B4/B5 use the doc generator when one is wired.
	agentID := "workflow-llm"
	if (nodeID == "B4" || nodeID == "B5") && e.DocGen != nil {
		agentID = "docgen"
	}
	d := &model.AgentDispatch{
		Stage: nodeID, AgentID: agentID, FeatureID: featureID,
		RunID: runID, NodeID: nodeID,
	}
	if e.St != nil {
		_ = e.St.RecordDispatch(d)
	}
	switch nodeID {
	case "B1":
		out, err = e.b1ParsePRD(ctx, featureID, runID, input)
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
		if e.St != nil && d.ID > 0 {
			e.St.FinishDispatch(d.ID, "failed")
		}
		return err
	}
	b, _ := json.Marshal(out)
	if err := e.St.SetNodeInput(runID, nodeID, string(b)); err != nil {
		return err
	}
	if e.St != nil && d.ID > 0 {
		e.St.FinishDispatch(d.ID, "done")
	}
	return nil
}

// ConfirmGate approves a gate: advance the feature state machine and continue to the next node.
func (e *Engine) ConfirmGate(ctx context.Context, runID int64, nodeID, comment, userName string, userID int64) error {
	if nodeID == "B8" {
		rel, err := e.St.ApproveRelease(runID, comment, userName, userID)
		if err != nil {
			return err
		}
		if err := e.archiveReleasePkg(rel); err != nil {
			logx.Component(logx.ComponentWorkflow).Error(fmt.Sprintf("[workflow] archive release pkg (release %d): %v", rel.ID, err))
		}
		return nil
	}
	if nodeID == "B6" || nodeID == "B7" {
		if err := e.St.ConfirmDeliveryGate(runID, nodeID, comment, userName, userID); err != nil {
			return err
		}
		return e.Resume(ctx, runID)
	}
	if err := e.St.DecideGate(runID, nodeID, true, comment, userName, userID, ""); err != nil {
		return err
	}
	run, err := e.St.GetRun(runID)
	if err != nil {
		return err
	}
	// B4 architecture review passed: finalize the current spec version shard by shard (PRD acceptance
	// "the spec version is final after approval"; spec §9.4 b — finalize every system-requirement shard's
	// latest version). Gate approval is a human action; nothing else finalizes.
	if nodeID == "B4" {
		if err := e.St.FinalizeAllSpecShards(run.FeatureID); err != nil {
			return err
		}
		// Archive the just-finalized shards as immutable knowledge records (knowledge-archive spec §4.2).
		// Error-level but non-blocking: the gate decision stands — a failed archive write must not block the flow, and
		// saved rows with a failed index write stay indexed_at NULL for the compensation sweep.
		if err := e.archiveFinalSpecs(run.FeatureID); err != nil {
			logx.Component(logx.ComponentWorkflow).Error(fmt.Sprintf("[workflow] archive final specs (feature %d): %v", run.FeatureID, err))
		}
	}
	// B5 plan review passed: finalize every shard's latest plan version (2026-11-20 ruling — plans
	// share the reviewing|final doc states; the gate approve is the human transition).
	if nodeID == "B5" {
		if err := e.St.FinalizeAllPlanShards(run.FeatureID); err != nil {
			return err
		}
	}
	if to, ok := model.NodeAdvancesState[nodeID]; ok {
		if err := e.St.AdvanceFeature(run.FeatureID, to, userName, userID); err != nil {
			return err
		}
	}
	return e.Resume(ctx, runID)
}

// RejectGate rejects a gate: record the comment and optionally name the rejection target step (empty = re-run this node).
func (e *Engine) RejectGate(runID int64, nodeID, comment, rejectTarget, userName string, userID int64) error {
	return e.St.DecideGate(runID, nodeID, false, comment, userName, userID, rejectTarget)
}

// ---------- B1 Parse PRD: requirement itemization + ambiguity annotation ----------

// prdShardRunes is the per-LLM-call budget for one PRD document (map-reduce ruling,
// PRD multiformat spec §6): documents are fed per-doc, and only an oversized single
// document shards at ## boundaries — the retired global 100k cap does not exist here.
const prdShardRunes = 60000

func (e *Engine) b1ParsePRD(ctx context.Context, featureID, runID int64, input map[string]any) (map[string]any, error) {
	prd := str(input["prd_text"])
	feat, err := e.St.GetFeature(featureID)
	if err != nil {
		return nil, err
	}
	items := []model.Requirement{}
	if prd == "" {
		// Uploaded documents first, one map call per document (upload-order); a
		// hand-written Description remains the fallback for features without files.
		if docs, derr := e.St.ListPRDDocuments(featureID); derr == nil {
			for _, d := range docs {
				if d.Status == "failed" || strings.TrimSpace(d.ParsedMarkdown) == "" {
					continue
				}
				items = append(items, e.parseOnePRD(ctx, runID, feat.Title+"\n"+d.ParsedMarkdown)...)
			}
		}
		if len(items) == 0 {
			items = e.parseOnePRD(ctx, runID, feat.Title+"\n"+feat.Description)
		}
	} else {
		items = e.parseOnePRD(ctx, runID, prd)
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

// parseOnePRD maps ONE PRD document (any size) into requirement items: an oversized
// document shards at ## boundaries for the LLM pass; the rule fallback covers all
// shards when the LLM pass yields nothing (per-doc LLM-else-rule, mirroring the
// pre-batching semantics at document granularity).
func (e *Engine) parseOnePRD(ctx context.Context, runID int64, text string) []model.Requirement {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	shards := shardPRDAtH2(text, prdShardRunes)
	var items []model.Requirement
	if p, err := e.taskLLM(llm.FeatureRequirement); err == nil && p.Available() {
		for _, sh := range shards {
			if parsed, err := e.llmParsePRD(ctx, runID, sh); err == nil && len(parsed) > 0 {
				items = append(items, parsed...)
			}
		}
	}
	if len(items) == 0 {
		for _, sh := range shards {
			items = append(items, ruleParsePRD(sh)...)
		}
	}
	return items
}

// shardPRDAtH2 splits an oversized PRD at markdown H2 boundaries; content without
// structure to respect (one line longer than the budget) hard-splits in flush.
func shardPRDAtH2(text string, budget int) []string {
	if len([]rune(text)) <= budget {
		return []string{text}
	}
	lines := strings.Split(text, "\n")
	var shards []string
	var cur strings.Builder
	flush := func() {
		s := cur.String()
		cur.Reset()
		if strings.TrimSpace(s) == "" {
			return
		}
		r := []rune(s)
		for i := 0; i < len(r); i += budget {
			shards = append(shards, string(r[i:min(i+budget, len(r))]))
		}
	}
	for _, ln := range lines {
		if strings.HasPrefix(ln, "## ") && cur.Len() > 0 {
			flush()
		}
		if cur.Len() > 0 && len([]rune(cur.String()))+len([]rune(ln))+1 > budget {
			flush()
		}
		if cur.Len() > 0 {
			cur.WriteString("\n")
		}
		cur.WriteString(ln)
	}
	flush()
	return shards
}

// llmParsePRD maps one PRD text into requirement entries via the task-scoped LLM.
// Template-mgmt spec 2026-11-20 §D7: the system prompt comes from the run-pinned
// requirement template (fallback: the built-in constant) — the JSON schema stays in
// code so a broken template cannot kill structured parsing; the rule fallback path
// (ruleParsePRD) is unaffected.
func (e *Engine) llmParsePRD(ctx context.Context, runID int64, prd string) ([]model.Requirement, error) {
	sysPrompt := "You are the requirements analyst. Split the PRD below into requirement entries. " +
		"Record ambiguity in the ambiguity field; leave it an empty string when unambiguous."
	if _, content, _, terr := e.templateFor(runID, "requirement"); terr == nil && strings.TrimSpace(content) != "" {
		sysPrompt = content
	}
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
	provider, err := e.taskLLM(llm.FeatureRequirement)
	if err != nil {
		return nil, err
	}
	raw, err := provider.Structured(ctx, sysPrompt, "PRD 内容：\n"+prd, schema)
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

// ruleParsePRD: rule fallback — split items by markdown headings and numbered lines; flag ambiguity keywords.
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

// ---------- B2 Attach microservices: candidate recommendation ----------

func (e *Engine) b2RecommendRepos(ctx context.Context, featureID int64) (map[string]any, error) {
	reqs, err := e.St.ListRequirements(featureID)
	if err != nil {
		return nil, err
	}
	repos, err := e.St.ListRepos(0)
	if err != nil {
		return nil, err
	}
	// SCV knowledge digest per repo (system resolution input): the picker reasons over
	// what each registered microservice actually does — its generated KB — not just the
	// registered name/description. Load failures degrade to name-only candidates.
	kb := map[int64]string{}
	for _, r := range repos {
		if docs, derr := e.St.ListKBDocs(r.ID); derr == nil {
			kb[r.ID] = kbExcerpt(docs)
		}
	}
	for _, r := range reqs {
		text := r.Title + " " + r.Description
		picked := []model.RequirementRepo{}
		if provider, perr := e.taskLLM(llm.FeatureRequirement); perr == nil && provider.Available() && len(repos) > 0 {
			if sel, err := e.llmPickRepos(ctx, provider, text, repos, kb); err == nil && len(sel) > 0 {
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

func (e *Engine) llmPickRepos(ctx context.Context, provider llm.Provider, reqText string, repos []model.Repo, kb map[int64]string) ([]model.RequirementRepo, error) {
	names := []string{}
	for _, r := range repos {
		line := fmt.Sprintf("%d:%s(%s)", r.ID, r.Name, r.Description)
		if s := kb[r.ID]; s != "" {
			line += " 知识库摘要：" + s
		}
		names = append(names, line)
	}
	s, err := provider.Complete(ctx, "你是架构师。为需求挑选最相关的微服务（参考各服务的知识库摘要），每行输出 repo_id:理由。只输出相关项。",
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

// kbExcerpt: one repo's SCV-generated knowledge digest for the B2 LLM picker — SUMMARY
// first (the condensed overview), falling back to README then ARCHITECTURE; capped at
// 800 runes so a hundred-repo candidate list stays within the per-call budget.
func kbExcerpt(docs []model.KBDoc) string {
	byKind := map[string]string{}
	for _, d := range docs {
		if _, ok := byKind[d.Kind]; !ok {
			byKind[d.Kind] = strings.TrimSpace(d.Content)
		}
	}
	for _, kind := range []string{"SUMMARY", "README", "ARCHITECTURE"} {
		if s := byKind[kind]; s != "" {
			if r := []rune(s); len(r) > 800 {
				return string(r[:800])
			}
			return s
		}
	}
	return ""
}

// rulePickRepos: rule fallback — score overlap of requirement keywords with repo names/descriptions.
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

// ---------- B3 Exploration: code + API + DB/cache + environment -> context report ----------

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
		// The A3 data plane lives in Knot: fetch this repo's APIs by group IDs via the repo_groups association table (ADR 0003; renames never break the link).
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
	// Prefer keys attached to this feature; otherwise fall back to keys of the attached repos.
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
	if provider, err := e.taskLLM(llm.FeaturePerception); err == nil && provider.Available() {
		if summarized, err := provider.Complete(ctx,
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

// ---------- B4 Generate spec (SDD: User Stories + FR numbering + SC, aligned with Spec Kit spec-template) ----------

// b4Spec generates specs (material-linkage spec §9.4 c/d): generate shard by shard (one spec document
// per system requirement, version incrementing within the shard); focusSR>0 regenerates only that
// shard (B4:SRn rejection re-runs the named shard; other shards' versions untouched). A feature without
// system requirements first triggers the default split (idempotent reuse of GenerateDefaultSystemRequirements,
// derived from the B2 requirement-repo attachments); if still none after the split (empty attachment, §9.8)
// the node fails hard — specs only ever hang on repo-scoped system requirements, there is no feature-level
// whole-document fallback. The B4 gate stays a single feature-level review (the architecture role reviews all shards).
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
		if _, err := e.St.GenerateDefaultSystemRequirements(featureID, "b4-auto-split"); err != nil {
			return nil, fmt.Errorf("auto-split system requirements (feature %d): %w", featureID, err)
		}
		if srs, err = e.St.ListSystemRequirements(featureID); err != nil {
			return nil, err
		}
		if len(srs) == 0 {
			return nil, fmt.Errorf("feature %d has no system requirements: attach repos at B2 and split first (specs hang on system requirements only)", featureID)
		}
	}
	report, _ := e.St.LatestExplorationReport(featureID)
	reqs, _ := e.St.ListRequirements(featureID)
	reqByID := map[int64]model.Requirement{}
	for _, r := range reqs {
		reqByID[r.ID] = r
	}
	tplName, tplContent, tplVer, _ := e.templateFor(runID, "spec")

	// one spec document per system requirement (shard).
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
	// Engine routing (template-mgmt spec 2026-11-20 §D6): superpowers when the run pin
	// says so and the generator is wired; any failure degrades the whole node to template
	// rendering (all-or-nothing keeps shards on one engine).
	engine := e.St.RunEngineOf(runID, "spec")
	engineUsed := store.GenEngineTemplate
	if engine == store.GenEngineSuperpowers {
		switch {
		case e.DocGen == nil:
			engineUsed = engineTemplateDegraded
			logx.Component(logx.ComponentWorkflow).Warn("[workflow] B4 superpowers engine configured but no generator wired; rendering templates")
		default:
			docs, reason := e.genShardDocs(ctx, "spec", targets, feat.Title, report, nil)
			if docs == nil {
				engineUsed = engineTemplateDegraded
				logx.Component(logx.ComponentWorkflow).Warn("[workflow] B4 superpowers generation degraded to templates: " + reason)
			} else {
				engineUsed = store.GenEngineSuperpowers
				for _, sr := range targets {
					ver, err := e.St.SaveSpec(featureID, sr.ID, docs[sr.ID])
					if err != nil {
						return nil, err
					}
					e.St.IndexEntity(store.ChunkSource{EntityType: "spec", EntityID: sr.ID,
						Title: fmt.Sprintf("Spec v%d: %s @ %s", ver, sr.Title, sr.RepoName), Text: docs[sr.ID]})
					shards = append(shards, map[string]any{
						"system_requirement_id": sr.ID, "repo_id": sr.RepoID, "spec_version": ver,
					})
				}
				return map[string]any{"sharded": true, "specs": shards, "engine": engineUsed,
					"template": tplName, "template_version": tplVer}, nil
			}
		}
	}
	for _, sr := range targets {
		trace := reqByID[sr.RequirementID]
		srReq := model.Requirement{Title: sr.Title, Description: sr.Description, Ambiguity: trace.Ambiguity}
		spec := e.renderSpec(ctx, feat.Title, textutil.Truncate(sr.Description, 200), map[string]string{
			"system_requirement_title": sr.Title,
			"repo_name":                sr.RepoName,
		}, []model.Requirement{srReq}, report, tplContent)
		ver, err := e.St.SaveSpec(featureID, sr.ID, spec)
		if err != nil {
			return nil, err
		}
		e.St.IndexEntity(store.ChunkSource{EntityType: "spec", EntityID: sr.ID,
			Title: fmt.Sprintf("Spec v%d: %s @ %s", ver, sr.Title, sr.RepoName), Text: spec})
		shards = append(shards, map[string]any{
			"system_requirement_id": sr.ID, "repo_id": sr.RepoID, "spec_version": ver,
		})
	}
	// the shard list is the B4 node's output snapshot (spec §9.4 d).
	return map[string]any{"sharded": true, "specs": shards, "engine": engineUsed,
		"template": tplName, "template_version": tplVer}, nil
}

// renderSpec renders one spec document: template variables are built from the requirement-unit set
// (one shard = a single system requirement) + the exploration report; with an LLM available it runs the
// polish + evaluator-optimizer loop (PRD: used for B4 spec generation only). input is the requirement
// input digest of this document (the shard's system-requirement description).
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
	provider, terr := e.taskLLM(llm.FeatureSpec)
	if terr == nil && provider.Available() {
		if polished, err := provider.Complete(ctx,
			"你是资深工程师。基于模板草稿与探索报告写出可评审的微服务 spec。严格遵守模板的 SDD 章节结构（User Scenarios / Functional Requirements FR-编号 / Success Criteria SC-编号 / Assumptions），不得删减章节。",
			spec); err == nil && polished != "" {
			spec = polished
		}
		// evaluator-optimizer loop: generate -> self-review -> revise per comments, at most 2 rounds;
		// exits on review PASS or when the LLM is unavailable.
		for range 2 {
			critique, err := provider.Complete(ctx,
				"你是严格的架构评审。检查 spec 的完整性、与需求条目的一致性、可执行性。只输出问题列表；没有问题输出 PASS。",
				spec)
			if err != nil || critique == "" {
				break
			}
			if strings.Contains(strings.ToUpper(critique), "PASS") && len(critique) < 200 {
				break
			}
			revised, err := provider.Complete(ctx,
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

// buildUserStories: every requirement item -> an independently testable user story (P1..Pn).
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

// buildFRList: FR-001 numbering + MUST phrasing (NEEDS CLARIFICATION flags ambiguities).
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

// ---------- B5 Generate plan (SDD tasks-template: Phase organization + T numbering + US traceability) ----------

// b5Plan generates plans (spec §9.4 g): shard symmetrically with B4 — one plan per system requirement
// referencing that shard's latest spec, version incrementing within the shard. No system requirements =
// hard error (B4 already guarantees they exist; plans hang on shards only).
func (e *Engine) b5Plan(ctx context.Context, featureID, runID int64) (map[string]any, error) {
	feat, err := e.St.GetFeature(featureID)
	if err != nil {
		return nil, err
	}
	reqs, _ := e.St.ListRequirements(featureID)
	tplName, tplContent, tplVer, _ := e.templateFor(runID, "plan")
	srs, _ := e.St.ListSystemRequirements(featureID)
	if len(srs) == 0 {
		return nil, fmt.Errorf("feature %d has no system requirements: plans hang on shards only (B4 must run first)", featureID)
	}
	reqByID := map[int64]model.Requirement{}
	for _, r := range reqs {
		reqByID[r.ID] = r
	}

	plans := make([]map[string]any, 0, len(srs))
	// Engine routing (template-mgmt spec 2026-11-20 §D6): same all-or-nothing policy as
	// B4 — superpowers over every shard, any failure degrades the whole node.
	engine := e.St.RunEngineOf(runID, "plan")
	engineUsed := store.GenEngineTemplate
	if engine == store.GenEngineSuperpowers {
		specOf := func(sr model.SystemRequirement) string {
			spec, _, _, _ := e.St.LatestSpec(featureID, sr.ID)
			return spec
		}
		switch {
		case e.DocGen == nil:
			engineUsed = engineTemplateDegraded
			logx.Component(logx.ComponentWorkflow).Warn("[workflow] B5 superpowers engine configured but no generator wired; rendering templates")
		default:
			docs, reason := e.genShardDocs(ctx, "plan", srs, feat.Title, "", specOf)
			if docs == nil {
				engineUsed = engineTemplateDegraded
				logx.Component(logx.ComponentWorkflow).Warn("[workflow] B5 superpowers generation degraded to templates: " + reason)
			} else {
				engineUsed = store.GenEngineSuperpowers
				for _, sr := range srs {
					ver, err := e.St.SavePlan(featureID, sr.ID, docs[sr.ID])
					if err != nil {
						return nil, err
					}
					plans = append(plans, map[string]any{
						"system_requirement_id": sr.ID, "repo_id": sr.RepoID, "plan_version": ver,
					})
				}
				return map[string]any{"sharded": true, "plans": plans, "engine": engineUsed,
					"template": tplName, "template_version": tplVer}, nil
			}
		}
	}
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
	return map[string]any{"sharded": true, "plans": plans, "engine": engineUsed,
		"template": tplName, "template_version": tplVer}, nil
}

// renderPlan renders one plan document: Phase 1/2 shared infrastructure +
// Phase 3+ tasks organized by requirement unit (one shard = a single system requirement).
func (e *Engine) renderPlan(ctx context.Context, featureID int64, featureTitle string,
	reqs []model.Requirement, repoNames []string, spec string, specVer int, tplContent string) string {
	// Phase 1/2: Setup + Foundational (shared infrastructure)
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
	// Phase 3+: organized by user story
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
	// estimation: by T number
	var estimates strings.Builder
	for t := 1; t < tid; t++ {
		points := 1
		if t%3 == 0 {
			points = 2
		}
		fmt.Fprintf(&estimates, "- T%03d: %d 点\n", t, points)
	}

	plan := render(tplContent, map[string]string{
		"feature_title":      featureTitle,
		"feature_id":         fmt.Sprintf("%d", featureID),
		"date":               time.Now().Format("2006-01-02"),
		"spec_version":       fmt.Sprintf("%d", specVer),
		"summary":            firstLine(spec, "见 spec v"+fmt.Sprintf("%d", specVer)),
		"tech_language":      "Go 1.27（感知自仓库 go.mod / 探测结果）",
		"tech_dependencies":  strings.Join(repoNames, ", ") + "（微服务，gRPC/RabbitMQ 见物料图谱 CALLS 边）",
		"tech_storage":       "各服务独占数据库（A4 快照为准）",
		"tech_testing":       "平台内用例集（B6/A5）+ 服务单测",
		"tech_platform":      "Linux 容器（Jiade 演示环境）",
		"tech_project_type":  "微服务",
		"tech_performance":   "见 spec SC 指标（P99 延迟）",
		"tech_constraints":   "向后兼容；缓存一致性（Redis key 设计见 A4）",
		"tech_scale":         strings.Join(repoNames, " / ") + "，QPS 见 SC 指标",
		"source_tree":        strings.Join(repoNames, "/\n") + "/\n├── cmd/<svc>/main.go\n├── api/\n├── service/\n└── repo/",
		"structure_decision": "沿用各微服务现有 api → service → repo → domain 纵切分层",
		"complexity_rows":    "| - | - | - |",
		"tasks":              tasks.String(),
		"deps":               "- T001 → T002/T003/T004（Setup 先行）\n- 每个 US 的 T 编号连续，[P] 任务可并行\n- schema 变更先于代码变更",
		"estimates":          estimates.String(),
	})
	if provider, err := e.taskLLM(llm.FeaturePlan); err == nil && provider.Available() {
		if refined, err := provider.Complete(ctx,
			"你是开发组长。把 spec 拆成可执行 plan，严格遵守模板的 SDD 结构：Technical Context 九字段、Constitution Check、Phase 组织的任务（T 编号、[P] 可并行、[US-n] 追溯）。",
			plan); err == nil && refined != "" {
			plan = refined
		}
	}
	return plan
}

// ---------- B6 Generate test cases (into A5) ----------

// b6TestCases generates test cases (spec §9.4 e): emit cases per system-requirement shard; the TestCase
// carries system_requirement_id with RequirementID double-filled for tracing (RequirementID=0 when the
// shard has no corresponding item). No system requirements = hard error (B4 already guarantees they exist).
func (e *Engine) b6TestCases(ctx context.Context, featureID, runID int64) (map[string]any, error) {
	env := e.St.ProbeSummary()
	created := []int64{}
	// For the B6 rule fallback, prefer rendering via the testcase template (A6: template wiring, version from the run pin).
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
	if len(srs) == 0 {
		return nil, fmt.Errorf("feature %d has no system requirements: test cases hang on shards only (B4 must run first)", featureID)
	}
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

// b6Kinds: the three rule-fallback case types (Happy Path / Boundary / Error Path).
var b6Kinds = []struct{ title, given, when, expected, priority string }{
	{"Happy Path", "前置条件已满足，环境与依赖可用", "执行主流程的标准输入", "返回成功，数据落库正确", "P1"},
	{"Boundary", "构造临界值输入（空/最大/最小/并发）", "触发边界条件", "系统行为符合边界预期，无异常", "P2"},
	{"Error Path", "构造非法输入或依赖故障", "触发校验失败/依赖超时/DB 不可用", "返回明确错误码，不产生脏数据", "P2"},
}

// genCasesForSource generates cases for one requirement unit (a system-requirement shard): LLM first,
// rule fallback renders via the testcase template; usID is the User Story ordinal; reqID/srID are the double-filled
// trace fields (spec §9.4 e: reqID = source item, 0 = none when the shard is a purely technical requirement).
func (e *Engine) genCasesForSource(ctx context.Context, usID int, title, desc, env string,
	reqID, srID int64, testcaseTpl string, tplErr error) []model.TestCase {
	var cases []model.TestCase
	if provider, err := e.taskLLM(llm.FeatureTestcase); err == nil && provider.Available() {
		cases, _ = e.llmGenCases(ctx, provider, title, desc, env)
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
				Title:         fmt.Sprintf("[%s][US%d] %s — %s", k.priority, usID, title, k.title),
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

func (e *Engine) llmGenCases(ctx context.Context, provider llm.Provider, title, desc, env string) ([]model.TestCase, error) {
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
	raw, err := provider.Structured(ctx, "你是测试专家。按 SDD Acceptance Scenario 格式设计用例：preconditions 以 Given 开头，steps 以 When 开头，expected 以 Then 开头；标题带 [优先级][US 编号] 前缀；覆盖 Happy Path / Boundary / Error Path 三类。",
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

// ---------- B7 Acceptance: requirement x case coverage matrix ----------

// b7Acceptance: acceptance matrix (spec §9.4 f): the aggregation key is bySysReq[SystemRequirementID],
// the matrix's primary rows = system requirements (grouped by repo), summarized up to the requirement
// level. No system requirements = hard error (B4 already guarantees they exist).
func (e *Engine) b7Acceptance(ctx context.Context, featureID int64) (map[string]any, error) {
	reqs, err := e.St.ListRequirements(featureID)
	if err != nil {
		return nil, err
	}
	cases, _ := e.St.ListTestCases(featureID, 0)
	srs, _ := e.St.ListSystemRequirements(featureID)
	if len(srs) == 0 {
		return nil, fmt.Errorf("feature %d has no system requirements: acceptance hangs on shards only (B4 must run first)", featureID)
	}

	var sb strings.Builder
	uncovered := 0
	bySysReq := map[int64][]model.TestCase{}
	for _, c := range cases {
		if c.SystemRequirementID > 0 {
			bySysReq[c.SystemRequirementID] = append(bySysReq[c.SystemRequirementID], c)
		}
	}
	sb.WriteString("# 验收报告：系统需求 × 用例矩阵\n\n")
	// primary rows = system requirements, grouped by repo (spec §9.8: shard reports are grouped by repo)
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
	// summarize up to the requirement level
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
	fmt.Fprintf(&sb, "\n未覆盖系统需求数：%d\n", uncovered)
	report := sb.String()
	if provider, err := e.taskLLM(llm.FeatureTestcase); err == nil && provider.Available() {
		if summarized, err := provider.Complete(ctx,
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

// writeCaseLines emits the execution-result lines of a case group (matrix body rows, shared by both aggregations).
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

// ---------- B8 Release record (into A10) ----------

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
	// Changes follow requirement items + FR/US traceability (SDD release structure)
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
	// Structured fields render separately, so edits never leave stale placeholders in the note.
	tplContent = strings.TrimSuffix(tplContent, (model.Release{}).ChecklistMarkdown())
	version := fmt.Sprintf("v0.1.%d", time.Now().Unix()%100000)
	checklist := make(model.ReleaseChecklist, len(model.ReleaseKeys))
	for _, key := range model.ReleaseKeys {
		checklist[key] = model.ReleaseItem{}
	}
	checklist["version"] = model.ReleaseItem{Text: version}
	checklist["scope"] = model.ReleaseItem{Text: feat.Title}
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
			"rollback_note": "见发布清单 / See deployment checklist",
		}),
		Checklist:   checklist,
		Status:      "draft",
		PayloadJSON: mustJSONStr(payload),
	}
	if provider, err := e.taskLLM(llm.FeatureRelease); err == nil && provider.Available() {
		if rn, err := provider.Complete(ctx, "你是运维。基于验收信息写 release note 与回滚说明。",
			note+"\n\n回滚要求：可执行、分步骤。"); err == nil && rn != "" {
			rel.ReleaseNote = rn
		}
	}
	if err := e.St.CreateRelease(rel); err != nil {
		return nil, err
	}
	return map[string]any{"release_id": rel.ID, "version": version,
		"template": tplName, "template_version": tplVer}, nil
}

// ---------- Knowledge archive (B4 freeze / B8 release, knowledge-archive spec §4.2) ----------

// contentChecksum is the archive dedupe key material: hex(sha256(content)), computed caller-side
// per the store contract (SaveKnowledgeRecord never derives it).
func contentChecksum(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// archiveFinalSpecs writes one immutable final_spec knowledge record per shard: the latest finalized
// version of every system-requirement shard. SourceID is the shard identity (system_requirement_id)
// and the title carries the feature title and finalized version for the archive timeline. Re-finalizing
// unchanged content dedupes on (source_type, source_id, checksum) inside SaveKnowledgeRecord.
// Per-row failures are collected so one bad shard cannot drop the others; the caller logs the joined
// error without blocking the gate.
func (e *Engine) archiveFinalSpecs(featureID int64) error {
	feat, err := e.St.GetFeature(featureID)
	if err != nil {
		return fmt.Errorf("get feature %d: %w", featureID, err)
	}
	shards, err := e.St.LatestFinalSpecShards(featureID)
	if err != nil {
		return fmt.Errorf("latest final shards: %w", err)
	}
	var errs []error
	for _, sh := range shards {
		srcID := sh.SystemRequirementID
		rec := &model.KnowledgeRecord{
			SourceType:  "final_spec",
			SourceID:    srcID,
			FeatureID:   featureID,
			Title:       fmt.Sprintf("[%s] spec 定稿 v%d", feat.Title, sh.Version),
			Content:     sh.Content,
			Checksum:    contentChecksum(sh.Content),
			EmbedderVer: e.St.EmbedderVersion(),
		}
		if err := e.saveAndIndexKnowledge(rec); err != nil {
			errs = append(errs, fmt.Errorf("shard %d: %w", srcID, err))
		}
	}
	return errors.Join(errs...)
}

// archiveReleasePkg writes the release package as an immutable release_pkg knowledge record:
// content = release note + rollback note + case-execution summary, SourceID = release ID, so the
// published bundle stays retrievable after the feature's row history changes. Same warn-only
// contract as archiveFrozenSpecs.
func (e *Engine) archiveReleasePkg(rel *model.Release) error {
	feat, err := e.St.GetFeature(rel.FeatureID)
	if err != nil {
		return fmt.Errorf("get feature %d: %w", rel.FeatureID, err)
	}
	cases, err := e.St.ListTestCases(rel.FeatureID, 0)
	if err != nil {
		return err
	}
	var caseLines strings.Builder
	writeCaseLines(&caseLines, cases)
	counts := map[string]int{}
	for _, c := range cases {
		counts[c.Result]++
	}
	content := rel.ReleaseNote + "\n\n" + rel.ChecklistMarkdown() + "\n\n## 用例执行\n" +
		fmt.Sprintf("- 通过 %d\n- 失败 %d\n", counts["pass"], counts["fail"]) + caseLines.String()
	rec := &model.KnowledgeRecord{
		SourceType:  "release_pkg",
		SourceID:    rel.ID,
		FeatureID:   rel.FeatureID,
		Title:       fmt.Sprintf("[%s] 发布 %s", feat.Title, rel.Version),
		Content:     content,
		Checksum:    contentChecksum(content),
		EmbedderVer: e.St.EmbedderVersion(),
	}
	return e.saveAndIndexKnowledge(rec)
}

// saveAndIndexKnowledge persists one record (idempotent on the dedupe triple) and, only when a new
// row was created, writes it into the vector index; a failed index write leaves indexed_at NULL so
// the compensation sweep retries it.
func (e *Engine) saveAndIndexKnowledge(rec *model.KnowledgeRecord) error {
	created, err := e.St.SaveKnowledgeRecord(rec)
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	return e.St.IndexKnowledgeRecord(rec)
}

// ---------- Utilities ----------

var scenarioRe = regexp.MustCompile(`(?m)- \*\*(Given|When|Then)\*\*\s*(.+)$`)

// extractScenario extracts the Given/When/Then triple from testcase-template output.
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
