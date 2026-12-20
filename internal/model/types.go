// Package model defines all Sentia domain types (PRD section 4: A/B/C/D).
// All structs double directly as GORM models (AutoMigrate creates the tables).
package model

import (
	"strconv"
	"strings"
	"time"
)

// ---------- C. Organization layer ----------

type User struct {
	ID              int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Email           string    `json:"email" gorm:"uniqueIndex;size:255"`
	Name            string    `json:"name" gorm:"size:255"`
	PasswordHash    string    `json:"-" gorm:"size:255"`
	IsAdmin         bool      `json:"is_admin"`
	CredentialState string    `json:"credential_state" gorm:"size:16;default:normal"` // credential lifecycle: init / normal (disabled reserved, see constants)
	InitialPassword string    `json:"-" gorm:"size:255"`                              // plaintext stash for hand-off display only; never serialized, never used for auth (onboarding spec §5.3)
	ActiveGroup     string    `json:"active_group" gorm:"size:64;default:product"`    // the chatbot persona switches on the currently active group
	CreatedAt       time.Time `json:"created_at"`
}

func (User) TableName() string { return TableSysAuthUsers }

// Credential lifecycle states (member onboarding spec §5.4). CredentialStateDisabled
// is a P2 placeholder: no disabling behavior exists in P0/P1.
const (
	CredentialStateInit     = "init"   // initial password pending self-reset by the member
	CredentialStateNormal   = "normal" // credentials owned by the user themselves
	CredentialStateDisabled = "disabled"
)

type Group struct {
	ID   int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Name string `json:"name" gorm:"uniqueIndex;size:64"` // English key (i18n spec DR3): product/development/testing/operations/architect
	// Display: localized display name (presentation layer prefers it; pre-i18n databases leave it empty and the frontend falls back to a key dictionary)
	Display string `json:"display" gorm:"size:64"`
}

// GroupDisplayMap: built-in group English key -> localized name (i18n spec DR3: English baseline in the DB, translation at the presentation layer).
var GroupDisplayMap = map[string]string{
	"product": "产品", "development": "开发", "testing": "测试", "operations": "运维", "architect": "架构",
	// project_admin (sidebar IA spec §3/D4): owns the materials domain (material:write) — projects/repos/databases.
	// English display per the DB-English-baseline rule; the zh label (project admin) comes from the frontend dictionary (Task S4).
	"project_admin": "Project Admin",
}

func (Group) TableName() string { return TableSysRbacGroups }

type UserGroup struct {
	UserID  int64 `json:"user_id" gorm:"primaryKey"`
	GroupID int64 `json:"group_id" gorm:"primaryKey"`
}

func (UserGroup) TableName() string { return TableSysRbacUserGroups }

// OrgNode types (org-chart spec 2026-11-20): departments are ou-like containers,
// groups are groupOfNames-like people groupings — both are tree nodes.
const (
	OrgNodeTypeDepartment = "department"
	OrgNodeTypeGroup      = "group"
)

// OrgMaxDepth caps the org-tree height (application-level check; SQLite has no
// recursive constraint, and the single-writer model makes check-inside-transaction atomic).
const OrgMaxDepth = 10

// OrgNode: one node of the org-structure tree (settings → org management). LDAP-shaped by
// design (2026-11-20 ruling) but stored locally: Name follows RDN semantics (unique among
// siblings via the (parent_id, name) index), Source/ExternalID carry sync provenance for a
// future external LDAP connector ("" Source = locally created; synced nodes upsert on
// (source, external_id)). Strictly orthogonal to the RBAC groups_ table above — org
// structure never feeds GroupsOf/role_matrix.
type OrgNode struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	ParentID   int64     `json:"parent_id" gorm:"uniqueIndex:idx_org_nodes_parent_name,priority:1;index"` // 0 = root sentinel (never NULL so the sibling-name index stays effective for roots)
	Name       string    `json:"name" gorm:"size:128;uniqueIndex:idx_org_nodes_parent_name,priority:2"`
	Type       string    `json:"type" gorm:"size:16;default:department"` // OrgNodeType* constants
	Source     string    `json:"source" gorm:"size:255"`                 // e.g. "ldap://host" when synced
	ExternalID string    `json:"external_id" gorm:"size:512"`            // source-side DN when synced
	GateRole   string    `json:"gate_role" gorm:"size:32;default:''"`    // department nodes may own one gate role
	ProjectIDs string    `json:"project_ids" gorm:"type:text"`           // comma-separated project ids for department scope
	Sort       int       `json:"sort"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (OrgNode) TableName() string { return TableSysOrgNodes }

// UserOrgNode: the membership edge — one user may hold many identities across nodes
// (multi-identity by design, capped in the store layer). IsLead marks the administrative
// lead of that node; multiple leads per node are allowed. Analogue of a LDAP groupOfNames
// member entry plus a custom operational attribute for the lead flag. Never read by the
// RBAC paths (ProjectMember.LeadGroup stays the only source of project-level leads).
type UserOrgNode struct {
	UserID    int64     `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	NodeID    int64     `json:"node_id" gorm:"primaryKey;autoIncrement:false;index"`
	IsLead    bool      `json:"is_lead"`
	CreatedAt time.Time `json:"created_at"`
}

func (UserOrgNode) TableName() string { return TableSysOrgMembers }

type Session struct {
	Token     string    `json:"-" gorm:"primaryKey;size:64"`
	UserID    int64     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (Session) TableName() string { return TableSysAuthSessions }

// AuthToken is the server-side record of a live JWT. The token itself is never
// stored: JTI identifies it and TokenHash (SHA-256 of the raw token) binds the
// record to exactly one signed string. Revocation deletes the row.
type AuthToken struct {
	JTI       string    `json:"jti" gorm:"primaryKey;size:64"`
	TokenHash string    `json:"token_hash" gorm:"size:64;not null"`
	UserID    int64     `json:"user_id" gorm:"index"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at" gorm:"index"`
}

func (AuthToken) TableName() string { return TableSysAuthTokens }

type Project struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Key         string    `json:"key" gorm:"size:16;not null;default:''"` // human key P0001… (internal/keys)
	Name        string    `json:"name" gorm:"size:255"`
	Description string    `json:"description" gorm:"type:text"`
	GroupName   string    `json:"group_name" gorm:"size:64"` // owning group
	StartDate   string    `json:"start_date" gorm:"size:32"`
	EndDate     string    `json:"end_date" gorm:"size:32"`
	CreatedAt   time.Time `json:"created_at"`

	// Per-viewer membership annotations (not persisted; the projects list fills them
	// from the current user's membership rows — the frontend gates the per-project
	// edit/lead affordances on them, 2026-11-20 project-owner ruling).
	MyRole string `json:"my_role" gorm:"-"`
	MyLead string `json:"my_lead" gorm:"-"`
}

func (Project) TableName() string { return TableAppOrgProjects }

type ProjectMember struct {
	ProjectID int64  `json:"project_id" gorm:"primaryKey"`
	UserID    int64  `json:"user_id" gorm:"primaryKey"`
	Role      string `json:"role" gorm:"size:64;default:member"` // role within the project
	// LeadGroup: per-project function leadership designation (project-owner ruling
	// 2026-11-20) — which functional group this member leads in THIS project
	// (product|development|testing|operations; "" = not a lead). A non-empty value
	// grants the implicit "lead" overlay role (e.g. template:write) in this project.
	LeadGroup string `json:"lead_group" gorm:"size:32;not null;default:''"`
	User      User   `json:"user" gorm:"foreignKey:UserID;references:ID"`
}

func (ProjectMember) TableName() string { return TableAppOrgProjectMembers }

// RoleMatrix: role x action authorization (A7/C2).
type RoleMatrixEntry struct {
	Role    string `json:"role" gorm:"primaryKey;size:64"`   // group name or admin
	Action  string `json:"action" gorm:"primaryKey;size:64"` // e.g. feature:write
	Allowed bool   `json:"allowed"`
}

func (RoleMatrixEntry) TableName() string { return TableSysRbacMatrix }

// ProjectRoleMatrix: in-project role x action overlay (RBAC v2 spec §1/DR2): widen-only —
// global matrix denies, project overlay allows -> pass; global allow always passes. project_role takes
// project_members.role (owner|maintainer|member).
type ProjectRoleMatrix struct {
	ProjectRole string `json:"project_role" gorm:"primaryKey;size:64"`
	Action      string `json:"action" gorm:"primaryKey;size:64"`
	Allowed     bool   `json:"allowed"`
}

func (ProjectRoleMatrix) TableName() string { return TableSysRbacProjectMatrix }

