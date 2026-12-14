// Package chatbot implements the layer-D RAG assistant for everyone.
// Flow: intent -> retrieval (RBAC-filtered) -> group-tailored system prompt -> budget trimming -> streaming answer + citations.
// Degradation (D6): without an LLM it returns the retrieved chunk list; intent uses rules.
package chatbot

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sentia/internal/textutil"
	"strings"

	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/agenttools"
	"sentia/internal/graph"
	"sentia/internal/kb"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

const (
	ContextBudgetChars  = 6000 // total character budget for prompt assembly (Porto _trim_to_budget pattern)
	CompactionThreshold = 20   // message count threshold that triggers compaction (D5)
	RetrievalTopK       = 6
)

type Bot struct {
	St  *store.Store
	LLM llm.Provider
	G   *graph.Graph
	// KickRun starts a freshly created workflow run (wired from the server's engine;
	// nil = no-op, tests leave it nil).
	KickRun func(ctx context.Context, runID int64) error
	// NewModel overrides the settings-page ChatModel construction (tests inject a
	// scripted model; nil = perception.NewChatModel).
	NewModel func() (language.ChatModel, error)
	// KB is the process-wide retrieval seam wired at startup (nil in tests that
	// do not exercise kbcli_search). buildRunner projects it into tool Deps.
	KB agenttools.KBSearcher
	// turn carries the per-request context copied by ForTurn; it is never stored
	// on the shared Bot, so concurrent chat turns cannot overwrite each other.
	turn TurnContext
}

// TurnContext is the per-request retrieval context of one agent turn.
type TurnContext struct {
	ProjectID   int64
	StorageRoot string
	SCVHome     string
	Language    string
}

// ForTurn returns a shallow copy of the bot bound to one chat request. The
// shared instance is untouched, so request-scoped project/locale values stay
// private to this turn.
func (b *Bot) ForTurn(tc TurnContext) *Bot {
	copyBot := *b
	copyBot.turn = tc
	return &copyBot
}

func New(st *store.Store, p llm.Provider, g *graph.Graph) *Bot {
	return &Bot{St: st, LLM: p, G: g}
}

// Answer is the non-streaming result of one Q&A (the degraded no-LLM path lands here too).
type Answer struct {
	Text      string             `json:"text"`
	Citations []model.Citation   `json:"citations"`
	Impacts   []graph.ImpactItem `json:"impacts"`  // impact surface (graph traversal, G1)
	Degraded  bool               `json:"degraded"` // true = a retrieved chunk list is returned
	Intent    string             `json:"intent"`
	// Confirmation is set when the agent turn paused on the HITL interrupt: the
	// ConfirmCard payload (thread + pending actions). The turn resumes via
	// ResumeAgentTurn with the user's decision.
	Confirmation *ConfirmPayload `json:"confirmation,omitempty"`
	// ToolEvents replays the turn's persisted event log (tool_start / tool_end /
	// confirmation_request) for the history view.
	ToolEvents []map[string]any `json:"tool_events,omitempty"`
}

// GroupPrompts tailors the answering persona per group (D2 two-layer tailoring, part 1: system-prompt role definition).
// Keys are the English group names (i18n DR3 baseline; migrateI18nBackfill rewrote
// legacy zh active_group values) — the pre-cleanup map mixed zh keys for three groups
// with English keys for two, so product/development/testing personas never matched.
var GroupPrompts = map[string]string{
	"product":     "你是研发平台的问答助手。用户来自产品组。回答侧重需求覆盖、验收标准、feature 进度。",
	"development": "你是研发平台的问答助手。用户来自开发组。回答侧重 spec、接口定义、DB schema、DDL diff、影响面。",
	"testing":     "你是研发平台的问答助手。用户来自测试组。回答侧重用例覆盖、边界条件、历史缺陷。",
	"operations":  "你是研发平台的问答助手。用户来自运维组。回答侧重发布单、变更记录、回滚、机器环境。",
	"architect":   "你是研发平台的问答助手。用户来自架构组。回答侧重跨服务影响、依赖关系、技术债、变更串联审计。",
}

