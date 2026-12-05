// llm_provider_handlers.go: admin-only provider registry API (2026-12-05
// provider-registry spec §3.5). Responses expose key_set only; plaintext keys
// never reach JSON bodies, logs or audit rows.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

type llmProviderView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	BaseURL  string `json:"base_url"`
	KeySet   bool   `json:"key_set"`
	Model    string `json:"model"`
	IsGlobal bool   `json:"is_global"`
}

type llmProviderPayload struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Key     string `json:"key"`
	Model   string `json:"model"`
}

type llmProviderTestPayload struct {
	ProviderID string `json:"provider_id"`
	BaseURL    string `json:"base_url"`
	Key        string `json:"key"`
	Model      string `json:"model"`
}

func llmProviderViewOf(p model.LLMProvider) llmProviderView {
	return llmProviderView{
		ID: p.ID, Name: p.Name, BaseURL: p.BaseURL,
		KeySet: p.APIKeyEnc != "", Model: p.Model, IsGlobal: p.IsGlobal,
	}
}

// requireLLMProviderAdmin gates every registry endpoint on the built-in admin
// flag or the system-admin role mapping (org:write + matrix:write). It adds no
// new RBAC action and does not grant access to ordinary product-function roles.
func (s *Server) requireLLMProviderAdmin(c *fiber.Ctx) (*model.User, error) {
	u := userOf(c)
	if u != nil && (u.IsAdmin || s.St.IsSysAdmin(u)) {
		return u, nil
	}
	if u != nil {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, "admin "+c.Method()+" "+c.Path())
	}
	return nil, errcode.New(errcode.PERM_DENIED, "admin")
}

func validLLMProviderBaseURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func validateLLMProviderPayload(p llmProviderPayload, requireKey bool) error {
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("provider name is required")
	}
	if strings.TrimSpace(p.Model) == "" {
		return errors.New("provider model is required")
	}
	if !validLLMProviderBaseURL(p.BaseURL) {
		return errors.New("provider base_url must be an http or https URL")
	}
	if requireKey && p.Key == "" {
		return errors.New("provider key is required")
	}
	return nil
}

func (s *Server) handleListLLMProviders(c *fiber.Ctx) error {
	if _, err := s.requireLLMProviderAdmin(c); err != nil {
		return err
	}
	rows, err := s.St.ListLLMProviders()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	views := make([]llmProviderView, 0, len(rows))
	for _, row := range rows {
		views = append(views, llmProviderViewOf(row))
	}
	globalID := ""
	global, err := s.St.GlobalLLMProvider()
	if err == nil {
		globalID = global.ID
	} else if !errors.Is(err, store.ErrNotFound) {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	bindings := map[string]string{}
	for _, feature := range llm.ProviderFeatures {
		providerID, err := s.St.LLMProviderBinding(feature)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		if providerID != "" {
			bindings[feature] = providerID
		}
	}
	return c.JSON(fiber.Map{"providers": views, "global_id": globalID, "bindings": bindings})
}

func (s *Server) handleCreateLLMProvider(c *fiber.Ctx) error {
	u, err := s.requireLLMProviderAdmin(c)
	if err != nil {
		return err
	}
	var payload llmProviderPayload
	if err := c.BodyParser(&payload); err != nil {
		return bodyErr(c, err)
	}
	if err := validateLLMProviderPayload(payload, true); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err)
	}
	row := model.LLMProvider{Name: payload.Name, BaseURL: payload.BaseURL, Model: payload.Model}
	if err := s.St.CreateLLMProvider(&row, payload.Key); err != nil {
		if errors.Is(err, store.ErrLLMProviderNameExists) {
			return errcode.Fail(c, errcode.CONFLICT)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "llm_provider.create", "llm_provider", 0, row.Name)
	return c.JSON(llmProviderViewOf(row))
}

func (s *Server) handleUpdateLLMProvider(c *fiber.Ctx) error {
	u, err := s.requireLLMProviderAdmin(c)
	if err != nil {
		return err
	}
	var payload llmProviderPayload
	if err := c.BodyParser(&payload); err != nil {
		return bodyErr(c, err)
	}
	if err := validateLLMProviderPayload(payload, false); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err)
	}
	id := c.Params("id")
	row, err := s.St.UpdateLLMProvider(id, payload.Name, payload.BaseURL, payload.Key, payload.Model)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return errcode.Fail(c, errcode.NOT_FOUND)
		case errors.Is(err, store.ErrLLMProviderNameExists):
			return errcode.Fail(c, errcode.CONFLICT)
		default:
			return bodyErr(c, err)
		}
	}
	s.St.Audit(u.ID, u.Name, "llm_provider.update", "llm_provider", 0, row.Name)
	return c.JSON(llmProviderViewOf(row))
}

