// Package model defines all Sentia domain types (PRD section 4: A/B/C/D).
// 所有结构体直接作为 GORM 模型使用（AutoMigrate 建表）。
package model

import (
	"strconv"
	"strings"
	"time"
)

// ---------- C. 组织层 ----------

type User struct {
	ID           int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Email        string    `json:"email" gorm:"uniqueIndex;size:255"`
	Name         string    `json:"name" gorm:"size:255"`
	PasswordHash string    `json:"-" gorm:"size:255"`
	IsAdmin      bool      `json:"is_admin"`
	ActiveGroup  string    `json:"active_group" gorm:"size:64;default:产品"` // chatbot 视角按当前激活组切换
	CreatedAt    time.Time `json:"created_at"`
}

func (User) TableName() string { return "users" }

type Group struct {
	ID   int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Name string `json:"name" gorm:"uniqueIndex;size:64"` // 英文键（i18n 规格 DR3）：product/development/testing/operations/architect
	// Display 中文名（展示层优先；i18n 前存量库为空，前端按 key 字典兜底）
	Display string `json:"display" gorm:"size:64"`
}

// GroupDisplayMap 内置组英文键 → 中文名（i18n 规格 DR3：DB 英文基准，展示层翻译）。
var GroupDisplayMap = map[string]string{
	"product": "产品", "development": "开发", "testing": "测试", "operations": "运维", "architect": "架构",
}

func (Group) TableName() string { return "groups_" }

type UserGroup struct {
	UserID  int64 `json:"user_id" gorm:"primaryKey"`
	GroupID int64 `json:"group_id" gorm:"primaryKey"`
}

func (UserGroup) TableName() string { return "user_groups" }

type Session struct {
	Token     string    `json:"-" gorm:"primaryKey;size:64"`
	UserID    int64     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (Session) TableName() string { return "sessions" }

type Project struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Name        string    `json:"name" gorm:"size:255"`
	Description string    `json:"description" gorm:"type:text"`
	GroupName   string    `json:"group_name" gorm:"size:64"` // 归属组
	StartDate   string    `json:"start_date" gorm:"size:32"`
	EndDate     string    `json:"end_date" gorm:"size:32"`
	CreatedAt   time.Time `json:"created_at"`
}

func (Project) TableName() string { return "projects" }

type ProjectMember struct {
	ProjectID int64  `json:"project_id" gorm:"primaryKey"`
	UserID    int64  `json:"user_id" gorm:"primaryKey"`
	Role      string `json:"role" gorm:"size:64;default:member"` // 项目内角色
	User      User   `json:"user" gorm:"foreignKey:UserID;references:ID"`
}

func (ProjectMember) TableName() string { return "project_members" }

// RoleMatrix 角色 × 动作 授权（A7/C2）。
type RoleMatrixEntry struct {
	Role    string `json:"role" gorm:"primaryKey;size:64"`   // 组名或 admin
	Action  string `json:"action" gorm:"primaryKey;size:64"` // 例如 feature:write
	Allowed bool   `json:"allowed"`
}

func (RoleMatrixEntry) TableName() string { return "role_matrix" }

// ProjectRoleMatrix 项目内角色 × 动作叠加（RBAC v2 规格 §1/DR2）：只放宽不收紧——
// 全局矩阵拒绝、项目叠加允许 → 放行；全局允许恒放行。project_role 取
// project_members.role（owner|maintainer|member）。
type ProjectRoleMatrix struct {
	ProjectRole string `json:"project_role" gorm:"primaryKey;size:64"`
	Action      string `json:"action" gorm:"primaryKey;size:64"`
	Allowed     bool   `json:"allowed"`
}

func (ProjectRoleMatrix) TableName() string { return "project_role_matrix" }

// MenuRegistry 菜单注册表（DR1）：只存展示元数据，**不含 allowed 字段**——
// 可见性纯由 role_matrix（+项目叠加）推导，杜绝双权限源漂移。
type MenuRegistry struct {
	Key            string `json:"key" gorm:"primaryKey;size:64"`
	Label          string `json:"label" gorm:"size:64"`
	Group          string `json:"group" gorm:"size:16"`  // main | settings
	Scope          string `json:"scope" gorm:"size:16"`  // global | project
	RequiredAction string `json:"required_action" gorm:"size:64"`
	Sort           int    `json:"sort"`
	Enabled        bool   `json:"enabled" gorm:"default:true"`
}

