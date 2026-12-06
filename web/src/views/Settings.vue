<template>
  <div class="flex flex-col md:flex-row md:items-start gap-3 md:gap-6 flex-1 min-w-0">
    <!-- UIUX-J mobile: <md the aside stacks too tall on phones — the same menu items
         become a horizontal scrolling strip pinned above the section content. Category
         labels ride with the links so the IA survives without the collapsed rail. -->
    <nav
      v-if="menu.length"
      class="flex overflow-x-auto md:hidden bg-base-100 border border-base-300 rounded-lg px-1"
      :aria-label="t('common.settingsSections')"
    >
      <template v-for="section in sections" :key="section.key">
        <div class="shrink-0 self-center px-2 text-[11px] text-base-content/40">
          {{ section.label }}
        </div>
        <router-link
          v-for="item in section.items"
          :key="item.path"
          :to="item.path"
          class="shrink-0 whitespace-nowrap px-3 py-2 text-sm"
          :class="{ 'text-primary font-medium': isActive(item.path), 'opacity-50': item.denied }"
          :aria-disabled="item.denied ? 'true' : undefined"
          :title="item.denied || undefined"
          :data-testid="`settings-link-mobile-${item.key}`"
        >{{ item.name }}</router-link>
      </template>
    </nav>

    <!-- Section sub-nav: items from GET /menus (RBAC v2 DR8 — invisible sections are not rendered);
         static fallback when /menus is unavailable (show all; missing write permissions grayed out).
         IA 2026-12-06: four product categories with gray titles and indented sub-blocks,
         matching the metadata block in the main sidebar. -->
    <aside
      v-if="menu.length"
      data-testid="settings-nav"
      class="hidden md:block w-56 shrink-0 bg-base-100 border border-base-300 rounded-lg shadow-sm py-2"
    >
      <div class="px-4 pt-2 pb-1 text-xs font-semibold text-base-content/50">{{ t('common.settingsSections') }}</div>
      <nav class="menu px-2 gap-1" :aria-label="t('common.settingsSections')">
        <template v-for="section in sections" :key="section.key">
          <li
            class="menu-title text-xs font-medium text-base-content/50 pt-2"
            :data-testid="`settings-group-${section.key}`"
          >{{ section.label }}</li>
          <template v-for="sub in section.subgroups" :key="sub.key">
            <li
              v-if="sub.label"
              class="text-[11px] font-normal text-base-content/40 px-3 pt-1"
              :data-testid="`settings-sub-${section.key}-${sub.key}`"
            >{{ sub.label }}</li>
            <ul class="pl-3 border-l border-base-200 ms-3 my-0.5">
              <li v-for="item in sub.items" :key="item.path">
                <router-link
                  :to="item.path"
                  :class="{ active: isActive(item.path), 'opacity-50': item.denied, 'rounded-lg': true }"
                  :aria-disabled="item.denied ? 'true' : undefined"
                  :title="item.denied || undefined"
                  :data-testid="`settings-link-${item.key}`"
                >{{ item.name }}</router-link>
              </li>
            </ul>
          </template>
        </template>
      </nav>
    </aside>

    <!-- Section pages -->
    <div class="flex-1 min-w-0">
      <router-view />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'
import { useI18n } from 'vue-i18n'
import { rbacDeniedText, menuLabel } from '../ui/labels'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuth()

// Menu key ↔ section path and display name (RBAC v2: label comes from menu_registry; renames
// like platform-integration → LLM settings land via seed while the path stays fixed to keep deep links).
// Sidebar IA: projects/repos/databases left the settings area for /materials/* (menu group
// main.materials) — the keys are gone here and old deep links redirect at the router level.
const SECTION_PATHS: Record<string, string> = {
  general: '/settings/general',
  llm: '/settings/integrations',
  plugins: '/settings/plugins',
  templates: '/settings/templates',
  'kb-config': '/settings/kb-config',
  'document-parsing': '/settings/document-parsing',
  'chat-settings': '/settings/chat',
  probes: '/settings/probes',
  permissions: '/settings/permissions',
  audit: '/settings/audit',
  execgov: '/settings/execgov',
  'index-maintenance': '/settings/index-maintenance',
}

// Product IA: the key→bucket map is authoritative in the UI even for databases that have not
// reseeded yet, while the backend group carries the same hierarchy for RBAC/admin display.
const SECTION_GROUPS: Record<string, string> = {
  general: 'general',
  llm: 'ai.models',
  plugins: 'ai.plugins',
  templates: 'feature.templates',
  'kb-config': 'feature.knowledge',
  'document-parsing': 'feature.document',
  'chat-settings': 'feature.chat',
  probes: 'system.environment',
  permissions: 'system.access',
  audit: 'system.audit',
  execgov: 'system.governance',
  'index-maintenance': 'system.maintenance',
}

