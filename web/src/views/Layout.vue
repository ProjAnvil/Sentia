<template>
  <div class="drawer lg:drawer-open">
    <input id="nav-drawer" type="checkbox" class="drawer-toggle" v-model="drawerOpen" />
    <div class="drawer-content flex flex-col min-h-screen">
      <!-- Skip to main content (P2-1 skip link) -->
      <a href="#main" class="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:top-2 focus:left-2 btn btn-sm btn-primary">{{ t('layout.skipToMain') }}</a>

      <!-- Slim header (sidebar IA §2/D6): ☰ + page title + LLM badge only — project/language/user moved into the aside -->
      <header class="h-14 flex items-center justify-between px-6 border-b border-base-300 bg-base-100">
        <!-- shrink-0: below lg the ☰ toggle must never be squeezed away by a long title -->
        <div class="flex items-center gap-3 min-w-0 shrink-0">
          <label for="nav-drawer" class="btn btn-ghost btn-sm lg:hidden"><span aria-hidden="true">☰</span><span class="sr-only">{{ t('common.openNav') }}</span></label>
          <span class="font-semibold truncate">{{ title }}</span>
        </div>
        <div class="flex items-center gap-3">
          <!-- LLM badge noise reduction (P2-4): visible and clickable only to configurators (llm:write / admin) -->
          <button
            v-if="canConfigureLlm"
            class="btn btn-xs btn-ghost gap-1.5"
            :title="auth.llmAvailable ? t('layout.llmOk') : t('layout.llmMissing')"
            @click="router.push('/settings/integrations')"
          >
            <!-- status component with an inline ternary: a single boolean, only here, not extracted into labels.ts -->
            <span class="status" :class="auth.llmAvailable ? 'status-success' : 'status-warning'"></span>
            LLM
          </button>
        </div>
      </header>

      <main id="main" class="flex-1 overflow-y-auto p-6 bg-base-200">
        <!-- :key = current project: switching projects remounts the page component so list data reloads for the new scope (§4.1) -->
        <router-view :key="project.projectId" />
      </main>
    </div>

    <!-- Side nav: drawer below <lg (auto-collapses on route change), persistent ≥lg with a w-56 ⇄ w-16 collapse rail.
         Items from GET /menus (RBAC v2 single source of truth), grouped per the sidebar IA spec §2; static array as fallback -->
    <!-- Rail-mode temporary lg:overflow-visible (§14.1): daisyUI gives drawer-side overflow-y:auto at ≥lg (clipping the x axis too),
         which would clip the rail flyout panel; the rail holds only ~10 icons and never needs that scroll, non-rail keeps the default scroll behavior -->
    <div class="drawer-side z-40" :class="isRail ? 'lg:overflow-visible' : ''">
      <label for="nav-drawer" class="drawer-overlay" aria-hidden="true"></label>
      <aside
      :class="isRail ? 'w-16' : 'w-56'"
      class="h-full shrink-0 bg-base-100 border-r border-base-300 flex flex-col transition-[width] duration-200 motion-reduce:transition-none"
      >
        <!-- Top area (h-14): logo → home, global project switcher, collapse toggle (≥lg only) -->
        <div class="h-14 shrink-0 flex items-center gap-1 px-2 border-b border-base-300">
          <router-link
            to="/"
            class="btn btn-ghost btn-sm btn-square text-primary shrink-0"
            :aria-label="t('menu.home')"
            @click="drawerOpen = false"
          >
            <Icon name="hexagon" :size="22" />
          </router-link>
          <!-- Global project switcher (materials-to-specs §4.1): the global working context, not a page-level filter -->
          <div
            v-if="!isRail"
            class="dropdown flex-1 min-w-0"
            @focusin="switcherOpen = true"
            @focusout="onSwitcherFocusout"
          >
            <div
              tabindex="0"
              role="button"
              class="btn btn-xs btn-outline gap-1.5 w-full justify-between"
              :aria-label="t('common.projectScope')"
              aria-haspopup="true"
              :aria-expanded="switcherOpen"
              aria-controls="nav-project-menu"
            >
              <span class="truncate">{{ currentProjectName }}</span>
              <span class="text-xs opacity-60">▾</span>
            </div>
            <ul id="nav-project-menu" tabindex="0" class="dropdown-content menu bg-base-100 rounded-box z-30 p-1 shadow border border-base-200 min-w-48 max-h-72 overflow-y-auto">
              <li>
                <button :class="{ active: project.projectId === 0 }" @click="pickProject(0)">{{ t('common.allProjects') }}</button>
              </li>
              <li v-for="p in project.projects" :key="p.id">
                <button :class="{ active: project.projectId === p.id }" @click="pickProject(p.id)">{{ p.name }}</button>
              </li>
              <li class="border-t border-base-200 mt-1">
                <button class="text-primary" @click="router.push('/materials/projects')">{{ t('common.manageProjects') }}</button>
              </li>
            </ul>
          </div>
          <button
            class="ms-auto hidden lg:inline-flex btn btn-ghost btn-xs btn-square shrink-0"
            :aria-label="isRail ? t('common.expandSidebar') : t('common.collapseSidebar')"
            :title="isRail ? t('common.expandSidebar') : t('common.collapseSidebar')"
            @click="toggleRail"
          >
            <Icon :name="isRail ? 'panel-left-open' : 'panel-left-close'" :size="18" />
          </button>
        </div>

        <!-- Grouped two-level nav (sidebar IA §2): group labels are li.menu-title non-links; design/materials groups
             are accordions in full mode, dropdown flyouts in rail mode (§14.1) — overflow must not clip the flyout there -->
        <nav
          class="menu px-2 py-2 gap-1 flex-1 min-h-0"
          :class="isRail ? 'overflow-visible' : 'overflow-y-auto'"
          :aria-label="t('layout.mainNav')"
        >
          <li v-if="nav.flow.length" class="menu-title" :class="{ 'sr-only': isRail }">{{ t('menu.group.flow') }}</li>
          <li v-for="item in nav.flow" :key="item.path">
            <router-link
              :to="item.path"
              :class="linkClass(item)"
              :aria-disabled="item.denied ? 'true' : undefined"
              :title="isRail ? undefined : item.denied || undefined"
              :data-tip="isRail ? item.name : undefined"
              @click="drawerOpen = false"
            >
              <Icon :name="item.icon" :size="18" class="shrink-0" />
              <span :class="{ 'sr-only': isRail }">{{ item.name }}</span>
            </router-link>
          </li>

          <!-- Design management group — two shapes (§14.1): rail = daisyUI dropdown flyout (pure CSS hover/focus-within,
               no JS open state; dropdown-end+dropdown-right opens the panel to the icon's right, bottom-aligned),
               full sidebar = native details accordion (daisyUI menu renders chevron + nested ul indent) unchanged -->
          <li
            v-if="nav.design.length"
            :class="isRail ? 'dropdown dropdown-hover dropdown-end dropdown-right' : undefined"
            @keydown.esc="onFlyoutEsc"
            @mouseenter="isRail && setFlyoutOpen('design', true)"
            @mouseleave="isRail && setFlyoutOpen('design', false)"
            @focusin="isRail && setFlyoutOpen('design', true)"
            @focusout="isRail && onFlyoutFocusout('design', $event)"
          >
            <template v-if="isRail">
              <!-- The [tabindex]:first-child trigger is the established daisyUI dropdown focus shape (same as the top project switcher);
                   no tooltip on the group name — the panel itself carries the menu-title header, avoiding tooltip/panel overlap -->
              <div
                tabindex="0"
                role="button"
                aria-haspopup="true"
                :aria-expanded="flyoutOpen.design"
                aria-controls="flyout-design"
                :aria-label="t('menu.design')"
              >
                <Icon name="drafting-compass" :size="18" class="shrink-0" />
                <span class="sr-only">{{ t('menu.design') }}</span>
              </div>
              <ul
                id="flyout-design"
                class="dropdown-content menu bg-base-100 rounded-box z-30 p-1 shadow border border-base-200 w-48 max-h-72 overflow-y-auto"
              >
                <li class="menu-title">{{ t('menu.design') }}</li>
                <li v-for="item in nav.design" :key="item.path">
                  <router-link
                    :to="item.path"
                    :class="flyoutLinkClass(item)"
                    :aria-disabled="item.denied ? 'true' : undefined"
                    :title="item.denied || undefined"
                    @click="onFlyoutChildClick"
                  >
                    <Icon :name="item.icon" :size="18" class="shrink-0" />
                    <span>{{ item.name }}</span>
                  </router-link>
                </li>
              </ul>
            </template>
            <details v-else :open="isGroupOpen('design')" @toggle="onGroupToggle('design', $event)">
              <summary>
                <Icon name="drafting-compass" :size="18" class="shrink-0" />
                <span>{{ t('menu.design') }}</span>
              </summary>
              <ul>
                <li v-for="item in nav.design" :key="item.path">
                  <router-link
                    :to="item.path"
                    :class="linkClass(item)"
                    :aria-disabled="item.denied ? 'true' : undefined"
                    :title="item.denied || undefined"
                    @click="drawerOpen = false"
                  >
                    <Icon :name="item.icon" :size="18" class="shrink-0" />
                    <span>{{ item.name }}</span>
                  </router-link>
                </li>
              </ul>
            </details>
          </li>

          <!-- Knowledge base (sidebar IA §2): standalone top-level item between the two accordions —
               the main.kb registry bucket renders as one link (same shape as Chat, minus the grayed state) -->
          <li v-if="nav.kb">
            <router-link
              :to="nav.kb.path"
              :class="linkClass(nav.kb)"
              :data-tip="isRail ? nav.kb.name : undefined"
              @click="drawerOpen = false"
            >
              <Icon :name="nav.kb.icon" :size="18" class="shrink-0" />
              <span :class="{ 'sr-only': isRail }">{{ nav.kb.name }}</span>
            </router-link>
          </li>

          <!-- Materials group (v-if: hidden entirely when the role sees no material rows) — same two shapes as design (§14.1) -->
          <li
            v-if="nav.materials.length"
            :class="isRail ? 'dropdown dropdown-hover dropdown-end dropdown-right' : undefined"
            @keydown.esc="onFlyoutEsc"
            @mouseenter="isRail && setFlyoutOpen('materials', true)"
            @mouseleave="isRail && setFlyoutOpen('materials', false)"
            @focusin="isRail && setFlyoutOpen('materials', true)"
            @focusout="isRail && onFlyoutFocusout('materials', $event)"
          >
            <template v-if="isRail">
              <div
                tabindex="0"
                role="button"
                aria-haspopup="true"
                :aria-expanded="flyoutOpen.materials"
                aria-controls="flyout-materials"
                :aria-label="t('menu.materials')"
              >
                <Icon name="boxes" :size="18" class="shrink-0" />
                <span class="sr-only">{{ t('menu.materials') }}</span>
              </div>
              <ul
                id="flyout-materials"
                class="dropdown-content menu bg-base-100 rounded-box z-30 p-1 shadow border border-base-200 w-48 max-h-72 overflow-y-auto"
              >
                <li class="menu-title">{{ t('menu.materials') }}</li>
                <li v-for="item in nav.materials" :key="item.path">
                  <router-link
                    :to="item.path"
                    :class="flyoutLinkClass(item)"
                    :aria-disabled="item.denied ? 'true' : undefined"
                    :title="item.denied || undefined"
                    @click="onFlyoutChildClick"
                  >
                    <Icon :name="item.icon" :size="18" class="shrink-0" />
                    <span>{{ item.name }}</span>
                  </router-link>
                </li>
              </ul>
            </template>
            <details v-else :open="isGroupOpen('materials')" @toggle="onGroupToggle('materials', $event)">
              <summary>
                <Icon name="boxes" :size="18" class="shrink-0" />
                <span>{{ t('menu.materials') }}</span>
              </summary>
              <ul>
                <li v-for="item in nav.materials" :key="item.path">
                  <router-link
                    :to="item.path"
                    :class="linkClass(item)"
                    :aria-disabled="item.denied ? 'true' : undefined"
                    :title="item.denied || undefined"
                    @click="drawerOpen = false"
                  >
                    <Icon :name="item.icon" :size="18" class="shrink-0" />
                    <span>{{ item.name }}</span>
                  </router-link>
                </li>
              </ul>
            </details>
          </li>

          <!-- Chat: last main-nav item (main.flow sort 7 per S6 seed); grayed without chat:use -->
          <li v-if="nav.chat">
            <router-link
              :to="nav.chat.path"
              :class="linkClass(nav.chat)"
              :aria-disabled="nav.chat.denied ? 'true' : undefined"
              :title="isRail ? undefined : nav.chat.denied || undefined"
              :data-tip="isRail ? nav.chat.name : undefined"
              @click="drawerOpen = false"
            >
              <Icon :name="nav.chat.icon" :size="18" class="shrink-0" />
              <span :class="{ 'sr-only': isRail }">{{ nav.chat.name }}</span>
            </router-link>
          </li>
        </nav>

        <!-- Footer (sidebar IA §2/D6): settings link · group select · user row with logout
             (language select moved to Settings → General, spec 2026-11-13 §C) -->
        <div class="border-t border-base-300 shrink-0 p-2 flex flex-col gap-1">
          <template v-if="!isRail">
            <router-link
              v-if="hasSettings"
              to="/settings"
              class="flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm hover:bg-base-200"
              :class="{ 'bg-base-200/70': isActive('/settings') }"
              @click="drawerOpen = false"
            >
              <Icon name="settings" :size="18" class="shrink-0" />
              <span>{{ t('common.settings') }}</span>
            </router-link>
            <select
              v-if="auth.groups.length"
              class="select select-bordered select-xs w-full"
              :aria-label="t('common.activeGroup')"
              :value="auth.user?.active_group"
              @change="(e: Event) => auth.switchGroup((e.target as HTMLSelectElement).value)"
            >
              <option v-for="g in auth.groups" :key="g" :value="g">{{ groupName(g) }}</option>
            </select>
            <div class="flex items-center gap-2 px-1 pt-1 min-w-0">
              <Icon name="circle-user-round" :size="18" class="shrink-0 opacity-70" />
              <!-- User name + a smaller role line beneath (2026-11-18): active group name; admins read Administrator -->
              <div class="flex-1 min-w-0 leading-tight">
                <div class="text-sm truncate">{{ auth.user?.name }}</div>
                <div class="text-xs text-base-content/50 truncate">{{ roleLabel }}</div>
              </div>
              <button class="btn btn-ghost btn-xs shrink-0" @click="logout">{{ t('common.logout') }}</button>
            </div>
          </template>
          <template v-else>
            <!-- Rail footer: icon-only squares with tooltips; selects hidden until expanded -->
            <router-link
              v-if="hasSettings"
              to="/settings"
              class="btn btn-ghost btn-sm btn-square tooltip tooltip-right mx-auto"
              :class="{ 'text-primary': isActive('/settings') }"
              :data-tip="t('common.settings')"
              @click="drawerOpen = false"
            >
              <Icon name="settings" :size="18" />
            </router-link>
            <span class="inline-flex justify-center py-1.5 tooltip tooltip-right mx-auto" :data-tip="auth.user?.name">
              <Icon name="circle-user-round" :size="18" class="opacity-70" />
              <span class="sr-only">{{ auth.user?.name }}</span>
            </span>
            <button
              class="btn btn-ghost btn-xs btn-square tooltip tooltip-right mx-auto"
              :aria-label="t('common.logout')"
              :data-tip="t('common.logout')"
              @click="logout"
            >
              <Icon name="log-out" :size="16" />
            </button>
          </template>
        </div>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'
import { rbacDeniedText, menuLabel, groupName } from '../ui/labels'
// Sidebar footer role line: active group name, admins read the Administrator label
const roleLabel = computed(() =>
  auth.user?.is_admin ? groupName('admin') : groupName(auth.user?.active_group || ''),
)
import Icon from '../ui/Icon.vue'

const { t } = useI18n()
const auth = useAuth()
const project = useProject()
const route = useRoute()
const router = useRouter()

// ---------- <lg drawer (daisyUI): unchanged behavior — checkbox-driven, closes on route change ----------
const drawerOpen = ref(false)
watch(
  () => route.fullPath,
  () => {
    drawerOpen.value = false
  },
)

// ---------- menu registry → grouped nav (sidebar IA §2) ----------
// Menu key ↔ route (RBAC v2: /menus sends only key/label/group; the path mapping is maintained in the frontend).
// pipelines keeps its mapping only for the disabled registry row's potential rollback — its route redirects.
const MENU_PATHS: Record<string, string> = {
  features: '/features', 'system-requirements': '/system-requirements', workflows: '/workflows', pipelines: '/pipelines', apis: '/apis',
  // Menu KEYS stay the RBAC matrix's historical ids; only the mapped page paths moved to
  // /design/* (platform hardening §3 rename).
  'redis-keys': '/design/cache', 'enum-designs': '/design/enum', 'database-designs': '/design/db',
  'test-cases': '/test-cases', defects: '/defects', sprints: '/sprints',
  releases: '/releases', chat: '/chat', 'knowledge-base': '/knowledge-base',
  projects: '/materials/projects', repos: '/materials/repos', databases: '/materials/databases',
}
// Icon per menu key (spec §2 lucide map; Icon.vue falls back to a placeholder circle for unknown names)
const MENU_ICONS: Record<string, string> = {
  sprints: 'milestone', features: 'clipboard-list', 'system-requirements': 'layers', 'test-cases': 'flask-conical',
  defects: 'bug', releases: 'rocket', pipelines: 'workflow', chat: 'message-square', 'knowledge-base': 'book-open',
  workflows: 'workflow',
  apis: 'braces', 'redis-keys': 'database-zap', 'database-designs': 'database', 'enum-designs': 'list-tree',
  projects: 'folder-kanban', repos: 'git-branch', databases: 'server',
}
// Static fallback (when /menus is unavailable): business sections + chat grayed (B2 policy).
// Mirrors the S6 seed minus the disabled dashboard/pipelines rows; materials rows omitted — they are
// material:write (admin/project_admin only) and the degraded path has no matrix to gate them with.
// i18n (P1 final): labels carry the English DB baseline (the menu.* dictionary's en values) —
// toItems resolves names via menuLabel → menu.* dictionary keys, so zh still renders verbatim
// (every key below has a menu.* entry) and an en locale no longer falls through to zh data.
const FALLBACK: { key: string; label: string; group: string; sort: number }[] = [
  { key: 'sprints', label: 'Sprints', group: 'main.flow', sort: 1 },
  { key: 'features', label: 'Features', group: 'main.flow', sort: 2 },
  { key: 'system-requirements', label: 'System Requirements', group: 'main.flow', sort: 3 },
  { key: 'test-cases', label: 'Test Cases', group: 'main.flow', sort: 4 },
  { key: 'defects', label: 'Defects', group: 'main.flow', sort: 5 },
  { key: 'releases', label: 'Releases', group: 'main.flow', sort: 6 },
  { key: 'apis', label: 'APIs', group: 'main.design', sort: 1 },
  { key: 'redis-keys', label: 'Cache Design', group: 'main.design', sort: 2 },
  { key: 'database-designs', label: 'Database Designs', group: 'main.design', sort: 3 },
  { key: 'enum-designs', label: 'Enum Designs', group: 'main.design', sort: 4 },
  // S7: knowledge base requires feature:read (degraded-path users still see it; the page has its own four-state fallback)
  { key: 'knowledge-base', label: 'Knowledge Base', group: 'main.kb', sort: 1 },
  { key: 'chat', label: 'Chat', group: 'main.flow', sort: 7 },
  // Workflows page (2026-11-15): feature:read like the rest of the flow bucket
  { key: 'workflows', label: 'Workflows', group: 'main.flow', sort: 8 },
]

interface NavItem {
  key: string
  path: string
  name: string
  icon: string
  denied?: string
}

const menuRows = computed(() => {
  const rows: { key: string; label?: string; group: string; sort: number }[] = auth.mainMenus.length
    ? auth.mainMenus.map((m) => ({ key: m.key, label: m.label, group: m.group, sort: m.sort }))
    : FALLBACK
  return rows.filter((r) => MENU_PATHS[r.key]).map((r) => ({ ...r, path: MENU_PATHS[r.key] }))
})

function toItems(rows: { key: string; label?: string; path: string }[]): NavItem[] {
  return rows.map((r) => ({
    key: r.key,
    path: r.path,
    name: menuLabel(r.key, r.label ?? r.key),
    icon: MENU_ICONS[r.key] ?? '',
    denied: r.key === 'chat' && !auth.can('chat:use') ? rbacDeniedText(['chat:use']) : undefined,
  }))
}

// Grouped nav: flow items (chat detached — it renders last per the S1 sort), the two accordion groups,
// the standalone knowledge-base link (main.kb, spec §2 positions it between the accordions), chat last
const nav = computed(() => {
  const bySort = (a: { sort: number }, b: { sort: number }) => a.sort - b.sort
  return {
    flow: toItems(menuRows.value.filter((r) => r.group === 'main.flow' && r.key !== 'chat').sort(bySort)),
    design: toItems(menuRows.value.filter((r) => r.group === 'main.design').sort(bySort)),
    materials: toItems(menuRows.value.filter((r) => r.group === 'main.materials').sort(bySort)),
    kb: toItems(menuRows.value.filter((r) => r.group === 'main.kb'))[0],
    chat: toItems(menuRows.value.filter((r) => r.key === 'chat'))[0],
  }
})

// Settings entry: visible if any settings section is (sections render inside the Settings page)
const hasSettings = computed(() => auth.settingMenus.length > 0 || !auth.menus.length)

const isActive = (path: string) => (path === '/' ? route.path === '/' : route.path.startsWith(path))
// Page title derives from the active nav item — flat scan covers accordion children (/materials/*, design items) too.
// '/' keeps its Dashboard title (D2 removed the menu item, not the home page), so the post-login header stays on the Dashboard title.
const title = computed(() => {
  const flat: { path: string; name: string }[] = [{ path: '/', name: menuLabel('dashboard', 'Dashboard') }]
  flat.push(...nav.value.flow, ...nav.value.design)
  if (nav.value.kb) flat.push(nav.value.kb)
  flat.push(...nav.value.materials)
  if (nav.value.chat) flat.push(nav.value.chat)
  if (hasSettings.value) flat.push({ path: '/settings', name: t('common.settings') })
  return flat.find((m) => isActive(m.path))?.name || 'Sentia'
})

// Rail-mode link classes: daisyUI 5 menu-active for the current item, tooltip-right reveals the sr-only label on hover
function linkClass(item: NavItem) {
  return {
    'menu-active': isActive(item.path),
    'opacity-50': item.denied,
    'rounded-lg': true,
    'tooltip tooltip-right': isRail.value,
  }
}

// ---------- collapse rail (≥lg only, spec §6): w-56 ⇄ w-16, persisted + Ctrl/Cmd+B ----------
const RAIL_KEY = 'sentia_sidebar_collapsed'
const railPref = ref(localStorage.getItem(RAIL_KEY) === '1')
watch(railPref, (v) => localStorage.setItem(RAIL_KEY, v ? '1' : '0'))

// The rail exists only ≥lg (daisyUI lg = 64rem); below that the overlay drawer mechanism is untouched (§13)
const isDesktop = ref(true)
let mq: MediaQueryList | null = null
const isRail = computed(() => railPref.value && isDesktop.value)

function toggleRail() {
  railPref.value = !railPref.value
}

function onKeydown(e: KeyboardEvent) {
  if (!(e.ctrlKey || e.metaKey) || e.key.toLowerCase() !== 'b') return
  // Don't hijack Ctrl/Cmd+B while typing in form fields (spec §6)
  const el = e.target as HTMLElement | null
  const tag = el?.tagName?.toLowerCase() ?? ''
  if (tag === 'input' || tag === 'textarea' || tag === 'select' || el?.isContentEditable) return
  e.preventDefault()
  if (isDesktop.value) toggleRail()
}

// Named so both lifecycle hooks share one reference — the change listener must be detached like keydown (S3 review)
function onMqChange(e: MediaQueryListEvent) {
  isDesktop.value = e.matches
}

// ---------- accordion open state: persisted set + auto-expand on active child ----------
const MENU_OPEN_KEY = 'sentia_menu_open'
function loadOpenGroups(): string[] {
  try {
    const parsed = JSON.parse(localStorage.getItem(MENU_OPEN_KEY) || '[]')
    return Array.isArray(parsed) ? parsed.filter((v) => typeof v === 'string') : []
  } catch {
    return []
  }
}
const openGroups = ref<string[]>(loadOpenGroups())
watch(openGroups, (v) => localStorage.setItem(MENU_OPEN_KEY, JSON.stringify(v)))

function setOpen(key: string, open: boolean) {
  openGroups.value = open
    ? [...new Set([...openGroups.value, key])]
    : openGroups.value.filter((k) => k !== key)
}
// Effective open = user-persisted state ∪ groups with an active child (auto-expand, §6)
const isGroupOpen = (key: 'design' | 'materials') => {
  const active =
    key === 'design'
      ? nav.value.design.some((i) => isActive(i.path))
      : nav.value.materials.some((i) => isActive(i.path))
  return openGroups.value.includes(key) || active
}
// details @toggle: sync user toggles back into the persisted state
function onGroupToggle(key: 'design' | 'materials', e: Event) {
  setOpen(key, (e.target as HTMLDetailsElement).open)
}

// ---------- aria-expanded/aria-controls for the pure-CSS dropdowns (T9 rider) ----------
// The panels open/close purely via CSS (:hover / :focus-within), so there is no JS "open" state to bind.
// The bindings below mirror exactly those CSS conditions: mouseenter/mouseleave track :hover,
// focusin/focusout (with a relatedTarget containment check) track :focus-within — the reflected
// aria-expanded stays truthful, the panel mechanics remain CSS-only.
const flyoutOpen = reactive({ design: false, materials: false })
function setFlyoutOpen(key: 'design' | 'materials', open: boolean) {
  flyoutOpen[key] = open
}
function onFlyoutFocusout(key: 'design' | 'materials', e: FocusEvent) {
  if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) flyoutOpen[key] = false
}
// Project switcher is a focus-only dropdown (no hover): track :focus-within on the wrapper
const switcherOpen = ref(false)
function onSwitcherFocusout(e: FocusEvent) {
  if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) switcherOpen.value = false
}