func (MenuRegistry) TableName() string { return "menu_registry" }

// ---------- A. 物料层 ----------

type Repo struct {
	ID             int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID      int64     `json:"project_id"`
	ProjectName    string    `json:"project_name" gorm:"-"`
	Name           string    `json:"name" gorm:"size:255"`
	URL            string    `json:"url" gorm:"size:512"`
	LocalPath      string    `json:"local_path" gorm:"size:512"` // 远程克隆后的本地路径；空 = URL 即本地路径
	LastHead       string    `json:"last_head" gorm:"size:64"`   // 上次索引时的 HEAD
	TokenEnc       string    `json:"-" gorm:"size:1024"` // 加密存储
	BranchStrategy string    `json:"branch_strategy" gorm:"size:255"`
	DefaultBranch  string    `json:"default_branch" gorm:"size:128;default:main"`
	Description    string    `json:"description" gorm:"type:text"`
	CreatedAt      time.Time `json:"created_at"`
	FileCount      int       `json:"file_count" gorm:"-"`
	APICount       int       `json:"api_count" gorm:"-"`
	DBCount        int       `json:"db_count" gorm:"-"`
}

func (Repo) TableName() string { return "repos" }

// RepoGroup 是 repo 与 Knot API 分组的关联（ADR 0003：Sentia 自维护关联表，
// 取代「分组名 = repo 名」弱关联——repo 改名不断链，Knot 侧不加宿主字段）。
type RepoGroup struct {
	RepoID  int64 `json:"repo_id" gorm:"primaryKey;autoIncrement:false"`
	GroupID uint  `json:"group_id" gorm:"primaryKey;autoIncrement:false"`
}

func (RepoGroup) TableName() string { return "repo_groups" }

// KBDoc 是感知引擎产出的知识库文档（格式参考 SCV 四件套）。
type KBDoc struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID    int64     `json:"repo_id"`
	Kind      string    `json:"kind" gorm:"size:64"` // README / SUMMARY / ARCHITECTURE / FILE_INDEX
	Content   string    `json:"content" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at"`
}

func (KBDoc) TableName() string { return "kb_docs" }

type RepoFile struct {
	RepoID      int64  `json:"repo_id" gorm:"primaryKey"`
	Path        string `json:"path" gorm:"primaryKey;size:512"`
	Size        int64  `json:"size"`
	ContentHash string `json:"content_hash" gorm:"size:64"`
}

func (RepoFile) TableName() string { return "repo_files" }

// A3 接口实体已下线：数据面由嵌入的 Knot 引擎承载（internal/knotapi，knot_ 前缀表）。
// 旧表 apis 保留为惰性遗留数据，启动时由 knotapi.MigrateLegacyAPIs 迁移到 Knot 表。

// Database 注册（A4）。
type Database struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID    int64     `json:"repo_id"`
	RepoName  string    `json:"repo_name" gorm:"-"`
	Name      string    `json:"name" gorm:"size:255"`
	DBType    string    `json:"db_type" gorm:"size:32"` // sqlite | mysql | postgres
	DSNEnc    string    `json:"-" gorm:"size:1024"`
	CreatedAt time.Time `json:"created_at"`

	LatestSnapshot int `json:"latest_snapshot" gorm:"-"`
}

func (Database) TableName() string { return "databases_" }

// SchemaSnapshot 是某次 DDL 感知的完整 schema 快照。
type SchemaSnapshot struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	DatabaseID int64     `json:"database_id"`
	Version    int       `json:"version"`
	SchemaJSON string    `json:"schema_json" gorm:"type:text"`
	CreatedAt  time.Time `json:"created_at"`
}

func (SchemaSnapshot) TableName() string { return "schema_snapshots" }

// SchemaDiff 两次快照之间的差异（A4 diff，版本化）。
type SchemaDiff struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	DatabaseID  int64     `json:"database_id"`
	FromVersion int       `json:"from_version"`
	ToVersion   int       `json:"to_version"`
	DiffJSON    string    `json:"diff_json" gorm:"type:text"`
	CreatedAt   time.Time `json:"created_at"`
}

