<template>
  <div class="flex items-start gap-6 flex-1 min-w-0">
    <!-- 分区子导航：项来自 GET /menus（RBAC v2 DR8——不可见分区不渲染）；
         /menus 不可用时静态兜底（全部显示，写权限缺失置灰） -->
    <aside class="w-56 shrink-0 bg-base-100 border border-base-300 rounded-lg shadow-sm py-2">
      <div class="px-4 pt-2 pb-1 text-xs font-semibold text-base-content/50">{{ t('common.settingsSections') }}</div>
      <nav class="menu px-2 gap-1" aria-label="设置分区">
        <li v-for="item in menu" :key="item.path">
          <router-link
            :to="item.path"
            :class="{ active: isActive(item.path), 'opacity-50': item.denied, 'rounded-lg': true }"
            :aria-disabled="item.denied || undefined"
            :title="item.denied || undefined"
          >{{ item.name }}</router-link>
        </li>
      </nav>
      <div v-if="!menu.length" class="px-4 py-6 text-sm text-base-content/40">{{ t('common.noSections') }}</div>
    </aside>

    <!-- 分区页面 -->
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

// 菜单 key ↔ 分区路径与显示名（RBAC v2：label 以 menu_registry 为准；改名项
// 「平台集成」→「大模型设置」随 seed 生效，path 不动保深链）
const SECTION_PATHS: Record<string, string> = {
  llm: '/settings/integrations',
  repos: '/settings/repos',
  databases: '/settings/databases',
  probes: '/settings/probes',
  templates: '/settings/templates',
  plugins: '/settings/plugins',
  org: '/settings/org',
  projects: '/settings/projects',
  audit: '/settings/audit',
}
const FALLBACK = [
  { key: 'llm', denied: ['llm:write'] },
  { key: 'repos', denied: ['entity:write'] },
  { key: 'databases', denied: ['entity:write'] },
  { key: 'probes', denied: ['entity:write'] },
  { key: 'templates', denied: ['entity:write'] },
  { key: 'plugins', denied: ['plugin:write'] },
  { key: 'org', denied: ['org:write', 'matrix:write'] },
  { key: 'projects', denied: ['org:write'] },
  { key: 'audit', denied: [] as string[] },
]

const menu = computed(() => {
  if (auth.settingMenus.length) {
    return auth.settingMenus
      .filter((m) => SECTION_PATHS[m.key])
      .map((m) => ({ path: SECTION_PATHS[m.key], name: menuLabel(m.key, m.label), denied: undefined as string | undefined }))
  }
  // 兜底：全部显示，写权限缺失置灰 + tooltip（B2，仍可进入只读浏览）
  const d = (...actions: string[]) => (actions.some((a) => auth.can(a)) ? undefined : rbacDeniedText(actions))
  return FALLBACK.map((f) => ({
    path: SECTION_PATHS[f.key],
    name: menuLabel(f.key, f.key),
    denied: f.denied.length ? d(...f.denied) : undefined,
  }))
})

const isActive = (path: string) => route.path.startsWith(path)

// 深链兜底：目标分区不可见时重定向到第一个可见分区（UIUX 裁定：不渲染 404）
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
