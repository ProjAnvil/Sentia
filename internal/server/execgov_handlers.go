// execgov_handlers.go: read-only run inspection and the admin-owned policy
// surface for execution governance.
package server

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"sentia/internal/errcode"
	"sentia/internal/execgov"
	"sentia/internal/model"
	"sentia/internal/store"
)

// requireExecGovAdmin allows built-in and role-based system administrators with
// the matrix:write action.
func (s *Server) requireExecGovAdmin(c *fiber.Ctx) (*model.User, error) {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return nil, err
	}
	if u == nil || (!u.IsAdmin && !s.St.IsSysAdmin(u)) {
		return nil, errcode.Fail(c, errcode.PERM_DENIED, "system administrator only")
	}
	return u, nil
}

// execGovListLimit resolves a list query's limit with a safe default and cap.
func execGovListLimit(c *fiber.Ctx) int {
	limit := c.QueryInt("limit")
	if limit <= 0 {
		return 100
	}
	if limit > 500 {
		return 500
	}
	return limit
}

// loadExecGovConfig reads the stored blob hot, falling back to defaults when
// unconfigured. A malformed blob is a transport/data error, not a bad request.
func (s *Server) loadExecGovConfig() (execgov.Config, error) {
	raw := s.St.GetSetting(execgov.SettingKey)
	if raw == "" {
		return execgov.DefaultConfig(), nil
	}
	cfg, err := execgov.Parse([]byte(raw))
	if err != nil {
		return execgov.DefaultConfig(), nil
	}
	cfg = cfg.Normalize()
	if err := execgov.Validate(cfg); err != nil {
		return execgov.DefaultConfig(), nil
	}
	return cfg, nil
}

// handleGetExecGovPolicies returns the active config and the shipped defaults.
func (s *Server) handleGetExecGovPolicies(c *fiber.Ctx) error {
	if _, err := s.require(c, "feature:read"); err != nil {
		return err
	}
	cfg, err := s.loadExecGovConfig()
	if err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{
		"config":   cfg,
		"defaults": execgov.DefaultConfig(),
	})
}

// handlePutExecGovPolicies validates and persists a complete policy blob.
func (s *Server) handlePutExecGovPolicies(c *fiber.Ctx) error {
	u, err := s.requireExecGovAdmin(c)
	if err != nil {
		return err
	}
	var cfg execgov.Config
	if err := c.BodyParser(&cfg); err != nil {
		return bodyErr(c, errors.New("invalid execgov config body"))
	}
	cfg = cfg.Normalize()
	if err := execgov.Validate(cfg); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err.Error())
	}
	raw, err := execgov.Marshal(cfg)
	if err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetSetting(execgov.SettingKey, string(raw)); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "settings.update", "setting", 0, execgov.SettingKey)
	return c.JSON(fiber.Map{"ok": true})
}

// handleListExecGovRuns lists governed runs with an optional kind filter.
func (s *Server) handleListExecGovRuns(c *fiber.Ctx) error {
	if _, err := s.require(c, "feature:read"); err != nil {
		return err
	}
	kind := c.Query("kind")
	limit := execGovListLimit(c)
	runs, err := s.St.ListExecGovRuns(kind, limit)
	if err != nil {
		return bodyErr(c, err)
	}
	query := s.St.DB().Model(&model.ExecGovRun{})
	if kind != "" {
		query = query.Where("kind = ?", kind)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"runs": runs, "total": total})
}

// handleListExecGovEvents streams one run's events after a seq cursor and
// includes the run's current status and termination reason.
func (s *Server) handleListExecGovEvents(c *fiber.Ctx) error {
	if _, err := s.require(c, "feature:read"); err != nil {
		return err
	}
	runID := c.Params("id")
	var run model.ExecGovRun
	if err := s.St.DB().Where("id = ?", runID).First(&run).Error; err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.Fail(c, errcode.NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	after := c.QueryInt("after")
	if after < 0 {
		after = 0
	}
	events, err := s.St.ListExecGovEventsAfter(runID, int64(after), execGovListLimit(c))
	if err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{
		"events":             events,
		"status":             run.Status,
		"termination_reason": run.TerminationReason,
	})
}
