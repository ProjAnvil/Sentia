// en-US dictionary (spec 2026-11-11-i18n): display translations; DB stores English keys.
export default {
  menu: {
    dashboard: 'Dashboard', features: 'Features', pipelines: 'Pipelines', apis: 'APIs',
    'redis-keys': 'Cache Design', 'test-cases': 'Test Cases', sprints: 'Sprints', releases: 'Releases',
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
    language: 'Language',
  },
  // Code browser drawer (Task 4A: Shiki highlight / file tree / truncation notice)
  repoBrowser: {
    browse: 'Browse Code', fileTree: 'File Tree', fileCount: '{n} files',
    empty: 'No file index yet — run a perception scan first', noFileSelected: 'Select a file on the left to view it',
    truncated: 'File exceeds 1MB — showing the first 1MB only', close: 'Close', lines: '{n} lines',
    loadFailed: 'Failed to load',
  },
}