// GroupBoostTypes: per-group retrieval emphasis boosts (D2 two-layer tailoring, part 2).
var GroupBoostTypes = map[string][]string{
	"product":     {"feature", "requirement", "acceptance"},
	"development": {"spec", "api", "redis_key", "kb"},
	"testing":     {"testcase", "acceptance"},
	"operations":  {"release", "probe"},
	"architect":   {"exploration", "spec", "api"},
}

func groupPrompt(group string) string {
	if p, ok := GroupPrompts[group]; ok {
		return p
	}
	return "你是研发平台的问答助手。回答基于平台内物料，附引用来源。"
}

// smallTalkPunct strips punctuation, whitespace and symbols so "Hello!",
// "你好呀" and "How are you?" share one canonical phrase with their bare forms.
var smallTalkPunct = regexp.MustCompile(`[\s\p{P}\p{S}]+`)

// smallTalk holds greetings and social replies that must not trigger retrieval.
// A greeting with a real question ("你好，接口进展？") is intentionally absent:
// normalization keeps the whole sentence, so it still reaches KB evidence.
var smallTalk = map[string]bool{
	"hi": true, "hello": true, "hey": true, "howareyou": true,
	"goodmorning": true, "goodafternoon": true, "goodevening": true,
	"thanks": true, "thankyou": true, "bye": true, "goodbye": true,
	"你好": true, "您好": true, "你好呀": true, "你好啊": true, "嗨": true, "哈喽": true,
	"早上好": true, "下午好": true, "晚上好": true, "再见": true, "拜拜": true,
	"谢谢": true, "谢谢你": true, "辛苦了": true,
}

// RequiresRetrieval reports whether a question should consult material evidence.
// It gates both the handler's pre-turn citations event and the agent prompt's
// material context, so small talk cannot borrow citations from an unrelated KB hit.
func RequiresRetrieval(q string) bool {
	normalized := strings.ToLower(smallTalkPunct.ReplaceAllString(strings.TrimSpace(q), ""))
	return !smallTalk[normalized]
}

// Intent detection: rules (D6). Even with an LLM available it only amplifies quality; the rules guarantee availability.
func (b *Bot) intent(q string) string {
	rules := []struct {
		name string
		kws  []string
	}{
		{"impact_lookup", []string{"影响", "关联", "依赖", "改了", "改动", "涉及"}}, // top priority: impact questions mentioning the API keyword
		{"feature_progress", []string{"进展", "进度", "状态", "做到", "什么程度"}},
		{"api_lookup", []string{"接口", "api", "API", "调用"}},
		{"schema_lookup", []string{"表", "schema", "数据库", "字段", "ddl"}},
		{"release_lookup", []string{"发布", "上线", "release", "回滚"}},
		{"testcase_lookup", []string{"用例", "测试", "覆盖"}},
	}
	lq := strings.ToLower(q)
	for _, r := range rules {
		for _, k := range r.kws {
			if strings.Contains(lq, strings.ToLower(k)) {
				return r.name
			}
		}
	}
	return "general"
}

// impactOf runs a graph traversal on the first citation (impact-surface questions).
func (b *Bot) impactOf(citations []model.Citation, intent string) []graph.ImpactItem {
	if intent != "impact_lookup" || b.G == nil || len(citations) == 0 {
		return nil
	}
	// Traverse only material types that have graph nodes.
	switch citations[0].EntityType {
	case "api", "repo", "feature", "redis_key", "database":
	default:
		return nil
	}
	items, err := b.G.Impact(citations[0].EntityType, citations[0].EntityID, 2)
	if err != nil {
		return nil
	}
	return items
}