// MenuRegistry: menu registry (DR1) — presentation metadata only, **no allowed field**:
// visibility derives purely from sys_rbac_matrix (+ project overlay), eliminating dual permission sources that could drift.
type MenuRegistry struct {
	Key   string `json:"key" gorm:"primaryKey;size:64"`
	Label string `json:"label" gorm:"size:64"`
	// Group value domain (sidebar IA spec §2/§3 + settings general tab spec 2026-11-13):
	// main.flow | main.design | main.kb | main.materials | settings.general | settings.ai | settings.env,
	// plus legacy main | settings kept working (dashboard stays main). SQLite ignores VARCHAR sizes entirely — the
	// longest new value settings.general (15 chars) fits the old width too, so widening size:16→32 is documentation
	// for other dialects and requires no SQLite data migration; only the value domain governs.
	Group          string `json:"group" gorm:"size:32"`
	Scope          string `json:"scope" gorm:"size:16"` // global | project
	RequiredAction string `json:"required_action" gorm:"size:64"`
	Sort           int    `json:"sort"`
	Enabled        bool   `json:"enabled" gorm:"default:true"`
}

func (MenuRegistry) TableName() string { return TableSysRbacMenus }

// MenuVisibility: deny-only menu-visibility overlay (sidebar IA spec §12/D11) — a row exists only when an
// admin has explicitly hidden a menu for a role; absence inherits the derived (matrix) visibility. It is a
// separate table on purpose (RBAC v2 DR1 red-line: MenuRegistry carries no allowed/hidden field) and is
// consulted only by VisibleMenus, so an empty table is 100% behavior-compatible with the pre-overlay build.
type MenuVisibility struct {
	Role      string    `json:"role" gorm:"primaryKey;size:64"`     // groups_.name value (matrix role universe)
	MenuKey   string    `json:"menu_key" gorm:"primaryKey;size:64"` // menu_registry.key
	Hidden    bool      `json:"hidden"`                             // deny-only: rows are meaningfully written with true only
	UpdatedAt time.Time `json:"updated_at"`
}

func (MenuVisibility) TableName() string { return TableSysRbacMenuVisibility }

// RoleMenuVisible: derived (pre-overlay) visibility of one menu for a standalone role — the GET
// /menu-visibility payload cell consumed by the Org.vue checkbox matrix for its three-state semantics.
type RoleMenuVisible struct {
	Role    string `json:"role"`
	MenuKey string `json:"menu_key"`
	Visible bool   `json:"visible"`
}

// ---------- A. Material layer ----------

type Repo struct {
	ID             int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Key            string    `json:"key" gorm:"size:16;not null;default:''"` // human key RP0001… (internal/keys)
	ProjectID      int64     `json:"project_id"`
	ProjectName    string    `json:"project_name" gorm:"-"`
	Name           string    `json:"name" gorm:"size:255"`
	URL            string    `json:"url" gorm:"size:512"`
	LocalPath      string    `json:"local_path" gorm:"size:512"` // local path after cloning a remote; empty = the URL itself is a local path
	LastHead       string    `json:"last_head" gorm:"size:64"`   // HEAD at the last index time
	TokenEnc       string    `json:"-" gorm:"size:1024"`         // stored encrypted
	BranchStrategy string    `json:"branch_strategy" gorm:"size:255"`
	DefaultBranch  string    `json:"default_branch" gorm:"size:128;default:main"`
	Description    string    `json:"description" gorm:"type:text"`
	CreatedAt      time.Time `json:"created_at"`
	// UpdatedAt backs the fixed updated_at DESC ordering of the paginated
	// /repos list (scale-readiness spec D1). Rows predating the column
	// migrate as NULL and sort last (SQLite NULLs are smallest under DESC;
	// id DESC is the tiebreak), so legacy data stays stable.
	UpdatedAt time.Time `json:"updated_at"`
	FileCount int       `json:"file_count" gorm:"-"`
	APICount  int       `json:"api_count" gorm:"-"`
	DBCount   int       `json:"db_count" gorm:"-"`
	// StructureStatus is the D-2 list-field state (scan-frontend spec 1.4):
	// unavailable|none|fresh|stale, filled per row by handleRepos from disk
	// and the engine probe — same non-persisted pattern as the counts above.
	StructureStatus string `json:"structure_status,omitempty" gorm:"-"`
}

func (Repo) TableName() string { return TableAppMaterialRepos }

// RepoGroup associates a repo with a Knot API group (ADR 0003: a Sentia-maintained association table
// replacing the "group name = repo name" weak link — repo renames never break the link; no host fields added on the Knot side).
type RepoGroup struct {
	RepoID  int64 `json:"repo_id" gorm:"primaryKey;autoIncrement:false"`
	GroupID uint  `json:"group_id" gorm:"primaryKey;autoIncrement:false"`
}

func (RepoGroup) TableName() string { return TableAppMaterialRepoGroups }

// KBDoc is a knowledge-base document produced by the perception engine (format follows the SCV four-piece set).
type KBDoc struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID    int64     `json:"repo_id"`
	Kind      string    `json:"kind" gorm:"size:64"` // README / SUMMARY / ARCHITECTURE / FILE_INDEX
	Content   string    `json:"content" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at"`
}

func (KBDoc) TableName() string { return TableAppKbDocs }

type RepoFile struct {
	RepoID      int64  `json:"repo_id" gorm:"primaryKey"`
	Path        string `json:"path" gorm:"primaryKey;size:512"`
	Size        int64  `json:"size"`
	ContentHash string `json:"content_hash" gorm:"size:64"`
}

func (RepoFile) TableName() string { return TableAppMaterialRepoFiles }

// A3 API entities are retired: the data plane is carried by the embedded Knot engine (internal/knotapi, knot_-prefixed tables).
// The old apis table remains as dormant legacy data, migrated into Knot tables at startup by knotapi.MigrateLegacyAPIs.

// Database registration (A4).
type Database struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Key       string    `json:"key" gorm:"size:16;not null;default:''"` // human key DB0001… (internal/keys)
	RepoID    int64     `json:"repo_id"`
	RepoName  string    `json:"repo_name" gorm:"-"`
	Name      string    `json:"name" gorm:"size:255"`
	DBType    string    `json:"db_type" gorm:"size:32"` // sqlite | mysql | postgres
	DSNEnc    string    `json:"-" gorm:"size:1024"`
	CreatedAt time.Time `json:"created_at"`

	LatestSnapshot int `json:"latest_snapshot" gorm:"-"`
}

func (Database) TableName() string { return TableAppMaterialDatabases }

// SchemaSnapshot is the complete schema snapshot of one DDL perception.
type SchemaSnapshot struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	DatabaseID int64     `json:"database_id"`
	Version    int       `json:"version"`
	SchemaJSON string    `json:"schema_json" gorm:"type:text"`
	CreatedAt  time.Time `json:"created_at"`
}

func (SchemaSnapshot) TableName() string { return TableAppMaterialSchemaSnapshots }

// SchemaDiff is the difference between two snapshots (A4 diff, versioned).
type SchemaDiff struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	DatabaseID  int64     `json:"database_id"`
	FromVersion int       `json:"from_version"`
	ToVersion   int       `json:"to_version"`
	DiffJSON    string    `json:"diff_json" gorm:"type:text"`
	CreatedAt   time.Time `json:"created_at"`
}

func (SchemaDiff) TableName() string { return TableAppMaterialSchemaDiffs }

// RepoCall is an inter-service call relation (sources: gRPC sync reads / messaging async) — data source of the graph CALLS edges.
type RepoCall struct {
	FromRepoID int64  `json:"from_repo_id" gorm:"primaryKey"`
	ToRepoID   int64  `json:"to_repo_id" gorm:"primaryKey"`
	Kind       string `json:"kind" gorm:"size:16;primaryKey"` // grpc | mq
	Note       string `json:"note" gorm:"type:text"`
}

func (RepoCall) TableName() string { return TableAppMaterialRepoCalls }

// RedisKeyDesign: cache key design (A4, manual entry; design materials v2 add Status/Source,
// legacy rows backfilled to confirmed/manual by migration).
type RedisKeyDesign struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID        int64     `json:"repo_id"`
	RepoName      string    `json:"repo_name" gorm:"-"`
	FeatureID     int64     `json:"feature_id"` // attached to a feature (A4 acceptance)
	KeyPattern    string    `json:"key_pattern" gorm:"size:255"`
	TTL           string    `json:"ttl" gorm:"size:64"`
	ValueStruct   string    `json:"value_struct" gorm:"type:text"`
	Serialization string    `json:"serialization" gorm:"size:64"`
	Scenario      string    `json:"scenario" gorm:"type:text"`
	Status        string    `json:"status" gorm:"size:16"` // draft | confirmed
	Source        string    `json:"source" gorm:"size:16"` // manual | ai
	CreatedAt     time.Time `json:"created_at"`
}

func (RedisKeyDesign) TableName() string { return TableAppDesignRedisKeys }

// EnumDesign: enum design material (design materials v2) — AI perception produces drafts, humans confirm
// them to confirmed; natural key (repo_id, code).
type EnumDesign struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID      int64     `json:"repo_id" gorm:"index:idx_enum_designs_repo_code"`
	ProjectID   int64     `json:"project_id"`
	Name        string    `json:"name" gorm:"size:255"`
	Code        string    `json:"code" gorm:"size:255;index:idx_enum_designs_repo_code"`
	Description string    `json:"description" gorm:"type:text"`
	ValuesJSON  string    `json:"values_json" gorm:"type:text"`
	Status      string    `json:"status" gorm:"size:16"` // draft | confirmed
	Source      string    `json:"source" gorm:"size:16"` // manual | ai
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (EnumDesign) TableName() string { return TableAppDesignEnums }

