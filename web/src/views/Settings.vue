<template>
  <div class="flex flex-col md:flex-row md:items-start gap-3 md:gap-6 flex-1 min-w-0">
    <!-- UIUX-J mobile: <md the aside stacks too tall on phones — the same menu items
         become a horizontal scrolling strip pinned above the section content -->
    <nav
      v-if="menu.length"
      class="flex overflow-x-auto md:hidden bg-base-100 border border-base-300 rounded-lg px-1"
      :aria-label="t('common.settingsSections')"
    >
      <router-link
        v-for="item in menu"
        :key="item.path"
        :to="item.path"
        class="shrink-0 whitespace-nowrap px-3 py-2 text-sm"
        :class="{ 'text-primary font-medium': isActive(item.path), 'opacity-50': item.denied }"
        :aria-disabled="item.denied ? 'true' : undefined"
        :title="item.denied || undefined"
      >{{ item.name }}</router-link>
    </nav>

    <!-- Section sub-nav: items from GET /menus (RBAC v2 DR8 — invisible sections are not rendered);
         static fallback when /menus is unavailable (show all; missing write permissions grayed out).
         UIUX-J mobile: the left rail renders from md up only (the strip above covers <md) -->
    <aside class="hidden md:block w-56 shrink-0 bg-base-100 border border-base-300 rounded-lg shadow-sm py-2">
      <div class="px-4 pt-2 pb-1 text-xs font-semibold text-base-content/50">{{ t('common.settingsSections') }}</div>
      <nav class="menu px-2 gap-1" :aria-label="t('common.settingsSections')">
        <li v-for="item in menu" :key="item.path">
          <router-link
            :to="item.path"
            :class="{ active: isActive(item.path), 'opacity-50': item.denied, 'rounded-lg': true }"
            :aria-disabled="item.denied ? 'true' : undefined"
            :title="item.denied || undefined"
          >{{ item.name }}</router-link>
        </li>
      </nav>
      <div v-if="!menu.length" class="px-4 py-6 text-sm text-base-content/40">{{ t('common.noSections') }}</div>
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
// Sidebar IA §3: projects/repos/databases left the settings area for /materials/* (menu group
// main.materials) — the keys are gone here and old deep links redirect at the router level.
const SECTION_PATHS: Record<string, string> = {
  general: '/settings/general',
  'kb-config': '/settings/kb-config',
  'document-parsing': '/settings/document-parsing',
  'chat-settings': '/settings/chat',
  execgov: '/settings/execgov',
  llm: '/settings/integrations',
  probes: '/settings/probes',
  templates: '/settings/templates',
  plugins: '/settings/plugins',
  permissions: '/settings/permissions',
  audit: '/settings/audit',
}
const FALLBACK = [
  // General (interface language) has no permission gate — language is a signed-in-user preference
  { key: 'general', denied: [] as string[] },
  // KB settings is a read-only catalog view (feature:read), like General.
  { key: 'kb-config', denied: [] as string[] },
  { key: 'document-parsing', denied: ['llm:write'] },
  { key: 'chat-settings', denied: ['matrix:write'] },
  { key: 'execgov', denied: ['matrix:write'] },
  { key: 'llm', denied: ['llm:write'] },
  { key: 'probes', denied: ['entity:write'] },
  { key: 'templates', denied: ['entity:write'] },
  { key: 'plugins', denied: ['plugin:write'] },
  // Roles & Permissions (2026-11-21): matrix + menu-visibility tabs stayed in Settings
  // when the org tree left for /org — writes (and menu visibility) are matrix:write.
  { key: 'permissions', denied: ['matrix:write'] },
  { key: 'audit', denied: [] as string[] },
]

const menu = computed(() => {
  // Trust the registry whenever the menus request landed at all (any rows) — a user
  // with ZERO visible settings sections (e.g. project_admin: no feature:read for
  // general, no matrix:write/audit:read for the rest) must see none, not the static
  // fallback. The fallback is only for "menus unavailable" (request failed/empty).
  if (auth.settingMenus.length || auth.menus.length) {
    // The menu registry is the source of truth for section *visibility*; the display order of the
    // sections is owned by this page. /menus returns rows sorted by group alphabetically, which puts
    // settings.general last — pin "general" (no permission gate) first explicitly. Stable sort keeps
    // the remaining sections in backend group order.
    return auth.settingMenus
      .filter((m) => SECTION_PATHS[m.key])
      .sort((a, b) => Number(b.key === 'general') - Number(a.key === 'general'))
      .map((m) => ({ path: SECTION_PATHS[m.key], name: menuLabel(m.key, m.label), denied: undefined as string | undefined }))
  }
  // Fallback: show all; missing write permissions gray out + tooltip (B2; read-only browsing still allowed)
  const d = (...actions: string[]) => (actions.some((a) => auth.can(a)) ? undefined : rbacDeniedText(actions))
  return FALLBACK.map((f) => ({
    path: SECTION_PATHS[f.key],
    name: menuLabel(f.key, f.key),
    denied: f.denied.length ? d(...f.denied) : undefined,
  }))
})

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
