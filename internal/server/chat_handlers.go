// chat_handlers.go: chatbot sessions, the SSE ask endpoint (plain + agent paths), chat
// attachments, and the who-can reverse permission query (agent-tools spec 2026-11-21).
package server

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"sentia/internal/agenttools"
	"sentia/internal/chatbot"
	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/prddoc"
	"sentia/internal/store"
	"sentia/internal/textutil"

	"github.com/gofiber/fiber/v2"
)

// ---------- Layer D: chatbot ----------

// chatSessionOwned binds a session id to its owner. /api/chat* is exempt from
// the generic GET read gate, so every handler that accepts a session id must
// check ownership before reading or appending messages.
func (s *Server) chatSessionOwned(userID, sessionID int64) bool {
	if userID <= 0 || sessionID <= 0 {
		return false
	}
	var sess model.ChatSession
	if err := s.St.DB().Where("id = ? AND user_id = ?", sessionID, userID).Limit(1).Find(&sess).Error; err != nil || sess.ID == 0 {
		return false
	}
	return true
}

func (s *Server) handleChatSessions(c *fiber.Ctx) error {
	u := userOf(c)
	list, err := s.Bot.ListSessions(u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleNewChatSession(c *fiber.Ctx) error {
	u := userOf(c)
	var body struct {
		Title string `json:"title"`
	}
	_ = c.BodyParser(&body)
	id, err := s.Bot.NewSession(u.ID, body.Title)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) handleChatMessages(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u := userOf(c)
	if u == nil || !s.chatSessionOwned(u.ID, id) {
		return errcode.New(errcode.PERM_DENIED, "chat session")
	}
	list, err := s.Bot.ListMessages(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// chatRequestBody is the /api/chat body: a plain ask, or — with Resume set — the
// user's decision on a paused confirmation (thread_id comes from the
// confirmation_request event; the same SSE surface continues the turn).
type chatRequestBody struct {
	SessionID int64  `json:"session_id"`
	Message   string `json:"message"`
	// ProjectID selects the knowledge bases of this turn; zero means no project
	// was selected and kbcli_search returns actionable guidance.
	ProjectID int64 `json:"project_id"`
	// Language is the app locale ("zh-CN" / "en-US"), mapped to engine.Lang.
	Language string `json:"language"`
	Resume   *struct {
		ThreadID string `json:"thread_id"`
		Decision string `json:"decision"` // approve | reject
	} `json:"resume"`
}

// agentCapable reports whether the agent path can run this turn: the provider is
// configured AND a function-calling ChatModel can be built from the settings.
// Any miss falls back to the plain streaming path (degradation D6 unchanged).
func (s *Server) agentCapable() bool {
	return s.Bot.LLM.Available() && s.Bot.AgentModelReady()
}

// chatLang maps the app locale sent by the web client to an engine.Lang value.
// Anything other than an English locale keeps Sentia's zh-first default.
func chatLang(locale string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en") {
		return "en"
	}
	return "zh"
}

// handleChat: SSE streaming Q&A. Prep is non-streaming; the answer streams —
// char-by-char on the plain path, one chunk per model call on the agent path,
// plus the agent's tool_start / tool_end / confirmation_request events.
func (s *Server) handleChat(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	var body chatRequestBody
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, errors.New("invalid body"))
	}
	isResume := body.Resume != nil
	if !isResume && body.Message == "" {
		return bodyErr(c, errors.New("message must not be empty"))
	}
	if isResume && (body.Resume.ThreadID == "" ||
		(body.Resume.Decision != "approve" && body.Resume.Decision != "reject")) {
		return bodyErr(c, errors.New("resume requires thread_id and decision approve|reject"))
	}
	if body.SessionID == 0 && !isResume {
		id, err := s.Bot.NewSession(u.ID, textutil.Truncate(body.Message, 20))
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		body.SessionID = id
	}
	if body.SessionID == 0 {
		return bodyErr(c, errors.New("session_id required"))
	}
	if !s.chatSessionOwned(u.ID, body.SessionID) {
		return errcode.New(errcode.PERM_DENIED, "chat session")
	}
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	sessID := body.SessionID
	msg := body.Message
	requestID := errcode.RequestIDOf(c)
	useAgent := s.agentCapable()
	ctx := context.Background()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		send := func(ev string, v any) {
			b, _ := json.Marshal(v)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev, b)
			_ = w.Flush()
		}
		send("session", fiber.Map{"session_id": sessID})

		switch {
		case useAgent && isResume:
			s.streamAgentResume(ctx, send, u, sessID, body.Resume.ThreadID, body.Resume.Decision, requestID,
				chatbot.TurnContext{ProjectID: body.ProjectID, Language: chatLang(body.Language), StorageRoot: s.storageRoot(), SCVHome: s.scvHome()})
		case isResume:
			// A pending confirmation whose agent surface vanished (settings changed
			// mid-pause): the thread cannot resume — tell the client instead of
			// silently running the plain path with an empty message.
			send("error", map[string]any{"error": "agent unavailable, confirmation expired — start again", "code": "INTERNAL_ERROR"})
		case useAgent:
			s.streamAgentAsk(ctx, send, u, sessID, msg, requestID,
				chatbot.TurnContext{ProjectID: body.ProjectID, Language: chatLang(body.Language), StorageRoot: s.storageRoot(), SCVHome: s.scvHome()})
		default:
			s.streamPlain(ctx, send, u, sessID, msg)
		}
	})
	return nil
}

