// agent_test.go：Task 9 感知 agent 离线全链测试——scriptedModel 双打（仿
// langchain-golang examples/mcp-tools），MCP 工具经 partners/mcp InProcess
// 连 server 内嵌的同一 *mcpserver.MCPServer 实例（同一实例双面：写工具与
// HTTP /mcp 面共享 handler）。外部测试包（perception_test）以绕开
// server → perception 的接线依赖环。
package perception_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	coretools "github.com/projanvil/langchain-golang/core/tools"

	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/server"
	"sentia/internal/store"
)

// scriptedModel：离线 ChatModel 双打，BindTools 自返回（ToolCalling 能力
// 申报为 true）。响应序列逐次弹出，耗尽即报错。
type scriptedModel struct {
	mu        sync.Mutex
	responses []messages.Message
	idx       int
}

func (m *scriptedModel) Invoke(_ context.Context, _ []messages.Message, _ ...runnables.Option) (messages.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.idx >= len(m.responses) {
		return messages.Message{}, errors.New("scriptedModel: no more responses")
	}
	resp := m.responses[m.idx]
	m.idx++
	return resp, nil
}

func (m *scriptedModel) Batch(ctx context.Context, inputs [][]messages.Message, opts ...runnables.Option) ([]messages.Message, error) {
	out := make([]messages.Message, len(inputs))
	for i, in := range inputs {
		var err error
		out[i], err = m.Invoke(ctx, in, opts...)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (m *scriptedModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	resp, err := m.Invoke(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return runnables.NewSliceStream([]messages.Message{resp}), nil
}

func (m *scriptedModel) InputSchema() schema.Schema { return schema.Object(map[string]schema.Schema{}) }
func (m *scriptedModel) OutputSchema() schema.Schema {
	return schema.Object(map[string]schema.Schema{})
}
func (m *scriptedModel) BindTools(_ []coretools.Tool) (language.ChatModel, error) {
	return m, nil
}

func (m *scriptedModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{ToolCalling: true}
}

// scriptToolCall 构造一轮"模型请求调工具"的响应。
func scriptToolCall(id, name string, args map[string]any) messages.Message {
	return messages.Message{
		Role:      messages.RoleAI,
		ToolCalls: []messages.ToolCall{{ID: id, Name: name, Args: args}},
	}
}

// openPerceptionStore 建临时库（OpenPlain；vec0 在测试二进制不可用）。
func openPerceptionStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenPlain(t.TempDir()+"/perception.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// newDeps 组装 Deps：MCP server 取 server.Server 内嵌实例（与 HTTP /mcp
// 面同一对象），模型注入 scriptedModel，Principal 注入系统主体（进程内
// 写侧 entity:write 判定，规格 §5.1——server.Run 接线同款）。
func newDeps(t *testing.T, st *store.Store, m language.ChatModel) perception.Deps {
	t.Helper()
	srv := &server.Server{St: st, DataDir: t.TempDir()}
	return perception.Deps{
		St:        st,
		MCPServer: srv.MCPServer(),
		Principal: store.SystemPrincipal(),
		NewModel: func() (language.ChatModel, error) {
			return m, nil
		},
	}
}

// perceptionRepo 建项目 + repo（写侧工具校验 repo 存在与项目叠加，须真实行）。
func perceptionRepo(t *testing.T, st *store.Store) int64 {
	t.Helper()
	p := &model.Project{Name: "perception-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "perception-svc", URL: t.TempDir()}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// countAuditEvents 数 entity_type=perception + 指定 action 的审计事件。
func countAuditEvents(t *testing.T, st *store.Store, taskID int64, action string) int {
	t.Helper()
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "perception", EntityID: taskID})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range logs {
		if l.Action == action {
			n++
		}
	}
	return n
}

// TestRunPerceptionDraftAndEvents 全链：脚本 [list_files] → [read_file] →
// [design_upsert_draft] → [finish]。断言草稿入库（status=draft source=ai）、
// 3 次工具调用事件 + ≥3 次模型调用事件 + 1 次 done 事件、写工具经同一 MCP
// 实例留下 mcp.tool 审计。Deps 注入系统主体（server.Run 接线同款）——写
// 工具 entity:write 判定经 InProcess ctx 透传放行。
func TestRunPerceptionDraftAndEvents(t *testing.T) {
	st := openPerceptionStore(t)
	repoID := perceptionRepo(t, st)
	m := &scriptedModel{responses: []messages.Message{
		scriptToolCall("c1", "sentia_sentia_repo_list_files", map[string]any{"repo_id": repoID}),
		scriptToolCall("c2", "sentia_sentia_repo_read_file", map[string]any{"repo_id": repoID, "path": "main.go"}),
		scriptToolCall("c3", "sentia_sentia_design_upsert_draft", map[string]any{
			"kind":        "enum",
			"repo_id":     repoID,
			"code":        "OrderStatus",
			"name":        "订单状态",
			"description": "订单状态枚举",
			"values_json": `[{"value":0,"label":"待支付"},{"value":1,"label":"已支付"}]`,
		}),
		messages.AI("感知完成：产出 1 个枚举设计草稿（OrderStatus）。"),
	}}
	task := &model.PerceptionTask{ID: 7, RepoID: repoID, Kinds: "enum"}

	if err := perception.RunPerception(context.Background(), task, newDeps(t, st, m)); err != nil {
		t.Fatalf("RunPerception: %v", err)
	}

	// 草稿入库：status=draft、source=ai、内容来自工具参数。
	list, err := st.ListDesigns(store.DesignKindEnum, repoID)
	if err != nil {
		t.Fatal(err)
	}
	rows := list.([]model.EnumDesign)
	if len(rows) != 1 {
		t.Fatalf("应落 1 条枚举草稿, got %d", len(rows))
	}
	r := rows[0]
	if r.Status != "draft" || r.Source != "ai" {
		t.Fatalf("草稿应 status=draft source=ai, got %q/%q", r.Status, r.Source)
	}
	if r.Code != "OrderStatus" || r.Name != "订单状态" || !strings.Contains(r.ValuesJSON, "待支付") {
		t.Fatalf("草稿内容不符: %+v", r)
	}

	// 事件表（entity_type=perception）：3 次工具调用、≥3 次模型调用、1 次收尾。
	if n := countAuditEvents(t, st, 7, "perception.tool_call"); n != 3 {
		t.Errorf("工具调用事件应 3 条, got %d", n)
	}
	if n := countAuditEvents(t, st, 7, "perception.model_call"); n < 3 {
		t.Errorf("模型调用事件应 ≥3 条, got %d", n)
	}
	if n := countAuditEvents(t, st, 7, "perception.done"); n != 1 {
		t.Errorf("done 事件应 1 条, got %d", n)
	}

	// 同一 MCP 实例双面：写工具调用也落 mcp.tool 审计（HTTP 面同款路径）。
	mcpLogs, err := st.ListAudit(store.AuditFilter{EntityType: "repo", EntityID: repoID})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range mcpLogs {
		if l.Action == "mcp.tool" && strings.Contains(l.Detail, "sentia_design_upsert_draft") {
			found = true
		}
	}
	if !found {
		t.Errorf("写工具应经 MCP 实例留下 mcp.tool 审计: %+v", mcpLogs)
	}
}

// TestRunPerceptionWriteRequiresPrincipal fail-closed：Deps 未注入 Principal
// （= 无显式授权主体）时写工具拒绝（工具级错误，任务本身不失败——模型收
// 到错误结果继续收尾），草稿不落库。
func TestRunPerceptionWriteRequiresPrincipal(t *testing.T) {
	st := openPerceptionStore(t)
	repoID := perceptionRepo(t, st)
	m := &scriptedModel{responses: []messages.Message{
		scriptToolCall("c1", "sentia_sentia_design_upsert_draft", map[string]any{
			"kind":    "enum",
			"repo_id": repoID,
			"code":    "NoPrincipal",
			"name":    "无主体枚举",
		}),
		messages.AI("写工具被拒，感知结束。"),
	}}
	task := &model.PerceptionTask{ID: 11, RepoID: repoID, Kinds: "enum"}

	deps := newDeps(t, st, m)
	deps.Principal = nil
	if err := perception.RunPerception(context.Background(), task, deps); err != nil {
		t.Fatalf("无主体时任务不应失败（写工具拒绝≠任务失败）: %v", err)
	}
	if list, err := st.ListDesigns(store.DesignKindEnum, repoID); err == nil && len(list.([]model.EnumDesign)) != 0 {
		t.Fatalf("无主体时不应落草稿: %+v", list)
	}
}

// TestRunPerceptionRecursionLimit 永不收敛的脚本：递归上限内报错返回，
// 不崩溃、不留半截状态（草稿不落库）。
func TestRunPerceptionRecursionLimit(t *testing.T) {
	st := openPerceptionStore(t)
	loop := make([]messages.Message, 0, 10)
	for i := range 10 {
		loop = append(loop, scriptToolCall("c"+strconv.Itoa(i), "sentia_sentia_repo_list_files", map[string]any{"repo_id": 42}))
	}
	deps := newDeps(t, st, &scriptedModel{responses: loop})
	deps.RecursionLimit = 4
	task := &model.PerceptionTask{ID: 8, RepoID: 42, Kinds: "enum"}

	err := perception.RunPerception(context.Background(), task, deps)
	if err == nil {
		t.Fatal("超限序列应报错, got nil")
	}
	if list, err := st.ListDesigns(store.DesignKindEnum, 42); err == nil && len(list.([]model.EnumDesign)) != 0 {
		t.Errorf("超限失败不应落草稿: %+v", list)
	}
}

// TestRunPerceptionModelUnavailable LLM 未配置/构造失败：任务内立刻报错
// （不降级）。断码化（规格 §6.3）：模型构造错误经 RunPerception %w 包裹
// 透传——errors.Is 校验包裹链，替代 err.Error() 文本断言。
func TestRunPerceptionModelUnavailable(t *testing.T) {
	st := openPerceptionStore(t)
	srv := &server.Server{St: st, DataDir: t.TempDir()}
	modelErr := errors.New("llm model unavailable")
	deps := perception.Deps{
		St:        st,
		MCPServer: srv.MCPServer(),
		NewModel: func() (language.ChatModel, error) {
			return nil, modelErr
		},
	}
	err := perception.RunPerception(context.Background(), &model.PerceptionTask{ID: 9, RepoID: 42, Kinds: "enum"}, deps)
	if err == nil || !errors.Is(err, modelErr) {
		t.Fatalf("模型不可用应报错(包裹模型构造错误), got %v", err)
	}
}
