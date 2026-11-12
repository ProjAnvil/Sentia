<template>
  <div>
    <!-- E5: keyset progressive loading — "load earlier records" (appended batches unshift; filtering mental model unchanged) -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <button
        class="btn btn-outline btn-sm"
        :disabled="loadingOlder || reachedEnd || loading"
        @click="loadOlder"
      >
        <span v-if="loadingOlder" class="loading loading-spinner loading-sm"></span>
        {{ reachedEnd ? t('audit.allLoaded') : loadingOlder ? t('audit.loadingMore') : t('audit.loadOlder') }}
      </button>
      <span class="text-xs text-base-content/40">{{ t('audit.filterScope', { n: combined.length }) }}</span>
    </div>

    <!-- Client-side filter bar (applies to loaded records; no network requests, no debounce needed) -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <label class="flex items-center gap-1">
        <span class="text-xs text-base-content/60">{{ t('audit.user') }}</span>
        <select v-model="fUser" class="select select-bordered select-sm w-36">
          <option value="">{{ t('audit.all') }}</option>
          <option v-for="u in userOptions" :key="u" :value="u">{{ u }}</option>
        </select>
      </label>
      <label class="flex items-center gap-1">
        <span class="text-xs text-base-content/60">{{ t('audit.actionType') }}</span>
        <select v-model="fAction" class="select select-bordered select-sm w-40">
          <option value="">{{ t('audit.all') }}</option>
          <option v-for="a in actionOptions" :key="a" :value="a">{{ a }}</option>
        </select>
      </label>
      <label class="flex items-center gap-1">
        <span class="text-xs text-base-content/60">{{ t('audit.timeRange') }}</span>
        <select v-model="fRange" class="select select-bordered select-sm w-32">
          <option value="all">{{ t('audit.all') }}</option>
          <option value="today">{{ t('audit.today') }}</option>
          <option value="7d">{{ t('audit.last7d') }}</option>
          <option value="30d">{{ t('audit.last30d') }}</option>
        </select>
      </label>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="filtered"
      :loading="loading"
      :error="error"
      :columns="7"
      size="sm"
      :page-size="50"
      :searchable="{ placeholder: t('audit.searchPh'), predicate: matchAudit }"
      @retry="reloadAll"
    >
      <template #columns>
        <th>ID</th><th>{{ t('audit.colTime') }}</th><th>{{ t('audit.user') }}</th><th>{{ t('audit.colAction') }}</th><th>{{ t('audit.colEntityType') }}</th><th>{{ t('audit.colEntityId') }}</th><th>{{ t('audit.colDetail') }}</th>
      </template>
      <template #row="{ row }">
        <tr>
          <td>{{ row.id }}</td>
          <td class="text-xs whitespace-nowrap">{{ row.ts }}</td>
          <td>{{ row.user_name }}</td>
          <td><code class="text-xs">{{ row.action }}</code></td>
          <td>{{ row.entity_type }}</td>
          <td>{{ row.entity_id }}</td>
          <td class="max-w-md truncate text-xs" :title="row.detail">{{ row.detail }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">{{ t('audit.empty') }}</template>
        <span v-else class="inline-flex items-center gap-2">
          {{ t('audit.emptyFiltered') }}
          <button class="btn btn-xs" @click="clearFilters">{{ t('audit.clearFilters') }}</button>
        </span>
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
import DataTable from '../ui/DataTable.vue'

const { t } = useI18n()

// E5: data keeps the first 300 rows; older is a keyset-appended batch (unshifted onto the head of the displayed list).
// before_id always takes "the smallest id in the current list" (including older).
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/audit', { _silent: true })
  return data || []
})
const older = ref<any[]>([])
const loadingOlder = ref(false)
const reachedEnd = ref(false)

const combined = computed<any[]>(() => [...older.value, ...(data.value || [])])

async function reloadAll() {
  older.value = []
  reachedEnd.value = false
  await reload()
}

async function loadOlder() {
  if (loadingOlder.value || reachedEnd.value || loading.value) return
  const before = combined.value.reduce((min, r) => (r.id < min ? r.id : min), Infinity)
  if (!Number.isFinite(before)) return
  loadingOlder.value = true
  try {
    const { data: batch } = await api.get('/audit', { params: { before_id: before }, _silent: true })
    const rows: any[] = batch || []
    if (!rows.length) {
      reachedEnd.value = true
      return
    }
    // id dedup assertion: rapid clicks must not produce duplicate rows
    const seen = new Set(combined.value.map((r) => r.id))
    older.value = [...rows.filter((r) => !seen.has(r.id)), ...older.value]
    if (rows.length < 300) reachedEnd.value = true
  } catch (e) {
    // errMsg (error-code spec §5.1): the interceptor does not toast _silent requests, so this goes through the errText
    // fallback chain (err.<CODE> entry → backend English original → axios message → generic copy).
    toast(errMsg(e), 'error')
  } finally {
    loadingOlder.value = false
  }
}

const page = ref(1)
const keyword = ref('')
const fUser = ref('')
const fAction = ref('')
const fRange = ref('all')

const userOptions = computed(() => [...new Set(combined.value.map((r) => r.user_name).filter(Boolean))].sort())
const actionOptions = computed(() => [...new Set(combined.value.map((r) => r.action).filter(Boolean))].sort())

function inRange(ts: string): boolean {
  if (fRange.value === 'all') return true
  const t = new Date(ts).getTime()
  if (Number.isNaN(t)) return true // parse failure passes conservatively to avoid wiping the whole table
  const now = new Date()
  if (fRange.value === 'today') {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
    return t >= d
  }
  const days = fRange.value === '7d' ? 7 : 30
  return t >= now.getTime() - days * 86400000
}

const filtered = computed(() =>
  combined.value.filter(
    (r) =>
      (!fUser.value || r.user_name === fUser.value) &&
      (!fAction.value || r.action === fAction.value) &&
      inRange(r.ts),
  ),
)

// Any filter change → immediately back to page 1 (clearing filters does not reset loaded data)
watch([fUser, fAction, fRange], () => (page.value = 1))

// Clear filters: one-click reset of filters and search, back to page 1 full data
function clearFilters() {
  fUser.value = ''
  fAction.value = ''
  fRange.value = 'all'
  keyword.value = ''
  page.value = 1
}

const matchAudit = (row: any, kw: string) =>
  `${row.action} ${row.detail || ''} ${row.entity_type} ${row.entity_id}`.toLowerCase().includes(kw.toLowerCase())
</script>
