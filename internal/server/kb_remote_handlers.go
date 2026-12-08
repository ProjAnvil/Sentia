// kb_remote_handlers.go: the host-owned remote model surface for kbcli v0.7.0.
// kbcli keeps endpoints and credentials outside its settings catalog, so
// Sentia stores them here and injects them into engine.Options and
// engine.QueryOptions. No API key ever leaves the server.
//
// Endpoints:
//   - GET  /api/kb/remote/models: the secret-free configuration view
//   - PUT  /api/kb/remote/models: validate, persist, reconfigure the engine
//   - POST /api/kb/remote/probe: test one remote component (admin only)
package server

import (
	"strings"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/kbremote"
)

// KBRemoteReconfigurer is the engine slice a remote config write refreshes.
// nil in tests that never open a real engine.
type KBRemoteReconfigurer interface {
	Reconfigure() error
}

type remoteModelsView struct {
	Embed          kbremote.EmbedConfig  `json:"embed"`
	Rerank         kbremote.RerankConfig `json:"rerank"`
	EmbedDialects  []string              `json:"embed_dialects"`
	RerankDialects []string              `json:"rerank_dialects"`
}

// remoteModelsBody is the PUT payload. An omitted key keeps the stored value;
// an empty key clears it. api_key_set in a nested view is read-only and ignored.
type remoteModelsBody struct {
	Embed        kbremote.EmbedConfig  `json:"embed"`
	Rerank       kbremote.RerankConfig `json:"rerank"`
	EmbedAPIKey  *string               `json:"embed_api_key"`
	RerankAPIKey *string               `json:"rerank_api_key"`
}

func (s *Server) remoteModelsView() remoteModelsView {
	cfg, _ := kbremote.Load(s.St)
	return remoteModelsView{
		Embed:          cfg.Embed,
		Rerank:         cfg.Rerank,
		EmbedDialects:  kbremote.EmbedDialects,
		RerankDialects: kbremote.RerankDialects,
	}
}

func (s *Server) handleKBRemoteModels(c *fiber.Ctx) error {
	if c.Method() == fiber.MethodGet {
		return c.JSON(s.remoteModelsView())
	}
	u, err := s.requireKBConfigAdmin(c)
	if err != nil {
		return err
	}
	var body remoteModelsBody
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	_, sec := kbremote.Load(s.St)
	if body.EmbedAPIKey != nil {
		sec.EmbedAPIKey = strings.TrimSpace(*body.EmbedAPIKey)
	}
	if body.RerankAPIKey != nil {
		sec.RerankAPIKey = strings.TrimSpace(*body.RerankAPIKey)
	}
	next := kbremote.Config{Embed: body.Embed, Rerank: body.Rerank}
	if err := next.Validate(sec); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err.Error())
	}
	if err := kbremote.Put(s.St, next, sec); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err.Error())
	}
	// kbcli fixes engine.Options at Open. An embeddings endpoint change needs a
	// fresh engine; the write lock in Reconfigure drains in-flight work first.
	if s.KBRemote != nil {
		if err := s.KBRemote.Reconfigure(); err != nil {
			return errcode.FailWrap(c, err, errcode.KB_ENGINE_UNAVAILABLE, err.Error())
		}
	}
	s.St.Audit(u.ID, u.Name, "kb.remote.models.update", "kb", 0,
		"embed="+boolText(next.Embed.Enabled)+" rerank="+boolText(next.Rerank.Enabled))
	return c.JSON(s.remoteModelsView())
}

// handleKBRemoteProbe runs kbcli's own connectivity probe. It writes no index,
// changes no setting and never reports a URL or a key in its result or error.
func (s *Server) handleKBRemoteProbe(c *fiber.Ctx) error {
	if _, err := s.requireKBConfigAdmin(c); err != nil {
		return err
	}
	var body struct {
		Kind string `json:"kind"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	var kind engine.ProbeKind
	switch strings.TrimSpace(body.Kind) {
	case "embed":
		kind = engine.ProbeEmbed
	case "rerank":
		kind = engine.ProbeRerank
	default:
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind must be embed or rerank")
	}
	cfg, sec := kbremote.Load(s.St)
	if kind == engine.ProbeEmbed && !cfg.Embed.Enabled {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "remote embedding is not enabled")
	}
	if kind == engine.ProbeRerank && !cfg.Rerank.Enabled {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "remote rerank is not enabled")
	}
	opts, q := cfg.ProbeOptions(sec)
	result, err := engine.Probe(c.Context(), opts, cfg.EmbedDescriptor(sec), kind, q)
	if err != nil {
		// engine.Probe scrubs transport values from every error cause.
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err.Error())
	}
	return c.JSON(fiber.Map{
		"ok":         true,
		"kind":       string(result.Kind),
		"dim":        result.Dim,
		"samples":    result.Samples,
		"latency_ms": result.Latency.Milliseconds(),
	})
}

func boolText(v bool) string {
	if v {
		return "on"
	}
	return "off"
}
