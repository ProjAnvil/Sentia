// Package store: material entity CRUD (layer A) and workflow artifact persistence (layer B). GORM implementation.
package store

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"sentia/internal/model"
)

var ErrNotFound = gorm.ErrRecordNotFound

// ErrFeatureStateInvalid is the feature state-machine guard sentinel
// (spec 8-P1.2): plain error so this package stays free of errcode imports;
// server startup binds it to FEATURE_STATE_INVALID via RegisterSentinel.
var ErrFeatureStateInvalid = errors.New("illegal state transition")

// ---------- Projects (A1) ----------

func (s *Store) CreateProject(p *model.Project) error {
	p.CreatedAt = Now()
	return s.db.Create(p).Error
}

func (s *Store) UpdateProject(p *model.Project) error {
	return s.db.Model(p).Updates(map[string]any{
		"name": p.Name, "description": p.Description, "group_name": p.GroupName,
		"start_date": p.StartDate, "end_date": p.EndDate,
	}).Error
}

func (s *Store) DeleteProject(id int64) error {
	return s.db.Delete(&model.Project{}, id).Error
}

type ProjectWithCounts struct {
	model.Project
	FeatureCount int64 `json:"feature_count"`
	RepoCount    int64 `json:"repo_count"`
}

func (s *Store) ListProjects() ([]ProjectWithCounts, error) {
	out := []ProjectWithCounts{}
	err := s.db.Table("app_org_projects AS p").
		Select(`p.*,
		  (SELECT COUNT(*) FROM app_flow_features f WHERE f.project_id = p.id) AS feature_count,
		  (SELECT COUNT(*) FROM app_material_repos r WHERE r.project_id = p.id) AS repo_count`).
		Order("p.id DESC").Scan(&out).Error
	return out, err
}

// ---------- Repositories (A2) ----------

func (s *Store) CreateRepo(r *model.Repo, tokenEnc string) error {
	r.TokenEnc = tokenEnc
	r.CreatedAt = Now()
	r.UpdatedAt = Now() // backs the paginated list's updated_at DESC ordering (spec D1)
	return s.db.Create(r).Error
}

func (s *Store) UpdateRepo(r *model.Repo, tokenEnc string) error {
	updates := map[string]any{
		"project_id": r.ProjectID, "name": r.Name, "url": r.URL,
		"branch_strategy": r.BranchStrategy, "default_branch": r.DefaultBranch, "description": r.Description,
		"updated_at": Now(), // a field edit is the "recently updated" signal for the paginated ordering
	}
	if tokenEnc != "" {
		updates["token_enc"] = tokenEnc
	}
	return s.db.Model(&model.Repo{}).Where("id = ?", r.ID).Updates(updates).Error
}

