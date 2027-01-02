<template>
  <div class="flex flex-col h-[calc(100vh-120px)] min-h-0 gap-3" data-testid="kanban-page">
    <!-- Toolbar: view tabs (multi-role users) + only-mine + reload (spec §5.2/§4) -->
    <div class="flex flex-wrap items-center gap-3">
      <div v-if="views.length > 1" role="tablist" :aria-label="t('kanban.viewTabsAria')" class="tabs tabs-boxed">
        <button
          v-for="v in views"
          :key="v"
          role="tab"
          class="tab"
          :class="{ 'tab-active': v === view }"
          :aria-selected="v === view"
          :data-testid="`kanban-tab-${v}`"
          @click="switchView(v)"
        >{{ t(`kanban.view.${v}`) }}</button>
      </div>
      <h2 v-else class="text-base font-semibold">{{ t(`kanban.view.${view}`) }}</h2>
      <div v-if="view === 'qa'" class="join">
        <button v-for="mode in ['progress', 'defects']" :key="mode" class="btn btn-sm join-item"
          :aria-pressed="defects === (mode === 'defects')" :class="{ 'btn-active': defects === (mode === 'defects') }"
          @click="switchQA(mode === 'defects')">{{ t(`kanban.${mode}`) }}</button>
      </div>
      <label class="label cursor-pointer gap-2 py-0 text-sm">
        <span class="label-text">{{ t('kanban.onlyMine') }}</span>
        <input
          type="checkbox"
          class="toggle toggle-sm toggle-primary"
          :checked="mine"
          data-testid="kanban-mine"
          @change="toggleMine(($event.target as HTMLInputElement).checked)"
        />
      </label>
      <button class="btn btn-ghost btn-sm btn-square" :title="t('kanban.refresh')" :aria-label="t('kanban.refresh')" @click="load()">
        <Icon name="refresh-cw" :size="16" />
      </button>
      <span v-if="truncated" class="text-xs text-warning" role="status">{{ t('kanban.truncated', { n: limit }) }}</span>
    </div>

    <!-- Board: one column per lifecycle stage, horizontal scroll on overflow -->
    <div v-if="initialLoading" class="flex-1 flex gap-3 overflow-hidden" role="status" :aria-label="t('kanban.loadingAria')">
      <div v-for="i in 5" :key="i" class="w-72 shrink-0 card card-sm card-border bg-base-100 shadow-sm">
        <div class="card-body p-3 gap-2">
          <div class="skeleton h-5 w-2/3"></div>
          <div class="skeleton h-16 w-full"></div>
          <div class="skeleton h-16 w-full"></div>
        </div>
      </div>
    </div>
    <div v-else-if="error" class="flex-1 flex items-center justify-center">
      <ErrorState :error="error" :title="t('kanban.loadFailed')">
        <template #action>
          <button class="btn btn-sm btn-outline" @click="load()">{{ t('errstate.retry') }}</button>
        </template>
      </ErrorState>
    </div>
    <div v-else ref="boardEl" class="flex-1 flex gap-3 overflow-x-auto pb-2">
      <section
        v-for="colId in columns"
        :key="colId"
        class="min-w-60 flex-1 flex flex-col rounded-xl bg-base-200/50 min-h-0"
        :data-testid="`kanban-col-${colId}`"
        :aria-label="colTitle(colId)"
      >
        <header class="flex items-center gap-2 px-3 py-2 border-b border-base-300">
          <span class="text-sm font-semibold truncate">{{ colTitle(colId) }}</span>
          <span class="badge badge-sm badge-ghost">{{ byColumn[colId]?.length || 0 }}</span>
        </header>
        <div class="flex flex-col flex-1 overflow-y-auto p-2 gap-2">
          <p v-if="!byColumn[colId]?.length" class="text-xs text-base-content/40 px-1 py-2">{{ t('kanban.emptyColumn') }}</p>
          <!-- daisyUI card composition: card-border/card-sm for the box, card-body for
               spacing, card-title for the headline, card-actions for badges/footer. -->
          <article
            v-for="c in byColumn[colId]"
            :key="c.key"
            role="button"
            tabindex="0"
            class="card card-sm card-border bg-base-100 shadow-sm cursor-pointer hover:shadow-sm transition-shadow"
            :data-testid="`kanban-card-${c.key}`"
            :title="t('kanban.cardJumpHint', { title: c.title })"
            @click="jumpCard(c)"
            @keydown.enter.prevent="jumpCard(c)"
            @keydown.space.prevent="jumpCard(c)"
          >
            <div class="card-body p-3 gap-2">
              <div class="card-actions items-center gap-2">
                <span class="badge badge-xs badge-outline font-mono">{{ c.key }}</span>
                <StatusBadge v-if="badgeOf(c)" size="xs" :name="badgeOf(c)" :cls="badgeClass(c)" />
              </div>
              <h3 class="card-title text-sm leading-snug line-clamp-2">{{ c.title }}</h3>
              <p v-if="view === 'pm' && c.meta?.total" class="text-xs">
                {{ t('kanban.services', { done: c.meta.passed || 0, total: c.meta.total }) }}
              </p>
              <p v-if="c.meta?.environment" class="text-xs">{{ c.meta.environment }}</p>
              <p v-if="view === 'qa' && !defects" class="text-xs" :class="{ 'text-warning': !c.meta?.total }">
                {{ c.meta?.total ? t('kanban.cases', { passed: c.meta.passed || 0, total: c.meta.total, failed: c.meta.failed || 0, pending: c.meta.total - (c.meta.passed || 0) - (c.meta.failed || 0) }) : t('kanban.missing') }}
              </p>
              <div v-if="c.meta?.blocked" class="card-actions">
                <span class="badge badge-warning badge-xs">{{ t(view === 'ops' ? 'kanban.notification' : 'kanban.unresolved') }}</span>
              </div>
              <p v-if="c.meta?.feature_title || c.meta?.repo_name" class="text-xs text-base-content/60 truncate">
                <template v-if="c.meta?.feature_title">{{ c.meta.feature_title }}</template>
                <template v-if="c.meta?.feature_title && c.meta?.repo_name"> · </template>
                <template v-if="c.meta?.repo_name">{{ c.meta.repo_name }}</template>
              </p>
              <p v-if="c.meta?.reject_reason" class="text-xs text-error line-clamp-2" :title="c.meta.reject_reason">
                {{ c.meta.reject_reason }}
              </p>
              <footer class="card-actions justify-between items-center gap-2 mt-auto pt-2 border-t border-base-200 text-xs text-base-content/50">
                <span class="truncate">{{ c.assignee || t('kanban.unassigned') }}</span>
                <time :datetime="c.updated_at" class="shrink-0">{{ fmtDate(c.updated_at) }}</time>
              </footer>
            </div>
          </article>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
