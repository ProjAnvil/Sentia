<template>
  <div>
    <div class="card bg-base-100 shadow-sm mb-4">
      <div class="card-body p-5">
        <h3 class="font-bold text-lg">环境探测开关</h3>
        <p class="text-xs text-base-content/50 mb-3">关闭的探测项不再出现在机器环境物料中。</p>
        <div class="flex gap-4 flex-wrap">
          <label v-for="p in probeOptions" :key="p.key" class="label cursor-pointer gap-2">
            <input v-model="probeOff" type="checkbox" class="checkbox checkbox-sm" :value="p.key" />
            <span class="label-text">{{ p.name }}</span>
          </label>
        </div>
        <button class="btn btn-primary btn-sm mt-3" @click="saveProbes">保存</button>
      </div>
    </div>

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
const probeOff = ref<string[]>([])
const probeOptions = [
  { key: 'uv', name: 'uv' },
  { key: 'python3', name: 'python3' },
  { key: 'java', name: 'JAVA_HOME / JDK' },
]

async function load() {
  const { data } = await api.get('/probes')
  list.value = data
}
async function loadSettings() {
  const { data } = await api.get('/settings')
  for (const s of data) {
    if (s.key === 'probe.disabled' && s.value) probeOff.value = s.value.split(',').filter(Boolean)
  }
}
async function saveProbes() {
  try {
    await api.put('/settings', { key: 'probe.disabled', value: probeOff.value.join(',') })
    toast('探测开关已保存', 'success')
  } catch (e) { toast(errMsg(e), 'error') }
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
onMounted(() => {
  load()
  loadSettings()
})
</script>
