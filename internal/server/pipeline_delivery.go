package server

import (
	"fmt"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/agent"
	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/model"
	"sentia/internal/store"
)

// pushApprovedPipeline performs the remote push that the runner deferred to the
// human approval gate (conformance spec D5). Local repos have nothing to push.
// A failure does not roll back the approval: the audit trail records the pending
// push so an operator can retry from the same worktree.
func (s *Server) pushApprovedPipeline(id int64) error {
	p, err := s.St.GetPipeline(id)
	if err != nil {
		return err
	}
	if !p.PushPending {
		return nil
	}
	repo, err := s.St.GetRepo(p.RepoID)
	if err != nil {
		return err
	}
	if !gitutil.IsRemoteURL(repo.URL) {
		return s.St.MarkPipelinePushed(id)
	}
	token := ""
	if s.Vault != nil {
		enc, terr := s.St.RepoTokenEnc(repo.ID)
		if terr != nil {
			return fmt.Errorf("read repo token: %w", terr)
		}
		if enc != "" {
			token, err = s.Vault.Decrypt(enc)
			if err != nil {
				return fmt.Errorf("decrypt repo token: %w", err)
			}
		}
	}
	dir := agent.WorktreePath(s.storageRoot(), id)
	if err := agent.PushBranch(dir, repo.URL, token, p.BranchName); err != nil {
		return err
	}
	return s.St.MarkPipelinePushed(id)
}

// dispatchApprovedReview creates the post-approval review run (conformance
// spec AC8). Findings produced by the review executor enter defect drafts and
// stay behind the existing human confirmation gate.
func (s *Server) dispatchApprovedReview(pipelineID, projectID, actorID int64) {
	p, err := s.St.GetPipeline(pipelineID)
	if err != nil {
		return
	}
	rr := &model.ReviewRun{
		PipelineID: pipelineID, RepoID: p.RepoID, FeatureID: p.FeatureID,
		BaseSHA: p.RepoHead, HeadSHA: p.ResultHead, BaseRef: p.BaseBranch,
		Trigger: "auto_review", Status: store.ReviewStatusRunning, Executor: p.Executor,
	}
	if err := s.St.CreateReviewRun(rr); err != nil {
		s.St.Audit(actorID, "", "pipeline.review.auto_review.failed", "pipeline", pipelineID, err.Error())
		return
	}
	_ = s.St.RecordDispatch(&model.AgentDispatch{
		Stage: "REVIEW", AgentID: "review", ProjectID: projectID,
		FeatureID: p.FeatureID, PipelineID: pipelineID, ActorID: actorID,
		Status: "dispatched", Detail: fmt.Sprintf(`{"review_run_id":%d,"executor":%q}`, rr.ID, p.Executor),
	})
	s.St.Audit(actorID, "", "pipeline.review.auto_review.requested", "pipeline", pipelineID,
		fmt.Sprintf("review_run=%d", rr.ID))
}

// handleAgentDispatches serves the dispatch ledger, project-scoped like the
// other human review surfaces.
func (s *Server) handleAgentDispatches(c *fiber.Ctx) error {
	if _, err := s.require(c, "feature:read"); err != nil {
		return err
	}
	ids, all := s.scopeProjectList(c, queryInt64(c, "project_id"))
	rows, err := s.St.ListAgentDispatches(c.Query("stage"), c.Query("agent_id"),
		queryInt64(c, "run_id"), ids, all, 200)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(rows)
}

// reviewGateAllowed enforces the B5.5 confirmer role (conformance spec D6):
// the pipeline review is a human gate, not an entity write. The dispatcher and
// the approver therefore cannot be the same permission scope.
func (s *Server) reviewGateAllowed(u *model.User) bool {
	return s.gateRoleAllowed(u, "architect") || s.gateRoleAllowed(u, "development")
}

// reviewGateCheck combines the gate role with the project dimension. The caller
// resolves the pipeline's project so the audit carries the same id as requireProject.
func (s *Server) reviewGateCheck(c *fiber.Ctx, projectID int64) (*model.User, error) {
	u, err := s.requireProject(c, "gate:confirm", projectID)
	if err != nil {
		return nil, err
	}
	if !s.reviewGateAllowed(u) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			fmt.Sprintf("gate:confirm %s %s project=%d gate-role", c.Method(), c.Path(), projectID))
		return nil, errcode.New(errcode.PERM_DENIED, "gate:confirm")
	}
	return u, nil
}