// DeleteRepo deletes a repo and cascades the removal of repo_groups / feature_repos associations and system requirements
// (ADR 0003: association rows only, Knot data untouched; spec §9.2/§9.3: one-hop associations are cleaned with their host).
func (s *Store) DeleteRepo(id int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		// Cascade removals change feature folders (SR declarations and PRD-level
		// repos), so capture the affected features before the association rows go.
		featureIDs := map[int64]bool{}
		var srFeatures, frFeatures []int64
		if err := tx.Model(&model.SystemRequirement{}).Where("repo_id = ?", id).
			Distinct().Pluck("feature_id", &srFeatures).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.FeatureRepo{}).Where("repo_id = ?", id).
			Distinct().Pluck("feature_id", &frFeatures).Error; err != nil {
			return err
		}
		for _, fid := range append(srFeatures, frFeatures...) {
			if fid > 0 {
				featureIDs[fid] = true
			}
		}
		if err := tx.Where("repo_id = ?", id).Delete(&model.RepoGroup{}).Error; err != nil {
			return err
		}
		if err := tx.Where("repo_id = ?", id).Delete(&model.FeatureRepo{}).Error; err != nil {
			return err
		}
		if err := tx.Where("repo_id = ?", id).Delete(&model.SystemRequirement{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&model.Repo{}, id).Error; err != nil {
			return err
		}
		for fid := range featureIDs {
			if err := recordKBChange(tx, "feature", fid, fid, featureProjectID(tx, fid)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) GetRepo(id int64) (*model.Repo, error) {
	var r model.Repo
	if err := s.db.First(&r, id).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// ProjectsOfRepos maps repo ids to their project ids in ONE query (WHERE id IN), the batch
// counterpart of per-repo GetRepo lookups (T12 review: no per-id round trips). Repos missing
// from the map — deleted between list and dispatch — read as project 0 at the caller, exactly
// like a GetRepo miss; an unreadable table degrades to the empty map (repoNames style).
func (s *Store) ProjectsOfRepos(repoIDs []int64) map[int64]int64 {
	out := map[int64]int64{}
	if len(repoIDs) == 0 {
		return out
	}
	var rows []struct {
		ID        int64
		ProjectID int64
	}
	if err := s.db.Table("app_material_repos").Select("id, project_id").Where("id IN ?", repoIDs).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.ProjectID
	}
	return out
}

// ListRepos lists repos; projectID>0 filters by project (project switcher, spec §4.1:
// 0/absent = all; a concrete project filters strictly). LEFT JOIN app_org_projects: repos without a project
// (project_id=0) stay visible in the "all" view (ProjectName empty; the frontend adds a badge).
// Legacy full read for the bare-array /repos shape; the paginated counterpart is ListReposPage.
func (s *Store) ListRepos(projectID int64) ([]model.Repo, error) {
	var projectIDs []int64
	if projectID > 0 {
		projectIDs = []int64{projectID}
	}
	rows := []repoRow{}
	err := applyRepoListScope(s.repoListQuery(), projectIDs, "").
		Order("r.id DESC").Scan(&rows).Error
	return backfillRepoRows(rows), err
}

// repoRow is the scan target for the shared repos list projection: Repo's
// project name and three count fields carry gorm:"-"; Scan does not map them
// (a legacy always-zero bug), so they ride as tagged columns and are
// backfilled after the single round trip.
type repoRow struct {
	model.Repo
	ProjectName string `gorm:"column:project_name"`
	FileCount   int    `gorm:"column:file_count"`
	APICount    int    `gorm:"column:api_count"`
	DBCount     int    `gorm:"column:db_count"`
}

// repoListQuery builds the shared repos list projection (project name + the
// three count backfills) over the aliased repos table.
func (s *Store) repoListQuery() *gorm.DB {
	// api_count is counted via the repo_groups association table (ADR 0003; the knot_ prefix, see internal/knotapi).
	// Counts 0 while the knot tables are not yet created (graph.New on first startup precedes engine table creation); listing is never blocked.
	apiCount := `(SELECT COUNT(*) FROM knot_apis ka JOIN app_material_repo_groups rg ON rg.group_id = ka.group_id WHERE rg.repo_id = r.id) AS api_count`
	if !s.db.Migrator().HasTable("knot_apis") || !s.db.Migrator().HasTable(model.TableAppMaterialRepoGroups) {
		apiCount = `0 AS api_count`
	}
	return s.db.Table("app_material_repos AS r").
		Select(`r.*, p.name AS project_name,
		  (SELECT COUNT(*) FROM app_material_repo_files f WHERE f.repo_id = r.id) AS file_count,
		  ` + apiCount + `,
		  (SELECT COUNT(*) FROM app_material_databases d WHERE d.repo_id = r.id) AS db_count`).
		Joins("LEFT JOIN app_org_projects p ON p.id = r.project_id")
}

// applyRepoListScope adds the row filters shared by the count and page halves
// of the paginated read (and the legacy list): project scope and the q LIKE.
// An empty projectIDs slice means "no project filter" — the all view that
// deliberately keeps unattached repos (project_id=0) visible; a non-empty
// slice strictly narrows to those projects. Callers representing an empty
// RBAC union must short-circuit BEFORE reaching here (see ListReposPageScoped).
func applyRepoListScope(db *gorm.DB, projectIDs []int64, search string) *gorm.DB {
	if len(projectIDs) > 0 {
		db = db.Where("r.project_id IN ?", projectIDs)
	}
	if search != "" {
		like := "%" + likeEscape(search) + "%"
		db = db.Where(`(r.name LIKE ? ESCAPE '\' OR r.url LIKE ? ESCAPE '\')`, like, like)
	}
	return db
}

// likeEscape neutralizes LIKE metacharacters in user search text so q stays a
// literal substring test (% and _ would otherwise act as wildcards); queries
// that use it must opt in with ESCAPE '\'.
func likeEscape(s string) string {
	r := strings.ReplaceAll(s, `\`, `\\`)
	r = strings.ReplaceAll(r, `%`, `\%`)
	return strings.ReplaceAll(r, `_`, `\_`)
}

// backfillRepoRows copies the computed columns (project name + three counts)
// from scan rows into model values. Always returns a non-nil slice so JSON
// encodes an empty page as [] rather than null.
func backfillRepoRows(rows []repoRow) []model.Repo {
	out := make([]model.Repo, len(rows))
	for i := range rows {
		rows[i].Repo.ProjectName = rows[i].ProjectName
		rows[i].Repo.FileCount = rows[i].FileCount
		rows[i].Repo.APICount = rows[i].APICount
		rows[i].Repo.DBCount = rows[i].DBCount
		out[i] = rows[i].Repo
	}
	return out
}

// PageQuery is the shared pagination parameter pair (scale-readiness spec D1):
// every List*Page function normalizes through it — page < 1 becomes 1, size
// clamps to 1..200 with 50 as the default — so handlers echo the effective
// values and the LIMIT/OFFSET math lives in one place.
type PageQuery struct {
	Page int
	Size int
}

// pageMax is the page cap that keeps Offset() inside int range even for
// adversarial ?page= values; a billion pages is past any real dataset.
const pageMax = 1_000_000_000

// Normalize applies the page/size contract (1-based page, size 1..200,
// default 50). Idempotent: store reads normalize defensively, handlers
// normalize once for the echo.
func (p PageQuery) Normalize() PageQuery {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.Page > pageMax {
		p.Page = pageMax
	}
	switch {
	case p.Size < 1:
		p.Size = 50
	case p.Size > 200:
		p.Size = 200
	}
	return p
}

// Offset is the LIMIT/OFFSET offset for the normalized page.
func (p PageQuery) Offset() int { return (p.Page - 1) * p.Size }

// ListReposPage is the paginated /repos read side (scale-readiness spec D1/§3):
// the same rows and project semantics as ListRepos (projectID 0 = all
// including unattached) plus the q LIKE filter, fixed updated_at DESC
// ordering (id DESC tiebreak; rows predating the column are NULL and sort
// last) and a separate COUNT under the identical WHERE.
func (s *Store) ListReposPage(projectID int64, q string, page, size int) ([]model.Repo, int64, error) {
	var projectIDs []int64
	if projectID > 0 {
		projectIDs = []int64{projectID}
	}
	return s.listReposPage(projectIDs, q, page, size, true)
}

// ListReposPageNoCount is the count-free traversal variant (platform hardening
// §4, window COUNT fix): the same rows/order/filters as ListReposPage without
// the COUNT half. For walk-style callers that derive their own totals (the
// /repos structure_status candidate window), the per-page COUNT is pure waste.
func (s *Store) ListReposPageNoCount(projectID int64, q string, page, size int) ([]model.Repo, error) {
	var projectIDs []int64
	if projectID > 0 {
		projectIDs = []int64{projectID}
	}
	rows, _, err := s.listReposPage(projectIDs, q, page, size, false)
	return rows, err
}

// ListReposPageScoped is the RBAC variant for regular users: the union of
// their member projects (DR4 parity with the legacy per-project loop in
// handleRepos). An empty slice yields an empty page — never the unfiltered
// set; a nil slice is deliberately treated the same as empty for safety.
func (s *Store) ListReposPageScoped(projectIDs []int64, q string, page, size int) ([]model.Repo, int64, error) {
	if len(projectIDs) == 0 {
		return []model.Repo{}, 0, nil
	}
	return s.listReposPage(projectIDs, q, page, size, true)
}

// ListReposPageScopedNoCount is the count-free traversal variant of the scoped
// read (see ListReposPageNoCount) with the same empty-slice safety.
func (s *Store) ListReposPageScopedNoCount(projectIDs []int64, q string, page, size int) ([]model.Repo, error) {
	if len(projectIDs) == 0 {
		return []model.Repo{}, nil
	}
	rows, _, err := s.listReposPage(projectIDs, q, page, size, false)
	return rows, err
}

func (s *Store) listReposPage(projectIDs []int64, search string, page, size int, withCount bool) ([]model.Repo, int64, error) {
	pq := PageQuery{Page: page, Size: size}.Normalize()

	var total int64
	if withCount {
		if err := applyRepoListScope(s.db.Table("app_material_repos AS r"), projectIDs, search).Count(&total).Error; err != nil {
			return nil, 0, err
		}
	}

	rows := []repoRow{}
	err := applyRepoListScope(s.repoListQuery(), projectIDs, search).
		Order("r.updated_at DESC, r.id DESC").
		Limit(pq.Size).Offset(pq.Offset()).
		Scan(&rows).Error
	return backfillRepoRows(rows), total, err
}

func (s *Store) RepoTokenEnc(id int64) (string, error) {
	var r model.Repo
	if err := s.db.Select("token_enc").First(&r, id).Error; err != nil {
		return "", err
	}
	return r.TokenEnc, nil
}

// ReplaceRepoFiles rebuilds a repo's file index (A2: produced after registration, incremental on HEAD changes).
func (s *Store) ReplaceRepoFiles(repoID int64, files []model.RepoFile) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("repo_id = ?", repoID).Delete(&model.RepoFile{}).Error; err != nil {
			return err
		}
		if len(files) == 0 {
			return nil
		}
		return tx.CreateInBatches(files, 200).Error
	})
}

func (s *Store) ListRepoFiles(repoID int64) ([]model.RepoFile, error) {
	out := []model.RepoFile{}
	return out, s.db.Where("repo_id = ?", repoID).Order("path").Find(&out).Error
}

// ---------- Databases / snapshots / diffs (A4) ----------

func (s *Store) CreateDatabase(d *model.Database, dsnEnc string) error {
	d.DSNEnc = dsnEnc
	d.CreatedAt = Now()
	return s.db.Create(d).Error
}

func (s *Store) DeleteDatabase(id int64) error {
	return s.db.Delete(&model.Database{}, id).Error
}

func (s *Store) ListDatabases() ([]model.Database, error) {
	out := []model.Database{}
	err := s.db.Table("app_material_databases AS d").
		Select(`d.*, r.name AS repo_name`).
		Joins("JOIN app_material_repos r ON r.id = d.repo_id").
		Order("d.id DESC").Scan(&out).Error
	if err != nil {
		return out, err
	}
	// latest_snapshot is a computed column: the LatestSnapshot field carries gorm:"-"; Scan does not map it,
	// so backfill uniformly with a grouped MAX(version), keeping the list fresh right after a snapshot.
	var vers []struct {
		DatabaseID int64 `gorm:"column:database_id"`
		V          int   `gorm:"column:v"`
	}
	if err := s.db.Table("app_material_schema_snapshots").
		Select("database_id, MAX(version) AS v").
		Group("database_id").Scan(&vers).Error; err == nil {
		byID := map[int64]int{}
		for _, x := range vers {
			byID[x.DatabaseID] = x.V
		}
		for i := range out {
			out[i].LatestSnapshot = byID[out[i].ID]
		}
	}
	return out, nil
}

func (s *Store) DatabaseDSNEnc(id int64) (string, error) {
	var d model.Database
	if err := s.db.Select("dsn_enc").First(&d, id).Error; err != nil {
		return "", err
	}
	return d.DSNEnc, nil
}

func (s *Store) DatabaseType(id int64) (string, error) {
	var d model.Database
	if err := s.db.Select("db_type").First(&d, id).Error; err != nil {
		return "", err
	}
	return d.DBType, nil
}

// SaveSnapshot stores a snapshot and generates the diff against the previous version (versioned).
func (s *Store) SaveSnapshot(databaseID int64, schemaJSON string) (version int, diffJSON string, err error) {
	var prev model.SchemaSnapshot
	prevErr := s.db.Where("database_id = ?", databaseID).Order("version DESC").First(&prev).Error
	diffJSON = SchemaDiffJSON(prev.SchemaJSON, schemaJSON)
	ver := 1
	if prevErr == nil {
		ver = prev.Version + 1
	}
	snap := model.SchemaSnapshot{DatabaseID: databaseID, Version: ver, SchemaJSON: schemaJSON, CreatedAt: Now()}
	if err := s.db.Create(&snap).Error; err != nil {
		return 0, "", err
	}
	if prevErr == nil {
		diff := model.SchemaDiff{DatabaseID: databaseID, FromVersion: prev.Version, ToVersion: ver, DiffJSON: diffJSON, CreatedAt: Now()}
		_ = s.db.Create(&diff).Error
	}
	return ver, diffJSON, nil
}

func (s *Store) ListSnapshots(databaseID int64) ([]model.SchemaSnapshot, error) {
	out := []model.SchemaSnapshot{}
	return out, s.db.Where("database_id = ?", databaseID).Order("version DESC").Find(&out).Error
}

func (s *Store) ListDiffs(databaseID int64) ([]model.SchemaDiff, error) {
	out := []model.SchemaDiff{}
	return out, s.db.Where("database_id = ?", databaseID).Order("id DESC").Find(&out).Error
}

// ---------- Redis key designs (A4, manual entry) ----------

func (s *Store) CreateRedisKey(k *model.RedisKeyDesign) error {
	// Design materials v2 (Task 5): manual entries default to confirmed/manual (consistent with the legacy backfill),
	// preventing ''-status rows from bypassing the draft/confirm semantics.
	if k.Status == "" {
		k.Status = designStatusConfirmed
	}
	if k.Source == "" {
		k.Source = designSourceManual
	}
	k.CreatedAt = Now()
	return s.db.Create(k).Error
}

func (s *Store) DeleteRedisKey(id int64) error {
	return s.db.Delete(&model.RedisKeyDesign{}, id).Error
}

func (s *Store) ListRedisKeys(repoID int64) ([]model.RedisKeyDesign, error) {
	out := []model.RedisKeyDesign{}
	q := s.db.Table("app_design_redis_keys AS k").
		Select("k.*, r.name AS repo_name").
		Joins("JOIN app_material_repos r ON r.id = k.repo_id")
	if repoID > 0 {
		q = q.Where("k.repo_id = ?", repoID)
	}
	return out, q.Order("k.id DESC").Scan(&out).Error
}

// ListRedisKeysByFeature fetches keys attached to a feature (A4 acceptance).
func (s *Store) ListRedisKeysByFeature(featureID int64) ([]model.RedisKeyDesign, error) {
	out := []model.RedisKeyDesign{}
	return out, s.db.Table("app_design_redis_keys AS k").
		Select("k.*, r.name AS repo_name").
		Joins("JOIN app_material_repos r ON r.id = k.repo_id").
		Where("k.feature_id = ?", featureID).
		Order("k.id DESC").Scan(&out).Error
}

// ListRedisKeysByRepos fetches keys of a set of repos (fallback for B3 exploration filtered by attachment).
func (s *Store) ListRedisKeysByRepos(repoIDs []int64) ([]model.RedisKeyDesign, error) {
	out := []model.RedisKeyDesign{}
	if len(repoIDs) == 0 {
		return out, nil
	}
	return out, s.db.Table("app_design_redis_keys AS k").
		Select("k.*, r.name AS repo_name").
		Joins("JOIN app_material_repos r ON r.id = k.repo_id").
		Where("k.repo_id IN ?", repoIDs).
		Order("k.id DESC").Scan(&out).Error
}

// ---------- Test cases (A5) ----------

func (s *Store) CreateTestCase(c *model.TestCase) error {
	c.CreatedAt = Now()
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Create(c)
		return recordKBChangeForResult(tx, res, "testcase", c.ID, c.FeatureID, featureProjectID(tx, c.FeatureID))
	})
}

func (s *Store) UpdateTestCase(c *model.TestCase) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Model(c).Updates(map[string]any{
			"title": c.Title, "preconditions": c.Preconditions, "steps": c.Steps,
			"expected": c.Expected, "env_runtime": c.EnvRuntime, "result": c.Result,
			"requirement_id": c.RequirementID, "feature_id": c.FeatureID,
			"system_requirement_id": c.SystemRequirementID,
		})
		return recordKBChangeForResult(tx, res, "testcase", c.ID, c.FeatureID, featureProjectID(tx, c.FeatureID))
	})
}

func (s *Store) DeleteTestCase(id int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		var found []int64
		if err := tx.Model(&model.TestCase{}).Where("id = ?", id).
			Pluck("feature_id", &found).Error; err != nil {
			return err
		}
		var featureID int64
		if len(found) > 0 {
			featureID = found[0]
		}
		res := tx.Delete(&model.TestCase{}, id)
		return recordKBChangeForResult(tx, res, "testcase", featureID, featureID, featureProjectID(tx, featureID))
	})
}

// ListTestCases lists test cases; featureID>0 filters by feature, projectID>0 filters by project via a
// feature join (spec §4.1: 0/absent = all). Carries item/system-requirement shard
// title projections (spec §9.4 e: shard cases stay traceable in display); projected fields carry gorm:"-",
// Scan does not map them, backfilled via a row struct (same approach as ListRepos).
func (s *Store) ListTestCases(featureID, projectID int64) ([]model.TestCase, error) {
	type caseRow struct {
		model.TestCase
		RequirementTitle       string `gorm:"column:requirement_title"`
		SystemRequirementTitle string `gorm:"column:system_requirement_title"`
	}
	rows := []caseRow{}
	q := s.db.Table("app_quality_test_cases AS c").
		Select("c.*, r.title AS requirement_title, sr.title AS system_requirement_title").
		Joins("LEFT JOIN app_flow_requirements r ON r.id = c.requirement_id").
		Joins("LEFT JOIN app_flow_system_requirements sr ON sr.id = c.system_requirement_id")
	if featureID > 0 {
		q = q.Where("c.feature_id = ?", featureID)
	}
	if projectID > 0 {
		q = q.Joins("JOIN app_flow_features f ON f.id = c.feature_id").Where("f.project_id = ?", projectID)
	}
	err := q.Order("c.id").Scan(&rows).Error
	out := make([]model.TestCase, len(rows))
	for i := range rows {
		rows[i].TestCase.RequirementTitle = rows[i].RequirementTitle
		rows[i].TestCase.SystemRequirementTitle = rows[i].SystemRequirementTitle
		out[i] = rows[i].TestCase
	}
	return out, err
}

// ---------- Templates (A6) ----------

func (s *Store) ListTemplates(kind string) ([]model.Template, error) {
	out := []model.Template{}
	q := s.db.Order("kind, version DESC")
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	return out, q.Find(&out).Error
}

func (s *Store) CreateTemplate(name, kind, content string, isDefault bool, rollout int) error {
	if rollout < 0 || rollout > 100 {
		return fmt.Errorf("gray percent must be 0-100")
	}
	var maxVer int
	s.db.Model(&model.Template{}).Where("name = ?", name).Select("COALESCE(MAX(version), 0)").Scan(&maxVer)
	return s.db.Create(&model.Template{
		Name: name, Kind: kind, Content: content, Version: maxVer + 1, IsDefault: isDefault, Rollout: rollout, CreatedAt: Now(),
	}).Error
}

// DefaultTemplate returns the currently effective default template of a kind; skips versions with rollout 0 (disabled) (A6).
func (s *Store) DefaultTemplate(kind string) (name, content string, version int, err error) {
	var t model.Template
	err = s.db.Where("kind = ? AND rollout > 0", kind).Order("is_default DESC, version DESC").First(&t).Error
	return t.Name, t.Content, t.Version, err
}

// GetTemplate fetches a single template version by id (version-query endpoint).
func (s *Store) GetTemplate(id int64) (*model.Template, error) {
	var t model.Template
	if err := s.db.First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// TemplateByNameVersion fetches a template by name+version (historical versions are immutable; used for run-pin replay).
func (s *Store) TemplateByNameVersion(name string, version int) (*model.Template, error) {
	var t model.Template
	if err := s.db.Where("name = ? AND version = ?", name, version).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// UpdateTemplate updates a template (A6-2, PUT endpoint): content changes produce a new version (historical
// versions immutable; same name takes max(version)+1); unchanged content updates metadata in place (name /
// is_default / rollout; nil pointers keep current values). Returns the effective template row (possibly a new version).
func (s *Store) UpdateTemplate(id int64, name, content string, isDefault *bool, rollout *int) (*model.Template, error) {
	var cur model.Template
	if err := s.db.First(&cur, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if rollout != nil && (*rollout < 0 || *rollout > 100) {
		return nil, fmt.Errorf("gray percent must be 0-100")
	}
	if name == "" {
		name = cur.Name
	}
	def, ro := cur.IsDefault, cur.Rollout
	if isDefault != nil {
		def = *isDefault
	}
	if rollout != nil {
		ro = *rollout
	}
	if content != "" && content != cur.Content {
		// content change -> new version: the old row is kept verbatim (immutable); the version number increments along the name dimension.
		var maxVer int
		s.db.Model(&model.Template{}).Where("name = ?", name).
			Select("COALESCE(MAX(version), 0)").Scan(&maxVer)
		next := &model.Template{
			Name: name, Kind: cur.Kind, Content: content, Version: maxVer + 1,
			IsDefault: def, Rollout: ro, CreatedAt: Now(),
		}
		if err := s.db.Create(next).Error; err != nil {
			return nil, err
		}
		return next, nil
	}
	if err := s.db.Model(&model.Template{}).Where("id = ?", id).
		Updates(map[string]any{"name": name, "is_default": def, "rollout": ro}).Error; err != nil {
		return nil, err
	}
	cur.Name, cur.IsDefault, cur.Rollout = name, def, ro
	return &cur, nil
}

// ---------- Features (A9) + state machine ----------

func (s *Store) CreateFeature(f *model.Feature) error {
	f.State = "draft"
	f.CreatedAt = Now()
	f.UpdatedAt = Now()
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Create(f)
		if err := recordKBChangeForResult(tx, res, "feature", f.ID, f.ID, f.ProjectID); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) UpdateFeature(f *model.Feature) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Model(f).Updates(map[string]any{
			"project_id": f.ProjectID, "title": f.Title, "description": f.Description,
			"iteration_id": f.IterationID, "updated_at": Now(),
		})
		return recordKBChangeForResult(tx, res, "feature", f.ID, f.ID, f.ProjectID)
	})
}

// DeleteFeature deletes a feature and cascades cleanup of PRD-level declarations, system
// requirements (spec §9.2/§9.3) and the feature's defects with their defect_events rows
// (sidebar IA §14.5 orphan rule: a defect without its feature must not linger in lists —
// defects carry no standalone value outside the feature lifecycle). defect_events are
// removed through a defect-id subselect BEFORE the defects themselves (events have no
// feature_id column); test_cases are deliberately NOT cascaded (ledger ruling: historical
// execution evidence outlives its feature).
func (s *Store) DeleteFeature(id int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		if err := tx.Where("feature_id = ?", id).Delete(&model.FeatureRepo{}).Error; err != nil {
			return err
		}
		if err := tx.Where("feature_id = ?", id).Delete(&model.SystemRequirement{}).Error; err != nil {
			return err
		}
		defectIDs := tx.Model(&model.Defect{}).Select("id").Where("feature_id = ?", id)
		if err := tx.Where("defect_id IN (?)", defectIDs).Delete(&model.DefectEvent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("feature_id = ?", id).Delete(&model.Defect{}).Error; err != nil {
			return err
		}
		// PRD documents rows go with the feature; the server handler removes the
		// prd-files/<featureID>/ directory and the per-doc "prd" vectors around this call.
		if err := tx.Where("feature_id = ?", id).Delete(&model.PRDDocument{}).Error; err != nil {
			return err
		}
		projectID := featureProjectID(tx, id)
		res := tx.Delete(&model.Feature{}, id)
		return recordKBChangeForResult(tx, res, "feature", id, id, projectID)
	})
}

func (s *Store) GetFeature(id int64) (*model.Feature, error) {
	var f model.Feature
	err := s.db.Table("app_flow_features AS f").
		Select("f.*, p.name AS project_name, sp.name AS sprint_name").
		Joins("JOIN app_org_projects p ON p.id = f.project_id").
		Joins("LEFT JOIN app_flow_sprints sp ON sp.id = f.iteration_id").
		Where("f.id = ?", id).Scan(&f).Error
	if err != nil {
		return nil, err
	}
	if f.ID == 0 {
		return nil, ErrNotFound
	}
	return &f, nil
}

func (s *Store) ListFeatures(projectID int64) ([]model.Feature, error) {
	return s.listFeatures(projectID, 0)
}

// ListFeaturesBySprint fetches the features of a sprint (A8 acceptance: list export).
func (s *Store) ListFeaturesBySprint(sprintID int64) ([]model.Feature, error) {
	return s.listFeatures(0, sprintID)
}

// featureListQuery builds the shared features list projection (project and
// sprint name backfills) over the aliased features table.
func (s *Store) featureListQuery() *gorm.DB {
	return s.db.Table("app_flow_features AS f").
		Select("f.*, p.name AS project_name, sp.name AS sprint_name").
		Joins("JOIN app_org_projects p ON p.id = f.project_id").
		Joins("LEFT JOIN app_flow_sprints sp ON sp.id = f.iteration_id")
}

// applyFeatureListScope adds the row filters shared by the count and page
// halves of the paginated read (and the legacy list): project scope, the title
// q LIKE and the status filter (an exact match on the model's lifecycle
// `state` column — the query param keeps the cross-list "status" name per
// spec D1). An empty projectIDs slice means "no project filter"; callers
// representing an empty RBAC union must short-circuit BEFORE reaching here
// (see ListFeaturesPageScoped).
func applyFeatureListScope(db *gorm.DB, projectIDs []int64, search, state string) *gorm.DB {
	if len(projectIDs) > 0 {
		db = db.Where("f.project_id IN ?", projectIDs)
	}
	if search != "" {
		db = db.Where(`f.title LIKE ? ESCAPE '\'`, "%"+likeEscape(search)+"%")
	}
	if state != "" {
		db = db.Where("f.state = ?", state)
	}
	return db
}

// featureProjectIDs normalizes the single-project filter shape of
// ListFeatures into the shared scope's slice convention (0/absent = no filter).
func featureProjectIDs(projectID int64) []int64 {
	if projectID > 0 {
		return []int64{projectID}
	}
	return nil
}

// featureRow is the scan target for the shared features list projection:
// Feature's project/sprint name fields carry gorm:"-"; Scan does not map them
// (the same legacy always-empty projection bug the repos list had), so they
// ride as tagged columns and are backfilled after the single round trip.
type featureRow struct {
	model.Feature
	ProjectName string `gorm:"column:project_name"`
	SprintName  string `gorm:"column:sprint_name"`
}

func (r featureRow) toFeature() model.Feature {
	r.Feature.ProjectName = r.ProjectName
	r.Feature.SprintName = r.SprintName
	return r.Feature
}

// backfillFeatureRows copies the projected names from scan rows into model
// values. Always returns a non-nil slice so JSON encodes an empty page as []
// rather than null.
func backfillFeatureRows(rows []featureRow) []model.Feature {
	out := make([]model.Feature, len(rows))
	for i := range rows {
		out[i] = rows[i].toFeature()
	}
	return out
}

func (s *Store) listFeatures(projectID, sprintID int64) ([]model.Feature, error) {
	q := s.featureListQuery()
	if sprintID > 0 {
		q = q.Where("f.iteration_id = ?", sprintID)
	}
	rows := []featureRow{}
	err := applyFeatureListScope(q, featureProjectIDs(projectID), "", "").
		Order("f.id DESC").Scan(&rows).Error
	return backfillFeatureRows(rows), err
}

// ListFeaturesPage is the paginated /features read side (scale-readiness spec
// D1/§3): the same rows and project semantics as ListFeatures plus the title
// q LIKE and the status filter, fixed updated_at DESC ordering (id DESC
// tiebreak) and a separate COUNT under the identical WHERE. projectID 0 = all.
func (s *Store) ListFeaturesPage(projectID int64, q, status string, page, size int) ([]model.Feature, int64, error) {
	return s.listFeaturesPage(featureProjectIDs(projectID), q, status, page, size)
}

// ListFeaturesPageScoped is the RBAC variant for regular users: the union of
// their member projects (DR4 parity with the legacy per-project loop in
// handleFeatures). An empty slice yields an empty page — never the unfiltered
// set; a nil slice is deliberately treated the same as empty for safety.
func (s *Store) ListFeaturesPageScoped(projectIDs []int64, q, status string, page, size int) ([]model.Feature, int64, error) {
	if len(projectIDs) == 0 {
		return []model.Feature{}, 0, nil
	}
	return s.listFeaturesPage(projectIDs, q, status, page, size)
}

// listFeaturesPage is the shared core of the two paginated reads: one COUNT
// (the INNER JOIN app_org_projects is kept — it hides orphaned features from the list,
// so the count must agree with the page) plus the LIMIT/OFFSET page over the
// identical WHERE, ordered updated_at DESC.
func (s *Store) listFeaturesPage(projectIDs []int64, search, state string, page, size int) ([]model.Feature, int64, error) {
	pq := PageQuery{Page: page, Size: size}.Normalize()

	var total int64
	if err := applyFeatureListScope(
		s.db.Table("app_flow_features AS f").Joins("JOIN app_org_projects p ON p.id = f.project_id"),
		projectIDs, search, state).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows := []featureRow{}
	err := applyFeatureListScope(s.featureListQuery(), projectIDs, search, state).
		Order("f.updated_at DESC, f.id DESC").
		Limit(pq.Size).Offset(pq.Offset()).
		Scan(&rows).Error
	return backfillFeatureRows(rows), total, err
}

// AdvanceFeature advances the state machine; an illegal transition returns an error and records an audit.
// Idempotent: current state == target state returns directly (no audit written).
func (s *Store) AdvanceFeature(id int64, to, byUser string, userID int64) error {
	err := s.inKBTx(func(tx *gorm.DB) error {
		return advanceFeatureTx(tx, id, to, byUser, userID)
	})
	if errors.Is(err, ErrFeatureStateInvalid) {
		s.Audit(userID, byUser, "feature.state.rejected", "feature", id, err.Error())
	}
	return err
}

func advanceFeatureTx(tx *gorm.DB, id int64, to, byUser string, userID int64) error {
	s := &Store{db: tx}
	f, err := s.GetFeature(id)
	if err != nil {
		return err
	}
	if f.State == to {
		return nil
	}
	if !model.CanTransition(f.State, to) {
		return fmt.Errorf("feature state %s does not allow %s: %w", f.State, to, ErrFeatureStateInvalid)
	}
	// Guard every jump across testing, without retroactively blocking historical deliveries.
	if model.CanTransition(f.State, "in_test") && (to == "in_test" || model.CanTransition("in_test", to)) {
		if err := checkDelivery(tx, id); err != nil {
			return err
		}
	}
	from := f.State
	// updated_at is stamped explicitly (UTC Now(), the UpdateFeature/TransitionDefect
	// precedent): relying on GORM's auto-touch would store the local time zone's offset,
	// and the paginated list's fixed updated_at DESC ordering compares stored strings —
	// mixed offsets would misorder rows across zone boundaries.
	res := tx.Model(&model.Feature{}).Where("id = ?", id).
		Updates(map[string]any{"state": to, "updated_at": Now()})
	if err := recordKBChangeForResult(tx, res, "feature", id, id, f.ProjectID); err != nil {
		return err
	}
	s.Audit(userID, byUser, "feature.state", "feature", id, fmt.Sprintf("%s → %s", from, to))
	return nil
}

// FeatureCycleStats is the north-star metric baseline: time from draft to released per feature.
func (s *Store) FeatureCycleStats() (map[string]any, error) {
	var row struct {
		Total       int64   `json:"total"`
		Released    int64   `json:"released"`
		AvgCycleDay float64 `json:"avg_cycle_days"`
	}
	err := s.db.Table("app_flow_features").Select(
		`COUNT(*) AS total,
		 SUM(CASE WHEN state = 'released' THEN 1 ELSE 0 END) AS released,
		 AVG(CASE WHEN state = 'released' THEN (julianday(updated_at) - julianday(created_at)) END) AS avg_cycle_day`).
		Scan(&row).Error
	if err != nil {
		return map[string]any{}, err
	}
	return map[string]any{
		"total": row.Total, "released": row.Released, "avg_cycle_days": row.AvgCycleDay,
	}, nil
}

// ---------- Sprints (A8) ----------

func (s *Store) CreateSprint(sp *model.Sprint) error {
	return s.db.Create(sp).Error
}

func (s *Store) DeleteSprint(id int64) error {
	return s.db.Delete(&model.Sprint{}, id).Error
}

func (s *Store) ListSprints(projectID int64) ([]model.Sprint, error) {
	out := []model.Sprint{}
	q := s.db.Table("app_flow_sprints AS s").
		Select("s.*, (SELECT COUNT(*) FROM app_flow_features f WHERE f.iteration_id = s.id) AS feature_count")
	if projectID > 0 {
		q = q.Where("s.project_id = ?", projectID)
	}
	return out, q.Order("s.id DESC").Scan(&out).Error
}

// ---------- Release records (A10) ----------

func (s *Store) CreateRelease(r *model.Release) error {
	r.CreatedAt = Now()
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Create(r)
		return recordKBChangeForResult(tx, res, "release", r.ID, r.FeatureID, featureProjectID(tx, r.FeatureID))
	})
}