func (b *Bot) prepare(u *model.User, question string, sessionID int64) ([]model.Citation, []string, error) {
	groups, err := b.St.GroupsOf(u.ID)
	if err != nil {
		return nil, nil, err
	}
	if u.ActiveGroup != "" && contains(groups, u.ActiveGroup) {
		// active group first (group emphasis shows up as a score lift of its material types, see GroupBoostTypes).
		groups = append([]string{u.ActiveGroup}, groups...)
	}
	chunks, err := b.St.Search(question, groups, GroupBoostTypes[u.ActiveGroup], RetrievalTopK)
	if err != nil {
		return nil, nil, err
	}
	// D5 memory layer: in-session vector retrieval; relevant history enters the context.
	if sessionID > 0 {
		if history, err := b.St.SearchInSession(sessionID, question, 3); err == nil && len(history) > 0 {
			for _, h := range history {
				chunks = append(chunks, h)
			}
		}
	}
	return toCitations(chunks), groups, nil
}

func degradedFragmentAnswer(citations []model.Citation, intent, prefix string) *Answer {
	var sb strings.Builder
	sb.WriteString(prefix + "\n\n")
	for i, c := range citations {
		fmt.Fprintf(&sb, "%d. 【%s】%s\n%v\n\n", i+1, c.EntityType, c.Title, c.Excerpt)
	}
	return &Answer{Text: sb.String(), Citations: citations, Degraded: true, Intent: intent}
}

// Ask: non-streaming Q&A.
func (b *Bot) Ask(ctx context.Context, u *model.User, sessionID int64, question string) (*Answer, error) {
	retrieval := RequiresRetrieval(question)
	citations := []model.Citation{}
	if retrieval {
		got, _, err := b.prepare(u, question, sessionID)
		if err != nil {
			return nil, err
		}
		citations = got
	}
	_ = b.appendMessage(sessionID, "user", question)
	intent := b.intent(question)

	if !b.LLM.Available() {
		if !retrieval {
			ans := &Answer{Intent: intent}
			_ = b.appendMessage(sessionID, "assistant", ans.Text)
			return ans, nil
		}
		ans := degradedFragmentAnswer(citations, intent, "（LLM 未配置，以下为检索到的相关物料片段）")
		ans.Impacts = b.impactOf(citations, intent)
		_ = b.appendMessage(sessionID, "assistant", ans.Text)
		return ans, nil
	}
	system := groupPrompt(u.ActiveGroup)
	memory, _ := b.memorySummary(sessionID)
	contextBlock := ""
	if retrieval {
		contextBlock = b.buildContext(citations, memory)
	}
	// Porto pattern: agentic answering goes through WithTools — the model can actively retrieve materials / query impact surfaces.
	resp, err := b.LLM.WithTools(ctx, system,
		fmt.Sprintf("会话摘要：%s\n\n相关物料：\n%s\n\n用户问题：%s\n\n要求：回答末尾用 [n] 标注引用编号。", memory, contextBlock, question),
		b.agentTools(u))
	if err != nil {
		ans := degradedFragmentAnswer(citations, intent, "（LLM 调用失败，返回检索片段）")
		ans.Impacts = b.impactOf(citations, intent)
		_ = b.appendMessage(sessionID, "assistant", ans.Text)
		return ans, nil
	}
	ans := &Answer{Text: resp, Citations: citations, Impacts: b.impactOf(citations, intent), Degraded: false, Intent: intent}
	_ = b.appendMessage(sessionID, "assistant", resp)
	return ans, nil
}

