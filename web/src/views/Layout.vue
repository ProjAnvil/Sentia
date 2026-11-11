<template>
  <div class="drawer lg:drawer-open">
    <input id="nav-drawer" type="checkbox" class="drawer-toggle" v-model="drawerOpen" />
    <div class="drawer-content flex flex-col min-h-screen">
      <!-- Skip to main content (P2-1 skip link) -->
      <a href="#main" class="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:top-2 focus:left-2 btn btn-sm btn-primary">跳到主内容</a>

      <!-- Top bar: title on the left; right side = project switcher (requirement 1) → LLM badge → group switch → user -->
      <header class="h-14 flex items-center justify-between px-6 border-b border-base-300 bg-base-100">
        <!-- shrink-0: below lg the right cluster has many controls; without protection the left cluster collapses to 0 width and the ☰ toggle gets covered and unclickable -->
        <div class="flex items-center gap-3 min-w-0 shrink-0">
          <label for="nav-drawer" class="btn btn-ghost btn-sm lg:hidden"><span aria-hidden="true">☰</span><span class="sr-only">{{ t('common.openNav') }}</span></label>
          <span class="font-semibold truncate">{{ title }}</span>
        </div>
        <div class="flex items-center gap-3">
          <!-- Global project switcher (materials-to-specs §4.1): the global working context, not a page-level filter -->
          <div class="dropdown dropdown-end">
            <div tabindex="0" role="button" class="btn btn-xs btn-outline gap-1.5 max-w-56" :aria-label="t('common.projectScope')">
              <span class="truncate">{{ currentProjectName }}</span>
              <span class="text-xs opacity-60">▾</span>
            </div>
            <ul tabindex="0" class="dropdown-content menu bg-base-100 rounded-box z-30 p-1 shadow border border-base-200 min-w-48 max-h-72 overflow-y-auto">
              <li>
                <button :class="{ active: project.projectId === 0 }" @click="pickProject(0)">{{ t('common.allProjects') }}</button>
              </li>
              <li v-for="p in project.projects" :key="p.id">
                <button :class="{ active: project.projectId === p.id }" @click="pickProject(p.id)">{{ p.name }}</button>
              </li>
              <li class="border-t border-base-200 mt-1">
                <button class="text-primary" @click="router.push('/settings/projects')">{{ t('common.manageProjects') }}</button>
              </li>
            </ul>
          </div>
          <!-- LLM badge noise reduction (P2-4): visible and clickable only to configurators (llm:write / admin) -->
          <button
            v-if="canConfigureLlm"
            class="btn btn-xs btn-ghost gap-1.5"
            :title="auth.llmAvailable ? 'LLM 已接入' : 'LLM 未配置（规则降级）'"
            @click="router.push('/settings/integrations')"
          >
            <!-- status component with an inline ternary: a single boolean, only here, not extracted into labels.ts -->
            <span class="status" :class="auth.llmAvailable ? 'status-success' : 'status-warning'"></span>
            LLM
          </button>
          <select
            v-if="auth.groups.length"
            class="select select-bordered select-xs w-28"
            :value="auth.user?.active_group"
            @change="(e: Event) => auth.switchGroup((e.target as HTMLSelectElement).value)"
          >
            <option v-for="g in auth.groups" :key="g" :value="g">{{ groupName(g) }}</option>
          </select>
          <!-- Language switch (i18n spec): zh-CN default; en-US takes effect immediately and persists -->
          <select
            class="select select-bordered select-xs w-20"
            :aria-label="t('common.language')"
            :value="locale"
            @change="(e: Event) => setLocale((e.target as HTMLSelectElement).value as 'zh-CN' | 'en-US')"
          >
            <option value="zh-CN">中文</option>
            <option value="en-US">English</option>
          </select>
          <span class="text-sm">{{ auth.user?.name }}</span>
          <button class="btn btn-ghost btn-xs" @click="logout">{{ t('common.logout') }}</button>
        </div>
      </header>

      <main id="main" class="flex-1 overflow-y-auto p-6 bg-base-200">
        <!-- :key = current project: switching projects remounts the page component so list data reloads for the new scope (§4.1) -->
        <router-view :key="project.projectId" />
      </main>
    </div>

    <!-- Side nav: drawer below <lg (auto-collapses on route change), persistent ≥lg; items from GET /menus (RBAC v2 single source of truth), static array as fallback -->
    <div class="drawer-side z-40">
      <label for="nav-drawer" class="drawer-overlay" aria-hidden="true"></label>
      <aside class="w-56 shrink-0 bg-base-100 border-r border-base-300 flex flex-col">
        <div class="h-14 flex items-center px-5 text-xl font-bold text-primary">Sentia</div>
        <nav class="menu px-2 gap-1 overflow-y-auto" aria-label="主导航">
          <li v-for="item in navItems" :key="item.path">
            <router-link
              :to="item.path"
              :class="{ active: isActive(item.path), 'opacity-50': item.denied, 'rounded-lg': true }"
              :aria-disabled="item.denied || undefined"
              :title="item.denied || undefined"
              @click="drawerOpen = false"
            >{{ item.name }}</router-link>
          </li>
        </nav>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { setLocale } from '../i18n'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'
