<template>
  <div class="min-h-screen flex">
    <!-- 侧边导航 -->
    <aside class="w-56 shrink-0 bg-base-100 border-r border-base-300 flex flex-col">
      <div class="h-14 flex items-center px-5 text-xl font-bold text-primary">Sentia</div>
      <nav class="menu px-2 gap-1 overflow-y-auto">
        <li v-for="item in menu" :key="item.path">
          <router-link :to="item.path" :class="{ active: isActive(item.path) }" class="rounded-lg">{{ item.name }}</router-link>
        </li>
      </nav>
    </aside>

    <div class="flex-1 flex flex-col min-w-0">
      <!-- 顶栏 -->
      <header class="h-14 flex items-center justify-between px-6 border-b border-base-300 bg-base-100">
        <span class="font-semibold">{{ title }}</span>
        <div class="flex items-center gap-3">
          <span class="badge badge-sm" :class="auth.llmAvailable ? 'badge-success' : 'badge-warning'">
            {{ auth.llmAvailable ? 'LLM 已接入' : 'LLM 未配置（规则降级）' }}
          </span>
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

      <main class="flex-1 overflow-y-auto p-6 bg-base-200">
        <router-view />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'

const auth = useAuth()
const route = useRoute()
const router = useRouter()

const menu = [
  { path: '/', name: '仪表盘' },
  { path: '/features', name: '功能（Feature）' },
  { path: '/projects', name: '项目' },
  { path: '/repos', name: '代码库' },
  { path: '/apis', name: 'API 接口' },
  { path: '/databases', name: '数据库' },
  { path: '/redis-keys', name: '缓存设计' },
  { path: '/test-cases', name: '测试用例' },
  { path: '/templates', name: '生成模板' },
  { path: '/sprints', name: '周期' },
  { path: '/releases', name: '发布记录' },
  { path: '/probes', name: '机器环境' },
  { path: '/org', name: '组织与权限' },
  { path: '/audit', name: '审计日志' },
  { path: '/settings', name: '设置' },
  { path: '/chat', name: 'Chatbot' },
]

const isActive = (path: string) => (path === '/' ? route.path === '/' : route.path.startsWith(path))
const title = computed(() => menu.find((m) => isActive(m.path))?.name || 'Sentia')

onMounted(() => {
  if (!auth.user) auth.fetchMe().catch(() => {})
})

async function logout() {
  await auth.logout()
  router.push('/login')
}
</script>
