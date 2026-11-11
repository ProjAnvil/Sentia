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
        <button
          class="btn btn-primary btn-sm mt-3"
          :class="{ 'btn-disabled': !canWrite }"
          :title="canWrite ? undefined : deniedText"
          @click="saveProbes"
        >保存</button>
      </div>
    </div>

    <div class="flex items-center justify-between mb-3 gap-3 flex-wrap">
      <p class="text-sm text-base-content/60">只读探测宿主机工具链（uv / python3 / JAVA_HOME / agent CLI：claude、codex），结果进 feature 上下文</p>
      <button
        class="btn btn-primary btn-sm"
        :disabled="probing"
        :class="{ 'btn-disabled': !canWrite }"
        :title="!canWrite ? deniedText : probing ? '探测进行中' : undefined"
        @click="runProbe()"
      >
        <span v-if="probing" class="loading loading-spinner loading-sm"></span>重新探测
      </button>
    </div>

    <!-- Long-task feedback (P1-6): elapsed counter + >10s second-line hint + thin progress bar -->
    <div v-if="probing" class="mb-3">
      <p class="text-xs text-base-content/60">{{ probeHint || '探测运行环境中…' }}</p>
      <p v-if="probeSlow" class="text-xs text-base-content/40">任务较大，可能需要 1–2 分钟，可先处理其他页面</p>
      <progress class="progress progress-info w-full h-1 mt-1" :aria-hidden="true"></progress>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :searchable="{ placeholder: '搜索名称 / 类别', predicate: matchProbe }"
      @retry="reload"
    >
      <template #columns>
        <th>名称</th><th>类别</th><th>版本</th><th>路径</th><th>探测时间</th>
      </template>
      <template #row="{ row }">
        <tr>
          <td class="font-medium">{{ row.name }}</td>
          <td><span class="badge badge-xs badge-ghost">{{ row.kind }}</span></td>
          <td>{{ row.version }}</td>
          <td class="max-w-md truncate text-xs" :title="row.path">{{ row.path }}</td>
          <td class="text-xs">{{ row.discovered_at }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有探测记录——<button class="btn btn-xs btn-ghost text-primary" :disabled="probing" @click="runProbe()">重新探测</button>
        </template>
        <template v-else>没有匹配的探测记录 <button class="btn btn-xs" @click="keyword = ''">清除搜索</button></template>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useLongTask } from '../ui/useLongTask'
import DataTable from '../ui/DataTable.vue'
import { useAuth } from '../stores/auth'
import { rbacDeniedText } from '../ui/labels'

const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const page = ref(1)
const keyword = ref('')
const probeOff = ref<string[]>([])
// E3: backend probe.go already registers claude/codex (--version presence probing; absence is not an error)
const probeOptions = [
  { key: 'uv', name: 'uv' },
  { key: 'python3', name: 'python3' },
  { key: 'java', name: 'JAVA_HOME / JDK' },
  { key: 'claude', name: 'Claude CLI（agent 执行器）' },
  { key: 'codex', name: 'Codex CLI（agent 执行器）' },
]

// Four states (/probes + /settings fetched together, _silent)
const { data, loading, error, reload } = useAsyncPage(async () => {
  const [p, s] = await Promise.all([
    api.get('/probes', { _silent: true }),
    api.get('/settings', { _silent: true }),
  ])
  const off = (s.data || []).find((x: any) => x.key === 'probe.disabled')?.value
  return { list: p.data || [], off: off ? off.split(',').filter(Boolean) : [] }
})
const list = computed(() => data.value?.list || [])

// Backfill the probe checkboxes once page data arrives
watch(data, (d) => {
  if (d) probeOff.value = d.off
})

const matchProbe = (row: any, kw: string) =>
  `${row.name} ${row.kind}`.toLowerCase().includes(kw.toLowerCase())

async function saveProbes() {
  if (!canWrite.value) return
  try {
    await api.put('/settings', { key: 'probe.disabled', value: probeOff.value.join(',') })
    toast('探测开关已保存', 'success')
  } catch (e) { toast(errMsg(e), 'error') }
}

// Re-probe (useLongTask, label "probe runtime"); error toasts come from the interceptor
const { run: runProbe, running: probing, hint: probeHint, slow: probeSlow } = useLongTask(async () => {
  const { data } = await api.post('/probes/refresh')
  toast(`探测完成：${data.count} 项`, 'success')
  reload()
}, { label: '探测运行环境' })
</script>