func (SchemaDiff) TableName() string { return "schema_diffs" }

// RepoCall 是服务间调用关系（来源：gRPC 同步读 / 消息异步），图谱 CALLS 边的数据源。
type RepoCall struct {
	FromRepoID int64  `json:"from_repo_id" gorm:"primaryKey"`
	ToRepoID   int64  `json:"to_repo_id" gorm:"primaryKey"`
	Kind       string `json:"kind" gorm:"size:16;primaryKey"` // grpc | mq
	Note       string `json:"note" gorm:"type:text"`
}

func (RepoCall) TableName() string { return "repo_calls" }

// RedisKeyDesign 缓存 key 设计（A4，手动录入；设计物料 v2 加 Status/Source，
// 存量行由迁移回填 confirmed/manual）。
type RedisKeyDesign struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID        int64     `json:"repo_id"`
	RepoName      string    `json:"repo_name" gorm:"-"`
	FeatureID     int64     `json:"feature_id"` // 挂到 feature（A4 验收）
	KeyPattern    string    `json:"key_pattern" gorm:"size:255"`
	TTL           string    `json:"ttl" gorm:"size:64"`
	ValueStruct   string    `json:"value_struct" gorm:"type:text"`
	Serialization string    `json:"serialization" gorm:"size:64"`
	Scenario      string    `json:"scenario" gorm:"type:text"`
	Status        string    `json:"status" gorm:"size:16"` // draft | confirmed
	Source        string    `json:"source" gorm:"size:16"` // manual | ai
	CreatedAt     time.Time `json:"created_at"`
}

func (RedisKeyDesign) TableName() string { return "redis_keys" }

// EnumDesign 枚举设计物料（设计物料 v2）：AI 感知产出 draft、人工确认
// confirmed；自然键 (repo_id, code)。
type EnumDesign struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID      int64     `json:"repo_id" gorm:"uniqueIndex:idx_enum_designs_repo_code"`
	ProjectID   int64     `json:"project_id"`
	Name        string    `json:"name" gorm:"size:255"`
	Code        string    `json:"code" gorm:"size:255;uniqueIndex:idx_enum_designs_repo_code"`
	Description string    `json:"description" gorm:"type:text"`
	ValuesJSON  string    `json:"values_json" gorm:"type:text"`
	Status      string    `json:"status" gorm:"size:16"` // draft | confirmed
	Source      string    `json:"source" gorm:"size:16"` // manual | ai
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (EnumDesign) TableName() string { return "enum_designs" }

// DatabaseDesign 库表设计物料（设计物料 v2），TablesJSON 为表结构快照；
// 自然键 (repo_id, name)。
type DatabaseDesign struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID      int64     `json:"repo_id" gorm:"uniqueIndex:idx_database_designs_repo_name"`
	DatabaseID  int64     `json:"database_id"`
	Name        string    `json:"name" gorm:"size:255;uniqueIndex:idx_database_designs_repo_name"`
	Description string    `json:"description" gorm:"type:text"`
	TablesJSON  string    `json:"tables_json" gorm:"type:text"`
	Status      string    `json:"status" gorm:"size:16"` // draft | confirmed
	Source      string    `json:"source" gorm:"size:16"` // manual | ai
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (DatabaseDesign) TableName() string { return "database_designs" }

type TestCase struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	FeatureID     int64     `json:"feature_id"`
	RequirementID int64     `json:"requirement_id"`
	// SystemRequirementID 溯源系统需求分片（物料关联规格 §9.4 e）：B6 有系统
	// 需求的 feature 按分片出用例时与 RequirementID 双填；0 = legacy 条目级用例。
	SystemRequirementID int64     `json:"system_requirement_id"`
	Title               string    `json:"title" gorm:"size:255"`
	Preconditions       string    `json:"preconditions" gorm:"type:text"`
	Steps               string    `json:"steps" gorm:"type:text"`
	Expected            string    `json:"expected" gorm:"type:text"`
	EnvRuntime          string    `json:"env_runtime" gorm:"type:text"` // A11 探测到的可用运行时
	Result              string    `json:"result" gorm:"size:16"`        // pass | fail | ""
	CreatedAt           time.Time `json:"created_at"`

	RequirementTitle        string `json:"requirement_title" gorm:"-"`
	SystemRequirementTitle  string `json:"system_requirement_title" gorm:"-"`
}

