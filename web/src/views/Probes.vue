<template>
  <div>
    <div class="card bg-base-100 shadow-sm mb-4">
      <div class="card-body p-4">
        <h3 class="font-bold text-lg">{{ t('probe.switchTitle') }}</h3>
        <p class="text-xs text-base-content/50 mb-3">{{ t('probe.switchDesc') }}</p>
        <div class="flex gap-4 flex-wrap">
          <label v-for="p in probeOptions" :key="p.key" class="label cursor-pointer gap-2">
            <input v-model="probeOff" type="checkbox" class="checkbox checkbox-sm" :value="p.key" />
            <span class="label-text">{{ p.name }}</span>
          </label>
        </div>
        <DeniedButton
          class="btn btn-primary btn-sm mt-3"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="saveProbes"
        >{{ t('probe.save') }}</DeniedButton>
      </div>
    </div>

    <div class="flex items-center justify-between mb-3 gap-3 flex-wrap">
      <p class="text-sm text-base-content/60">{{ t('probe.readonlyDesc') }}</p>
      <DeniedButton
        class="btn btn-primary btn-sm btn-outline min-h-10"
        :disabled="probing"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :title="!canWrite ? deniedText : probing ? t('probe.probingTitle') : undefined"
        @click="runProbe()"
      >
        <span v-if="probing" class="loading loading-spinner loading-sm"></span>{{ t('probe.rerun') }}
      </DeniedButton>
    </div>

    <!-- Long-task feedback (P1-6): elapsed counter + >10s second-line hint + thin progress bar -->
    <div v-if="probing" class="mb-3">
      <p class="text-xs text-base-content/60">{{ probeHint || t('probe.running') }}</p>
      <p v-if="probeSlow" class="text-xs text-base-content/40">{{ t('probe.slowHint') }}</p>
      <progress class="progress progress-info w-full h-1 mt-1" :aria-hidden="true"></progress>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :searchable="{ placeholder: t('probe.searchPh'), predicate: matchProbe }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('probe.colName') }}</th><th>{{ t('probe.colKind') }}</th><th>{{ t('probe.colVersion') }}</th><th>{{ t('probe.colPath') }}</th><th>{{ t('probe.colTime') }}</th>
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
          {{ t('probe.emptyGuide') }}<button class="btn btn-xs btn-ghost text-primary" :disabled="probing" @click="runProbe()">{{ t('probe.rerun') }}</button>
        </template>
        <template v-else>{{ t('probe.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('probe.clearSearch') }}</button></template>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useLongTask } from '../ui/useLongTask'
import DataTable from '../ui/DataTable.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useAuth } from '../stores/auth'
import { rbacDeniedText } from '../ui/labels'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const page = ref(1)
const keyword = ref('')
const probeOff = ref<string[]>([])
// E3: backend probe.go already registers claude/codex (--version presence probing; absence is not an error)
const probeOptions = computed(() => [
  { key: 'uv', name: 'uv' },
  { key: 'python3', name: 'python3' },
  { key: 'java', name: 'JAVA_HOME / JDK' },
  { key: 'claude', name: t('probe.optClaude') },
  { key: 'codex', name: t('probe.optCodex') },
])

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

// No permission guards: both write entries are DeniedButtons, which intercept a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
async function saveProbes() {
  try {
    await api.put('/settings', { key: 'probe.disabled', value: probeOff.value.join(',') })
    toast(t('probe.savedToast'), 'success')
  } catch (e) { toast(errMsg(e), 'error') }
}

// Re-probe (useLongTask, label via probe.taskLabel); error toasts come from the interceptor
const { run: runProbe, running: probing, hint: probeHint, slow: probeSlow } = useLongTask(async () => {
  const { data } = await api.post('/probes/refresh')
  toast(t('probe.doneToast', { n: data.count }), 'success')
  reload()
}, { label: t('probe.taskLabel') })
</script>
