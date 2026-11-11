// Package chatbot 实现 D 层全员 RAG 助手。
// 流程：intent → 检索（RBAC 过滤）→ 组定制 system prompt → 预算裁剪 → 流式作答 + 引用。
// 降级（D6）：LLM 不可用时返回检索片段列表；intent 走规则。
package chatbot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"sentia/internal/graph"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

const (
	ContextBudgetChars  = 6000 // 拼 prompt 总字符预算（Porto _trim_to_budget 范式）
	CompactionThreshold = 20   // 会话消息数超阈值触发 compaction（D5）
	RetrievalTopK       = 6
)

type Bot struct {
	St  *store.Store
	LLM llm.Provider
	G   *graph.Graph
}

func New(st *store.Store, p llm.Provider, g *graph.Graph) *Bot { return &Bot{St: st, LLM: p, G: g} }

// Answer 是一次问答的非流式结果（LLM 不可用时的降级路径也走这里）。
type Answer struct {
	Text      string              `json:"text"`
	Citations []model.Citation    `json:"citations"`
	Impacts   []graph.ImpactItem  `json:"impacts"` // 影响面（图遍历，G1）
	Degraded  bool                `json:"degraded"` // true = 返回检索片段列表
	Intent    string              `json:"intent"`
}

// GroupPrompts 按组定制回答视角（D2 双层定制之一：system prompt 角色定义）。
var GroupPrompts = map[string]string{
	"产品": "你是研发平台的问答助手。用户来自产品组。回答侧重需求覆盖、验收标准、feature 进度。",
	"开发": "你是研发平台的问答助手。用户来自开发组。回答侧重 spec、接口定义、DB schema、DDL diff、影响面。",
	"测试": "你是研发平台的问答助手。用户来自测试组。回答侧重用例覆盖、边界条件、历史缺陷。",
	"operations": "你是研发平台的问答助手。用户来自运维组。回答侧重发布单、变更记录、回滚、机器环境。",
	"architect": "你是研发平台的问答助手。用户来自架构组。回答侧重跨服务影响、依赖关系、技术债、变更串联审计。",
}

// GroupBoostTypes 按组检索侧重加权（D2 双层定制之二）。
var GroupBoostTypes = map[string][]string{
	"产品": {"feature", "requirement", "acceptance"},
	"开发": {"spec", "api", "redis_key", "kb"},
	"测试": {"testcase", "acceptance"},
	"operations": {"release", "probe"},
	"architect": {"exploration", "spec", "api"},
}

func groupPrompt(group string) string {
	if p, ok := GroupPrompts[group]; ok {
		return p
	}
	return "你是研发平台的问答助手。回答基于平台内物料，附引用来源。"
}

