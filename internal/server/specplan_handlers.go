// specplan_handlers.go: shard spec/plan manual saves and the graph-impact endpoints (the polish-era additions).
package server

import (
	"errors"
	"fmt"
	"strings"

	"sentia/internal/embed"
	"sentia/internal/errcode"
	"sentia/internal/execgov"
	"sentia/internal/model"
	"sentia/internal/parserconfig"
	"sentia/internal/store"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// ---------- Polish additions: PRD upload / spec·plan editing / graph impact ----------
// PRD upload/list/detail/file/delete live in prddocs_handlers.go (PRD multiformat
// upload spec §7); the vision transcription stage in prdtranscribe.go (§4).

// handleSaveSpec saves a manually revised spec as a new version (an edit channel besides B4-rejection re-runs).
// body.system_requirement_id>0 (required) writes that shard; version increments within the shard —
// specs hang on system-requirement shards only.
func (s *Server) handleSaveSpec(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6
	if err != nil {
		return err
	}
	var body struct {
		Content             string `json:"content"`
		SystemRequirementID int64  `json:"system_requirement_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.Content == "" {
		return bodyErr(c, errors.New("content must not be empty"))
	}
	if body.SystemRequirementID <= 0 {
		return bodyErr(c, errors.New("system_requirement_id is required (specs hang on system-requirement shards)"))
	}
	{
		sr, err := s.St.GetSystemRequirement(body.SystemRequirementID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
		}
		if sr.FeatureID != id {
			return bodyErr(c, fmt.Errorf("system requirement %d does not belong to feature %d", body.SystemRequirementID, id))
		}
	}
	ver, err := s.St.SaveSpec(id, body.SystemRequirementID, body.Content)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	title := fmt.Sprintf("Spec SR%d v%d", body.SystemRequirementID, ver)
	s.St.IndexEntity(store.ChunkSource{EntityType: "spec", EntityID: id,
		Title: title, Text: body.Content})
	s.St.Audit(u.ID, u.Name, "spec.update", "feature", id,
		fmt.Sprintf("version=%d system_requirement_id=%d", ver, body.SystemRequirementID))
	return c.JSON(fiber.Map{"version": ver})
}

// handleSavePlan saves a manually revised plan as a new version (B5 acceptance: developers may edit tasks and dependencies).
// body.system_requirement_id>0 (required) writes that shard's plan (symmetric with B5 shards, spec §9.4 g).
func (s *Server) handleSavePlan(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6
	if err != nil {
		return err
	}
	var body struct {
		Content             string `json:"content"`
		SystemRequirementID int64  `json:"system_requirement_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.Content == "" {
		return bodyErr(c, errors.New("content must not be empty"))
	}
	if body.SystemRequirementID <= 0 {
		return bodyErr(c, errors.New("system_requirement_id is required (plans hang on system-requirement shards)"))
	}
	{
		sr, err := s.St.GetSystemRequirement(body.SystemRequirementID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.SYSREQ_NOT_FOUND)
		}
		if sr.FeatureID != id {
			return bodyErr(c, fmt.Errorf("system requirement %d does not belong to feature %d", body.SystemRequirementID, id))
		}
	}
	ver, err := s.St.SavePlan(id, body.SystemRequirementID, body.Content)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "plan.update", "feature", id,
		fmt.Sprintf("version=%d system_requirement_id=%d", ver, body.SystemRequirementID))
	return c.JSON(fiber.Map{"version": ver})
}