// releaseFeatureID resolves the feature a release folder belongs to; used by
// release-scoped outbox rows so materialization can regenerate that feature.
func releaseFeatureID(tx *gorm.DB, id int64) int64 {
	var found []int64
	_ = tx.Model(&model.Release{}).Where("id = ?", id).Pluck("feature_id", &found).Error
	if len(found) == 0 {
		return 0
	}
	return found[0]
}

func (s *Store) ArchiveRelease(id int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Model(&model.Release{}).Where("id = ? AND status = 'draft'", id).Update("status", "archived")
		if err := requireReleaseChange(res); err != nil {
			return err
		}
		var rel model.Release
		if err := tx.First(&rel, id).Error; err != nil {
			return err
		}
		if err := rel.Checklist.Validate(); err != nil {
			return err
		}
		return recordKBChange(tx, "release", id, rel.FeatureID, featureProjectID(tx, rel.FeatureID))
	})
}

// LatestRelease returns the latest release record of a feature.
func (s *Store) LatestRelease(featureID int64) (*model.Release, error) {
	var r model.Release
	if err := s.db.Where("feature_id = ?", featureID).Order("id DESC").First(&r).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// SetReleaseWebhookStatus records the CI webhook delivery status.
func (s *Store) SetReleaseWebhookStatus(id int64, status string) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		featureID := releaseFeatureID(tx, id)
		res := tx.Model(&model.Release{}).Where("id = ?", id).Update("webhook_status", status)
		return recordKBChangeForResult(tx, res, "release", id, featureID, featureProjectID(tx, featureID))
	})
}

