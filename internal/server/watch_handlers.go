// watch_handlers.go: read-only followers of a workflow run. A participant (initiator,
// gate decision maker, or node assignee) adds other employees as followers. A follower
// sees the run's changes and can comment on node details where a thread is open, but
// cannot call any workflow action (approve, reject, rerun, pause, branch, assign).
//
// The /api/watch/* surface is exempt from the generic feature:read GET gate. Every
// handler here performs its own explicit identity check; no existing route is relaxed.
package server

import (
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// watchIdentity is the caller's relation to one run.
type watchIdentity struct {
	user        *model.User
	participant bool
	watcher     bool
	reader      bool
}

// canManageWatchers: participants and sysadmins only.
func (w *watchIdentity) canManageWatchers() bool { return w.participant }

// watchIdentityOf resolves the relation and denies everyone else.
func (s *Server) watchIdentityOf(c *fiber.Ctx, runID int64) (*watchIdentity, error) {
	u := userOf(c)
	if u == nil {
		return nil, errcode.New(errcode.PERM_DENIED, "login required")
	}
	if _, err := s.St.GetRun(runID); err != nil {
		return nil, errcode.New(errcode.RUN_NOT_FOUND)
	}
	w := &watchIdentity{user: u}
	w.watcher = s.St.IsRunWatcher(runID, u.ID)
	w.participant = s.St.IsSysAdmin(u) || s.St.IsRunParticipant(runID, u.ID)
	w.reader = w.participant || w.watcher || s.canActOnProject(u, "feature:read", s.projectOfRun(runID))
	if !w.reader {
		return nil, errcode.New(errcode.PERM_DENIED, "workflow follower")
	}
	return w, nil
}

// watchRunParam reads the :id route parameter as a run id.
func watchRunParam(c *fiber.Ctx) (int64, error) {
	return idParam(c, "id")
}

// handleWatchRuns: GET /api/watch/runs — runs where the caller is a follower or participant.
func (s *Server) handleWatchRuns(c *fiber.Ctx) error {
	u := userOf(c)
	if u == nil {
		return errcode.New(errcode.PERM_DENIED, "login required")
	}
	list, err := s.St.ListWatchedRuns(u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleWatchRunDetail: GET /api/watch/runs/:id — the change feed projection.
// Node input/output payloads and artifacts are deliberately excluded.
func (s *Server) handleWatchRunDetail(c *fiber.Ctx) error {
	id, err := watchRunParam(c)
	if err != nil {
		return bodyErr(c, err)
	}
	w, err := s.watchIdentityOf(c, id)
	if err != nil {
		return err
	}
	run, err := s.St.GetRun(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	featureKey, featureName := "", ""
	if f, ferr := s.St.GetFeature(run.FeatureID); ferr == nil {
		featureKey, featureName = f.Key, f.Title
	}
	nodes, err := s.St.ListRunNodes(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	nodeRows := make([]fiber.Map, 0, len(nodes))
	for _, n := range nodes {
		nodeRows = append(nodeRows, fiber.Map{
			"node_id": n.NodeID, "step": n.Step, "title": n.Title, "status": n.Status,
			"gate_role": n.GateRole, "gate_comment": n.GateComment,
			"updated_at": n.UpdatedAt, "can_comment": store.NodeCommentAllowed(n.Status),
		})
	}
	events, err := s.St.RunChangeEvents(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	watchers, err := s.St.ListRunWatchers(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	participants, err := s.St.RunParticipantIDs(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	participantRows := make([]fiber.Map, 0, len(participants))
	for _, pid := range participants {
		name := ""
		if pu, perr := s.St.GetUser(pid); perr == nil {
			name = pu.Name
		}
		participantRows = append(participantRows, fiber.Map{"user_id": pid, "user_name": name})
	}
	return c.JSON(fiber.Map{
		"run": fiber.Map{
			"run_id": run.ID, "run_key": run.Key, "feature_id": run.FeatureID,
			"feature_key": featureKey, "feature_name": featureName,
			"status": run.Status, "current_node": run.CurrentNode,
			"created_by": run.CreatedBy, "created_at": run.CreatedAt, "updated_at": run.UpdatedAt,
		},
		"nodes":       nodeRows,
		"events":      events,
		"watchers":    watchers,
		"participants": participantRows,
		"permissions": fiber.Map{
			"participant": w.participant, "watcher": w.watcher,
			"can_manage_watchers": w.canManageWatchers(),
		},
	})
}

// handleWatchCandidates: GET /api/watch/runs/:id/candidates — minimal user directory
// for the add-follower picker. Participants only; watchers cannot add others.
func (s *Server) handleWatchCandidates(c *fiber.Ctx) error {
	id, err := watchRunParam(c)
	if err != nil {
		return bodyErr(c, err)
	}
	w, err := s.watchIdentityOf(c, id)
	if err != nil {
		return err
	}
	if !w.canManageWatchers() {
		return errcode.New(errcode.PERM_DENIED, "workflow participant")
	}
	users, err := s.St.ListUsers()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	watchers, err := s.St.ListRunWatchers(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	skip := map[int64]bool{}
	for _, r := range watchers {
		skip[r.UserID] = true
	}
	out := []fiber.Map{}
	for _, u := range users {
		if u.ID == w.user.ID || skip[u.ID] {
			continue
		}
		out = append(out, fiber.Map{"user_id": u.ID, "user_name": u.Name})
	}
	return c.JSON(out)
}

// handleWatchAdd: POST /api/watch/runs/:id/watchers {user_id} — participants only.
func (s *Server) handleWatchAdd(c *fiber.Ctx) error {
	id, err := watchRunParam(c)
	if err != nil {
		return bodyErr(c, err)
	}
	w, err := s.watchIdentityOf(c, id)
	if err != nil {
		return err
	}
	if !w.canManageWatchers() {
		return errcode.New(errcode.PERM_DENIED, "workflow participant")
	}
	var body struct {
		UserID int64 `json:"user_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	created, err := s.St.AddRunWatcher(id, body.UserID, w.user.ID)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Sprintf("cannot add follower: %v", err))
	}
	s.St.Audit(w.user.ID, w.user.Name, "workflow.watcher.add", "workflow_run", id,
		fmt.Sprintf("user_id=%d created=%t", body.UserID, created))
	return c.JSON(fiber.Map{"ok": true, "created": created})
}

// handleWatchRemove: DELETE /api/watch/runs/:id/watchers/:uid — participants only.
func (s *Server) handleWatchRemove(c *fiber.Ctx) error {
	id, err := watchRunParam(c)
	if err != nil {
		return bodyErr(c, err)
	}
	uid, err := idParam(c, "uid")
	if err != nil {
		return bodyErr(c, err)
	}
	w, err := s.watchIdentityOf(c, id)
	if err != nil {
		return err
	}
	if !w.canManageWatchers() {
		return errcode.New(errcode.PERM_DENIED, "workflow participant")
	}
	removed, err := s.St.RemoveRunWatcher(id, uid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(w.user.ID, w.user.Name, "workflow.watcher.remove", "workflow_run", id,
		fmt.Sprintf("user_id=%d removed=%t", uid, removed))
	return c.JSON(fiber.Map{"ok": true, "removed": removed})
}

// watchNodeOf checks node existence and whether its detail allows comments.
// Return a typed error: errcode.Fail writes the response and returns nil, which
// would let callers continue and persist an invalid comment.
func (s *Server) watchNodeOf(c *fiber.Ctx, runID int64) (*model.WorkflowNode, error) {
	node, err := s.St.GetNode(runID, c.Params("node"))
	if err != nil {
		return nil, errcode.New(errcode.RUN_NOT_FOUND)
	}
	if !store.NodeCommentAllowed(node.Status) {
		return nil, errcode.New(errcode.VALIDATION_INVALID_PARAM,
			"node detail has no comment thread")
	}
	return node, nil
}

// handleWatchNodeComments: GET /api/watch/runs/:id/nodes/:node/comments.
func (s *Server) handleWatchNodeComments(c *fiber.Ctx) error {
	id, err := watchRunParam(c)
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.watchIdentityOf(c, id); err != nil {
		return err
	}
	if _, err := s.watchNodeOf(c, id); err != nil {
		return err
	}
	list, err := s.St.ListRunNodeComments(id, c.Params("node"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleWatchCreateNodeComment: POST /api/watch/runs/:id/nodes/:node/comments {body}.
// This is the only write a follower can make on the watch surface.
func (s *Server) handleWatchCreateNodeComment(c *fiber.Ctx) error {
	id, err := watchRunParam(c)
	if err != nil {
		return bodyErr(c, err)
	}
	w, err := s.watchIdentityOf(c, id)
	if err != nil {
		return err
	}
	if _, err := s.watchNodeOf(c, id); err != nil {
		return err
	}
	var body struct {
		Body string `json:"body"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	text := strings.TrimSpace(body.Body)
	if text == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "comment body is required")
	}
	if len([]rune(text)) > 4000 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "comment exceeds 4000 characters")
	}
	cm := &model.WorkflowNodeComment{
		RunID: id, NodeID: c.Params("node"), AuthorID: w.user.ID, Author: w.user.Name,
		Body: text, CreatedAt: store.Now(),
	}
	if err := s.St.CreateRunNodeComment(cm); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(w.user.ID, w.user.Name, "workflow.node.comment", "workflow_run", id,
		fmt.Sprintf("node=%s comment=%d", cm.NodeID, cm.ID))
	return c.JSON(cm)
}
