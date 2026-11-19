// chat_handlers.go: chatbot sessions and the SSE ask endpoint.
package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/textutil"

	"github.com/gofiber/fiber/v2"
)

// ---------- Layer D: chatbot ----------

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
	list, err := s.Bot.ListMessages(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleChat: SSE streaming Q&A (prep is non-streaming; the answer streams).
func (s *Server) handleChat(c *fiber.Ctx) error {
	if _, err := s.require(c, "chat:use"); err != nil {
		return err
	}
	u := userOf(c)
	var body struct {
		SessionID int64  `json:"session_id"`
		Message   string `json:"message"`
	}
	if err := c.BodyParser(&body); err != nil || body.Message == "" {
		return bodyErr(c, errors.New("message must not be empty"))
	}
	if body.SessionID == 0 {
		id, err := s.Bot.NewSession(u.ID, textutil.Truncate(body.Message, 20))
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		body.SessionID = id
	}
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	sessID := body.SessionID
	msg := body.Message
	ctx := context.Background()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		send := func(ev string, v any) {
			b, _ := json.Marshal(v)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev, b)
			_ = w.Flush()
		}
		send("session", fiber.Map{"session_id": sessID})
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
			// The error event gains a code field (additive, error-code spec red line 7): use the attached
			// code if present, fall back to INTERNAL_ERROR; the error text stays as-is.
			// Payload uses a plain map (JSON identical to the errcode.Respond
			// shape); it is an SSE event body, not an HTTP error exit, so it
			// must not go through Respond.
			sseCode := errcode.CodeOf(err)
			if sseCode == "" {
				sseCode = errcode.INTERNAL_ERROR
			}
			send("error", map[string]any{"error": err.Error(), "code": string(sseCode)})
			return
		}
		send("done", ans)
	})
	return nil
}
