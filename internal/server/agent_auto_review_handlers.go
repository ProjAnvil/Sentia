// agent_auto_review_handlers.go owns the org-wide switch for automatic code
// defect review. System administrators set it; any logged-in user can read it.
package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
)

// autoReviewCanEdit matches the system-level executor setting gate: admin or
// system administrator only. There is no project override for this switch.
func (s *Server) autoReviewCanEdit(c *fiber.Ctx) bool {
	u := userOf(c)
	if u == nil {
		return false
	}
	return u.IsAdmin || s.St.IsSysAdmin(u)
}

// handleGetAgentAutoReview reports the effective switch and whether the caller
// may change it. Reads need only login, so the card renders on General for all.
func (s *Server) handleGetAgentAutoReview(c *fiber.Ctx) error {
	if userOf(c) == nil {
		return errcode.New(errcode.PERM_DENIED, "login required")
	}
	return c.JSON(fiber.Map{
		"enabled":  s.St.AgentAutoReviewEnabled(),
		"default":  false,
		"can_edit": s.autoReviewCanEdit(c),
	})
}

// handlePutAgentAutoReview writes the switch. The audit row is the human
// decision trail for the org-wide policy change.
func (s *Server) handlePutAgentAutoReview(c *fiber.Ctx) error {
	u := userOf(c)
	if u == nil {
		return errcode.New(errcode.PERM_DENIED, "login required")
	}
	if !s.autoReviewCanEdit(c) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			c.Method()+" "+c.Path())
		return errcode.New(errcode.PERM_DENIED, "administrator only")
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetAgentAutoReview(body.Enabled); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "agent.auto_review.update", "setting", 0,
		"enabled="+strconv.FormatBool(body.Enabled))
	return c.JSON(fiber.Map{"ok": true, "enabled": s.St.AgentAutoReviewEnabled()})
}
