// projects_handlers.go: project CRUD + membership + the per-project function-lead designation.
package server

import (
	"errors"
	"fmt"
	"sentia/internal/errcode"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// ---------- A1 Projects ----------

func (s *Server) handleProjects(c *fiber.Ctx) error {
	list, err := s.St.ListProjects()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// Project directory is scoped to the viewer's member projects; sysadmins
	// keep the org-wide view.
	ids, all := s.scopeProjectList(c, queryInt64(c, "project_id"))
	if !all {
		allowed := map[int64]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		kept := make([]store.ProjectWithCounts, 0, len(list))
		for _, p := range list {
			if allowed[p.ID] {
				kept = append(kept, p)
			}
		}
		list = kept
	}
	// Per-viewer membership annotations (2026-11-20): the frontend gates per-project
	// edit (owner) and lead-designation affordances on these two fields.
	u := userOf(c)
	var pms []model.ProjectMember
	if !u.IsAdmin {
		_ = s.St.DB().Select("project_id", "role", "lead_group").Where("user_id = ?", u.ID).Find(&pms).Error
	}
	byPID := map[int64]model.ProjectMember{}
	for _, pm := range pms {
		byPID[pm.ProjectID] = pm
	}
	for i := range list {
		if u.IsAdmin {
			list[i].MyRole = "owner" // the admin bypass reads as ownership in the UI
			continue
		}
		if pm, ok := byPID[list[i].ID]; ok {
			list[i].MyRole, list[i].MyLead = pm.Role, pm.LeadGroup
		}
	}
	return c.JSON(list)
}

func (s *Server) handleCreateProject(c *fiber.Ctx) error {
	// Materials domain (sidebar IA spec §3/D4): project CRUD guards moved org:write/feature:write -> material:write
	// (admin + project_admin; development loses this write path by design, spec D4).
	u, err := s.require(c, "material:write")
	if err != nil {
		return err
	}
	var p model.Project
	if err := c.BodyParser(&p); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(p.Name) == "" {
		return bodyErr(c, errors.New("project name must not be empty"))
	}
	if err := s.St.CreateProject(&p); err != nil {
		return bodyErr(c, err)
	}
	// The creator is the project owner (2026-11-20 ruling): project content/config
	// edits and lead designations belong to the owner from the first minute.
	if err := s.St.SetProjectMember(p.ID, u.ID, "owner"); err != nil {
		logx.Component(logx.ComponentServer).Warn(fmt.Sprintf("project create: owner membership for user %d failed: %v", u.ID, err))
	}
	s.St.Audit(u.ID, u.Name, "project.create", "project", p.ID, p.Name)
	s.touchGraph()
	s.St.IndexEntity(store.ChunkSource{EntityType: "project", EntityID: p.ID, Title: "项目 " + p.Name, Text: p.Name + "\n" + p.Description})
	return c.JSON(p)
}

func (s *Server) handleUpdateProject(c *fiber.Ctx) error {
	// Project-owner ruling (2026-11-20): project content/config is owner(+sysadmin)-only —
	// material:write keeps CREATE/DELETE in the materials domain, the content edit moved.
	id, ierr := idParam(c, "id")
	if ierr != nil {
		return bodyErr(c, ierr)
	}
	u, err := s.requireProjectOwner(c, id)
	if err != nil {
		return err
	}
	var p model.Project
	if err := c.BodyParser(&p); err != nil {
		return bodyErr(c, err)
	}
	p.ID = id
	if err := s.St.UpdateProject(&p); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.update", "project", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteProject(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProjectOwner(c, id)
	if err != nil {
		return err
	}
	if _, err := s.requireProject(c, "material:write", id); err != nil {
		return err
	}
	if err := s.St.DeleteProject(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.delete", "project", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleProjectMembers(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", id); err != nil {
		return err
	}
	list, err := s.St.ListProjectMembers(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleAddProjectMember(c *fiber.Ctx) error {
	pid, _ := idParam(c, "id")
	// DR10: this project's owner/maintainer may manage project members via the project overlay of org:write
	u, err := s.requireProject(c, "org:write", pid)
	if err != nil {
		return err
	}
	var body struct {
		UserID int64  `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetProjectMember(pid, body.UserID, body.Role); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member", "project", pid, fmt.Sprintf("user=%d role=%s", body.UserID, body.Role))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleRemoveProjectMember(c *fiber.Ctx) error {
	pid, _ := idParam(c, "id")
	uid, _ := idParam(c, "uid")
	u, err := s.requireProject(c, "org:write", pid) // DR10: in-project member management
	if err != nil {
		return err
	}
	if err := s.St.RemoveProjectMember(pid, uid); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member.remove", "project", pid, fmt.Sprintf("user=%d", uid))
	return c.JSON(fiber.Map{"ok": true})
}

// handleSetMemberLead designates/clears one member's function lead in the project
// (2026-11-20 ruling): the LeadGroup grant rides the project overlay (template:write
// via the implicit "lead" role); owner/sysadmin only.
func (s *Server) handleSetMemberLead(c *fiber.Ctx) error {
	pid, perr := idParam(c, "id")
	if perr != nil {
		return bodyErr(c, perr)
	}
	uid, uerr := idParam(c, "uid")
	if uerr != nil {
		return bodyErr(c, uerr)
	}
	u, err := s.requireProjectOwner(c, pid)
	if err != nil {
		return err
	}
	var body struct {
		LeadGroup string `json:"lead_group"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetProjectMemberLead(pid, uid, strings.TrimSpace(body.LeadGroup)); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "project.member.lead", "project", pid, fmt.Sprintf("user=%d lead=%s", uid, body.LeadGroup))
	return c.JSON(fiber.Map{"ok": true})
}
