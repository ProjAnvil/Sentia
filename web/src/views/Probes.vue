<template>
  <div>
    <div class="flex items-center justify-between mb-3">
      <p class="text-sm text-base-content/60">只读探测宿主机工具链（uv / python3 / JAVA_HOME），结果进 feature 上下文</p>
      <button class="btn btn-primary btn-sm" :class="{ loading: refreshing }" @click="refresh">重新探测</button>
    </div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>名称</th><th>类别</th><th>版本</th><th>路径</th><th>探测时间</th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td class="font-medium">{{ row.name }}</td>
            <td><span class="badge badge-xs badge-ghost">{{ row.kind }}</span></td>
            <td>{{ row.version }}</td>
            <td class="max-w-md truncate text-xs" :title="row.path">{{ row.path }}</td>
            <td class="text-xs">{{ row.discovered_at }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'

const list = ref<any[]>([])
const refreshing = ref(false)

async function load() {
  const { data } = await api.get('/probes')
  list.value = data
}
async function refresh() {
  refreshing.value = true
  try {
    const { data } = await api.post('/probes/refresh')
    toast(`探测完成：${data.count} 项`, 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { refreshing.value = false }
}
onMounted(load)
</script>