// DatabaseDesign: table-design material (design materials v2), TablesJSON holds the schema snapshot;
// natural key (repo_id, name). DDLSQL is the human-authored SQL DDL shown/edited on the detail page
// (empty until a human writes it; the UI seeds it from TablesJSON on first open).
type DatabaseDesign struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RepoID      int64     `json:"repo_id" gorm:"index:idx_database_designs_repo_name"`
	DatabaseID  int64     `json:"database_id"`
	Name        string    `json:"name" gorm:"size:255;index:idx_database_designs_repo_name"`
	Description string    `json:"description" gorm:"type:text"`
	TablesJSON  string    `json:"tables_json" gorm:"type:text"`
	DDLSQL      string    `json:"ddl_sql" gorm:"column:ddl_sql;type:text"`
	Status      string    `json:"status" gorm:"size:16"` // draft | confirmed | rejected | deprecated (legacy projection)
	Source      string    `json:"source" gorm:"size:16"` // manual | ai
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (DatabaseDesign) TableName() string { return TableAppDesignTables }

// DesignRegistry: one row per design across all four kinds (api / cache / enum / db). It owns the
// stable human-facing DesignID (DS0001...) and the product-level lifecycle status, so even designs
// stored in third-party Knot tables get their own identity and status. Status is the source of
// truth; the three legacy design tables keep a projected literal for graph/perception semantics.
type DesignRegistry struct {
	ID       int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	DesignID string `json:"design_id" gorm:"size:16;uniqueIndex"`
	Kind     string `json:"kind" gorm:"size:16;uniqueIndex:idx_design_registry_kind_ref"`
	RefID    int64  `json:"ref_id" gorm:"uniqueIndex:idx_design_registry_kind_ref"`
	Status   string `json:"status" gorm:"size:24"`
	Source   string `json:"source" gorm:"size:16"`
	// Version and IsCurrent are the design version-chain projection. Version 0 means the row
	// predates versioning and has not been backfilled yet; IsCurrent marks the design's live
	// version. Legacy versions keep their status and simply become non-current.
	Version   int       `json:"version" gorm:"not null;default:0"`
	IsCurrent bool      `json:"is_current" gorm:"not null;default:0"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (DesignRegistry) TableName() string { return TableAppDesignRegistry }

// DesignVersion is one row in a design's version chain. DesignID is the chain's identity (the
// DS#### key of the first version). RefID points at the content row in the kind's source table.
// Status is the closed three-state lifecycle (draft / in_review / confirmed); outdated versions
// are marked by IsCurrent=false, never by a deprecated status.
type DesignVersion struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	DesignID  string    `json:"design_id" gorm:"size:16;uniqueIndex:idx_design_versions_chain"`
	Kind      string    `json:"kind" gorm:"size:16"`
	Version   int       `json:"version" gorm:"uniqueIndex:idx_design_versions_chain"`
	RefID     int64     `json:"ref_id"`
	Status    string    `json:"status" gorm:"size:24"`
	Source    string    `json:"source" gorm:"size:16"`
	IsCurrent bool      `json:"is_current" gorm:"not null;default:0"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (DesignVersion) TableName() string { return TableAppDesignVersions }

type TestCase struct {
	ID            int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Key           string `json:"key" gorm:"size:16;not null;default:''"` // human key TC0001… (internal/keys)
	FeatureID     int64  `json:"feature_id"`
	RequirementID int64  `json:"requirement_id"`
	// SystemRequirementID traces the system-requirement shard (material-linkage spec §9.4 e): filled together with
	// RequirementID when a B6 feature with system requirements emits cases per shard; 0 = legacy item-level case.
	SystemRequirementID int64     `json:"system_requirement_id"`
	Title               string    `json:"title" gorm:"size:255"`
	Preconditions       string    `json:"preconditions" gorm:"type:text"`
	Steps               string    `json:"steps" gorm:"type:text"`
	Expected            string    `json:"expected" gorm:"type:text"`
	EnvRuntime          string    `json:"env_runtime" gorm:"type:text"` // available runtimes detected by A11 probing
	Result              string    `json:"result" gorm:"size:16"`        // pass | fail | ""
	CreatedAt           time.Time `json:"created_at"`

	RequirementTitle       string `json:"requirement_title" gorm:"-"`
	SystemRequirementTitle string `json:"system_requirement_title" gorm:"-"`
}

func (TestCase) TableName() string { return TableAppQualityTestCases }

// Defect: a quality defect tracked through its own state machine (sidebar IA spec §11).
// MVP rows are filed manually by testers/developers (Source=manual); the P1 pipeline
// auto-creation on test failure is out of scope here, but the trace columns
// (PipelineRunID/TestCaseID, 0 = none) already exist so it lands without a migration.
// Status: open | in_progress | fixed | verified | wont_fix (see DefectStatuses).
type Defect struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Key           string    `json:"key" gorm:"size:16;not null;default:''"` // human key DF0001… (internal/keys)
	Title         string    `json:"title" gorm:"size:255"`
	Severity      string    `json:"severity" gorm:"size:16"`            // blocker | major | minor
	Status        string    `json:"status" gorm:"size:16;default:open"` // open | in_progress | fixed | verified | wont_fix
	Source        string    `json:"source" gorm:"size:16"`              // manual | pipeline (test failure) | agent (coding-agent report) | review (confirmed draft)
	FeatureID     int64     `json:"feature_id" gorm:"index"`
	RepoID        int64     `json:"repo_id"`                      // optional anchor, 0 = none
	Description   string    `json:"description" gorm:"type:text"` // fields aligned with TestCase (spec §11 MVP)
	Preconditions string    `json:"preconditions" gorm:"type:text"`
	Steps         string    `json:"steps" gorm:"type:text"`
	Expected      string    `json:"expected" gorm:"type:text"`
	PipelineRunID int64     `json:"pipeline_run_id"`                // P1 dedup key part, 0 = manual
	TestCaseID    int64     `json:"test_case_id"`                   // P1 dedup key part, 0 = none
	AssigneeID    int64     `json:"assignee_id"`                    // lifecycle owner, keyed by user id (2026-11-19 ruling)
	RejectReason  string    `json:"reject_reason" gorm:"type:text"` // mandatory refusal reason (last rejection)
	CreatedBy     string    `json:"created_by" gorm:"size:255"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	FeatureTitle string `json:"feature_title" gorm:"-"`
	RepoName     string `json:"repo_name" gorm:"-"`
	Assignee     string `json:"assignee" gorm:"-"` // display-name projection of AssigneeID
}

// DefectComment is one collaboration comment on a defect (2026-11-19 lifecycle ruling):
// markdown body + image attachments. Attachments is a JSON array [{name,file}] where file is the
// API path served by GET /defect-files/:name. Author edits keep the row (Edited=true) — nothing
// is ever physically deleted (traceability requirement).
type DefectComment struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	DefectID    int64     `json:"defect_id" gorm:"index"`
	AuthorID    int64     `json:"author_id"` // edit authorization key (names are not unique)
	Author      string    `json:"author" gorm:"size:255"`
	Body        string    `json:"body" gorm:"type:text"`
	Attachments string    `json:"attachments" gorm:"type:text"` // JSON [{name,file}]
	Edited      bool      `json:"edited"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (DefectComment) TableName() string { return TableAppQualityDefectComments }

// DocComment is one forum-style comment on a flow entity's detail (2026-11-20 ruling):
// features, spec documents and plan documents (spec/task — entity_type
// spec|plan over the system-requirement id). Markdown body + image/document attachments;
// Attachments is a JSON array [{name,file}] served by GET /comment-files/:name. Author
// edits keep the row (Edited=true); nothing is physically deleted (traceability, the
// DefectComment precedent).
type DocComment struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	EntityType  string    `json:"entity_type" gorm:"size:16;index:idx_doc_comments_entity,priority:1"` // feature | spec | plan
	EntityID    int64     `json:"entity_id" gorm:"index:idx_doc_comments_entity,priority:2"`
	AuthorID    int64     `json:"author_id"` // edit authorization key (names are not unique)
	Author      string    `json:"author" gorm:"size:255"`
	Body        string    `json:"body" gorm:"type:text"`
	Attachments string    `json:"attachments" gorm:"type:text"` // JSON [{name,file}]
	Edited      bool      `json:"edited"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (DocComment) TableName() string { return TableAppFlowComments }

func (Defect) TableName() string { return TableAppQualityDefects }

// DefectEvent: one applied status transition of a defect (sidebar IA spec §11) —
// the detail page's status-history list (GET /defects/:id/events) renders these rows.
type DefectEvent struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	DefectID   int64     `json:"defect_id" gorm:"index"`
	FromStatus string    `json:"from_status" gorm:"size:16"`
	ToStatus   string    `json:"to_status" gorm:"size:16"`
	Actor      string    `json:"actor" gorm:"size:255"`
	Note       string    `json:"note" gorm:"type:text"` // transition note (2026-11-19: the reject reason rides here)
	At         time.Time `json:"at"`
}

func (DefectEvent) TableName() string { return TableAppQualityDefectEvents }

// Template: generation template (A6), versioned.
type Template struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Name      string    `json:"name" gorm:"size:255"`
	Kind      string    `json:"kind" gorm:"size:32"` // spec | plan | testcase | release
	Content   string    `json:"content" gorm:"type:text"`
	Version   int       `json:"version"`
	IsDefault bool      `json:"is_default"`
	Rollout   int       `json:"rollout" gorm:"default:100"` // rollout percentage 0-100; 0 = disabled (A6)
	CreatedAt time.Time `json:"created_at"`
}

func (Template) TableName() string { return TableSysFlowTemplates }

// TplPin: template-version pin (A6-4: workflow runs pin/replay "which version was in effect").
type TplPin struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
}

// Feature state machine (A9): draft -> specified -> planned -> in_test -> accepted -> released -> archived
type Feature struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Key         string    `json:"key" gorm:"size:16;not null;default:''"` // human key F0001… (internal/keys)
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

func (Feature) TableName() string { return TableAppFlowFeatures }

// Sprint cycle (A8).
type Sprint struct {
	ID           int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Key          string `json:"key" gorm:"size:16;not null;default:''"` // human key SP0001… (internal/keys)
	ProjectID    int64  `json:"project_id"`
	Name         string `json:"name" gorm:"size:255"`
	StartDate    string `json:"start_date" gorm:"size:32"`
	EndDate      string `json:"end_date" gorm:"size:32"`
	FeatureCount int    `json:"feature_count" gorm:"-"`
}

func (Sprint) TableName() string { return TableAppFlowSprints }

type Release struct {
	ID               int64            `json:"id" gorm:"primaryKey;autoIncrement"`
	Key              string           `json:"key" gorm:"size:16;not null;default:''"` // human key RL0001… (internal/keys)
	FeatureID        int64            `json:"feature_id"`
	FeatureTitle     string           `json:"feature_title" gorm:"-"`
	Version          string           `json:"version" gorm:"size:64"`
	ReleaseNote      string           `json:"release_note" gorm:"type:text"`
	RollbackNote     string           `json:"rollback_note" gorm:"type:text"`
	Checklist        ReleaseChecklist `json:"checklist" gorm:"serializer:json;type:text"`
	ProductionStatus string           `json:"production_status" gorm:"size:16;not null;default:''"` // B8 approval → pending → deploying → released
	StartedBy        string           `json:"started_by"`
	StartedAt        *time.Time       `json:"started_at"`
	ReleasedBy       string           `json:"released_by"`
	ReleasedAt       *time.Time       `json:"released_at"`
	Status           string           `json:"status" gorm:"size:32;default:draft"` // draft | archived
	WebhookStatus    string           `json:"webhook_status" gorm:"size:255"`      // CI webhook delivery status
	PayloadJSON      string           `json:"payload_json" gorm:"type:text"`
	CreatedAt        time.Time        `json:"created_at"`
}

func (Release) TableName() string { return TableAppFlowReleases }

// ProbeResult: environment probe result (A11), stored as environment material.
type ProbeResult struct {
	ID           int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Kind         string    `json:"kind" gorm:"size:32"` // runtime | toolchain
	Name         string    `json:"name" gorm:"size:64"` // uv | python3 | java
	Path         string    `json:"path" gorm:"size:512"`
	Version      string    `json:"version" gorm:"size:128"`
	DetailJSON   string    `json:"detail" gorm:"type:text"`
	DiscoveredAt time.Time `json:"discovered_at"`
}

func (ProbeResult) TableName() string { return TableAppMaterialProbes }

// ---------- B. Workflow layer ----------

// Requirement: requirement item (B1 artifact).
type Requirement struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Key         string    `json:"key" gorm:"size:16;not null;default:''"` // human key BR0001… (internal/keys)
	FeatureID   int64     `json:"feature_id"`
	Title       string    `json:"title" gorm:"size:255"`
	Description string    `json:"description" gorm:"type:text"`
	Ambiguity   string    `json:"ambiguity" gorm:"type:text"` // ambiguity notes; empty = none
	CreatedAt   time.Time `json:"created_at"`

	CaseCount int               `json:"case_count" gorm:"-"`
	Repos     []RequirementRepo `json:"repos" gorm:"-"`
}

func (Requirement) TableName() string { return TableAppFlowRequirements }

// RequirementRepo is the B2 artifact: requirement item <-> repo association + recommendation rationale.
type RequirementRepo struct {
	RequirementID int64  `json:"requirement_id" gorm:"primaryKey"`
	RepoID        int64  `json:"repo_id" gorm:"primaryKey"`
	RepoName      string `json:"repo_name" gorm:"-"`
	Reason        string `json:"reason" gorm:"type:text"`
}

func (RequirementRepo) TableName() string { return TableAppFlowRequirementRepos }

// FeatureRepo is the PRD (feature) level declared microservice scope: which repos this PRD involves
// (material-linkage spec §9.2). Coexists with item-level requirement_repos: declarations are grow-only
// (newly attached repos are merged automatically at B2), removal requires a manual full replacement. It is an explicitly
// declared one-hop association, not an aggregate cache of requirement_repos.
type FeatureRepo struct {
	FeatureID int64 `json:"feature_id" gorm:"primaryKey;autoIncrement:false"`
	RepoID    int64 `json:"repo_id" gorm:"primaryKey;autoIncrement:false"`
}

func (FeatureRepo) TableName() string { return TableAppFlowFeatureRepos }

// SystemRequirement: a business requirement (feature) landed onto a single microservice (repo) — a requirement
// unit (material-linkage spec §9.3). The source PRD item is nullable (RequirementID=0 marks a technical
// requirement with no corresponding item); one (requirement, repo) may have several rows. B4 shards spec
// generation by it; B6/B7 use it as the test-case and acceptance granularity (sharding is P1; P0 lands the entity and CRUD first).
type SystemRequirement struct {
	ID            int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Key           string `json:"key" gorm:"size:16;not null;default:''"` // human key SR0001… (internal/keys)
	FeatureID     int64  `json:"feature_id" gorm:"index"`
	RepoID        int64  `json:"repo_id"`
	RequirementID int64  `json:"requirement_id"` // source PRD item, 0 = none
	Title         string `json:"title" gorm:"size:255"`
	Description   string `json:"description" gorm:"type:text"`
	SortOrder     int    `json:"sort_order"`
	CreatedBy     string `json:"created_by" gorm:"size:255"`
	AssigneeID    int64  `json:"assignee_id"` // implementation owner, keyed by user id (2026-11-19 ruling)
	// NULL means no manual delivery. A new dispatch supersedes the recorded attempt (0 = no pipeline).
	ManualDeliveryPipelineID *int64    `json:"-"`
	DeliveryComplete         bool      `json:"delivery_complete" gorm:"-"`
	LatestPipelineStatus     string    `json:"latest_pipeline_status" gorm:"-"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`

	RepoName         string `json:"repo_name" gorm:"-"`
	RequirementTitle string `json:"requirement_title" gorm:"-"`
	Assignee         string `json:"assignee" gorm:"-"` // display-name projection of AssigneeID
}

func (SystemRequirement) TableName() string { return TableAppFlowSystemRequirements }

type WorkflowRun struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Key         string    `json:"key" gorm:"size:16;not null;default:''"` // human key WR0001… (internal/keys)
	FeatureID   int64     `json:"feature_id"`
	FeatureName string    `json:"feature_name" gorm:"-"`
	Status      string    `json:"status" gorm:"size:32;default:running"` // running | waiting_gate | paused | failed | done | rejected
	CurrentNode string    `json:"current_node" gorm:"size:8;default:B1"`
	BranchOf    int64     `json:"branch_of"` // forked from a gate: parent run id, 0 = trunk
	CreatedBy   string    `json:"created_by" gorm:"size:255"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// TemplateVersions holds the per-kind template-version pins frozen at run creation (A6-4, JSON
	// {kind:{name,version}}, e.g. {"spec":{"name":"spec-default","version":2}}).
	// Empty = not recorded (legacy data; generation falls back to the then-current default templates). Branch runs inherit the parent run's pins.
	TemplateVersions string `json:"template_versions" gorm:"type:text;column:template_versions"`

	// Engines holds the per-kind generation-engine pins frozen at run creation
	// (template-mgmt spec 2026-11-20 §D5, JSON {kind:"superpowers"|"template"} for spec/plan):
	// a mid-run settings flip must not change a feature's engine mid-flight, and a B4 shard
	// rejection re-run must stay on the engine the earlier shards used. Empty = legacy run;
	// readers fall back to the live gen.<kind>.engine setting.
	Engines string `json:"engines" gorm:"type:text;column:engines"`
}

