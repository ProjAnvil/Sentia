<template>
  <div class="flex items-start gap-6 flex-1 min-w-0">
    <!-- 分区子导航（样式对齐 Layout.vue 侧栏） -->
    <aside class="w-56 shrink-0 bg-base-100 border border-base-300 rounded-lg shadow-sm py-2">
      <div class="px-4 pt-2 pb-1 text-xs font-semibold text-base-content/50">设置分区</div>
      <nav class="menu px-2 gap-1">
        <li v-for="item in menu" :key="item.path">
          <router-link :to="item.path" :class="{ active: isActive(item.path) }" class="rounded-lg">{{ item.name }}</router-link>
        </li>
      </nav>
    </aside>

    <!-- 分区页面 -->
    <div class="flex-1 min-w-0">
      <router-view />
    </div>
  </div>
</template>

<script setup lang="ts">
import { useRoute } from 'vue-router'

const route = useRoute()

const menu = [
  { path: '/settings/integrations', name: '平台集成' },
  { path: '/settings/repos', name: '服务与代码库' },
  { path: '/settings/databases', name: '数据源' },
  { path: '/settings/probes', name: '运行环境' },
  { path: '/settings/templates', name: '生成配置' },
  { path: '/settings/plugins', name: '插件中心' },
  { path: '/settings/org', name: '组织与权限' },
  { path: '/settings/projects', name: '组织结构' },
  { path: '/settings/audit', name: '审计日志' },
]

const isActive = (path: string) => route.path.startsWith(path)
</script>
