// rbac_helpers.go: RBAC v2 project-dimension helpers (spec 2026-11-11-rbac-menus-project-scope §3):
// resource -> projectID lookup and the "any project overlay" decision, used by write-path requireProject.
package server

import (
	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
)

// projectOfFeature: feature -> project (0 when missing; overlay inert = global-matrix-only decision).
func (s *Server) projectOfFeature(id int64) int64 {
	f, err := s.St.GetFeature(id)
	if err != nil {
		return 0
	}
	return f.ProjectID
}

// projectOfRequirement requirement → feature → project.
func (s *Server) projectOfRequirement(id int64) int64 {
	var r model.Requirement
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&r).Error; err != nil || r.ID == 0 {
		return 0
	}
	return s.projectOfFeature(r.FeatureID)
}

// projectOfSystemRequirement sysreq → feature → project.
func (s *Server) projectOfSystemRequirement(id int64) int64 {
	var sr model.SystemRequirement
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&sr).Error; err != nil || sr.ID == 0 {
		return 0
	}
	return s.projectOfFeature(sr.FeatureID)
}

// projectOfRepo repo → project.
func (s *Server) projectOfRepo(id int64) int64 {
	r, err := s.St.GetRepo(id)
	if err != nil {
		return 0
	}
	return r.ProjectID
}

// projectOfSprint sprint → project.
func (s *Server) projectOfSprint(id int64) int64 {
	var sp model.Sprint
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&sp).Error; err != nil || sp.ID == 0 {
		return 0
	}
	return sp.ProjectID
}

// projectOfTestCase: test case -> project via its feature.
func (s *Server) projectOfTestCase(id int64) int64 {
	var tc model.TestCase
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&tc).Error; err != nil || tc.ID == 0 {
		return 0
	}
	return s.projectOfFeature(tc.FeatureID)
}

// projectOfDefect: defect -> feature -> project.
func (s *Server) projectOfDefect(id int64) int64 {
	var d model.Defect
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&d).Error; err != nil || d.ID == 0 {
		return 0
	}
	return s.projectOfFeature(d.FeatureID)
}

// projectOfRelease: release record -> project via its feature.
func (s *Server) projectOfRelease(id int64) int64 {
	var rel model.Release
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&rel).Error; err != nil || rel.ID == 0 {
		return 0
	}
	return s.projectOfFeature(rel.FeatureID)
}

// projectOfRun: workflow run -> feature -> project. Used by gate decision handlers
// so approve/reject/branch/assign/pause/resume/rerun stay inside the run's project.
func (s *Server) projectOfRun(id int64) int64 {
	r, err := s.St.GetRun(id)
	if err != nil {
		return 0
	}
	return s.projectOfFeature(r.FeatureID)
}

// projectOfPipeline: coding pipeline -> feature -> project.
func (s *Server) projectOfPipeline(id int64) int64 {
	var p model.AgentPipeline
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&p).Error; err != nil || p.ID == 0 {
		return 0
	}
	return s.projectOfFeature(p.FeatureID)
}

// projectOfDefectDraft: review-agent draft -> feature -> project.
func (s *Server) projectOfDefectDraft(id int64) int64 {
	var d model.DefectDraft
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&d).Error; err != nil || d.ID == 0 {
		return 0
	}
	if d.FeatureID > 0 {
		return s.projectOfFeature(d.FeatureID)
	}
	if d.PipelineID > 0 {
		return s.projectOfPipeline(d.PipelineID)
	}
	return 0
}

// requireRunProject resolves the :id route param as a workflow run and enforces
// the project dimension for gate/run mutations. AllowedWithProject makes project
// membership mandatory for every non-sysadmin principal.
func (s *Server) requireRunProject(c *fiber.Ctx, action string) (*model.User, int64, error) {
	rid, err := idParam(c, "id")
	if err != nil {
		return nil, 0, bodyErr(c, err)
	}
	u, err := s.requireProject(c, action, s.projectOfRun(rid))
	if err != nil {
		return nil, 0, err
	}
	return u, rid, nil
}

// requireProjectOwner: the 2026-11-20 project-owner ruling — a project's content and
// configuration (update, member lead designation) belong to its owner and sysadmins;
// maintainers and function leads work the project's entities but cannot change its settings.
func (s *Server) requireProjectOwner(c *fiber.Ctx, projectID int64) (*model.User, error) {
	u := userOf(c)
	if u.IsAdmin || s.St.IsSysAdmin(u) || s.St.IsProjectOwner(u.ID, projectID) {
		return u, nil
	}
	s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, "project-owner "+c.Method()+" "+c.Path())
	return nil, errcode.New(errcode.PERM_DENIED, "project owner")
}

// requireAnyProject: project-agnostic tool endpoints (fs/browse, scan-disk): global allows OR any
// member-role overlay allows.
func (s *Server) requireAnyProject(c *fiber.Ctx, action string) (*model.User, error) {
	u := userOf(c)
	if !s.St.AllowedAnyProject(u, action) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, action+" "+c.Method()+" "+c.Path())
		return nil, errcode.New(errcode.PERM_DENIED, action)
	}
	return u, nil
}

// projectOfDatabase: datasource -> project via its repo.
func (s *Server) projectOfDatabase(id int64) int64 {
	var d model.Database
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&d).Error; err != nil || d.ID == 0 {
		return 0
	}
	return s.projectOfRepo(d.RepoID)
}

// projectOfDesign: design material (enum/database/redis_key) -> project via its repo; the row comes from
// GetDesign (0 when missing; overlay inert = global-matrix-only decision).
func (s *Server) projectOfDesign(row any) int64 {
	switch r := row.(type) {
	case *model.EnumDesign:
		return s.projectOfRepo(r.RepoID)
	case *model.DatabaseDesign:
		return s.projectOfRepo(r.RepoID)
	case *model.RedisKeyDesign:
		return s.projectOfRepo(r.RepoID)
	}
	return 0
}