func (WorkflowRun) TableName() string { return TableAppFlowRuns }

type WorkflowNode struct {
	RunID         int64  `json:"run_id" gorm:"primaryKey"`
	NodeID        string `json:"node_id" gorm:"primaryKey;size:8"` // B1..B8
	Step          int    `json:"step"`
	Title         string `json:"title" gorm:"size:255"`
	Status        string `json:"status" gorm:"size:32;default:pending"` // pending | running | waiting_gate | done | failed | rejected
	InputJSON     string `json:"input_json" gorm:"type:text"`
	OutputJSON    string `json:"output_json" gorm:"type:text"`
	SnapshotVer   int    `json:"snapshot_version" gorm:"column:snapshot_version"`
	GateRole      string `json:"gate_role" gorm:"size:64"`
	GateComment   string `json:"gate_comment" gorm:"type:text"`
	AcceptanceEnv string `json:"acceptance_env,omitempty" gorm:"size:128;default:''"`
	// RejectTarget: rejection target step (e.g. B6); empty = re-run this node. B4 shard rejection uses the extended
	// encoding ("B4:SR123", §9.4 c); the legacy encoding (bare node) stays compatible.
	RejectTarget string `json:"reject_target" gorm:"size:32"`
	Error        string `json:"error" gorm:"type:text"`
	// Assignee marks the user responsible for the current gate (workflows page,
	// 2026-11-15): an ownership marker only — it does NOT gate approval
	// (gateRoleAllowed is unchanged; any group member may still confirm).
	// Keyed by user id (2026-11-19 ruling: relations reference the unique userId;
	// Assignee is the display-name projection filled by the read queries).
	AssigneeID int64     `json:"assignee_id"`
	Assignee   string    `json:"assignee" gorm:"-"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (WorkflowNode) TableName() string { return TableAppFlowNodes }

// WorkflowRunWatcher: a read-only follower of one workflow run. A participant
// (initiator, gate decision maker, or node assignee) adds one. Watcher rows grant
// access to the run's change feed and node comments only; no workflow action is
// granted by this row.
type WorkflowRunWatcher struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RunID     int64     `json:"run_id" gorm:"uniqueIndex:idx_flow_watchers_run_user,priority:1"`
	UserID    int64     `json:"user_id" gorm:"uniqueIndex:idx_flow_watchers_run_user,priority:2"`
	AddedBy   int64     `json:"added_by"`
	CreatedAt time.Time `json:"created_at"`
}

func (WorkflowRunWatcher) TableName() string { return TableAppFlowRunWatchers }

// WorkflowNodeComment: one comment on a node detail of a watched run. Comments
// are the only write a watcher can make; node status decides whether the thread is open.
type WorkflowNodeComment struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RunID     int64     `json:"run_id" gorm:"index:idx_flow_node_comments_target,priority:1"`
	NodeID    string    `json:"node_id" gorm:"size:8;index:idx_flow_node_comments_target,priority:2"`
	AuthorID  int64     `json:"author_id"`
	Author    string    `json:"author" gorm:"size:255"`
	Body      string    `json:"body" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at"`
}