// streamPlain is the pre-agent streaming path, byte-for-byte the old event contract.
func (s *Server) streamPlain(ctx context.Context, send func(string, any), u *model.User, sessID int64, msg string) {
	ans, err := s.Bot.StreamAsk(ctx, u, sessID, msg, func(delta string) error {
		send("delta", fiber.Map{"text": delta})
		return nil
	}, func(citations []model.Citation, memorySummary string) {
		// Retrieval meta event (chat-redesign spec §3.2): the hits + session summary
		// are known right after prep — the retrieval drawer populates while the
		// answer still streams. Additive: older clients ignore unknown event names.
		send("citations", fiber.Map{"citations": citations, "memory": memorySummary})
	})
	if err != nil {
		s.sendStreamError(send, err)
		return
	}
	send("done", ans)
}

// streamAgentAsk runs one full agent turn: retrieval meta first (the prep behind the
// user prompt), then the live tool/text events, then done — carrying confirmation
// when the run paused.
func (s *Server) streamAgentAsk(ctx context.Context, send func(string, any), u *model.User, sessID int64, msg, requestID string, tc chatbot.TurnContext) {
	// Greetings and social replies have no retrieval intent. Running PrepareMeta
	// for them used to attach unrelated KB hits to the answer's citation ledger.
	citations := []model.Citation{}
	allowEvidence := chatbot.RequiresRetrieval(msg)
	if allowEvidence {
		got, _, err := s.Bot.PrepareMeta(u, msg, sessID)
		if err == nil {
			citations = got
			mem, _ := s.Bot.MemorySummaryText(sessID)
			send("citations", fiber.Map{"citations": citations, "memory": mem})
		}
	}
	_ = s.Bot.AppendMessage(sessID, "user", msg)

	events := agentSSE(send, allowEvidence)
	ans, log, err := s.Bot.ForTurn(tc).RunAgentTurn(ctx, u, sessID, msg, requestID, events)
	if err != nil {
		s.sendStreamError(send, err)
		return
	}
	ans.Citations = citations
	ans.ToolEvents = log
	persist, _ := json.Marshal(log)
	_ = s.Bot.AppendMessageEvents(sessID, "assistant", ans.Text, string(persist))
	send("done", ans)
}

// streamAgentResume continues a paused confirmation: the turn's follow-up events
// stream through the same surface and fold back into the paused assistant message.
func (s *Server) streamAgentResume(ctx context.Context, send func(string, any), u *model.User, sessID int64, thread, decision, requestID string, tc chatbot.TurnContext) {
	events := agentSSE(send, true)
	ans, log, err := s.Bot.ForTurn(tc).ResumeAgentTurn(ctx, u, sessID, thread, decision, requestID, events)
	if err != nil {
		s.sendStreamError(send, err)
		return
	}
	ans.ToolEvents = log
	s.Bot.ResolveAgentMessage(sessID, thread, ans.Text, log)
	send("done", ans)
}

// agentSSE wires the AgentEvents callbacks onto SSE frames. allowEvidence is
// false only for retrieval-free turns (small talk), where a mistaken kbcli call
// must not leak into the chat citation ledger.
func agentSSE(send func(string, any), allowEvidence bool) *chatbot.AgentEvents {
	return &chatbot.AgentEvents{
		OnDelta:     func(text string) { send("delta", fiber.Map{"text": text}) },
		OnToolStart: func(name string, args map[string]any) { send("tool_start", fiber.Map{"name": name, "args": args}) },
		OnToolEnd: func(name string, res map[string]any, denied bool) {
			send("tool_end", fiber.Map{"name": name, "denied": denied, "content": res["content"], "card": res["card"]})
		},
		OnConfirm: func(p chatbot.ConfirmPayload) { send("confirmation_request", p) },
		// Stage reports already travel on tool_end's card; only evidence needs
		// the existing citations event. No SSE event name is added.
		OnEvidence: func(evidence []map[string]any) {
			if allowEvidence {
				send("citations", fiber.Map{"citations": evidence})
			}
		},
	}
}

