// Package store 负责 SQLite 存储（GORM + sqlite-vec 向量索引）、迁移与审计。
// 零 CGO：底层驱动为 ncruces/go-sqlite3（WASM），vec0 模块由 sqlite-vec 绑定注入。
package store

import (
	"fmt"
	"log"
	"time"

	sentiavc "github.com/asg017/sqlite-vec-go-bindings/ncruces"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	_ "github.com/ncruces/go-sqlite3/driver"

	"sentia/internal/model"
	"sentia/internal/secrets"
)

const EmbedDim = 384

// gormLogger 语义同 logger.Default（Warn 级 + 200ms 慢查询 + 着色），但屏蔽
// record not found——SaveKBDoc/GetPipeline 等用 First() 探测「不存在走创建/404」
// 是正常分支，默认配置会把它当 error 打满日志。
var gormLogger = gormlogger.New(
	log.Default(),
	gormlogger.Config{SlowThreshold: 200 * time.Millisecond, LogLevel: gormlogger.Warn, Colorful: true, IgnoreRecordNotFoundError: true},
)

// Store 是 Sentia 的持久层。物料图谱与 RAG 索引共用同一 SQLite 库（PRD D1）。
type Store struct {
	db    *gorm.DB
	Emb   Embedder
	vault *secrets.Vault
}

// SetVault 注入凭证加密器（设置项的密钥存储用）。
func (s *Store) SetVault(v *secrets.Vault) { s.vault = v }

// Embedder 把文本编码为定长向量（可插拔：本地哈希或远端模型）。
type Embedder interface {
	Dim() int
	Embed(text string) ([]float32, error)
}

// Open 打开（必要时创建）SQLite 数据库并完成迁移。
func Open(path string, emb Embedder) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", path)
	db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{
		Logger: gormLogger,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(4) // SQLite 单写者，避免 WAL 竞争
	s := &Store{db: db, Emb: emb}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	sqlDB, _ := s.db.DB()
	if sqlDB == nil {
		return nil
	}
	return sqlDB.Close()
}

