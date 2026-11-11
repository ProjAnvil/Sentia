<template>
  <div class="drawer lg:drawer-open">
    <input id="nav-drawer" type="checkbox" class="drawer-toggle" v-model="drawerOpen" />
    <div class="drawer-content flex flex-col min-h-screen">
      <!-- 跳到主内容（P2-1 skip link） -->
      <a href="#main" class="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:top-2 focus:left-2 btn btn-sm btn-primary">跳到主内容</a>

      <!-- 顶栏：左标题，右侧 = 项目切换器（需求①）→ LLM badge → 组切换 → 用户 -->
      <header class="h-14 flex items-center justify-between px-6 border-b border-base-300 bg-base-100">
        <!-- shrink-0：<lg 右簇控件极多，左簇不加保护会被压到 0 宽，☰ 开关被盖住不可点 -->
        <div class="flex items-center gap-3 min-w-0 shrink-0">
          <label for="nav-drawer" class="btn btn-ghost btn-sm lg:hidden"><span aria-hidden="true">☰</span><span class="sr-only">{{ t('common.openNav') }}</span></label>
          <span class="font-semibold truncate">{{ title }}</span>
        </div>
        <div class="flex items-center gap-3">
          <!-- project 全局切换器（物料关联规格 §4.1）：全局工作上下文，不是页面级筛选 -->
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
          <!-- LLM badge 降噪（P2-4）：仅可配置者（llm:write / admin）可见可点 -->
          <button
            v-if="canConfigureLlm"
            class="btn btn-xs btn-ghost gap-1.5"
            :title="auth.llmAvailable ? 'LLM 已接入' : 'LLM 未配置（规则降级）'"
            @click="router.push('/settings/integrations')"
          >
            <!-- status 组件就地三元：单布尔、仅此一处，不抽进 labels.ts -->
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
          <!-- 语言切换（i18n 规格）：zh-CN 默认，en-US 切换即时生效并持久化 -->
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
        <!-- :key = 当前项目：切换项目时页面组件整体重挂，列表数据按新范围重载（§4.1） -->
        <router-view :key="project.projectId" />
      </main>
    </div>

    <!-- 侧边导航：<lg 抽屉（路由变化自动收起），≥lg 常驻；项来自 GET /menus（RBAC v2 唯一事实源），静态数组兜底 -->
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

// <lg 抽屉导航（daisyUI drawer）：开合由 #nav-drawer checkbox 驱动；路由变化即收起
// （移动端选完菜单自动关闭；≥lg lg:drawer-open 侧栏常驻，checkbox 不参与）
const drawerOpen = ref(false)
watch(
  () => route.fullPath,
  () => {
    drawerOpen.value = false
  },
)

// 菜单 key ↔ 路由（RBAC v2：/menus 只发 key/label/group，路径映射在前端维护）
const MENU_PATHS: Record<string, string> = {
  dashboard: '/', features: '/features', pipelines: '/pipelines', apis: '/apis',
  'redis-keys': '/redis-keys', 'enum-designs': '/enum-designs', 'database-designs': '/database-designs',
  'test-cases': '/test-cases', sprints: '/sprints',
  releases: '/releases', chat: '/chat',
}
// 静态兜底（/menus 不可用时）：全员业务区 + 问答置灰（B2 策略）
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
// 设置入口：任一设置分区可见（main 菜单里不含设置项，由 Settings 页内分区渲染）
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
  // 收起 dropdown（焦点元素失焦即关闭）
  ;(document.activeElement as HTMLElement | null)?.blur()
}

// P2-4 / RBAC v2：LLM 配置是系统管理员信息——llm:write（admin 直通）
const canConfigureLlm = computed(() => auth.can('llm:write'))

onMounted(() => {
  if (!auth.user) auth.fetchMe().catch(() => {})
  project.ensureLoaded()
})

// ---------- ?project= 双向同步（§4.1/§9.5） ----------
function queryProjectId(): number {
  const q = route.query.project
  return Number(Array.isArray(q) ? q[0] : q) || 0
}

// URL → store：?project= 显式出现且与 store 不一致（深链/分享/手改地址）时以 URL 为准。
// adopting 标记抑制本周期反向回写，避免「URL 改 → 采纳 → 又按旧 store 回写」抖动。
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

// store → URL：选定项目追加到当前页 URL（replace 不入历史栈），「全部项目」移除参数；
// 页面跳转或清理 query 后自动补齐，保证 ?project= 深链随处可用。「全部」只能经下拉
// 显式选择（手删 URL 参数视为无效操作，会被补回）。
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
