// Package store: 物料实体 CRUD（A 层）、workflow 产物持久化（B 层）。GORM 实现。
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

// ---------- 项目（A1） ----------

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
	err := s.db.Table("projects AS p").
		Select(`p.*,
		  (SELECT COUNT(*) FROM features f WHERE f.project_id = p.id) AS feature_count,
		  (SELECT COUNT(*) FROM repos r WHERE r.project_id = p.id) AS repo_count`).
		Order("p.id DESC").Scan(&out).Error
	return out, err
}

// ---------- 代码库（A2） ----------

func (s *Store) CreateRepo(r *model.Repo, tokenEnc string) error {
	r.TokenEnc = tokenEnc
	r.CreatedAt = Now()
	return s.db.Create(r).Error
}

func (s *Store) UpdateRepo(r *model.Repo, tokenEnc string) error {
	updates := map[string]any{
		"project_id": r.ProjectID, "name": r.Name, "url": r.URL,
		"branch_strategy": r.BranchStrategy, "default_branch": r.DefaultBranch, "description": r.Description,
	}
	if tokenEnc != "" {
		updates["token_enc"] = tokenEnc
	}
	return s.db.Model(&model.Repo{}).Where("id = ?", r.ID).Updates(updates).Error
}

// DeleteRepo 删除 repo 并级联解除 repo_groups / feature_repos 关联与系统需求
// （ADR 0003：只删关联行，Knot 数据不动；规格 §9.2/§9.3：一跳关联随宿主清理）。
func (s *Store) DeleteRepo(id int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("repo_id = ?", id).Delete(&model.RepoGroup{}).Error; err != nil {
			return err
		}
		if err := tx.Where("repo_id = ?", id).Delete(&model.FeatureRepo{}).Error; err != nil {
			return err
		}
		if err := tx.Where("repo_id = ?", id).Delete(&model.SystemRequirement{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Repo{}, id).Error
	})
}

