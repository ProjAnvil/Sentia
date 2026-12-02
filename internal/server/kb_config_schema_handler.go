package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/kb"
)

// handleKBConfigSchema serves the read-only settings catalog for one project.
// feature:read suffices: the page is informational; writes stay on their own
// permission-gated endpoints.
func (s *Server) handleKBConfigSchema(c *fiber.Ctx) error {
	projectID, err := strconv.ParseInt(c.Query("project_id"), 10, 64)
	if err != nil || projectID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id is required")
	}
	if _, err := s.requireProject(c, "feature:read", projectID); err != nil {
		return err
	}
	schema, err := kb.ConfigSchemaForProject(s.St, projectID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(schema)
}
