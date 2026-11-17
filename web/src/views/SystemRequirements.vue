<template>
  <div>
    <!-- Global system requirements list (sidebar IA spec §3/§5): shard view of feature × repo requirement units.
         Four states via DataTable (skeleton/ErrorState/empty/data); the "running" filter = view=executions
         (server keeps only shards with running_pipelines>0; the old /pipelines address redirects here). -->
    <DataTable
      v-model:page="page"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="6"
      :searchable="{ placeholder: t('sysreq.searchPh'), predicate: matchRow }"
      @retry="reload"
    >
      <template #toolbar>
        <select
          v-model="view"
          class="select select-bordered select-sm w-36"
          :aria-label="t('sysreq.filterAria')"
          data-testid="sysreq-view"
        >
          <option value="all">{{ t('sysreq.filterAll') }}</option>
          <option value="executions">{{ t('sysreq.filterRunning') }}</option>
        </select>
      </template>
      <template #columns>
        <th>{{ t('sysreq.colFeature') }}</th>
        <th>{{ t('sysreq.colRepo') }}</th>
        <th>{{ t('sysreq.colTitle') }}</th>
        <th>{{ t('sysreq.colSource') }}</th>
        <th class="w-24">{{ t('sysreq.colVersions') }}</th>
        <th class="w-20">{{ t('sysreq.colRunning') }}</th>
      </template>
      <template #row="{ row }">
        <!-- B1: keyboard path for clickable rows — jump to the feature's sysreq tab -->
        <tr
          class="cursor-pointer hover:bg-base-200"
          tabindex="0"
          :aria-label="t('sysreq.viewFeature', { key: row.feature_key || `#${row.feature_id}` })"
          :title="t('sysreq.viewFeature', { key: row.feature_key || `#${row.feature_id}` })"
          @click="goFeature(row)"
          @keydown.enter="goFeature(row)"
        >
          <td class="text-xs max-w-40 truncate" :title="row.feature_title">{{ row.feature_title }}</td>
          <td class="text-xs">{{ row.repo_name }}</td>
          <td class="text-xs max-w-56 truncate" :title="row.title">{{ row.title }}</td>
          <td class="text-xs">
            <template v-if="row.requirement_id">{{ row.requirement_title || row.requirement_key || `#${row.requirement_id}` }}</template>
            <span v-else class="text-base-content/40">—</span>
          </td>
          <td class="text-xs">{{ row.spec_version_count }}</td>
          <td>
            <span v-if="row.running_pipelines > 0" class="badge badge-sm badge-soft badge-info">{{ row.running_pipelines }}</span>
            <span v-else class="text-xs text-base-content/40">0</span>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <!-- executions view filters server-side (sourceTotal is already the filtered count) →
             always the filtered copy; the guide copy belongs to the unfiltered all view -->
        <template v-if="sourceTotal === 0 && view === 'all'">
          {{ t('sysreq.emptyGuide') }}
          <button class="btn btn-xs btn-ghost text-primary" @click="router.push('/features')">{{ t('sysreq.goFeatures') }}</button>
        </template>
        <template v-else>{{ t('sysreq.emptyFiltered') }}</template>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { toast } from '../ui/feedback'
import { featureRefOf, projectKeyOf } from '../ui/entityKeys'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'

const router = useRouter()
const route = useRoute()
const { t } = useI18n()
const page = ref(1)

// View state mirrors ?view= (all | executions): the redirect /pipelines → /system-requirements?view=executions
// lands pre-filtered; switching the select rewrites the query (shareable) and reloads server-side.
const view = ref<'all' | 'executions'>(route.query.view === 'executions' ? 'executions' : 'all')

// E2: four states on the base (_silent; failures render via ErrorState)
const { data, loading, error, reload } = useAsyncPage(async () => {
  const params: Record<string, string> = {}
  if (view.value === 'executions') params.view = 'executions'
  const { data } = await api.get('/system-requirements', { params, _silent: true })
  return data || []
})
const list = computed(() => data.value || [])

onMounted(() => {
  // Drop a stale non-executions view= value (e.g. hand-typed ?view=all) for a clean URL.
  if (route.query.view !== undefined && route.query.view !== 'executions' && view.value === 'all') {
    router.replace({ query: { ...route.query, view: undefined } })
  }
})

watch(view, (v) => {
  page.value = 1
  router.replace({ query: { ...route.query, view: v === 'executions' ? 'executions' : undefined } })
  reload()
})

// Hand-edited URL while already on the page: adopt the query (guarded — the select's own replace
// triggers this watcher too, and only a real difference reloads).
watch(
  () => route.query.view,
  (q) => {
    const v = q === 'executions' ? 'executions' : 'all'
    if (v !== view.value) view.value = v
  },
)

// FeatureDetail consumes ?tab= (§9.4 deep link) — preselects its sysreq tab.
// Human-key cutover: nested key URL; the row carries feature_key, the project resolves
// through the cached bridge (fallback: resolve everything from the numeric feature id).
async function goFeature(row: any) {
  if (row.feature_key) {
    const ref = await featureRefOf(Number(row.feature_id))
    if (ref) {
      const pkey = await projectKeyOf(ref.project_id)
      if (pkey) {
        router.push(`/projects/${pkey}/features/${row.feature_key}?tab=sysreq`)
        return
      }
    }
  }
  toast(t('common.requestFailed'), 'error')
}

const matchRow = (row: any, kw: string) =>
  `${row.feature_title || ''} ${row.repo_name || ''} ${row.title || ''} ${row.requirement_title || ''}`
    .toLowerCase()
    .includes(kw.toLowerCase())
</script>
