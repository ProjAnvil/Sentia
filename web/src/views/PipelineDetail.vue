<template>
  <div>
    <!-- E2: first load on the four-state base (detail skeleton / ErrorState / 404 NotFoundState) -->
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" title="流水线加载失败" @retry="reload" />
    <NotFoundState
      v-else-if="notFound"
      title="找不到该流水线"
      desc="该流水线可能已被删除，或链接不正确。"
      :back-to="{ text: '返回流水线列表', to: '/pipelines' }"
    />

    <template v-else>
      <div class="breadcrumbs breadcrumbs-text-sm mb-3">
        <ul>
          <li><router-link to="/pipelines">{{ t('menu.pipelines') }}</router-link></li>
          <li class="opacity-60" aria-current="page">#{{ pipeline.id }}</li>
        </ul>
      </div>
      <!-- Header card: #id + feature link + spec version + executor + status + actions -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-5">
          <div class="flex items-center gap-3 flex-wrap">
            <h3 class="text-lg font-bold">流水线 #{{ pipeline.id }}</h3>
            <span class="badge" :class="pipelineStatusBadgeClass(pipeline.status)">{{ pipelineStatusName(pipeline.status) }}</span>
            <a
              class="link link-primary text-sm cursor-pointer"
              :title="`查看 Feature #${pipeline.feature_id}`"
              @click="router.push(`/features/${pipeline.feature_id}`)"
            >Feature #{{ pipeline.feature_id }}</a>
            <span class="badge badge-ghost badge-sm font-mono">spec v{{ pipeline.spec_version }}</span>
            <span class="badge badge-outline badge-sm">{{ pipeline.executor }}</span>
            <span class="text-xs text-base-content/50 font-mono truncate max-w-56" :title="pipeline.branch_name">{{ pipeline.branch_name }}</span>
            <div class="ml-auto flex items-center gap-2">
              <!-- E2: the "live" indicator = polling.active -->
              <span
                v-if="polling.active.value"
                class="text-xs text-base-content/40 flex items-center gap-1"
                title="每 5 秒自动刷新；页面切后台暂停、回到前台立即补齐"
              >
                <span class="loading loading-spinner loading-xs"></span>实时
              </span>
              <button v-if="isRunning" class="btn btn-sm btn-warning" :disabled="acting" @click="act('pause')">暂停</button>
              <button v-if="pipeline.status === 'paused'" class="btn btn-sm" :disabled="acting" @click="act('resume')">恢复</button>
              <button
                v-if="!isTerminalStatus"
                class="btn btn-sm btn-error btn-outline"
                :disabled="acting"
                @click="act('cancel')"
              >终止</button>
            </div>
          </div>
          <div v-if="pipeline.error" class="text-xs text-error mt-2 whitespace-pre-wrap break-all">{{ pipeline.error }}</div>
        </div>
      </div>

      <div class="grid xl:grid-cols-4 gap-4 mt-4">
        <!-- Left column: four-stage progress bar -->
        <div class="xl:col-span-1 card bg-base-100 shadow-sm self-start">
          <div class="card-body p-5">
            <h4 class="font-semibold mb-2">执行阶段</h4>
            <ul class="steps steps-vertical w-full">
              <li v-for="(st, i) in STAGES" :key="st" class="step" :class="stageClass(i)" data-content="">
                <div class="w-full text-left py-1">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-medium text-sm">{{ STAGE_NAMES[st] }}</span>
                    <span
                      v-if="pipeline.stage === st && !isTerminalStatus"
                      class="badge badge-xs"
                      :class="pipeline.status === 'paused' ? 'badge-warning' : 'badge-info'"
                    >{{ pipeline.status === 'paused' ? '已暂停' : '进行中' }}</span>
                  </div>
                  <button
                    v-if="pipeline.status === 'failed' && pipeline.stage === st"
                    class="btn btn-xs mt-2"
                    :disabled="acting"
                    @click="act('retry')"
                  >重试</button>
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
              <button role="tab" :aria-selected="tab === 'logs'" class="tab" :class="{ 'tab-active': tab === 'logs' }" @click="tab = 'logs'">日志</button>
              <button
                role="tab"
                :aria-selected="tab === 'tests'"
                class="tab"
                :class="{ 'tab-active': tab === 'tests' }"
                :disabled="!testReport"
                :title="!testReport ? '测试阶段尚未产出报告' : undefined"
                @click="tab = 'tests'"
              >测试结果</button>
              <button
                role="tab"
                :aria-selected="tab === 'diff'"
                class="tab"
                :class="{ 'tab-active': tab === 'diff' }"
                :disabled="!diffReady"
                :title="!diffReady ? '进入回传阶段后可查看变更' : undefined"
                @click="openDiff"
              >变更与回传</button>
            </div>

            <!-- (1) Log stream -->
            <div v-if="tab === 'logs'">
              <div v-if="pipeline.stale_heartbeat" role="alert" class="alert alert-warning py-2 text-sm mb-2">
                <span>与 agent 失去连接，正在重试…</span>
              </div>
              <!-- E2: connection-lost strip = base polling.degraded (consecutive-failure degraded semantics) -->
              <div
                v-if="polling.degraded.value"
                role="status"
                class="text-xs text-warning bg-warning/10 rounded px-3 py-1.5 mb-2 transition-all duration-200 ease-out"
              >连接中断，等待下次轮询重试…</div>

              <div class="relative">
                <div
                  ref="logBox"
                  class="bg-neutral text-neutral-content rounded p-3 h-[480px] overflow-y-auto font-mono text-xs leading-5"
                  @scroll="onScroll"
                >
                  <div v-if="collapsedCount > 0" class="text-center text-neutral-content/40 mb-1">
                    已折叠 {{ collapsedCount }} 行（仅展示最近 {{ RENDER_CAP }} 行）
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
                  <div v-if="!logs.length" class="text-neutral-content/40 text-center py-8">暂无日志，等待 agent 输出…</div>
                </div>
                <!-- Bottom sticky bar: pause following when ≥40px from the bottom -->
                <div
                  v-if="logs.length && !following"
                  class="absolute bottom-3 left-1/2 -translate-x-1/2 flex items-center gap-2 bg-base-300/95 rounded-full px-3 py-1 text-xs shadow"
                >
                  <span>已暂停跟随</span>
                  <button class="btn btn-xs" @click="jumpToBottom">回到最新</button>
                </div>
              </div>
            </div>

            <!-- (2) Test results -->
            <div v-else-if="tab === 'tests'">
              <template v-if="testReport">
                <div class="flex items-center gap-2 flex-wrap text-sm mb-3">
                  <span class="badge badge-success badge-sm">通过 {{ testReport.passed }}</span>
                  <span class="badge badge-error badge-sm">失败 {{ testReport.failed }}</span>
                  <span class="badge badge-ghost badge-sm">跳过 {{ testReport.skipped }}</span>
                  <span class="text-xs text-base-content/50">用时 {{ testReport.duration || '—' }}</span>
                  <span class="badge badge-sm" :class="testReport.exit_code === 0 ? 'badge-success' : 'badge-error'">exit {{ testReport.exit_code }}</span>
                  <span class="font-mono text-xs text-base-content/50 truncate max-w-64" :title="testReport.cmd">{{ testReport.cmd }}</span>
                </div>
                <table class="table table-zebra table-sm">
                  <thead><tr><th>用例</th><th class="w-24">结果</th><th class="w-24">耗时</th></tr></thead>
                  <tbody>
                    <tr v-for="c in testReport.cases || []" :key="c.name">
                      <td class="font-mono text-xs break-all">{{ c.name }}</td>
                      <td><span class="badge badge-xs" :class="caseBadge(c.result)">{{ caseName(c.result) }}</span></td>
                      <td class="text-xs">{{ c.duration }}</td>
                    </tr>
                    <tr v-if="!(testReport.cases || []).length">
                      <td colspan="3" class="text-center text-sm text-base-content/40 py-6">无用例明细</td>
                    </tr>
                  </tbody>
                </table>
                <template v-if="testReport.failed > 0 && testReport.raw_tail">
                  <div class="text-xs font-semibold text-error mt-4 mb-1">失败原始输出（末尾）</div>
                  <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ testReport.raw_tail }}</pre>
                </template>
              </template>
              <p v-else class="text-sm text-base-content/40 py-8 text-center">测试阶段尚未产出报告</p>
            </div>

            <!-- (3) Changes & write-back -->
            <div v-else-if="tab === 'diff'">
              <!-- waiting_review: manual review card -->
              <div v-if="pipeline.status === 'waiting_review'" role="alert" class="alert alert-warning mb-4 flex-wrap">
                <div class="flex-1 min-w-56">
                  <div class="font-semibold text-sm">等待人工审核</div>
                  <div class="text-xs">agent 已完成编码与测试，变更已提交到执行分支；通过后流水线转入成功并可回填 Feature，驳回即终态（重跑需新建流水线）。</div>
                </div>
                <div class="flex gap-2">
                  <button class="btn btn-success btn-sm" :disabled="reviewing" @click="review(true)">通过</button>
                  <button class="btn btn-error btn-sm" :disabled="reviewing" @click="review(false)">驳回</button>
                </div>
              </div>
              <div v-if="pipeline.review_comment" class="text-xs text-base-content/60 mb-3">
                审核意见：{{ pipeline.review_comment }}<template v-if="pipeline.review_by">（{{ pipeline.review_by }}）</template>
              </div>

              <div class="flex items-center gap-2 flex-wrap mb-3">
                <span class="badge badge-outline badge-sm font-mono" :title="diff?.branch || pipeline.branch_name">{{ diff?.branch || pipeline.branch_name }}</span>
                <span class="badge badge-sm" :class="(diff?.pushed ?? pipeline.pushed) ? 'badge-success' : 'badge-warning'">
                  {{ (diff?.pushed ?? pipeline.pushed) ? '已推送' : '未推送' }}
                </span>
                <span class="text-xs text-base-content/50">共 {{ (diff?.files || []).length }} 个文件</span>
                <button
                  v-if="pipeline.status === 'success'"
                  class="btn btn-primary btn-xs ml-auto"
                  :disabled="backfilling"
                  @click="backfill"
                >回填到 Feature</button>
              </div>
              <table class="table table-zebra table-sm">
                <thead><tr><th>文件</th><th class="w-36">变更</th></tr></thead>
                <tbody>
                  <tr v-for="f in diff?.files || []" :key="f.path">
                    <td class="font-mono text-xs break-all">{{ f.path }}</td>
                    <td class="text-xs whitespace-nowrap"><span class="text-success">+{{ f.add }}</span> <span class="text-error">-{{ f.del }}</span></td>
                  </tr>
                  <tr v-if="!(diff?.files || []).length">
                    <td colspan="2" class="text-center text-sm text-base-content/40 py-6">暂无变更统计</td>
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
import { pipelineStatusName, pipelineStatusBadgeClass } from '../ui/labels'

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
const STAGE_NAMES: Record<string, string> = { dispatching: '下发', coding: '编码', testing: '测试', reporting: '回传' }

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
const caseName = (r: string) => ({ pass: '通过', fail: '失败', skip: '跳过' } as Record<string, string>)[r] || r