func (s *Server) sendStreamError(send func(string, any), err error) {
	// The error event keeps its code field (error-code spec red line 7): the attached
	// code if present, INTERNAL_ERROR otherwise. It is an SSE event body, not an HTTP
	// error exit, so it must not go through errcode.Respond.
	sseCode := errcode.CodeOf(err)
	if sseCode == "" {
		sseCode = errcode.INTERNAL_ERROR
	}
	send("error", map[string]any{"error": err.Error(), "code": string(sseCode)})
}

// ---------- Chat attachments (S2 flagship: upload a PRD inside chat) ----------

// chatMIME reuses the PRD whitelist: only formats the extractor understands become
// attachments (.pdf / .docx / .xlsx / .txt / .md).
func chatAttachmentOK(ext string) bool {
	switch ext {
	case ".pdf", ".docx", ".xlsx", ".txt", ".md":
		return true
	}
	return false
}

func (s *Server) handleChatAttachment(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return bodyErr(c, errors.New("missing file"))
	}
	var sessionID int64
	if v := c.FormValue("session_id"); v != "" {
		fmt.Sscanf(v, "%d", &sessionID)
	}
	f, err := fh.Open()
	if err != nil {
		return bodyErr(c, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, prddoc.MaxUploadBytes+1))
	if err != nil {
		return bodyErr(c, err)
	}
	if len(data) > prddoc.MaxUploadBytes {
		return errcode.Fail(c, errcode.CHAT_ATTACHMENT_TOO_LARGE,
			fmt.Sprintf("file exceeds %dMB limit", prddoc.MaxUploadBytes>>20))
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if !chatAttachmentOK(ext) {
		return errcode.Fail(c, errcode.CHAT_ATTACHMENT_UNSUPPORTED,
			"unsupported file type "+ext+" (supported: .pdf / .docx / .xlsx / .txt / .md)")
	}
	res, err := prddoc.ExtractFile(fh.Filename, data)
	if err != nil {
		return errcode.Fail(c, errcode.CHAT_ATTACHMENT_EXTRACT_FAILED, err.Error())
	}
	sum := sha256.Sum256(data)
	att := &model.ChatAttachment{
		SessionID: sessionID, Name: fh.Filename, Ext: ext,
		Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]),
		Text: res.Markdown, Chars: len([]rune(res.Markdown)),
		CreatedBy: u.Name, CreatedAt: store.Now(),
	}
	if err := s.St.DB().Create(att).Error; err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	dir := filepath.Join(s.storageRoot(), "chat-files")
	if err := os.MkdirAll(dir, 0o755); err == nil {
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d%s", att.ID, ext)), data, 0o644)
	}
	s.St.AuditVia(u.ID, u.Name, "chat.attachment.upload", "chat_attachment", att.ID,
		fmt.Sprintf("name=%s chars=%d session=%d", att.Name, att.Chars, sessionID), "", errcode.RequestIDOf(c))
	return c.JSON(fiber.Map{
		"id": att.ID, "name": att.Name, "chars": att.Chars,
		"preview": textutil.Truncate(res.Markdown, 200),
	})
}

// ---------- who-can: the permission reverse query (approval guidance) ----------

func (s *Server) handleWhoCan(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	action := strings.TrimSpace(c.Query("action"))
	if action == "" {
		return bodyErr(c, errors.New("action query parameter required"))
	}
	if _, err := s.requireProject(c, "feature:read", id); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"action": action, "project_id": id, "holders": s.St.WhoCan(action, id, 10)})
}

// ---------- Approval-assistance notifications (leftover #3: notify the holder) ----------

// notifyBody addresses one holder with the context the PermissionCard showed.
type notifyBody struct {
	ToUserID   int64  `json:"to_user_id"`
	Action     string `json:"action"`
	ProjectKey string `json:"project_key"`
	EntityKey  string `json:"entity_key"`
	Message    string `json:"message"`
}