// ---------- rail flyout (§14.1): the panel itself is pure CSS (hover / focus-within) — JS only helps it close ----------
// Panel text is visible: no tooltip needed; menu-active / denied-dimming matches the full-width list
function flyoutLinkClass(item: NavItem) {
  return { 'menu-active': isActive(item.path), 'opacity-50': item.denied }
}
// Blur after a child click: the keyboard path immediately loses :focus-within → the panel collapses (the pointer path is held by :hover and closes on leave — still pure CSS)
function onFlyoutChildClick(e: MouseEvent) {
  drawerOpen.value = false
  ;(e.currentTarget as HTMLElement | null)?.blur()
}
// Esc: blur the focused element → :focus-within drops → the panel collapses (keyboard accessibility; while hovering, Esc does not force-close — hover-menu convention)
function onFlyoutEsc() {
  ;(document.activeElement as HTMLElement | null)?.blur()
}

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
  mq = window.matchMedia('(min-width: 64rem)')
  isDesktop.value = mq.matches
  mq.addEventListener('change', onMqChange)
  window.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  mq?.removeEventListener('change', onMqChange)
  window.removeEventListener('keydown', onKeydown)
})

// ---------- ?project=<key> two-way sync (§4.1/§9.5, human-key cutover) ----------
function queryProjectKey(): string {
  const q = route.query.project
  const v = Array.isArray(q) ? q[0] : q
  return typeof v === 'string' ? v : ''
}

