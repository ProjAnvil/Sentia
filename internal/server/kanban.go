// Group membership determines the available boards; project scope limits their cards.
package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// The order doubles as the default-view fallback.
func (s *Server) kanbanViewsOf(u *model.User) []string {
	var out []string
	allow := func(v string, ok bool) {
		if ok {
			out = append(out, v)
		}
	}
	allow("pm", u.IsAdmin || s.groupOfUser(u, "product"))
	allow("dev", u.IsAdmin || s.groupOfUser(u, "development") || s.groupOfUser(u, "architect"))
	allow("qa", u.IsAdmin || s.groupOfUser(u, "testing") || s.groupOfUser(u, "development"))
	allow("ops", u.IsAdmin || s.groupOfUser(u, "operations"))
	return out
}

// kanbanColumns returns the ordered column ids of one view (spec §2). Titles are the
// frontend dictionary's job — the payload carries ids only.
func kanbanColumns(view string) []string {
	switch view {
	case "pm":
		return []string{"not_started", "development", "testing", "acceptance", "released"}
	case "dev":
		return []string{"design", "development", "done"}
	case "qa":
		return []string{"pending", "testing", "regression", "passed"}
	case "ops":
		return []string{"preparing", "pending_release", "deploying", "released"}
	}
	return nil
}

// handleKanban serves GET /api/kanban?view=pm|dev|qa|ops&mine=1[&project_id=].
func (s *Server) handleKanban(c *fiber.Ctx) error {
	u := userOf(c)
	if u == nil {
		return errcode.Fail(c, errcode.AUTH_UNAUTHENTICATED, "authentication required")
	}
	views := s.kanbanViewsOf(u)
	if len(views) == 0 {
		return errcode.Fail(c, errcode.PERM_DENIED, "no kanban view available for your groups")
	}
	view := c.Query("view")
	if view == "" {
		// Default view: the active group's board, else the first allowed (spec §5.2).
		view = views[0]
		groupView := map[string]string{"product": "pm", "development": "dev", "architect": "dev", "testing": "qa", "operations": "ops"}
		if v, ok := groupView[u.ActiveGroup]; ok {
			for _, av := range views {
				if av == v {
					view = v
					break
				}
			}
		}
	}
	allowed := false
	for _, v := range views {
		if v == view {
			allowed = true
			break
		}
	}
	if !allowed {
		if kanbanColumns(view) == nil {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "view must be one of pm|dev|qa|ops")
		}
		return errcode.Fail(c, errcode.PERM_DENIED, "view not available for your groups: "+view)
	}
	mine := c.Query("mine") == "1" || c.Query("mine") == "true"
	columns := kanbanColumns(view)
	var q int64
	if v := c.Query("project_id"); v != "" {
		q, _ = strconv.ParseInt(v, 10, 64)
	}
	ids, all := s.scopeProjectList(c, q)
	if all && q > 0 {
		ids, all = []int64{q}, false
	}

	var cards []store.KanbanCard
	var err error
	var name string
	var uid int64
	if mine {
		name, uid = u.Name, u.ID
	}
	switch view {
	case "pm":
		cards, err = s.St.KanbanPMBoard(ids, all, name)
	case "dev":
		cards, err = s.St.KanbanDevBoard(ids, all, uid)
	case "qa":
		if c.Query("defects") == "1" {
			columns = []string{"open", "fixing", "verification", "closed"}
			cards, err = s.St.KanbanQABoard(ids, all, name, uid)
		} else {
			cards, err = s.St.KanbanTestBoard(ids, all, uid)
		}
	case "ops":
		cards, err = s.St.KanbanOpsBoard(ids, all, name)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	cards, truncated := store.TruncateKanbanColumns(cards)
	return c.JSON(fiber.Map{
		"view": view, "mine": mine, "truncated": truncated,
		"columns": columns, "cards": cards, "views": views,
	})
}