// OpenPlain 打开数据库并完成除 vec0 虚表外的全部迁移（不含向量索引层）。
// 测试二进制里 vec0 模块不可用（sqlite-vec 绑定随正式装配注册），workflow/
// server 等跨包测试用它构造 Store：IndexEntity/Search 在此库上会因缺虚表而
// 失败，调用方（engine 等）本就忽略索引错误，不影响 B 链逻辑测试。
// 生产路径仍走 Open（vec0 缺失即启动失败，不静默降级）。
func OpenPlain(path string, emb Embedder) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", path)
	db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{
		Logger: gormLogger,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(4)
	s := &Store{db: db, Emb: emb}
	if err := s.migrateBase(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) DB() *gorm.DB { return s.db }

// Now 统一时间。
func Now() time.Time { return time.Now().UTC() }

// vecSerialize 复用绑定包的 float32 序列化。
func vecSerialize(v []float32) ([]byte, error) { return sentiavc.SerializeFloat32(v) }

func (s *Store) migrate() error {
	if err := s.migrateBase(); err != nil {
		return err
	}
	// vec0 虚表（sqlite-vec）：GORM 不管虚表，手动建。
	if err := s.db.Exec(fmt.Sprintf(
		`CREATE VIRTUAL TABLE IF NOT EXISTS vec_chunks_vec USING vec0(embedding float[%d])`, EmbedDim)).Error; err != nil {
		return fmt.Errorf("vec0 虚表: %w", err)
	}
	return nil
}

// migrateBase 是除 vec0 虚表外的全部迁移（OpenPlain 与 migrate 共用）。
func (s *Store) migrateBase() error {
	err := s.db.AutoMigrate(
		&model.User{}, &model.Group{}, &model.UserGroup{}, &model.Session{},
		&model.Project{}, &model.ProjectMember{}, &model.RoleMatrixEntry{},
		&model.ProjectRoleMatrix{}, &model.MenuRegistry{},
		&model.Repo{}, &model.RepoFile{}, &model.RepoGroup{}, &model.Database{},
		&model.KBDoc{}, &model.RepoCall{}, &Setting{},
		&model.SchemaSnapshot{}, &model.SchemaDiff{}, &model.RedisKeyDesign{},
		&model.TestCase{}, &model.Template{}, &model.Feature{}, &model.Sprint{},
		&model.Release{}, &model.ProbeResult{}, &model.Requirement{},
		&model.RequirementRepo{}, &model.FeatureRepo{}, &model.SystemRequirement{}, // 物料关联 v2（规格 §9.2/§9.3）
		&model.WorkflowRun{}, &model.WorkflowNode{},
		&model.ChatSession{}, &model.ChatMessage{}, &model.VecChunk{}, &model.AuditLog{},
		&model.AgentPipeline{}, &model.AgentPipelineTask{}, &model.AgentPipelineEvent{},
		&model.PluginRegistry{}, &model.PluginItem{},
	)
	if err != nil {
		return fmt.Errorf("AutoMigrate: %w", err)
	}
	// specs / plans / exploration_reports 直接走 SQL，手动建表。
	rawTables := []string{
		`CREATE TABLE IF NOT EXISTS specs (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  frozen INTEGER NOT NULL DEFAULT 0,
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS plans (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS exploration_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS acceptance_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS artifacts (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  key TEXT NOT NULL,
		  content TEXT NOT NULL,
		  updated_at TEXT NOT NULL,
		  UNIQUE(feature_id, key))`,
	}
	for _, stmt := range rawTables {
		if err := s.db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("建表失败: %w", err)
		}
	}
	// 物料关联 P1（规格 §9.4 a/g）：存量库补 specs/plans 的分片列（NULL =
	// legacy feature 级全量文档，只读保留）。
	for _, tbl := range []string{"specs", "plans"} {
		if !s.db.Migrator().HasColumn(tbl, "system_requirement_id") {
			if err := s.db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN system_requirement_id INTEGER`, tbl)).Error; err != nil {
				return fmt.Errorf("%s 加分片列: %w", tbl, err)
			}
		}
	}
	// A6 灰度列一次性回填：升级前已有模板 rollout 为 0，视为全量 100。
	if s.GetSetting("tpl.rollout.backfill") == "" {
		if err := s.db.Exec(`UPDATE templates SET rollout = 100 WHERE rollout = 0`).Error; err != nil {
			return fmt.Errorf("模板灰度回填: %w", err)
		}
		_ = s.db.Exec(`INSERT INTO settings(key, value, is_secret, updated_at) VALUES('tpl.rollout.backfill','1',0,?)`, Now())
	}
	return nil
}

// ---------- 审计（append-only） ----------

// Audit 写一条审计日志。
func (s *Store) Audit(userID int64, userName, action, entityType string, entityID int64, detail string) {
	_ = s.db.Create(&model.AuditLog{
		Ts: Now(), UserID: userID, UserName: userName,
		Action: action, EntityType: entityType, EntityID: entityID, Detail: detail,
	}).Error
}

type AuditFilter struct {
	EntityType string
	EntityID   int64
	Limit      int
	// BeforeID keyset 分页（渐进增强）：>0 时只取 id 更早的批次；
	// 0 = 不限制（无参调用行为不变）。
	BeforeID int64
}

func (s *Store) ListAudit(f AuditFilter) ([]model.AuditLog, error) {
	q := s.db.Order("id DESC").Limit(200)
	if f.Limit > 0 && f.Limit <= 500 {
		q = q.Order("id DESC").Limit(f.Limit)
	}
	if f.EntityType != "" {
		q = q.Where("entity_type = ?", f.EntityType)
	}
	if f.EntityID > 0 {
		q = q.Where("entity_id = ?", f.EntityID)
	}
	if f.BeforeID > 0 {
		q = q.Where("id < ?", f.BeforeID)
	}
	out := []model.AuditLog{}
	return out, q.Find(&out).Error
}

// Seed 写入内置组、默认角色×动作矩阵与默认模板。
func (s *Store) Seed() error {
	if err := s.SeedGroupsOnly(); err != nil {
		return err
	}
	type ra struct {
		role   string
		action string
		allow  bool
	}
	matrix := []ra{
		{"产品", "feature:read", true}, {"产品", "feature:write", true}, {"产品", "gate:confirm", true},
		{"开发", "feature:read", true}, {"开发", "feature:write", true}, {"开发", "gate:confirm", true},
		{"开发", "entity:write", true},
		{"测试", "feature:read", true}, {"测试", "feature:write", true}, {"测试", "gate:confirm", true},
		{"运维", "feature:read", true}, {"运维", "feature:write", false}, {"运维", "gate:confirm", true},
		{"架构", "feature:read", true}, {"架构", "feature:write", false}, {"架构", "gate:confirm", true},
		{"admin", "feature:read", true}, {"admin", "feature:write", true},
		{"admin", "entity:write", true}, {"admin", "gate:confirm", true},
		{"admin", "org:write", true}, {"admin", "matrix:write", true},
		{"产品", "entity:write", false}, {"测试", "entity:write", false},
		{"测试", "testcase:write", true}, {"开发", "testcase:write", true},
		{"admin", "testcase:write", true},
		{"产品", "chat:use", true}, {"开发", "chat:use", true}, {"测试", "chat:use", true},
		{"运维", "chat:use", true}, {"架构", "chat:use", true}, {"admin", "chat:use", true},
		// RBAC v2（规格 2026-11-11 §2）：PRD/规格链与系统级页专属动作。
		{"产品", "prd:write", true}, {"开发", "prd:write", false}, {"测试", "prd:write", false},
		{"运维", "prd:write", false}, {"架构", "prd:write", false}, {"admin", "prd:write", true},
		{"admin", "llm:write", true}, {"产品", "llm:write", false}, {"开发", "llm:write", false},
		{"测试", "llm:write", false}, {"运维", "llm:write", false}, {"架构", "llm:write", false},
		{"admin", "plugin:write", true}, {"产品", "plugin:write", false}, {"开发", "plugin:write", false},
		{"测试", "plugin:write", false}, {"运维", "plugin:write", false}, {"架构", "plugin:write", false},
		{"admin", "audit:read", true}, {"架构", "audit:read", true}, {"产品", "audit:read", false},
		{"开发", "audit:read", false}, {"测试", "audit:read", false}, {"运维", "audit:read", false},
	}
	for _, m := range matrix {
		entry := model.RoleMatrixEntry{Role: m.role, Action: m.action, Allowed: m.allow}
		if err := s.db.Where(model.RoleMatrixEntry{Role: m.role, Action: m.action}).
			FirstOrCreate(&entry).Error; err != nil {
			return err
		}
	}
	// 一次性回填：存量库的「开发组只读化」（prd:write / testcase:write 置否）。
	// FirstOrCreate 不覆盖既有行，旧库需显式收敛一次（幂等键防重复执行）。
	if s.GetSetting("rbac.prdsplit.backfill") == "" {
		_ = s.db.Exec(`UPDATE role_matrix SET allowed = 0 WHERE role = '开发' AND action IN ('prd:write','testcase:write')`).Error
		_ = s.db.Exec(`INSERT INTO settings(key, value, is_secret, updated_at) VALUES('rbac.prdsplit.backfill','1',0,?)`, Now()).Error
	}
	// 项目叠加矩阵（DR2：只放宽不收紧）：owner/maintainer 可管本项目物料与成员。
	overlays := []ra{
		{"owner", "entity:write", true}, {"owner", "org:write", true}, {"owner", "gate:confirm", true},
		{"maintainer", "entity:write", true}, {"maintainer", "org:write", true}, {"maintainer", "gate:confirm", true},
	}
	for _, m := range overlays {
		entry := model.ProjectRoleMatrix{ProjectRole: m.role, Action: m.action, Allowed: m.allow}
		if err := s.db.Where(model.ProjectRoleMatrix{ProjectRole: m.role, Action: m.action}).
			FirstOrCreate(&entry).Error; err != nil {
			return err
		}
	}
	// 菜单注册表 seed（DR1：纯展示元数据；可见性判定见 Store.VisibleMenus）。
	if err := s.SeedMenuRegistryOnly(); err != nil {
		return err
	}
	tpls := []struct {
		name, kind, content string
	}{
		{"spec-默认", "spec", sddSpecTemplate},
		{"plan-默认", "plan", sddPlanTemplate},
		{"testcase-默认", "testcase", sddTestcaseTemplate},
		{"release-默认", "release", sddReleaseTemplate},
	}
	for _, t := range tpls {
		var n int64
		_ = s.db.Model(&model.Template{}).Where("kind = ?", t.kind).Count(&n)
		if n == 0 {
			if err := s.db.Create(&model.Template{
				Name: t.name, Kind: t.kind, Content: t.content, Version: 1, IsDefault: true, Rollout: 100, CreatedAt: Now(),
			}).Error; err != nil {
				return err
			}
			continue
		}
		// 老库升级 / 内置模板更新：最新默认版内容与内置不同才升版（版本 +1，
		// 历史版本保留）；一致则跳过，保证 Seed 幂等（反复重启不堆积版本）。
		var cur model.Template
		if err := s.db.Where("kind = ? AND is_default = 1", t.kind).Order("version DESC").First(&cur).Error; err == nil {
			if cur.Content != t.content {
				if err := s.db.Create(&model.Template{
					Name: t.name, Kind: t.kind, Content: t.content, Version: cur.Version + 1, IsDefault: true, Rollout: 100, CreatedAt: Now(),
				}).Error; err != nil {
					return err
				}
				log.Printf("store: 模板 %s 已升级到 v%d", t.kind, cur.Version+1)
			}
		}
	}
	log.Println("store: seed done")
	return nil
}

// SeedGroupsOnly 仅内置组（测试轻量入口）。
func (s *Store) SeedGroupsOnly() error {
	for _, g := range model.BuiltinGroups {
		if err := s.db.Where(model.Group{Name: g}).FirstOrCreate(&model.Group{Name: g}).Error; err != nil {
			return err
		}
	}
	return nil
}

// SeedMenuRegistryOnly 仅菜单注册表（测试轻量入口）。
func (s *Store) SeedMenuRegistryOnly() error {
	menus := []model.MenuRegistry{
		{Key: "dashboard", Label: "仪表盘", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 1},
		{Key: "features", Label: "功能", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 2},
		{Key: "pipelines", Label: "执行流水线", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 3},
		{Key: "apis", Label: "API 接口", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 4},
		{Key: "redis-keys", Label: "缓存设计", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 5},
		{Key: "test-cases", Label: "测试用例", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 6},
		{Key: "sprints", Label: "迭代", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 7},
		{Key: "releases", Label: "发布记录", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 8},
		{Key: "chat", Label: "问答", Group: "main", Scope: "project", RequiredAction: "chat:use", Sort: 9},
		{Key: "llm", Label: "大模型设置", Group: "settings", Scope: "global", RequiredAction: "llm:write", Sort: 1},
		{Key: "repos", Label: "服务与代码库", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 2},
		{Key: "databases", Label: "数据库", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 3},
		{Key: "probes", Label: "环境探测", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 4},
		{Key: "templates", Label: "模板", Group: "settings", Scope: "project", RequiredAction: "entity:write", Sort: 5},
		{Key: "plugins", Label: "插件中心", Group: "settings", Scope: "global", RequiredAction: "plugin:write", Sort: 6},
		{Key: "org", Label: "组织与权限", Group: "settings", Scope: "global", RequiredAction: "org:write", Sort: 7},
		{Key: "projects", Label: "项目管理", Group: "settings", Scope: "project", RequiredAction: "org:write", Sort: 8},
		{Key: "audit", Label: "审计日志", Group: "settings", Scope: "global", RequiredAction: "audit:read", Sort: 9},
	}
	for i := range menus {
		menus[i].Enabled = true
		if err := s.db.Where(model.MenuRegistry{Key: menus[i].Key}).
			FirstOrCreate(&menus[i]).Error; err != nil {
			return err
		}
	}
	return nil
}
