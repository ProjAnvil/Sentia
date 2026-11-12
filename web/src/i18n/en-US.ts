// en-US dictionary (spec 2026-11-11-i18n): display translations; DB stores English keys.
export default {
  menu: {
    dashboard: 'Dashboard', features: 'Features', pipelines: 'Pipelines', apis: 'APIs',
    'redis-keys': 'Cache Design', 'enum-designs': 'Enum Designs', 'database-designs': 'Database Designs',
    'test-cases': 'Test Cases', sprints: 'Sprints', releases: 'Releases',
    chat: 'Chat', llm: 'Model Settings', repos: 'Services & Repos', databases: 'Databases',
    probes: 'Probes', templates: 'Templates', plugins: 'Plugins', org: 'Organization & Roles',
    projects: 'Projects', audit: 'Audit Log',
    // sidebar IA (2026-11-12) new visible copy: logo aria-label, group labels, accordion parents
    home: 'Sentia Home',
    design: 'Design', materials: 'Materials',
    group: { flow: 'Flow', design: 'Design', materials: 'Materials', env: 'Org & Environment' },
    // Pre-landed for S6-S10 pages: routes arrive in their own tasks (Layout filters by MENU_PATHS, so keyless routes never dead-link)
    'system-requirements': 'System Requirements', 'knowledge-base': 'Knowledge Base', defects: 'Defects',
  },
  group: { product: 'Product', development: 'Development', testing: 'Testing', operations: 'Operations', architect: 'Architect', project_admin: 'Project Admin' },
  action: {
    'feature:read': 'View features', 'feature:write': 'Edit features & workflow', 'prd:write': 'Edit PRD & specs',
    'entity:write': 'Manage assets', 'gate:confirm': 'Approve gates', 'testcase:write': 'Manage test cases',
    'org:write': 'Manage members', 'matrix:write': 'Adjust permission matrix', 'chat:use': 'Use chatbot',
    'llm:write': 'Configure LLM', 'plugin:write': 'Manage plugins', 'audit:read': 'View audit log',
    // sidebar IA §11: defect write action (S9 seed grants testing/development/admin; rbacDeniedText tooltips)
    'defect:write': 'Manage defects',
  },
  setting: {
    'llm.base': 'LLM Base URL', 'llm.key': 'LLM API Key', 'llm.model': 'LLM Model',
    'llm.mask': 'LLM egress mask (regex per line)', 'ci.webhook': 'CI Webhook URL',
    'probe.disabled': 'Disabled probes', 'agent.cli_path': 'Claude CLI path',
    'agent.model': 'Agent model', 'agent.max_budget_usd': 'Budget per run (USD)',
  },
  common: {
    login: 'Sign in', email: 'Email', password: 'Password', logout: 'Sign out', settings: 'Settings',
    allProjects: 'All projects', manageProjects: 'Manage projects →', projectScope: 'Global project scope',
    settingsSections: 'Sections', noSections: 'No settings sections available for your role. Contact an administrator.',
    language: 'Language', openNav: 'Open navigation', activeGroup: 'Active group',
    collapseSidebar: 'Collapse sidebar', expandSidebar: 'Expand sidebar',
    requestFailed: 'Request failed',
  },
  // Error-code namespace (error-code spec §5.2): keys verbatim from the backend
  // errcode registry; values mirror the registered English templates. Templates
  // with interpolation placeholders ({err}/{action}…) are reduced to their
  // static wording — a parameterless t() drops placeholders, which would render
  // dangling punctuation. Keep in sync with zh-CN.ts.
  // T8 full coverage: all 50 registry codes (internal/errcode/codes.go);
  // both locale files share the exact same err.* key set.
  err: {
    AUTH_UNAUTHENTICATED: 'authentication required or session expired',
    AUTH_INVALID_CREDENTIALS: 'invalid email or password',
    PERM_DENIED: 'permission denied',
    VALIDATION_INVALID_BODY: 'invalid request body',
    VALIDATION_MISSING_PARAM: 'missing required parameter',
    VALIDATION_INVALID_PARAM: 'invalid parameter',
    NOT_FOUND: 'resource not found',
    INTERNAL_ERROR: 'internal error',
    UPSTREAM_UNAVAILABLE: 'upstream service error',
    FEATURE_NOT_FOUND: 'feature not found',
    REPO_NOT_FOUND: 'repo not found',
    PIPELINE_NOT_FOUND: 'pipeline not found',
    PERCEPTION_RUNNING: 'perception already queued or running for repo',
    DESIGN_NOT_FOUND: 'design not found',
    DESIGN_DUPLICATE_KEY: 'design with same key exists in repo',
    DEFECT_NOT_FOUND: 'defect not found', DEFECT_STATE_INVALID: 'defect state does not allow this transition',
    GATE_ROLE_REQUIRED: 'gate requires role to confirm',
    CONFLICT: 'conflict',
    RATE_LIMITED: 'rate limited',
    FEATURE_STATE_INVALID: 'feature state does not allow this transition',
    REPO_FILE_NOT_FOUND: 'file not found',
    REPO_FILE_PATH_TRAVERSAL: 'path escapes repository root',
    REPO_FILE_BINARY: 'binary file not supported',
    REPO_FILE_TOO_LARGE: 'file exceeds 10MB limit',
    PIPELINE_ALREADY_RUNNING: 'repo already has a running pipeline',
    PIPELINE_STATE_INVALID: 'pipeline status does not match the expected state',
    PIPELINE_STAGE_ADVANCE_FAILED: 'pipeline advanced but feature stage failed',
    PERCEPTION_NOT_FOUND: 'no perception task for repo',
    KB_NOT_FOUND: 'no knowledge base docs for repo (run perception first)',
    TEMPLATE_NOT_FOUND: 'template not found',
    SPRINT_NOT_FOUND: 'sprint not found',
    SYSREQ_NOT_FOUND: 'system requirement not found',
    SPEC_VERSION_NOT_FOUND: 'spec version not found',
    SPEC_NOT_FROZEN: 'shard has no frozen spec',
    ARTIFACT_REPORT_MISSING: 'stage report missing',
    ARTIFACT_SPEC_MISSING: 'spec artifact missing',
    ARTIFACT_PLAN_MISSING: 'plan artifact missing',
    RUN_NOT_FOUND: 'run/gate node not found',
    RUN_STATE_INVALID: 'run status not pausable',
    GATE_NOT_WAITING: 'node not in gate-waiting state',
    GATE_REASON_REQUIRED: 'rejection reason required',
    SNAPSHOT_NOT_FOUND: 'snapshot not found',
    PRD_NOT_FOUND: 'PRD not found',
    PLUGIN_REGISTRY_NOT_FOUND: 'plugin registry not found',
    PLUGIN_NOT_FOUND: 'plugin not found',
    PLUGIN_MARKETPLACE_INVALID: 'marketplace.json invalid',
    GROUP_NOT_FOUND: 'group not found',
    SETTING_UNKNOWN_KEY: 'unknown setting key',
    GRAY_PERCENT_INVALID: 'gray percent must be 0-100',
  },
  // Code browser drawer (Task 4A: Shiki highlight / file tree / truncation notice)
  repoBrowser: {
    browse: 'Browse Code', fileTree: 'File Tree', fileCount: '{n} files',
    empty: 'No file index yet — run a perception scan first', noFileSelected: 'Select a file on the left to view it',
    truncated: 'File exceeds 1MB — showing the first 1MB only', close: 'Close', lines: '{n} lines',
    loadFailed: 'Failed to load',
  },
  // Enum/database design pages (design materials v2 Task 7): CRUD/JSON validation/draft confirm
  designs: {
    createEnum: 'New Enum Design', editEnum: 'Edit Enum Design',
    createDatabase: 'New Database Design', editDatabase: 'Edit Database Design',
    name: 'Name', code: 'Code', description: 'Description',
    values: 'Values', valuesJson: 'Values JSON',
    tables: 'Tables', tablesJson: 'Tables JSON',
    repo: 'Repo', database: 'Database', noDatabase: 'None', status: 'Status',
    draft: 'Draft', confirmed: 'Confirmed', aiGenerated: 'AI Generated',
    edit: 'Edit', del: 'Delete', confirmBtn: 'Confirm', rejectBtn: 'Reject',
    cancel: 'Cancel', save: 'Save', register: 'Add one', clearSearch: 'Clear search',
    requiredHint: '* Required',
    namePh: 'e.g. Account status', codePh: 'e.g. AccountStatus', dbNamePh: 'e.g. core_banking',
    searchEnum: 'Search name / code / description', searchDatabase: 'Search name / description',
    emptyEnum: 'No enum designs yet', emptyDatabase: 'No database designs yet',
    emptyFiltered: 'No matching designs — they may have been deleted',
    errName: 'Name is required', errCode: 'Code is required', errRepo: 'Select a repo', errJson: 'Invalid JSON',
    rejectTitle: 'Reject design', rejectText: 'Rejecting deletes this design: {name}',
    deleteTitle: 'Delete design', deleteTextEnum: 'Delete enum design {name}?', deleteTextDatabase: 'Delete database design {name}?',
  },
  // AI perception entry (Task 10): Repos row dispatch + latest polling + draft jump
  perceive: {
    action: 'AI Perception', running: 'Perceiving…', viewDrafts: 'View Drafts',
    doneToast: 'Perception done: design drafts ready', goConfirm: 'Confirm',
    failed: 'Perception failed', timeout: 'Perception is taking unusually long; polling stopped, retry later',
  },
  // Stat cards (Dashboard/Pipelines stats migration): metric titles
  stats: {
    featureTotal: 'Total features', running: 'Running', waitingReview: 'Awaiting review',
    failedToday: 'Failed today', doneToday: 'Done today',
  },
  // System-requirements page + Feature executions tab (sidebar IA S6, spec §4/§5)
  sysreq: {
    filterAll: 'All', filterRunning: 'Running',
    colFeature: 'Feature', colRepo: 'Repo', colTitle: 'SR Title', colSource: 'Source',
    colVersions: 'Spec Versions', colRunning: 'Running',
    searchPh: 'Search feature / repo / title',
    emptyGuide: 'No system requirements yet — split them in a feature detail page (requirement items × microservices).',
    goFeatures: 'Go to Features',
    emptyFiltered: 'No system requirements under the current filter',
    execTab: 'Executions',
    execNew: 'New Pipeline',
    execColPipeline: 'Pipeline', execColStage: 'Stage', execColStatus: 'Status', execColTime: 'Time',
    execEmpty: 'No pipelines for this feature yet — dispatch the frozen spec to an agent for coding, tests and report.',
    execLoadFailed: 'Failed to load pipelines', retry: 'Retry',
  },
  // Knowledge Base page (sidebar IA §5, S7)
  kb: {
    emptyGuide: 'No KB documents yet — run perception indexing on a repo to generate the README / SUMMARY / ARCHITECTURE / FILE_INDEX set.',
    goRepos: 'Go to Repos',
    repoList: 'Repositories',
    docTabs: 'Document kind',
    docUnit: 'docs',
  },
  // Defects domain (sidebar IA S6-S10): source/flow action copy consumed by the S10 pages;
  // severity/status badge copy lives in labels.ts (single display source).
  // flow.wont_fix aligns with status.wont_fix (underscored, matching the status value).
  defect: {
    severity: { blocker: 'Blocker', major: 'Major', minor: 'Minor' },
    status: { open: 'Open', in_progress: 'In Progress', fixed: 'Fixed', verified: 'Verified', wont_fix: "Won't Fix" },
    source: { manual: 'Manual', pipeline: 'Pipeline' },
    flow: { start: 'Start', fix: 'Mark Fixed', verify: 'Verify', reopen: 'Reopen', wont_fix: "Won't Fix" },
  },
  // Org page (sidebar IA §12): the menuvis tab is new code and i18n'd from day one;
  // the two pre-existing tab labels stay hardcoded per §14.7 i18n debt batch.
  org: {
    menuVisTab: 'Menu Visibility',
  },
}
