package server

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/kb"
	"sentia/internal/model"
)

// kbProjectFromBody reads the project id every KB status write carries. The
// project is explicit: Sentia has no global KB list, so every action is
// scoped to one project.
func kbProjectFromBody(c *fiber.Ctx) (int64, error) {
	var body struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return 0, err
	}
	if body.ProjectID <= 0 {
		return 0, errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id is required")
	}
	return body.ProjectID, nil
}

// kbIndexForStatus resolves an engine KB id to its stored index row within one
// project. Manual bases carry their base id; the docs KB is identified by kind
// and owner, never by kind alone: "docs" is not globally unique.
func (s *Server) kbIndexForStatus(kbID string, projectID int64) (model.KBIndex, bool) {
	var row model.KBIndex
	if id, ok := strings.CutPrefix(kbID, "base-"); ok {
		baseID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return row, false
		}
		var base model.KBBase
		if err := s.St.DB().Where("project_id = ? AND id = ?", projectID, baseID).First(&base).Error; err != nil {
			return row, false
		}
		if err := s.St.DB().Where("id = ?", base.IndexID).First(&row).Error; err != nil {
			return row, false
		}
		return row, true
	}
	if err := s.St.DB().Where("kind = ? AND root_project_id = ?", kbID, projectID).First(&row).Error; err != nil {
		return row, false
	}
	return row, true
}

// handleKBStatus reports each project KB's engine status, changed-file count,
// build time and check interval. It is a read: no status check writes an index.
func (s *Server) handleKBStatus(c *fiber.Ctx) error {
	raw := c.Query("project_id")
	projectID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || projectID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id is required")
	}
	if _, err := s.requireProject(c, "feature:read", projectID); err != nil {
		return err
	}
	if s.KB == nil {
		return errcode.Fail(c, errcode.KB_ENGINE_UNAVAILABLE)
	}
	states, err := s.KB.Statuses(c.Context(), projectID, false)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.KB_ENGINE_UNAVAILABLE, err)
	}
	views := kb.MapEngineStatus(states)
	for i := range views {
		if row, ok := s.kbIndexForStatus(states[i].KB, projectID); ok {
			views[i].MaterialHash = row.MaterialHash
			views[i].IndexedHash = row.IndexedHash
			views[i].LastError = row.LastError
			if views[i].BuiltAt.IsZero() && !row.BuiltAt.IsZero() {
				views[i].BuiltAt = row.BuiltAt
			}
			// A manual writer marks its own KB while the engine's cheap status
			// still describes the published version. Show the host marker; the
			// build time and chunks stay the engine's.
			switch row.Status {
			case kb.StatusBuilding, kb.StatusUpdating, kb.StatusNeedsRebuild,
				kb.StatusNotBuilt, kb.StatusFailed:
				views[i].Status = row.Status
			}
		}
	}
	minutes, err := s.St.KBSchedule(projectID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(struct {
		Statuses        []kb.KBStatusView `json:"statuses"`
		IntervalMinutes int               `json:"interval_minutes"`
	}{Statuses: views, IntervalMinutes: minutes})
}

// handleKBSync applies pending changes and real file changes now.
func (s *Server) handleKBSync(c *fiber.Ctx) error {
	projectID, err := kbProjectFromBody(c)
	if err != nil {
		return err
	}
	u, err := s.requireProject(c, "kb:write", projectID)
	if err != nil {
		return err
	}
	if s.KB == nil {
		return errcode.Fail(c, errcode.KB_ENGINE_UNAVAILABLE)
	}
	result, err := s.KB.SyncNow(c.Context(), projectID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.sync.manual", "kb", 0,
		fmt.Sprintf("project=%d changes=%d files=%d updates=%d needs_rebuild=%d duration=%s",
			projectID, result.Changes, result.Files, result.Updates, result.NeedsRebuild, result.Duration))
	return c.JSON(result)
}

// handleKBSchedule writes the project's check interval.
func (s *Server) handleKBSchedule(c *fiber.Ctx) error {
	projectID, err := kbProjectFromBody(c)
	if err != nil {
		return err
	}
	if _, err := s.requireProject(c, "kb:write", projectID); err != nil {
		return err
	}
	var body struct {
		Minutes int `json:"minutes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Minutes <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "minutes must be positive")
	}
	if err := s.St.SetKBSchedule(projectID, body.Minutes); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"project_id": projectID, "minutes": body.Minutes})
}

// handleKBVerify reconciles a deep engine check with the S1.5 folder hash.
// A hash mismatch that the deep check cannot explain marks that one KB as
// needing a manual rebuild; no index is created or rebuilt here.
func (s *Server) handleKBVerify(c *fiber.Ctx) error {
	projectID, err := kbProjectFromBody(c)
	if err != nil {
		return err
	}
	u, err := s.requireProject(c, "kb:write", projectID)
	if err != nil {
		return err
	}
	if s.KB == nil {
		return errcode.Fail(c, errcode.KB_ENGINE_UNAVAILABLE)
	}
	states, err := s.KB.Statuses(c.Context(), projectID, true)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.KB_ENGINE_UNAVAILABLE, err)
	}
	views := kb.MapEngineStatus(states)
	for i := range views {
		row, ok := s.kbIndexForStatus(states[i].KB, projectID)
		if !ok {
			continue
		}
		if err := kb.ReconcileStatusView(&views[i], row.RootPath, row.IndexedHash, row.LastError); err != nil {
			return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED, err)
		}
		if views[i].HashMismatch && views[i].ChangedFiles == 0 && views[i].Status != kb.StatusNeedsRebuild {
			views[i].Status = kb.StatusNeedsRebuild
			row.Status = kb.StatusNeedsRebuild
			row.MaterialHash = views[i].MaterialHash
			if err := s.St.DB().Save(&row).Error; err != nil {
				return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
			}
		}
	}
	s.St.Audit(u.ID, u.Name, "kb.verify", "kb", 0, "project="+itoa64(projectID))
	return c.JSON(struct {
		Statuses []kb.KBStatusView `json:"statuses"`
	}{Statuses: views})
}

// handleKBMaterialize regenerates every feature's documents from the database
// without touching an index. It is the repair path for a broken docs folder.
func (s *Server) handleKBMaterialize(c *fiber.Ctx) error {
	projectID, err := kbProjectFromBody(c)
	if err != nil {
		return err
	}
	u, err := s.requireProject(c, "kb:write", projectID)
	if err != nil {
		return err
	}
	features, err := s.St.ListFeatures(projectID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	var project model.Project
	if err := s.St.DB().Select("key").Where("id = ?", projectID).First(&project).Error; err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	docsRoot := s.docsKBRoot(project.Key)
	files := 0
	for _, feature := range features {
		written, err := kb.MaterializeFeature(s.St, docsRoot, feature.ID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED, err)
		}
		files += len(written)
	}
	s.St.Audit(u.ID, u.Name, "kb.materialize", "kb", 0,
		"project="+itoa64(projectID)+" features="+itoa64(int64(len(features)))+" files="+itoa64(int64(files)))
	return c.JSON(fiber.Map{"features": len(features), "files": files})
}
