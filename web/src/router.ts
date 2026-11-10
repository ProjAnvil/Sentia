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
      { path: 'projects', component: () => import('./views/Projects.vue') },
      { path: 'repos', component: () => import('./views/Repos.vue') },
      { path: 'apis', component: () => import('./views/APIs.vue') },
      { path: 'databases', component: () => import('./views/Databases.vue') },
      { path: 'redis-keys', component: () => import('./views/RedisKeys.vue') },
      { path: 'test-cases', component: () => import('./views/TestCases.vue') },
      { path: 'templates', component: () => import('./views/Templates.vue') },
      { path: 'sprints', component: () => import('./views/Sprints.vue') },
      { path: 'releases', component: () => import('./views/Releases.vue') },
      { path: 'probes', component: () => import('./views/Probes.vue') },
      { path: 'org', component: () => import('./views/Org.vue') },
      { path: 'audit', component: () => import('./views/Audit.vue') },
      { path: 'settings', component: () => import('./views/Settings.vue') },
      { path: 'chat', component: () => import('./views/Chat.vue') },
    ],
  },
]

const router = createRouter({ history: createWebHistory(), routes })

router.beforeEach((to) => {
  if (to.path !== '/login' && !localStorage.getItem('sentia_token')) return '/login'
  return true
})

export default router