import { rbacDeniedText, menuLabel, groupName } from '../ui/labels'

const { t, locale } = useI18n()
const auth = useAuth()
const project = useProject()
const route = useRoute()
const router = useRouter()

// Drawer nav below <lg (daisyUI drawer): open/close driven by the #nav-drawer checkbox; collapses on route change
// (on mobile, picking a menu auto-closes; ≥lg lg:drawer-open keeps the sidebar persistent, checkbox uninvolved)
const drawerOpen = ref(false)
watch(
  () => route.fullPath,
  () => {
    drawerOpen.value = false
  },
)

// Menu key ↔ route (RBAC v2: /menus sends only key/label/group; the path mapping is maintained in the frontend)
const MENU_PATHS: Record<string, string> = {
  dashboard: '/', features: '/features', pipelines: '/pipelines', apis: '/apis',
  'redis-keys': '/redis-keys', 'enum-designs': '/enum-designs', 'database-designs': '/database-designs',
  'test-cases': '/test-cases', sprints: '/sprints',
  releases: '/releases', chat: '/chat',
}
// Static fallback (when /menus is unavailable): everyone gets business sections + Q&A grayed out (B2 policy)
const FALLBACK = [
  { key: 'dashboard', label: '仪表盘' }, { key: 'features', label: '功能(Feature)' },
  { key: 'pipelines', label: '执行流水线' }, { key: 'apis', label: 'API 接口' },
  { key: 'redis-keys', label: '缓存设计' }, { key: 'enum-designs', label: '枚举设计' },
  { key: 'database-designs', label: '数据库设计' }, { key: 'test-cases', label: '测试用例' },
  { key: 'sprints', label: '迭代' }, { key: 'releases', label: '发布记录' },
  { key: 'chat', label: 'Chatbot' },
]

const mainMenu = computed(() => {
  const rows = auth.mainMenus.length
    ? auth.mainMenus.map((m) => ({ key: m.key, name: menuLabel(m.key, m.label) }))
    : FALLBACK
  return rows.filter((m) => MENU_PATHS[m.key]).map((m) => ({ ...m, path: MENU_PATHS[m.key] }))
})
// Settings entry: visible if any settings section is (the main menu has no settings item; sections render inside the Settings page)
const hasSettings = computed(() => auth.settingMenus.length > 0 || !auth.menus.length)
const navItems = computed(() => {
  const items = mainMenu.value.map((m) => ({
    path: m.path,
    name: m.key === 'chat' ? menuLabel('chat', 'Chat') : m.name,
    denied: m.key === 'chat' && !auth.can('chat:use') ? rbacDeniedText(['chat:use']) : undefined,
  }))
  if (hasSettings.value) items.push({ path: '/settings', name: t('common.settings'), denied: undefined })
  return items
})

const isActive = (path: string) => (path === '/' ? route.path === '/' : route.path.startsWith(path))
const title = computed(() => navItems.value.find((m) => isActive(m.path))?.name || 'Sentia')

const currentProjectName = computed(
  () => project.projects.find((p) => p.id === project.projectId)?.name || t('common.allProjects'),
)
function pickProject(id: number) {
  project.setProject(id)
  // Collapse the dropdown (blurring the focused element closes it)
  ;(document.activeElement as HTMLElement | null)?.blur()
}

// P2-4 / RBAC v2: LLM configuration is system-administrator information — llm:write (admin passes through)
const canConfigureLlm = computed(() => auth.can('llm:write'))

onMounted(() => {
  if (!auth.user) auth.fetchMe().catch(() => {})
  project.ensureLoaded()
})

// ---------- ?project= two-way sync (§4.1/§9.5) ----------
function queryProjectId(): number {
  const q = route.query.project
  return Number(Array.isArray(q) ? q[0] : q) || 0
}

// URL → store: when ?project= appears explicitly and differs from the store (deep link/share/hand-edited address), the URL wins.
// The adopting flag suppresses this cycle's reverse write-back, avoiding "URL changed → adopted → written back from the stale store" flapping.
let adopting = false
watch(
  () => route.query.project,
  (q, old) => {
    if (q === old) return
    const id = Number(Array.isArray(q) ? q[0] : q) || 0
    if (id > 0 && id !== project.projectId) {
      adopting = true
      project.setProject(id)
      nextTick(() => (adopting = false))
    }
  },
)

// store → URL: a selected project is appended to the current page URL (replace, no history entry); "all projects" removes the param;
// navigation or query cleanup re-adds it automatically, keeping ?project= deep links usable everywhere. "All" is reachable only via the dropdown
// (deleting the URL param by hand counts as invalid and gets re-added).
watch(
  [() => project.projectId, () => route.fullPath],
  () => {
    if (adopting) return
    if (queryProjectId() === project.projectId) return
    const query: Record<string, any> = { ...route.query }
    if (project.projectId > 0) query.project = String(project.projectId)
    else delete query.project
    router.replace({ query })
  },
  { immediate: true },
)

async function logout() {
  await auth.logout()
  router.push('/login')
}
</script>