func (s *Server) handleDeleteLLMProvider(c *fiber.Ctx) error {
	u, err := s.requireLLMProviderAdmin(c)
	if err != nil {
		return err
	}
	id := c.Params("id")
	if err := s.St.DeleteLLMProvider(id); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return errcode.Fail(c, errcode.NOT_FOUND)
		case errors.Is(err, store.ErrLLMProviderGlobal), errors.Is(err, store.ErrLLMProviderBound):
			return errcode.Fail(c, errcode.CONFLICT)
		default:
			return bodyErr(c, err)
		}
	}
	s.St.Audit(u.ID, u.Name, "llm_provider.delete", "llm_provider", 0, id)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetGlobalLLMProvider(c *fiber.Ctx) error {
	u, err := s.requireLLMProviderAdmin(c)
	if err != nil {
		return err
	}
	id := c.Params("id")
	if err := s.St.SetGlobalLLMProvider(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.Fail(c, errcode.NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "llm_provider.global", "llm_provider", 0, id)
	return c.JSON(fiber.Map{"ok": true, "global_id": id})
}

func (s *Server) handleClearGlobalLLMProvider(c *fiber.Ctx) error {
	u, err := s.requireLLMProviderAdmin(c)
	if err != nil {
		return err
	}
	id := c.Params("id")
	if err := s.St.ClearGlobalLLMProvider(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.Fail(c, errcode.NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "llm_provider.unglobal", "llm_provider", 0, id)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetLLMProviderBinding(c *fiber.Ctx) error {
	u, err := s.requireLLMProviderAdmin(c)
	if err != nil {
		return err
	}
	feature := c.Params("featureId")
	if !llm.ValidProviderFeature(feature) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "unknown feature")
	}
	var payload struct {
		ProviderID string `json:"provider_id"`
	}
	if err := c.BodyParser(&payload); err != nil {
		return bodyErr(c, err)
	}
	if payload.ProviderID == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "provider_id")
	}
	if err := s.St.SetLLMProviderBinding(feature, payload.ProviderID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.Fail(c, errcode.NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "llm_provider.bind", "llm_provider", 0, feature+"="+payload.ProviderID)
	return c.JSON(fiber.Map{"ok": true, "feature_id": feature, "provider_id": payload.ProviderID})
}

func (s *Server) handleClearLLMProviderBinding(c *fiber.Ctx) error {
	u, err := s.requireLLMProviderAdmin(c)
	if err != nil {
		return err
	}
	feature := c.Params("featureId")
	if !llm.ValidProviderFeature(feature) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "unknown feature")
	}
	if err := s.St.ClearLLMProviderBinding(feature); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "llm_provider.unbind", "llm_provider", 0, feature)
	return c.JSON(fiber.Map{"ok": true, "feature_id": feature})
}

// handleTestLLMProvider checks an inline configuration or a stored provider
// with a short OpenAI-compatible /chat/completions request. The key is sent
// only in the outbound Authorization header and never echoed back.
func (s *Server) handleTestLLMProvider(c *fiber.Ctx) error {
	if _, err := s.requireLLMProviderAdmin(c); err != nil {
		return err
	}
	var payload llmProviderTestPayload
	if err := c.BodyParser(&payload); err != nil {
		return bodyErr(c, err)
	}
	baseURL, key, model := payload.BaseURL, payload.Key, payload.Model
	if payload.ProviderID != "" {
		row, err := s.St.GetLLMProvider(payload.ProviderID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errcode.Fail(c, errcode.NOT_FOUND)
			}
			return bodyErr(c, err)
		}
		key, err = s.St.DecryptLLMProviderKey(row.APIKeyEnc)
		if err != nil {
			return bodyErr(c, err)
		}
		baseURL, model = row.BaseURL, row.Model
	}
	if !validLLMProviderBaseURL(baseURL) || strings.TrimSpace(model) == "" || key == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "base_url, model and key are required")
	}
	if err := testLLMProviderConnection(baseURL, key, model); err != nil {
		return errcode.Fail(c, errcode.UPSTREAM_UNAVAILABLE, "provider connection failed")
	}
	return c.JSON(fiber.Map{"ok": true})
}

func testLLMProviderConnection(baseURL, key, model string) error {
	body, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "user", "content": "ping"},
		},
		"stream": false,
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(baseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	var out struct {
		Choices []json.RawMessage `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return err
	}
	if len(out.Choices) == 0 {
		return errors.New("upstream returned no choices")
	}
	return nil
}
