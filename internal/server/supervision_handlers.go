// supervision_handlers.go: the human supervision inbox. AI produces drafts, deliveries,
// and review findings; each one stops at a human decision node. This endpoint is the single
// read-only aggregate of every queue that waits for such a decision:
//
//	gates         workflow step gates (approve / reject)
//	reviews       coding deliveries in waiting_review (approve / reject)
//	designs       current design versions in draft or in_review (confirm)
//	defect_drafts review-agent findings awaiting confirm / reject
//
// Every item passes the same permission that its decision endpoint enforces, so the
// inbox never shows work the caller cannot act on and never loosens an authorization check.
package server

import (
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// canActOnProject mirrors requireProject without a request context: non-sysadmins must be
// members of the project, and the action must be granted by the global matrix or the project
// overlay. Project 0 (no project dimension) fails closed for non-sysadmins.
func (s *Server) canActOnProject(u *model.User, action string, projectID int64) bool {
	if u == nil {
		return false
	}
	if !s.St.IsSysAdmin(u) && !s.St.IsProjectMember(u.ID, projectID) {
		return false
	}
	return s.St.AllowedWithProject(u, action, projectID)
}

// inboxScope resolves the caller's project scope for the supervision queues: member-project
// narrowing from scopeProjectList, then the department overlay narrowing used by gates.
func (s *Server) inboxScope(c *fiber.Ctx, q int64) ([]int64, bool) {
	u := userOf(c)
	ids, all := s.scopeProjectList(c, q)
	if all || u == nil {
		return ids, all
	}
	dep := s.St.DepartmentProjectIDs(u.ID)
	if len(dep) == 0 {
		return ids, all
	}
	allowed := map[int64]bool{}
	for _, id := range dep {
		allowed[id] = true
	}
	narrow := []int64{}
	for _, id := range ids {
		if allowed[id] {
			narrow = append(narrow, id)
		}
	}
	return narrow, all
}

// pendingGateRows aggregates the pending-gate todo list: all status=waiting_gate nodes +
// feature / attached repos / wait duration. Only gates whose role and gate:confirm grant
// the caller holds are returned.
func (s *Server) pendingGateRows(u *model.User, ids []int64, all bool) ([]fiber.Map, error) {
	rows, err := s.St.ListPendingGateNodesScoped(ids, all)
	if err != nil {
		return nil, err
	}
	repoNames := map[int64][]string{} // feature_id -> attached repo names (one lookup for many gates of the same feature)
	out := make([]fiber.Map, 0, len(rows))
	for _, g := range rows {
		if u == nil || !s.gateRoleAllowed(u, g.GateRole) {
			continue
		}
		if !s.canActOnProject(u, "gate:confirm", g.ProjectID) {
			continue
		}
		names, ok := repoNames[g.FeatureID]
		if !ok {
			rids, _ := s.St.FeatureRepoIDs(g.FeatureID)
			names = make([]string, 0, len(rids))
			for _, rid := range rids {
				if r, rerr := s.St.GetRepo(rid); rerr == nil {
					names = append(names, r.Name)
				}
			}
			repoNames[g.FeatureID] = names
		}
		out = append(out, fiber.Map{
			"run_id": g.RunID, "run_key": g.RunKey, "node_id": g.NodeID, "step": g.Step, "title": g.Title,
			"gate_role":  g.GateRole,
			"project_id": g.ProjectID,
			"feature_id": g.FeatureID, "feature_key": g.FeatureKey, "feature_title": g.FeatureTitle,
			"repos":           names,
			"waiting_seconds": int64(time.Since(g.UpdatedAt).Seconds()),
		})
	}
	return out, nil
}

// pendingReviewRows returns coding deliveries the caller may review: gate:confirm in the
// pipeline's project, a review gate role, and never the uploader's own delivery (D6).
func (s *Server) pendingReviewRows(u *model.User, ids []int64, all bool) ([]fiber.Map, error) {
	list, err := s.St.ListPendingPipelineReviewsScoped(ids, all)
	if err != nil {
		return nil, err
	}
	out := make([]fiber.Map, 0, len(list))
	for _, p := range list {
		if u == nil || !s.reviewGateAllowed(u) {
			continue
		}
		if !s.canActOnProject(u, "gate:confirm", p.ProjectID) {
			continue
		}
		if p.CreatedBy == u.Name && !s.St.IsSysAdmin(u) {
			continue
		}
		out = append(out, fiber.Map{
			"pipeline_id": p.PipelineID, "pipeline_key": p.PipelineKey,
			"feature_id": p.FeatureID, "feature_key": p.FeatureKey, "feature_title": p.FeatureTitle,
			"project_id": p.ProjectID, "project_key": p.ProjectKey,
			"created_by":      p.CreatedBy,
			"waiting_seconds": int64(time.Since(p.CreatedAt).Seconds()),
		})
	}
	return out, nil
}

// pendingDesignRows returns current design versions that await human confirmation.
func (s *Server) pendingDesignRows(u *model.User, ids []int64, all bool) ([]store.PendingDesignReview, error) {
	list, err := s.St.ListPendingDesignReviewsScoped(ids, all)
	if err != nil {
		return nil, err
	}
	out := make([]store.PendingDesignReview, 0, len(list))
	for _, d := range list {
		if !s.canActOnProject(u, "entity:write", d.ProjectID) {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

// pendingDefectDraftRows returns review-agent defect drafts awaiting confirm / reject.
func (s *Server) pendingDefectDraftRows(u *model.User, ids []int64, all bool) ([]fiber.Map, error) {
	list, err := s.St.ListDefectDraftsScoped("draft", 0, 0, ids, all)
	if err != nil {
		return nil, err
	}
	out := make([]fiber.Map, 0, len(list))
	for _, d := range list {
		projectID := s.projectOfDefectDraft(d.ID)
		if !s.canActOnProject(u, "defect:write", projectID) {
			continue
		}
		featureKey, featureTitle := "", ""
		if d.FeatureID > 0 {
			if f, ferr := s.St.GetFeature(d.FeatureID); ferr == nil {
				featureKey, featureTitle = f.Key, f.Title
			}
		}
		out = append(out, fiber.Map{
			"id": d.ID, "title": d.Title, "severity": d.Severity,
			"feature_id": d.FeatureID, "feature_key": featureKey, "feature_title": featureTitle,
			"project_id": projectID, "pipeline_id": d.PipelineID, "review_run_id": d.ReviewRunID,
			"created_at":      d.CreatedAt,
			"waiting_seconds": int64(time.Since(d.CreatedAt).Seconds()),
		})
	}
	return out, nil
}

// handleSupervisionPending: GET /api/supervision/pending — the supervised queues awaiting
// the caller, each filtered by its own decision permission. counts.total is the sum of all
// four queues, including gates. The Dashboard supervision card renders only three of them
// (reviews, designs, defect_drafts); gates have their own card, so its n excludes gates.
func (s *Server) handleSupervisionPending(c *fiber.Ctx) error {
	u := userOf(c)
	if u == nil {
		return errcode.Fail(c, errcode.PERM_DENIED, "login required")
	}
	ids, all := s.inboxScope(c, queryInt64(c, "project_id"))
	gates, err := s.pendingGateRows(u, ids, all)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	reviews, err := s.pendingReviewRows(u, ids, all)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	designs, err := s.pendingDesignRows(u, ids, all)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	drafts, err := s.pendingDefectDraftRows(u, ids, all)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{
		"gates":         gates,
		"reviews":       reviews,
		"designs":       designs,
		"defect_drafts": drafts,
		"counts": fiber.Map{
			"gates": len(gates), "reviews": len(reviews),
			"designs": len(designs), "defect_drafts": len(drafts),
			"total": len(gates) + len(reviews) + len(designs) + len(drafts),
		},
	})
}
