// kanban.go: group kanban boards (spec 2026-11-19-kanban-group-board §3/§5) — one endpoint,
// three role views. View visibility is group-based (admin sees all): pm=product,
// dev=development+architect, qa=testing+development; the frontend mirrors this from
// /auth/me groups but the server-side check is the authority (spec §5.1).
package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// kanbanViewsOf lists the views a user may see, in the fixed pm→dev→qa order
// (spec §5.1/§5.2 — the order doubles as the default-view fallback).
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
	return out
}

// kanbanColumns returns the ordered column ids of one view (spec §2). Titles are the
// frontend dictionary's job — the payload carries ids only.
func kanbanColumns(view string) []string {
	switch view {
	case "pm":
		return append([]string{store.KanbanPMColumnNoRun},
			"B1", "B2", "B3", "B4", "B5", "B6", "B7", "B8",
			store.KanbanPMColumnDone, store.KanbanPMColumnBlocked)
	case "dev":
		return []string{
			store.KanbanDevColumnNoSpec, store.KanbanDevColumnSpec, store.KanbanDevColumnPlan,
			store.KanbanDevColumnImplementing, store.KanbanDevColumnWaitingReview,
			store.KanbanDevColumnSuccess, store.KanbanDevColumnFailed,
		}
	case "qa":
		return []string{"open", "in_progress", "fixed", "verified", "rejected", "wont_fix"}
	}
	return nil
}

// handleKanban serves GET /api/kanban?view=pm|dev|qa&mine=1[&project_id=] (spec §3.2).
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
		groupView := map[string]string{"product": "pm", "development": "dev", "architect": "dev", "testing": "qa"}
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
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "view must be one of pm|dev|qa")
		}
		return errcode.Fail(c, errcode.PERM_DENIED, "view not available for your groups: "+view)
	}
	mine := c.Query("mine") == "1" || c.Query("mine") == "true"
	var q int64
	if v := c.Query("project_id"); v != "" {
		q, _ = strconv.ParseInt(v, 10, 64)
	}
	ids, all := s.scopeProjectList(c, q)

	var cards []store.KanbanCard
	var err error
	switch view {
	case "pm":
		name := ""
		if mine {
			name = u.Name
		}
		cards, err = s.St.KanbanPMBoard(ids, all, name)
	case "dev":
		var uid int64
		if mine {
			uid = u.ID
		}
		cards, err = s.St.KanbanDevBoard(ids, all, uid)
	case "qa":
		name := ""
		var uid int64
		if mine {
			name, uid = u.Name, u.ID
		}
		cards, err = s.St.KanbanQABoard(ids, all, name, uid)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	cards, truncated := store.TruncateKanbanColumns(cards)
	return c.JSON(fiber.Map{
		"view": view, "mine": mine, "truncated": truncated,
		"columns": kanbanColumns(view), "cards": cards, "views": views,
	})
}