// Intent 判断：规则（D6）。LLM 可用时也只用它做质量放大，规则兜底保证可用。
func (b *Bot) intent(q string) string {
	rules := []struct {
		name string
		kws  []string
	}{
		{"impact_lookup", []string{"影响", "关联", "依赖", "改了", "改动", "涉及"}}, // 最优先：含"接口"的影响问句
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

// impactOf 对首个引用做图遍历（影响面问题）。
func (b *Bot) impactOf(citations []model.Citation, intent string) []graph.ImpactItem {
	if intent != "impact_lookup" || b.G == nil || len(citations) == 0 {
		return nil
	}
	// 只对有图节点的物料类型做遍历。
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
		// 激活组排前（组加权由其物料类型得分提升体现，见 GroupBoostTypes）。
		groups = append([]string{u.ActiveGroup}, groups...)
	}
	chunks, err := b.St.Search(question, groups, GroupBoostTypes[u.ActiveGroup], RetrievalTopK)
	if err != nil {
		return nil, nil, err
	}
	// D5 记忆层：会话内向量检索，相关历史进上下文。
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

// Ask 非流式问答。
func (b *Bot) Ask(ctx context.Context, u *model.User, sessionID int64, question string) (*Answer, error) {
	citations, _, err := b.prepare(u, question, sessionID)
	if err != nil {
		return nil, err
	}
	_ = b.appendMessage(sessionID, "user", question)
	intent := b.intent(question)

	if !b.LLM.Available() {
		ans := degradedFragmentAnswer(citations, intent, "（LLM 未配置，以下为检索到的相关物料片段）")
		ans.Impacts = b.impactOf(citations, intent)
		_ = b.appendMessage(sessionID, "assistant", ans.Text)
		return ans, nil
	}
	system := groupPrompt(u.ActiveGroup)
	memory, _ := b.memorySummary(sessionID)
	contextBlock := b.buildContext(citations, memory)
	// Porto 范式：agentic 作答走 WithTools，模型可主动检索物料/查影响面。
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

// StreamAsk 流式作答（SSE）。prep 阶段非流式，答案生成流式（PRD 第 5 节）。
// onDelta 收到增量文本；降级时 onDelta 收到完整片段列表后返回。
func (b *Bot) StreamAsk(ctx context.Context, u *model.User, sessionID int64, question string,
	onDelta func(string) error) (*Answer, error) {
	citations, _, err := b.prepare(u, question, sessionID)
	if err != nil {
		return nil, err
	}
	_ = b.appendMessage(sessionID, "user", question)
	intent := b.intent(question)

	if !b.LLM.Available() {
		ans := degradedFragmentAnswer(citations, intent, "（LLM 未配置，以下为检索到的相关物料片段）")
		ans.Impacts = b.impactOf(citations, intent)
		_ = onDelta(ans.Text)
		_ = b.appendMessage(sessionID, "assistant", ans.Text)
		return ans, nil
	}

	memory, _ := b.memorySummary(sessionID)
	system := groupPrompt(u.ActiveGroup)
	contextBlock := b.buildContext(citations, memory)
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

// agentTools 注册 chatbot 可触发的平台工具（with_tools 接入点）。
// material_lookup 补检索（初始检索未覆盖时模型可再查），
// impact_analysis 查图谱影响面（G1）。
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
					items = append(items, item{No: i + 1, Title: c.Title, Text: truncate(c.Text, 200)})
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

// buildContext 拼物料上下文并按总预算截断（从检索片段侧截断）。
func (b *Bot) buildContext(citations []model.Citation, memory string) string {
	budget := ContextBudgetChars - len(memory)
	if budget < 1000 {
		budget = 1000
	}
	var sb strings.Builder
	// 片段正文从 store.SearchChunk 带不回来，这里用引用摘录重建。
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

// ---------- 会话记忆（D5）：消息原文 + 摘要缓存，last_message_id 复用 ----------

func (b *Bot) NewSession(userID int64, title string) (int64, error) {
	sess := model.ChatSession{UserID: userID, Title: title, CreatedAt: store.Now()}
	if err := b.St.DB().Create(&sess).Error; err != nil {
		return 0, err
	}
	return sess.ID, nil
}

func (b *Bot) appendMessage(sessionID int64, role, content string) error {
	msg := model.ChatMessage{SessionID: sessionID, Role: role, Content: content, CreatedAt: store.Now()}
	if err := b.St.DB().Create(&msg).Error; err != nil {
		return err
	}
	b.St.IndexChatMessage(msg.ID, role+": "+content) // D5：消息向量层
	if err := b.St.DB().Model(&model.ChatSession{}).Where("id = ?", sessionID).
		Update("last_message_id", msg.ID).Error; err != nil {
		return err
	}
	return b.maybeCompact(context.Background(), sessionID)
}

// memorySummary 取会话摘要；缓存键 last_message_id，同一历史不重复调 LLM（D5）。
func (b *Bot) memorySummary(sessionID int64) (string, error) {
	var sess model.ChatSession
	if err := b.St.DB().Select("summary, last_message_id").First(&sess, sessionID).Error; err != nil {
		return "", err
	}
	return sess.Summary, nil
}

// maybeCompact 超阈值 compaction：旧消息压成摘要参与后续作答。
func (b *Bot) maybeCompact(ctx context.Context, sessionID int64) error {
	var count int64
	if err := b.St.DB().Model(&model.ChatMessage{}).Where("session_id = ?", sessionID).Count(&count).Error; err != nil || count <= CompactionThreshold {
		return nil
	}
	var sess model.ChatSession
	if err := b.St.DB().Select("summary, last_message_id").First(&sess, sessionID).Error; err != nil {
		return nil
	}
	// 只压缩上次 compaction 之后的消息（last_message_id 作为缓存键）。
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
		fmt.Fprintf(&sb, "%s: %s\n", m.Role, truncate(m.Content, 500))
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

// ---------- 工具 ----------

func toCitations(chunks []store.SearchChunk) []model.Citation {
	out := []model.Citation{}
	for _, c := range chunks {
		out = append(out, model.Citation{
			EntityType: c.EntityType, EntityID: c.EntityID,
			Title: c.Title, Excerpt: truncate(c.Text, 200),
		})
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

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