// UpdateReleasePayload updates a release record's payload (code diff etc.).
func (s *Store) UpdateReleasePayload(id int64, payload string) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		featureID := releaseFeatureID(tx, id)
		res := tx.Model(&model.Release{}).Where("id = ?", id).Update("payload_json", payload)
		return recordKBChangeForResult(tx, res, "release", id, featureID, featureProjectID(tx, featureID))
	})
}

// ListReleases lists release records; featureID>0 filters by feature, projectID>0 filters
// by project via a feature join (spec §4.1: 0/absent = all).
func (s *Store) ListReleases(featureID, projectID int64) ([]model.Release, error) {
	out := []model.Release{}
	q := s.db.Table("app_flow_releases AS r").
		Select("r.*, f.title AS feature_title").
		Joins("JOIN app_flow_features f ON f.id = r.feature_id")
	if featureID > 0 {
		q = q.Where("r.feature_id = ?", featureID)
	}
	if projectID > 0 {
		q = q.Where("f.project_id = ?", projectID)
	}
	return out, q.Order("r.id DESC").Scan(&out).Error
}

// GetReleaseDetail fetches one release with its cross-entity key chain (feature key +
// project key) — the URL-addressable release panel's payload (2026-11-20 shareable-detail
// ruling). Missing feature/project degrade to empty strings, never an error.
func (s *Store) GetReleaseDetail(id int64) (*model.Release, string, string, error) {
	var rel model.Release
	if err := s.db.First(&rel, id).Error; err != nil {
		return nil, "", "", err
	}
	featureKey, projectKey := "", ""
	if f, err := s.GetFeature(rel.FeatureID); err == nil {
		rel.FeatureTitle = f.Title
		featureKey = f.Key
		if f.Key != "" {
			var p model.Project
			if err := s.db.Select("key").Where("id = ?", f.ProjectID).First(&p).Error; err == nil {
				projectKey = p.Key
			}
		}
	}
	return &rel, featureKey, projectKey, nil
}