// handleListSpecs lists spec versions (spec §9.4 b): ?system_requirement_id=N fetches only
// that shard; the default fetches all shards. Rows carry shard-dimension fields (system_requirement_id /
// repo_id / repo_name / title) so the frontend can group by shard (the response stays a flat list).
func (s *Server) handleListSpecs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	srID, _ := strconv.ParseInt(c.Query("system_requirement_id"), 10, 64)
	list, err := s.St.ListSpecs(id, srID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleListPlans lists a feature's plan versions with shard projections (workflows
// stage drawer §B5; mirrors handleListSpecs).
func (s *Server) handleListPlans(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListPlans(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// featureRecordRow is the list projection of a knowledge record (knowledge-archive spec §3.3):
// the timeline-card fields only — content is deliberately absent from the list and reachable
// solely through the detail endpoint.
type featureRecordRow struct {
	ID         int64      `json:"id"`
	SourceType string     `json:"source_type"`
	Title      string     `json:"title"`
	CreatedAt  time.Time  `json:"created_at"`
	IndexedAt  *time.Time `json:"indexed_at"`
}

// handleFeatureRecords serves GET /features/:id/records: one feature's archive timeline in the
// store's fixed created_at DESC / id DESC order (single-timeline contract, spec §5.1), unpaged
// and with no sort parameter (spec §3.3). A record-free feature answers 200 with an empty array;
// an unknown feature reuses FEATURE_NOT_FOUND.
func (s *Server) handleFeatureRecords(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	recs, err := s.St.ListKnowledgeRecords(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	rows := make([]featureRecordRow, 0, len(recs)) // make: empty features render [], not null
	for i := range recs {
		rows = append(rows, featureRecordRow{
			ID:         recs[i].ID,
			SourceType: recs[i].SourceType,
			Title:      recs[i].Title,
			CreatedAt:  recs[i].CreatedAt,
			IndexedAt:  recs[i].IndexedAt,
		})
	}
	return c.JSON(fiber.Map{"records": rows})
}

// handleFeatureRecordDetail serves GET /features/:id/records/:recordId: one record's full text
// for the read-only detail modal (US-2). A recordId that is non-numeric, unknown, or belonging
// to another feature reuses the generic NOT_FOUND; an unknown feature keeps FEATURE_NOT_FOUND.
func (s *Server) handleFeatureRecordDetail(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.FEATURE_NOT_FOUND)
	}
	recID, _ := idParam(c, "recordId") // non-numeric → 0, matches no row → NOT_FOUND
	recs, err := s.St.ListKnowledgeRecords(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	for i := range recs {
		// Ownership check: the list is already feature-scoped, but the row must explicitly
		// belong to this feature (spec §3.3 recordId contract) — never leak across features.
		if recs[i].ID == recID && recs[i].FeatureID == id {
			r := recs[i]
			return c.JSON(fiber.Map{
				"id":          r.ID,
				"source_type": r.SourceType,
				"title":       r.Title,
				"content":     r.Content,
				"created_at":  r.CreatedAt,
				"indexed_at":  r.IndexedAt,
			})
		}
	}
	return errcode.Fail(c, errcode.NOT_FOUND)
}

// handleGetRelease serves the URL-addressable release detail: the row plus the
// feature/project key chain so the panel can deep-link into the feature page.
func (s *Server) handleGetRelease(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.requireProject(c, "feature:read", s.projectOfRelease(id)); err != nil {
		return err
	}
	rel, featureKey, projectKey, gerr := s.St.GetReleaseDetail(id)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return errcode.FailWrap(c, gerr, errcode.RELEASE_NOT_FOUND)
		}
		return errcode.FailWrap(c, gerr, errcode.INTERNAL_ERROR, gerr)
	}
	runID, err := s.St.WaitingReleaseRun(rel)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"release": rel, "feature_key": featureKey, "project_key": projectKey, "waiting_run_id": runID})
}

