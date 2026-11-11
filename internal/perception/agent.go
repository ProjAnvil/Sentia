// agent.go：Task 9 感知 agent——langchain-golang CreateReactAgent 组装：
// partners/mcp InProcess 连 server 内嵌的同一 *mcpserver.MCPServer 实例
// （同一实例双面：工具注册与 HTTP /mcp 面共享），事件 middleware 记模型/
// 工具调用，设计草稿由模型经 sentia_design_upsert_draft 写工具落库
// （source=ai，人工确认走 Task 6 REST）。LLM 构造失败 → 任务内立刻报错
// 不降级（消费者落 failed，handler 不拦截）。
package perception

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/server"
	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/modelconfig"
	coretools "github.com/projanvil/langchain-golang/core/tools"
	"github.com/projanvil/langchain-golang/langchain/agents"
	"github.com/projanvil/langchain-golang/langgraph/prebuilt"
	langchainmcp "github.com/projanvil/langchain-golang/partners/mcp"
	"github.com/projanvil/langchain-golang/partners/openai"

	"sentia/internal/model"
	"sentia/internal/store"
)

// mcpServerKey 是 MCPConfig 的 server 键：工具名命名空间 {key}_{tool}
// （partners/mcp LoadTools 规则）→ sentia_sentia_*。
const mcpServerKey = "sentia"

// defaultRecursionLimit 感知一轮的递归上限缺省（langgraph 同款 25）。
const defaultRecursionLimit = 25

// Deps 感知 agent 运行依赖（server 启动接线注入；测试注入 scriptedModel）。
type Deps struct {
	St        *store.Store
	MCPServer *server.MCPServer // Task 2 内嵌实例（经 server.MCPServer() 取同一对象）
	// Principal 进程内写侧主体（规格 §5.1：写工具要求 entity:write）：
	// server.Run 接线注入 store.SystemPrincipal()，RunPerception 在 InProcess
	// 连接点把它塞进 tool ctx；写工具据此放行。nil → 写工具拒绝
	// （fail-closed，不得在「无主体」时放行）。
	Principal *model.User
	// NewModel 构造 ChatModel（每次任务现调——设置页改完即生效）；
	// 返回错误 → 任务 failed（不支持 function calling 亦在此暴露，不降级）。
	NewModel func() (language.ChatModel, error)
	// RecursionLimit <=0 取 defaultRecursionLimit。
	RecursionLimit int
}

// NewChatModel 从 Settings 构造 langchain-golang 的 OpenAI 兼容 ChatModel
// （Chat Completions API；llm.base/llm.model 直读，llm.key 走 GetSetting 的
// vault 解密）。llm.base 未配置 → 明确报错（感知任务随即 failed）。
func NewChatModel(st *store.Store) (language.ChatModel, error) {
	base := strings.TrimRight(st.GetSetting("llm.base"), "/")
	if base == "" {
		return nil, errors.New("LLM not configured (llm.base is empty on the settings page), cannot run perception task")
	}
	name := st.GetSetting("llm.model")
	if name == "" {
		name = "gpt-4o-mini" // 与 internal/llm Dynamic 缺省一致
	}
	return openai.NewChatModel(
		modelconfig.WithBaseURL(base),
		modelconfig.WithAPIKey(st.GetSetting("llm.key")),
		modelconfig.WithModel(name),
		modelconfig.WithTimeout(120*time.Second), // 与自研 openAI client 超时一致
	).WithChatCompletions(), nil
}

// RunPerception 组装并跑一轮感知 agent：InProcess 连同一 MCP 实例发现工具、
// 模板中心 Kind=perception 默认模板（缺 seed 兜底）+ 运行时块作 system
// prompt、事件 middleware 记调用。错误由消费者（StartConsumer）落任务
// failed + result。deps.Principal 非 nil 时在连接点注入 tool ctx——写工具
// （entity:write）据它判定；不注入则写工具拒绝（fail-closed）。
func RunPerception(ctx context.Context, task *model.PerceptionTask, deps Deps) error {
	if deps.NewModel == nil {
		return errors.New("perception: NewModel not injected")
	}
	chatModel, err := deps.NewModel()
	if err != nil {
		return fmt.Errorf("perception task %d failed to start: %w", task.ID, err)
	}
	if deps.Principal != nil {
		ctx = store.WithMCPPrincipal(ctx, deps.Principal)
	}
	adapter, err := langchainmcp.New(ctx, langchainmcp.MCPConfig{
		Servers: map[string]langchainmcp.Server{
			mcpServerKey: &langchainmcp.InProcessServer{Server: deps.MCPServer},
		},
	})
	if err != nil {
		return fmt.Errorf("MCP InProcess connection failed: %w", err)
	}
	defer func() { _ = adapter.Close() }()
	tools, err := adapter.LoadTools(ctx)
	if err != nil {
		return fmt.Errorf("MCP tool discovery failed: %w", err)
	}

	rec := newEventRecorder(deps.St, task.ID)
	limit := deps.RecursionLimit
	if limit <= 0 {
		limit = defaultRecursionLimit
	}
	agent, err := prebuilt.CreateReactAgent(chatModel, tools,
		agents.WithAgentSystemPrompt(systemPrompt(deps.St, task, tools)),
		agents.WithAgentMiddleware(rec),
		agents.WithAgentRecursionLimit(limit),
	)
	if err != nil {
		return fmt.Errorf("CreateReactAgent assembly failed (model must support function calling): %w", err)
	}
	if _, err := agent.Invoke(ctx, []messages.Message{messages.Human("请开始感知。")}); err != nil {
		return fmt.Errorf("perception agent execution failed: %w", err)
	}

	mc, tc := rec.snapshot()
	summary, _ := json.Marshal(map[string]any{
		"task_id": task.ID, "repo_id": task.RepoID, "kinds": task.Kinds,
		"model_calls": mc, "tool_calls": tc,
	})
	deps.St.Audit(0, "perception", EventDone, "perception", task.ID, string(summary))
	return nil
}

// systemPrompt 组装 system 提示：模板中心 Kind=perception 默认模板（未 seed
// 时用内置兜底）+ 运行时块（repo、目标 kinds、实际可用工具清单——含命名空间
// 前缀的真实调用名）。
func systemPrompt(st *store.Store, task *model.PerceptionTask, tools []coretools.Tool) string {
	body := store.SDDPerceptionTemplate
	if _, content, _, err := st.DefaultTemplate("perception"); err == nil && content != "" {
		body = content
	}
	repoName := "未知仓库"
	if repo, err := st.GetRepo(task.RepoID); err == nil {
		repoName = repo.Name
	}
	var b strings.Builder
	b.WriteString(body)
	b.WriteString("\n\n## 本次任务\n")
	fmt.Fprintf(&b, "- 仓库：%s（repo_id=%d）\n", repoName, task.RepoID)
	fmt.Fprintf(&b, "- 感知类型：%s\n", task.Kinds)
	b.WriteString("\n## 实际可用工具（名称即调用名，含命名空间前缀）\n")
	for _, t := range tools {
		fmt.Fprintf(&b, "- %s — %s\n", t.Name(), t.Description())
	}
	b.WriteString("\n开始前可先调 sentia_sentia_design_list_drafts 查看已有草稿避免重复；完成后直接给出总结，不再调用工具。\n")
	return b.String()
}
