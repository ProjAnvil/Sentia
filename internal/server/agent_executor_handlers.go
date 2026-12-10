// agent_executor_handlers.go owns the system-level and project-level coding
// executor settings. System administrators set the default; project
// administrators may override it for one project.
package server

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// agentExecutorCanEdit mirrors the write gate without auditing. The GET
// handlers expose it as can_edit so the UI does not reimplement RBAC.
func (s *Server) agentExecutorCanEdit(c *fiber.Ctx, projectID int64) bool {
	u := userOf(c)
	if u == nil {
		return false
	}
	if u.IsAdmin || s.St.IsSysAdmin(u) {
		return true
	}
	return projectID > 0 && s.St.IsProjectAdmin(u, projectID)
}

func (s *Server) requireAgentExecutorAdmin(c *fiber.Ctx, projectID int64) (*model.User, error) {
	u := userOf(c)
	if u == nil {
		return nil, errcode.New(errcode.PERM_DENIED, "login required")
	}
	if s.agentExecutorCanEdit(c, projectID) {
		return u, nil
	}
	s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
		c.Method()+" "+c.Path())
	return nil, errcode.New(errcode.PERM_DENIED, "administrator only")
}

// requireAgentExecutorReader allows any logged-in user to read the system
// default, and a project admin or member to read one project's setting. Writes
// stay restricted by requireAgentExecutorAdmin.
func (s *Server) requireAgentExecutorReader(c *fiber.Ctx, projectID int64) (*model.User, error) {
	u := userOf(c)
	if u == nil {
		return nil, errcode.New(errcode.PERM_DENIED, "login required")
	}
	if projectID <= 0 || u.IsAdmin || s.St.IsSysAdmin(u) || s.St.IsProjectAdmin(u, projectID) {
		return u, nil
	}
	for _, id := range s.St.MemberProjectIDs(u.ID) {
		if id == projectID {
			return u, nil
		}
	}
	s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
		c.Method()+" "+c.Path())
	return nil, errcode.New(errcode.PERM_DENIED, "project membership required")
}

// handleGetAgentExecutor returns the system default and the selectable values.
func (s *Server) handleGetAgentExecutor(c *fiber.Ctx) error {
	if _, err := s.requireAgentExecutorReader(c, 0); err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"value":    s.St.AgentExecutorSystem(),
		"default":  store.DefaultAgentExecutor,
		"options":  store.AgentExecutorOptions(),
		"can_edit": s.agentExecutorCanEdit(c, 0),
	})
}

// handlePutAgentExecutor writes the system default.
func (s *Server) handlePutAgentExecutor(c *fiber.Ctx) error {
	u, err := s.requireAgentExecutorAdmin(c, 0)
	if err != nil {
		return err
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	value := strings.TrimSpace(body.Value)
	if value != "" && !store.ValidAgentExecutor(value) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"value must be one of "+strings.Join(store.AgentExecutorOptions(), ", "))
	}
	if err := s.St.SetSetting(store.SettingAgentExecutor, value); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "agent.executor.update", "setting", 0, "system="+value)
	return c.JSON(fiber.Map{"ok": true, "value": s.St.AgentExecutorSystem()})
}

func projectIDParam(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errcode.New(errcode.VALIDATION_INVALID_PARAM, "invalid project id")
	}
	return id, nil
}

// handleGetProjectAgentExecutor returns the system value, the project
// override, and the resolved effective value.
func (s *Server) handleGetProjectAgentExecutor(c *fiber.Ctx) error {
	projectID, err := projectIDParam(c)
	if err != nil {
		return err
	}
	if _, err := s.requireAgentExecutorReader(c, projectID); err != nil {
		return err
	}
	override, err := s.St.AgentExecutorProject(projectID)
	if err != nil {
		return bodyErr(c, err)
	}
	effective, source, err := s.St.AgentExecutorForProject(projectID)
	if err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{
		"system":    s.St.AgentExecutorSystem(),
		"value":     override,
		"effective": effective,
		"source":    source,
		"options":   store.AgentExecutorOptions(),
		"can_edit":  s.agentExecutorCanEdit(c, projectID),
	})
}

// handlePutProjectAgentExecutor writes one project override. An empty value
// removes the override so the project follows the system default.
func (s *Server) handlePutProjectAgentExecutor(c *fiber.Ctx) error {
	projectID, err := projectIDParam(c)
	if err != nil {
		return err
	}
	u, err := s.requireAgentExecutorAdmin(c, projectID)
	if err != nil {
		return err
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	value := strings.TrimSpace(body.Value)
	if value != "" && !store.ValidAgentExecutor(value) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"value must be one of "+strings.Join(store.AgentExecutorOptions(), ", "))
	}
	if err := s.St.SetAgentExecutor(projectID, value, u.ID); err != nil {
		return bodyErr(c, err)
	}
	effective, _, err := s.St.AgentExecutorForProject(projectID)
	if err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "agent.executor.update", "project", projectID, "value="+value)
	return c.JSON(fiber.Map{"ok": true, "effective": effective})
}
