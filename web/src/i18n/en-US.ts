// en-US dictionary (spec 2026-11-11-i18n): display translations; DB stores English keys.
export default {
  menu: {
    dashboard: 'Dashboard', features: 'Features', pipelines: 'Pipelines', apis: 'APIs',
    'redis-keys': 'Cache Design', 'enum-designs': 'Enum Designs', 'database-designs': 'Database Designs',
    'test-cases': 'Test Cases', sprints: 'Sprints', releases: 'Releases',
    chat: 'Chat', llm: 'Model Settings', repos: 'Services & Repos', databases: 'Databases',
    probes: 'Probes', templates: 'Templates', plugins: 'Plugins', org: 'Organization & Roles',
    projects: 'Projects', audit: 'Audit Log',
  },
  group: { product: 'Product', development: 'Development', testing: 'Testing', operations: 'Operations', architect: 'Architect' },
  action: {
    'feature:read': 'View features', 'feature:write': 'Edit features & workflow', 'prd:write': 'Edit PRD & specs',
    'entity:write': 'Manage assets', 'gate:confirm': 'Approve gates', 'testcase:write': 'Manage test cases',
    'org:write': 'Manage members', 'matrix:write': 'Adjust permission matrix', 'chat:use': 'Use chatbot',
    'llm:write': 'Configure LLM', 'plugin:write': 'Manage plugins', 'audit:read': 'View audit log',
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
    language: 'Language', openNav: 'Open navigation',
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
}
