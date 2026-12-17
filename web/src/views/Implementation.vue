<template>
  <div>
    <!-- Toolbar: filter chips + search left, the single dispatch entry right (2026-11-22
         redesign: this page lists implementation RUNS — no draft state, one row per
         pipeline run; the old per-shard "start" modal is retired in favor of the wizard). -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <div class="join">
        <input
          v-model.trim="keyword"
          class="input input-bordered input-sm join-item w-56"
          :placeholder="t('impl.searchPh')"
          :aria-label="t('impl.searchAria')"
          type="search"
        />
        <button
          v-for="f in FILTERS"
          :key="f"
          class="btn btn-sm join-item"
          :class="filter === f ? 'btn-primary' : 'btn-ghost'"
          :aria-pressed="filter === f"
          @click="setFilter(f)"
        >{{ t(`impl.filter${FILTER_LABEL[f]}`) }}</button>
      </div>
      <div class="ml-auto flex items-center gap-2">
        <span class="text-xs text-base-content/40 hidden md:inline">{{ t('impl.subtitle') }}</span>
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canCreate"
          :denied-reason="deniedText"
          @click="router.push('/implementation/new')"
        >{{ t('impl.newRun') }}</DeniedButton>
      </div>
    </div>

    <!-- Four states: skeleton / error / empty guide / card list -->
    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />
    <div v-else-if="!rows.length" class="card bg-base-100 shadow-sm">
      <div class="card-body p-8 text-center text-sm text-base-content/50">
        {{ t('impl.emptyGuide') }}
        <DeniedButton
          class="btn btn-xs btn-ghost text-primary mt-2"
          :denied="!canCreate"
          :denied-reason="deniedText"
          @click="router.push('/implementation/new')"
        >{{ t('impl.newRun') }}</DeniedButton>
      </div>
    </div>
    <div v-else class="flex flex-col gap-2">
      <div
        v-for="r in filtered"
        :key="r.id"
        class="card bg-base-100 shadow-sm hover:bg-base-200/40 transition-colors cursor-pointer"
        tabindex="0"
        :aria-label="t('impl.viewRun', { key: r.key || `#${r.id}` })"
        @click="openRun(r)"
        @keydown.enter.self="openRun(r)"
      >
        <div class="card-body p-4 gap-1.5">
          <div class="flex items-center gap-2 flex-wrap">
            <KeyBadge>{{ r.key || `#${r.id}` }}</KeyBadge>
            <span class="font-medium text-sm truncate max-w-72" :title="runTitle(r)">{{ runTitle(r) }}</span>
            <span v-if="r.sr_key" class="badge badge-ghost badge-xs font-mono" :title="r.sr_title">{{ r.sr_key }}</span>
            <span class="badge badge-outline badge-xs">spec v{{ r.spec_version }}</span>
            <span class="text-xs text-base-content/50">{{ r.repo_name }}</span>
            <StatusBadge size="sm" :name="pipelineStatusName(r.status)" :cls="pipelineStatusBadgeClass(r.status)" />
            <span class="ml-auto text-xs text-base-content/40 font-mono truncate max-w-48 hidden lg:inline" :title="r.branch_name">{{ r.branch_name }}</span>
          </div>
          <div class="flex items-center gap-2 flex-wrap text-xs text-base-content/50">
            <span class="font-mono">{{ r.executor }}</span>
            <span>·</span>
            <span>{{ r.created_by }}</span>
            <span>·</span>
            <span :title="r.created_at">{{ fmtDate(r.created_at) }}</span>
            <template v-if="isLive(r.status)">
              <span>·</span>
              <span class="flex items-center gap-1">
                <span class="loading loading-spinner loading-xs"></span>{{ t('pd.inProgress') }}
              </span>
            </template>
            <template v-else-if="diffCount(r) > 0">
              <span>·</span>
              <span class="text-success">+{{ diffAdds(r) }}</span>
              <span class="text-error">−{{ diffDels(r) }}</span>
              <span>{{ t('impl.filesN', { n: diffCount(r) }) }}</span>
            </template>
            <!-- Direct entry to the run's file audit tab (Monaco diff) -->
            <button
              class="btn btn-xs btn-outline ml-auto"
              :aria-label="t('impl.auditBtn')"
              :data-testid="`impl-audit-${r.id}`"
              @click.stop="openAudit(r)"
            >{{ t('impl.auditBtn') }}</button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// Implementation runs list (2026-11-22 redesign): one card per pipeline RUN — no draft