// ---------- Route and base state ----------

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const pid = Number(route.params.id)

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
  if (!Number.isInteger(pid) || pid <= 0) {
    // Invalid id → 404 semantics (NotFoundState)
    throw Object.assign(new Error('无效的流水线 id'), { response: { status: 404 } })
  }
  const { data } = await getPipeline(pid, true)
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
    const { data } = await getPipeline(pid, true)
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
      const { data } = await pipelineLogs(pid, cursor.value, true)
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
  if (results.some((ok) => !ok)) throw new Error('轮询失败')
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
    const { data } = await pipelineDiff(pid)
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
    const ok = await confirmDialog('终止后 agent 进程将被停止，已产生变更保留在执行分支，确认？', '终止流水线')
    if (!ok) return
  }
  acting.value = true
  try {
    await pipelineAction(pid, action)
    toast(ACTION_TOAST[action] || '操作已提交', 'success')
    await refreshNow()
  } catch {
    // the interceptor already toasted (e.g. the state guard's 409)
  } finally {
    acting.value = false
  }
}
const ACTION_TOAST: Record<string, string> = {
  pause: '已暂停',
  resume: '已恢复，重新排队执行',
  cancel: '已终止',
  retry: '已重新排队执行',
}

async function review(approve: boolean) {
  if (reviewing.value) return
  const comment = approve
    ? await promptDialog('审核意见（可选）', `通过流水线 #${pid}`, '', false)
    : await promptDialog('驳回意见（必填）', `驳回流水线 #${pid}`, '', true)
  if (comment === null) return
  reviewing.value = true
  try {
    await reviewPipeline(pid, approve, comment)
    toast(approve ? '已通过审核' : '已驳回', 'success')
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
    await backfillPipeline(pid)
    toast('结果已回填 Feature', 'success')
  } catch {
    // the interceptor already toasted
  } finally {
    backfilling.value = false
  }
}
</script>
