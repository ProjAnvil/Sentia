// shards_revise.go: spec/plan shard revision (2026-11-19) — the manual md editor save, the
// agent-chat revision loop and the doc finalize action. The agent carries two tools over the
// shard's document: read the current content and save a new draft version; every save lands as
// a NEW reviewing version row (finalized history stays immutable), exactly like a
// regenerate-at-gate draft. Finalize is human-only: this endpoint or the B4/B5 gate approvals.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/store"
)

// shardDocTools builds the read/save toolset for one shard document. kind: "spec" | "plan".
func (s *Server) shardDocTools(sr *model.SystemRequirement, kind string) []llm.Tool {
	specs := kind == "spec"
	return []llm.Tool{
		{
			Name:        kind + "_read",
			Description: "Read the full current content of the " + kind + " document (latest version).",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			Run: func(_ context.Context, _ string) (string, error) {
				content, version, err := s.St.LatestShardDoc(sr.ID, specs)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("current version v%d:\n%s", version, content), nil
			},
		},
		{
			Name:        kind + "_save_draft",
			Description: "Save the FULL revised " + kind + " document as a new draft version. Args: {content: string} — the complete markdown, never a fragment.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{"content": map[string]any{"type": "string"}},
				"required":   []string{"content"},
			},
			Run: func(_ context.Context, argsJSON string) (string, error) {
				var args struct {
					Content string `json:"content"`
				}
				if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
					return "", fmt.Errorf("parse args: %w", err)
				}
				if strings.TrimSpace(args.Content) == "" {
					return "", fmt.Errorf("content must not be empty")
				}
				if specs {
					if _, err := s.St.SaveSpec(sr.FeatureID, sr.ID, args.Content); err != nil {
						return "", err
					}
				} else {
					if _, err := s.St.SavePlan(sr.FeatureID, sr.ID, args.Content); err != nil {
						return "", err
					}
				}
				_, version, err := s.St.LatestShardDoc(sr.ID, specs)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("saved as draft v%d", version), nil
			},
		},
	}
}

// handleReviseShard runs one agent-revision turn: the caller's instruction + the two shard
// document tools over the task-scoped provider (spec/plan slots of the settings page). The
// reply and the version the agent saved (0 = it only discussed) both return to the drawer.
func (s *Server) handleReviseShard(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	// Project-scoped check (review 2026-11-19): mirror the sibling shard endpoints (DR2/DR5).
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		Kind    string `json:"kind"`    // spec | plan
		Message string `json:"message"` // the revision instruction
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Kind != "spec" && body.Kind != "plan" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind must be spec|plan")
	}
	if strings.TrimSpace(body.Message) == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "message must not be empty")
	}
	sr, err := s.St.GetSystemRequirement(id)
	if err != nil {
		return errcode.Fail(c, errcode.PRD_NOT_FOUND, "shard not found")
	}

	// Task-scoped provider (settings slots; DynamicTask falls back to the llm.* defaults).
	provider := llm.NewDynamicTask(s.St, body.Kind)
	if !provider.Available() {
		return errcode.Fail(c, errcode.UPSTREAM_UNAVAILABLE, "LLM not configured for the "+body.Kind+" task slot")
	}
	system := "你是 Sentia 的 " + body.Kind + " 文档修订 agent。用 " + body.Kind + "_read 读取当前文档，按用户指令修订全文，" +
		"再用 " + body.Kind + "_save_draft 保存完整新版本（不要输出片段）。最后用一两句话说明你改了什么。"
	reply, err := provider.WithTools(c.Context(), system, body.Message, s.shardDocTools(sr, body.Kind))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	_, version, verr := s.St.LatestShardDoc(sr.ID, body.Kind == "spec")
	if verr != nil {
		version = 0
	}
	s.St.Audit(u.ID, u.Name, "shard.revise", "system_requirement", sr.ID, body.Kind+" v"+fmt.Sprint(version))
	return c.JSON(fiber.Map{"reply": reply, "version": version})
}

// handleSaveShardContent is the manual md-editor save: the drawer's editor writes the full
// document, landing as the next draft version (same shape as an agent save).
func (s *Server) handleSaveShardContent(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	// Project-scoped check (review 2026-11-19): mirror the sibling shard endpoints (DR2/DR5).
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		Kind    string `json:"kind"`
		Content string `json:"content"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Kind != "spec" && body.Kind != "plan" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind must be spec|plan")
	}
	if strings.TrimSpace(body.Content) == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "content must not be empty")
	}
	sr, err := s.St.GetSystemRequirement(id)
	if err != nil {
		return errcode.Fail(c, errcode.PRD_NOT_FOUND, "shard not found")
	}
	if body.Kind == "spec" {
		if _, err := s.St.SaveSpec(sr.FeatureID, sr.ID, body.Content); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	} else {
		if _, err := s.St.SavePlan(sr.FeatureID, sr.ID, body.Content); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	_, version, verr := s.St.LatestShardDoc(sr.ID, body.Kind == "spec")
	if verr != nil {
		version = 0
	}
	s.St.Audit(u.ID, u.Name, "shard.edit", "system_requirement", sr.ID, body.Kind+" v"+fmt.Sprint(version))
	return c.JSON(fiber.Map{"version": version})
}

// handleFinalizeDoc is the human-only reviewing→final transition (2026-11-20 ruling): flips the
// shard's latest spec/plan version to final. Idempotent — finalizing an already-final document
// keeps the status and returns the current version. The only other finalize path is the B4/B5
// gate approvals (also human); nothing automatic ever finalizes.
func (s *Server) handleFinalizeDoc(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		Kind string `json:"kind"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Kind != "spec" && body.Kind != "plan" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind must be spec|plan")
	}
	sr, err := s.St.GetSystemRequirement(id)
	if err != nil {
		return errcode.Fail(c, errcode.PRD_NOT_FOUND, "shard not found")
	}
	_, version, verr := s.St.LatestShardDoc(sr.ID, body.Kind == "spec")
	if verr != nil || version == 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("no %s document to finalize (generate one first)", body.Kind))
	}
	if body.Kind == "spec" {
		err = s.St.FinalizeSpec(sr.FeatureID, sr.ID)
	} else {
		err = s.St.FinalizePlan(sr.FeatureID, sr.ID)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "doc.finalize", "system_requirement", sr.ID,
		fmt.Sprintf("%s v%d reviewing->final", body.Kind, version))
	return c.JSON(fiber.Map{"version": version, "status": "final"})
}

var _ = store.ErrNotFound // keep the store import stable for future shard-revise extensions