func (TestCase) TableName() string { return "test_cases" }

// Template 生成模板（A6），版本化。
type Template struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Name      string    `json:"name" gorm:"size:255"`
	Kind      string    `json:"kind" gorm:"size:32"` // spec | plan | testcase | release
	Content   string    `json:"content" gorm:"type:text"`
	Version   int       `json:"version"`
	IsDefault bool      `json:"is_default"`
	Rollout   int       `json:"rollout" gorm:"default:100"` // 灰度启用比例 0-100；0=停用（A6）
	CreatedAt time.Time `json:"created_at"`
}

func (Template) TableName() string { return "templates" }

// TplPin 模板版本 pin（A6-4：workflow run 指定/回溯"当时用的哪个版本"）。
type TplPin struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
}

// Feature 状态机（A9）：draft → specified → planned → in_test → accepted → released → archived
type Feature struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID   int64     `json:"project_id"`
	ProjectName string    `json:"project_name" gorm:"-"`
	Title       string    `json:"title" gorm:"size:255"`
	Description string    `json:"description" gorm:"type:text"`
	State       string    `json:"state" gorm:"size:32;default:draft"`
	IterationID int64     `json:"iteration_id"`
	CreatedBy   string    `json:"created_by" gorm:"size:255"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	SprintName string `json:"sprint_name" gorm:"-"`
}

func (Feature) TableName() string { return "features" }

// Sprint 周期（A8）。
type Sprint struct {
	ID           int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID    int64  `json:"project_id"`
	Name         string `json:"name" gorm:"size:255"`
	StartDate    string `json:"start_date" gorm:"size:32"`
	EndDate      string `json:"end_date" gorm:"size:32"`
	FeatureCount int    `json:"feature_count" gorm:"-"`
}

func (Sprint) TableName() string { return "sprints" }

type Release struct {
	ID             int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	FeatureID      int64     `json:"feature_id"`
	FeatureTitle   string    `json:"feature_title" gorm:"-"`
	Version        string    `json:"version" gorm:"size:64"`
	ReleaseNote    string    `json:"release_note" gorm:"type:text"`
	RollbackNote   string    `json:"rollback_note" gorm:"type:text"`
	Status         string    `json:"status" gorm:"size:32;default:draft"` // draft | archived
	WebhookStatus  string    `json:"webhook_status" gorm:"size:255"`        // CI webhook 投递状态
	PayloadJSON    string    `json:"payload_json" gorm:"type:text"`
	CreatedAt      time.Time `json:"created_at"`
}

func (Release) TableName() string { return "releases" }

// ProbeResult 环境探测结果（A11），存为环境物料。
type ProbeResult struct {
	ID           int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Kind         string    `json:"kind" gorm:"size:32"` // runtime | toolchain
	Name         string    `json:"name" gorm:"size:64"` // uv | python3 | java
	Path         string    `json:"path" gorm:"size:512"`
	Version      string    `json:"version" gorm:"size:128"`
	DetailJSON   string    `json:"detail" gorm:"type:text"`
	DiscoveredAt time.Time `json:"discovered_at"`
}

func (ProbeResult) TableName() string { return "probes" }

// ---------- B. Workflow 层 ----------

// Requirement 需求条目（B1 产出）。
type Requirement struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	FeatureID   int64     `json:"feature_id"`
	Title       string    `json:"title" gorm:"size:255"`
	Description string    `json:"description" gorm:"type:text"`
	Ambiguity   string    `json:"ambiguity" gorm:"type:text"` // 歧义标注，空为无
	CreatedAt   time.Time `json:"created_at"`

	CaseCount int                `json:"case_count" gorm:"-"`
	Repos     []RequirementRepo  `json:"repos" gorm:"-"`
}

func (Requirement) TableName() string { return "requirements" }

// RequirementRepo 是 B2 的产出：需求条目 ↔ repo 关联 + 推荐理由。
type RequirementRepo struct {
	RequirementID int64  `json:"requirement_id" gorm:"primaryKey"`
	RepoID        int64  `json:"repo_id" gorm:"primaryKey"`
	RepoName      string `json:"repo_name" gorm:"-"`
	Reason        string `json:"reason" gorm:"type:text"`
}

func (RequirementRepo) TableName() string { return "requirement_repos" }

// FeatureRepo 是 PRD(feature) 级声明的微服务范围：本 PRD 涉及哪些 repo
// （物料关联规格 §9.2）。与条目级 requirement_repos 并存：声明只增不减
// （B2 挂靠新 repo 时自动并入），移除需手动全量替换。它是显式声明的一跳
// 关联，不是 requirement_repos 的聚合缓存。
type FeatureRepo struct {
	FeatureID int64 `json:"feature_id" gorm:"primaryKey;autoIncrement:false"`
	RepoID    int64 `json:"repo_id" gorm:"primaryKey;autoIncrement:false"`
}

func (FeatureRepo) TableName() string { return "feature_repos" }

// SystemRequirement 系统需求：业务需求(feature)落到单个微服务(repo)上的需求
// 单元（物料关联规格 §9.3）。溯源可空的 PRD 条目（RequirementID=0 表示无条目
// 对应的技术性需求）；同一 (requirement, repo) 可多条。B4 按它分片生成 spec；
// B6/B7 以它为用例生成与验收粒度（分片为 P1，P0 先落实体与 CRUD）。
type SystemRequirement struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	FeatureID     int64     `json:"feature_id" gorm:"index"`
	RepoID        int64     `json:"repo_id"`
	RequirementID int64     `json:"requirement_id"` // 溯源 PRD 条目，0=无
	Title         string    `json:"title" gorm:"size:255"`
	Description   string    `json:"description" gorm:"type:text"`
	SortOrder     int       `json:"sort_order"`
	CreatedBy     string    `json:"created_by" gorm:"size:255"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	RepoName         string `json:"repo_name" gorm:"-"`
	RequirementTitle string `json:"requirement_title" gorm:"-"`
}