func (s *Server) handleUpdateRelease(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "gate:confirm", s.projectOfRelease(id))
	if err != nil {
		return err
	}
	var body struct {
		ReleaseNote  string                 `json:"release_note"`
		RollbackNote string                 `json:"rollback_note"`
		Checklist    model.ReleaseChecklist `json:"checklist"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.UpdateRelease(id, body.ReleaseNote, body.RollbackNote, body.Checklist); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "release.update", "release", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleGraphImpact: material impact surface (G1: graph query).
func (s *Server) handleGraphImpact(c *fiber.Ctx) error {
	if s.G == nil {
		return bodyErr(c, errors.New("graph not enabled"))
	}
	et := c.Query("entity_type")
	eid, _ := strconv.ParseInt(c.Query("entity_id"), 10, 64)
	depth, _ := strconv.Atoi(c.Query("depth"))
	items, err := s.G.Impact(et, eid, depth)
	if err != nil {
		return bodyErr(c, err)
	}
	return c.JSON(items)
}

// ---------- Platform settings and onboarding ----------

// handleListSettings: all known settings (secrets masked), plus the derived
// storage.dataDirLocked flag. Readable by any logged-in user.
func (s *Server) handleListSettings(c *fiber.Ctx) error {
	rows := s.St.ListSettings()
	// D7: storage.dataDirLocked is a per-request derived flag, not a stored
	// setting — the startup DataDir was explicitly overridden (--data /
	// SENTIA_DATA away from DefaultDataDir()), so the General tab renders the
	// data-directory card read-only with an explanation instead of a Modify
	// button. It rides the list response as an extra row (additive: existing
	// key-filtered consumers ignore it) and is deliberately absent from
	// KnownSettings, so PUT /settings can never write it (SetSetting rejects
	// unknown keys).
	locked := s.DataDir != DefaultDataDir()
	rows = append(rows, store.SettingView{
		Key: "storage.dataDirLocked", Name: "Storage Data Directory Locked",
		Set: locked, Value: strconv.FormatBool(locked),
	})
	return c.JSON(rows)
}

// handlePutSetting writes a setting (admin only). An empty value deletes the item.
func (s *Server) handlePutSetting(c *fiber.Ctx) error {
	u := userOf(c)
	if !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	var body struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil || body.Key == "" {
		return bodyErr(c, errors.New("key must not be empty"))
	}
	// The auth.* family owns the JWT signing key and token policy. A generic
	// settings write would let an admin replace the key and invalidate (or
	// forge) every live session.
	if strings.HasPrefix(body.Key, "auth.") {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"auth.* settings are managed by the authentication component")
	}
	// kb.* keys are engine settings with their own gates: system defaults are
	// admin-only and project overrides require kb:write. A generic settings PUT
	// must not become a bypass even for an admin.
	if strings.HasPrefix(body.Key, "kb.") {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"kb.* settings must be written through /api/kb/config/defaults or /api/kb/config/overrides")
	}
	// parser.config carries a structured policy with cross-field validation; a
	// generic settings PUT would bypass /api/parser-config checks.
	if body.Key == parserconfig.SettingKey {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"parser.config must be written through PUT /api/parser-config")
	}
	// execgov.policies carries a validated policy set with cross-field bounds;
	// generic settings writes must go through the owned endpoint.
	if body.Key == execgov.SettingKey {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"execgov.policies must be written through PUT /api/execgov/policies")
	}
	// Coding executor enum guard: only the two registered executors are legal.
	// Empty clears the key and falls back to the woca default.
	if body.Key == store.SettingAgentExecutor && body.Value != "" &&
		!store.ValidAgentExecutor(body.Value) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"agent.executor must be one of "+strings.Join(store.AgentExecutorOptions(), ", "))
	}
	// Auto-review switch guard: the generic settings PUT must not bypass the
	// owned endpoint's 0/1 value domain.
	if body.Key == store.SettingAgentAutoReview && !store.ValidAutoReviewValue(body.Value) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"agent.auto_review must be 0 or 1")
	}
	// Embedding provider enum guard (rembed spec §7): llm.embed_provider accepts
	// only {local, rembed}; anything else is rejected before it reaches the store.
	// Empty stays legal (clears the key, downstream wiring falls back to local).
	// llm.embed_model is deliberately loose (free-text HF repo id, spec §7).
	if body.Key == "llm.embed_provider" && body.Value != "" &&
		body.Value != embed.ProviderLocal && body.Value != embed.ProviderRembed {
		return errcode.Fail(c, errcode.EMBED_PROVIDER_INVALID, body.Value)
	}
	// storage.dataDir is migration-flow-only (D7, final review I2): a direct PUT would
	// repoint the storage root without moving any data — every consumer then reads and
	// writes an empty tree while the real subtrees stay stranded at the old root. The
	// POST /settings/storage/migrate flow owns the key (it moves the subtrees before the
	// cutover), so any direct write — setting OR clearing — is rejected here.
	if body.Key == settingStorageDataDir {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			"storage.dataDir cannot be written directly; use POST /api/settings/storage/migrate (it moves the data subtrees before repointing the root)")
	}
	if err := s.St.SetSetting(body.Key, body.Value); err != nil {
		return bodyErr(c, err)
	}
	if body.Value == "" {
		s.St.Audit(u.ID, u.Name, "settings.clear", "setting", 0, body.Key)
	} else {
		s.St.Audit(u.ID, u.Name, "settings.update", "setting", 0, body.Key)
	}
	// D9 (modeldownload.go): a provider switch to rembed or a model ref
	// change while rembed is active starts the background model download; a
	// switch away from rembed swaps the local embedder back in. The PUT only
	// persists the setting — the download outcome and the swap-in are read
	// via GET /settings/embed-model.
	if body.Key == "llm.embed_provider" || body.Key == "llm.embed_model" {
		s.maybeStartEmbedModelDownload()
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleTestLLM keeps the legacy test endpoint working on top of the provider
// registry test handler; the payload shape is unchanged for existing clients.
func (s *Server) handleTestLLM(c *fiber.Ctx) error {
	u := userOf(c)
	if u == nil || !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	if err := s.handleTestLLMProvider(c); err != nil {
		return err
	}
	s.St.Audit(u.ID, u.Name, "settings.llm.test", "setting", 0, "ok")
	return nil
}

// handleOnboarding: first-use onboarding checklist; returns per-step completion status and entry routes.
func (s *Server) handleOnboarding(c *fiber.Ctx) error {
	var projects, repos, users, features, files int64
	s.St.DB().Model(&model.Project{}).Count(&projects)
	s.St.DB().Model(&model.Repo{}).Count(&repos)
	s.St.DB().Model(&model.User{}).Where("is_admin = 0").Count(&users)
	s.St.DB().Model(&model.Feature{}).Count(&features)
	s.St.DB().Table("app_material_repo_files").Distinct("repo_id").Count(&files)
	_, llmErr := s.St.GlobalLLMProvider()
	llmSet := llmErr == nil
	webhookSet := s.St.GetSetting("ci.webhook") != ""
	steps := []map[string]any{
		{"key": "llm", "label": "配置 LLM（不配则规则降级，随时可补）", "done": llmSet, "route": "/settings", "optional": true},
		{"key": "project", "label": "创建第一个项目", "done": projects > 0, "route": "/projects"},
		{"key": "repo", "label": "接入代码库并感知索引", "done": repos > 0 && files > 0, "route": "/repos"},
		{"key": "member", "label": "邀请团队成员并分组", "done": users > 0, "route": "/org"},
		{"key": "prd", "label": "上传 PRD 开工（或点「启动 Workflow」）", "done": features > 0, "route": "/features"},
		{"key": "ci", "label": "配置 CI 发布 Webhook", "done": webhookSet, "route": "/settings", "optional": true},
	}
	done := true
	for _, st := range steps {
		if opt, _ := st["optional"].(bool); !opt && !st["done"].(bool) {
			done = false
		}
	}
	return c.JSON(fiber.Map{"done": done, "steps": steps})
}
