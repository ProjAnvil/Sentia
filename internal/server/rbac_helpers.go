// rbac_helpers.go RBAC v2 项目维度辅助（规格 2026-11-11-rbac-menus-project-scope §3）：
// 资源 → projectID 反查与「任意项目叠加」判定，供写路径 requireProject 使用。
package server

import (
	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

// projectOfFeature feature → project（不存在返回 0，叠加不生效=仅全局判定）。
func (s *Server) projectOfFeature(id int64) int64 {
	f, err := s.St.GetFeature(id)
	if err != nil {
		return 0
	}
	return f.ProjectID
}

// projectOfRequirement requirement → feature → project。
func (s *Server) projectOfRequirement(id int64) int64 {
	var r model.Requirement
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&r).Error; err != nil || r.ID == 0 {
		return 0
	}
	return s.projectOfFeature(r.FeatureID)
}

// projectOfSystemRequirement sysreq → feature → project。
func (s *Server) projectOfSystemRequirement(id int64) int64 {
	var sr model.SystemRequirement
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&sr).Error; err != nil || sr.ID == 0 {
		return 0
	}
	return s.projectOfFeature(sr.FeatureID)
}

// projectOfRepo repo → project。
func (s *Server) projectOfRepo(id int64) int64 {
	r, err := s.St.GetRepo(id)
	if err != nil {
		return 0
	}
	return r.ProjectID
}

// projectOfSprint sprint → project。
func (s *Server) projectOfSprint(id int64) int64 {
	var sp model.Sprint
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&sp).Error; err != nil || sp.ID == 0 {
		return 0
	}
	return sp.ProjectID
}

// projectOfTestCase 用例经 feature 归属项目。
func (s *Server) projectOfTestCase(id int64) int64 {
	var tc model.TestCase
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&tc).Error; err != nil || tc.ID == 0 {
		return 0
	}
	return s.projectOfFeature(tc.FeatureID)
}

// projectOfRelease 发布单经 feature 归属项目。
func (s *Server) projectOfRelease(id int64) int64 {
	var rel model.Release
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&rel).Error; err != nil || rel.ID == 0 {
		return 0
	}
	return s.projectOfFeature(rel.FeatureID)
}

// requireAnyProject 项目无关工具端点（fs/browse、scan-disk）：全局允许 ∨ 任一
// 成员角色叠加允许。
func (s *Server) requireAnyProject(c *fiber.Ctx, action string) (*model.User, error) {
	u := userOf(c)
	if !s.St.AllowedAnyProject(u, action) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, action+" "+c.Method()+" "+c.Path())
		return nil, fiber.NewError(fiber.StatusForbidden, "无权限执行 "+action)
	}
	return u, nil
}

// projectOfDatabase 数据源经 repo 归属项目。
func (s *Server) projectOfDatabase(id int64) int64 {
	var d model.Database
	if err := s.St.DB().Where("id = ?", id).Limit(1).Find(&d).Error; err != nil || d.ID == 0 {
		return 0
	}
	return s.projectOfRepo(d.RepoID)
}

// projectOfDesign 设计物料（enum/database）经 repo 归属项目；行来自
// GetDesign（不存在返回 0，叠加不生效=仅全局判定）。
func (s *Server) projectOfDesign(row any) int64 {
	switch r := row.(type) {
	case *model.EnumDesign:
		return s.projectOfRepo(r.RepoID)
	case *model.DatabaseDesign:
		return s.projectOfRepo(r.RepoID)
	}
	return 0
}
