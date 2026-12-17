// workflow_handlers.go: requirements/system-requirements/runs/gates — the B-chain HTTP surface.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/probe"
	"sentia/internal/store"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

// ---------- A11 Probing ----------

func (s *Server) handleProbes(c *fiber.Ctx) error {
	list, err := s.St.ListProbes()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleRefreshProbes(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	results := probe.RunAll(s.probeDisabled())
	if err := s.St.ReplaceProbes(results); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "probe.refresh", "probe", 0, fmt.Sprintf("count=%d", len(results)))
	return c.JSON(fiber.Map{"count": len(results), "results": results})
}

// ---------- Layer B ----------

func (s *Server) handleRequirements(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	list, err := s.St.ListRequirements(fid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleUpdateRequirement(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	// DR6: requirement-item edits belong to the PRD chain (prd:write), judged with the in-project overlay
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Ambiguity   string `json:"ambiguity"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.UpdateRequirement(id, body.Title, body.Description, body.Ambiguity); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.update", "requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteRequirement(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.delete", "requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetReqRepos(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfRequirement(id)) // attachment = PRD chain
	if err != nil {
		return err
	}
	var repos []model.RequirementRepo
	if err := c.BodyParser(&repos); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetRequirementRepos(id, repos); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "requirement.repos", "requirement", id, fmt.Sprintf("count=%d", len(repos)))
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- Material linkage v2 (spec §9.2/§9.3: feature_repos / system_requirements) ----------

// handleFeatureRepos lists the PRD-level declared microservice repo IDs of a feature (excluding item-level derivation).
func (s *Server) handleFeatureRepos(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	return c.JSON(fiber.Map{"repoIds": s.St.ListFeatureRepos(id)})
}

// handleSetFeatureRepos fully replaces the PRD-level declarations of a feature (body {repoIds:[...]};
// empty array clears; repos validated to exist; permission feature:write; graph rebuild debounced after the change).
// Idempotent: resubmitting the same set changes nothing.
func (s *Server) handleSetFeatureRepos(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // microservice declaration = PRD chain
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		RepoIDs []int64 `json:"repoIds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	// Validate after dedup: every repo ID must really exist (same rule as handleSetRepoGroups' group validation)
	seen := map[int64]bool{}
	uniq := make([]int64, 0, len(body.RepoIDs))
	for _, rid := range body.RepoIDs {
		if !seen[rid] {
			seen[rid] = true
			uniq = append(uniq, rid)
		}
	}
	if n := s.St.CountReposByIDs(uniq); len(uniq) > 0 && n != int64(len(uniq)) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown repo ID")
	}
	if err := s.St.SetFeatureRepos(id, uniq); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "feature.repos", "feature", id, fmt.Sprintf("repo_ids=%v", uniq))
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleSystemRequirementsGlobal lists system requirements across features for the
// /system-requirements page (2026-11-20 concept unification: one row per system requirement,
// carrying its spec document's latest version + reviewing|final status): ?project_id= narrows
// like /features (scopeProjectList: sysadmins keep 0=all; regular users narrow to their member
// projects). Read side: the uniform feature:read GET gate of the /api group covers authorization.
func (s *Server) handleSystemRequirementsGlobal(c *fiber.Ctx) error {
	raw := c.Query("project_id")
	var q int64
	if raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id")
		}
		q = v
	}
	ids, all := s.scopeProjectList(c, q)
	list, err := s.St.ListSystemRequirementsGlobal(ids, all, "spec")
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleTasksGlobal serves the /tasks page (2026-11-20 concept unification: tasks = plan
// documents): one row per system requirement that has plan versions, carrying the latest plan
// version + reviewing|final status. Same project scoping as handleSystemRequirementsGlobal.
func (s *Server) handleTasksGlobal(c *fiber.Ctx) error {
	raw := c.Query("project_id")
	var q int64
	if raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id")
		}
		q = v
	}
	ids, all := s.scopeProjectList(c, q)
	list, err := s.St.ListSystemRequirementsGlobal(ids, all, "plan")
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleImplementationList serves the dev-module implementation page (2026-11-19): assigned
// spec/plan shards with their latest pipeline + spec state. Visibility ruling: ordinary roles
// see only shards assigned to them; admins and the architect group (cross-cutting shard
// review) see all.
func (s *Server) handleImplementationList(c *fiber.Ctx) error {
	u := userOf(c)
	if u == nil {
		return errcode.Fail(c, errcode.AUTH_UNAUTHENTICATED, "authentication required")
	}
	ids, all := s.scopeProjectList(c, 0)
	list, err := s.St.ListSystemRequirementsGlobal(ids, all, "spec")
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	seeAll := u.IsAdmin || s.groupOfUser(u, "architect")
	out := make([]store.SysReqListItem, 0, len(list))
	for _, it := range list {
		// Visibility keyed by user id (2026-11-19 ruling): display names carry no uniqueness.
		if seeAll || it.AssigneeID == u.ID {
			out = append(out, it)
		}
	}
	return c.JSON(out)
}