// ---------- Environment probing (A11) ----------

func (s *Store) ReplaceProbes(results []model.ProbeResult) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("1 = 1").Delete(&model.ProbeResult{}).Error; err != nil {
			return err
		}
		for i := range results {
			results[i].DiscoveredAt = Now()
		}
		if len(results) == 0 {
			return nil
		}
		return tx.CreateInBatches(results, 50).Error
	})
}

func (s *Store) ListProbes() ([]model.ProbeResult, error) {
	out := []model.ProbeResult{}
	return out, s.db.Order("kind, name").Find(&out).Error
}

func (s *Store) ProbeSummary() string {
	probes, err := s.ListProbes()
	if err != nil || len(probes) == 0 {
		return "未发现可用运行时"
	}
	out := ""
	for _, p := range probes {
		out += fmt.Sprintf("%s(%s %s) ", p.Name, p.Version, p.Path)
	}
	return out
}

// ---------- Requirement items and associations (B1/B2 artifacts) ----------

func (s *Store) ReplaceRequirements(featureID int64, items []model.Requirement) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		var ids []int64
		tx.Model(&model.Requirement{}).Where("feature_id = ?", featureID).Pluck("id", &ids)
		if len(ids) > 0 {
			if err := tx.Where("requirement_id IN ?", ids).Delete(&model.RequirementRepo{}).Error; err != nil {
				return err
			}
		}
		deleted := tx.Where("feature_id = ?", featureID).Delete(&model.Requirement{})
		if deleted.Error != nil {
			return deleted.Error
		}
		created := 0
		for i := range items {
			items[i].ID = 0
			items[i].FeatureID = featureID
			items[i].CreatedAt = Now()
			if err := tx.Create(&items[i]).Error; err != nil {
				return err
			}
			created++
		}
		if deleted.RowsAffected == 0 && created == 0 {
			return nil
		}
		return recordKBChange(tx, "requirement", featureID, featureID, featureProjectID(tx, featureID))
	})
}

func (s *Store) UpdateRequirement(id int64, title, description, ambiguity string) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		var found []int64
		if err := tx.Model(&model.Requirement{}).Where("id = ?", id).
			Pluck("feature_id", &found).Error; err != nil {
			return err
		}
		res := tx.Model(&model.Requirement{}).Where("id = ?", id).
			Updates(map[string]any{"title": title, "description": description, "ambiguity": ambiguity})
		var featureID int64
		if len(found) > 0 {
			featureID = found[0]
		}
		return recordKBChangeForResult(tx, res, "requirement", featureID, featureID, featureProjectID(tx, featureID))
	})
}

func (s *Store) DeleteRequirement(id int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		var found []int64
		if err := tx.Model(&model.Requirement{}).Where("id = ?", id).
			Pluck("feature_id", &found).Error; err != nil {
			return err
		}
		var featureID int64
		if len(found) > 0 {
			featureID = found[0]
		}
		if err := tx.Where("requirement_id = ?", id).Delete(&model.RequirementRepo{}).Error; err != nil {
			return err
		}
		if err := tx.Where("requirement_id = ?", id).Delete(&model.TestCase{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&model.Requirement{}, id)
		return recordKBChangeForResult(tx, res, "requirement", featureID, featureID, featureProjectID(tx, featureID))
	})
}

func (s *Store) ListRequirements(featureID int64) ([]model.Requirement, error) {
	out := []model.Requirement{}
	err := s.db.Table("app_flow_requirements AS r").
		Select(`r.*, (SELECT COUNT(*) FROM app_quality_test_cases c WHERE c.requirement_id = r.id) AS case_count`).
		Where("r.feature_id = ?", featureID).
		Order("r.id").Scan(&out).Error
	if err != nil {
		return nil, err
	}
	for i := range out {
		var repos []model.RequirementRepo
		if err := s.db.Table("app_flow_requirement_repos AS rr").
			Select("rr.*, rp.name AS repo_name").
			Joins("JOIN app_material_repos rp ON rp.id = rr.repo_id").
			Where("rr.requirement_id = ?", out[i].ID).Scan(&repos).Error; err == nil {
			out[i].Repos = repos
		}
	}
	return out, nil
}

// SetRequirementRepos persists the B2 confirmation. Spec §9.2: this write point of requirement_repos
// also merges additions into app_flow_feature_repos (PRD-level declarations); attachment removal/clearing never touches existing declarations.
func (s *Store) SetRequirementRepos(reqID int64, repos []model.RequirementRepo) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		removed := tx.Where("requirement_id = ?", reqID).Delete(&model.RequirementRepo{})
		if removed.Error != nil {
			return removed.Error
		}
		var req model.Requirement
		if err := tx.Select("feature_id").First(&req, reqID).Error; err != nil || req.FeatureID <= 0 {
			// An orphan write keeps the old behavior: no declarations, no change row.
			return nil
		}
		for _, r := range repos {
			r.RequirementID = reqID
			r.RepoName = ""
			if err := tx.Create(&r).Error; err != nil {
				return err
			}
		}
		ids := make([]int64, 0, len(repos))
		for _, r := range repos {
			ids = append(ids, r.RepoID)
		}
		if err := addFeatureRepos(tx, req.FeatureID, ids); err != nil {
			return err
		}
		if removed.RowsAffected == 0 && len(repos) == 0 {
			return nil
		}
		return recordKBChange(tx, "requirement", req.FeatureID, req.FeatureID, featureProjectID(tx, req.FeatureID))
	})
}