func (s *Store) GetRepo(id int64) (*model.Repo, error) {
	var r model.Repo
	if err := s.db.First(&r, id).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// ListRepos 取 repo 列表；projectID>0 时按项目过滤（project 切换器，规格 §4.1：
// 0/缺省 = 全部，选定具体项目时严格过滤）。LEFT JOIN projects：未关联项目
// （project_id=0）的 repo 在「全部」视图可见（ProjectName 为空，前端补挂 badge 用）。
func (s *Store) ListRepos(projectID int64) ([]model.Repo, error) {
	// api_count 经 repo_groups 关联表统计（ADR 0003，前缀 knot_ 见 internal/knotapi）。
	// knot 表尚未创建（首次启动 graph.New 早于引擎建表）时计 0，不阻断列表。
	apiCount := `(SELECT COUNT(*) FROM knot_apis ka JOIN repo_groups rg ON rg.group_id = ka.group_id WHERE rg.repo_id = r.id) AS api_count`
	if !s.db.Migrator().HasTable("knot_apis") || !s.db.Migrator().HasTable("repo_groups") {
		apiCount = `0 AS api_count`
	}
	// 计算列回填：Repo 的项目名/三个计数字段带 gorm:"-"，Scan 不映射（恒零的存量 bug），
	// 先扫进带列标签的行结构再回填，单条 SQL 不加往返。
	type repoRow struct {
		model.Repo
		ProjectName string `gorm:"column:project_name"`
		FileCount   int    `gorm:"column:file_count"`
		APICount    int    `gorm:"column:api_count"`
		DBCount     int    `gorm:"column:db_count"`
	}
	rows := []repoRow{}
	q := s.db.Table("repos AS r").
		Select(`r.*, p.name AS project_name,
		  (SELECT COUNT(*) FROM repo_files f WHERE f.repo_id = r.id) AS file_count,
		  ` + apiCount + `,
		  (SELECT COUNT(*) FROM databases_ d WHERE d.repo_id = r.id) AS db_count`).
		Joins("LEFT JOIN projects p ON p.id = r.project_id")
	if projectID > 0 {
		q = q.Where("r.project_id = ?", projectID)
	}
	err := q.Order("r.id DESC").Scan(&rows).Error
	out := make([]model.Repo, len(rows))
	for i := range rows {
		rows[i].Repo.ProjectName = rows[i].ProjectName
		rows[i].Repo.FileCount = rows[i].FileCount
		rows[i].Repo.APICount = rows[i].APICount
		rows[i].Repo.DBCount = rows[i].DBCount
		out[i] = rows[i].Repo
	}
	return out, err
}

func (s *Store) RepoTokenEnc(id int64) (string, error) {
	var r model.Repo
	if err := s.db.Select("token_enc").First(&r, id).Error; err != nil {
		return "", err
	}
	return r.TokenEnc, nil
}

// ReplaceRepoFiles 重建 repo 文件索引（A2：注册后产出文件索引，HEAD 变化增量更新）。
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

// ---------- 数据库 / 快照 / diff（A4） ----------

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
	err := s.db.Table("databases_ AS d").
		Select(`d.*, r.name AS repo_name`).
		Joins("JOIN repos r ON r.id = d.repo_id").
		Order("d.id DESC").Scan(&out).Error
	if err != nil {
		return out, err
	}
	// latest_snapshot 是计算列：LatestSnapshot 字段带 gorm:"-"，Scan 不映射，
	// 这里用分组 MAX(version) 统一回填，保证快照后列表即时更新。
	var vers []struct {
		DatabaseID int64 `gorm:"column:database_id"`
		V          int   `gorm:"column:v"`
	}
	if err := s.db.Table("schema_snapshots").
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

// SaveSnapshot 存快照并生成与上一版的 diff（版本化）。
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

// ---------- Redis key 设计（A4，手动录入） ----------

func (s *Store) CreateRedisKey(k *model.RedisKeyDesign) error {
	// 设计物料 v2（Task 5）：手动录入默认 confirmed/manual（与存量回填一致），
	// 避免 '' 状态行绕过草稿/确认语义。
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
	q := s.db.Table("redis_keys AS k").
		Select("k.*, r.name AS repo_name").
		Joins("JOIN repos r ON r.id = k.repo_id")
	if repoID > 0 {
		q = q.Where("k.repo_id = ?", repoID)
	}
	return out, q.Order("k.id DESC").Scan(&out).Error
}

// ListRedisKeysByFeature 取挂了某 feature 的 key（A4 验收）。
func (s *Store) ListRedisKeysByFeature(featureID int64) ([]model.RedisKeyDesign, error) {
	out := []model.RedisKeyDesign{}
	return out, s.db.Table("redis_keys AS k").
		Select("k.*, r.name AS repo_name").
		Joins("JOIN repos r ON r.id = k.repo_id").
		Where("k.feature_id = ?", featureID).
		Order("k.id DESC").Scan(&out).Error
}

// ListRedisKeysByRepos 取一组 repo 的 key（B3 探索按挂靠过滤的兜底）。
func (s *Store) ListRedisKeysByRepos(repoIDs []int64) ([]model.RedisKeyDesign, error) {
	out := []model.RedisKeyDesign{}
	if len(repoIDs) == 0 {
		return out, nil
	}
	return out, s.db.Table("redis_keys AS k").
		Select("k.*, r.name AS repo_name").
		Joins("JOIN repos r ON r.id = k.repo_id").
		Where("k.repo_id IN ?", repoIDs).
		Order("k.id DESC").Scan(&out).Error
}

// ---------- 测试用例（A5） ----------

func (s *Store) CreateTestCase(c *model.TestCase) error {
	c.CreatedAt = Now()
	return s.db.Create(c).Error
}

func (s *Store) UpdateTestCase(c *model.TestCase) error {
	return s.db.Model(c).Updates(map[string]any{
		"title": c.Title, "preconditions": c.Preconditions, "steps": c.Steps,
		"expected": c.Expected, "env_runtime": c.EnvRuntime, "result": c.Result,
		"requirement_id": c.RequirementID, "feature_id": c.FeatureID,
		"system_requirement_id": c.SystemRequirementID,
	}).Error
}

func (s *Store) DeleteTestCase(id int64) error {
	return s.db.Delete(&model.TestCase{}, id).Error
}

// ListTestCases 取用例列表；featureID>0 按 feature 过滤，projectID>0 经
// feature join 按项目过滤（规格 §4.1：0/缺省 = 全部）。带条目/系统需求分片
// 标题投影（规格 §9.4 e：分片用例可溯源展示）；投影字段带 gorm:"-"，Scan
// 不映射，经行结构回填（与 ListRepos 同法）。
func (s *Store) ListTestCases(featureID, projectID int64) ([]model.TestCase, error) {
	type caseRow struct {
		model.TestCase
		RequirementTitle       string `gorm:"column:requirement_title"`
		SystemRequirementTitle string `gorm:"column:system_requirement_title"`
	}
	rows := []caseRow{}
	q := s.db.Table("test_cases AS c").
		Select("c.*, r.title AS requirement_title, sr.title AS system_requirement_title").
		Joins("LEFT JOIN requirements r ON r.id = c.requirement_id").
		Joins("LEFT JOIN system_requirements sr ON sr.id = c.system_requirement_id")
	if featureID > 0 {
		q = q.Where("c.feature_id = ?", featureID)
	}
	if projectID > 0 {
		q = q.Joins("JOIN features f ON f.id = c.feature_id").Where("f.project_id = ?", projectID)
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

// ---------- 模板（A6） ----------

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

// DefaultTemplate 取某 kind 当前生效的默认模板；跳过灰度为 0（停用）的版本（A6）。
func (s *Store) DefaultTemplate(kind string) (name, content string, version int, err error) {
	var t model.Template
	err = s.db.Where("kind = ? AND rollout > 0", kind).Order("is_default DESC, version DESC").First(&t).Error
	return t.Name, t.Content, t.Version, err
}

// GetTemplate 按 id 取单个模板版本（版本查询端点）。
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

// TemplateByNameVersion 按 name+version 取模板（历史版本不可变，run pin 回放用）。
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

// UpdateTemplate 更新模板（A6-2，PUT 端点）：内容变更产生新版本（历史版本
// 不可变，同 name 取 max(version)+1）；内容不变仅原位更新元数据（name /
// is_default / rollout，nil 指针保持现值）。返回生效的模板行（可能是新版本）。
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
		// 内容变更 → 新版本：旧行原样保留（不可变），版本号沿用 name 维度递增。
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

// ---------- feature（A9）+ 状态机 ----------

func (s *Store) CreateFeature(f *model.Feature) error {
	f.State = "draft"
	f.CreatedAt = Now()
	f.UpdatedAt = Now()
	return s.db.Create(f).Error
}

func (s *Store) UpdateFeature(f *model.Feature) error {
	return s.db.Model(f).Updates(map[string]any{
		"project_id": f.ProjectID, "title": f.Title, "description": f.Description,
		"iteration_id": f.IterationID, "updated_at": Now(),
	}).Error
}

// DeleteFeature 删除 feature 并级联清理 PRD 级声明与系统需求（规格 §9.2/§9.3）。
func (s *Store) DeleteFeature(id int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("feature_id = ?", id).Delete(&model.FeatureRepo{}).Error; err != nil {
			return err
		}
		if err := tx.Where("feature_id = ?", id).Delete(&model.SystemRequirement{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Feature{}, id).Error
	})
}

func (s *Store) GetFeature(id int64) (*model.Feature, error) {
	var f model.Feature
	err := s.db.Table("features AS f").
		Select("f.*, p.name AS project_name, sp.name AS sprint_name").
		Joins("JOIN projects p ON p.id = f.project_id").
		Joins("LEFT JOIN sprints sp ON sp.id = f.iteration_id").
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

// ListFeaturesBySprint 取某迭代下的 feature（A8 验收：列表导出）。
func (s *Store) ListFeaturesBySprint(sprintID int64) ([]model.Feature, error) {
	return s.listFeatures(0, sprintID)
}

func (s *Store) listFeatures(projectID, sprintID int64) ([]model.Feature, error) {
	out := []model.Feature{}
	q := s.db.Table("features AS f").
		Select("f.*, p.name AS project_name, sp.name AS sprint_name").
		Joins("JOIN projects p ON p.id = f.project_id").
		Joins("LEFT JOIN sprints sp ON sp.id = f.iteration_id")
	if projectID > 0 {
		q = q.Where("f.project_id = ?", projectID)
	}
	if sprintID > 0 {
		q = q.Where("f.iteration_id = ?", sprintID)
	}
	return out, q.Order("f.id DESC").Scan(&out).Error
}

// AdvanceFeature 推进状态机；非法跳转返回错误并记审计。
// 幂等：当前状态==目标状态时直接返回（不写审计）。
func (s *Store) AdvanceFeature(id int64, to, byUser string, userID int64) error {
	f, err := s.GetFeature(id)
	if err != nil {
		return err
	}
	if f.State == to {
		return nil
	}
	if !model.CanTransition(f.State, to) {
		s.Audit(userID, byUser, "feature.state.rejected", "feature", id,
			fmt.Sprintf("非法跳转 %s → %s", f.State, to))
		return fmt.Errorf("feature state %s does not allow %s: %w", f.State, to, ErrFeatureStateInvalid)
	}
	from := f.State
	if err := s.db.Model(&model.Feature{}).Where("id = ?", id).
		Update("state", to).Error; err != nil {
		return err
	}
	s.Audit(userID, byUser, "feature.state", "feature", id, fmt.Sprintf("%s → %s", from, to))
	return nil
}

// FeatureCycleStats 北极星指标基线：每个 feature 从 draft 到 released 的耗时。
func (s *Store) FeatureCycleStats() (map[string]any, error) {
	var row struct {
		Total       int64    `json:"total"`
		Released    int64    `json:"released"`
		AvgCycleDay float64  `json:"avg_cycle_days"`
	}
	err := s.db.Table("features").Select(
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

// ---------- 周期（A8） ----------

func (s *Store) CreateSprint(sp *model.Sprint) error {
	return s.db.Create(sp).Error
}

func (s *Store) DeleteSprint(id int64) error {
	return s.db.Delete(&model.Sprint{}, id).Error
}

func (s *Store) ListSprints(projectID int64) ([]model.Sprint, error) {
	out := []model.Sprint{}
	q := s.db.Table("sprints AS s").
		Select("s.*, (SELECT COUNT(*) FROM features f WHERE f.iteration_id = s.id) AS feature_count")
	if projectID > 0 {
		q = q.Where("s.project_id = ?", projectID)
	}
	return out, q.Order("s.id DESC").Scan(&out).Error
}

// ---------- 发布记录（A10） ----------

func (s *Store) CreateRelease(r *model.Release) error {
	r.CreatedAt = Now()
	return s.db.Create(r).Error
}

func (s *Store) ArchiveRelease(id int64) error {
	return s.db.Model(&model.Release{}).Where("id = ?", id).Update("status", "archived").Error
}

// LatestRelease 取 feature 最新发布单。
func (s *Store) LatestRelease(featureID int64) (*model.Release, error) {
	var r model.Release
	if err := s.db.Where("feature_id = ?", featureID).Order("id DESC").First(&r).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// SetReleaseWebhookStatus 记录 CI webhook 投递状态。
func (s *Store) SetReleaseWebhookStatus(id int64, status string) error {
	return s.db.Model(&model.Release{}).Where("id = ?", id).Update("webhook_status", status).Error
}

// UpdateReleasePayload 更新发布单 payload（补充代码 diff 等）。
func (s *Store) UpdateReleasePayload(id int64, payload string) error {
	return s.db.Model(&model.Release{}).Where("id = ?", id).Update("payload_json", payload).Error
}

// ListReleases 取发布单列表；featureID>0 按 feature 过滤，projectID>0 经
// feature join 按项目过滤（规格 §4.1：0/缺省 = 全部）。
func (s *Store) ListReleases(featureID, projectID int64) ([]model.Release, error) {
	out := []model.Release{}
	q := s.db.Table("releases AS r").
		Select("r.*, f.title AS feature_title").
		Joins("JOIN features f ON f.id = r.feature_id")
	if featureID > 0 {
		q = q.Where("r.feature_id = ?", featureID)
	}
	if projectID > 0 {
		q = q.Where("f.project_id = ?", projectID)
	}
	return out, q.Order("r.id DESC").Scan(&out).Error
}

// ---------- 环境探测（A11） ----------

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

// ---------- 需求条目与关联（B1/B2 产物） ----------

func (s *Store) ReplaceRequirements(featureID int64, items []model.Requirement) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var ids []int64
		tx.Model(&model.Requirement{}).Where("feature_id = ?", featureID).Pluck("id", &ids)
		if len(ids) > 0 {
			if err := tx.Where("requirement_id IN ?", ids).Delete(&model.RequirementRepo{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("feature_id = ?", featureID).Delete(&model.Requirement{}).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].ID = 0
			items[i].FeatureID = featureID
			items[i].CreatedAt = Now()
			if err := tx.Create(&items[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) UpdateRequirement(id int64, title, description, ambiguity string) error {
	return s.db.Model(&model.Requirement{}).Where("id = ?", id).
		Updates(map[string]any{"title": title, "description": description, "ambiguity": ambiguity}).Error
}

func (s *Store) DeleteRequirement(id int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("requirement_id = ?", id).Delete(&model.RequirementRepo{}).Error; err != nil {
			return err
		}
		if err := tx.Where("requirement_id = ?", id).Delete(&model.TestCase{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Requirement{}, id).Error
	})
}

func (s *Store) ListRequirements(featureID int64) ([]model.Requirement, error) {
	out := []model.Requirement{}
	err := s.db.Table("requirements AS r").
		Select(`r.*, (SELECT COUNT(*) FROM test_cases c WHERE c.requirement_id = r.id) AS case_count`).
		Where("r.feature_id = ?", featureID).
		Order("r.id").Scan(&out).Error
	if err != nil {
		return nil, err
	}
	for i := range out {
		var repos []model.RequirementRepo
		if err := s.db.Table("requirement_repos AS rr").
			Select("rr.*, rp.name AS repo_name").
			Joins("JOIN repos rp ON rp.id = rr.repo_id").
			Where("rr.requirement_id = ?", out[i].ID).Scan(&repos).Error; err == nil {
			out[i].Repos = repos
		}
	}
	return out, nil
}

// SetRequirementRepos 保存 B2 确认结果。规格 §9.2：requirement_repos 的写入点
// 同步只增并入 feature_repos（PRD 级声明），挂靠减少/清空不影响已有声明。
func (s *Store) SetRequirementRepos(reqID int64, repos []model.RequirementRepo) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("requirement_id = ?", reqID).Delete(&model.RequirementRepo{}).Error; err != nil {
			return err
		}
		for _, r := range repos {
			r.RequirementID = reqID
			r.RepoName = ""
			if err := tx.Create(&r).Error; err != nil {
				return err
			}
		}
		// 条目存在才并入声明；查不到（孤儿写入）保持旧行为，不阻断
		var req model.Requirement
		if err := tx.Select("feature_id").First(&req, reqID).Error; err == nil && req.FeatureID > 0 {
			ids := make([]int64, 0, len(repos))
			for _, r := range repos {
				ids = append(ids, r.RepoID)
			}
			return addFeatureRepos(tx, req.FeatureID, ids)
		}
		return nil
	})
}

// FeatureRepoIDs 汇总某 feature 下所有需求条目挂靠的 repo。
func (s *Store) FeatureRepoIDs(featureID int64) ([]int64, error) {
	var ids []int64
	err := s.db.Table("requirement_repos").
		Distinct("repo_id").
		Where("requirement_id IN (?)",
			s.db.Table("requirements").Select("id").Where("feature_id = ?", featureID)).
		Pluck("repo_id", &ids).Error
	return ids, err
}

// ---------- 探索报告 / spec / plan ----------

func (s *Store) SaveExplorationReport(featureID int64, content string) error {
	return s.db.Exec(`INSERT INTO exploration_reports(feature_id, content, created_at) VALUES(?,?,?)`,
		featureID, content, Now()).Error
}

func (s *Store) LatestExplorationReport(featureID int64) (string, error) {
	var content string
	err := s.db.Table("exploration_reports").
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

// SaveAcceptanceReport 保存 B7 验收报告。
func (s *Store) SaveAcceptanceReport(featureID int64, content string) error {
	return s.db.Exec(`INSERT INTO acceptance_reports(feature_id, content, created_at) VALUES(?,?,?)`,
		featureID, content, Now()).Error
}

// LatestAcceptanceReport 取 feature 最新验收报告内容。
func (s *Store) LatestAcceptanceReport(featureID int64) (string, error) {
	var content string
	err := s.db.Table("acceptance_reports").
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

// SaveSpec 保存 spec 新版本（物料关联规格 §9.4 a）：systemRequirementID>0 时
// 写入该系统需求分片，version 在分片内递增；0 写 legacy feature 级全量文档
//（system_requirement_id=NULL，version 在 NULL 组内递增——存量库全为 NULL 行，
// 行为与旧的 feature 内递增一致）。freeze=true 时先冻结该范围内的未冻结版本。
func (s *Store) SaveSpec(featureID, systemRequirementID int64, content string, freeze bool) (int, error) {
	var version int
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if freeze {
			var err error
			if systemRequirementID > 0 {
				err = tx.Exec(`UPDATE specs SET frozen = 1 WHERE feature_id = ? AND system_requirement_id = ? AND frozen = 0`,
					featureID, systemRequirementID).Error
			} else {
				err = tx.Exec(`UPDATE specs SET frozen = 1 WHERE feature_id = ? AND system_requirement_id IS NULL AND frozen = 0`,
					featureID).Error
			}
			if err != nil {
				return err
			}
		}
		var maxVer int
		if systemRequirementID > 0 {
			tx.Raw(`SELECT COALESCE(MAX(version), 0) FROM specs WHERE feature_id = ? AND system_requirement_id = ?`,
				featureID, systemRequirementID).Scan(&maxVer)
		} else {
			tx.Raw(`SELECT COALESCE(MAX(version), 0) FROM specs WHERE feature_id = ? AND system_requirement_id IS NULL`,
				featureID).Scan(&maxVer)
		}
		version = maxVer + 1
		var srID any
		if systemRequirementID > 0 {
			srID = systemRequirementID
		}
		return tx.Exec(`INSERT INTO specs(feature_id, system_requirement_id, content, version, frozen, created_at) VALUES(?,?,?,?,0,?)`,
			featureID, srID, content, version, Now()).Error
	})
	if err != nil {
		return 0, err
	}
	return version, nil
}

// FreezeSpec 冻结指定范围的当前最新 spec 版本（B4 gate 通过时逐分片调用）。
// systemRequirementID>0 冻结该分片最新版；0 冻结 legacy NULL 组最新版（存量库
// 无分片行，行为与旧的 feature 级冻结一致）。
func (s *Store) FreezeSpec(featureID, systemRequirementID int64) error {
	if systemRequirementID > 0 {
		return s.db.Exec(`UPDATE specs SET frozen = 1 WHERE feature_id = ? AND system_requirement_id = ?
		  AND version = (SELECT MAX(version) FROM specs WHERE feature_id = ? AND system_requirement_id = ?)`,
			featureID, systemRequirementID, featureID, systemRequirementID).Error
	}
	return s.db.Exec(`UPDATE specs SET frozen = 1 WHERE feature_id = ? AND system_requirement_id IS NULL
	  AND version = (SELECT MAX(version) FROM specs WHERE feature_id = ? AND system_requirement_id IS NULL)`,
		featureID, featureID).Error
}

// FreezeAllSpecShards 逐分片冻结（规格 §9.4 b）：冻结 feature 下每个分片
//（含 legacy NULL 组）各自的最新版本；B4 gate 通过时由 engine 调用，
// 取代旧的 feature 级单次冻结。存量库只有 NULL 组 → 行为不变。
func (s *Store) FreezeAllSpecShards(featureID int64) error {
	return s.db.Exec(`UPDATE specs SET frozen = 1 WHERE feature_id = ?
	  AND version = (SELECT MAX(s2.version) FROM specs s2
	    WHERE s2.feature_id = specs.feature_id
	      AND s2.system_requirement_id IS specs.system_requirement_id)`,
		featureID).Error
}

// LatestSpec 取最新 spec：systemRequirementID>0 取该分片最新版；0 取 feature
// 下最新一行（不分分片——legacy feature 全为 NULL 行，行为与旧版一致）。
func (s *Store) LatestSpec(featureID, systemRequirementID int64) (content string, version int, frozen bool, err error) {
	var row struct {
		Content string
		Version int
		Frozen  int
	}
	q := s.db.Table("specs").Select("content, version, frozen").Where("feature_id = ?", featureID)
	if systemRequirementID > 0 {
		q = q.Where("system_requirement_id = ?", systemRequirementID)
	}
	err = q.Order("version DESC, id DESC").Limit(1).Scan(&row).Error
	if err != nil || row.Version == 0 {
		return "", 0, false, errors.New("no spec")
	}
	return row.Content, row.Version, row.Frozen == 1, nil
}

// SavePlan 保存 plan 新版本（规格 §9.4 g）：systemRequirementID>0 写分片 plan
//（version 分片内递增）；0 写 legacy feature 级 plan（NULL 组内递增）。
func (s *Store) SavePlan(featureID, systemRequirementID int64, content string) (int, error) {
	var maxVer int
	q := s.db.Table("plans").Select("COALESCE(MAX(version), 0)").Where("feature_id = ?", featureID)
	if systemRequirementID > 0 {
		q = q.Where("system_requirement_id = ?", systemRequirementID)
	} else {
		q = q.Where("system_requirement_id IS NULL")
	}
	q.Scan(&maxVer)
	var srID any
	if systemRequirementID > 0 {
		srID = systemRequirementID
	}
	if err := s.db.Exec(`INSERT INTO plans(feature_id, system_requirement_id, content, version, created_at) VALUES(?,?,?,?,?)`,
		featureID, srID, content, maxVer+1, Now()).Error; err != nil {
		return 0, err
	}
	return maxVer + 1, nil
}

// LatestPlan 取最新 plan：systemRequirementID>0 取该分片最新版，无分片 plan 时
// 回退 legacy NULL 组（迁移窗口内 B5 可能只产出过 feature 级 plan）；0 取
// feature 下最新一行（legacy feature 行为不变）。
func (s *Store) LatestPlan(featureID, systemRequirementID int64) (string, error) {
	fetch := func(where string, args ...any) (string, error) {
		var content string
		err := s.db.Table("plans").Select("content").
			Where("feature_id = ?", featureID).
			Where(where, args...).
			Order("version DESC, id DESC").Limit(1).Scan(&content).Error
		return content, err
	}
	if systemRequirementID > 0 {
		if content, err := fetch("system_requirement_id = ?", systemRequirementID); err == nil && content != "" {
			return content, nil
		}
		content, err := fetch("system_requirement_id IS NULL")
		if err != nil {
			return "", err
		}
		if content == "" {
			return "", errors.New("no plan")
		}
		return content, nil
	}
	content, err := fetch("1 = 1")
	if err != nil {
		return "", err
	}
	if content == "" {
		return "", errors.New("no plan")
	}
	return content, nil
}

// ExplorationReport 表未建模（直接 SQL），这里补 AutoMigrate 用不到的建表。
func (s *Store) ensureReportTable() error {
	return s.db.Exec(`CREATE TABLE IF NOT EXISTS exploration_reports (
	  id INTEGER PRIMARY KEY AUTOINCREMENT,
	  feature_id INTEGER NOT NULL,
	  content TEXT NOT NULL,
	  created_at TEXT NOT NULL)`).Error
}

// ---------- KB 文档（感知引擎产物） ----------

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

func (s *Store) ListKBDocs(repoID int64) ([]model.KBDoc, error) {
	out := []model.KBDoc{}
	return out, s.db.Where("repo_id = ?", repoID).Order("kind").Find(&out).Error
}

// UpdateRepoHead 记录索引时的 HEAD（A2：HEAD 变化后增量更新）。
func (s *Store) UpdateRepoHead(id int64, head string) error {
	return s.db.Model(&model.Repo{}).Where("id = ?", id).Update("last_head", head).Error
}

func (s *Store) UpdateRepoLocalPath(id int64, localPath string) error {
	return s.db.Model(&model.Repo{}).Where("id = ?", id).Update("local_path", localPath).Error
}

// ---------- 打磨增补：spec 版本 / 发布单编辑 / 过程指标 ----------

// SpecVersion 是 spec 版本（驳回后快照对比）。分片时代（规格 §9.4 a）每行
// 带分片维度字段：SystemRequirementID=0 为 legacy feature 级全量文档。
type SpecVersion struct {
	Version              int       `json:"version"`
	Content              string    `json:"content"`
	Frozen               bool      `json:"frozen"`
	CreatedAt            time.Time `json:"created_at"`
	SystemRequirementID  int64     `json:"system_requirement_id"`
	RepoID               int64     `json:"repo_id"`
	RepoName             string    `json:"repo_name"`
	Title                string    `json:"title"`
}

// ListSpecs 取 feature 的 spec 版本列表（规格 §9.4 b）：systemRequirementID>0
// 只取该分片；0 取全部分片（legacy feature 全为 NULL 行，顺序与旧版一致）。
// 行内带分片的 repo / 标题投影，前端按 system_requirement_id 分组展示。
func (s *Store) ListSpecs(featureID, systemRequirementID int64) ([]SpecVersion, error) {
	out := []SpecVersion{}
	q := s.db.Table("specs AS sp").
		Select(`sp.version, sp.content, sp.frozen, sp.created_at, sp.system_requirement_id,
		  sr.repo_id, sr.title, r.name AS repo_name`).
		Joins("LEFT JOIN system_requirements sr ON sr.id = sp.system_requirement_id").
		Joins("LEFT JOIN repos r ON r.id = sr.repo_id").
		Where("sp.feature_id = ?", featureID)
	if systemRequirementID > 0 {
		q = q.Where("sp.system_requirement_id = ?", systemRequirementID)
	}
	err := q.Order("sp.system_requirement_id, sp.version DESC").Scan(&out).Error
	return out, err
}

// UpdateRelease 发布单确认前可编辑（B8 验收）。
func (s *Store) UpdateRelease(id int64, releaseNote, rollbackNote string) error {
	return s.db.Model(&model.Release{}).Where("id = ?", id).
		Updates(map[string]any{"release_note": releaseNote, "rollback_note": rollbackNote}).Error
}

// ProcessStats 过程指标：gate 一次通过率 / 月均完成 workflow / chatbot 周活。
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
	s.db.Table("workflow_runs").Select("substr(created_at, 1, 7) AS month, COUNT(*) AS count").
		Where("status = 'done'").Group("month").Order("month DESC").Limit(6).Scan(&months)
	var weeklyActive int64
	s.db.Table("chat_messages").Where("substr(created_at, 1, 10) >= date('now', '-7 days')").
		Distinct("session_id").Count(&weeklyActive)
	return map[string]any{
		"gate_pass_rate":        passRate,
		"gate_approves":         approves,
		"gate_rejects":          rejects,
		"workflows_done_months": months,
		"chatbot_weekly_active": weeklyActive,
	}
}

// ListAllRepoCalls 返回全部服务间调用关系（图谱 CALLS 边数据源）。
func (s *Store) ListAllRepoCalls() ([]model.RepoCall, error) {
	out := []model.RepoCall{}
	return out, s.db.Find(&out).Error
}

// ReplaceRepoCalls 重建某 repo 的出向调用。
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

// ---------- 平台设置（网页配置，密钥加密落库） ----------

// Setting 是平台配置项。secret=true 的值 AES-GCM 加密存储，接口永不回传明文。
type Setting struct {
	Key       string    `json:"key" gorm:"primaryKey;size:128"`
	Value     string    `json:"-" gorm:"type:text"`
	Secret    bool      `json:"secret" gorm:"-"`
	IsSecret  int       `json:"-" gorm:"column:is_secret"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Setting) TableName() string { return "settings" }

// KnownSettings 定义合法设置项：是否密钥 + 展示名。
var KnownSettings = map[string]struct {
	Secret bool
	Name   string
}{
	// Name 英文（i18n 规格 DR5：DB 英文基准，前端展示走 t('setting.'+key)）
	"llm.base":       {false, "LLM Base URL"},
	"llm.key":        {true, "LLM API Key"},
	"llm.model":      {false, "LLM Model"},
	"llm.mask":       {false, "LLM Egress Mask (regex per line)"},
	"ci.webhook":     {true, "CI Webhook URL"},
	"probe.disabled": {false, "Disabled Probes"},
	// 执行层设置键（SPEC-AE T10）：常量定义在 internal/agent/claude.go
	// （agent.SettingAgentCLIPath 等）。agent 包导入本包，反向引用会造成
	// 导入环，故此处写同值字面量，改键名时两处同步。
	"agent.cli_path":       {false, "Claude CLI Path"},
	"agent.model":          {false, "Agent Model"},
	"agent.max_budget_usd": {false, "Budget per Run (USD)"},
}

// SetSetting 写入设置；密钥项加密。value 为空 = 删除。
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

// GetSetting 读设置明文（内部使用）。
func (s *Store) GetSetting(key string) string {
	var row Setting
	// 用 Find 而非 First：设置项可能未配置，Find 对空结果不报错、不产生 record not found 日志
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

// SettingView 是接口返回形式：密钥项只回传是否已配置。
type SettingView struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Secret   bool   `json:"secret"`
	Set      bool   `json:"set"`
	Value    string `json:"value,omitempty"`
	Updated  string `json:"updated_at,omitempty"`
}

// ListSettings 返回全部已知设置项（密钥脱敏）。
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