func (WorkflowNodeComment) TableName() string { return TableAppFlowNodeComments }

// GateDecision: approve / reject.
type GateDecision struct {
	RunID   int64  `json:"run_id"`
	NodeID  string `json:"node_id"`
	Approve bool   `json:"approve"`
	Comment string `json:"comment"` // required on rejection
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

func (ChatSession) TableName() string { return TableAppChatSessions }

type ChatMessage struct {
	ID        int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	SessionID int64  `json:"session_id"`
	Role      string `json:"role" gorm:"size:16"` // user | assistant
	Content   string `json:"content" gorm:"type:text"`
	// Events stores the agent-tool SSE timeline of this assistant turn as a JSON array
	// (tool_start / tool_end / confirmation_request payloads, agent-tools spec 2026-11-21):
	// the history view replays cards and timelines from it after a refresh.
	Events    string    `json:"events" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at"`
}

func (ChatMessage) TableName() string { return TableAppChatMessages }

// ChatAttachment is one file the user attached in a chat turn (agent-tools spec
// 2026-11-21 S2): the original is stored under <storageRoot>/chat-files/<id>_<name>,
// text is extracted at upload so the agent can plan a workflow run from it without
// re-parsing. SHA256 dedupes identical uploads within a session.
type ChatAttachment struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	SessionID int64     `json:"session_id"`
	Name      string    `json:"name" gorm:"size:255"`
	Ext       string    `json:"ext" gorm:"size:16"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256" gorm:"size:64"`
	Text      string    `json:"text" gorm:"type:text"` // extracted markdown-ish text
	Chars     int       `json:"chars"`
	CreatedBy string    `json:"created_by" gorm:"size:255"`
	CreatedAt time.Time `json:"created_at"`
}

func (ChatAttachment) TableName() string { return TableAppChatAttachments }

// VecChunk is a RAG index chunk (D1). Vectors live in the vec0 virtual table app_chat_vec_chunks_vec.
type VecChunk struct {
	ID           int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	EntityType   string `json:"entity_type" gorm:"size:32;index:idx_vec_entity,priority:1"`
	EntityID     int64  `json:"entity_id" gorm:"index:idx_vec_entity,priority:2"`
	Title        string `json:"title" gorm:"size:255"`
	ChunkText    string `json:"chunk_text" gorm:"type:text"`
	AllowedRoles string `json:"allowed_roles" gorm:"type:text"` // JSON array; empty = visible to everyone
	// EmbedderVer is the retrieval domain key (phase-2 domain isolation): hash vectors (local-v1) and
	// neural vectors (rembed:*) share 384 dimensions but must never mix in a search. NULL marks rows
	// predating the column (SQLite's ALTER fills legacy rows with NULL) and '' a zero-value write —
	// migration backfills both into local-v1.
	EmbedderVer string    `json:"embedder_ver" gorm:"size:64;index:idx_vec_ver"`
	CreatedAt   time.Time `json:"created_at"`
}

func (VecChunk) TableName() string { return TableAppChatVecChunks }

// Citation: material citation (D3).
type Citation struct {
	EntityType string `json:"entity_type"`
	EntityID   int64  `json:"entity_id"`
	Title      string `json:"title"`
	Excerpt    string `json:"excerpt"`
}

// AuditLog: full operation log, append-only.
type AuditLog struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Ts         time.Time `json:"ts"`
	UserID     int64     `json:"user_id"`
	UserName   string    `json:"user_name" gorm:"size:255"`
	Action     string    `json:"action" gorm:"size:128;index"`
	EntityType string    `json:"entity_type" gorm:"size:64;index:idx_audit_ent,priority:1"`
	EntityID   int64     `json:"entity_id" gorm:"index:idx_audit_ent,priority:2"`
	Detail     string    `json:"detail" gorm:"type:text"`
	// Via records the execution surface: "" (web handler), "agent" (chat agent tool,
	// on-behalf-of the user), "mcp" (external MCP client) — agent-tools spec 2026-11-21,
	// on-behalf-of audit semantics (the actor stays UserID/UserName; Via is the channel).
	Via       string `json:"via" gorm:"size:16;index"`
	RequestID string `json:"request_id" gorm:"size:64"`
}

func (AuditLog) TableName() string { return TableSysCoreAuditLogs }

// ---------- Constants ----------

// FeatureStates: the legal status sequence. implementing is added by the agent execution layer (SPEC-AE)
// and is skippable: a manual flow may go planned straight to in_test.
var FeatureStates = []string{"draft", "specified", "planned", "implementing", "in_test", "accepted", "released", "archived"}

// CanTransition validates forward movement in the state machine (A9: forward only).
// Compares FeatureStates indexes: idx(from) < idx(to) is legal; unknown statuses are illegal.
func CanTransition(from, to string) bool {
	fi, tj := stateIndex(from), stateIndex(to)
	return fi >= 0 && tj > fi
}

// stateIndex returns the index of a status in FeatureStates, -1 when unknown.
func stateIndex(s string) int {
	for i, v := range FeatureStates {
		if s == v {
			return i
		}
	}
	return -1
}

// DefectStatuses: the legal defect statuses (sidebar IA spec §11).
var DefectStatuses = []string{"open", "in_progress", "fixed", "verified", "wont_fix", "rejected"}

// DefectSeverities: the legal defect severity levels (sidebar IA spec §11).
var DefectSeverities = []string{"blocker", "major", "minor"}

// defectTransitions: the legal-edge set of the defect state machine (sidebar IA spec §11):
// open -> in_progress -> fixed -> verified is the happy path, fixed -> open is the send-back,
// any -> wont_fix is terminal, plus the admin-gated reopen wont_fix -> open (modeled as a
// legal edge; the admin check itself is a permission decision living in the HTTP layer).
var defectTransitions = map[string][]string{
	"open":        {"in_progress", "rejected", "wont_fix"},
	"in_progress": {"fixed", "rejected", "wont_fix"},
	"fixed":       {"verified", "open", "wont_fix"},
	"verified":    {"wont_fix"},
	"wont_fix":    {"open"}, // admin only (guarded in the transition handler)
	// rejected (2026-11-19 lifecycle ruling): the assigned developer refuses with a mandatory
	// reason; the defect returns to the registrant's hands — reopen (open) after clarification or
	// reassignment, or close (wont_fix) when the refusal is accepted.
	"rejected": {"open", "wont_fix"},
}