func (SystemRequirement) TableName() string { return "system_requirements" }

type WorkflowRun struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	FeatureID   int64     `json:"feature_id"`
	FeatureName string    `json:"feature_name" gorm:"-"`
	Status      string    `json:"status" gorm:"size:32;default:running"` // running | waiting_gate | paused | failed | done | rejected
	CurrentNode string    `json:"current_node" gorm:"size:8;default:B1"`
	BranchOf    int64     `json:"branch_of"` // 从某 gate 分叉：父 run id，0 为主干
	CreatedBy   string    `json:"created_by" gorm:"size:255"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// TemplateVersions 是 run 创建时冻结的各 kind 模板版本 pin（A6-4，JSON
	// {kind:{name,version}}，如 {"spec":{"name":"spec-默认","version":2}}）。
	// 空 = 未记录（老数据，生成时回退当前默认模板）。分支 run 继承父 run 的 pin。
	TemplateVersions string `json:"template_versions" gorm:"type:text;column:template_versions"`
}

func (WorkflowRun) TableName() string { return "workflow_runs" }

type WorkflowNode struct {
	RunID        int64     `json:"run_id" gorm:"primaryKey"`
	NodeID       string    `json:"node_id" gorm:"primaryKey;size:8"` // B1..B8
	Step         int       `json:"step"`
	Title        string    `json:"title" gorm:"size:255"`
	Status       string    `json:"status" gorm:"size:32;default:pending"` // pending | running | waiting_gate | done | failed | rejected
	InputJSON    string    `json:"input_json" gorm:"type:text"`
	OutputJSON   string    `json:"output_json" gorm:"type:text"`
	SnapshotVer  int       `json:"snapshot_version" gorm:"column:snapshot_version"`
	GateRole     string    `json:"gate_role" gorm:"size:64"`
	GateComment  string    `json:"gate_comment" gorm:"type:text"`
	// RejectTarget 驳回目标步（如 B6），空=重跑本节点；B4 分片驳回用扩展编码
	//（"B4:SR123"，§9.4 c），旧编码（纯节点）保持兼容。
	RejectTarget string    `json:"reject_target" gorm:"size:32"`
	Error        string    `json:"error" gorm:"type:text"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (WorkflowNode) TableName() string { return "workflow_nodes" }

