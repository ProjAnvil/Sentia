package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/kb"
	"sentia/internal/model"
)

// requireKBConfigAdmin gates the system-wide kb.* defaults. A project role is
// deliberately not enough: a project override must never change another
// project's baseline.
func (s *Server) requireKBConfigAdmin(c *fiber.Ctx) (*model.User, error) {
	u := userOf(c)
	if u.IsAdmin || s.St.IsSysAdmin(u) {
		return u, nil
	}
	s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, "admin "+c.Method()+" "+c.Path())
	return nil, errcode.New(errcode.PERM_DENIED, "admin")
}

// rejectHostLockedKBValues keeps host-owned keys out of both configuration
// surfaces. The schema still shows them, with their locked reason.
func rejectHostLockedKBValues(values map[string]string) error {
	if _, ok := values["intent_mode"]; ok {
		return errcode.New(errcode.KB_SETTINGS_INVALID)
	}
	return nil
}

// handleKBConfigDefaults is the admin-only read/write surface for the system
// kb.* defaults. The engine catalog, not the host, decides legal keys/values.
func (s *Server) handleKBConfigDefaults(c *fiber.Ctx) error {
	u, err := s.requireKBConfigAdmin(c)
	if err != nil {
		return err
	}
	if c.Method() == fiber.MethodGet {
		defaults, _, err := s.St.KBConfigSources(0)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(defaults)
	}
	var values map[string]string
	if err := c.BodyParser(&values); err != nil {
		return bodyErr(c, err)
	}
	if err := rejectHostLockedKBValues(values); err != nil {
		return err
	}
	if issues := kb.ValidateConfigValues(values); len(issues) > 0 {
		return errcode.Fail(c, errcode.KB_SETTINGS_INVALID)
	}
	if err := s.St.SetKBSystemDefaults(values); err != nil {
		return errcode.Fail(c, errcode.KB_SETTINGS_INVALID)
	}
	s.St.Audit(u.ID, u.Name, "kb.config.defaults.update", "kb", 0, "keys="+itoa64(int64(len(values))))
	return c.JSON(map[string]any{"keys": len(values)})
}

// handleKBConfigOverrides is the per-project write surface behind kb:write.
// Both the project id and the resolved values are scoped to one project.
func (s *Server) handleKBConfigOverrides(c *fiber.Ctx) error {
	var body struct {
		ProjectID int64             `json:"project_id"`
		Values    map[string]string `json:"values"`
	}
	if c.Method() == fiber.MethodGet {
		projectID, err := strconv.ParseInt(c.Query("project_id"), 10, 64)
		if err != nil || projectID <= 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id is required")
		}
		if _, err := s.requireProject(c, "kb:write", projectID); err != nil {
			return err
		}
		_, overrides, err := s.St.KBConfigSources(projectID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(overrides)
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.ProjectID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id is required")
	}
	u, err := s.requireProject(c, "kb:write", body.ProjectID)
	if err != nil {
		return err
	}
	if err := rejectHostLockedKBValues(body.Values); err != nil {
		return err
	}
	if issues := kb.ValidateConfigValues(body.Values); len(issues) > 0 {
		return errcode.Fail(c, errcode.KB_SETTINGS_INVALID)
	}
	if err := s.St.SetKBProjectSettings(body.ProjectID, body.Values, u.ID); err != nil {
		return errcode.Fail(c, errcode.KB_SETTINGS_INVALID)
	}
	s.St.Audit(u.ID, u.Name, "kb.config.project.update", "kb", body.ProjectID,
		"project="+itoa64(body.ProjectID)+" keys="+itoa64(int64(len(body.Values))))
	return c.JSON(map[string]any{"project_id": body.ProjectID, "keys": len(body.Values)})
}
