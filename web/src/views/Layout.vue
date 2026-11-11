<template>
  <div class="min-h-screen flex">
    <!-- 跳到主内容（P2-1 skip link） -->
    <a href="#main" class="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:top-2 focus:left-2 btn btn-sm btn-primary">跳到主内容</a>

    <!-- 侧边导航 -->
    <aside class="w-56 shrink-0 bg-base-100 border-r border-base-300 flex flex-col">
      <div class="h-14 flex items-center px-5 text-xl font-bold text-primary">Sentia</div>
      <nav class="menu px-2 gap-1 overflow-y-auto" aria-label="主导航">
        <li v-for="item in menu" :key="item.path">
          <!-- 置灰项仍可路由进入（只读浏览允许，B2），仅写操作被后端拦 -->
          <router-link
            :to="item.path"
            :class="{ active: isActive(item.path), 'opacity-50': item.denied, 'rounded-lg': true }"
            :aria-disabled="item.denied || undefined"
            :title="item.denied || undefined"
          >{{ item.name }}</router-link>
        </li>
      </nav>
    </aside>

    <div class="flex-1 flex flex-col min-w-0">
      <!-- 顶栏 -->
      <header class="h-14 flex items-center justify-between px-6 border-b border-base-300 bg-base-100">
        <div class="flex items-center gap-3 min-w-0">
          <span class="font-semibold truncate">{{ title }}</span>
          <!-- project 全局切换器（物料关联规格 §4.1）：全局工作上下文，不是页面级筛选 -->
          <label class="flex items-center gap-1.5 shrink-0">
            <span class="text-xs text-base-content/50">项目</span>
            <select
              class="select select-bordered select-xs w-36"
              :value="project.projectId"
              aria-label="全局项目范围"
              @change="(e: Event) => project.setProject(Number((e.target as HTMLSelectElement).value) || 0)"
            >
              <option :value="0">全部项目</option>
              <option v-for="p in project.projects" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </label>
        </div>
        <div class="flex items-center gap-3">
          <!-- LLM badge 降噪（P2-4）：仅可配置者可见可点；普通用户不渲染 -->
          <button
            v-if="canConfigureLlm"
            class="btn btn-xs btn-ghost gap-1.5"
            :title="auth.llmAvailable ? 'LLM 已接入' : 'LLM 未配置（规则降级）'"
            @click="router.push('/settings/integrations')"
          >
            <span class="w-2 h-2 rounded-full" :class="auth.llmAvailable ? 'bg-success' : 'bg-warning'"></span>
            LLM
          </button>
          <select
            v-if="auth.groups.length"
            class="select select-bordered select-xs w-28"
            :value="auth.user?.active_group"
            @change="(e: Event) => auth.switchGroup((e.target as HTMLSelectElement).value)"
          >
            <option v-for="g in auth.groups" :key="g" :value="g">{{ g }}</option>
          </select>
          <span class="text-sm">{{ auth.user?.name }}</span>
          <button class="btn btn-ghost btn-xs" @click="logout">退出</button>
        </div>
      </header>

      <main id="main" class="flex-1 overflow-y-auto p-6 bg-base-200">
        <!-- :key = 当前项目：切换项目时页面组件整体重挂，列表数据按新范围重载（§4.1） -->
        <router-view :key="project.projectId" />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'
import { rbacDeniedText } from '../ui/labels'

const auth = useAuth()
const project = useProject()
const route = useRoute()
const router = useRouter()

// P1-5：「周期」→「迭代」；B2：无权限项置灰 + tooltip（仍可进入只读浏览）
const menu = computed(() => {
  const chatDenied = auth.can('chat:use') ? undefined : rbacDeniedText(['chat:use'])
  return [
    { path: '/', name: '仪表盘' },
    { path: '/features', name: '功能(Feature)' },
    { path: '/pipelines', name: '执行流水线' },
    { path: '/apis', name: 'API 接口' },
    { path: '/redis-keys', name: '缓存设计' },
    { path: '/test-cases', name: '测试用例' },
    { path: '/sprints', name: '迭代' },
    { path: '/releases', name: '发布记录' },
    { path: '/chat', name: 'Chatbot', denied: chatDenied },
    { path: '/settings', name: '设置' },
  ]
})

const isActive = (path: string) => (path === '/' ? route.path === '/' : route.path.startsWith(path))
const title = computed(() => menu.value.find((m) => isActive(m.path))?.name || 'Sentia')

// P2-4：LLM 配置状态是管理员信息——仅可配置者（entity:write 或 admin）可见
const canConfigureLlm = computed(() => auth.can('entity:write'))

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
