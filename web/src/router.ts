import { createRouter, createWebHistory } from 'vue-router'

const routes = [
  { path: '/login', component: () => import('./views/Login.vue') },
  {
    path: '/',
    component: () => import('./views/Layout.vue'),
    children: [
      { path: '', component: () => import('./views/Dashboard.vue') },
      { path: 'features', component: () => import('./views/Features.vue') },
      { path: 'features/:id', component: () => import('./views/FeatureDetail.vue') },
      { path: 'pipelines', component: () => import('./views/Pipelines.vue') },
      { path: 'pipelines/new', component: () => import('./views/PipelinesNew.vue') },
      { path: 'pipelines/:id', component: () => import('./views/PipelineDetail.vue') },
      { path: 'apis', component: () => import('./views/APIs.vue') },
      { path: 'redis-keys', component: () => import('./views/RedisKeys.vue') },
      { path: 'enum-designs', component: () => import('./views/EnumDesigns.vue') },
      { path: 'database-designs', component: () => import('./views/DatabaseDesigns.vue') },
      { path: 'test-cases', component: () => import('./views/TestCases.vue') },
      { path: 'sprints', component: () => import('./views/Sprints.vue') },
      { path: 'releases', component: () => import('./views/Releases.vue') },
      { path: 'chat', component: () => import('./views/Chat.vue') },
      {
        path: 'settings',
        component: () => import('./views/Settings.vue'),
        redirect: '/settings/integrations',
        children: [
          { path: 'integrations', component: () => import('./views/settings/Integrations.vue') },
          { path: 'repos', component: () => import('./views/Repos.vue') },
          { path: 'databases', component: () => import('./views/Databases.vue') },
          { path: 'probes', component: () => import('./views/Probes.vue') },
          { path: 'templates', component: () => import('./views/Templates.vue') },
          { path: 'plugins', component: () => import('./views/settings/Plugins.vue') },
          { path: 'org', component: () => import('./views/Org.vue') },
          { path: 'projects', component: () => import('./views/Projects.vue') },
          { path: 'audit', component: () => import('./views/Audit.vue') },
        ],
      },
      // legacy paths redirect into the /settings sections
      { path: 'repos', redirect: '/settings/repos' },
      { path: 'databases', redirect: '/settings/databases' },
      { path: 'templates', redirect: '/settings/templates' },
      { path: 'probes', redirect: '/settings/probes' },
      { path: 'org', redirect: '/settings/org' },
      { path: 'audit', redirect: '/settings/audit' },
      { path: 'projects', redirect: '/settings/projects' },
    ],
  },
]

const router = createRouter({ history: createWebHistory(), routes })

router.beforeEach((to) => {
  if (to.path !== '/login' && !localStorage.getItem('sentia_token')) return '/login'
  return true
})

export default router