// Nested /projects/:pkey/... routes carry the project in the PATH: they adopt it as the
// global context and never duplicate it into ?project= (a redundant param is stripped).
const onProjectRoute = computed(() => typeof route.params.pkey === 'string')

// URL → store: when ?project=<key> appears explicitly and differs from the store (deep link/share/hand-edited
// address), the URL wins. The adopting flag suppresses this cycle's reverse write-back, avoiding
// "URL changed → adopted → written back from the stale store" flapping.
let adopting = false
watch(
  () => route.query.project,
  (q, old) => {
    if (q === old) return
    const key = queryProjectKey()
    if (key && key !== project.projectKey) {
      adopting = true
      project.setProjectByKey(key)
      nextTick(() => (adopting = false))
    }
  },
)

// path → store: entering a nested project route syncs the global context to its :pkey.
// immediate: a cold boot directly on /projects/:pkey (shared link / fresh tab) adopts too —
// without it only in-app SPA jumps fire the watcher and a cold visitor keeps "all projects".
watch(
  () => route.params.pkey,
  (pkey) => {
    if (typeof pkey !== 'string' || !pkey) return
    if (pkey !== project.projectKey) {
      adopting = true
      project.setProjectByKey(pkey)
      nextTick(() => (adopting = false))
    }
  },
  { immediate: true },
)

// store → URL: a selected project is appended to the current page URL as its key (replace, no history entry);
// "all projects" removes the param; navigation or query cleanup re-adds it automatically, keeping ?project=
// deep links usable everywhere. "All" is reachable only via the dropdown (deleting the URL param by hand
// counts as invalid and gets re-added). Nested project routes are exempt — the path already carries the key.
watch(
  [() => project.projectId, () => route.fullPath],
  () => {
    if (adopting) return
    if (onProjectRoute.value) {
      if (route.query.project !== undefined) {
        const q: Record<string, any> = { ...route.query }
        delete q.project
        router.replace({ query: q })
      }
      return
    }
    if (queryProjectKey() === project.projectKey) return
    const query: Record<string, any> = { ...route.query }
    if (project.projectKey) query.project = project.projectKey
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
