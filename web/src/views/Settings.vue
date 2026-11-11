<template>
  <div class="flex items-start gap-6 flex-1 min-w-0">
    <!-- 分区子导航（样式对齐 Layout.vue 侧栏） -->
    <aside class="w-56 shrink-0 bg-base-100 border border-base-300 rounded-lg shadow-sm py-2">
      <div class="px-4 pt-2 pb-1 text-xs font-semibold text-base-content/50">设置分区</div>
      <nav class="menu px-2 gap-1" aria-label="设置分区">
        <li v-for="item in menu" :key="item.path">
          <!-- P1-5 改名：「组织与权限」→「人员与权限」、「组织结构」→「项目」；
               B2：写权限缺失置灰 + tooltip（仍可进入只读浏览） -->
          <router-link
            :to="item.path"
            :class="{ active: isActive(item.path), 'opacity-50': item.denied, 'rounded-lg': true }"
            :aria-disabled="item.denied || undefined"
            :title="item.denied || undefined"
          >{{ item.name }}</router-link>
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
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useAuth } from '../stores/auth'
import { rbacDeniedText } from '../ui/labels'

const route = useRoute()
const auth = useAuth()

// B2 菜单映射：置灰条件 = 无对应写权限；读侧全员通过不置灰
const menu = computed(() => {
  const d = (...actions: string[]) => (actions.some((a) => auth.can(a)) ? undefined : rbacDeniedText(actions))
  return [
    { path: '/settings/integrations', name: '平台集成', denied: d('entity:write') },
    { path: '/settings/repos', name: '服务与代码库', denied: d('entity:write') },
    { path: '/settings/databases', name: '数据源', denied: d('entity:write') },
    { path: '/settings/probes', name: '运行环境', denied: d('entity:write') },
    { path: '/settings/templates', name: '生成配置', denied: d('entity:write') },
    { path: '/settings/plugins', name: '插件中心', denied: d('entity:write') },
    { path: '/settings/org', name: '人员与权限', denied: d('org:write', 'matrix:write') },
    { path: '/settings/projects', name: '项目', denied: d('org:write') },
    { path: '/settings/audit', name: '审计日志' },
  ]
})

const isActive = (path: string) => route.path.startsWith(path)
</script>
