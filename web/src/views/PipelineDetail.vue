<template>
  <div>
    <!-- E2: first load on the four-state base (detail skeleton / ErrorState / 404 NotFoundState) -->
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('pd.loadFailed')" @retry="reload" />
    <NotFoundState
      v-else-if="notFound"
      :title="t('pd.notFoundTitle')"
      :desc="t('pd.notFoundDesc')"
      :back-to="{ text: t('pd.backToList'), to: '/pipelines' }"
    />

    <template v-else>
      <div class="breadcrumbs breadcrumbs-text-sm mb-3">
        <ul>
          <li><router-link to="/pipelines">{{ t('menu.pipelines') }}</router-link></li>
          <li class="opacity-60" aria-current="page"><KeyBadge>{{ pipeline.key }}</KeyBadge></li>
        </ul>
      </div>
      <!-- Header card: key badge + feature link + spec version + executor + status + actions -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-5">
          <div class="flex items-center gap-3 flex-wrap">
            <h3 class="text-lg font-bold">{{ t('pd.title', { key: pipeline.key }) }}</h3>
            <StatusBadge :name="pipelineStatusName(pipeline.status)" :cls="pipelineStatusBadgeClass(pipeline.status)" />
            <!-- Feature link: a parent link → NEW BROWSER TAB (ruling #2, 2026-11-20); the nested
                 key URL warms through the cached bridges, a plain label shows until it lands -->
            <a
              v-if="featureHref"
              class="link link-primary text-sm"
              :href="featureHref"
              target="_blank"
              rel="noopener"
              :title="t('pd.viewFeature', { key: featureKey }) + ' · ' + t('common.opensInNewTab')"
            >Feature {{ featureKey || '…' }}</a>
            <span v-else class="link link-primary text-sm cursor-default" :title="t('pd.viewFeature', { key: featureKey })">Feature {{ featureKey || '…' }}</span>
            <KeyBadge>spec v{{ pipeline.spec_version }}</KeyBadge>
            <span class="badge badge-outline badge-sm">{{ pipeline.executor }}</span>
            <span class="text-xs text-base-content/50 font-mono truncate max-w-56" :title="pipeline.branch_name">{{ pipeline.branch_name }}</span>
            <div class="ml-auto flex items-center gap-2">
              <!-- E2: the "live" indicator = polling.active -->
              <span
                v-if="polling.active.value"
                class="text-xs text-base-content/40 flex items-center gap-1"
                :title="t('pd.liveTitle')"
              >
                <span class="loading loading-spinner loading-xs"></span>{{ t('pd.live') }}
              </span>
              <button v-if="isRunning" class="btn btn-sm btn-warning" :disabled="acting" @click="act('pause')">{{ t('pd.pause') }}</button>
              <button v-if="pipeline.status === 'paused'" class="btn btn-sm" :disabled="acting" @click="act('resume')">{{ t('pd.resume') }}</button>
              <button
                v-if="!isTerminalStatus"
                class="btn btn-sm btn-error btn-outline"
                :disabled="acting"
                @click="act('cancel')"
              >{{ t('pd.cancelBtn') }}</button>
            </div>
          </div>
          <div v-if="pipeline.error" class="text-xs text-error mt-2 whitespace-pre-wrap break-all">{{ pipeline.error }}</div>
        </div>
      </div>

      <div class="grid xl:grid-cols-4 gap-4 mt-4">
        <!-- Left column: four-stage progress bar -->
        <div class="xl:col-span-1 card bg-base-100 shadow-sm self-start">
          <div class="card-body p-5">
            <h4 class="font-semibold mb-2">{{ t('pd.stagesTitle') }}</h4>
            <ul class="steps steps-vertical w-full">
              <li v-for="(st, i) in STAGES" :key="st" class="step" :class="stageClass(i)" data-content="">
                <div class="w-full text-left py-1">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-medium text-sm">{{ stageName(st) }}</span>
                    <span
                      v-if="pipeline.stage === st && !isTerminalStatus"
                      class="badge badge-xs"
                      :class="pipeline.status === 'paused' ? 'badge-warning' : 'badge-info'"
                    >{{ pipeline.status === 'paused' ? t('pd.pausedBadge') : t('pd.inProgress') }}</span>
                  </div>
                  <button
                    v-if="pipeline.status === 'failed' && pipeline.stage === st"
                    class="btn btn-xs mt-2"
                    :disabled="acting"
                    @click="act('retry')"
                  >{{ t('pd.retry') }}</button>
                </div>
              </li>
            </ul>
          </div>
        </div>

        <!-- Right column: tabs (logs / test results / changes & write-back) -->
        <div class="xl:col-span-3 card bg-base-100 shadow-sm">
          <div class="card-body p-5">
            <!-- B1: tabs arrow-key switching (role=tablist/tab + ArrowLeft/Right) -->
            <div
              ref="tablistEl"
              role="tablist"
              class="tabs tabs-bordered"
              @keydown="onTablistKeydown"
            >
              <button role="tab" :aria-selected="tab === 'logs'" class="tab" :class="{ 'tab-active': tab === 'logs' }" @click="tab = 'logs'">{{ t('pd.tabLogs') }}</button>
              <button
                role="tab"
                :aria-selected="tab === 'tests'"
                class="tab"
                :class="{ 'tab-active': tab === 'tests' }"
                :disabled="!testReport"
                :title="!testReport ? t('pd.noTestReport') : undefined"
                @click="tab = 'tests'"
              >{{ t('pd.tabTests') }}</button>
              <button
                role="tab"
                :aria-selected="tab === 'diff'"
                class="tab"
                :class="{ 'tab-active': tab === 'diff' }"
                :disabled="!diffReady"
                :title="!diffReady ? t('pd.diffLockedTitle') : undefined"
                @click="openDiff"
              >{{ t('pd.tabDiff') }}</button>
            </div>

            <!-- (1) Log stream -->
            <div v-if="tab === 'logs'">
              <div v-if="pipeline.stale_heartbeat" role="alert" class="alert alert-warning py-2 text-sm mb-2">
                <span>{{ t('pd.staleHeartbeat') }}</span>
              </div>
              <!-- E2: connection-lost strip = base polling.degraded (consecutive-failure degraded semantics) -->
              <div
                v-if="polling.degraded.value"
                role="status"
                class="text-xs text-warning bg-warning/10 rounded px-3 py-1.5 mb-2 transition-all duration-200 ease-out"
              >{{ t('pd.degraded') }}</div>

              <div class="relative">
                <div
                  ref="logBox"
                  class="bg-neutral text-neutral-content rounded p-3 h-[480px] overflow-y-auto font-mono text-xs leading-5"
                  @scroll="onScroll"
                >
                  <div v-if="collapsedCount > 0" class="text-center text-neutral-content/40 mb-1">
                    {{ t('pd.collapsed', { n: collapsedCount, cap: RENDER_CAP }) }}
                  </div>
                  <div
                    v-for="e in visibleLogs"
                    :key="e.seq"
                    class="flex gap-2 items-start whitespace-pre-wrap break-all"
                  >
                    <span class="text-neutral-content/50 shrink-0">{{ e.ts }}</span>
                    <span class="shrink-0"><span class="badge badge-xs" :class="channelBadge(e.channel)">{{ e.channel }}</span></span>
                    <span class="min-w-0 flex-1">{{ e.text }}</span>
                  </div>
                  <div v-if="!logs.length" class="text-neutral-content/40 text-center py-8">{{ t('pd.noLogs') }}</div>
                </div>
                <!-- Bottom sticky bar: pause following when ≥40px from the bottom -->
                <div
                  v-if="logs.length && !following"
                  class="absolute bottom-3 left-1/2 -translate-x-1/2 flex items-center gap-2 bg-base-300/95 rounded-full px-3 py-1 text-xs shadow"
                >
                  <span>{{ t('pd.followPaused') }}</span>
                  <button class="btn btn-xs" @click="jumpToBottom">{{ t('pd.jumpLatest') }}</button>
                </div>
              </div>
            </div>

            <!-- (2) Test results -->
            <div v-else-if="tab === 'tests'">
              <template v-if="testReport">
                <div class="flex items-center gap-2 flex-wrap text-sm mb-3">
                  <span class="badge badge-success badge-sm">{{ t('pd.passed', { n: testReport.passed }) }}</span>
                  <span class="badge badge-error badge-sm">{{ t('pd.failed', { n: testReport.failed }) }}</span>
                  <span class="badge badge-ghost badge-sm">{{ t('pd.skipped', { n: testReport.skipped }) }}</span>
                  <span class="text-xs text-base-content/50">{{ t('pd.duration', { dur: testReport.duration || '—' }) }}</span>
                  <span class="badge badge-sm" :class="testReport.exit_code === 0 ? 'badge-success' : 'badge-error'">exit {{ testReport.exit_code }}</span>
                  <span class="font-mono text-xs text-base-content/50 truncate max-w-64" :title="testReport.cmd">{{ testReport.cmd }}</span>
                </div>
                <table class="table table-zebra table-sm">
                  <thead><tr><th>{{ t('pd.colCase') }}</th><th class="w-24">{{ t('pd.colResult') }}</th><th class="w-24">{{ t('pd.colTime') }}</th></tr></thead>
                  <tbody>
                    <tr v-for="c in testReport.cases || []" :key="c.name">
                      <td class="font-mono text-xs break-all">{{ c.name }}</td>
                      <td><span class="badge badge-xs" :class="caseBadge(c.result)">{{ caseName(c.result) }}</span></td>
                      <td class="text-xs">{{ c.duration }}</td>
                    </tr>
                    <tr v-if="!(testReport.cases || []).length">
                      <td colspan="3" class="text-center text-sm text-base-content/40 py-6">{{ t('pd.noCases') }}</td>
                    </tr>
                  </tbody>
                </table>
                <template v-if="testReport.failed > 0 && testReport.raw_tail">
                  <div class="text-xs font-semibold text-error mt-4 mb-2">{{ t('pd.rawTailTitle') }}</div>
                  <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ testReport.raw_tail }}</pre>
                </template>
              </template>
              <p v-else class="text-sm text-base-content/40 py-8 text-center">{{ t('pd.noTestReport') }}</p>
            </div>

            <!-- (3) Changes & write-back -->
            <div v-else-if="tab === 'diff'">
              <!-- waiting_review: manual review card -->
              <div v-if="pipeline.status === 'waiting_review'" role="alert" class="alert alert-warning mb-4 flex-wrap">
                <div class="flex-1 min-w-56">
                  <div class="font-semibold text-sm">{{ t('pd.reviewTitle') }}</div>
                  <div class="text-xs">{{ t('pd.reviewDesc') }}</div>
                </div>
                <div class="flex gap-2">
                  <button class="btn btn-success btn-sm" :disabled="reviewing" @click="review(true)">{{ t('pd.approve') }}</button>
                  <button class="btn btn-error btn-sm" :disabled="reviewing" @click="review(false)">{{ t('pd.reject') }}</button>
                </div>
              </div>
              <div v-if="pipeline.review_comment" class="text-xs text-base-content/60 mb-3">
                {{ t('pd.reviewCommentLabel') }}{{ pipeline.review_comment }}<template v-if="pipeline.review_by">（{{ pipeline.review_by }}）</template>
              </div>

              <div class="flex items-center gap-2 flex-wrap mb-3">
                <span class="badge badge-sm" :class="(diff?.pushed ?? pipeline.pushed) ? 'badge-success' : 'badge-warning'">
                  {{ (diff?.pushed ?? pipeline.pushed) ? t('pd.pushed') : t('pd.notPushed') }}
                </span>
                <span class="text-xs text-base-content/50">{{ t('pd.fileCount', { n: (diff?.files || []).length }) }}</span>
                <button
                  v-if="pipeline.status === 'success'"
                  class="btn btn-primary btn-xs ml-auto"
                  :disabled="backfilling"
                  @click="backfill"
                >{{ t('pd.backfillBtn') }}</button>
              </div>
              <table class="table table-zebra table-sm">
                <thead><tr><th>{{ t('pd.colFile') }}</th><th class="w-36">{{ t('pd.colChange') }}</th></tr></thead>
                <tbody>
                  <tr v-for="f in diff?.files || []" :key="f.path">
                    <td class="font-mono text-xs break-all">{{ f.path }}</td>
                    <td class="text-xs whitespace-nowrap"><span class="text-success">+{{ f.add }}</span> <span class="text-error">-{{ f.del }}</span></td>
                  </tr>
                  <tr v-if="!(diff?.files || []).length">
                    <td colspan="2" class="text-center text-sm text-base-content/40 py-6">{{ t('pd.noDiffFiles') }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  backfillPipeline,
  getPipeline,
  pipelineAction,
  pipelineDiff,
  pipelineLogs,
  reviewPipeline,
  type Pipeline,
} from '../api/pipelines'
import { confirmDialog, promptDialog, toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { usePolling } from '../ui/usePolling'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import { pipelineStatusName, pipelineStatusBadgeClass } from '../ui/labels'
import { featureRefOf, featureUrl, resolvePipelineByKeys } from '../ui/entityKeys'

// ---------- Types (backend snake_case passthrough, no mapping) ----------

// GET /pipelines/:id = the Pipeline entity + top-level derived field stale_heartbeat
interface PipelineDetail extends Pipeline {
  stale_heartbeat: boolean
  base_branch?: string
  test_report?: string
  review_comment?: string
  review_by?: string
  heartbeat_at?: string
  finished_at?: string
}

interface RawEvent { seq: number; channel: string; payload: string; created_at: string }
interface LogRow { seq: number; ts: string; channel: string; text: string }
interface DiffFile { path: string; add: number; del: number }
interface DiffInfo { files: DiffFile[]; branch: string; pushed: boolean }
interface TestCaseRow { name: string; result: string; duration: string }
interface TestReport {
  cmd: string; exit_code: number; passed: number; failed: number; skipped: number
  duration: string; cases: TestCaseRow[] | null; raw_tail: string
}

// ---------- Constants and mappings ----------

const STAGES = ['dispatching', 'coding', 'testing', 'reporting'] as const
// Stage display names resolve via the dictionary (pd.stage.*, locale-reactive at render time)
const stageName = (st: string) => t(`pd.stage.${st}`)

// Status badges uniformly via labels.ts (P1-5: removed this file's and Pipelines.vue's own STATUS constants)
// See imports for pipelineStatusName / pipelineStatusBadgeClass.

// Terminal states that stop polling (waiting_review stops polling; review/write-back actions restart it manually)
const TERMINAL = ['success', 'failed', 'cancelled', 'rejected', 'waiting_review']
const isTerminal = (s?: string) => !!s && TERMINAL.includes(s)
const RUNNING = ['dispatching', 'coding', 'testing', 'reporting']

// channel → five badge colors
const CHANNEL_BADGE: Record<string, string> = {
  dispatch: 'badge-info',
  agent: 'badge-primary',
  plugin: 'badge-secondary',
  test: 'badge-accent',
  system: 'badge-warning',
}
const channelBadge = (c: string) => CHANNEL_BADGE[c] || 'badge-ghost'
const caseBadge = (r: string) => ({ pass: 'badge-success', fail: 'badge-error', skip: 'badge-ghost' } as Record<string, string>)[r] || 'badge-ghost'
// Case-result labels resolve via the dictionary (locale-reactive at render time)
const caseName = (r: string) =>
  ({ pass: t('pd.casePass'), fail: t('pd.caseFail'), skip: t('pd.caseSkip') } as Record<string, string>)[r] || r

// ---------- Route and base state ----------

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
// Human-key cutover: the route addresses the pipeline by /projects/:pkey/pipelines/:plkey;
// the numeric id resolves through the cached bridges (entityKeys) and every API call below
// (detail/logs/actions/diff/review) keeps using it.
const pid = ref(0)
// Header feature link: resolved key label + async navigation target
const featureKey = ref('')
const featureHref = ref('')

const pipeline = ref<PipelineDetail | null>(null)

const tab = ref<'logs' | 'tests' | 'diff'>('logs')
const logs = ref<LogRow[]>([])
const cursor = ref(0) // the last fetched seq (incremental cursor)
const following = ref(true) // auto-follow logs (within <40px of the bottom)
const logBox = ref<HTMLDivElement>()
const tablistEl = ref<HTMLDivElement>()

const diff = ref<DiffInfo | null>(null)

const acting = ref(false) // pause/resume/cancel/retry submitting
const reviewing = ref(false)
const backfilling = ref(false)

// ---------- B1: tab arrow-key switching ----------
function onTablistKeydown(e: KeyboardEvent) {
  if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
  e.preventDefault()
  const btns = Array.from(tablistEl.value?.querySelectorAll<HTMLButtonElement>('button[role="tab"]:not([disabled])') || [])
  if (!btns.length) return
  const idx = btns.indexOf(document.activeElement as HTMLButtonElement)
  const next = e.key === 'ArrowRight' ? (idx + 1 + btns.length) % btns.length : (idx - 1 + btns.length) % btns.length
  btns[next]?.focus()
  btns[next]?.click()
}

// ---------- Derived ----------

const isTerminalStatus = computed(() => isTerminal(pipeline.value?.status))
const isRunning = computed(() => !!pipeline.value && RUNNING.includes(pipeline.value.status))

// Per-render cap: >200 rows renders only the last 200 + a collapse notice on top
const RENDER_CAP = 200
const visibleLogs = computed(() => (logs.value.length > RENDER_CAP ? logs.value.slice(-RENDER_CAP) : logs.value))
const collapsedCount = computed(() => Math.max(0, logs.value.length - RENDER_CAP))

// test_report is a JSON string (T8 TestReport); parse failure/empty → null (the tab disables accordingly)
const testReport = computed<TestReport | null>(() => {
  const raw = pipeline.value?.test_report
  if (!raw) return null
  try {
    const r = JSON.parse(raw)
    return r && typeof r === 'object' ? (r as TestReport) : null
  } catch {
    return null
  }
})

// Changes tab availability: entering write-back (reporting) or later; failed can only have a diff when the reporting stage failed
const diffReady = computed(() => {
  const s = pipeline.value?.status
  if (!s) return false
  if (['reporting', 'waiting_review', 'success', 'rejected'].includes(s)) return true
  return s === 'failed' && pipeline.value?.stage === 'reporting'
})

// Stage bar coloring (the FeatureDetail stepClass pattern):
// current=step-primary (paused=step-warning), completed=step-success, failed stage=step-error.
// failed/rejected keeps the stage at failure → that stage gets error; success all green; cancelled stays put, unlit.
function stageClass(i: number): string {
  const p = pipeline.value
  if (!p) return ''
  if (p.status === 'success') return 'step-success'
  const cur = STAGES.indexOf(p.stage as (typeof STAGES)[number])
  if (p.status === 'failed' || p.status === 'rejected') {
    if (cur < 0) return ''
    return i < cur ? 'step-success' : i === cur ? 'step-error' : ''
  }
  if (p.status === 'cancelled') return cur >= 0 && i < cur ? 'step-success' : ''
  if (p.status === 'waiting_review') return i < STAGES.length - 1 ? 'step-success' : 'step-primary'
  if (cur < 0) return ''
  if (i < cur) return 'step-success'
  if (i === cur) return p.status === 'paused' ? 'step-warning' : 'step-primary'
  return ''
}

// ---------- Log stream ----------

function fmtTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const p = (n: number) => String(n).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

// payload is a JSON string shaped {"text": "...", ...data} (T7 emit); falls back to the raw text on error
function parseText(payload: string): string {
  try {
    const v = JSON.parse(payload)
    if (v && typeof v === 'object' && 'text' in v) return String(v.text ?? '')
    return payload
  } catch {
    return payload
  }
}

// Cap the event array to prevent memory bloat on long pipelines
const MAX_EVENTS = 2000
function appendEvents(raw: RawEvent[]) {
  const rows = raw
    .filter((e) => Number(e.seq) > cursor.value)
    .map((e) => ({ seq: Number(e.seq), ts: fmtTime(e.created_at), channel: e.channel, text: parseText(e.payload) }))
  if (!rows.length) return
  logs.value.push(...rows)
  if (logs.value.length > MAX_EVENTS) logs.value.splice(0, logs.value.length - MAX_EVENTS)
  cursor.value = rows[rows.length - 1].seq
  if (following.value) nextTick(scrollToBottom)
}

function onScroll() {
  const el = logBox.value
  if (!el) return
  following.value = el.scrollHeight - el.scrollTop - el.clientHeight < 40
}
function scrollToBottom() {
  const el = logBox.value
  if (el) el.scrollTop = el.scrollHeight
}
function jumpToBottom() {
  following.value = true
  nextTick(scrollToBottom)
}

// When switching back to the logs tab while still following, scroll to the bottom (v-if unmount resets scrollTop)
watch(tab, (t) => {
  if (t === 'logs' && following.value) nextTick(scrollToBottom)
})

// ---------- E2: first-load four states (useAsyncPage) + polling (usePolling replacing the hand-rolled implementation) ----------
// The polling fn keeps the fetchPipe + fetchLogs dual task and the seq cursor; any failure → throw,
// with backoff/degradation by the base (the interrupted strip = polling.degraded, semantics reused).
// Difference from the old implementation: hidden goes from "drop to 30s" to the base's "pause + catch up once on return".

const LOG_BATCH = 500 // backend ListEventsAfter per-call cap; a full batch → keep catching up

const { data, loading, error, notFound, reload } = useAsyncPage(async () => {
  const ref = await resolvePipelineByKeys(String(route.params.pkey || ''), String(route.params.plkey || ''))
  if (!ref) {
    // Unresolvable keys (wrong project in the path / unknown PL key) → 404 semantics (NotFoundState)
    throw Object.assign(new Error(t('pd.invalidId')), { response: { status: 404 } })
  }
  pid.value = ref.id
  const { data } = await getPipeline(ref.id, true)
  // header feature link label + new-tab href (fire-and-forget warm through the cached bridges)
  featureKey.value = ''
  featureHref.value = ''
  void featureRefOf(ref.feature_id).then((fr) => fr && (featureKey.value = fr.key))
  void featureUrl(ref.feature_id).then((u) => u && (featureHref.value = u))
  return data
})

watch(data, (p) => {
  if (!p) return
  applyPipeline(p as PipelineDetail, true)
  void fetchLogs() // initial full log fetch (after=0)
  syncPolling()
})

async function fetchPipe(): Promise<boolean> {
  try {
    const { data } = await getPipeline(pid.value, true)
    applyPipeline(data)
    return true
  } catch {
    return false
  }
}

async function fetchLogs(): Promise<boolean> {
  try {
    // Catch-up loop: drain the backlog accrued while paused/disconnected (capped at 20×500 rows per round against infinite loops)
    for (let i = 0; i < 20; i++) {
      const { data } = await pipelineLogs(pid.value, cursor.value, true)
      const evs: RawEvent[] = data?.events || []
      if (!evs.length) break
      appendEvents(evs)
      if (evs.length < LOG_BATCH) break
    }
    return true
  } catch {
    return false
  }
}

const polling = usePolling(async () => {
  const results = await Promise.all([fetchPipe(), fetchLogs()])
  if (results.some((ok) => !ok)) throw new Error(t('pd.pollFailed'))
  if (isTerminal(pipeline.value?.status)) polling.stop()
}, { interval: 5000 })

// Terminal states stop polling; non-terminal and not polling → start (triggered by applyPipeline after retry/resume)
function syncPolling() {
  if (!pipeline.value) return
  if (!isTerminal(pipeline.value.status) && !polling.active.value) polling.start()
}

function applyPipeline(p: PipelineDetail, initial = false) {
  const prev = pipeline.value?.status
  pipeline.value = p
  // Entering review/terminal: warm the diff (the changes tab is instantly usable); polling that detects review state → jump to the review tab
  if (isTerminal(p.status) && prev !== p.status) {
    if (p.status !== 'cancelled') void loadDiff()
    if (p.status === 'waiting_review' && !initial) tab.value = 'diff'
  }
  syncPolling()
}

// After actions (status should be back to queued after retry/resume) or after review, one manual immediate fetch:
// first correct the polling switch per the newest status, then tick (non-concurrent stacking is the base's re-entrancy guard).
async function refreshNow() {
  syncPolling()
  await polling.tick()
}

// ---------- diff / review and write-back ----------

async function loadDiff() {
  try {
    const { data } = await pipelineDiff(pid.value)
    diff.value = { files: data?.files || [], branch: data?.branch || '', pushed: !!data?.pushed }
  } catch {
    // the interceptor already toasted
  }
}

function openDiff() {
  tab.value = 'diff'
  void loadDiff() // refresh each time the tab opens (diff is only written at the end of reporting)
}

async function act(action: string) {
  if (acting.value) return
  if (action === 'cancel') {
    const ok = await confirmDialog(t('pd.cancelConfirmText'), t('pd.cancelConfirmTitle'), { tone: 'danger' })
    if (!ok) return
  }
  acting.value = true
  try {
    await pipelineAction(pid.value, action)
    toast(ACTION_TOAST_KEYS[action] ? t(ACTION_TOAST_KEYS[action]) : t('pd.actionDone'), 'success')
    await refreshNow()
  } catch {
    // the interceptor already toasted (e.g. the state guard's 409)
  } finally {
    acting.value = false
  }
}
// Action toasts resolve at call time (locale-reactive); unknown actions fall back to the generic notice
const ACTION_TOAST_KEYS: Record<string, string> = {
  pause: 'pd.toastPause',
  resume: 'pd.toastResume',
  cancel: 'pd.toastCancel',
  retry: 'pd.toastRetry',
}

async function review(approve: boolean) {
  if (reviewing.value) return
  const comment = approve
    ? await promptDialog(t('pd.approvePromptLabel'), t('pd.approvePromptTitle', { key: pipeline.value?.key }), '', false)
    : await promptDialog(t('pd.rejectPromptLabel'), t('pd.rejectPromptTitle', { key: pipeline.value?.key }), '', true)
  if (comment === null) return
  reviewing.value = true
  try {
    await reviewPipeline(pid.value, approve, comment)
    toast(approve ? t('pd.approvedToast') : t('pd.rejectedToast'), 'success')
    await refreshNow()
  } catch {
    // the interceptor already toasted
  } finally {
    reviewing.value = false
  }
}

async function backfill() {
  if (backfilling.value) return
  backfilling.value = true
  try {
    await backfillPipeline(pid.value)
    toast(t('pd.backfilledToast'), 'success')
  } catch {
    // the interceptor already toasted
  } finally {
    backfilling.value = false
  }
}
</script>