// FeatureRepoIDs aggregates the repos attached to all requirement items of a feature.
func (s *Store) FeatureRepoIDs(featureID int64) ([]int64, error) {
	var ids []int64
	err := s.db.Table("app_flow_requirement_repos").
		Distinct("repo_id").
		Where("requirement_id IN (?)",
			s.db.Table("app_flow_requirements").Select("id").Where("feature_id = ?", featureID)).
		Pluck("repo_id", &ids).Error
	return ids, err
}

// ---------- Exploration reports / spec / plan ----------

func (s *Store) SaveExplorationReport(featureID int64, content string) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`INSERT INTO app_flow_exploration_reports(feature_id, content, created_at) VALUES(?,?,?)`,
			featureID, content, Now())
		return recordKBChangeForResult(tx, res, "exploration", featureID, featureID, featureProjectID(tx, featureID))
	})
}

func (s *Store) LatestExplorationReport(featureID int64) (string, error) {
	var content string
	err := s.db.Table("app_flow_exploration_reports").
		Select("content").Where("feature_id = ?", featureID).
		Order("id DESC").Limit(1).Scan(&content).Error
	if err != nil {
		return "", err
	}
	if content == "" {
		return "", errors.New("no exploration report")
	}
	return content, nil
}

// SaveAcceptanceReport stores the B7 acceptance report.
func (s *Store) SaveAcceptanceReport(featureID int64, content string) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`INSERT INTO app_flow_acceptance_reports(feature_id, content, created_at) VALUES(?,?,?)`,
			featureID, content, Now())
		return recordKBChangeForResult(tx, res, "acceptance", featureID, featureID, featureProjectID(tx, featureID))
	})
}

// LatestAcceptanceReport returns a feature's latest acceptance-report content.
func (s *Store) LatestAcceptanceReport(featureID int64) (string, error) {
	var content string
	err := s.db.Table("app_flow_acceptance_reports").
		Select("content").Where("feature_id = ?", featureID).
		Order("id DESC").Limit(1).Scan(&content).Error
	if err != nil {
		return "", err
	}
	if content == "" {
		return "", errors.New("no acceptance report")
	}
	return content, nil
}

// SaveSpec stores a new spec version (material-linkage spec §9.4 a): writes the given system-requirement
// shard, version incrementing within the shard. systemRequirementID<=0 is rejected — specs hang on
// system-requirement shards only, there is no feature-level whole-document scope. Every save lands
// as a NEW reviewing version (2026-11-20 ruling: only humans finalize, via FinalizeSpec).
func (s *Store) SaveSpec(featureID, systemRequirementID int64, content string) (int, error) {
	if systemRequirementID <= 0 {
		return 0, fmt.Errorf("SaveSpec: systemRequirementID must be > 0 (specs hang on system-requirement shards)")
	}
	var version int
	err := s.inKBTx(func(tx *gorm.DB) error {
		var maxVer int
		tx.Raw(`SELECT COALESCE(MAX(version), 0) FROM app_flow_specs WHERE feature_id = ? AND system_requirement_id = ?`,
			featureID, systemRequirementID).Scan(&maxVer)
		version = maxVer + 1
		res := tx.Exec(`INSERT INTO app_flow_specs(feature_id, system_requirement_id, content, version, status, created_at) VALUES(?,?,?,?,'reviewing',?)`,
			featureID, systemRequirementID, content, version, Now())
		return recordKBChangeForResult(tx, res, "spec", featureID, featureID, featureProjectID(tx, featureID))
	})
	if err != nil {
		return 0, err
	}
	return version, nil
}

// FinalizeSpec flips the given shard's latest spec version to final (the human-only
// reviewing→final transition; called by the doc finalize endpoint and per shard at the B4 gate).
func (s *Store) FinalizeSpec(featureID, systemRequirementID int64) error {
	if systemRequirementID <= 0 {
		return fmt.Errorf("FinalizeSpec: systemRequirementID must be > 0")
	}
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE app_flow_specs SET status = 'final' WHERE feature_id = ? AND system_requirement_id = ?
		  AND version = (SELECT MAX(version) FROM app_flow_specs WHERE feature_id = ? AND system_requirement_id = ?)`,
			featureID, systemRequirementID, featureID, systemRequirementID)
		return recordKBChangeForResult(tx, res, "spec", featureID, featureID, featureProjectID(tx, featureID))
	})
}

// FinalizeAllSpecShards finalizes shard by shard (spec §9.4 b): flips the latest version of every
// system-requirement shard under the feature to final; called by the engine when the B4 gate passes.
func (s *Store) FinalizeAllSpecShards(featureID int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE app_flow_specs SET status = 'final' WHERE feature_id = ?
		  AND system_requirement_id IS NOT NULL
		  AND version = (SELECT MAX(s2.version) FROM app_flow_specs s2
		    WHERE s2.feature_id = app_flow_specs.feature_id
		      AND s2.system_requirement_id = app_flow_specs.system_requirement_id)`,
			featureID)
		return recordKBChangeForResult(tx, res, "spec", featureID, featureID, featureProjectID(tx, featureID))
	})
}

// LatestSpec returns the latest spec: systemRequirementID>0 takes that shard's latest version;
// 0 takes the latest row under the feature regardless of shard (aggregate views).
func (s *Store) LatestSpec(featureID, systemRequirementID int64) (content string, version int, status string, err error) {
	var row struct {
		Content string
		Version int
		Status  string
	}
	q := s.db.Table("app_flow_specs").Select("content, version, status").Where("feature_id = ?", featureID)
	if systemRequirementID > 0 {
		q = q.Where("system_requirement_id = ?", systemRequirementID)
	}
	err = q.Order("version DESC, id DESC").Limit(1).Scan(&row).Error
	if err != nil || row.Version == 0 {
		return "", 0, "", errors.New("no spec")
	}
	return row.Content, row.Version, row.Status, nil
}

// SavePlan stores a new plan version (spec §9.4 g): writes the given shard's plan, version
// incrementing within the shard. systemRequirementID<=0 is rejected — plans hang on shards only.
// Every save lands as a NEW reviewing version (2026-11-20 ruling: only humans finalize).
func (s *Store) SavePlan(featureID, systemRequirementID int64, content string) (int, error) {
	if systemRequirementID <= 0 {
		return 0, fmt.Errorf("SavePlan: systemRequirementID must be > 0 (plans hang on system-requirement shards)")
	}
	var maxVer int
	s.db.Table("app_flow_plans").Select("COALESCE(MAX(version), 0)").
		Where("feature_id = ? AND system_requirement_id = ?", featureID, systemRequirementID).Scan(&maxVer)
	if err := s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`INSERT INTO app_flow_plans(feature_id, system_requirement_id, content, version, status, created_at) VALUES(?,?,?,?,'reviewing',?)`,
			featureID, systemRequirementID, content, maxVer+1, Now())
		return recordKBChangeForResult(tx, res, "plan", featureID, featureID, featureProjectID(tx, featureID))
	}); err != nil {
		return 0, err
	}
	return maxVer + 1, nil
}

// FinalizePlan flips the given shard's latest plan version to final (the human-only
// reviewing→final transition; called by the doc finalize endpoint and at the B5 gate).
func (s *Store) FinalizePlan(featureID, systemRequirementID int64) error {
	if systemRequirementID <= 0 {
		return fmt.Errorf("FinalizePlan: systemRequirementID must be > 0")
	}
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE app_flow_plans SET status = 'final' WHERE feature_id = ? AND system_requirement_id = ?
		  AND version = (SELECT MAX(version) FROM app_flow_plans WHERE feature_id = ? AND system_requirement_id = ?)`,
			featureID, systemRequirementID, featureID, systemRequirementID)
		return recordKBChangeForResult(tx, res, "plan", featureID, featureID, featureProjectID(tx, featureID))
	})
}

// FinalizeAllPlanShards finalizes the latest plan version of every system-requirement shard
// under the feature; called by the engine when the B5 gate passes (mirrors FinalizeAllSpecShards).
func (s *Store) FinalizeAllPlanShards(featureID int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE app_flow_plans SET status = 'final' WHERE feature_id = ?
		  AND system_requirement_id IS NOT NULL
		  AND version = (SELECT MAX(s2.version) FROM app_flow_plans s2
		    WHERE s2.feature_id = app_flow_plans.feature_id
		      AND s2.system_requirement_id = app_flow_plans.system_requirement_id)`,
			featureID)
		return recordKBChangeForResult(tx, res, "plan", featureID, featureID, featureProjectID(tx, featureID))
	})
}

// LatestPlan returns the latest plan: systemRequirementID>0 takes that shard's latest version;
// 0 takes the latest row under the feature regardless of shard (aggregate views).
func (s *Store) LatestPlan(featureID, systemRequirementID int64) (string, error) {
	var content string
	q := s.db.Table("app_flow_plans").Select("content").Where("feature_id = ?", featureID)
	if systemRequirementID > 0 {
		q = q.Where("system_requirement_id = ?", systemRequirementID)
	}
	if err := q.Order("version DESC, id DESC").Limit(1).Scan(&content).Error; err != nil {
		return "", err
	}
	if content == "" {
		return "", errors.New("no plan")
	}
	return content, nil
}

// The ExplorationReport table is not modeled (raw SQL); create the table here since AutoMigrate cannot.
func (s *Store) ensureReportTable() error {
	return s.db.Exec(`CREATE TABLE IF NOT EXISTS app_flow_exploration_reports (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  content TEXT NOT NULL,
	  created_at TEXT NOT NULL)`).Error
}

// ---------- KB documents (perception-engine artifacts) ----------

