import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
  { path: '/login', component: () => import('./views/Login.vue') },
  {
    path: '/',
    component: () => import('./views/Layout.vue'),
    children: [
      { path: '', component: () => import('./views/Dashboard.vue') },
      { path: 'features', component: () => import('./views/Features.vue') },
      // Create page (2026-11-21 ruling): ONE entry hosting both manual entry and PRD
      // upload — a full page, not the two small modals the list used to open.
      { path: 'features/new', component: () => import('./views/FeaturesNew.vue') },
      // Human-key cutover (direct, no redirects): detail routes nest under the project and
      // address entities by key — /projects/P0001/features/F0007. Detail components resolve
      // keys → numeric ids through the existing list APIs (ui/entityKeys.ts); API calls keep
      // using numeric ids. The static 'projects' redirect below only matches the bare
      // /projects path (different depth), so no conflict with 'projects/:pkey'.
      { path: 'projects/:pkey', component: () => import('./views/ProjectDetail.vue') },
      { path: 'projects/:pkey/features/:fkey', component: () => import('./views/FeatureDetail.vue') },
      { path: 'projects/:pkey/defects/:dkey', component: () => import('./views/DefectDetail.vue') },
      { path: 'projects/:pkey/pipelines/:plkey', component: () => import('./views/PipelineDetail.vue') },
      // System requirements page (docs-unification 2026-11-20): a system requirement IS its spec
      // document — the unified docs browser (spec kind); ?sr=<SR key> opens a row's detail panel
      { path: 'system-requirements', component: () => import('./views/SystemRequirements.vue') },
      // Tasks page (docs-unification 2026-11-20): the plan documents of system requirements —
      // the same unified docs browser (plan kind)
      { path: 'tasks', component: () => import('./views/Tasks.vue') },
      // Implementation page (dev module, 2026-11-19): my assigned system requirements + one-click dispatch
      { path: 'implementation', component: () => import('./views/Implementation.vue') },
      // Workflows page (2026-11-15): the global B1-B8 run list — waiting gates first,
      // expandable chain per run, gate assignment (approval itself stays on FeatureDetail)
      { path: 'workflows', component: () => import('./views/Workflows.vue') },
      // Workflow followers: read-only change feed + node comments for watchers,
      // follower management for participants.
      { path: 'watched-workflows', component: () => import('./views/WatchedWorkflows.vue') },
      // Group kanban boards (2026-11-19-kanban-group-board): role-perspective read-only
      // staging of BR/SR/DF lifecycles; ?view=pm|dev|qa & ?mine=1 carry the board state.
      { path: 'kanban', component: () => import('./views/Kanban.vue') },
      // sidebar IA §4 → docs-unification 2026-11-20: the global /pipelines list address lands on
      // the system-requirements docs page; the runs view itself now lives on /implementation
      // (2026-11-22). Pipeline detail lives at /projects/:pkey/pipelines/:plkey (human-key cutover).
      { path: 'pipelines', redirect: '/system-requirements' },
      // Implementation wizard (2026-11-22): the dispatch entry moved from /pipelines/new
      // (cut clean per the no-transition-layers ruling) — FeatureDetail and the runs
      // list both point here; stays project-agnostic until a feature is picked.
      { path: 'implementation/new', component: () => import('./views/ImplementationNew.vue') },
      { path: 'apis', component: () => import('./views/APIs.vue') },
      // Design pages renamed to /design/* (platform hardening §3: URLs must not leak the
      // redis-keys implementation noun; the essence is cache design). Legacy paths removed
      // outright (user ruling 2026-11-17: no redirect — direct cutover).
      { path: 'design/cache', component: () => import('./views/RedisKeys.vue') },
      { path: 'design/enum', component: () => import('./views/EnumDesigns.vue') },
      { path: 'design/db', component: () => import('./views/DatabaseDesigns.vue') },
      // One detail page for all four design kinds, addressed by its own DS design id. Static
      // list paths above win the match; isActive() keeps the owning design menu highlighted.
      { path: 'design/:kind/:designId', component: () => import('./views/designs/DesignDetail.vue'), props: true },
      { path: 'test-cases', component: () => import('./views/TestCases.vue') },
      { path: 'test-cases/:tkey', component: () => import('./views/TestCaseDetail.vue') },
      // Defects (sidebar IA §11): list + detail; menu sits between test-cases and releases
      { path: 'defects', component: () => import('./views/Defects.vue') },
      // Human gate for review-agent findings: one draft per topic, evidence cards
      // deep-link into /materials/repos/:key?tab=code&path=...&line=...
      { path: 'defects/drafts', component: () => import('./views/DefectDrafts.vue') },
      { path: 'sprints', component: () => import('./views/Sprints.vue') },
      { path: 'releases', component: () => import('./views/Releases.vue') },
      { path: 'execgov/runs', component: () => import('./views/execgov/ExecutionOverview.vue') },
      { path: 'chat', component: () => import('./views/Chat.vue') },
      // Knowledge base page (sidebar IA §5): repo-grouped doc browsing (GET /kb aggregate)
      { path: 'knowledge-base', component: () => import('./views/KnowledgeBase.vue') },
      // Materials domain (sidebar IA §2): projects/repos/databases leave the settings
      // area and become top-level /materials/* pages reusing the same view components.
      { path: 'materials/projects', component: () => import('./views/Projects.vue') },
      { path: 'materials/repos', component: () => import('./views/Repos.vue') },
      // Repository detail (repo-jump convergence): human-key addressed, two tabs
      // (repository knowledge / browse code). Shares the /materials/repos prefix
      // so the sidebar keeps the Repos entry active on the detail page.
      { path: 'materials/repos/:key', component: () => import('./views/RepoDetail.vue') },
      { path: 'materials/databases', component: () => import('./views/Databases.vue') },
      // Org chart (2026-11-21 ruling): leaves Settings for its own sidebar entry under
      // the metadata group — admin + project_admin see it (menu RequiredAction
      // material:write); the page renders read-only without org:write. Direct cutover,
      // no redirect from the old /settings/org (user ruling: cut clean).
      { path: 'org', component: () => import('./views/org/OrgManage.vue') },
      {
        path: 'settings',
        component: () => import('./views/Settings.vue'),
        redirect: '/settings/general',
        children: [
          // General (spec 2026-11-13 §C): interface language; default landing — feature:read, visible to all roles
          { path: 'general', component: () => import('./views/settings/General.vue') },
          // KB settings (S4.4): catalog-driven view under the Settings AI group.
          { path: 'kb-config', component: () => import('./views/settings/KBConfig.vue') },
          { path: 'document-parsing', component: () => import('./views/settings/DocumentParsing.vue') },
          // Chat Settings (2026-12): admin-owned org-wide agent tool baseline.
          { path: 'chat', component: () => import('./views/settings/ChatSettings.vue') },
          { path: 'execgov', component: () => import('./views/settings/ExecutionGovernance.vue') },
          // Index Maintenance (2026-12-06): product-facing name for the sense loop; lives under
          // System → Self Maintenance and keeps the repo.senseIntervalMinutes setting key.
          { path: 'index-maintenance', component: () => import('./views/settings/IndexMaintenance.vue') },
          { path: 'integrations', component: () => import('./views/settings/Integrations.vue') },
          // the three material sections moved to /materials/* — old deep links keep working via redirect
          { path: 'repos', redirect: '/materials/repos' },
          { path: 'databases', redirect: '/materials/databases' },
          { path: 'probes', component: () => import('./views/Probes.vue') },
          { path: 'templates', component: () => import('./views/Templates.vue') },
          { path: 'plugins', component: () => import('./views/settings/Plugins.vue') },
          // Roles & Permissions (2026-11-21): what stayed in Settings when the org tree
          // left — the role×action matrix + menu-visibility tabs (matrix:write, admin-only).
          { path: 'permissions', component: () => import('./views/Permissions.vue') },
          { path: 'projects', redirect: '/materials/projects' },
          { path: 'audit', component: () => import('./views/Audit.vue') },
        ],
      },
      // legacy paths redirect into the /settings sections (materials three → /materials/*)
      { path: 'repos', redirect: '/materials/repos' },
      { path: 'databases', redirect: '/materials/databases' },
      { path: 'templates', redirect: '/settings/templates' },
      { path: 'probes', redirect: '/settings/probes' },
      { path: 'audit', redirect: '/settings/audit' },
      { path: 'projects', redirect: '/materials/projects' },
      // Route-level 404 (review P1): inside Layout so logged-in users keep navigation;
      // the auth guard still sends anonymous users to /login. Must stay LAST.
      { path: '/:pathMatch(.*)*', component: () => import('./views/NotFound.vue') },
    ],
  },
  // Onboarding routes (spec UI §2.1): full-screen pages outside Layout.
  // /first-login is forced (no dismissal); /onboard is skippable via localStorage.
  { path: '/onboard', component: () => import('./views/Onboard.vue') },
  { path: '/first-login', component: () => import('./views/FirstLogin.vue') },
]