// StreamAsk: streaming answer (SSE). The prep stage is non-streaming; answer generation streams (PRD section 5).
// onDelta receives incremental text; when degraded, onDelta receives the full chunk list and then returns.
// onMeta (nullable) fires once right after prep with the retrieval hits and the session memory
// summary (chat-redesign spec §3.2: the `citations` SSE event, so the retrieval drawer can
// populate while the answer still streams); the summary read is repeated below when the LLM
// path needs it for the prompt — one extra cheap store read, kept for signature clarity.
func (b *Bot) StreamAsk(ctx context.Context, u *model.User, sessionID int64, question string,
	onDelta func(string) error, onMeta func(citations []model.Citation, memorySummary string)) (*Answer, error) {
	retrieval := RequiresRetrieval(question)
	citations := []model.Citation{}
	if retrieval {
		got, _, err := b.prepare(u, question, sessionID)
		if err != nil {
			return nil, err
		}
		citations = got
	}
	if retrieval && onMeta != nil {
		mem, _ := b.memorySummary(sessionID)
		onMeta(citations, mem)
	}
	_ = b.appendMessage(sessionID, "user", question)
	intent := b.intent(question)

	if !b.LLM.Available() {
		if !retrieval {
			ans := &Answer{Intent: intent}
			_ = b.appendMessage(sessionID, "assistant", ans.Text)
			return ans, nil
		}
		ans := degradedFragmentAnswer(citations, intent, "（LLM 未配置，以下为检索到的相关物料片段）")
		ans.Impacts = b.impactOf(citations, intent)
		_ = onDelta(ans.Text)
		_ = b.appendMessage(sessionID, "assistant", ans.Text)
		return ans, nil
	}

	memory, _ := b.memorySummary(sessionID)
	system := groupPrompt(u.ActiveGroup)
	contextBlock := ""
	if retrieval {
		contextBlock = b.buildContext(citations, memory)
	}
	full := ""
	stream, errc := b.LLM.Stream(ctx, system,
		fmt.Sprintf("会话摘要：%s\n\n相关物料：\n%s\n\n用户问题：%s\n\n要求：回答末尾用 [n] 标注引用编号。", memory, contextBlock, question))
	for delta := range stream {
		full += delta
		if err := onDelta(delta); err != nil {
			break
		}
	}
	if err := <-errc; err != nil && full == "" {
		ans := degradedFragmentAnswer(citations, intent, "（LLM 流式调用失败，返回检索片段）")
		ans.Impacts = b.impactOf(citations, intent)
		_ = onDelta(ans.Text)
		_ = b.appendMessage(sessionID, "assistant", ans.Text)
		return ans, nil
	}
	ans := &Answer{Text: full, Citations: citations, Impacts: b.impactOf(citations, intent), Degraded: false, Intent: intent}
	_ = b.appendMessage(sessionID, "assistant", full)
	return ans, nil
}

// agentTools registers the platform tools the chatbot can invoke (the with_tools integration point).
// material_lookup for supplementary retrieval (the model can query again when initial retrieval missed),
// impact_analysis queries the graph impact surface (G1).
func (b *Bot) agentTools(u *model.User) []llm.Tool {
	groups, _ := b.St.GroupsOf(u.ID)
	jsonSchema := func(props map[string]any, required []string) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": required}
	}
	return []llm.Tool{
		{
			Name:        "material_lookup",
			Description: "按关键词检索平台物料（接口/需求/代码库/用例/数据库等），返回相关物料的编号、标题与摘要。当上下文里缺少回答所需物料时使用。",
			Parameters: jsonSchema(map[string]any{
				"query": map[string]any{"type": "string", "description": "检索关键词"},
			}, []string{"query"}),
			Run: func(ctx context.Context, argsJSON string) (string, error) {
				var args struct {
					Query string `json:"query"`
				}
				if err := json.Unmarshal([]byte(argsJSON), &args); err != nil || strings.TrimSpace(args.Query) == "" {
					return "参数错误：需要 query", nil
				}
				chunks, err := b.St.Search(args.Query, groups, GroupBoostTypes[u.ActiveGroup], 5)
				if err != nil {
					return "检索失败: " + err.Error(), nil
				}
				if len(chunks) == 0 {
					return "未找到相关物料", nil
				}
				type item struct {
					No    int    `json:"no"`
					Title string `json:"title"`
					Text  string `json:"text"`
				}
				items := []item{}
				for i, c := range chunks {
					items = append(items, item{No: i + 1, Title: c.Title, Text: textutil.Truncate(c.Text, 200)})
				}
				bb, _ := json.Marshal(items)
				return string(bb), nil
			},
		},
		{
			Name:        "impact_analysis",
			Description: "查询某物料的图谱影响面：哪些物料依赖它（接口、需求、代码库、缓存 key、数据库等）。输入物料类型与 ID。",
			Parameters: jsonSchema(map[string]any{
				"entity_type": map[string]any{"type": "string", "enum": []string{"api", "repo", "feature", "redis_key", "database"}, "description": "物料类型"},
				"entity_id":   map[string]any{"type": "integer", "description": "物料 ID"},
			}, []string{"entity_type", "entity_id"}),
			Run: func(ctx context.Context, argsJSON string) (string, error) {
				if b.G == nil {
					return "图谱未启用", nil
				}
				var args struct {
					EntityType string `json:"entity_type"`
					EntityID   int64  `json:"entity_id"`
				}
				if err := json.Unmarshal([]byte(argsJSON), &args); err != nil || args.EntityID == 0 {
					return "参数错误：需要 entity_type 与 entity_id", nil
				}
				items, err := b.G.Impact(args.EntityType, args.EntityID, 2)
				if err != nil {
					return "查询失败: " + err.Error(), nil
				}
				bb, _ := json.Marshal(items)
				return string(bb), nil
			},
		},
	}
}

