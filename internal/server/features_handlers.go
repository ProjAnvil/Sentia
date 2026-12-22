// features_handlers.go: sprints, features and releases (incl. the shareable release detail).
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/model"
	"sentia/internal/store"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

// ---------- A8 Sprints ----------

func (s *Server) handleSprints(c *fiber.Ctx) error {
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Sprint{}
	if all {
		l, err := s.St.ListSprints(q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := s.St.ListSprints(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleCreateSprint(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	var sp model.Sprint
	if err := c.BodyParser(&sp); err != nil {
		return bodyErr(c, err)
	}
	if !s.St.Allowed(u, "feature:write") {
		if _, err := s.requireProject(c, "feature:write", sp.ProjectID); err != nil {
			return err
		}
	}
	if err := s.St.CreateSprint(&sp); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "sprint.create", "sprint", sp.ID, sp.Name)
	s.touchGraph()
	return c.JSON(sp)
}

func (s *Server) handleDeleteSprint(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfSprint(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteSprint(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "sprint.delete", "sprint", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A9 feature ----------

// handleFeatures lists features; ?project_id= scopes (DR4), ?sprint_id= switches to the
// sprint export list (Sprints.vue).
//
// Scale-readiness spec D1/§3 progressive envelope (Task 2): with none of
// page/size/q/status the response keeps the legacy bare-array shape — the
// existing callers (Features.vue, Sprints.vue, the feature-select dialogs)
// send at most project_id/sprint_id today, so those stay pure filters and
// NEVER flip the shape (an EMPTY-string trigger value counts as absent, the
// Task 1 ruling). Any one of page/size/q/status — all NEW params on this
// endpoint — switches to the {items,total,page,size} envelope.
func (s *Server) handleFeatures(c *fiber.Ctx) error {
	if sid, _ := strconv.ParseInt(c.Query("sprint_id"), 10, 64); sid > 0 {
		// Legacy sprint export list (small bounded table): always the bare array.
		list, err := s.St.ListFeaturesBySprint(sid)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		ids, all := s.scopeProjectList(c, queryInt64(c, "project_id"))
		if !all {
			allowed := map[int64]bool{}
			for _, id := range ids {
				allowed[id] = true
			}
			kept := make([]model.Feature, 0, len(list))
			for _, f := range list {
				if allowed[f.ProjectID] {
					kept = append(kept, f)
				}
			}
			list = kept
		}
		return c.JSON(list)
	}
	projectID, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, projectID)
	if c.Query("page") != "" || c.Query("size") != "" || c.Query("q") != "" || c.Query("status") != "" {
		return s.handleFeaturesPage(c, all, ids, projectID)
	}
	out := []model.Feature{}
	if all {
		l, err := s.St.ListFeatures(projectID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of member projects
			l, _ := s.St.ListFeatures(id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

// featuresPageResp is the /features progressive envelope (scale-readiness
// spec §3): {items: [...Feature], total, page, size} — total counts the
// filtered set under the same WHERE as the page.
type featuresPageResp struct {
	Items []model.Feature `json:"items"`
	Total int64           `json:"total"`
	Page  int             `json:"page"`
	Size  int             `json:"size"`
}

// handleFeaturesPage serves the envelope shape: q and the project scope narrow
// in SQL via store.ListFeaturesPage (ListFeaturesPageScoped for the DR4
// member-project union), fixed updated_at DESC ordering, page/size normalized
// through the shared PageQuery. The status filter maps onto the model's
// lifecycle `state` column (the query param keeps the cross-list "status"
// name per spec D1); an unknown value is a 400, never a silent match-nothing
// (the Task 1 structure_status ruling).
func (s *Server) handleFeaturesPage(c *fiber.Ctx, all bool, ids []int64, projectID int64) error {
	state := c.Query("status")
	if state != "" && !slices.Contains(model.FeatureStates, state) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("status must be one of %s, got %q", strings.Join(model.FeatureStates, "|"), state))
	}
	page, _ := strconv.Atoi(c.Query("page")) // parse errors fall through to the defaults
	size, _ := strconv.Atoi(c.Query("size"))
	pq := store.PageQuery{Page: page, Size: size}.Normalize()

	var (
		rows  []model.Feature
		total int64
		err   error
	)
	if all {
		rows, total, err = s.St.ListFeaturesPage(projectID, c.Query("q"), state, pq.Page, pq.Size)
	} else {
		rows, total, err = s.St.ListFeaturesPageScoped(ids, c.Query("q"), state, pq.Page, pq.Size)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(featuresPageResp{Items: rows, Total: total, Page: pq.Page, Size: pq.Size})
}

func (s *Server) handleGetFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfFeature(id)); err != nil {
		return err
	}
	feat, err := s.St.GetFeature(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	return c.JSON(feat)
}

func (s *Server) handleCreateFeature(c *fiber.Ctx) error {
	u, err := s.require(c, "feature:write")
	if err != nil {
		return err
	}
	var f model.Feature
	if err := c.BodyParser(&f); err != nil {
		return bodyErr(c, err)
	}
	// Project membership is mandatory (conformance spec D1).
	if _, err := s.requireProject(c, "feature:write", f.ProjectID); err != nil {
		return err
	}
	f.CreatedBy = u.Name
	if err := s.St.CreateFeature(&f); err != nil {
		return bodyErr(c, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID,
		Title: "Feature: " + f.Title, Text: f.Title + "\n" + f.Description})
	s.St.Audit(u.ID, u.Name, "feature.create", "feature", f.ID, f.Title)
	s.touchGraph()
	return c.JSON(f)
}

func (s *Server) handleUpdateFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	var f model.Feature
	if err := c.BodyParser(&f); err != nil {
		return bodyErr(c, err)
	}
	f.ID = id
	if err := s.St.UpdateFeature(&f); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: f.ID,
		Title: "Feature: " + f.Title, Text: f.Title + "\n" + f.Description})
	s.St.Audit(u.ID, u.Name, "feature.update", "feature", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("feature", id)
	s.deletePRDDocsOfFeature(id) // per-doc "prd" vectors + the prd-files/<id>/ directory (spec §2)
	s.St.Audit(u.ID, u.Name, "feature.delete", "feature", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleAdvanceFeature(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	var body struct {
		To string `json:"to"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Only the immediate next state is reachable from the API (A9: forward only).
	// Skipping B4/B5 gates through a manual advance is not allowed.
	f, err := s.St.GetFeature(id)
	if err != nil {
		return bodyErr(c, err)
	}
	if f.State != body.To && (body.To == "accepted" || body.To == "released" || body.To == "archived") &&
		!(f.State == "released" && body.To == "archived") {
		return errcode.FailWrap(c, store.ErrFeatureStateInvalid, errcode.FEATURE_STATE_INVALID, f.State, body.To)
	}
	idx := -1
	for i, v := range model.FeatureStates {
		if v == f.State {
			idx = i
			break
		}
	}
	if idx < 0 || idx+1 >= len(model.FeatureStates) || model.FeatureStates[idx+1] != body.To {
		return errcode.FailWrap(c, store.ErrFeatureStateInvalid, errcode.FEATURE_STATE_INVALID, f.State, body.To)
	}
	if err := s.St.AdvanceFeature(id, body.To, u.Name, u.ID); err != nil {
		// Coded exit (T7): illegal state transitions surface as 409
		// FEATURE_STATE_INVALID via the sentinel binding (spec 3.2,
		// store/entities.go guard); other errors keep the 400 body exit.
		if errors.Is(err, store.ErrFeatureStateInvalid) {
			return errcode.Respond(c, err)
		}
		return bodyErr(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- A10 Releases ----------

// handleReleases lists release records; ?feature_id= / ?project_id= filters (spec §4.1).
func (s *Server) handleReleases(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.Release{}
	if all {
		l, err := s.St.ListReleases(featureID, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := s.St.ListReleases(featureID, id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleArchiveRelease(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "gate:confirm", s.projectOfRelease(id))
	if err != nil {
		return err
	}
	if err := s.St.ArchiveRelease(id); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "release.archive", "release", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleConfirmProduction(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	project := s.projectOfRelease(id)
	u, err := s.requireProject(c, "gate:confirm", project)
	if err != nil {
		return err
	}
	if ids, all := s.scopeProjectList(c, project); !all && len(ids) == 0 {
		return errcode.Fail(c, errcode.PERM_DENIED, "project membership required")
	}
	if !s.gateRoleAllowed(u, "operations") {
		return errcode.Fail(c, errcode.GATE_ROLE_REQUIRED, "B8", "operations")
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.ConfirmProduction(id, body.Status, u.Name, u.ID); err != nil {
		if errors.Is(err, store.ErrFeatureStateInvalid) {
			return errcode.FailWrap(c, err, errcode.FEATURE_STATE_INVALID, "current production status", body.Status)
		}
		return bodyErr(c, err)
	}
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// finalizeRelease enriches the approved document and notifies CI, without confirming production.
func (s *Server) finalizeRelease(rel *model.Release) {
	// Code diff summary: the latest commit change of each attached repo.
	repoIDs, _ := s.St.FeatureRepoIDs(rel.FeatureID)
	codeDiffs := []map[string]any{}
	for _, rid := range repoIDs {
		repo, err := s.St.GetRepo(rid)
		if err != nil {
			continue
		}
		root := repo.LocalPath
		if root == "" {
			if gitutil.IsRemoteURL(repo.URL) {
				root, _ = s.repoLocalPath(repo)
			} else {
				root = repo.URL
			}
		}
		if root == "" {
			continue
		}
		head, files, err := gitutil.LastCommitDiff(root)
		if err != nil {
			continue
		}
		codeDiffs = append(codeDiffs, map[string]any{
			"repo": repo.Name, "head": head, "files": files,
		})
	}
	var payload map[string]any
	_ = json.Unmarshal([]byte(rel.PayloadJSON), &payload)
	if payload == nil {
		payload = map[string]any{}
	}
	payload["code_diff"] = codeDiffs
	b, _ := json.Marshal(payload)
	_ = s.St.UpdateReleasePayload(rel.ID, string(b))
	s.fireWebhook(rel.ID)
}

// fireWebhook delivers the release event to the ci.webhook setting (async; delivery state
// persisted for retries). The setting is the only source at runtime: a legacy
// SENTIA_CI_WEBHOOK env is migrated onto it once at boot (cmd/sentia migrateEnvSetting),
// never read here.
func (s *Server) fireWebhook(releaseID int64) {
	url := s.St.GetSetting("ci.webhook")
	if url == "" {
		_ = s.St.SetReleaseWebhookStatus(releaseID, "未配置 CI Webhook（设置页配置）")
		return
	}
	var release model.Release
	if err := s.St.DB().First(&release, releaseID).Error; err != nil {
		return
	}
	body, _ := json.Marshal(map[string]any{
		"event":        "release",
		"release_id":   release.ID,
		"version":      release.Version,
		"feature_id":   release.FeatureID,
		"release_note": release.ReleaseNote,
		"checklist":    release.Checklist,
		"payload":      json.RawMessage(release.PayloadJSON),
	})
	s.goBackground(func() {
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Post(url, "application/json", strings.NewReader(string(body)))
		if err != nil {
			_ = s.St.SetReleaseWebhookStatus(releaseID, "failed: "+err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			_ = s.St.SetReleaseWebhookStatus(releaseID, fmt.Sprintf("failed: status %d", resp.StatusCode))
			return
		}
		_ = s.St.SetReleaseWebhookStatus(releaseID, "delivered")
	})
}

func (s *Server) handleResendWebhook(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "gate:confirm", s.projectOfRelease(id))
	if err != nil {
		return err
	}
	s.fireWebhook(id)
	s.St.Audit(u.ID, u.Name, "release.webhook.resend", "release", id, "")
	return c.JSON(fiber.Map{"ok": true})
}
