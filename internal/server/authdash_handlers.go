// authdash_handlers.go: session endpoints (login/logout/me/menus) + the dashboard aggregate.
package server

import (
	"sentia/internal/errcode"
	"sentia/internal/knotapi"
	"sentia/internal/model"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// ---------- Auth ----------

func (s *Server) handleLogin(c *fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	u, err := s.St.GetUserByEmail(body.Email)
	if err != nil || s.St.CheckPassword(u, body.Password) != nil {
		if err == nil {
			s.St.Audit(u.ID, u.Name, "auth.login.failed", "user", u.ID, "")
		}
		return errcode.Fail(c, errcode.AUTH_INVALID_CREDENTIALS)
	}
	token, err := s.issueToken(u)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "auth.login", "user", u.ID, "")
	// first_run: no non-admin member exists yet — the /onboard wizard gate (spec §4.1)
	firstRun := false
	if has, err := s.St.HasNonAdminUser(); err == nil {
		firstRun = !has
	}
	return c.JSON(fiber.Map{"token": token, "user": u, "first_run": firstRun})
}

// issueToken wraps the JWT manager; the store session path stays for Server
// values built directly in tests (no New() call).
func (s *Server) issueToken(u *model.User) (string, error) {
	if s.Auth != nil {
		return s.Auth.Issue(u)
	}
	return s.St.CreateSession(u.ID)
}

func (s *Server) handleLogout(c *fiber.Ctx) error {
	token := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	if s.Auth != nil {
		_ = s.Auth.Revoke(token)
	} else {
		_ = s.St.DeleteSession(token)
	}
	c.ClearCookie("sentia_token")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleMe(c *fiber.Ctx) error {
	u := userOf(c)
	groups, _ := s.St.GroupsOf(u.ID)
	firstRun := false
	if has, err := s.St.HasNonAdminUser(); err == nil {
		firstRun = !has
	}
	return c.JSON(fiber.Map{
		"user": u, "groups": groups, "llm_available": s.LLM.Available(), "first_run": firstRun,
		"granted_actions": s.St.EffectiveActions(u),
	})
}

// handleMenus returns the menus visible to the current user (RBAC v2 DR1: global uses only the
// global matrix, project allows overlays). The frontend fetches it at login, caches it, and treats it as the sole source for the sidebar and settings sections.
func (s *Server) handleMenus(c *fiber.Ctx) error {
	menus, err := s.St.VisibleMenus(userOf(c))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(menus)
}

func (s *Server) handleDashboard(c *fiber.Ctx) error {
	ids, all := s.scopeProjectList(c, queryInt64(c, "project_id"))
	allowed := map[int64]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	feats, err := s.St.ListFeatures(0)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if !all {
		kept := make([]model.Feature, 0, len(feats))
		for _, f := range feats {
			if allowed[f.ProjectID] {
				kept = append(kept, f)
			}
		}
		feats = kept
	}
	byState := map[string]int{}
	for _, f := range feats {
		byState[f.State]++
	}
	cycle, _ := s.St.FeatureCycleStats()
	repos, _ := s.St.ListRepos(0)
	if !all {
		kept := make([]model.Repo, 0, len(repos))
		for _, r := range repos {
			if allowed[r.ProjectID] {
				kept = append(kept, r)
			}
		}
		repos = kept
	}
	apiCount, _ := knotapi.CountAPIs(s.St.DB())
	probes, _ := s.St.ListProbes()
	process := s.St.ProcessStats()
	return c.JSON(fiber.Map{
		"features_by_state": byState, "feature_total": len(feats),
		"cycle": cycle, "repo_count": len(repos), "api_count": apiCount,
		"probe_count": len(probes), "process": process,
	})
}