// buildContext assembles the material context and trims to the total budget (trimmed from the retrieved-chunk side).
func (b *Bot) buildContext(citations []model.Citation, memory string) string {
	budget := ContextBudgetChars - len(memory)
	if budget < 1000 {
		budget = 1000
	}
	var sb strings.Builder
	// chunk bodies do not come back from store.SearchChunk; rebuild from citation excerpts here.
	for i, c := range citations {
		entry := fmt.Sprintf("[%d] %s（%s#%d）\n%s\n\n", i+1, c.Title, c.EntityType, c.EntityID, c.Excerpt)
		if sb.Len()+len(entry) > budget {
			sb.WriteString("…（超出上下文预算，其余片段已截断）\n")
			break
		}
		sb.WriteString(entry)
	}
	return sb.String()
}

// ---------- Conversation memory (D5): raw messages + summary cache, last_message_id reuse ----------

func (b *Bot) NewSession(userID int64, title string) (int64, error) {
	sess := model.ChatSession{UserID: userID, Title: title, CreatedAt: store.Now()}
	if err := b.St.DB().Create(&sess).Error; err != nil {
		return 0, err
	}
	return sess.ID, nil
}

func (b *Bot) appendMessage(sessionID int64, role, content string) error {
	return b.appendMessageEvents(sessionID, role, content, "")
}

// appendMessageEvents is appendMessage with the agent-tool event log attached
// (ChatMessage.Events, agent-tools spec 2026-11-21): the history view replays
// tool timelines and confirmation cards from it.
func (b *Bot) appendMessageEvents(sessionID int64, role, content, events string) error {
	if role == "user" {
		// A new user message starts a new turn: evidence numbers restart here.
		kb.ResetLedger(sessionID)
	}
	msg := model.ChatMessage{SessionID: sessionID, Role: role, Content: content, Events: events, CreatedAt: store.Now()}
	if err := b.St.DB().Create(&msg).Error; err != nil {
		return err
	}
	b.St.IndexChatMessage(msg.ID, role+": "+content) // D5: the message vector layer
	if err := b.St.DB().Model(&model.ChatSession{}).Where("id = ?", sessionID).
		Update("last_message_id", msg.ID).Error; err != nil {
		return err
	}
	return b.maybeCompact(context.Background(), sessionID)
}