// CanTransitionDefect reports whether from -> to is a legal defect transition.
// Unknown statuses (either side) are illegal.
func CanTransitionDefect(from, to string) bool {
	for _, t := range defectTransitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// ValidDefectSeverity reports whether s is a legal defect severity.
func ValidDefectSeverity(s string) bool {
	for _, v := range DefectSeverities {
		if v == s {
			return true
		}
	}
	return false
}

// NextState returns the status after from.
func NextState(from string) string {
	for i, s := range FeatureStates {
		if s == from && i+1 < len(FeatureStates) {
			return FeatureStates[i+1]
		}
	}
	return from
}

// BuiltinGroups: the five built-in groups (C4) + project_admin (sidebar IA spec §3: materials-domain owner, material:write).
// Function leads are NOT global groups — leadership is a per-project designation on the
// membership row (ProjectMember.LeadGroup, project-owner ruling 2026-11-20).
var BuiltinGroups = []string{"product", "development", "testing", "operations", "architect", "project_admin"}

// WorkflowStepDef: the eight step definitions of the main workflow (B1-B8).
type WorkflowStepDef struct {
	NodeID   string
	Step     int
	Title    string
	GateRole string
}

var WorkflowSteps = []WorkflowStepDef{
	{"B1", 1, "需求分析", "product"},
	{"B2", 2, "系统解析", "development"},
	{"B3", 3, "代码探查", "development"},
	{"B4", 4, "生成 spec", "architect"},
	{"B5", 5, "生成 plan", "development"},
	{"B6", 6, "生成测试用例", "testing"},
	{"B7", 7, "验收", "product"},
	{"B8", 8, "发布文档填写", "operations"},
}

// NodeAdvancesState records which feature status is reached after each gate passes.
var NodeAdvancesState = map[string]string{
	"B4": "specified",
	"B5": "planned",
	"B6": "in_test",
	"B7": "accepted",
}

// ParseRejectTarget parses the rejection-target encoding (material-linkage spec §9.4 c): a bare node ("B6",
// legacy encoding) or node + shard focus ("B4:SR123", a B4 rejection re-running a specific system requirement).
// Returns the node ID and system-requirement ID (0 = no shard focus); an unparseable shard suffix falls back to a bare node.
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

// ---------- E. Agent execution layer (SPEC-AE) ----------

// AgentPipeline: one agent execution pipeline — frozen spec/plan/plugin snapshots + execution state.
type AgentPipeline struct {
	ID        int64  `json:"id" gorm:"primaryKey"`
	Key       string `json:"key" gorm:"size:16;not null;default:''"` // human key PL0001… (internal/keys)
	FeatureID int64  `json:"feature_id"`
	RepoID    int64  `json:"repo_id"`
	// SystemRequirementID references the system-requirement shard (material-linkage spec §9.4 g): SpecVersion/
	// SpecSnapshot point at that shard's frozen spec (dispatch validates RepoID == shard RepoID);
	// 0 = legacy feature-level full spec (old features without system requirements).
	SystemRequirementID int64     `json:"system_requirement_id"`
	SpecVersion         int       `json:"spec_version"`
	SpecSnapshot        string    `json:"spec_snapshot" gorm:"type:text"`   // frozen full spec text
	PlanSnapshot        string    `json:"plan_snapshot" gorm:"type:text"`   // frozen full plan text
	PluginSnapshot      string    `json:"plugin_snapshot" gorm:"type:text"` // JSON:[{name,rev,path}]
	BaseBranch          string    `json:"base_branch"`
	BranchName          string    `json:"branch_name"` // sentia/feature-{fid}-{ts}
	Executor            string    `json:"executor"`    // frozen at dispatch: "woca" (default) | "claude"
	RepoHead            string    `json:"repo_head"`   // HEAD at dispatch time
	ResultHead          string    `json:"result_head"` // HEAD after the coding run; empty on legacy rows
	SessionID           string    `json:"session_id"`  // CLI session, for pause/resume
	Status              string    `json:"status"`      // queued|dispatching|coding|testing|reporting|waiting_review|success|failed|paused|cancelled|rejected
	Stage               string    `json:"stage"`       // dispatching|coding|testing|reporting|"" (terminal)
	Error               string    `json:"error" gorm:"type:text"`
	ReviewComment       string    `json:"review_comment" gorm:"type:text"`
	ReviewBy            string    `json:"review_by"`
	TestReport          string    `json:"test_report" gorm:"type:text"` // JSON:TestReport
	DiffStat            string    `json:"diff_stat" gorm:"type:text"`   // JSON:[{path,add,del}]
	Pushed              bool      `json:"pushed"`                       // set only after a human approves the delivery
	PushPending         bool      `json:"push_pending"`                 // remote push awaits the human review gate
	BudgetUSD           float64   `json:"budget_usd"`
	CreatedBy           string    `json:"created_by"`
	HeartbeatAt         time.Time `json:"heartbeat_at"`
	CreatedAt           time.Time `json:"created_at"`
	StartedAt           time.Time `json:"started_at"`
	FinishedAt          time.Time `json:"finished_at"`
	// RepoName is a computed column for list/detail display (live JOIN on repos.name, updates immediately
	// after a rename); not persisted.
	RepoName string `json:"repo_name" gorm:"-"`
	// FeatureTitle/FeatureKey/SRTitle/SRKey are computed list-display columns for the
	// implementation runs page (2026-11-22): live lookups, not persisted.
	FeatureTitle string `json:"feature_title" gorm:"-"`
	FeatureKey   string `json:"feature_key" gorm:"-"`
	SRTitle      string `json:"sr_title" gorm:"-"`
	SRKey        string `json:"sr_key" gorm:"-"`
}

func (AgentPipeline) TableName() string { return TableAppAgentPipelines }

// AgentPipelineTask: reserved for multi-repo; P0 is one task per pipeline. From P1 (§9.4 g) SystemRequirementID
// maps one-to-one to a system requirement, and the reserved field activates directly (reusing the pipeline shard reference).
type AgentPipelineTask struct {
	ID                  int64  `json:"id" gorm:"primaryKey"`
	PipelineID          int64  `json:"pipeline_id"`
	RepoID              int64  `json:"repo_id"`
	SystemRequirementID int64  `json:"system_requirement_id"`
	BranchName          string `json:"branch_name"`
	DispatchStatus      string `json:"dispatch_status"` // pending|done|failed
}

func (AgentPipelineTask) TableName() string { return TableAppAgentPipelineTasks }

// AgentPipelineEvent: pipeline event stream (dispatch|agent|plugin|test|system channels); seq unique within the pipeline.
type AgentPipelineEvent struct {
	ID         int64     `json:"-" gorm:"primaryKey"`
	PipelineID int64     `json:"pipeline_id" gorm:"uniqueIndex:idx_pipeline_seq,priority:1"`
	Seq        int64     `json:"seq" gorm:"uniqueIndex:idx_pipeline_seq,priority:2"`
	Channel    string    `json:"channel"`                  // dispatch|agent|plugin|test|system
	Payload    string    `json:"payload" gorm:"type:text"` // JSON:{text:..., data:...}
	CreatedAt  time.Time `json:"created_at"`
}

func (AgentPipelineEvent) TableName() string { return TableAppAgentPipelineEvents }

// Plugin async job states. Registries and installed plugins share the same
// lifecycle: pending is stored at request time, downloading at worker start,
// ready after clone/resolve completes, failed with Error populated.
const (
	PluginStatusPending     = "pending"
	PluginStatusDownloading = "downloading"
	PluginStatusReady       = "ready"
	PluginStatusFailed      = "failed"
)

// PluginRegistry: plugin marketplace/git registry entry.
type PluginRegistry struct {
	ID      int64  `json:"id" gorm:"primaryKey"`
	Name    string `json:"name"`
	GitURL  string `json:"git_url"`
	AddedBy string `json:"added_by"`
	Status  string `json:"status"`
	Error   string `json:"error,omitempty" gorm:"column:error_message"`
	// CatalogJSON holds the full marketplace catalog. Large markets (thousands
	// of entries) are paged in memory by the handler; the raw JSON is never
	// serialized into registry list responses.
	CatalogJSON      string     `json:"-" gorm:"column:catalog_json;type:text"`
	CatalogFetchedAt *time.Time `json:"catalog_fetched_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

func (PluginRegistry) TableName() string { return TableAppAgentPluginRegistries }

// PluginItem: installed plugin — source market|git|local; rev is the pinned commit.
type PluginItem struct {
	ID          int64  `json:"id" gorm:"primaryKey"`
	Name        string `json:"name"`
	RegistryID  int64  `json:"registry_id"` // 0 = local
	SourceType  string `json:"source_type"` // market|git|local
	Version     string `json:"version"`
	Rev         string `json:"rev"` // pinned commit
	Enabled     bool   `json:"enabled"`
	Status      string `json:"status"`
	Error       string `json:"error,omitempty" gorm:"column:error_message"`
	InstalledBy string `json:"installed_by"`
	OriginRunID int64  `json:"origin_run_id"` // 0 = installed by an admin
	// GitURL: runtime-only field (not persisted, not serialized) — for market/git items the repository URL
	// resolved by the caller; for local items the local plugin directory path. Filled by the T7 runner / T9 handler
	// before invoking the materialization function; the materializer itself does not query the DB.
	GitURL    string    `json:"-" gorm:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (PluginItem) TableName() string { return TableAppAgentPlugins }

// PluginSummary is the compact inventory projection used by the marketplace
// to badge installed plugins without loading the full paginated inventory.
type PluginSummary struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
}

// ---------- F. AI perception layer (2026-11-11 spec Task 8+) ----------

// PerceptionTask: one AI perception task — a lightweight queue independent of agent_pipelines
// (they never touch each other — perception is the material-production side, pipelines the code-execution side).
// Kinds is a comma-joined list of perception kinds (enum,database,redis_key); Result records the summary JSON
// on success or the error message on failure. Re-entry guard: enqueueing is rejected (409) while the repo has a queued/running row.
// BatchID (Task 11): the batch-orchestration grouping id — 0 = standalone single-repo task; a retry
// carrying the original batch id appends its new task row into the same batch (aggregated by BatchView).
type PerceptionTask struct {
	ID         int64     `json:"id" gorm:"primaryKey"`
	RepoID     int64     `json:"repo_id"`
	Kinds      string    `json:"kinds"`                   // comma-joined: enum,database,redis_key
	Status     string    `json:"status"`                  // queued|running|done|failed
	Result     string    `json:"result" gorm:"type:text"` // success summary JSON / failure error message
	BatchID    int64     `json:"batch_id"`                // 0 = standalone single-repo task
	CreatedAt  time.Time `json:"created_at"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
}

func (PerceptionTask) TableName() string { return TableAppMaterialPerceptionTasks }

// ---------- G. Knowledge archive (2026-11-14 knowledge-archive spec §4.1) ----------

// KnowledgeRecord is one immutable archived knowledge artifact (frozen spec shard / release package).
// Dedupe key is the (source_type, source_id, checksum) unique index: re-freezing unchanged content is
// skipped, a new content version becomes a new row (archive semantics). No FK to features — records
// survive feature deletion as orphan archive.
type KnowledgeRecord struct {
	ID          int64      `gorm:"primaryKey;autoIncrement"`
	SourceType  string     `gorm:"size:32;uniqueIndex:idx_kr_dedupe,priority:1;index:idx_kr_source,priority:1"` // frozen_spec | release_pkg
	SourceID    int64      `gorm:"uniqueIndex:idx_kr_dedupe,priority:2;index:idx_kr_source,priority:2"`         // stable identity: frozen_spec -> system_requirement_id (NULL shard = 0), release_pkg -> release ID
	FeatureID   int64      `gorm:"index"`
	Title       string     `gorm:"size:255"`
	Content     string     `gorm:"type:text"`
	Checksum    string     `gorm:"size:64;uniqueIndex:idx_kr_dedupe,priority:3"` // hex(sha256(content)), caller-computed
	EmbedderVer string     `gorm:"size:64"`                                      // embedder version at write time (phase 2 domain backfill); size matches VecChunk.EmbedderVer — "rembed:<hf ref>" domain strings exceed 32 chars
	IndexedAt   *time.Time // nil = not yet in the vector index (compensation scan criterion)
	CreatedAt   time.Time
}

func (KnowledgeRecord) TableName() string { return TableAppKbArchives }

// ---------- H. PRD documents (2026-11-17 PRD multiformat upload spec §2) ----------

// PRDDocument is one uploaded PRD source file of a feature. The original file lives on
// disk (<storageRoot>/prd-files/<featureID>/<docID>.<ext>); the extraction product
// (body + table markdown + image transcriptions) lives here in ParsedMarkdown, so the
// product is always rebuildable from the original (reparse). Dedupe: same sha256 within
// one feature is idempotent (no new row, no re-index). Status is a three-state machine
// parsing -> ready | parsing -> failed; the transcription phase is expressed by
// ImagesDone < Images (resume cursor), not a separate state.
type PRDDocument struct {
	ID             int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	FeatureID      int64     `json:"feature_id" gorm:"index;not null"`
	OriginalName   string    `json:"original_name" gorm:"size:255;not null"` // display / Content-Disposition name
	Ext            string    `json:"ext" gorm:"size:16;not null"`            // pdf|docx|xlsx|md|txt
	MimeType       string    `json:"mime_type" gorm:"size:128;not null"`     // whitelist mapping, never the upload header
	Size           int64     `json:"size"`
	SHA256         string    `json:"sha256" gorm:"size:64;index;not null"`             // per-feature dedupe
	Source         string    `json:"source" gorm:"size:16;not null"`                   // upload | url
	Status         string    `json:"status" gorm:"size:16;not null;default:'parsing'"` // parsing|ready|failed
	ParsedMarkdown string    `json:"parsed_markdown" gorm:"type:text"`                 // product; transcription appends in place
	Chars          int       `json:"chars"`                                            // product rune count
	Tables         int       `json:"tables"`                                           // markdown tables extracted
	Images         int       `json:"images"`                                           // images extracted (sent to transcription)
	ImagesDone     int       `json:"images_done"`                                      // processed (incl. degraded) — resume cursor
	Degraded       string    `json:"degraded" gorm:"type:text"`                        // JSON [{"image":n,"reason":"..."}]
	CreatedBy      string    `json:"created_by" gorm:"size:255"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (PRDDocument) TableName() string { return TableAppFlowPrds }

// ---------- I. kbcli knowledge bases (2026-12-01 kbcli engine integration) ----------

// KBBase is one knowledge base a project added. A directory may be added by
// several projects, but a project cannot add the same name twice.
type KBBase struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID int64     `json:"project_id" gorm:"uniqueIndex:idx_app_kb_bases_project_name,priority:1;index;not null"`
	IndexID   int64     `json:"index_id" gorm:"index;not null"`
	Name      string    `json:"name" gorm:"uniqueIndex:idx_app_kb_bases_project_name,priority:2;size:255;not null"`
	Origin    string    `json:"origin" gorm:"size:16"` // manual | scv
	AddedBy   int64     `json:"added_by"`
	AddedAt   time.Time `json:"added_at"`
}

func (KBBase) TableName() string { return TableAppKBBases }

// KBIndex is one directory's index. One directory owns one .kbvec, so two
// projects adding the same root share this row.
type KBIndex struct {
	ID            int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	Kind          string     `json:"kind" gorm:"size:16"` // docs | user
	RootPath      string     `json:"root_path" gorm:"uniqueIndex:idx_app_kb_indexes_root_path;size:512;not null"`
	RootProjectID int64      `json:"root_project_id"`
	MaterialHash  string     `json:"material_hash" gorm:"size:64"`
	IndexedHash   string     `json:"indexed_hash" gorm:"size:64"`
	Revision      int64      `json:"revision"`
	BuiltAt       time.Time  `json:"built_at"`
	SyncedAt      *time.Time `json:"synced_at"` // nil = never synced after the build
	Status        string     `json:"status" gorm:"size:32"`
	LastError     string     `json:"last_error" gorm:"type:text"`
}

func (KBIndex) TableName() string { return TableAppKBIndexes }

// KBChange is one outbox row written in the same transaction as the store
// write that changed a feature or release. ProjectID is the owning project:
// a sync never claims rows of another project. ProcessedAt is nil until the
// sync that handled it commits; ClaimedAt marks an in-flight claim for crash
// recovery. A negative ProjectID means a legacy row whose owner could not be
// resolved and that needs manual attention.
type KBChange struct {
	ID          int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID   int64      `json:"project_id" gorm:"index;not null;default:0"`
	Scope       string     `json:"scope" gorm:"size:32"` // feature | release
	EntityID    int64      `json:"entity_id"`
	FeatureID   int64      `json:"feature_id" gorm:"index"`
	ChangedAt   time.Time  `json:"changed_at"`
	ProcessedAt *time.Time `json:"processed_at"`
	ClaimedAt   *time.Time `json:"claimed_at"`
}

func (KBChange) TableName() string { return TableAppKBChanges }

// KBMaterialized is one row of a materialized knowledge-base document on disk.
// A path has only one current row so rebuilds replace rather than append.
type KBMaterialized struct {
	SourceTable string `json:"table_name" gorm:"column:table_name;size:128;not null"`
	RowID       int64  `json:"row_id" gorm:"not null"`
	FeatureID   int64  `json:"feature_id" gorm:"index"`
	Path        string `json:"path" gorm:"uniqueIndex:idx_app_kb_materialized_path;size:512;not null"`
	SHA256      string `json:"sha256" gorm:"size:64"`
}

func (KBMaterialized) TableName() string { return TableAppKBMaterialized }

// KBSettings is one project-level override of a kb.* system setting.
type KBSettings struct {
	ProjectID int64     `json:"project_id" gorm:"uniqueIndex:idx_app_kb_settings_project_key,priority:1;not null"`
	Key       string    `json:"key" gorm:"uniqueIndex:idx_app_kb_settings_project_key,priority:2;size:128;not null"`
	Value     string    `json:"value" gorm:"type:text"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy int64     `json:"updated_by"`
}

func (KBSettings) TableName() string { return TableAppKBSettings }

// AgentSetting is one project's coding-executor override. An empty Value
// means the project follows the system default.
type AgentSetting struct {
	ProjectID int64     `json:"project_id" gorm:"primaryKey;not null"`
	Key       string    `json:"key" gorm:"primaryKey;size:128;not null"`
	Value     string    `json:"value" gorm:"type:text"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy int64     `json:"updated_by"`
}

func (AgentSetting) TableName() string { return TableAppAgentSettings }

// KBSchedule is one project's directory-index check interval.
type KBSchedule struct {
	ProjectID       int64     `json:"project_id" gorm:"primaryKey"`
	IntervalMinutes int       `json:"interval_minutes"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (KBSchedule) TableName() string { return TableAppKBSchedules }

// ---------- LLM provider registry (2026-12-05 provider-registry spec §3.1) ----------

// LLMProvider is one OpenAI-compatible endpoint. APIKeyEnc holds the vault
// ciphertext only; the json:"-" tag keeps it out of every API response.
type LLMProvider struct {
	ID        string    `json:"id" gorm:"primaryKey;size:64"`
	Name      string    `json:"name" gorm:"uniqueIndex;size:128;not null"`
	BaseURL   string    `json:"base_url" gorm:"size:512;not null"`
	APIKeyEnc string    `json:"-" gorm:"column:api_key_enc;type:text;not null"`
	Model     string    `json:"model" gorm:"size:128;not null"`
	IsGlobal  bool      `json:"is_global" gorm:"not null;default:false"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (LLMProvider) TableName() string { return TableSysLLMProviders }

// LLMProviderBinding is a per-feature override of the global provider. A
// missing row means the feature inherits the global provider.
type LLMProviderBinding struct {
	FeatureID  string `json:"feature_id" gorm:"primaryKey;size:64"`
	ProviderID string `json:"provider_id" gorm:"size:64;not null;index"`
}

func (LLMProviderBinding) TableName() string { return TableSysLLMProviderBindings }

// ---------- Execution governance (frozen run policies and event streams) ----------

// Execution-governance tables. Declared here with their models so the run and
// event shapes stay in one place; all other physical table names live in table.go.
const (
	TableAppAgentExecGovRuns   = "app_agent_execgov_runs"
	TableAppAgentExecGovEvents = "app_agent_execgov_events"
	TableAppAgentExecGovGrants = "app_agent_execgov_grants"
)

// ExecGovRun is one governed execution, carrying the policy snapshot and the
// terminal outcome of the run.
type ExecGovRun struct {
	ID                string     `json:"id" gorm:"primaryKey;size:64"`
	Kind              string     `json:"kind" gorm:"size:64;index"`
	RefID             string     `json:"ref_id" gorm:"size:128;index"`
	ProjectID         int64      `json:"project_id" gorm:"index;default:0"`
	Status            string     `json:"status" gorm:"size:32;index"`
	StartedAt         time.Time  `json:"started_at"`
	LastProgressAt    time.Time  `json:"last_progress_at"`
	FinishedAt        *time.Time `json:"finished_at"`
	TerminationReason string     `json:"termination_reason" gorm:"size:64"`
	Deadline          time.Time  `json:"deadline"`
	PolicyJSON        string     `json:"policy_json" gorm:"type:text"`
	ExitCode          *int       `json:"exit_code"`
	Error             string     `json:"error" gorm:"type:text"`
	MetadataJSON      string     `json:"metadata_json" gorm:"type:text"`
	// DurationMS is derived at read time: finished_at - started_at for completed
	// runs, or now - started_at while still running. It is not persisted.
	DurationMS int64 `json:"duration_ms" gorm:"-"`
}

func (ExecGovRun) TableName() string { return TableAppAgentExecGovRuns }

// ExecGovEvent is one ordered event of a governed run. Seq is dense per run
// and guarded by a composite unique index for concurrent appends.
type ExecGovEvent struct {
	ID        int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RunID     string    `json:"run_id" gorm:"size:64;not null;uniqueIndex:idx_app_execgov_events_run_seq,priority:1;index"`
	Seq       int64     `json:"seq" gorm:"not null;uniqueIndex:idx_app_execgov_events_run_seq,priority:2"`
	Type      string    `json:"type" gorm:"size:64"`
	Channel   string    `json:"channel" gorm:"size:64"`
	Payload   string    `json:"payload" gorm:"type:text"`
	CreatedAt time.Time `json:"created_at"`
}

func (ExecGovEvent) TableName() string { return TableAppAgentExecGovEvents }

// ExecGovGrant is one admin-issued overview/stop right for a role or a single
// user. scope=global uses project_id=0; scope=project is valid only with a
// project id. allowed=false rows are never stored (absence means deny).
type ExecGovGrant struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Scope         string    `json:"scope" gorm:"size:16;not null;uniqueIndex:idx_execgov_grant,priority:1"`
	ProjectID     int64     `json:"project_id" gorm:"not null;default:0;uniqueIndex:idx_execgov_grant,priority:2"`
	PrincipalType string    `json:"principal_type" gorm:"size:16;not null;uniqueIndex:idx_execgov_grant,priority:3"`
	PrincipalRole string    `json:"principal_role,omitempty" gorm:"size:64;uniqueIndex:idx_execgov_grant,priority:4"`
	UserID        int64     `json:"user_id,omitempty" gorm:"uniqueIndex:idx_execgov_grant,priority:5"`
	Action        string    `json:"action" gorm:"size:32;not null;uniqueIndex:idx_execgov_grant,priority:6"`
	Allowed       bool      `json:"allowed,omitempty" gorm:"-"`
	CreatedAt     time.Time `json:"created_at"`
}

func (ExecGovGrant) TableName() string { return TableAppAgentExecGovGrants }

// ---------- Post-approval review (2026-12-11 decisions D1-D4) ----------

// ReviewRun is one post-approval review dispatch. It never writes the
// pipeline row, the feature state, or the main branch. A failed review is
// recorded as status=rejected with a mandatory verdict_reason.
type ReviewRun struct {
	ID            int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	PipelineID    int64     `json:"pipeline_id" gorm:"index"`
	RepoID        int64     `json:"repo_id"`
	FeatureID     int64     `json:"feature_id" gorm:"index"`
	BaseSHA       string    `json:"base_sha" gorm:"size:64"`
	HeadSHA       string    `json:"head_sha" gorm:"size:64"`
	BaseRef       string    `json:"base_ref" gorm:"size:255"` // main-branch ref, read only
	Trigger       string    `json:"trigger" gorm:"size:32"`
	Status        string    `json:"status" gorm:"size:32;index"`
	VerdictReason string    `json:"verdict_reason" gorm:"type:text"`
	ScannerResult string    `json:"scanner_result" gorm:"type:text"`
	Executor      string    `json:"executor" gorm:"size:32"`
	BudgetUSD     float64   `json:"budget_usd"`
	StartedAt     time.Time `json:"started_at"`
	FinishedAt    time.Time `json:"finished_at"`
	CreatedAt     time.Time `json:"created_at"`
}

func (ReviewRun) TableName() string { return TableAppAgentReviewRuns }

// DefectEvidenceItem is one scanner hit or one code range supporting a
// defect draft. A draft holds many of them across multiple files.
type DefectEvidenceItem struct {
	FileLine string `json:"file_line"` // path:line, e.g. internal/agent/woca.go:125
	RuleID   string `json:"rule_id"`   // scanner rule, or llm:<category>
	Snippet  string `json:"snippet"`   // structured output fragment
}

// DefectDraft is one topic found by a review agent. It is NOT a formal
// defect: a human confirms it before CreateDefectFromDraft turns it into one.
// Dedup key is (review_run_id, title); file:line never participates.
type DefectDraft struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	ReviewRunID int64     `json:"review_run_id" gorm:"not null;uniqueIndex:idx_defect_drafts_run_title,priority:1"`
	PipelineID  int64     `json:"pipeline_id" gorm:"index"`
	RepoID      int64     `json:"repo_id"`
	FeatureID   int64     `json:"feature_id" gorm:"index"`
	BaseSHA     string    `json:"base_sha" gorm:"size:64"`
	HeadSHA     string    `json:"head_sha" gorm:"size:64"`
	Title       string    `json:"title" gorm:"size:255;not null;uniqueIndex:idx_defect_drafts_run_title,priority:2"`
	Severity    string    `json:"severity" gorm:"size:16"`
	Description string    `json:"description" gorm:"type:text"`
	Evidence    string    `json:"evidence" gorm:"type:text"` // JSON array of DefectEvidenceItem
	Status      string    `json:"status" gorm:"size:16;index;default:draft"`
	ConfirmedBy string    `json:"confirmed_by" gorm:"size:255"`
	DefectID    int64     `json:"defect_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (DefectDraft) TableName() string { return TableAppQualityDefectDrafts }
