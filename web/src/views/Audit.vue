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

    <!-- Client-side filter bar (applies to loaded records; no network requests, no debounce needed).
         The time range is NOT client-side anymore: the quick chips below refetch with a
         server-side since window (platform hardening T5). -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <label class="flex items-center gap-2">
        <span class="text-xs text-base-content/60">{{ t('audit.user') }}</span>
        <select v-model="fUser" class="select select-bordered select-sm w-36">
          <option value="">{{ t('audit.all') }}</option>
          <option v-for="u in userOptions" :key="u" :value="u">{{ u }}</option>
        </select>
      </label>
      <label class="flex items-center gap-2">
        <span class="text-xs text-base-content/60">{{ t('audit.actionType') }}</span>
        <select v-model="fAction" class="select select-bordered select-sm w-40">
          <option value="">{{ t('audit.all') }}</option>
          <option v-for="a in actionOptions" :key="a" :value="a">{{ a }}</option>
        </select>
      </label>
    </div>

    <!-- Server-side since quick chips (platform hardening T5): today / last-7-days /
         last-30-days refetch /audit?since=<RFC3339> (inclusive lower bound, applied
         before the keyset cursor); the all chip drops the param. until stays
         server-supported but has no UI (spec §4). -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <span class="text-xs text-base-content/60">{{ t('audit.timeRange') }}</span>
      <div class="join" role="group" :aria-label="t('audit.timeRange')">
        <button
          v-for="opt in rangeOptions"
          :key="opt.value"
          type="button"
          class="btn btn-xs join-item"
          :class="quickRange === opt.value ? 'btn-primary' : 'btn-ghost'"
          :aria-pressed="quickRange === opt.value"
          @click="quickRange = opt.value"
        >
          {{ opt.label }}
        </button>
      </div>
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
          <td class="tabular-nums text-right">{{ row.id }}</td>
          <td class="text-xs whitespace-nowrap">{{ row.ts }}</td>
          <td>
            <span class="inline-flex items-center gap-2">
              {{ row.user_name }}
              <!-- agent-tools (2026-11-21): the execution-surface badge — agent marks an
                   on-behalf-of chat-agent write, mcp an external MCP client call. -->
              <span v-if="row.via === 'agent'" class="badge badge-xs badge-primary badge-outline" data-testid="audit-via-agent">AI</span>
              <span v-else-if="row.via === 'mcp'" class="badge badge-xs badge-ghost">MCP</span>
            </span>
          </td>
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

// Server-side since window (platform hardening T5): the active quick chip's
// RFC3339 lower bound, or undefined for the all chip. Refetches on every change;
// the keyset cursor (loadOlder) carries it along so older batches stay in-window.
const quickRange = ref<'all' | 'today' | '7d' | '30d'>('all')
const rangeOptions = computed(() => [
  { value: 'all' as const, label: t('audit.all') },
  { value: 'today' as const, label: t('audit.today') },
  { value: '7d' as const, label: t('audit.last7d') },
  { value: '30d' as const, label: t('audit.last30d') },
])

function sinceParam(): string | undefined {
  if (quickRange.value === 'all') return undefined
  const now = new Date()
  if (quickRange.value === 'today') {
    return new Date(now.getFullYear(), now.getMonth(), now.getDate()).toISOString()
  }
  const days = quickRange.value === '7d' ? 7 : 30
  return new Date(now.getTime() - days * 86400000).toISOString()
}

// E5: data keeps the first 300 rows; older is a keyset-appended batch (unshifted onto the head of the displayed list).
// before_id always takes "the smallest id in the current list" (including older).
const { data, loading, error, reload } = useAsyncPage(async () => {
  const since = sinceParam()
  const { data } = await api.get('/audit', { params: since ? { since } : undefined, _silent: true })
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
    const since = sinceParam()
    const { data: batch } = await api.get('/audit', {
      params: since ? { before_id: before, since } : { before_id: before },
      _silent: true,
    })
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

const userOptions = computed(() => [...new Set(combined.value.map((r) => r.user_name).filter(Boolean))].sort())
const actionOptions = computed(() => [...new Set(combined.value.map((r) => r.action).filter(Boolean))].sort())

// User/action stay client-side over the loaded rows (the since window already
// narrowed the server result set).
const filtered = computed(() =>
  combined.value.filter(
    (r) => (!fUser.value || r.user_name === fUser.value) && (!fAction.value || r.action === fAction.value),
  ),
)

// Any client filter change → immediately back to page 1 (clearing filters does not reset loaded data)
watch([fUser, fAction], () => (page.value = 1))

// A since chip change is a new server query: reset the keyset stack and page,
// then refetch (the window applies before the keyset cursor server-side).
watch(quickRange, () => {
  page.value = 1
  void reloadAll()
})

// Clear filters: one-click reset of filters and search, back to page 1 full data
function clearFilters() {
  fUser.value = ''
  fAction.value = ''
  quickRange.value = 'all'
  keyword.value = ''
  page.value = 1
}

const matchAudit = (row: any, kw: string) =>
  `${row.action} ${row.detail || ''} ${row.entity_type} ${row.entity_id}`.toLowerCase().includes(kw.toLowerCase())
</script>