// GateDecision 确认 / 驳回。
type GateDecision struct {
	RunID   int64  `json:"run_id"`
	NodeID  string `json:"node_id"`
	Approve bool   `json:"approve"`
	Comment string `json:"comment"` // 驳回必填
}

// ---------- D. Chatbot ----------

type ChatSession struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID        int64     `json:"user_id"`
	Title         string    `json:"title" gorm:"size:255"`
	LastMessageID int64     `json:"last_message_id"`
	Summary       string    `json:"summary" gorm:"type:text"`
	CreatedAt     time.Time `json:"created_at"`
}

func (ChatSession) TableName() string { return "chat_sessions" }

type ChatMessage struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	SessionID int64     `json:"session_id"`
	Role      string    `json:"role" gorm:"size:16"` // user | assistant
	Content   string    `json:"content" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at"`
}

func (ChatMessage) TableName() string { return "chat_messages" }

// VecChunk 是 RAG 索引块（D1）。向量存于 vec0 虚表 vec_chunks_vec。
type VecChunk struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	EntityType  string    `json:"entity_type" gorm:"size:32;index:idx_vec_entity,priority:1"`
	EntityID    int64     `json:"entity_id" gorm:"index:idx_vec_entity,priority:2"`
	Title       string    `json:"title" gorm:"size:255"`
	ChunkText   string    `json:"chunk_text" gorm:"type:text"`
	AllowedRoles string   `json:"allowed_roles" gorm:"type:text"` // JSON 数组，空 = 全员可见
	CreatedAt   time.Time `json:"created_at"`
}

func (VecChunk) TableName() string { return "vec_chunks" }

// Citation 物料引用（D3）。
type Citation struct {
	EntityType string `json:"entity_type"`
	EntityID   int64  `json:"entity_id"`
	Title      string `json:"title"`
	Excerpt    string `json:"excerpt"`
}

// AuditLog 全量操作日志，append-only。
type AuditLog struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Ts         time.Time `json:"ts"`
	UserID     int64     `json:"user_id"`
	UserName   string    `json:"user_name" gorm:"size:255"`
	Action     string    `json:"action" gorm:"size:128;index"`
	EntityType string    `json:"entity_type" gorm:"size:64;index:idx_audit_ent,priority:1"`
	EntityID   int64     `json:"entity_id" gorm:"index:idx_audit_ent,priority:2"`
	Detail     string    `json:"detail" gorm:"type:text"`
}

func (AuditLog) TableName() string { return "audit_logs" }

// ---------- 常量 ----------

// FeatureStates 合法状态序列。implementing 为 agent 执行层新增（SPEC-AE），
// 可被跳过：人工流程 planned 可直达 in_test。
var FeatureStates = []string{"draft", "specified", "planned", "implementing", "in_test", "accepted", "released", "archived"}

// CanTransition 校验状态机前进（A9：只能沿状态机前进）。
// 基于 FeatureStates 下标比较：idx(from) < idx(to) 即合法，未知状态非法。
func CanTransition(from, to string) bool {
	fi, tj := stateIndex(from), stateIndex(to)
	return fi >= 0 && tj > fi
}

// stateIndex 返回状态在 FeatureStates 中的下标，未知返回 -1。
func stateIndex(s string) int {
	for i, v := range FeatureStates {
		if v == s {
			return i
		}
	}
	return -1
}

// NextState 返回 from 的下一状态。
func NextState(from string) string {
	for i, s := range FeatureStates {
		if s == from && i+1 < len(FeatureStates) {
			return FeatureStates[i+1]
		}
	}
	return from
}

// BuiltinGroups 五个内置组（C4）。
var BuiltinGroups = []string{"product", "development", "testing", "operations", "architect"}

// WorkflowStepDef 主 workflow 八步定义（B1–B8）。
type WorkflowStepDef struct {
	NodeID   string
	Step     int
	Title    string
	GateRole string
}

