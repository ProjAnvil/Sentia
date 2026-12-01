package server

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
)

// handleAddKBBase adds a directory to the current project. Adding is allowed
// by the global material:write decision or by kb:add in the target project;
// removal deliberately needs the stricter material:write (spec §10).
func (s *Server) handleAddKBBase(c *fiber.Ctx) error {
	var body struct {
		ProjectID int64  `json:"project_id"`
		Name      string `json:"name"`
		Root      string `json:"root"`
		Origin    string `json:"origin"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.ProjectID <= 0 || strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Root) == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id, name and root are required")
	}
	u := userOf(c)
	if !s.St.Allowed(u, "material:write") && !s.St.AllowedWithProject(u, "kb:add", body.ProjectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			"material:write or kb:add "+c.Method()+" "+c.Path())
		return errcode.New(errcode.PERM_DENIED, "material:write or kb:add")
	}

	base, err := s.St.AddKBBase(body.ProjectID, body.Name, body.Root, body.Origin, u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.base.add", "kb", base.ID,
		"project="+itoa64(body.ProjectID)+" name="+body.Name+" root="+body.Root)
	return c.JSON(base)
}

// handleDeleteKBBase removes one project's reference to a directory. The
// shared index row stays: another project may still be using it.
func (s *Server) handleDeleteKBBase(c *fiber.Ctx) error {
	u, err := s.require(c, "material:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var base model.KBBase
	if err := s.St.DB().Where("id = ?", id).First(&base).Error; err != nil {
		return errcode.FailWrap(c, err, errcode.KB_NOT_FOUND)
	}
	if err := s.St.RemoveKBBase(base.ProjectID, id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.base.remove", "kb", id, "project="+itoa64(base.ProjectID))
	return c.JSON(fiber.Map{"ok": true})
}

// handleRebuildKB accepts a manual full rebuild for one knowledge base. A
// rebuild is enqueued, never started automatically; kb_id identifies which
// base the operator asked to rebuild.
func (s *Server) handleRebuildKB(c *fiber.Ctx) error {
	var body struct {
		ProjectID int64 `json:"project_id"`
		KBID      int64 `json:"kb_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.KBID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kb_id is required")
	}
	u, err := s.requireProject(c, "kb:write", body.ProjectID)
	if err != nil {
		return err
	}
	if s.KB == nil {
		return errcode.Fail(c, errcode.KB_ENGINE_UNAVAILABLE)
	}
	if err := s.KB.Rebuild(c.Context(), body.ProjectID, body.KBID, u.ID); err != nil {
		return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.rebuild", "kb", body.KBID,
		"manual project="+itoa64(body.ProjectID))
	return c.JSON(fiber.Map{"accepted": true, "kb_id": body.KBID})
}

// itoa64 keeps audit details allocation-light without formatting floats.
func itoa64(v int64) string {
	return strconv.FormatInt(v, 10)
}
