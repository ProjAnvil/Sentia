// execgov_handlers.go: read-only run inspection and the admin-owned policy
// surface for execution governance.
package server

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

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
		return nil, errcode.New(errcode.PERM_DENIED, "system administrator only")
	}
	return u, nil
}

// requireExecGovRight checks the admin-issued grant table, project-admin
// ownership, or the global admin bypass. projectID=0 probes global grants only.
// The global role matrix deliberately does not grant these actions: delegation
// belongs to the system/project administrator grant surface.
func (s *Server) requireExecGovRight(c *fiber.Ctx, action string, projectID int64) (*model.User, error) {
	u := userOf(c)
	admin := u != nil && (u.IsAdmin || s.St.IsSysAdmin(u))
	member := admin || s.execGovIsMember(u, projectID)
	allowed := u != nil && member && (admin ||
		s.St.ExecGovAllowed(u, action, projectID) ||
		(projectID > 0 && s.St.IsProjectAdmin(u, projectID)))
	if !allowed {
		if u != nil {
			s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, action+" "+c.Method()+" "+c.Path())
		}
		return nil, errcode.New(errcode.PERM_DENIED, action)
	}
	return u, nil
}

// requireExecGovOverview gates the project-agnostic overview route. Any global
// or project read grant is enough to enter; row scoping happens afterwards.
func (s *Server) requireExecGovOverview(c *fiber.Ctx) (*model.User, error) {
	u := userOf(c)
	allowed := u != nil && (u.IsAdmin || s.St.IsSysAdmin(u) ||
		s.St.ExecGovAllowedAny(u, store.ExecGovRead) || s.St.IsProjectAdminAny(u))
	if !allowed {
		if u != nil {
			s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
				store.ExecGovRead+" "+c.Method()+" "+c.Path())
		}
		return nil, errcode.New(errcode.PERM_DENIED, store.ExecGovRead)
	}
	return u, nil
}

// execGovIsMember enforces the product boundary: a non-admin may only touch
// executions in projects they belong to. Grant and project-admin rights narrow
// this set further; they never widen it.
func (s *Server) execGovIsMember(u *model.User, projectID int64) bool {
	if u == nil || projectID <= 0 {
		return false
	}
	for _, id := range s.St.MemberProjectIDs(u.ID) {
		if id == projectID {
			return true
		}
	}
	return false
}