const router = createRouter({ history: createWebHistory(), routes })

// Post-deploy stale-chunk fallback (review P1 + final I-1): a lazy route import fails with a
// stale-chunk message after the app version that served the current document was replaced. A
// full reload picks up the new asset set and re-lands on the intended route. Detection lives
// in routerNav.ts (unit-tested); vite:preloadError covers the __vitePreload wrapper path that
// fires BEFORE the router ever sees an error (CSS preload failures).
// One page load can report the same stale asset through both hooks. A shared
// guard prevents a double reload, which can re-raise the browser window twice.
let staleReloadInFlight = false
function reloadForStaleChunk(path: string) {
  if (staleReloadInFlight) return
  if (bumpStaleReloadCount(sessionStorage) > STALE_RELOAD_LIMIT) return
  staleReloadInFlight = true
  window.location.assign(path)
}

router.onError((error, to) => {
  if (to && isStaleChunkError(String(error?.message || ''))) {
    reloadForStaleChunk(to.fullPath)
  }
})
window.addEventListener('vite:preloadError', (e) => {
  e.preventDefault()
  reloadForStaleChunk(router.currentRoute.value.fullPath)
})

// Onboarding guard (spec UI §1): decision table lives in routerNav.ts (unit-tested
// there). Neither stores/auth (fetchMe) nor api/http (401 redirect) statically imports
// this module back — both pull the router dynamically — so this import is cycle-free
// at module scope (previously the http→router edge closed the loop).
import { useAuth } from './stores/auth'
import { decideNav, isStaleChunkError, onboardDismissed, bumpStaleReloadCount, STALE_RELOAD_LIMIT } from './routerNav'

router.beforeEach((to) => {
  const auth = useAuth()
  return decideNav(to.path, {
    token: localStorage.getItem('sentia_token'),
    credentialState: auth.user?.credential_state ?? null,
    firstRun: auth.firstRun,
    onboardDismissed: onboardDismissed(),
  })
})

export default router