// ResolveAgentMessage folds a confirmation-resume turn back into the assistant
// message that paused: the new text appends to the bubble and the resolved events
// (decision + subsequent tool activity) join the original event log, so one turn
// stays one bubble. The pause is located by the thread id recorded in its
// confirmation_request event; a missing row (compaction/cleanup) falls back to a
// fresh assistant message.
func (b *Bot) ResolveAgentMessage(sessionID int64, thread, addText string, addEvents []map[string]any) {
	var msgs []model.ChatMessage
	if err := b.St.DB().Where("session_id = ? AND role = ?", sessionID, "assistant").
		Order("id DESC").Limit(20).Find(&msgs).Error; err != nil {
		msgs = nil
	}
	for _, m := range msgs {
		if !strings.Contains(m.Events, thread) {
			continue
		}
		var log []map[string]any
		if json.Unmarshal([]byte(m.Events), &log) != nil {
			log = nil
		}
		log = append(log, addEvents...)
		content := m.Content
		if addText != "" {
			if content != "" {
				content += "\n\n"
			}
			content += addText
		}
		bb, _ := json.Marshal(log)
		_ = b.St.DB().Model(&model.ChatMessage{}).Where("id = ?", m.ID).
			Updates(map[string]any{"content": content, "events": string(bb)}).Error
		b.St.IndexChatMessage(m.ID, "assistant: "+addText)
		return
	}
	// Fallback: no paused message found — persist as its own bubble.
	bb, _ := json.Marshal(addEvents)
	_ = b.appendMessageEvents(sessionID, "assistant", addText, string(bb))
}

// memorySummary fetches the session summary; the cache key is last_message_id, so the same history never re-calls the LLM (D5).
func (b *Bot) memorySummary(sessionID int64) (string, error) {
	var sess model.ChatSession
	if err := b.St.DB().Select("summary, last_message_id").First(&sess, sessionID).Error; err != nil {
		return "", err
	}
	return sess.Summary, nil
}

// maybeCompact: over-threshold compaction — older messages are compressed into a summary for later answers.
func (b *Bot) maybeCompact(ctx context.Context, sessionID int64) error {
	var count int64
	if err := b.St.DB().Model(&model.ChatMessage{}).Where("session_id = ?", sessionID).Count(&count).Error; err != nil || count <= CompactionThreshold {
		return nil
	}
	var sess model.ChatSession
	if err := b.St.DB().Select("summary, last_message_id").First(&sess, sessionID).Error; err != nil {
		return nil
	}
	// Compact only the messages after the last compaction (last_message_id as the cache key).
	var messages []model.ChatMessage
	if err := b.St.DB().Where("session_id = ? AND id > ?", sessionID, sess.LastMessageID-CompactionThreshold*2).
		Order("id").Limit(CompactionThreshold).Find(&messages).Error; err != nil {
		return err
	}
	if len(messages) == 0 {
		return nil
	}
	var sb strings.Builder
	if sess.Summary != "" {
		fmt.Fprintf(&sb, "【历史摘要】%s\n", sess.Summary)
	}
	for _, m := range messages {
		fmt.Fprintf(&sb, "%s: %s\n", m.Role, textutil.Truncate(m.Content, 500))
	}
	newSummary := sb.String()
	if b.LLM.Available() {
		if s, err := b.LLM.Complete(ctx, "把对话压缩成 200 字以内的摘要，保留关键事实。", newSummary); err == nil && s != "" {
			newSummary = s
		}
	}
	return b.St.DB().Model(&model.ChatSession{}).Where("id = ?", sessionID).
		Update("summary", newSummary).Error
}

func (b *Bot) ListSessions(userID int64) ([]model.ChatSession, error) {
	var out []model.ChatSession
	return out, b.St.DB().Where("user_id = ?", userID).Order("id DESC").Find(&out).Error
}

func (b *Bot) ListMessages(sessionID int64) ([]model.ChatMessage, error) {
	var out []model.ChatMessage
	return out, b.St.DB().Where("session_id = ?", sessionID).Order("id").Find(&out).Error
}

// ---------- Utilities ----------

func toCitations(chunks []store.SearchChunk) []model.Citation {
	out := []model.Citation{}
	for _, c := range chunks {
		out = append(out, model.Citation{
			EntityType: c.EntityType, EntityID: c.EntityID,
			Title: c.Title, Excerpt: textutil.Truncate(c.Text, 200),
		})
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