// handleAssignShard writes the implementation-owner marker (implementation page assignment):
// feature:write holders (architect/admin flow) assign a member by name; the marker locks nothing.
func (s *Server) handleAssignShard(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	// Project-scoped check (review 2026-11-19): the sibling shard endpoints all scope through
	// projectOfSystemRequirement — a global require would 403 overlay-granted users on their own
	// project's shards (DR2/DR5).
	u, err := s.requireProject(c, "feature:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	var body struct {
		UserID int64 `json:"user_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.UserID < 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "user_id must be a non-negative integer")
	}
	if body.UserID > 0 {
		if _, uerr := s.St.GetUser(body.UserID); uerr != nil {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Sprintf("user %d not found", body.UserID))
		}
	}
	if err := s.St.SetShardAssignee(id, body.UserID); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "shard.assign", "system_requirement", id, fmt.Sprintf("user_id=%d", body.UserID))
	return c.JSON(fiber.Map{"ok": true})
}

// groupOfUser reports whether one of the user's groups equals g.
func (s *Server) groupOfUser(u *model.User, g string) bool {
	groups, err := s.St.GroupsOf(u.ID)
	if err != nil {
		return false
	}
	for _, x := range groups {
		if x == g {
			return true
		}
	}
	return false
}

func (s *Server) handleCompleteSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "feature:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	if err := s.St.CompleteSystemRequirement(id, u.Name, u.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
		}
		return s.conflictErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleSystemRequirements lists the system requirements of a feature (with repo-name/item-title projections).
func (s *Server) handleSystemRequirements(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	list, err := s.St.ListSystemRequirements(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleCreateSystemRequirement creates a system requirement (feature from the path param, repo_id required).
func (s *Server) handleCreateSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6: shards belong to the spec chain
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var sr model.SystemRequirement
	if err := c.BodyParser(&sr); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	if sr.RepoID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "repo_id")
	}
	if _, err := s.St.GetRepo(sr.RepoID); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	sr.ID = 0
	sr.FeatureID = id
	sr.CreatedBy = u.Name
	if err := s.St.CreateSystemRequirement(&sr); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.create", "system_requirement", sr.ID, sr.Title)
	s.touchGraph()
	return c.JSON(sr)
}

// handleUpdateSystemRequirement updates a system requirement (attached repo / source item / title / description / ordering).
func (s *Server) handleUpdateSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var sr model.SystemRequirement
	if err := c.BodyParser(&sr); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetSystemRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
	}
	if sr.RepoID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "repo_id")
	}
	if _, err := s.St.GetRepo(sr.RepoID); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	sr.ID = id
	if err := s.St.UpdateSystemRequirement(&sr); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.update", "system_requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleDeleteSystemRequirement deletes a single system requirement.
func (s *Server) handleDeleteSystemRequirement(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.DeleteSystemRequirement(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.delete", "system_requirement", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleGenerateDefaultSysReqs is the one-click default split (spec §9.3): the feature's
// requirement_repos rows expand 1:1 into system requirements; idempotent, only fills in missing combinations.
func (s *Server) handleGenerateDefaultSysReqs(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	created, err := s.St.GenerateDefaultSystemRequirements(id, u.Name)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sysreq.defaults", "feature", id, fmt.Sprintf("created=%d", created))
	s.touchGraph()
	return c.JSON(fiber.Map{"created": created})
}

// gateRoleAllowed checks that the confirmer belongs to the gate's role group
// (or admin). Department nodes carrying gate_role also grant that role
// (conformance spec D2).
func (s *Server) gateRoleAllowed(u *model.User, role string) bool {
	if u.IsAdmin {
		return true
	}
	groups, _ := s.St.GroupsOf(u.ID)
	for _, g := range groups {
		if g == role {
			return true
		}
	}
	return s.St.DepartmentGateRole(u.ID, role)
}

func (s *Server) handleStartRun(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(fid))
	if err != nil {
		return err
	}
	var body struct {
		PRDText string `json:"prd_text"`
		// TemplateVersions explicitly pins the template version per kind (A6-4 workflow-pinned versions,
		// e.g. {"spec":{"name":"spec-default","version":1}}); kinds left unspecified keep
		// the current-default pin frozen by CreateRun. Versions must really exist.
		TemplateVersions map[string]model.TplPin `json:"template_versions"`
	}
	_ = c.BodyParser(&body)
	run, err := s.St.CreateRun(fid, 0, u.Name)
	if err != nil {
		return bodyErr(c, err)
	}
	if body.PRDText != "" {
		b, _ := json.Marshal(map[string]string{"prd_text": body.PRDText})
		_ = s.St.SetNodeInput(run.ID, "B1", string(b))
	}
	if len(body.TemplateVersions) > 0 {
		pins := s.St.RunTemplatePins(run.ID) // CreateRun already froze the default pins; explicitly pinned kinds are overridden here
		for kind, pin := range body.TemplateVersions {
			switch kind {
			case "spec", "plan", "testcase", "release", "requirement":
			default:
				return bodyErr(c, fmt.Errorf("template_versions kind %q invalid (must be spec|plan|testcase|release|requirement)", kind))
			}
			if strings.TrimSpace(pin.Name) == "" || pin.Version <= 0 {
				return bodyErr(c, fmt.Errorf("pin for kind %s must contain name and a positive integer version", kind))
			}
			if _, terr := s.St.TemplateByNameVersion(pin.Name, pin.Version); terr != nil {
				return bodyErr(c, fmt.Errorf("template %s@v%d not found (run created, default pin in effect)", pin.Name, pin.Version))
			}
			pins[kind] = pin
		}
		if terr := s.St.SetRunTemplatePins(run.ID, pins); terr != nil {
			return bodyErr(c, terr)
		}
	}
	pinDetail := ""
	if len(body.TemplateVersions) > 0 {
		b, _ := json.Marshal(body.TemplateVersions)
		pinDetail = " template_versions=" + string(b)
	}
	s.St.Audit(u.ID, u.Name, "workflow.start", "workflow_run", run.ID,
		fmt.Sprintf("feature=%d%s", fid, pinDetail))
	s.touchGraph()
	if err := s.Engine.Resume(context.Background(), run.ID); err != nil {
		return c.JSON(fiber.Map{"run_id": run.ID, "warning": err.Error()})
	}
	return c.JSON(fiber.Map{"run_id": run.ID})
}

func (s *Server) handleListRuns(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	list, err := s.St.ListRuns(fid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleGetRun(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfRun(id)); err != nil {
		return err
	}
	run, err := s.St.GetRun(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	return c.JSON(run)
}

func (s *Server) handleRunNodes(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfRun(id)); err != nil {
		return err
	}
	list, err := s.St.ListRunNodes(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleListAllRuns serves GET /runs (workflows page): every run with its
// current-node gate aggregate, ordered by run updated_at DESC. Only
// status=waiting_gate filters; any other value (or none) lists all runs.
// Authorization rides the api-group feature:read GET gate, like GET /runs/:id.
func (s *Server) handleListAllRuns(c *fiber.Ctx) error {
	ids, all := s.scopeProjectList(c, queryInt64(c, "project_id"))
	list, err := s.St.ListAllRunsScoped(c.Query("status"), ids, all)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleNodeAssign serves POST /runs/:id/nodes/:node/assign (workflows page):
// writes the gate ownership marker (node.Assignee = target user name). The
// caller needs gate:confirm; the target user must belong to the node's GateRole
// group (or be admin — gateRoleAllowed is reused unchanged, judged on the
// looked-up target). Assignment is an ownership marker only: it never gates
// approval, and a node outside waiting_gate is a coded 409 (the ErrGateNotWaiting
// sentinel path, same as approve).
func (s *Server) handleNodeAssign(c *fiber.Ctx) error {
	u, rid, err := s.requireRunProject(c, "gate:confirm")
	if err != nil {
		return err
	}
	node := c.Params("node")
	var body struct {
		UserID int64 `json:"user_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.UserID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "user_id must be a positive integer")
	}
	target, err := s.St.GetUser(body.UserID)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Sprintf("user %d not found", body.UserID))
	}
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(target, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	if err := s.St.SetNodeAssignee(rid, node, target.ID); err != nil {
		// Coded exits: gate-state conflicts surface as 409 via the sentinel
		// binding (same as approve); a vanished node row keeps 404.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.Respond(c, err)
		}
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "gate.assign", "workflow_run", rid,
		fmt.Sprintf("%s assign to %s", node, target.Name))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSubmitAcceptance(c *fiber.Ctx) error {
	rid, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	run, err := s.St.GetRun(rid)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	project := s.projectOfFeature(run.FeatureID)
	u, err := s.requireProject(c, "gate:confirm", project)
	if err != nil {
		return err
	}
	if ids, all := s.scopeProjectList(c, project); !all && len(ids) == 0 {
		return errcode.Fail(c, errcode.PERM_DENIED, "project membership required")
	}
	if !s.gateRoleAllowed(u, "product") && !s.gateRoleAllowed(u, "testing") {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, "B7", "product/testing")
	}
	var body struct {
		Environment string `json:"environment"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SubmitAcceptance(rid, body.Environment, u.Name, u.ID); err != nil {
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.FailWrap(c, err, errcode.GATE_NOT_WAITING, "B7")
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"environment": strings.TrimSpace(body.Environment)})
}

func (s *Server) handleGateApprove(c *fiber.Ctx) error {
	u, rid, err := s.requireRunProject(c, "gate:confirm")
	if err != nil {
		return err
	}
	node := c.Params("node")
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(u, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	var body struct {
		Comment string `json:"comment"`
	}
	_ = c.BodyParser(&body)
	if err := s.Engine.ConfirmGate(context.Background(), rid, node, body.Comment, u.Name, u.ID); err != nil {
		// Coded exit (T7): gate-state conflicts surface as 409 via the
		// sentinel binding instead of a masked 400 body error.
		if errors.Is(err, store.ErrGateNotWaiting) || errors.Is(err, store.ErrFeatureStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	s.touchGraph()
	if node == "B8" {
		if rel, err := s.St.ReleaseForRun(rid); err == nil {
			s.finalizeRelease(rel)
		}
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleGateReject(c *fiber.Ctx) error {
	u, rid, err := s.requireRunProject(c, "gate:confirm")
	if err != nil {
		return err
	}
	node := c.Params("node")
	nodeRow, err := s.St.GetNode(rid, node)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
	}
	if !s.gateRoleAllowed(u, nodeRow.GateRole) {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, node, nodeRow.GateRole)
	}
	var body struct {
		Comment      string `json:"comment"`
		RejectTarget string `json:"reject_target"`
	}
	// Empty comment is NOT prechecked here (T8 rider, T7 review): it must flow
	// into RejectGate so the store.ErrGateReasonRequired sentinel path produces
	// the coded 400 (GATE_REASON_REQUIRED) below — a handler-level precheck
	// made that branch unreachable.
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Target-node validation: must be a B1-B8 node ordered earlier than the rejected node. Shard rejection uses the extended
	// encoding ("B4:SR123", spec §9.4 c: a B4 rejection re-runs the given system-requirement shard); the legacy encoding
	// (bare node, e.g. "B6") stays compatible.
	target := strings.TrimSpace(strings.ToUpper(body.RejectTarget))
	if target != "" {
		tgtNode, tgtSR := model.ParseRejectTarget(target)
		tn, err := s.St.GetNode(rid, tgtNode)
		if err != nil || tn.Step >= nodeRow.Step {
			return bodyErr(c, errors.New("reject target must be a workflow node before this node (e.g. B6; shard target e.g. B4:SR123)"))
		}
		if tgtSR > 0 {
			run, rerr := s.St.GetRun(rid)
			sr, serr := s.St.GetSystemRequirement(tgtSR)
			if rerr != nil || serr != nil || sr.FeatureID != run.FeatureID {
				return bodyErr(c, fmt.Errorf("reject shard target %s not found or not owned by this feature", target))
			}
		}
	}
	if err := s.Engine.RejectGate(rid, node, body.Comment, target, u.Name, u.ID); err != nil {
		// Coded exit (T7): gate-state conflicts surface as 409; a missing
		// rejection reason keeps 400 but carries GATE_REASON_REQUIRED.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.Respond(c, err)
		}
		if errors.Is(err, store.ErrGateReasonRequired) {
			return errcode.Fail(c, errcode.GATE_REASON_REQUIRED)
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleBranch(c *fiber.Ctx) error {
	u, rid, err := s.requireRunProject(c, "gate:confirm")
	if err != nil {
		return err
	}
	node := c.Params("node")
	newID, err := s.St.BranchFromGate(rid, node, u.Name)
	if err != nil {
		// Coded exit (T7, ledger ③): fork guard semantics — a non-forkable
		// node state is a 409 GATE_NOT_WAITING conflict, not a body error.
		// Genuine body errors keep the 400 exit.
		if errors.Is(err, store.ErrGateNotWaiting) {
			return errcode.FailWrap(c, err, errcode.GATE_NOT_WAITING, node)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "workflow.branch", "workflow_run", newID, fmt.Sprintf("from run=%d node=%s", rid, node))
	return c.JSON(fiber.Map{"run_id": newID})
}

func (s *Server) handleResume(c *fiber.Ctx) error {
	_, rid, err := s.requireRunProject(c, "feature:write")
	if err != nil {
		return err
	}
	if err := s.Engine.Resume(context.Background(), rid); err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handlePause actively pauses a workflow run (B-12, symmetric with /resume): only
// running/waiting_gate runs may pause (guarded by a store conditional update; 400 on state mismatch); node states
// are untouched, and resume continues from the original gate/checkpoint. Backs the frontend Pause button.
func (s *Server) handlePause(c *fiber.Ctx) error {
	u, rid, err := s.requireRunProject(c, "feature:write")
	if err != nil {
		return err
	}
	if err := s.St.PauseRun(rid); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.RUN_NOT_FOUND)
		}
		// Coded exit (T7): pausing a non-pausable run is a 409
		// RUN_STATE_INVALID conflict per spec 3.2 (was a masked 400).
		if errors.Is(err, store.ErrRunStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "workflow.pause", "workflow_run", rid, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleGatesPending aggregates the pending-gate todo list (Dashboard): all status=waiting_gate
// nodes + feature / attached repos / wait duration. Visibility follows the existing permission model: only gates
// confirmable by the current user's groups are shown (gate_role matched against BuiltinGroups; admin sees all);
// gates of actively paused runs stay out of the todo list (filtered store-side).
func (s *Server) handleGatesPending(c *fiber.Ctx) error {
	u := userOf(c)
	ids, all := s.scopeProjectList(c, queryInt64(c, "project_id"))
	if !all && u != nil {
		if dep := s.St.DepartmentProjectIDs(u.ID); len(dep) > 0 {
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
			ids = narrow
		}
	}
	rows, err := s.St.ListPendingGateNodesScoped(ids, all)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	repoNames := map[int64][]string{} // feature_id -> attached repo names (one lookup for many gates of the same feature)
	out := make([]fiber.Map, 0, len(rows))
	for _, g := range rows {
		if u == nil || !s.gateRoleAllowed(u, g.GateRole) {
			continue
		}
		names, ok := repoNames[g.FeatureID]
		if !ok {
			ids, _ := s.St.FeatureRepoIDs(g.FeatureID)
			names = make([]string, 0, len(ids))
			for _, rid := range ids {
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
	return c.JSON(out)
}

func (s *Server) handleRerunNode(c *fiber.Ctx) error {
	u, rid, err := s.requireRunProject(c, "feature:write")
	if err != nil {
		return err
	}
	node := c.Params("node")
	// Do not preset pending: LangGraph node functions execute idempotently by state
	// (done skipped / waiting_gate suspended / others re-run),
	// and rejected+reject_target must persist until the back-jump reset inside Resume.
	s.St.Audit(u.ID, u.Name, "workflow.rerun", "workflow_run", rid, node)
	if err := s.Engine.Resume(context.Background(), rid); err != nil {
		return c.JSON(fiber.Map{"ok": true, "warning": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleArtifacts aggregates all artifacts of a feature (spec/plan/reports/test cases/release records).
// spec/plan take the latest shard row.
func (s *Server) handleArtifacts(c *fiber.Ctx) error {
	fid, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfFeature(fid)); err != nil {
		return err
	}
	spec, specVer, specStatus, _ := s.St.LatestSpec(fid, 0)
	plan, _ := s.St.LatestPlan(fid, 0)
	report, _ := s.St.LatestExplorationReport(fid)
	acceptance, _ := s.St.LatestAcceptanceReport(fid)
	cases, _ := s.St.ListTestCases(fid, 0)
	releases, _ := s.St.ListReleases(fid, 0)
	return c.JSON(fiber.Map{
		"spec": spec, "spec_version": specVer, "spec_status": specStatus,
		"plan": plan, "exploration": report, "acceptance": acceptance, "test_cases": cases, "releases": releases,
	})
}
