// agent.go: the Task 9 perception agent — assembled with langchain-golang CreateReactAgent:
// partners/mcp InProcess connects to the same *mcpserver.MCPServer instance embedded in the server
// (one instance, two surfaces: tool registrations are shared with the HTTP /mcp surface); the event middleware records model/
// tool calls; design drafts are persisted by the model via the sentia_design_upsert_draft write tool
// (source=ai; human confirmation goes through the Task 6 REST). LLM construction failure -> immediate task error,
// no degradation (the consumer marks failed; the handler does not intercept).
package perception

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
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

	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

// mcpServerKey is the server key of the MCPConfig: tool-name namespace {key}_{tool}
// (partners/mcp LoadTools rule) -> sentia_sentia_*.
const mcpServerKey = "sentia"

// defaultRecursionLimit is the default recursion cap of one perception round (25, same as langgraph).
const defaultRecursionLimit = 25

// Deps are the perception agent's runtime dependencies (injected by server startup wiring; tests inject a scriptedModel).
type Deps struct {
	St        *store.Store
	MCPServer *server.MCPServer // the Task 2 embedded instance (the same object via server.MCPServer())
	// Principal: the in-process write-side principal (spec §5.1: write tools require entity:write).
	// server.Run wiring injects store.SystemPrincipal(); RunPerception puts it into the tool ctx at the
	// InProcess connection point; write tools authorize by it. nil -> write tools deny
	// (fail-closed — never allow in the "no principal" case).
	Principal *model.User
	// NewModel builds the ChatModel (called fresh per task — settings-page changes take effect immediately);
	// an error -> task failed (missing function-calling support also surfaces here, no degradation).
	NewModel func() (language.ChatModel, error)
	// OnEvent optionally streams model/tool-call progress to the governed run that
	// supervises this perception task (Execution Overview). It doubles as the
	// idle-timeout heartbeat: every model/tool call refreshes last_progress_at.
	// Nil is the zero-configuration default for unit tests and unwired callers.
	OnEvent func(channel, message string, data map[string]any)
	// RecursionLimit <=0 takes defaultRecursionLimit.
	RecursionLimit int
}

// NewChatModelForFeature builds an OpenAI-compatible ChatModel from the provider
// registry for one product function. A missing provider returns an error so the
// caller can fail or degrade deliberately; llm.mask still applies outbound.
func NewChatModelForFeature(st *store.Store, featureID string) (language.ChatModel, error) {
	rec, err := llm.ResolveProviderRecord(st, featureID)
	if err != nil {
		return nil, err
	}
	return chatModelFromRecord(st, rec), nil
}

// NewChatModelForFeatureWithFallback resolves a ChatModel from the registry
// first, and falls back to SENTIA_LLM_* env vars when no provider is registered.
func NewChatModelForFeatureWithFallback(st *store.Store, featureID string, fallback llm.Provider) (language.ChatModel, error) {
	cm, registryErr := NewChatModelForFeature(st, featureID)
	if registryErr == nil {
		return cm, nil
	}
	if fallback != nil && fallback.Available() {
		base := os.Getenv("SENTIA_LLM_BASE")
		model := os.Getenv("SENTIA_LLM_MODEL")
		if model == "" {
			model = "gpt-4o-mini"
		}
		rec := llm.ProviderRecord{
			BaseURL: strings.TrimRight(base, "/"),
			Key:     os.Getenv("SENTIA_LLM_KEY"),
			Model:   model,
		}
		return chatModelFromRecord(st, rec), nil
	}
	return nil, registryErr
}

// NewChatModelForProvider builds an OpenAI-compatible ChatModel from one
// explicitly configured provider id.
func NewChatModelForProvider(st *store.Store, providerID string) (language.ChatModel, error) {
	rec, err := llm.ResolveProviderRecordByID(st, providerID)
	if err != nil {
		return nil, err
	}
	return chatModelFromRecord(st, rec), nil
}

func chatModelFromRecord(st *store.Store, rec llm.ProviderRecord) language.ChatModel {
	cm := openai.NewChatModel(
		modelconfig.WithBaseURL(rec.BaseURL),
		modelconfig.WithAPIKey(rec.Key),
		modelconfig.WithModel(rec.Model),
		modelconfig.WithTimeout(120*time.Second), // timeout consistent with the homegrown OpenAI client
	).WithChatCompletions()
	return llm.MaskChatModel(st, cm)
}

// RunPerception assembles and runs one perception-agent round: discover tools over InProcess against the same MCP instance,
// template-center Kind=perception default template (built-in fallback when unseeded) + runtime blocks as the system
// prompt; the event middleware records calls. Returns the summary result JSON (task/repo/kinds ids,
// model/tool call counts, and Task 11's "drafts":{kind:[ids]} — the draft ids attributed by
// design_upsert_draft tool results); the consumer (StartConsumer) persists it into
// perception_tasks.result on success. Errors return ("", err) and are persisted by the consumer as
// task failed + the error message as result. When deps.Principal is non-nil it is injected into the
// tool ctx at the connection point — write tools (entity:write) decide by it; without injection
// they deny (fail-closed).
func RunPerception(ctx context.Context, task *model.PerceptionTask, deps Deps) (string, error) {
	if deps.NewModel == nil {
		return "", errors.New("perception: NewModel not injected")
	}
	chatModel, err := deps.NewModel()
	if err != nil {
		return "", fmt.Errorf("perception task %d failed to start: %w", task.ID, err)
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
		return "", fmt.Errorf("MCP InProcess connection failed: %w", err)
	}
	defer func() { _ = adapter.Close() }()
	tools, err := adapter.LoadTools(ctx)
	if err != nil {
		return "", fmt.Errorf("MCP tool discovery failed: %w", err)
	}

	rec := newEventRecorder(deps.St, task.ID)
	rec.onEvent = deps.OnEvent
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
		return "", fmt.Errorf("CreateReactAgent assembly failed (model must support function calling): %w", err)
	}
	if _, err := agent.Invoke(ctx, []messages.Message{messages.Human("请开始感知。")}); err != nil {
		return "", fmt.Errorf("perception agent execution failed: %w", err)
	}

	mc, tc, drafts := rec.snapshot()
	summary, _ := json.Marshal(map[string]any{
		"task_id": task.ID, "repo_id": task.RepoID, "kinds": task.Kinds,
		"model_calls": mc, "tool_calls": tc,
		"drafts": drafts,
	})
	deps.St.Audit(0, "perception", EventDone, "perception", task.ID, string(summary))
	return string(summary), nil
}

// systemPrompt assembles the system prompt: the template center's Kind=perception default template (built-in
// fallback when unseeded) + runtime blocks (repo, target kinds, the actually available tool inventory — real
// call names including namespace prefixes).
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