var WorkflowSteps = []WorkflowStepDef{
	{"B1", 1, "上传产品文档", "product"},
	{"B2", 2, "挂靠微服务", "development"},
	{"B3", 3, "探索", "development"},
	{"B4", 4, "生成 spec", "architect"},
	{"B5", 5, "生成 plan", "development"},
	{"B6", 6, "生成测试用例", "testing"},
	{"B7", 7, "验收", "product"},
	{"B8", 8, "发布文档填写", "operations"},
}

// NodeAdvancesState 记录每个 gate 通过后 feature 推进到的状态。
var NodeAdvancesState = map[string]string{
	"B4": "specified",
	"B5": "planned",
	"B6": "in_test",
	"B7": "accepted",
	"B8": "released",
}

// ParseRejectTarget 解析驳回目标编码（物料关联规格 §9.4 c）：纯节点（"B6"，
// 旧编码）或节点 + 分片焦点（"B4:SR123"，B4 驳回指定系统需求重跑）。
// 返回节点 ID 与系统需求 ID（0 = 无分片焦点）；无法解析分片后缀时按纯节点处理。
func ParseRejectTarget(target string) (nodeID string, systemRequirementID int64) {
	node, rest, ok := strings.Cut(strings.TrimSpace(strings.ToUpper(target)), ":")
	if !ok {
		return node, 0
	}
	rest = strings.TrimSpace(rest)
	if id, err := strconv.ParseInt(strings.TrimPrefix(rest, "SR"), 10, 64); err == nil && id > 0 {
		return node, id
	}
	return node, 0
}

// ---------- E. Agent 执行层（SPEC-AE） ----------

// AgentPipeline 一次 agent 执行流水线：spec/plan/plugin 快照冻结 + 执行状态。
type AgentPipeline struct {
	ID                               int64     `json:"id" gorm:"primaryKey"`
	FeatureID                        int64     `json:"feature_id"`
	RepoID                           int64     `json:"repo_id"`
	// SystemRequirementID 引用的系统需求分片（物料关联规格 §9.4 g）：SpecVersion/
	// SpecSnapshot 指向该分片的冻结 spec（派发时校验 RepoID == 分片 RepoID）；
	// 0 = legacy feature 级全量 spec（无系统需求的老 feature）。
	SystemRequirementID              int64     `json:"system_requirement_id"`
	SpecVersion                      int       `json:"spec_version"`
	SpecSnapshot                     string    `json:"spec_snapshot" gorm:"type:text"`   // 冻结 spec 全文
	PlanSnapshot                     string    `json:"plan_snapshot" gorm:"type:text"`   // 冻结 plan 全文
	PluginSnapshot                   string    `json:"plugin_snapshot" gorm:"type:text"` // JSON:[{name,rev,path}]
	BaseBranch                       string    `json:"base_branch"`
	BranchName                       string    `json:"branch_name"` // sentia/feature-{fid}-{ts}
	Executor                         string    `json:"executor"`    // "claude"
	RepoHead                         string    `json:"repo_head"`   // 下发时 HEAD
	SessionID                        string    `json:"session_id"`  // CLI 会话,pause/resume 用
	Status                           string    `json:"status"`      // queued|dispatching|coding|testing|reporting|waiting_review|success|failed|paused|cancelled|rejected
	Stage                            string    `json:"stage"`       // dispatching|coding|testing|reporting|""(终态)
	Error                            string    `json:"error" gorm:"type:text"`
	ReviewComment                    string    `json:"review_comment" gorm:"type:text"`
	ReviewBy                         string    `json:"review_by"`
	TestReport                       string    `json:"test_report" gorm:"type:text"` // JSON:TestReport
	DiffStat                         string    `json:"diff_stat" gorm:"type:text"`   // JSON:[{path,add,del}]
	Pushed                           bool      `json:"pushed"`
	BudgetUSD                        float64   `json:"budget_usd"`
	CreatedBy                        string    `json:"created_by"`
	HeartbeatAt                      time.Time `json:"heartbeat_at"`
	CreatedAt                        time.Time `json:"created_at"`
	StartedAt                        time.Time `json:"started_at"`
	FinishedAt                       time.Time `json:"finished_at"`
	// RepoName 是列表/详情展示用的计算列（活 JOIN repos.name，rename 后即时更新），
	// 不落库。
	RepoName string `json:"repo_name" gorm:"-"`
}

