// Package store owns SQLite persistence (GORM + sqlite-vec vector index), migrations, and audit.
// Zero CGO: the driver is ncruces/go-sqlite3 (WASM); the vec0 module is injected via the sqlite-vec binding.
package store

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	sentiavc "github.com/asg017/sqlite-vec-go-bindings/ncruces"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	_ "github.com/ncruces/go-sqlite3/driver"

	"sentia/internal/keys"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/secrets"
)

const EmbedDim = 384

// LocalEmbedderVersion identifies the local embedder generation (internal/embed.LocalEmbedder) writing
// vector rows. Phase 1 stamps it into KnowledgeRecord.EmbedderVer at archive time; phase 2's domain
// re-embed backfill reuses it to decide which rows to re-embed. Declared here (not internal/embed)
// to avoid an embed <-> store import cycle.
const LocalEmbedderVersion = "local-v1"

// gormLogger behaves like logger.Default (Warn level + 200ms slow-query + coloring) but suppresses
// record-not-found — SaveKBDoc/GetPipeline and friends use First() to probe "missing -> create/404",
// a normal branch that the default config would spam as error logs.
var gormLogger = gormlogger.New(
	log.Default(),
	gormlogger.Config{SlowThreshold: 200 * time.Millisecond, LogLevel: gormlogger.Warn, Colorful: true, IgnoreRecordNotFoundError: true},
)

// Store is the persistence layer of Sentia. The material graph and the RAG index share one SQLite database (PRD D1).
type Store struct {
	db *gorm.DB
	// emb is the active embedder. It is swapped AT RUNTIME by the D9 model
	// download slot (server/modeldownload.go) while index reads and searches
	// are in flight, so access is atomic: a bare field swap would be a data
	// race (T8 review). Boxed because atomic.Pointer needs one stable pointee
	// type — atomic.Value would panic across the different concrete embedder
	// types that share this interface (local, rembed, test stubs).
	emb   atomic.Pointer[embedderBox]
	vault *secrets.Vault

	// knowledge-change observers are registered at startup and notified after a
	// transaction commits; the mutex protects registration against concurrent writes.
	kbObserverMu sync.Mutex
	kbObservers  []KBObserver
	// kbWriteMu serializes KB-tracked transactions with observer tasks.
	kbWriteMu sync.Mutex
}

// embedderBox wraps one Embedder for atomic.Pointer storage.
type embedderBox struct{ emb Embedder }

// SetVault injects the credential encryptor (for storing sys_core_settings secrets).
func (s *Store) SetVault(v *secrets.Vault) { s.vault = v }

// Embedder encodes text into fixed-length vectors (pluggable: local hash or remote model).
type Embedder interface {
	Dim() int
	Embed(text string) ([]float32, error)
}

// SetEmbedder injects (or swaps) the embedder after open — the sys_core_settings-driven provider reload
// shape. The retrieval domain (EmbedderVersion) follows the active embedder. The swap is atomic
// (D9 hot reload swaps from a background goroutine while readers run); readers must go through
// Embedder, never the field.
func (s *Store) SetEmbedder(emb Embedder) { s.emb.Store(&embedderBox{emb}) }

// Embedder returns the active embedder (nil before one is injected). Every
// read side (index writes, searches, version checks) goes through here so a
// concurrent SetEmbedder swap is race-free.
func (s *Store) Embedder() Embedder {
	if b := s.emb.Load(); b != nil {
		return b.emb
	}
	return nil
}

// EmbedderVersion reports the active retrieval domain: the writing embedder's version, or the
// local-v1 fallback when it is nil or pre-versioning. Index writes and searches are both keyed on it.
func (s *Store) EmbedderVersion() string { return embedderVersion(s.Embedder()) }

// Open opens (creating if needed) the SQLite database and runs migrations.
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
	sqlDB.SetMaxOpenConns(4)                  // SQLite has a single writer; avoid WAL contention
	if err := keys.Register(db); err != nil { // human-key: issue keys on create, before anything can write
		return nil, fmt.Errorf("keys register: %w", err)
	}
	s := &Store{db: db}
	s.SetEmbedder(emb)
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

// OpenPlain opens the database and runs all migrations except the vec0 virtual tables (no vector-index layer).
// The vec0 module is unavailable in test binaries (the sqlite-vec binding registers with the production
// wiring), so cross-package tests (workflow/server) build their Store this way: IndexEntity/Search fail
// on such a database for lack of virtual tables, but callers (engine etc.) already ignore index errors,
// so B-chain logic tests are unaffected. Production still uses Open (missing vec0 fails startup; no silent degradation).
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
	if err := keys.Register(db); err != nil { // human-key: issue keys on create, before anything can write
		return nil, fmt.Errorf("keys register: %w", err)
	}
	s := &Store{db: db}
	s.SetEmbedder(emb)
	if err := s.migrateBase(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) DB() *gorm.DB { return s.db }

// Now returns the unified clock.
func Now() time.Time { return time.Now().UTC() }

// vecSerialize reuses the float32 serialization from the binding package.
func vecSerialize(v []float32) ([]byte, error) { return sentiavc.SerializeFloat32(v) }

func (s *Store) migrate() error {
	if err := s.migrateBase(); err != nil {
		return err
	}
	// vec0 virtual table (sqlite-vec): GORM does not manage virtual tables; create manually.
	if err := s.db.Exec(fmt.Sprintf(
		`CREATE VIRTUAL TABLE IF NOT EXISTS app_chat_vec_chunks_vec USING vec0(embedding float[%d])`, EmbedDim)).Error; err != nil {
		return fmt.Errorf("vec0 virtual table: %w", err)
	}
	return nil
}