const CATEGORIES = [
  { key: 'general', label: 'settingsNav.category.general', subkeys: ['general'] },
  { key: 'ai', label: 'settingsNav.category.ai', subkeys: ['models', 'plugins'] },
  { key: 'feature', label: 'settingsNav.category.feature', subkeys: ['templates', 'knowledge', 'document', 'chat'] },
  { key: 'system', label: 'settingsNav.category.system', subkeys: ['environment', 'access', 'audit', 'governance', 'maintenance'] },
] as const

const SUBGROUP_LABELS: Record<string, string> = {
  general: 'settingsNav.sub.general',
  models: 'settingsNav.sub.models',
  plugins: 'settingsNav.sub.plugins',
  templates: 'settingsNav.sub.templates',
  knowledge: 'settingsNav.sub.knowledge',
  document: 'settingsNav.sub.document',
  chat: 'settingsNav.sub.chat',
  environment: 'settingsNav.sub.environment',
  access: 'settingsNav.sub.access',
  audit: 'settingsNav.sub.audit',
  governance: 'settingsNav.sub.governance',
  maintenance: 'settingsNav.sub.maintenance',
}

const FALLBACK = [
  // General (interface language) has no permission gate — language is a signed-in-user preference
  { key: 'general', denied: [] as string[] },
  { key: 'llm', denied: ['llm:write'] },
  { key: 'plugins', denied: ['plugin:write'] },
  { key: 'templates', denied: ['entity:write'] },
  { key: 'kb-config', denied: [] as string[] },
  { key: 'document-parsing', denied: ['llm:write'] },
  { key: 'chat-settings', denied: ['matrix:write'] },
  { key: 'probes', denied: ['entity:write'] },
  { key: 'permissions', denied: ['matrix:write'] },
  { key: 'audit', denied: [] as string[] },
  { key: 'execgov', denied: ['matrix:write'] },
  { key: 'index-maintenance', denied: ['matrix:write'] },
]

interface SectionItem {
  key: string
  path: string
  name: string
  denied?: string
  category: string
  subgroup: string
}

const menu = computed<SectionItem[]>(() => {
  // Trust the registry whenever the menus request landed at all (any rows) — a user
  // with ZERO visible settings sections (e.g. project_admin: no feature:read for
  // general, no matrix:write/audit:read for the rest) must see none, not the static
  // fallback. The fallback is only for "menus unavailable" (request failed/empty).
  const source = auth.settingMenus.length || auth.menus.length
    ? auth.settingMenus
        .filter((m) => SECTION_PATHS[m.key])
        .map((m) => ({
          key: m.key,
          path: SECTION_PATHS[m.key],
          name: menuLabel(m.key, m.label),
          denied: undefined as string | undefined,
          category: SECTION_GROUPS[m.key].split('.')[0],
          subgroup: SECTION_GROUPS[m.key].split('.')[1] || 'general',
        }))
    : FALLBACK.map((f) => {
        const d = (...actions: string[]) => (actions.some((a) => auth.can(a)) ? undefined : rbacDeniedText(actions))
        return {
          key: f.key,
          path: SECTION_PATHS[f.key],
          name: menuLabel(f.key, f.key),
          denied: f.denied.length ? d(...f.denied) : undefined,
          category: SECTION_GROUPS[f.key].split('.')[0],
          subgroup: SECTION_GROUPS[f.key].split('.')[1] || 'general',
        }
      })

  // Registry rows arrive sorted by group alphabetically; the product IA owns display order.
  const rank = (item: SectionItem) => {
    const c = CATEGORIES.findIndex((x) => x.key === item.category)
    const s = CATEGORIES[c]?.subkeys.indexOf(item.subgroup as never) ?? 0
    return `${String(Math.max(0, c)).padStart(2, '0')}-${String(Math.max(0, s)).padStart(2, '0')}`
  }
  return [...source].sort((a, b) => rank(a).localeCompare(rank(b)))
})

const sections = computed(() =>
  CATEGORIES.map((cat) => ({
    key: cat.key as string,
    label: t(cat.label),
    items: menu.value.filter((item) => item.category === cat.key),
    subgroups: cat.subkeys
      .map((subKey) => ({
        key: subKey as string,
        // General is a single flat section; a nested title would repeat "通用" twice.
        label: subKey === 'general' ? '' : t(SUBGROUP_LABELS[subKey]),
        items: menu.value.filter((item) => item.category === cat.key && item.subgroup === subKey),
      }))
      .filter((sub) => sub.items.length),
  })).filter((section) => section.subgroups.length),
)

const isActive = (path: string) => route.path.startsWith(path)

// Deep-link fallback: redirect to the first visible section when the target is invisible (UIUX ruling: no 404 rendering)
watch(
  () => [route.path, menu.value.length] as const,
  ([path]) => {
    if (!path.startsWith('/settings') || path === '/settings') return
    if (!menu.value.length) return
    const visible = menu.value.some((m) => path.startsWith(m.path))
    if (!visible) {
      router.replace(menu.value[0].path)
    }
  },
  { immediate: true },
)
</script>