func (s *Store) SaveKBDoc(repoID int64, kind, content string) error {
	var doc model.KBDoc
	err := s.db.Where("repo_id = ? AND kind = ?", repoID, kind).First(&doc).Error
	if err != nil {
		doc = model.KBDoc{RepoID: repoID, Kind: kind, Content: content, CreatedAt: Now()}
		return s.db.Create(&doc).Error
	}
	doc.Content = content
	doc.CreatedAt = Now()
	return s.db.Save(&doc).Error
}

// GetKBDoc returns one KB doc by (repo, kind) or a not-found error; the KB management endpoints
// (kb-management spec §6.2) use it for existence checks — DELETE maps the miss to KB_NOT_FOUND.
func (s *Store) GetKBDoc(repoID int64, kind string) (*model.KBDoc, error) {
	var doc model.KBDoc
	if err := s.db.Where("repo_id = ? AND kind = ?", repoID, kind).First(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

// DeleteKBDoc removes one KB doc by (repo, kind); callers decide existence first (KB_NOT_FOUND).
func (s *Store) DeleteKBDoc(repoID int64, kind string) error {
	return s.db.Where("repo_id = ? AND kind = ?", repoID, kind).Delete(&model.KBDoc{}).Error
}

func (s *Store) ListKBDocs(repoID int64) ([]model.KBDoc, error) {
	out := []model.KBDoc{}
	return out, s.db.Where("repo_id = ?", repoID).Order("kind").Find(&out).Error
}

// KBDocItem is the page projection of one document: the /knowledge-base page renders
// kind+content only; IDs/timestamps stay server-side (sidebar IA spec §5).
type KBDocItem struct {
	Kind    string `json:"kind"`
	Content string `json:"content"`
}

// KBRepoDocs is one repo's slice of the GET /kb aggregate (sidebar IA spec §5): the page
// gets the repo list with each repo's four-piece docs in a single round trip.
type KBRepoDocs struct {
	RepoID   int64       `json:"repo_id"`
	RepoName string      `json:"repo_name"`
	Docs     []KBDocItem `json:"docs"`
}

// ListKBAggregate joins repos×kb_docs for the /knowledge-base page: only repos having docs,
// each with its docs sorted by kind. Project scoping mirrors ListRepos/handleRepos semantics —
// all: optional projectID filter (0 = every repo, unlinked included); otherwise the member-project
// union (an empty ID set short-circuits to an empty list, not 403, to avoid project probing).
func (s *Store) ListKBAggregate(projectIDs []int64, all bool, projectID int64) ([]KBRepoDocs, error) {
	q := s.db.Table("app_material_repos AS r").
		Select("r.id AS repo_id, r.name AS repo_name, k.kind AS kind, k.content AS content").
		Joins("JOIN app_kb_docs k ON k.repo_id = r.id")
	if all {
		if projectID > 0 {
			q = q.Where("r.project_id = ?", projectID)
		}
	} else {
		if len(projectIDs) == 0 {
			return []KBRepoDocs{}, nil
		}
		q = q.Where("r.project_id IN ?", projectIDs)
	}
	// flattened scan target: one row per (repo, doc); the loop below regroups under the repo
	rows := []struct {
		RepoID   int64
		RepoName string
		Kind     string
		Content  string
	}{}
	if err := q.Order("r.name, k.kind").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := []KBRepoDocs{}
	idx := map[int64]int{}
	for _, r := range rows { // regroup flattened rows under their repo (ordered by r.name)
		i, ok := idx[r.RepoID]
		if !ok {
			out = append(out, KBRepoDocs{RepoID: r.RepoID, RepoName: r.RepoName, Docs: []KBDocItem{}})
			i = len(out) - 1
			idx[r.RepoID] = i
		}
		out[i].Docs = append(out[i].Docs, KBDocItem{Kind: r.Kind, Content: r.Content})
	}
	return out, nil
}

// UpdateRepoHead records the HEAD at index time (A2: incremental updates after HEAD changes).
// A scan-terminal is recency activity: updated_at is stamped explicitly (UTC Now(), the
// UpdateRepo/TransitionDefect precedent) — the single-column Update would let GORM's
// auto-touch append a LOCAL-offset time.Now(), and the paginated /repos list orders by
// updated_at as stored strings, so a mixed-offset row mis-sorts by the zone skew (C1).
func (s *Store) UpdateRepoHead(id int64, head string) error {
	return s.db.Model(&model.Repo{}).Where("id = ?", id).
		Updates(map[string]any{"last_head": head, "updated_at": Now()}).Error
}

// UpdateRepoLocalPath records the local clone directory at clone completion; same
// explicit UTC updated_at stamp as UpdateRepoHead (clone completion is recency
// activity too — the row surfaces at the top of the paginated /repos list).
func (s *Store) UpdateRepoLocalPath(id int64, localPath string) error {
	return s.db.Model(&model.Repo{}).Where("id = ?", id).
		Updates(map[string]any{"local_path": localPath, "updated_at": Now()}).Error
}

// ---------- Polish additions: spec versions / release editing / process metrics ----------

// SpecVersion is a spec version (post-rejection snapshot comparison). In the shard era (spec §9.4 a) each row
// carries shard-dimension fields: SystemRequirementID=0 marks the legacy feature-level full document.
type SpecVersion struct {
	Version             int       `json:"version"`
	Content             string    `json:"content"`
	Status              string    `json:"status"` // reviewing | final
	CreatedAt           time.Time `json:"created_at"`
	SystemRequirementID int64     `json:"system_requirement_id"`
	RepoID              int64     `json:"repo_id"`
	RepoName            string    `json:"repo_name"`
	Title               string    `json:"title"`
}

// ListSpecs lists a feature's spec versions (spec §9.4 b): systemRequirementID>0
// fetches only that shard; 0 fetches all shards (legacy features are all NULL rows, ordering as before).
// Rows carry the shard's repo / title projections so the frontend can group by system_requirement_id.
func (s *Store) ListSpecs(featureID, systemRequirementID int64) ([]SpecVersion, error) {
	out := []SpecVersion{}
	q := s.db.Table("app_flow_specs AS sp").
		Select(`sp.version, sp.content, sp.status, sp.created_at, sp.system_requirement_id,
		  sr.repo_id, sr.title, r.name AS repo_name`).
		Joins("LEFT JOIN app_flow_system_requirements sr ON sr.id = sp.system_requirement_id").
		Joins("LEFT JOIN app_material_repos r ON r.id = sr.repo_id").
		Where("sp.feature_id = ?", featureID)
	if systemRequirementID > 0 {
		q = q.Where("sp.system_requirement_id = ?", systemRequirementID)
	}
	err := q.Order("sp.system_requirement_id, sp.version DESC").Scan(&out).Error
	return out, err
}

// PlanVersion is one plan row with its shard's repo/title projections (mirrors SpecVersion).
type PlanVersion struct {
	Version             int64  `json:"version"`
	Content             string `json:"content"`
	Status              string `json:"status"` // reviewing | final
	CreatedAt           string `json:"created_at"`
	SystemRequirementID int64  `json:"system_requirement_id"`
	RepoID              int64  `json:"repo_id"`
	RepoName            string `json:"repo_name"`
	Title               string `json:"title"`
}

// ListPlans lists a feature's plan versions with shard projections, newest first per shard.
func (s *Store) ListPlans(featureID int64) ([]PlanVersion, error) {
	out := []PlanVersion{}
	err := s.db.Table("app_flow_plans AS p").
		Select(`p.version, p.content, p.status, p.created_at, p.system_requirement_id,
		  sr.repo_id, sr.title, r.name AS repo_name`).
		Joins("LEFT JOIN app_flow_system_requirements sr ON sr.id = p.system_requirement_id").
		Joins("LEFT JOIN app_material_repos r ON r.id = sr.repo_id").
		Where("p.feature_id = ?", featureID).
		Order("p.system_requirement_id, p.version DESC").Scan(&out).Error
	return out, err
}

// LatestShardDoc returns the newest spec/plan version of one shard (the revision editor, the
// agent-revise tools and the doc finalize endpoint read this; specs=true selects the specs
// table, false the plans table).
func (s *Store) LatestShardDoc(srID int64, specs bool) (content string, version int, err error) {
	table := "app_flow_plans"
	if specs {
		table = "app_flow_specs"
	}
	row := struct {
		Content string
		Version int
	}{}
	if err = s.db.Table(table).Select("content, version").Where("system_requirement_id = ?", srID).
		Order("id DESC").Limit(1).Scan(&row).Error; err != nil {
		return "", 0, err
	}
	return row.Content, row.Version, nil
}

// UpdateRelease allows editing a release record before confirmation (B8 acceptance).
func (s *Store) UpdateRelease(id int64, releaseNote, rollbackNote string, checklist model.ReleaseChecklist) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		changes := model.Release{ReleaseNote: releaseNote, RollbackNote: rollbackNote}
		fields := []string{"release_note", "rollback_note"}
		if checklist != nil {
			changes.Checklist = checklist
			changes.RollbackNote = checklist["rollback"].Text
			fields = append(fields, "checklist")
			if version := strings.TrimSpace(checklist["version"].Text); version != "" {
				changes.Version = version
				fields = append(fields, "version")
			}
		}
		res := tx.Model(&model.Release{}).Where("id = ? AND status = 'draft' AND production_status = ''", id).
			Select(fields).Updates(&changes)
		if err := requireReleaseChange(res); err != nil {
			return err
		}
		featureID := releaseFeatureID(tx, id)
		return recordKBChange(tx, "release", id, featureID, featureProjectID(tx, featureID))
	})
}