// Kanban (/kanban, flagship 2026-11-19-kanban-group-board spec): group-perspective
// read-only boards. The backend picks the allowed views from the user's groups and
// stages every card into its lifecycle column; this page only renders and jumps.
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { useProject } from '../stores/project'
import ErrorState from '../ui/ErrorState.vue'
import Icon from '../ui/Icon.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import {
  defectSeverityBadgeClass, defectSeverityName,
  pipelineStatusBadgeClass, pipelineStatusName,
} from '../ui/labels'
import { fmtDate } from '../ui/format'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const project = useProject()

interface KanbanCard {
  key: string
  id: number
  title: string
  column_id: string
  route: string
  assignee: string
  updated_at: string
  meta?: {
    feature_title?: string
    repo_name?: string
    badge?: string
    reject_reason?: string
    environment?: string
    total?: number
    passed?: number
    failed?: number
    blocked?: boolean
  }
}
interface KanbanPayload {
  view: string
  mine: boolean
  truncated: boolean
  columns: string[]
  cards: KanbanCard[]
  views: string[]
}

const limit = 200 // mirrors the backend KanbanColumnLimit (spec §3.2)
const views = ref<string[]>([])
const view = ref('')
const mine = ref(false)
const defects = ref(false)
const truncated = ref(false)
const columns = ref<string[]>([])
const cards = ref<KanbanCard[]>([])
const initialLoading = ref(true)
const error = ref<any>(null)

const byColumn = computed(() => {
  const map: Record<string, KanbanCard[]> = {}
  for (const c of cards.value) (map[c.column_id] ||= []).push(c)
  return map
})

function colTitle(id: string): string {
  if (view.value === 'ops' && id === 'released') return t('kanban.production')
  if (view.value === 'qa' && id === 'testing') return t('kanban.inTesting')
  return t(`kanban.col.${id}`)
}

function badgeOf(c: KanbanCard): string {
  const raw = c.meta?.badge || ''
  if (!raw) return ''
  if (view.value === 'ops') return raw
  if (view.value === 'pm') return t('kanban.col.pending_release')
  if (view.value === 'qa') return defectSeverityName(raw)
  if (view.value === 'dev' && ['failed', 'paused', 'cancelled', 'rejected'].includes(raw)) return pipelineStatusName(raw)
  return ''
}
function badgeClass(c: KanbanCard): string {
  const raw = c.meta?.badge || ''
  if (view.value === 'ops' || view.value === 'pm') return 'badge-outline'
  if (view.value === 'dev') return pipelineStatusBadgeClass(raw)
  return defectSeverityBadgeClass(raw)
}

function jumpCard(c: KanbanCard) {
  router.push(c.route)
}

// URL is the state carrier (user ruling: path=identity, query=state) — view/mine
// sync both ways so refresh/back keep the board.
let requestId = 0
async function load() {
  const id = ++requestId
  error.value = null
  try {
    const { data } = await api.get<KanbanPayload>('/kanban', {
      params: { view: view.value || undefined, mine: mine.value ? 1 : undefined, defects: defects.value ? 1 : undefined },
      _silent: true,
    })
    if (id !== requestId) return
    views.value = data.views
    view.value = data.view
    truncated.value = data.truncated
    columns.value = data.columns
    cards.value = data.cards
    const q: Record<string, string> = {}
    if (data.view) q.view = data.view
    if (mine.value) q.mine = '1'
    if (data.view === 'qa' && defects.value) q.defects = '1'
    router.replace({ query: q })
  } catch (e) {
    if (id === requestId) error.value = e
  } finally {
    if (id === requestId) initialLoading.value = false
  }
}

function switchView(v: string) {
  if (v === view.value) return
  view.value = v
  defects.value = false
  initialLoading.value = true
  cards.value = []
  load()
}
function switchQA(showDefects: boolean) {
  if (showDefects === defects.value) return
  defects.value = showDefects
  initialLoading.value = true
  load()
}
function toggleMine(on: boolean) {
  mine.value = on
  load()
}

// Project switch re-scopes the board (ids arrive via the http interceptor).
watch(() => project.projectId, () => {
  if (!initialLoading.value) load()
})

onMounted(() => {
  view.value = typeof route.query.view === 'string' ? route.query.view : ''
  defects.value = view.value === 'qa' && route.query.defects === '1'
  mine.value = route.query.mine === '1'
  load()
})
</script>