// state, live/finished only; the 11 backend statuses collapse into the filter
// vocabulary (running / review / done) while each card keeps its exact status badge
// (labels.ts pipelineStatus*, single source). Row card = entry (2026-11-20 ruling) →
// the nested-key workbench /projects/:pkey/pipelines/:plkey; ?status= is shareable.
// Dispatch lives in the /implementation/new wizard; the old per-shard start modal retired.
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { listPipelines, type Pipeline } from '../api/pipelines'
import { useAsyncPage } from '../ui/useAsyncPage'
import { usePolling } from '../ui/usePolling'
import { pipelineUrl } from '../ui/entityKeys'
import { pipelineStatusName, pipelineStatusBadgeClass, rbacDeniedText } from '../ui/labels'
import { fmtDate } from '../ui/format'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const route = useRoute()
const router = useRouter()
// The backend requires entity:write to dispatch a pipeline (same gate as the wizard)
const canCreate = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

// ---------- Status grouping: the page's two-state vocabulary ----------
// live (queued→reporting, paused included — resumable, not terminal) / review / done.
const LIVE = ['queued', 'dispatching', 'coding', 'testing', 'reporting', 'paused']
const isLive = (s: string) => LIVE.includes(s)

const FILTERS = ['all', 'running', 'review', 'done'] as const
type Filter = (typeof FILTERS)[number]
const FILTER_LABEL: Record<Filter, string> = { all: 'All', running: 'Running', review: 'Review', done: 'Done' }

function groupOf(s: string): Filter {
  if (s === 'waiting_review') return 'review'
  if (isLive(s)) return 'running'
  return 'done'
}

const filter = ref<Filter>('all')
const keyword = ref('')

function setFilter(f: Filter) {
  filter.value = f
  Promise.resolve(router.replace({ query: f === 'all' ? {} : { status: f } })).catch(() => {})
}

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await listPipelines({ _silent: true })
  return (data?.pipelines || []) as Pipeline[]
})
const rows = computed(() => data.value || [])

const filtered = computed(() => {
  const kw = keyword.value.toLowerCase()
  return rows.value.filter((r) => {
    if (filter.value !== 'all' && groupOf(r.status) !== filter.value) return false
    if (!kw) return true
    return `${runTitle(r)} ${r.branch_name} ${r.repo_name || ''} ${r.key || ''}`.toLowerCase().includes(kw)
  })
})

// Card copy: the shard title when present, else the feature title (legacy full-spec runs)
function runTitle(r: Pipeline): string {
  return r.sr_title || r.feature_title || `#${r.feature_id}`
}

// +n/−m summary from the persisted diff_stat (terminal rows; live rows show the spinner)
function parsedDiff(r: Pipeline): { path: string; add: number; del: number }[] {
  if (!r.diff_stat) return []
  try {
    const v = JSON.parse(r.diff_stat)
    return Array.isArray(v) ? v : []
  } catch {
    return []
  }
}
const diffCount = (r: Pipeline) => parsedDiff(r).length
const diffAdds = (r: Pipeline) => parsedDiff(r).reduce((n, f) => n + (f.add || 0), 0)
const diffDels = (r: Pipeline) => parsedDiff(r).reduce((n, f) => n + (f.del || 0), 0)

// Card = entry (2026-11-20 ruling): navigate to the nested-key workbench route
async function openRun(r: Pipeline) {
  const url = await pipelineUrl(r.id)
  if (url) router.push(url)
}
// Shareable deep link straight into the audit tab of the run workbench.
async function openAudit(r: Pipeline) {
  const url = await pipelineUrl(r.id)
  if (url) router.push(`${url}?tab=files`)
}

// 10s silent polling only while any run is live; an all-terminal list never polls
// (Implementation precedent). data ref assignment keeps the four-state plumbing intact.
const polling = usePolling(async () => {
  try {
    const { data: d } = await listPipelines({ _silent: true })
    data.value = (d?.pipelines || []) as Pipeline[]
    if (!data.value.some((r) => isLive(r.status) || r.status === 'waiting_review')) polling.stop()
  } catch {
    throw new Error('poll failed') // base handles backoff/degradation
  }
}, { interval: 10_000 })

onMounted(() => {
  const q = String(route.query.status || '')
  if ((FILTERS as readonly string[]).includes(q) && q !== 'all') filter.value = q as Filter
})

// The list lands async (useAsyncPage), so the live-check rides a rows watch rather than
// onMounted: start polling the moment a live row first appears; the poll fn stops itself
// when the list turns all-terminal.
watch(rows, (rs) => {
  if (rs.some((r) => isLive(r.status) || r.status === 'waiting_review') && !polling.active.value) polling.start()
}, { immediate: true })
</script>