// ProcessStats: process metrics — gate first-pass rate / monthly completed workflows / chatbot weekly active users.
func (s *Store) ProcessStats() map[string]any {
	var approves, rejects int64
	s.db.Model(&model.AuditLog{}).Where("action = 'gate.approve'").Count(&approves)
	s.db.Model(&model.AuditLog{}).Where("action = 'gate.reject'").Count(&rejects)
	passRate := 0.0
	if approves+rejects > 0 {
		passRate = float64(approves) / float64(approves+rejects) * 100
	}
	type monthRow struct {
		Month string `json:"month"`
		Count int64  `json:"count"`
	}
	var months []monthRow
	s.db.Table("app_flow_runs").Select("substr(created_at, 1, 7) AS month, COUNT(*) AS count").
		Where("status = 'done'").Group("month").Order("month DESC").Limit(6).Scan(&months)
	var weeklyActive int64
	s.db.Table("app_chat_messages").Where("substr(created_at, 1, 10) >= date('now', '-7 days')").
		Distinct("session_id").Count(&weeklyActive)
	return map[string]any{
		"gate_pass_rate":        passRate,
		"gate_approves":         approves,
		"gate_rejects":          rejects,
		"workflows_done_months": months,
		"chatbot_weekly_active": weeklyActive,
	}
}

// ListAllRepoCalls returns all inter-service call relations (data source of the graph CALLS edges).
func (s *Store) ListAllRepoCalls() ([]model.RepoCall, error) {
	out := []model.RepoCall{}
	return out, s.db.Find(&out).Error
}

// ReplaceRepoCalls rebuilds one repo's outbound calls.
func (s *Store) ReplaceRepoCalls(fromRepoID int64, calls []model.RepoCall) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("from_repo_id = ?", fromRepoID).Delete(&model.RepoCall{}).Error; err != nil {
			return err
		}
		for _, c := range calls {
			c.FromRepoID = fromRepoID
			if err := tx.Create(&c).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------- Platform settings (web-configured, secrets encrypted at rest) ----------

// Setting is a platform configuration item. secret=true values are stored AES-GCM encrypted; the API never returns plaintext.
type Setting struct {
	Key       string    `json:"key" gorm:"primaryKey;size:128"`
	Value     string    `json:"-" gorm:"type:text"`
	Secret    bool      `json:"secret" gorm:"-"`
	IsSecret  int       `json:"-" gorm:"column:is_secret"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Setting) TableName() string { return model.TableSysCoreSettings }

// KnownSettings defines the legal settings: whether a secret + display name.
var KnownSettings = map[string]struct {
	Secret bool
	Name   string
}{
	// English names (i18n spec DR5: English baseline in the DB; frontend display goes through t('setting.'+key))
	// JWT signing key owned by internal/auth. Never writable through the
	// generic settings PUT: replacing it would invalidate every live token.
	"auth.jwt_secret": {true, "JWT Signing Key"},
	"llm.mask":        {false, "LLM Egress Mask (regex per line)"},
	"ci.webhook":      {true, "CI Webhook URL"},
	"probe.disabled":  {false, "Disabled Probes"},
	// Execution-layer settings keys (SPEC-AE T10): the constants live in internal/agent/claude.go
	// (agent.SettingAgentCLIPath etc.). The agent package imports this one; a reverse reference would create
	// an import cycle, so the same literals are repeated here — rename in both places together.
	"agent.executor":       {false, "Default Coding Executor"},
	"agent.auto_review":    {false, "Automatic Code Defect Review"},
	"agent.cli_path":       {false, "Claude CLI Path"},
	"agent.model":          {false, "Agent Model"},
	"agent.max_budget_usd": {false, "Budget per Run (USD)"},
	// Worktree retention (2026-11-22 governance): days a TERMINAL pipeline's worktree
	// stays on disk for inspection; 0 = keep forever.
	"agent.worktree_retention_days": {false, "Worktree Retention (Days)"},
	// Embedding settings keys (rembed spec §7, 2026-11-14): llm.embed_provider is
	// an enum {local, rembed} — the enum values live in internal/embed (ProviderLocal/
	// ProviderRembed) and PUT /settings validates them in server.handlePutSetting;
	// llm.embed_model is free text (a Hugging Face repo id, e.g. intfloat/multilingual-e5-small).
	"llm.embed_provider": {false, "Embedding Provider"},
	"llm.embed_model":    {false, "Embedding Model"},
	// kbcli v0.7.0 remote models (2026-12-08): one JSON view plus two encrypted
	// keys. The kb.* prefix already blocks the generic settings PUT, so these
	// can only be written through /api/kb/remote/models with cross-field
	// validation.
	"kb.remote.config":         {false, "KB Remote Model Config"},
	"kb.remote.embed.api_key":  {true, "KB Remote Embedding API Key"},
	"kb.remote.rerank.api_key": {true, "KB Remote Rerank API Key"},
	// Document parsing policy (2026-12-05): JSON blob owned by /api/parser-config;
	// direct PUT /settings writes are rejected there so validation is not bypassed.
	"parser.config": {false, "Document Parsing Config"},
	// Execution governance policy blob (2026-12-06): JSON owned by
	// /api/execgov/policies; direct PUT /settings writes are rejected so the
	// cross-field validation cannot be bypassed.
	"execgov.policies": {false, "Execution Governance Policies"},
	// Registration clone budget (design-auto-perception D6): seconds POST /repos
	// may spend cloning a remote repo before the registration fails with
	// REPO_CLONE_TIMEOUT; empty/invalid falls back to 300 (parsed server-side,
	// agent.max_budget_usd precedent).
	"repo.cloneTimeoutSeconds": {false, "Repo Clone Timeout (seconds)"},
	// Periodic sense interval (design-auto-perception D9): minutes between unattended
	// re-scans of every repo by the server-side sense loop; the stored value is minutes,
	// default "0" = disabled. Read hot (once per loop round, no restart needed); non-secret.
	"repo.senseIntervalMinutes": {false, "Repo Sense Interval (minutes)"},
	// Storage root override (design-auto-perception D7): when set to a non-empty
	// absolute path, the path-joining storage consumers (repos dir, scv home,
	// materials.vg) resolve under it instead of the startup data directory; empty
	// = follow the startup root. Read hot (per use); non-secret.
	"storage.dataDir": {false, "Storage Data Directory"},
	// Generation engines (template-mgmt spec 2026-11-20 §D4): spec/plan documents route
	// superpowers|template; reads whitelist invalid values back to the superpowers
	// default (Store.GenEngineSetting). Values are frozen per run at CreateRun.
	"gen.spec.engine": {false, "Spec Generation Engine"},
	"gen.plan.engine": {false, "Plan Generation Engine"},
	// Superpowers doc-generation timeout (seconds, default 300): the per-node
	// executor call budget before the node degrades to template rendering.
	"gen.spec.timeout": {false, "Spec Generation Timeout (seconds)"},
	"gen.plan.timeout": {false, "Plan Generation Timeout (seconds)"},
}

// SetSetting writes a setting; secret items are encrypted. Empty value = delete.
func (s *Store) SetSetting(key, value string) error {
	def, ok := KnownSettings[key]
	if !ok {
		return fmt.Errorf("unknown setting key: %s", key)
	}
	if value == "" {
		return s.db.Where("key = ?", key).Delete(&Setting{}).Error
	}
	stored := value
	if def.Secret && s.vault != nil {
		enc, err := s.vault.Encrypt(value)
		if err != nil {
			return err
		}
		stored = "enc:" + enc
	}
	entry := Setting{Key: key, Value: stored, IsSecret: bool2int(def.Secret), UpdatedAt: Now()}
	return s.db.Where("key = ?", key).
		Assign(map[string]any{"value": entry.Value, "is_secret": entry.IsSecret, "updated_at": entry.UpdatedAt}).
		FirstOrCreate(&entry).Error
}

// GetSetting reads a setting's plaintext (internal use).
func (s *Store) GetSetting(key string) string {
	var row Setting
	// Find instead of First: a setting may be unconfigured; Find returns no error on empty results and produces no record-not-found log
	if err := s.db.Select("value").Where("key = ?", key).Limit(1).Find(&row).Error; err != nil {
		return ""
	}
	if strings.HasPrefix(row.Value, "enc:") && s.vault != nil {
		if plain, err := s.vault.Decrypt(strings.TrimPrefix(row.Value, "enc:")); err == nil {
			return plain
		}
		return ""
	}
	return row.Value
}

// SettingView is the API return form: secret items only report whether they are configured.
type SettingView struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Secret  bool   `json:"secret"`
	Set     bool   `json:"set"`
	Value   string `json:"value,omitempty"`
	Updated string `json:"updated_at,omitempty"`
}

// ListSettings returns all known settings (secrets masked).
func (s *Store) ListSettings() []SettingView {
	out := []SettingView{}
	var rows []Setting
	_ = s.db.Find(&rows).Error
	byKey := map[string]Setting{}
	for _, r := range rows {
		byKey[r.Key] = r
	}
	for key, def := range KnownSettings {
		v := SettingView{Key: key, Name: def.Name, Secret: def.Secret}
		if row, ok := byKey[key]; ok {
			v.Set = row.Value != ""
			v.Updated = row.UpdatedAt.Format("2006-01-02 15:04")
			if !def.Secret {
				v.Value = s.GetSetting(key)
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func bool2int(b bool) int {
	if b {
		return 1
	}
	return 0
}