func (AgentPipeline) TableName() string { return "agent_pipelines" }

// AgentPipelineTask 多 repo 预留,P0 一管道一任务;P1（§9.4 g）起 SystemRequirementID
// 与系统需求一一对应，预留字段直接启用（沿用流水线分片引用）。
type AgentPipelineTask struct {
	ID                  int64  `json:"id" gorm:"primaryKey"`
	PipelineID          int64  `json:"pipeline_id"`
	RepoID              int64  `json:"repo_id"`
	SystemRequirementID int64  `json:"system_requirement_id"`
	BranchName          string `json:"branch_name"`
	DispatchStatus      string `json:"dispatch_status"` // pending|done|failed
}

func (AgentPipelineTask) TableName() string { return "agent_pipeline_tasks" }

// AgentPipelineEvent 流水线事件流（dispatch|agent|plugin|test|system 频道），seq 管道内唯一。
type AgentPipelineEvent struct {
	ID         int64     `json:"-" gorm:"primaryKey"`
	PipelineID int64     `json:"pipeline_id" gorm:"uniqueIndex:idx_pipeline_seq,priority:1"`
	Seq        int64     `json:"seq" gorm:"uniqueIndex:idx_pipeline_seq,priority:2"`
	Channel    string    `json:"channel"`                  // dispatch|agent|plugin|test|system
	Payload    string    `json:"payload" gorm:"type:text"` // JSON:{text:..., data:...}
	CreatedAt  time.Time `json:"created_at"`
}

func (AgentPipelineEvent) TableName() string { return "agent_pipeline_events" }

// PluginRegistry 插件市场/git 注册表条目。
type PluginRegistry struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	Name      string    `json:"name"`
	GitURL    string    `json:"git_url"`
	AddedBy   string    `json:"added_by"`
	CreatedAt time.Time `json:"created_at"`
}

func (PluginRegistry) TableName() string { return "plugin_registries" }

// PluginItem 已安装插件：来源 market|git|local，rev 为 pin 的 commit。
type PluginItem struct {
	ID                   int64  `json:"id" gorm:"primaryKey"`
	Name                 string `json:"name"`
	RegistryID           int64  `json:"registry_id"` // 0=本地
	SourceType           string `json:"source_type"` // market|git|local
	Version              string `json:"version"`
	Rev                  string `json:"rev"` // pin 的 commit
	Enabled              bool   `json:"enabled"`
	InstalledBy          string `json:"installed_by"`
	OriginRunID          int64  `json:"origin_run_id"` // 0=管理员安装
	// GitURL 运行时字段(不落库、不序列化):market/git 项为调用方解析出的
	// 仓库 URL;local 项为本地插件目录路径。由 T7 runner/T9 handler 在调用
	// 物化函数前填充,物化函数自身不查库。
	GitURL               string `json:"-" gorm:"-"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

func (PluginItem) TableName() string { return "plugin_items" }

// ---------- F. AI 感知层（2026-11-11 规格 Task 8+） ----------

// PerceptionTask 一次 AI 感知任务：独立于 agent_pipelines 的轻量队列
// （互不触碰——感知是物料生产侧，流水线是代码执行侧）。Kinds 为逗号连接的
// 感知类型（enum,database,redis_key）；Result 成功时记摘要 JSON、失败时记
// 错误信息。防重入：同 repo 存在 queued/running 行时拒绝再入队（409）。
type PerceptionTask struct {
	ID         int64     `json:"id" gorm:"primaryKey"`
	RepoID     int64     `json:"repo_id"`
	Kinds      string    `json:"kinds"`                   // 逗号连接：enum,database,redis_key
	Status     string    `json:"status"`                  // queued|running|done|failed
	Result     string    `json:"result" gorm:"type:text"` // 成功摘要 JSON / 失败错误信息
	CreatedAt  time.Time `json:"created_at"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
}

func (PerceptionTask) TableName() string { return "perception_tasks" }