// migrateBase is every migration except the vec0 virtual table (shared by OpenPlain and migrate).
func (s *Store) migrateBase() error {
	err := s.db.AutoMigrate(
		&model.User{}, &model.Group{}, &model.UserGroup{}, &model.Session{}, &model.AuthToken{},
		&model.OrgNode{}, &model.UserOrgNode{}, // org tree (org-chart spec 2026-11-20)
		&model.Project{}, &model.ProjectMember{}, &model.RoleMatrixEntry{},
		&model.ProjectRoleMatrix{}, &model.MenuRegistry{}, &model.MenuVisibility{},
		&model.Repo{}, &model.RepoFile{}, &model.RepoGroup{}, &model.Database{},
		&model.KBDoc{}, &model.RepoCall{}, &Setting{},
		&model.SchemaSnapshot{}, &model.SchemaDiff{}, &model.RedisKeyDesign{},
		&model.EnumDesign{}, &model.DatabaseDesign{}, // design materials v2 (Task 5)
		&model.DesignRegistry{}, // design ID + lifecycle status (all four kinds)
		&model.DesignVersion{},  // version chain for every design
		&model.TestCase{}, &model.Template{}, &model.Feature{}, &model.Sprint{},
		&model.Release{}, &model.ProbeResult{}, &model.Requirement{},
		&model.RequirementRepo{}, &model.FeatureRepo{}, &model.SystemRequirement{}, // material linkage v2 (spec §9.2/§9.3)
		&model.Defect{}, &model.DefectEvent{}, &model.DefectComment{}, // defect domain (sidebar IA spec §11 + 2026-11-19 comments)
		&model.ReviewRun{}, &model.DefectDraft{}, // post-approval review runs and human-gated defect drafts
		&model.DocComment{}, // forum-style comments on feature/spec/plan details (2026-11-20)
		&model.WorkflowRun{}, &model.WorkflowNode{},
		&model.WorkflowRunWatcher{}, &model.WorkflowNodeComment{}, // workflow followers + node comments
		&model.ChatSession{}, &model.ChatMessage{}, &model.ChatAttachment{}, &model.AgentNotification{},
		&model.AgentToolPolicy{}, // per-user chat-agent tool policies (agent-tools spec §12)
		&model.VecChunk{}, &model.AuditLog{},
		&model.AgentPipeline{}, &model.AgentPipelineTask{}, &model.AgentPipelineEvent{},
		&model.AgentDispatch{}, // stage -> agent dispatch ledger
		&model.PluginRegistry{}, &model.PluginItem{},
		&model.PerceptionTask{},  // AI perception queue (Task 8; separate from app_agent_pipelines)
		&model.KnowledgeRecord{}, // immutable knowledge archive (knowledge-archive spec §4.1)
		&model.PRDDocument{},     // PRD source files + extraction products (PRD multiformat spec §2)
		// kbcli engine integration (2026-12-01): project KB bases, directory indexes,
		// the change outbox, the materialized-file manifest and project settings/schedule.
		&model.KBBase{}, &model.KBIndex{}, &model.KBChange{},
		&model.KBMaterialized{}, &model.KBSettings{}, &model.KBSchedule{},
		&model.AgentSetting{}, // coding executor project overrides
		&model.LLMProvider{}, &model.LLMProviderBinding{},
		&model.ExecGovRun{}, &model.ExecGovEvent{}, &model.ExecGovGrant{}, // execution governance runs, events and grants
	)
	if err != nil {
		return fmt.Errorf("AutoMigrate: %w", err)
	}
	// Provider registry: SQLite partial unique index keeps at most one global provider.
	if err := s.db.Exec(fmt.Sprintf(`
CREATE UNIQUE INDEX IF NOT EXISTS idx_sys_llm_providers_one_global
ON %s(is_global) WHERE is_global = 1`, model.TableSysLLMProviders)).Error; err != nil {
		return fmt.Errorf("llm provider global index: %w", err)
	}
	// Async plugin status is new; rows created before this migration must be
	// treated as already installed and already synced.
	for _, target := range []any{&model.PluginRegistry{}, &model.PluginItem{}} {
		if err := s.db.Model(target).Where("status = ? OR status IS NULL", "").
			Update("status", model.PluginStatusReady).Error; err != nil {
			return fmt.Errorf("backfill plugin status: %w", err)
		}
	}
	// KB outbox project scope: rows predating project_id are attributed through
	// their feature's project when that row still exists. Rows with no resolvable
	// feature get the manual-attention sentinel and are never auto-claimed.
	if err := s.backfillKBChangeProject(); err != nil {
		return err
	}
	// Human-key rollout (human-key spec): AutoMigrate adds the key column (default '') onto the
	// 12 registered entities; re-key legacy rows through the same allocator the create hook uses
	// (counters stay consistent with the data; keyed rows skipped — re-runs are no-ops), then
	// ensure the per-table partial unique indexes. A uniqueIndex tag on the models cannot work
	// here: AutoMigrate would create the index while every legacy row still holds the '' default,
	// before this backfill can run — see internal/store/keys.go.
	if err := s.backfillKeys(); err != nil {
		return err
	}
	// Phase-2 domain isolation (rembed spec): once app_chat_vec_chunks gains embedder_ver, rows written
	// before the column existed carry NULL (SQLite ALTER TABLE ADD COLUMN fills legacy rows with
	// NULL, not '') and in-app zero-value writes carry '' — they were all written by the local
	// embedder, so stamp them into the local-v1 domain. Idempotent: repeated opens no-op.
	if err := s.backfillVecEmbedderVer(); err != nil {
		return err
	}
	// specs / plans / exploration_reports go through raw SQL; create tables manually.
	// Doc status (2026-11-20 ruling): reviewing | final. Every save lands as a NEW reviewing
	// version; only a human action (doc finalize / B4·B5 gate approve) flips status to final.
	rawTables := []string{
		`CREATE TABLE IF NOT EXISTS app_flow_specs (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  status TEXT NOT NULL DEFAULT 'reviewing',
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS app_flow_plans (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  status TEXT NOT NULL DEFAULT 'reviewing',
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS app_flow_exploration_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS app_flow_acceptance_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS app_flow_artifacts (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  key TEXT NOT NULL,
		  content TEXT NOT NULL,
		  updated_at TEXT NOT NULL,
		  UNIQUE(feature_id, key))`,
	}
	for _, stmt := range rawTables {
		if err := s.db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("create table failed: %w", err)
		}
	}
	// Hot-path indexes (after rawTables — review 2026-11-19): the global shard lists run correlated subqueries on
	// specs.system_requirement_id / app_agent_pipelines.system_requirement_id; raw tables carry no
	// gorm tags, so the indexes live here.
	idxSQL := []string{
		`CREATE INDEX IF NOT EXISTS idx_specs_sr ON app_flow_specs(system_requirement_id)`,
		`CREATE INDEX IF NOT EXISTS idx_pipelines_sr ON app_agent_pipelines(system_requirement_id)`,
	}
	// Material linkage P1 (spec §9.4 a/g): backfill shard columns onto existing specs/plans (NULL =
	// legacy feature-level full document, kept read-only).
	for _, tbl := range []string{"app_flow_specs", "app_flow_plans"} {
		if !s.db.Migrator().HasColumn(tbl, "system_requirement_id") {
			if err := s.db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN system_requirement_id INTEGER`, tbl)).Error; err != nil {
				return fmt.Errorf("%s add sharding column: %w", tbl, err)
			}
		}
	}
	for _, q := range idxSQL {
		if err := s.db.Exec(q).Error; err != nil {
			return fmt.Errorf("index ensure: %w", err)
		}
	}
	// Batch orchestration (Task 11): app_material_perception_tasks gains batch_id (0/NULL = standalone single-repo
	// task). AutoMigrate covers struct-driven fresh DBs; the explicit HasColumn-guarded ALTER follows
	// the plans-shard precedent so existing deployments get the column deterministically (idempotent).
	if !s.db.Migrator().HasColumn(model.TableAppMaterialPerceptionTasks, "batch_id") {
		if err := s.db.Exec(`ALTER TABLE app_material_perception_tasks ADD COLUMN batch_id INTEGER`).Error; err != nil {
			return fmt.Errorf("perception_tasks add batch_id: %w", err)
		}
	}
	// One-time A6 rollout backfill: sys_flow_templates that predate the rollout column get 0, treated as 100% full rollout.
	if s.GetSetting("tpl.rollout.backfill") == "" {
		if err := s.db.Exec(`UPDATE sys_flow_templates SET rollout = 100 WHERE rollout = 0`).Error; err != nil {
			return fmt.Errorf("template gray-release backfill: %w", err)
		}
		_ = s.db.Exec(`INSERT INTO sys_core_settings(key, value, is_secret, updated_at) VALUES('tpl.rollout.backfill','1',0,?)`, Now())
	}
	// Design materials v2 (Task 5): after app_design_redis_keys gains status/source columns, existing rows are
	// backfilled once to confirmed/manual (idempotency-key guard, WHERE empty-value fallback).
	if s.GetSetting("redis_keys.backfill") == "" {
		if err := s.db.Exec(`UPDATE app_design_redis_keys SET status = 'confirmed', source = 'manual'
		  WHERE status IS NULL OR status = ''`).Error; err != nil {
			return fmt.Errorf("redis_keys status backfill: %w", err)
		}
		_ = s.db.Exec(`INSERT INTO sys_core_settings(key, value, is_secret, updated_at) VALUES('redis_keys.backfill','1',0,?)`, Now()).Error
	}
	// Final review I2: app_flow_features rows predating the explicit-UTC AdvanceFeature stamp carry
	// LOCAL-offset updated_at text (legacy GORM auto-touch, e.g. +08:00 hosts); the column is
	// time.Time serialized as RFC3339 text, and the paginated /app_flow_features list orders by it as
	// stored strings — those rows mis-sort until re-touched. One-shot backfill re-stamps from
	// created_at (written UTC by CreateFeature since the beginning). Defects are NOT covered:
	// every defect write path already stamps store.Now() UTC (reviewer-verified), so no local-
	// offset defect rows exist. app_material_repos.updated_at is introduced by this branch: pre-branch rows
	// migrate as NULL and deliberately sort last (model.Repo comment), so they need no backfill.
	if s.GetSetting("scale.updatedat.backfill") == "" {
		if err := s.db.Exec(`UPDATE app_flow_features SET updated_at = created_at
		  WHERE updated_at NOT LIKE '%Z' AND updated_at NOT LIKE '%+00:00'`).Error; err != nil {
			return fmt.Errorf("features updated_at UTC backfill: %w", err)
		}
		_ = s.db.Exec(`INSERT INTO sys_core_settings(key, value, is_secret, updated_at) VALUES('scale.updatedat.backfill','1',0,?)`, Now()).Error
	}
	// Natural-key indexes must be non-unique: one design owns several content rows (one per
	// version). Old databases carry UNIQUE indexes from before versioning, so drop and rebuild
	// them as plain indexes. UpsertDesignDraft enforces the "one open draft per design" rule.
	for _, idx := range []struct{ table, name, cols string }{
		{model.TableAppDesignEnums, "idx_enum_designs_repo_code", "repo_id, code"},
		{model.TableAppDesignTables, "idx_database_designs_repo_name", "repo_id, name"},
		{model.TableAppDesignRedisKeys, "idx_redis_keys_repo_pattern", "repo_id, key_pattern"},
	} {
		if err := s.db.Exec(fmt.Sprintf("DROP INDEX IF EXISTS %s", idx.name)).Error; err != nil {
			return fmt.Errorf("drop legacy unique index %s: %w", idx.name, err)
		}
		if err := s.db.Exec(fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s(%s)",
			idx.name, idx.table, idx.cols)).Error; err != nil {
			return fmt.Errorf("create natural-key index %s: %w", idx.name, err)
		}
	}
	return nil
}

// backfillKBChangeProject attributes legacy outbox rows from feature_id. A row
// whose feature no longer exists cannot be attributed safely, so it keeps the
// unknown sentinel (never project 0 and never a guessed owner) and is reported
// for manual attention instead of being silently processed.
func (s *Store) backfillKBChangeProject() error {
	if err := s.db.Exec(`UPDATE app_kb_changes SET project_id = (
			SELECT f.project_id FROM app_flow_features f WHERE f.id = app_kb_changes.feature_id)
		  WHERE (project_id IS NULL OR project_id <= 0) AND feature_id > 0
			AND EXISTS (SELECT 1 FROM app_flow_features f WHERE f.id = app_kb_changes.feature_id)`).Error; err != nil {
		return fmt.Errorf("kb_changes project backfill: %w", err)
	}
	if err := s.db.Exec(`UPDATE app_kb_changes SET project_id = ?
		  WHERE project_id IS NULL OR project_id <= 0`, KBChangeProjectUnknown).Error; err != nil {
		return fmt.Errorf("kb_changes unattributed backfill: %w", err)
	}
	return nil
}

// CountUnattributedKBChanges reports pending outbox rows that need manual
// attention because their owning project could not be resolved deterministically.
func (s *Store) CountUnattributedKBChanges() (int64, error) {
	var count int64
	err := s.db.Model(&model.KBChange{}).
		Where("processed_at IS NULL AND project_id = ?", KBChangeProjectUnknown).Count(&count).Error
	return count, err
}

// backfillVecEmbedderVer stamps legacy app_chat_vec_chunks rows into the local-v1 domain — every row
// predating the embedder_ver column (NULL after the AutoMigrate ALTER; SQLite fills existing rows
// with NULL, never ”) and every zero-value write (”) was written by the local embedder. Rows
// already carrying a domain (incl. rembed:*) are never touched, keeping re-runs no-ops.
func (s *Store) backfillVecEmbedderVer() error {
	if err := s.db.Exec(`UPDATE app_chat_vec_chunks SET embedder_ver = ? WHERE embedder_ver IS NULL OR embedder_ver = ''`,
		LocalEmbedderVersion).Error; err != nil {
		return fmt.Errorf("vec_chunks embedder_ver backfill: %w", err)
	}
	return nil
}

// ---------- Audit (append-only) ----------

// Audit appends one audit-log entry.
func (s *Store) Audit(userID int64, userName, action, entityType string, entityID int64, detail string) {
	s.AuditVia(userID, userName, action, entityType, entityID, detail, "", "")
}

// AuditVia appends one audit-log entry carrying the execution surface and request id
// (agent-tools spec 2026-11-21): via "agent" marks a chat-agent tool acting on behalf of
// the user, "mcp" an external MCP client call; "" keeps the plain web-handler semantics.
func (s *Store) AuditVia(userID int64, userName, action, entityType string, entityID int64, detail, via, requestID string) {
	_ = s.db.Create(&model.AuditLog{
		Ts: Now(), UserID: userID, UserName: userName,
		Action: action, EntityType: entityType, EntityID: entityID, Detail: detail,
		Via: via, RequestID: requestID,
	}).Error
}

type AuditFilter struct {
	EntityType string
	EntityID   int64
	Limit      int
	// BeforeID keyset pagination (progressive enhancement): >0 fetches only the batch of earlier ids;
	// 0 = unrestricted (the no-argument behavior is unchanged).
	BeforeID int64
	// Since/Until are the RFC3339 time-window bounds (platform hardening §4):
	// inclusive on both edges, applied as WHERE before the keyset id filter;
	// zero values are absent (the no-argument behavior is unchanged).
	Since time.Time
	Until time.Time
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
	if !f.Since.IsZero() {
		q = q.Where("ts >= ?", f.Since)
	}
	if !f.Until.IsZero() {
		q = q.Where("ts <= ?", f.Until)
	}
	out := []model.AuditLog{}
	return out, q.Find(&out).Error
}

// Seed writes built-in groups, the default role x action matrix, and default sys_flow_templates.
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
		{"product", "feature:read", true}, {"product", "feature:write", true}, {"product", "gate:confirm", true},
		{"development", "feature:read", true}, {"development", "feature:write", true}, {"development", "gate:confirm", true},
		{"development", "entity:write", true},
		{"testing", "feature:read", true}, {"testing", "feature:write", true}, {"testing", "gate:confirm", true},
		{"operations", "feature:read", true}, {"operations", "feature:write", false}, {"operations", "gate:confirm", true},
		{"architect", "feature:read", true}, {"architect", "feature:write", false}, {"architect", "gate:confirm", true},
		{"admin", "feature:read", true}, {"admin", "feature:write", true},
		{"admin", "entity:write", true}, {"admin", "gate:confirm", true},
		{"admin", "org:write", true}, {"admin", "matrix:write", true},
		{"product", "entity:write", false}, {"testing", "entity:write", false},
		{"testing", "testcase:write", true}, {"development", "testcase:write", true},
		{"admin", "testcase:write", true},
		{"product", "chat:use", true}, {"development", "chat:use", true}, {"testing", "chat:use", true},
		{"operations", "chat:use", true}, {"architect", "chat:use", true}, {"admin", "chat:use", true},
		// RBAC v2 (spec 2026-11-11 §2): actions specific to the PRD/spec chain and system-level pages.
		{"product", "prd:write", true}, {"development", "prd:write", false}, {"testing", "prd:write", false},
		{"operations", "prd:write", false}, {"architect", "prd:write", false}, {"admin", "prd:write", true},
		{"admin", "llm:write", true}, {"product", "llm:write", false}, {"development", "llm:write", false},
		{"testing", "llm:write", false}, {"operations", "llm:write", false}, {"architect", "llm:write", false},
		{"admin", "plugin:write", true}, {"product", "plugin:write", false}, {"development", "plugin:write", false},
		{"testing", "plugin:write", false}, {"operations", "plugin:write", false}, {"architect", "plugin:write", false},
		{"admin", "audit:read", true}, {"architect", "audit:read", true}, {"product", "audit:read", false},
		{"development", "audit:read", false}, {"testing", "audit:read", false}, {"operations", "audit:read", false},
		// Materials domain (sidebar IA spec §3/D4): app_org_projects/app_material_repos/databases CRUD moves to material:write.
		// Narrowing is intentional — development previously wrote app_material_repos/databases via entity:write and now does not (spec D4).
		{"admin", "material:write", true}, {"project_admin", "material:write", true},
		{"product", "material:write", false}, {"development", "material:write", false},
		{"testing", "material:write", false}, {"operations", "material:write", false}, {"architect", "material:write", false},
		// Defect domain (sidebar IA spec §11): testers and developers file and work app_quality_defects; admin too.
		// Other roles stay absent (= denied by default).
		{"testing", "defect:write", true}, {"development", "defect:write", true},
		{"admin", "defect:write", true},
		// KB management (kb-management spec 2026-11-13 §5.1): knowledge-base writes leave entity:write —
		// globally admin-only. Development previously reached regeneration via entity:write=true; this is
		// the intentional narrowing (KB content is maintained by project management via the overlay below,
		// same shape as the D4 materials narrowing). Rows are FirstOrCreate'd on every start, so existing
		// databases converge on restart; no backfill is needed because the action itself is new.
		{"admin", "kb:write", true}, {"project_admin", "kb:write", false},
		{"product", "kb:write", false}, {"development", "kb:write", false},
		{"testing", "kb:write", false}, {"operations", "kb:write", false}, {"architect", "kb:write", false},
		// kbcli engine integration (2026-12-01): adding a knowledge base is a global admin
		// capability; project members reach it through the project overlay below.
		{"admin", "kb:add", true}, {"project_admin", "kb:add", false},
		{"product", "kb:add", false}, {"development", "kb:add", false},
		{"testing", "kb:add", false}, {"operations", "kb:add", false}, {"architect", "kb:add", false},
		// Document-template management (template-mgmt spec 2026-11-20 §D2, reworked 2026-11-20
		// evening per the project-owner ruling): global matrix keeps admin-only; project
		// owners/function leads reach it through the project overlay below. The four *_lead
		// global groups shipped for a few hours unreleased — the cleanup below removes any
		// rows they left in dev databases (FirstOrCreate never deletes).
		{"admin", "template:write", true}, {"project_admin", "template:write", false},
		{"product", "template:write", false}, {"development", "template:write", false},
		{"testing", "template:write", false}, {"operations", "template:write", false}, {"architect", "template:write", false},
	}
	_ = s.db.Exec(`DELETE FROM sys_rbac_matrix WHERE action = 'template:write' AND role LIKE '%\_lead' ESCAPE '\'`).Error
	_ = s.db.Exec(`DELETE FROM sys_rbac_groups WHERE name IN ('product_lead','development_lead','testing_lead','operations_lead')`).Error
	for _, m := range matrix {
		entry := model.RoleMatrixEntry{Role: m.role, Action: m.action, Allowed: m.allow}
		if err := s.db.Where(model.RoleMatrixEntry{Role: m.role, Action: m.action}).
			FirstOrCreate(&entry).Error; err != nil {
			return err
		}
	}
	// One-time backfill: read-only-ify the development group in existing databases (prd:write / testcase:write set false).
	// FirstOrCreate does not overwrite existing rows, so old databases need one explicit convergence (idempotency key prevents re-runs).
	// Two generations of role keys coexist: the legacy Chinese role key and the post-i18n English key ('development') both converge.
	if s.GetSetting("rbac.prdsplit.backfill") == "" {
		_ = s.db.Exec(`UPDATE sys_rbac_matrix SET allowed = 0 WHERE role IN ('开发','development') AND action IN ('prd:write','testcase:write')`).Error
		_ = s.db.Exec(`INSERT INTO sys_core_settings(key, value, is_secret, updated_at) VALUES('rbac.prdsplit.backfill','1',0,?)`, Now()).Error
	}
	// Project overlay matrix (DR2: widen-only, never narrow): owner/maintainer may manage this project's materials and members.
	overlays := []ra{
		{"owner", "entity:write", true}, {"owner", "org:write", true}, {"owner", "gate:confirm", true},
		{"maintainer", "entity:write", true}, {"maintainer", "org:write", true}, {"maintainer", "gate:confirm", true},
		// KB management (kb-management spec §5.2): owner/maintainer already manage the project's materials —
		// denying them its KB docs would split the domain. Widens kb:write to own app_org_projects only.
		{"owner", "kb:write", true}, {"maintainer", "kb:write", true},
		// kbcli engine integration (2026-12-01): owners and maintainers add knowledge
		// bases to their own project, and function leads get both add and write there.
		{"owner", "kb:add", true}, {"maintainer", "kb:add", true}, {"lead", "kb:add", true},
		{"lead", "kb:write", true},
		// Template management (2026-11-20 project-owner ruling): "lead" is the IMPLICIT project
		// role granted to any member with a LeadGroup designation; owners hold it ex officio.
		{"owner", "template:write", true}, {"lead", "template:write", true},
	}
	for _, m := range overlays {
		entry := model.ProjectRoleMatrix{ProjectRole: m.role, Action: m.action, Allowed: m.allow}
		if err := s.db.Where(model.ProjectRoleMatrix{ProjectRole: m.role, Action: m.action}).
			FirstOrCreate(&entry).Error; err != nil {
			return err
		}
	}
	// One-time i18n migration (spec 2026-11-11-i18n DR2/DR3/DR5): anglicize existing-database configuration.
	if s.GetSetting("i18n.backfill") == "" {
		s.migrateI18nBackfill()
		_ = s.db.Exec(`INSERT INTO sys_core_settings(key, value, is_secret, updated_at) VALUES('i18n.backfill','1',0,?)`, Now()).Error
	}
	// One-time org-tree seed (org-chart spec 2026-11-20): six top-level nodes named
	// after the builtin role groups + a COPY of sys_rbac_user_groups as initial memberships
	// (is_lead=false). The RBAC tables themselves stay untouched — roles and org
	// structure are orthogonal; the copy only fills the tree on day one. Later org
	// edits are never overwritten (idempotency key). Failure warns and retries next
	// start (knot-migration precedent); SeedGroupsOnly above already ran.
	if s.GetSetting("org.seed.backfill") == "" {
		if err := s.seedOrgFromGroups(); err != nil {
			logx.Component(logx.ComponentStore).Warn("org backfill failed; retrying next start", "err", err)
		} else {
			_ = s.db.Exec(`INSERT INTO sys_core_settings(key, value, is_secret, updated_at) VALUES('org.seed.backfill','1',0,?)`, Now()).Error
		}
	}
	// Menu registry seed (DR1: presentation metadata only; visibility is decided by Store.VisibleMenus).
	if err := s.SeedMenuRegistryOnly(); err != nil {
		return err
	}
	tpls := []struct {
		name, kind, content string
	}{
		{"Spec Default", "spec", sddSpecTemplate},
		{"Plan Default", "plan", sddPlanTemplate},
		{"Testcase Default", "testcase", sddTestcaseTemplate},
		{"Release Default", "release", sddReleaseTemplate},
		// Task 9: versioned template for the perception agent system prompt (perception.
		// systemPrompt fetches the default version at runtime and appends the task block).
		{"Perception Default", "perception", SDDPerceptionTemplate},
		// Requirement distillation prompt (template-mgmt spec 2026-11-20 §D7): B1's
		// llmParsePRD renders this as its system prompt; schema stays code-side.
		{"Requirement Default", "requirement", sddRequirementTemplate},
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
		// Old-database upgrade / built-in template refresh: bump the version (version +1, history kept) only
		// when the latest default differs from the built-in; identical content is skipped, keeping Seed idempotent (repeated restarts pile up no versions).
		var cur model.Template
		if err := s.db.Where("kind = ? AND is_default = 1", t.kind).Order("version DESC").First(&cur).Error; err == nil {
			if cur.Content != t.content {
				if err := s.db.Create(&model.Template{
					Name: t.name, Kind: t.kind, Content: t.content, Version: cur.Version + 1, IsDefault: true, Rollout: 100, CreatedAt: Now(),
				}).Error; err != nil {
					return err
				}
				logx.Component(logx.ComponentStore).Info(fmt.Sprintf("store: template %s upgraded to v%d", t.kind, cur.Version+1))
			}
		}
	}
	logx.Component(logx.ComponentStore).Info("store: seed done")
	return nil
}

// migrateI18nBackfill anglicizes existing-database configuration (idempotency-key guard, called once inside Seed):
// Chinese group names/role keys/active groups/menu labels/default template names -> English baseline; Chinese group names move to the display column.
func (s *Store) migrateI18nBackfill() {
	groupMap := map[string]string{"产品": "product", "开发": "development", "测试": "testing", "运维": "operations", "架构": "architect"}
	for zh, en := range groupMap {
		_ = s.db.Exec(`UPDATE sys_rbac_groups SET name = ?, display = ? WHERE name = ?`, en, zh, zh).Error
		_ = s.db.Exec(`UPDATE sys_rbac_matrix SET role = ? WHERE role = ?`, en, zh).Error
		_ = s.db.Exec(`UPDATE sys_auth_users SET active_group = ? WHERE active_group = ?`, en, zh).Error
	}
	_ = s.db.Exec(`UPDATE sys_rbac_groups SET display = name WHERE display = '' AND name IN ('product','development','testing','operations','architect')`).Error
	menuLabels := map[string]string{
		"dashboard": "Dashboard", "features": "Features", "pipelines": "Pipelines", "apis": "APIs",
		"redis-keys": "Cache Design", "test-cases": "Test Cases", "sprints": "Sprints", "releases": "Releases",
		"chat": "Chat", "llm": "Model Settings", "repos": "Services & Repos", "databases": "Databases",
		"probes": "Probes", "templates": "Templates", "plugins": "Plugins", "org": "Organization & Roles",
		"projects": "Projects", "audit": "Audit Log",
	}
	for key, en := range menuLabels {
		_ = s.db.Exec(`UPDATE sys_rbac_menus SET label = ? WHERE key = ?`, en, key).Error
	}
	tplNames := map[string]string{"spec-默认": "Spec Default", "plan-默认": "Plan Default", "testcase-默认": "Testcase Default", "release-默认": "Release Default"}
	for zh, en := range tplNames {
		_ = s.db.Exec(`UPDATE sys_flow_templates SET name = ? WHERE name = ?`, en, zh).Error
	}
}

// SeedGroupsOnly: built-in groups only (lightweight test entry).
func (s *Store) SeedGroupsOnly() error {
	for _, g := range model.BuiltinGroups {
		entry := model.Group{Name: g, Display: model.GroupDisplayMap[g]}
		if err := s.db.Where(model.Group{Name: g}).FirstOrCreate(&entry).Error; err != nil {
			return err
		}
	}
	return nil
}

// SeedMenuRegistryOnly: menu registry only (lightweight test entry).
// Sidebar IA (2026-12-06 ruling) — settings rows use the four product categories:
// settings.general | settings.ai.* | settings.feature.* | settings.system.*.
// Flagship: chat + workflows float ABOVE the five modules, no category of their own.
// Five modules: product(app_flow_sprints/app_flow_features) dev(system-app_flow_requirements/specs/plans) test(test-cases/app_quality_defects) ops(app_flow_releases)
// meta(design children + materials children incl. knowledge-base). Materials rows drop to feature:read
// (read-only visibility ruling: menus stay visible without write permission; pages keep their write gates).
// Rows upsert on the key: an existing database converges to the built-in groups/sorts/enabled on restart
// (spec section 13 "sys_rbac_menus migration idempotency"); repeated runs change nothing.
// Labels stay the DB English baseline — zh names come from the frontend menuLabel dictionary (Task S4).
func (s *Store) SeedMenuRegistryOnly() error {
	menus := []model.MenuRegistry{
		// main.flagship — the flagship entries above every group (2026-11-19 ruling): no category.
		{Key: "chat", Label: "Chat", Group: "main.flagship", Scope: "project", RequiredAction: "chat:use", Sort: 1, Enabled: true},
		{Key: "workflows", Label: "Workflows", Group: "main.flagship", Scope: "project", RequiredAction: "feature:read", Sort: 2, Enabled: true},
		// Group kanban boards (flagship, 2026-11-19-kanban-group-board spec): read stays
		// feature:read; per-view visibility is group-based inside the page.
		{Key: "kanban", Label: "Kanban", Group: "main.flagship", Scope: "project", RequiredAction: "feature:read", Sort: 3, Enabled: true},
		// main.product: app_flow_sprints (release planning) → app_flow_features
		{Key: "sprints", Label: "Sprints", Group: "main.product", Scope: "project", RequiredAction: "feature:read", Sort: 1, Enabled: true},
		{Key: "features", Label: "Features", Group: "main.product", Scope: "project", RequiredAction: "feature:read", Sort: 2, Enabled: true},
		// main.dev (2026-11-20 concept unification): a system requirement IS its spec document —
		// the two doc categories are system-requirements (spec) and tasks (plan).
		{Key: "system-requirements", Label: "System Requirements", Group: "main.dev", Scope: "project", RequiredAction: "feature:read", Sort: 1, Enabled: true},
		{Key: "tasks", Label: "Tasks", Group: "main.dev", Scope: "project", RequiredAction: "feature:read", Sort: 2, Enabled: true},
		// Implementation page (dev module, 2026-11-19): my assigned spec/plan shards + one-click dispatch.
		{Key: "implementation", Label: "Implementation", Group: "main.dev", Scope: "project", RequiredAction: "feature:read", Sort: 4, Enabled: true},
		// pipelines disabled row rides in main.dev (rollback slot): /pipelines list redirects to executions view.
		{Key: "pipelines", Label: "Pipelines", Group: "main.dev", Scope: "project", RequiredAction: "feature:read", Sort: 5, Enabled: false},
		// main.test: test cases → app_quality_defects
		{Key: "test-cases", Label: "Test Cases", Group: "main.test", Scope: "project", RequiredAction: "feature:read", Sort: 1, Enabled: true},
		{Key: "defects", Label: "Defects", Group: "main.test", Scope: "project", RequiredAction: "feature:read", Sort: 2, Enabled: true},
		// main.ops: app_flow_releases
		{Key: "releases", Label: "Releases", Group: "main.ops", Scope: "project", RequiredAction: "feature:read", Sort: 1, Enabled: true},
		// Execution Overview is a standalone Sentia capability that sits directly
		// below Kanban in the flagship zone, not inside the operations module.
		{Key: "execgov-runs", Label: "Execution Overview", Group: "main.flagship", Scope: "global", RequiredAction: "execgov:read", Sort: 4, Enabled: true},
		// Workflow followers see changes and comment on node details; the page is
		// visible to watchers/participants through HasWorkflowWatchAccess in VisibleMenus.
		{Key: "watched-workflows", Label: "Watched Workflows", Group: "main.flagship", Scope: "global", RequiredAction: "feature:read", Sort: 5, Enabled: true},
		// main.meta — the design block: apis → redis-keys → database-designs → enum-designs.
		{Key: "apis", Label: "APIs", Group: "main.meta", Scope: "project", RequiredAction: "feature:read", Sort: 1, Enabled: true},
		{Key: "redis-keys", Label: "Cache Design", Group: "main.meta", Scope: "project", RequiredAction: "feature:read", Sort: 2, Enabled: true},
		{Key: "database-designs", Label: "Database Designs", Group: "main.meta", Scope: "project", RequiredAction: "feature:read", Sort: 3, Enabled: true},
		{Key: "enum-designs", Label: "Enum Designs", Group: "main.meta", Scope: "project", RequiredAction: "feature:read", Sort: 4, Enabled: true},
		// main.meta — the materials block: feature:read read-only visibility (writes stay
		// material:write-gated in the pages); knowledge-base rides the block as repo-scoped generated content.
		{Key: "projects", Label: "Projects", Group: "main.meta", Scope: "global", RequiredAction: "feature:read", Sort: 5, Enabled: true},
		{Key: "repos", Label: "Services & Repos", Group: "main.meta", Scope: "global", RequiredAction: "feature:read", Sort: 6, Enabled: true},
		{Key: "databases", Label: "Databases", Group: "main.meta", Scope: "global", RequiredAction: "feature:read", Sort: 7, Enabled: true},
		{Key: "knowledge-base", Label: "Knowledge Base", Group: "main.meta", Scope: "project", RequiredAction: "feature:read", Sort: 8, Enabled: true},
		// main.meta — the org block (2026-11-21 standalone-page ruling): the org chart left
		// Settings for its own /org sidebar entry. RequiredAction material:write is exactly
		// admin + project_admin (seed matrix) — the product ruling for menu visibility;
		// the page itself stays read-only without org:write and tree writes stay org:write.
		{Key: "org", Label: "Organization", Group: "main.meta", Scope: "global", RequiredAction: "material:write", Sort: 9, Enabled: true},
		// settings.general: interface language and storage root. feature:read so every
		// signed-in member sees the section; writes remain page-gated to admins.
		{Key: "general", Label: "General", Group: "settings.general", Scope: "global", RequiredAction: "feature:read", Sort: 1, Enabled: true},
		// settings.ai — model provider registry and plugins.
		{Key: "llm", Label: "Model Settings", Group: "settings.ai.model", Scope: "global", RequiredAction: "llm:write", Sort: 1, Enabled: true},
		{Key: "plugins", Label: "Plugins", Group: "settings.ai.plugins", Scope: "global", RequiredAction: "plugin:write", Sort: 2, Enabled: true},
		// settings.feature — user-facing product capabilities.
		// Templates menu (template-mgmt spec 2026-11-20 §D2): management gated to the lead
		// groups' template:write (deny-only visibility; entity:write previously held it).
		{Key: "templates", Label: "Templates", Group: "settings.feature.templates", Scope: "project", RequiredAction: "template:write", Sort: 1, Enabled: true},
		// KB settings (S4.4): catalog view plus the Sentia embedder runtime.
		{Key: "kb-config", Label: "Knowledge Base Settings", Group: "settings.feature.knowledge", Scope: "global", RequiredAction: "feature:read", Sort: 2, Enabled: true},
		// Document parsing policy (2026-12-05): per-format parser, image reading and
		// vision model selection. Write gate is llm:write (admin-only in the seed).
		{Key: "document-parsing", Label: "Document Parsing", Group: "settings.feature.document", Scope: "global", RequiredAction: "llm:write", Sort: 3, Enabled: true},
		// Chat tool policy baseline (2026-12-06): ask/allow/deny for every chat
		// tool, admin-owned in Settings → Chat Settings and effective for all
		// chat:use members. matrix:write is the seed's admin action.
		{Key: "chat-settings", Label: "Chat Settings", Group: "settings.feature.chat", Scope: "global", RequiredAction: "matrix:write", Sort: 4, Enabled: true},
		// settings.system — platform governance and self-maintenance.
		{Key: "probes", Label: "Probes", Group: "settings.system.environment", Scope: "project", RequiredAction: "entity:write", Sort: 1, Enabled: true},
		{Key: "permissions", Label: "Roles & Permissions", Group: "settings.system.access", Scope: "global", RequiredAction: "matrix:write", Sort: 2, Enabled: true},
		{Key: "audit", Label: "Audit Log", Group: "settings.system.audit", Scope: "global", RequiredAction: "audit:read", Sort: 3, Enabled: true},
		// Execution governance (2026-12-06): frozen run policies and the live
		// run/event inspection surface. Admin-only through the matrix:write gate.
		{Key: "execgov", Label: "Execution Governance", Group: "settings.system.governance", Scope: "global", RequiredAction: "matrix:write", Sort: 4, Enabled: true},
		// Index maintenance (2026-12-06): product-facing name for the sense loop.
		{Key: "index-maintenance", Label: "Index Maintenance", Group: "settings.system.maintenance", Scope: "global", RequiredAction: "matrix:write", Sort: 5, Enabled: true},
		// dashboard disabled (spec D2): / stays as the home page, just no nav entry. Row kept (legacy main group)
		// so an upgrade rollback is a flip back to enabled.
		{Key: "dashboard", Label: "Dashboard", Group: "main", Scope: "project", RequiredAction: "feature:read", Sort: 1, Enabled: false},
	}
	for i := range menus {
		// Raw upsert on the primary key: GORM's Create path force-substitutes the column default (true) into
		// zero-valued `enabled` fields carrying the default tag, so dashboard's Enabled=false can never be
		// bound through the ORM. A plain ON CONFLICT statement is deterministic here and converges legacy
		// rows (old main/sys_core_settings groups, enabled dashboard) on restart; repeated runs change nothing.
		if err := s.db.Exec(`INSERT INTO sys_rbac_menus ("key", label, "group", scope, required_action, sort, enabled)
			  VALUES (?, ?, ?, ?, ?, ?, ?)
			  ON CONFLICT("key") DO UPDATE SET
			    label = excluded.label, "group" = excluded."group", scope = excluded.scope,
			    required_action = excluded.required_action, sort = excluded.sort, enabled = excluded.enabled`,
			menus[i].Key, menus[i].Label, menus[i].Group, menus[i].Scope, menus[i].RequiredAction, menus[i].Sort, menus[i].Enabled,
		).Error; err != nil {
			return fmt.Errorf("menu registry upsert %s: %w", menus[i].Key, err)
		}
	}
	return nil
}