// handleChatNotify sends one assistance request (the PermissionCard's "notify"
// button): the click itself is the user's consent — no further confirmation.
func (s *Server) handleChatNotify(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	var body notifyBody
	if err := c.BodyParser(&body); err != nil || body.ToUserID == 0 || body.Action == "" {
		return bodyErr(c, errors.New("to_user_id and action required"))
	}
	payload, _ := json.Marshal(map[string]string{
		"action": body.Action, "project_key": body.ProjectKey,
		"entity_key": body.EntityKey, "message": body.Message,
	})
	note := &model.AgentNotification{
		RecipientID: body.ToUserID, FromUser: u.Name,
		Kind: "approval_request", PayloadJSON: string(payload), CreatedAt: store.Now(),
	}
	if err := s.St.DB().Create(note).Error; err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.AuditVia(u.ID, u.Name, "chat.notify", "agent_notification", note.ID,
		fmt.Sprintf("to=%d action=%s", body.ToUserID, body.Action), "", errcode.RequestIDOf(c))
	return c.JSON(fiber.Map{"id": note.ID})
}

// handleChatNotifications lists the caller's requests (unread first).
func (s *Server) handleChatNotifications(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	var out []model.AgentNotification
	if err := s.St.DB().Where("recipient_id = ?", u.ID).
		Order("read_at IS NOT NULL, id DESC").Limit(50).Find(&out).Error; err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(out)
}

// handleChatNotificationRead marks one request read.
func (s *Server) handleChatNotificationRead(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	id, _ := idParam(c, "id")
	res := s.St.DB().Model(&model.AgentNotification{}).
		Where("id = ? AND recipient_id = ?", id, u.ID).
		Update("read_at", store.Now())
	if res.RowsAffected == 0 {
		return errcode.Fail(c, errcode.NOT_FOUND, "notification not found")
	}
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- Agent tool policies (Settings → Chat Settings, admin-owned) ----------

// handleToolPolicies lists every configurable manifest entry with the admin
// baseline. Any chat:use member may read the effective policy; only a system
// administrator can change it through handlePutToolPolicy.
func (s *Server) handleToolPolicies(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	overrides := map[string]string{}
	if o, err := s.St.GlobalToolPolicyOverrides(); err == nil {
		overrides = o
	}
	out := []agenttools.PolicyEntry{}
	for _, e := range agenttools.Registry() {
		if e.Name == "sentia_request_write" {
			continue
		}
		def := agenttools.DefaultPolicy(e)
		eff := def
		ov := overrides[e.Name]
		if ov == agenttools.PolicyAsk || ov == agenttools.PolicyAllow || ov == agenttools.PolicyDeny {
			eff = ov
		}
		out = append(out, agenttools.PolicyEntry{
			Name: e.Name, Description: e.Description, Risk: e.Risk,
			Default: def, Override: ov, Effective: eff,
		})
	}
	return c.JSON(fiber.Map{"policies": out})
}

// handlePutToolPolicy upserts (or clears, policy "") one org-wide baseline.
func (s *Server) handlePutToolPolicy(c *fiber.Ctx) error {
	// Tool policy is an organization-wide governance setting: matrix:write plus
	// an explicit system-administrator identity. Keep this check self-contained
	// so the chat surface does not depend on another feature's helper.
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	if u == nil || (!u.IsAdmin && !s.St.IsSysAdmin(u)) {
		return errcode.Fail(c, errcode.PERM_DENIED, "system administrator only")
	}
	var body struct {
		Tool   string `json:"tool"`
		Policy string `json:"policy"` // ask | allow | deny | "" (reset to default)
	}
	if err := c.BodyParser(&body); err != nil || body.Tool == "" {
		return bodyErr(c, errors.New("tool required"))
	}
	switch body.Policy {
	case "", agenttools.PolicyAsk, agenttools.PolicyAllow, agenttools.PolicyDeny:
	default:
		return bodyErr(c, errors.New("policy must be ask | allow | deny | empty"))
	}
	known := false
	for _, e := range agenttools.Registry() {
		if e.Name == body.Tool && e.Name != "sentia_request_write" {
			known = true
			if body.Policy == agenttools.PolicyAllow && e.Risk == agenttools.RiskWrite {
				return bodyErr(c, errors.New("write tools cannot be auto-allowed: human confirmation is required"))
			}
			break
		}
	}
	if !known {
		return bodyErr(c, errors.New("unknown tool"))
	}
	if err := s.St.SetGlobalToolPolicy(body.Tool, body.Policy); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.AuditVia(u.ID, u.Name, "chat.policy.update", "agent_tool", 0,
		fmt.Sprintf("tool=%s policy=%q", body.Tool, body.Policy), "", errcode.RequestIDOf(c))
	return c.JSON(fiber.Map{"ok": true})
}
