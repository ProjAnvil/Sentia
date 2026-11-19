// templates_handlers.go: A6 template CRUD + the spec/plan generation-engine toggles.
package server

import (
	"errors"
	"fmt"
	"sentia/internal/errcode"
	"sentia/internal/store"

	"github.com/gofiber/fiber/v2"
)

// ---------- A6 Templates ----------

func (s *Server) handleTemplates(c *fiber.Ctx) error {
	list, err := s.St.ListTemplates(c.Query("kind"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateTemplate(c *fiber.Ctx) error {
	// Project-scoped management (2026-11-20 rework): admin globally OR project owner /
	// function lead via the any-project overlay — templates stay global entities, the
	// right to manage them is project-derived.
	u, err := s.requireAnyProject(c, "template:write")
	if err != nil {
		return err
	}
	var body struct {
		Name      string `json:"name"`
		Kind      string `json:"kind"`
		Content   string `json:"content"`
		IsDefault bool   `json:"is_default"`
		Rollout   int    `json:"rollout"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Rollout == 0 {
		body.Rollout = 100
	}
	if err := s.St.CreateTemplate(body.Name, body.Kind, body.Content, body.IsDefault, body.Rollout); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "template.create", "template", 0, body.Name)
	return c.JSON(fiber.Map{"ok": true})
}

// handleGetTemplate fetches a single template version (A6-2 versioning: exact historical version by id).
func (s *Server) handleGetTemplate(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	t, err := s.St.GetTemplate(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.TEMPLATE_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(t)
}

// handleUpdateTemplate updates a template (A6-2, PUT): content changes produce a new version (historical
// versions are immutable and kept for traceability); unchanged content updates metadata only (name/is_default/rollout;
// metadata absent from the request keeps its current value). The response echoes the effective row (with the new version number on content change).
func (s *Server) handleUpdateTemplate(c *fiber.Ctx) error {
	u, err := s.requireAnyProject(c, "template:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	// is_default/rollout use pointers to tell "absent" from an explicit false/0 (0 = rollout disabled is a legal value).
	var body struct {
		Name      string `json:"name"`
		Content   string `json:"content"`
		IsDefault *bool  `json:"is_default"`
		Rollout   *int   `json:"rollout"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	t, err := s.St.UpdateTemplate(id, body.Name, body.Content, body.IsDefault, body.Rollout)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.TEMPLATE_NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	detail := fmt.Sprintf("%s(%s) v%d", t.Name, t.Kind, t.Version)
	if body.Content != "" {
		detail += " 内容变更→新版本"
	}
	s.St.Audit(u.ID, u.Name, "template.update", "template", t.ID, detail)
	return c.JSON(t)
}

// handleGetTemplateEngines returns the LIVE spec/plan generation engines (spec §D4).
// The read is auth-open like the template list: the values also matter to run forms
// (showing which engine a new run will use), not only to managers.
func (s *Server) handleGetTemplateEngines(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"spec": s.St.GenEngineSetting("spec"),
		"plan": s.St.GenEngineSetting("plan"),
	})
}

// handlePutTemplateEngines flips one generation engine (template:write; values
// whitelisted server-side too — the store read path never trusts free text).
func (s *Server) handlePutTemplateEngines(c *fiber.Ctx) error {
	u, err := s.requireAnyProject(c, "template:write")
	if err != nil {
		return err
	}
	var body struct {
		Spec string `json:"spec"`
		Plan string `json:"plan"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	for _, e := range []struct {
		kind, val string
	}{{"spec", body.Spec}, {"plan", body.Plan}} {
		if e.val == "" {
			continue // absent key = untouched
		}
		if e.val != store.GenEngineSuperpowers && e.val != store.GenEngineTemplate {
			return bodyErr(c, fmt.Errorf("engine for %s must be %s|%s", e.kind, store.GenEngineSuperpowers, store.GenEngineTemplate))
		}
		if err := s.St.SetGenEngineSetting(e.kind, e.val); err != nil {
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "template.engine", "setting", 0, fmt.Sprintf("%s=%s", e.kind, e.val))
	}
	return c.JSON(fiber.Map{"spec": s.St.GenEngineSetting("spec"), "plan": s.St.GenEngineSetting("plan")})
}
