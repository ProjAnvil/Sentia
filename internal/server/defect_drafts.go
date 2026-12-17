// defect_drafts.go: human gate for review-agent findings. The review agent
// only writes drafts; a human confirms or rejects each one. Confirming is the
// sole path that creates a formal defect (Source=review).
package server

import (
	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
)

// handleDefectDrafts lists drafts with optional ?status= ?review_run_id=
// ?pipeline_id= filters. Reads ride the feature:read gate.
func (s *Server) handleDefectDrafts(c *fiber.Ctx) error {
	status := c.Query("status")
	reviewRunID := queryInt64(c, "review_run_id")
	pipelineID := queryInt64(c, "pipeline_id")
	ids, all := s.scopeProjectList(c, queryInt64(c, "project_id"))
	rows, err := s.St.ListDefectDraftsScoped(status, reviewRunID, pipelineID, ids, all)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(rows)
}

// handleConfirmDefectDraft is the human confirmation: it creates the formal
// defect and returns its key. defect:write is required because a defect row
// is created on the acting user's behalf.
func (s *Server) handleConfirmDefectDraft(c *fiber.Ctx) error {
	u, err := s.require(c, "defect:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.requireProject(c, "defect:write", s.projectOfDefectDraft(id)); err != nil {
		return err
	}
	key, err := s.St.ConfirmDefectDraft(id, u.Name)
	if err != nil {
		return s.conflictErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "defect_draft.confirm", "defect_draft", id, key)
	return c.JSON(fiber.Map{"ok": true, "defect_key": key})
}

// handleRejectDefectDraft records the human decision not to file the defect.
func (s *Server) handleRejectDefectDraft(c *fiber.Ctx) error {
	u, err := s.require(c, "defect:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.requireProject(c, "defect:write", s.projectOfDefectDraft(id)); err != nil {
		return err
	}
	if err := s.St.RejectDefectDraft(id, u.Name); err != nil {
		return s.conflictErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "defect_draft.reject", "defect_draft", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// queryInt64 parses one optional numeric query parameter; invalid values read 0.
func queryInt64(c *fiber.Ctx, key string) int64 {
	var v int64
	for _, r := range c.Query(key) {
		if r < '0' || r > '9' {
			return 0
		}
		v = v*10 + int64(r-'0')
	}
	return v
}
