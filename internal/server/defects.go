// defects.go: defect management REST API (sidebar IA spec §11) — manual CRUD, the
// open -> in_progress -> fixed -> verified state machine with the admin-gated wont_fix
// reopen, and the per-defect event log. Reads ride the group-level feature:read gate;
// writes require defect:write (testing/development/admin per seed).
package server

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// handleDefects lists defects; ?status= / ?severity= / ?feature_id= / ?project_id= filters
// (sidebar IA spec §11 list page). Project scoping follows the /features semantics (DR4).
//
// Scale-readiness spec D1/§3 progressive envelope (Task 2): with none of
// page/size/q the response keeps the legacy bare-array shape — Defects.vue
// sends status/severity/feature_id today, so those existing filters stay pure
// filters and NEVER flip the shape (the Task 1 project_id ruling; an
// EMPTY-string trigger value counts as absent). Any one of page/size/q
// switches to the {items,total,page,size} envelope handled below.
func (s *Server) handleDefects(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	projectID, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	status := c.Query("status")
	severity := c.Query("severity")
	ids, all := s.scopeProjectList(c, projectID)
	if c.Query("page") != "" || c.Query("size") != "" || c.Query("q") != "" {
		return s.handleDefectsPage(c, all, ids, projectID)
	}
	list := func(projectID int64) ([]model.Defect, error) {
		return s.St.ListDefects(status, severity, featureID, projectID)
	}
	out := []model.Defect{}
	if all {
		l, err := list(projectID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := list(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

// defectsPageResp is the /defects progressive envelope (scale-readiness spec
// §3): {items: [...Defect], total, page, size} — total counts the filtered
// set under the same WHERE as the page.
type defectsPageResp struct {
	Items []model.Defect `json:"items"`
	Total int64          `json:"total"`
	Page  int            `json:"page"`
	Size  int            `json:"size"`
}

// handleDefectsPage serves the envelope shape: every filter (q, status,
// severity, feature_id, project scope) narrows in SQL via store.ListDefectsPage
// (ListDefectsPageScoped for the DR4 member-project union), fixed updated_at
// DESC ordering, page/size normalized through the shared PageQuery.
func (s *Server) handleDefectsPage(c *fiber.Ctx, all bool, ids []int64, projectID int64) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	status := c.Query("status")
	severity := c.Query("severity")
	page, _ := strconv.Atoi(c.Query("page")) // parse errors fall through to the defaults
	size, _ := strconv.Atoi(c.Query("size"))
	pq := store.PageQuery{Page: page, Size: size}.Normalize()

	var (
		rows  []model.Defect
		total int64
		err   error
	)
	if all {
		rows, total, err = s.St.ListDefectsPage(status, severity, featureID, projectID, c.Query("q"), pq.Page, pq.Size)
	} else {
		rows, total, err = s.St.ListDefectsPageScoped(status, severity, featureID, ids, c.Query("q"), pq.Page, pq.Size)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(defectsPageResp{Items: rows, Total: total, Page: pq.Page, Size: pq.Size})
}

// handleCreateDefect files a new defect (MVP: manual source only). Title, severity and a
// feature_id > 0 are required (§14.5: a defect must be born attached to a real feature —
// feature_id=0 would render it invisible in feature-scoped views); status/source are
// server-set (open/manual), never client-chosen.
func (s *Server) handleCreateDefect(c *fiber.Ctx) error {
	u, err := s.require(c, "defect:write")
	if err != nil {
		return err
	}
	var d model.Defect
	if err := c.BodyParser(&d); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(d.Title) == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "title")
	}
	if !model.ValidDefectSeverity(d.Severity) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("severity must be one of blocker|major|minor, got %q", d.Severity))
	}
	if d.FeatureID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"feature_id must reference an existing feature (> 0)")
	}
	// Project ownership check: without global authorization (via overlay), creation is
	// limited to one's own member projects (same shape as test-case creation).
	if !s.St.Allowed(u, "defect:write") {
		if _, err := s.requireProject(c, "defect:write", s.projectOfFeature(d.FeatureID)); err != nil {
			return err
		}
	}
	d.CreatedBy = u.Name
	if err := s.St.CreateDefect(&d); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "defect.create", "defect", d.ID, d.Title)
	return c.JSON(d)
}

// handleGetDefect fetches one defect with feature/repo projections (detail-page header + chips).
func (s *Server) handleGetDefect(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	d, err := s.St.GetDefect(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.DEFECT_NOT_FOUND)
	}
	return c.JSON(d)
}

// handleUpdateDefect replaces the editable fields (severity re-validated; feature_id must
// stay a positive id — the update is full-replace, so an absent/zero feature_id would
// detach the defect from its feature and orphan it; status changes go through the
// transition endpoint).
func (s *Server) handleUpdateDefect(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "defect:write", s.projectOfDefect(id))
	if err != nil {
		return err
	}
	if _, err := s.St.GetDefect(id); err != nil {
		return errcode.FailWrap(c, err, errcode.DEFECT_NOT_FOUND)
	}
	var d model.Defect
	if err := c.BodyParser(&d); err != nil {
		return bodyErr(c, err)
	}
	if !model.ValidDefectSeverity(d.Severity) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("severity must be one of blocker|major|minor, got %q", d.Severity))
	}
	if d.FeatureID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"feature_id must reference an existing feature (> 0)")
	}
	d.ID = id
	if err := s.St.UpdateDefect(&d); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "defect.update", "defect", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleTransitionDefect applies a state-machine move (body {"to": "..."}). wont_fix is
// terminal: the reopen edge wont_fix -> open is admin-only (spec §11) — a permission
// decision, so it exits PERM_DENIED 403 rather than the state code. Illegal edges surface
// as 409 DEFECT_STATE_INVALID via the sentinel binding (same shape as feature advance).
func (s *Server) handleTransitionDefect(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "defect:write", s.projectOfDefect(id))
	if err != nil {
		return err
	}
	d, err := s.St.GetDefect(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.DEFECT_NOT_FOUND)
	}
	var body struct {
		To string `json:"to"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if d.Status == "wont_fix" && body.To == "open" && !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	if err := s.St.TransitionDefect(id, body.To, u.Name, u.ID); err != nil {
		if errors.Is(err, store.ErrDefectStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleDefectEvents returns the status history of one defect (detail-page list).
func (s *Server) handleDefectEvents(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.St.GetDefect(id); err != nil {
		return errcode.FailWrap(c, err, errcode.DEFECT_NOT_FOUND)
	}
	events, err := s.St.ListDefectEvents(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(events)
}