// execGovReadableProjectIDs returns the member projects where the user also has
// an overview grant (global grants and project-admin ownership included).
func (s *Server) execGovReadableProjectIDs(u *model.User) ([]int64, error) {
	if u == nil {
		return nil, nil
	}
	granted, err := s.St.ExecGovGrantProjectIDs(u, store.ExecGovRead)
	if err != nil {
		return nil, err
	}
	allowed := map[int64]bool{}
	for _, id := range granted {
		allowed[id] = true
	}
	global := s.St.ExecGovAllowed(u, store.ExecGovRead, 0)
	projectAdmin := s.St.IsProjectAdminAny(u)
	out := []int64{}
	for _, id := range s.St.MemberProjectIDs(u.ID) {
		if global || projectAdmin || allowed[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// requireExecGovGrantAdmin allows system admins everywhere and platform
// project admins to issue project-scoped grants.
func (s *Server) requireExecGovGrantAdmin(c *fiber.Ctx, scope string, projectID int64) (*model.User, error) {
	u := userOf(c)
	allowed := u != nil && (u.IsAdmin || s.St.IsSysAdmin(u) ||
		(scope == "project" && s.execGovIsMember(u, projectID) && s.St.IsProjectAdmin(u, projectID)))
	if !allowed {
		if u != nil {
			s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, "execgov:grant "+c.Method()+" "+c.Path())
		}
		return nil, errcode.New(errcode.PERM_DENIED, "execgov:grant")
	}
	return u, nil
}

// denyExecGovGrant records the denial consistently for grant list/write paths.
func (s *Server) denyExecGovGrant(c *fiber.Ctx, u *model.User) error {
	if u != nil {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0, "execgov:grant "+c.Method()+" "+c.Path())
	}
	return errcode.New(errcode.PERM_DENIED, "execgov:grant")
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

// execGovStats is the read model behind the overview dashboard. Outcome points
// cover the last seven UTC days; duration points report mean and p95 seconds
// for runs that finished in the same window.
type execGovStats struct {
	Running       int64                  `json:"running"`
	Finished      int64                  `json:"finished"`
	Failed        int64                  `json:"failed"`
	Timeout       int64                  `json:"timeout"`
	Outcomes      []execGovOutcomePoint  `json:"outcomes"`
	DurationTrend []execGovDurationPoint `json:"duration_trend"`
}

type execGovOutcomePoint struct {
	Date    string `json:"date"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
}

type execGovDurationPoint struct {
	Date       string  `json:"date"`
	AvgSeconds float64 `json:"avg_seconds"`
	P95Seconds float64 `json:"p95_seconds"`
}

type execGovStatsRow struct {
	StartedAt         time.Time
	FinishedAt        *time.Time
	Status            string
	TerminationReason string
}

// execGovDashboardStats derives counters and seven-day series from the same
// visibility-scoped query as the run list, so filters and charts never disagree.
func execGovDashboardStats(scope func() *gorm.DB, now time.Time) (execGovStats, error) {
	out := execGovStats{
		Outcomes:      []execGovOutcomePoint{},
		DurationTrend: []execGovDurationPoint{},
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	since := day.AddDate(0, 0, -6)
	outcomes := map[string]*execGovOutcomePoint{}
	durations := map[string][]float64{}
	for i := 0; i < 7; i++ {
		date := since.AddDate(0, 0, i).Format("2006-01-02")
		outcomes[date] = &execGovOutcomePoint{Date: date}
		durations[date] = []float64{}
	}
	rows := []execGovStatsRow{}
	if err := scope().Where("started_at >= ?", since).
		Select("started_at", "finished_at", "status", "termination_reason").
		Find(&rows).Error; err != nil {
		return out, err
	}
	for _, row := range rows {
		date := row.StartedAt.UTC().Format("2006-01-02")
		point, ok := outcomes[date]
		if !ok {
			continue
		}
		if row.Status == "success" {
			point.Success++
		} else if row.Status != "running" {
			point.Failed++
		}
		if row.FinishedAt == nil {
			continue
		}
		seconds := row.FinishedAt.UTC().Sub(row.StartedAt.UTC()).Seconds()
		if seconds >= 0 {
			durations[date] = append(durations[date], seconds)
		}
	}
	for i := 0; i < 7; i++ {
		date := since.AddDate(0, 0, i).Format("2006-01-02")
		out.Outcomes = append(out.Outcomes, *outcomes[date])
		values := durations[date]
		point := execGovDurationPoint{Date: date}
		if len(values) > 0 {
			var total float64
			for _, v := range values {
				total += v
			}
			point.AvgSeconds = total / float64(len(values))
			sort.Float64s(values)
			idx := int(math.Ceil(0.95*float64(len(values)))) - 1
			if idx < 0 {
				idx = 0
			}
			point.P95Seconds = values[idx]
		}
		out.DurationTrend = append(out.DurationTrend, point)
	}
	return out, nil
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

// handleListExecGovRuns lists governed runs visible to the caller. Global
// grants see everything; project grants see only their granted projects.
func (s *Server) handleListExecGovRuns(c *fiber.Ctx) error {
	u, err := s.requireExecGovOverview(c)
	if err != nil {
		return err
	}
	kind := c.Query("kind")
	projectFilter := c.QueryInt("project_id")
	limit := execGovListLimit(c)
	unrestricted := u.IsAdmin || s.St.IsSysAdmin(u)
	visibleProjects := []int64{-1}
	if !unrestricted {
		ids, err := s.execGovReadableProjectIDs(u)
		if err != nil {
			return bodyErr(c, err)
		}
		if len(ids) > 0 {
			visibleProjects = ids
		}
	}
	scope := func() *gorm.DB {
		q := s.St.DB().Model(&model.ExecGovRun{})
		if kind != "" {
			q = q.Where("kind = ?", kind)
		}
		if projectFilter > 0 {
			q = q.Where("project_id = ?", projectFilter)
		}
		if !unrestricted {
			q = q.Where("project_id IN ?", visibleProjects)
		}
		return q
	}
	var total int64
	if err := scope().Count(&total).Error; err != nil {
		return bodyErr(c, err)
	}
	runs := []model.ExecGovRun{}
	if err := scope().Order("started_at DESC").Limit(limit).Find(&runs).Error; err != nil {
		return bodyErr(c, err)
	}
	now := time.Now().UTC()
	since := now.Add(-24 * time.Hour)
	stats, err := execGovDashboardStats(scope, now)
	if err != nil {
		return bodyErr(c, err)
	}
	_ = scope().Where("status = ?", "running").Count(&stats.Running).Error
	_ = scope().Where("started_at >= ? AND status = ?", since, "success").Count(&stats.Finished).Error
	_ = scope().Where("started_at >= ? AND status = ?", since, "failed").Count(&stats.Failed).Error
	_ = scope().Where("started_at >= ? AND termination_reason IN ?", since,
		[]string{string(execgov.ReasonWallClockTimeout), string(execgov.ReasonIdleTimeout)}).Count(&stats.Timeout).Error
	for i := range runs {
		end := now
		if runs[i].FinishedAt != nil && runs[i].FinishedAt.After(runs[i].StartedAt) {
			end = *runs[i].FinishedAt
		}
		runs[i].DurationMS = end.Sub(runs[i].StartedAt).Milliseconds()
		if runs[i].DurationMS < 0 {
			runs[i].DurationMS = 0
		}
	}
	return c.JSON(fiber.Map{"runs": runs, "total": total, "stats": stats})
}

// handleStopExecGovRun cancels one in-process governed run.
func (s *Server) handleStopExecGovRun(c *fiber.Ctx) error {
	runID := c.Params("id")
	var run model.ExecGovRun
	if err := s.St.DB().Where("id = ?", runID).Limit(1).Find(&run).Error; err != nil {
		return bodyErr(c, err)
	}
	if run.ID == "" {
		return errcode.Fail(c, errcode.NOT_FOUND)
	}
	u, err := s.requireExecGovRight(c, store.ExecGovStop, run.ProjectID)
	if err != nil {
		return err
	}
	if !execgov.CancelRun(runID) {
		return errcode.Fail(c, errcode.NOT_FOUND, "run is no longer active")
	}
	s.St.Audit(u.ID, u.Name, "execgov.stop", "agent_run", 0, runID)
	return c.JSON(fiber.Map{"ok": true})
}

// handleListExecGovGrants lists admin-issued overview/stop grants. System
// admins see every scope; project admins see only grants inside projects they
// administer and never global rows.
func (s *Server) handleListExecGovGrants(c *fiber.Ctx) error {
	scope := c.Query("scope")
	projectID := int64(c.QueryInt("project_id"))
	u := userOf(c)
	if u == nil {
		return s.denyExecGovGrant(c, nil)
	}
	if u.IsAdmin || s.St.IsSysAdmin(u) {
		rows, err := s.St.ListExecGovGrants(scope, projectID)
		if err != nil {
			return bodyErr(c, err)
		}
		return c.JSON(fiber.Map{"grants": rows})
	}
	// A project admin never sees global grants.
	if scope == "global" {
		return s.denyExecGovGrant(c, u)
	}
	if projectID > 0 {
		if !s.execGovIsMember(u, projectID) || !s.St.IsProjectAdmin(u, projectID) {
			return s.denyExecGovGrant(c, u)
		}
		rows, err := s.St.ListExecGovGrants(scope, projectID)
		if err != nil {
			return bodyErr(c, err)
		}
		return c.JSON(fiber.Map{"grants": rows})
	}
	if !s.St.IsProjectAdminAny(u) {
		return s.denyExecGovGrant(c, u)
	}
	// project_admin owns every project's materials domain, so it sees all
	// project-scoped grants but never global grants.
	listScope := scope
	if listScope == "" {
		listScope = "project"
	}
	rows, err := s.St.ListExecGovGrants(listScope, projectID)
	if err != nil {
		return bodyErr(c, err)
	}
	memberProjects := map[int64]bool{}
	for _, id := range s.St.MemberProjectIDs(u.ID) {
		memberProjects[id] = true
	}
	visible := []model.ExecGovGrant{}
	for _, row := range rows {
		if memberProjects[row.ProjectID] {
			visible = append(visible, row)
		}
	}
	return c.JSON(fiber.Map{"grants": visible})
}

// handlePutExecGovGrants issues or revokes one role/user grant.
func (s *Server) handlePutExecGovGrants(c *fiber.Ctx) error {
	var body model.ExecGovGrant
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireExecGovGrantAdmin(c, body.Scope, body.ProjectID)
	if err != nil {
		return err
	}
	if body.Action != store.ExecGovRead && body.Action != store.ExecGovStop {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "action must be execgov:read or execgov:stop")
	}
	if err := s.St.SetExecGovGrant(body); err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, err.Error())
	}
	verb := "revoked"
	if body.Allowed {
		verb = "granted"
	}
	s.St.Audit(u.ID, u.Name, "execgov.grant", "execgov_grant", 0,
		fmt.Sprintf("%s %s %s %s", verb, body.PrincipalType, body.PrincipalRole, body.Action))
	return c.JSON(fiber.Map{"ok": true})
}

// handleListExecGovEvents streams one run's events after a seq cursor and
// includes the run's current status and termination reason.
func (s *Server) handleListExecGovEvents(c *fiber.Ctx) error {
	runID := c.Params("id")
	var run model.ExecGovRun
	if err := s.St.DB().Where("id = ?", runID).First(&run).Error; err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.Fail(c, errcode.NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	if _, err := s.requireExecGovRight(c, store.ExecGovRead, run.ProjectID); err != nil {
		return err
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
