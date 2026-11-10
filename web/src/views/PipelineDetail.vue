<template>
  <div>
    <!-- 初始加载失败 -->
    <div v-if="loadError" class="card bg-base-100 shadow-sm py-16 text-center">
      <p class="text-sm text-error mb-3">加载失败：{{ loadError }}</p>
      <button class="btn btn-sm" @click="initialLoad">重试</button>
    </div>
    <!-- 初始加载中 -->
    <div v-else-if="!pipeline" class="card bg-base-100 shadow-sm py-16 text-center">
      <span class="loading loading-spinner loading-md"></span>
      <p class="text-sm text-base-content/50 mt-2">加载流水线中…</p>
    </div>

    <template v-else>
      <!-- 头部卡：#id + Feature 链接 + spec 版本 + 执行器 + 状态 + 操作 -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-5">
          <div class="flex items-center gap-3 flex-wrap">
            <h3 class="text-lg font-bold">流水线 #{{ pipeline.id }}</h3>
            <span class="badge" :class="statusClass(pipeline.status)">{{ statusName(pipeline.status) }}</span>
            <a
              class="link link-primary text-sm cursor-pointer"
              :title="`查看 Feature #${pipeline.feature_id}`"
              @click="router.push(`/features/${pipeline.feature_id}`)"
            >Feature #{{ pipeline.feature_id }}</a>
            <span class="badge badge-ghost badge-sm font-mono">spec v{{ pipeline.spec_version }}</span>
            <span class="badge badge-outline badge-sm">{{ pipeline.executor }}</span>
            <span class="text-xs text-base-content/50 font-mono truncate max-w-56" :title="pipeline.branch_name">{{ pipeline.branch_name }}</span>
            <div class="ml-auto flex items-center gap-2">
              <span
                v-if="pollActive"
                class="text-xs text-base-content/40 flex items-center gap-1"
                title="每 5 秒自动刷新；页面切后台降为 30 秒"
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
        <!-- 左栏：四阶段进度条 -->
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

        <!-- 右栏：页签（日志 / 测试结果 / 变更与回传） -->
        <div class="xl:col-span-3 card bg-base-100 shadow-sm">
          <div class="card-body p-5">
            <div role="tablist" class="tabs tabs-bordered">
              <button class="tab" :class="{ 'tab-active': tab === 'logs' }" @click="tab = 'logs'">日志</button>
              <button
                class="tab"
                :class="{ 'tab-active': tab === 'tests' }"
                :disabled="!testReport"
                :title="!testReport ? '测试阶段尚未产出报告' : undefined"
                @click="tab = 'tests'"
              >测试结果</button>
              <button
                class="tab"
                :class="{ 'tab-active': tab === 'diff' }"
                :disabled="!diffReady"
                :title="!diffReady ? '进入回传阶段后可查看变更' : undefined"
                @click="openDiff"
              >变更与回传</button>
            </div>

            <!-- ① 日志流 -->
            <div v-if="tab === 'logs'">
              <div v-if="pipeline.stale_heartbeat" role="alert" class="alert alert-warning py-2 text-sm mb-2">
                <span>与 agent 失去连接，正在重试…</span>
              </div>
              <div
                v-if="interrupted"
                role="status"
                class="text-xs text-warning bg-warning/10 rounded px-3 py-1.5 mb-2"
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
                <!-- 底部吸附条：距底 ≥40px 暂停跟随 -->
                <div
                  v-if="logs.length && !following"
                  class="absolute bottom-3 left-1/2 -translate-x-1/2 flex items-center gap-2 bg-base-300/95 rounded-full px-3 py-1 text-xs shadow"
                >
                  <span>已暂停跟随</span>
                  <button class="btn btn-xs" @click="jumpToBottom">回到最新</button>
                </div>
              </div>
            </div>

            <!-- ② 测试结果 -->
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

            <!-- ③ 变更与回传 -->
            <div v-else-if="tab === 'diff'">
              <!-- waiting_review：人工审核卡 -->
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
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  backfillPipeline,
  getPipeline,
  pipelineAction,
  pipelineDiff,
  pipelineLogs,
  reviewPipeline,
  type Pipeline,
} from '../api/pipelines'
import { errMsg } from '../api/http'
import { confirmDialog, promptDialog, toast } from '../ui/feedback'

// ---------- 类型（后端 snake_case 直传，不做映射） ----------

// GET /pipelines/:id = Pipeline 实体 + 顶层派生字段 stale_heartbeat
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

// ---------- 常量与映射 ----------

const STAGES = ['dispatching', 'coding', 'testing', 'reporting'] as const
const STAGE_NAMES: Record<string, string> = { dispatching: '下发', coding: '编码', testing: '测试', reporting: '回传' }

// 状态 → 徽标（与 Pipelines.vue 同口径；两处需同步维护）
const STATUS: Record<string, { cls: string; name: string }> = {
  dispatching: { cls: 'badge-info', name: '运行中' },
  coding: { cls: 'badge-info', name: '运行中' },
  testing: { cls: 'badge-info', name: '运行中' },
  reporting: { cls: 'badge-info', name: '运行中' },
  queued: { cls: 'badge-ghost', name: '排队中' },
  waiting_review: { cls: 'badge-warning', name: '等审核' },
  paused: { cls: 'badge-warning', name: '已暂停' },
  success: { cls: 'badge-success', name: '成功' },
  failed: { cls: 'badge-error', name: '失败' },
  cancelled: { cls: 'badge-error', name: '已取消' },
  rejected: { cls: 'badge-error', name: '已驳回' },
}
const statusClass = (s: string) => STATUS[s]?.cls || 'badge-ghost'
const statusName = (s: string) => STATUS[s]?.name || s

// 轮询停止的终态集合（waiting_review 停轮询，审核/回填动作后手动重启）
const TERMINAL = ['success', 'failed', 'cancelled', 'rejected', 'waiting_review']
const isTerminal = (s?: string) => !!s && TERMINAL.includes(s)
const RUNNING = ['dispatching', 'coding', 'testing', 'reporting']

// channel → 徽标五色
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

// ---------- 路由与基础状态 ----------

const route = useRoute()
const router = useRouter()
const pid = Number(route.params.id)

const pipeline = ref<PipelineDetail | null>(null)
const loadError = ref('')

const tab = ref<'logs' | 'tests' | 'diff'>('logs')
const logs = ref<LogRow[]>([])
const cursor = ref(0) // 已拉取到的最后一条 seq（增量游标）
const interrupted = ref(false) // 轮询请求失败 → 「连接中断」细条
const following = ref(true) // 日志自动跟随（距底 <40px）
const logBox = ref<HTMLDivElement>()

const diff = ref<DiffInfo | null>(null)

const acting = ref(false) // pause/resume/cancel/retry 提交中
const reviewing = ref(false)
const backfilling = ref(false)
const pollActive = ref(false) // 轮询进行中（头部「实时」指示）

// ---------- 派生 ----------

const isTerminalStatus = computed(() => isTerminal(pipeline.value?.status))
const isRunning = computed(() => !!pipeline.value && RUNNING.includes(pipeline.value.status))

// 单次渲染上限：>200 行只渲染尾部 200 行 + 顶部折叠提示
const RENDER_CAP = 200
const visibleLogs = computed(() => (logs.value.length > RENDER_CAP ? logs.value.slice(-RENDER_CAP) : logs.value))
const collapsedCount = computed(() => Math.max(0, logs.value.length - RENDER_CAP))

// test_report 为 JSON 字符串（T8 TestReport），解析失败/为空 → null（页签随之禁用）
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

// 变更页签可用：进入回传（reporting）或更晚的状态；failed 仅 reporting 阶段失败才可能有 diff
const diffReady = computed(() => {
  const s = pipeline.value?.status
  if (!s) return false
  if (['reporting', 'waiting_review', 'success', 'rejected'].includes(s)) return true
  return s === 'failed' && pipeline.value?.stage === 'reporting'
})

// 阶段条着色（FeatureDetail stepClass 模式）：
// 当前=step-primary（paused=step-warning），完成=step-success，失败阶段=step-error。
// failed/rejected 保留失败时 stage → 该阶段 error；success 全绿；cancelled 停在原地不点亮。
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

// ---------- 日志流 ----------

function fmtTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const p = (n: number) => String(n).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

// payload 是 JSON 字符串，内形 {"text": "...", ...data}（T7 emit）；异常时回退原文
function parseText(payload: string): string {
  try {
    const v = JSON.parse(payload)
    if (v && typeof v === 'object' && 'text' in v) return String(v.text ?? '')
    return payload
  } catch {
    return payload
  }
}

// 事件数组上限截断，防长流水线内存膨胀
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

// 切回日志页签时若仍处于跟随态，滚到底部（v-if 卸载后 scrollTop 会重置）
watch(tab, (t) => {
  if (t === 'logs' && following.value) nextTick(scrollToBottom)
})

// ---------- 轮询（契约：5s 全量状态 + 增量日志；hidden 降 30s；终态停） ----------

const POLL_MS = 5000
const POLL_HIDDEN_MS = 30000
const LOG_BATCH = 500 // 后端 ListEventsAfter 单次上限；整批拉满 → 继续追拉
let timer: ReturnType<typeof setTimeout> | null = null
let inFlight = false // 防 tick 重入
let rerunAfter = false // 在飞期间收到刷新请求（如动作后）→ 完成后补一轮
let disposed = false

const pollInterval = () => (document.hidden ? POLL_HIDDEN_MS : POLL_MS)

function stopTimer() {
  if (timer) {
    clearTimeout(timer)
    timer = null
  }
}

function schedule() {
  stopTimer()
  if (disposed || isTerminal(pipeline.value?.status)) {
    pollActive.value = false
    return
  }
  pollActive.value = true
  timer = setTimeout(() => {
    timer = null
    void tick()
  }, pollInterval())
}

// 全量状态 + 增量日志（两者均 _silent：失败只置「连接中断」细条，不 toast）
async function tick(withPipe = true): Promise<void> {
  if (disposed) return
  if (inFlight) {
    rerunAfter = true
    return
  }
  inFlight = true
  try {
    const jobs: Promise<boolean>[] = [fetchLogs()]
    if (withPipe) jobs.unshift(fetchPipe())
    const results = await Promise.all(jobs)
    if (disposed) return
    interrupted.value = results.some((ok) => !ok)
    if (isTerminal(pipeline.value?.status)) {
      stopTimer()
      pollActive.value = false
      return
    }
    schedule()
  } finally {
    inFlight = false
    if (rerunAfter && !disposed) {
      rerunAfter = false
      void tick()
    }
  }
}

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
    // 追拉循环：补齐暂停/断线期间积压（单轮上限 20×500 条防死循环）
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

function applyPipeline(p: PipelineDetail, initial = false) {
  const prev = pipeline.value?.status
  pipeline.value = p
  // 进入审核/终态：预热 diff（变更页签即开即用）；轮询中发现进入审核态 → 跳审核页签
  if (isTerminal(p.status) && prev !== p.status) {
    if (p.status !== 'cancelled') void loadDiff()
    if (p.status === 'waiting_review' && !initial) tab.value = 'diff'
  }
}

// 动作（retry/resume 后 status 应回 queued）或审核后手动立即拉一次并重启轮询：
// 终态本地值不影响 tick（tick 只依据拉回的最新服务端状态决定停/续）。
async function refreshNow() {
  stopTimer()
  pollActive.value = false
  await tick()
}

function onVisibility() {
  if (disposed) return
  if (document.hidden) {
    if (timer) schedule() // 切后台：把已排定的 5s 定时改排 30s
  } else if (!isTerminal(pipeline.value?.status)) {
    stopTimer()
    void tick() // 回前台立即拉一次，随后恢复正常间隔
  }
}

// ---------- diff / 审核与回填 ----------

async function loadDiff() {
  try {
    const { data } = await pipelineDiff(pid)
    diff.value = { files: data?.files || [], branch: data?.branch || '', pushed: !!data?.pushed }
  } catch {
    // 拦截器已 toast
  }
}

function openDiff() {
  tab.value = 'diff'
  void loadDiff() // 每次打开页签刷新一次（diff 在 reporting 末尾才写入）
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
    // 拦截器已 toast（如状态守卫 409）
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
    // 拦截器已 toast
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
    // 拦截器已 toast
  } finally {
    backfilling.value = false
  }
}

// ---------- 生命周期 ----------

async function initialLoad() {
  loadError.value = ''
  if (!Number.isInteger(pid) || pid <= 0) {
    loadError.value = '无效的流水线 id'
    return
  }
  try {
    const { data } = await getPipeline(pid)
    applyPipeline(data, true)
  } catch (e) {
    loadError.value = errMsg(e) // 拦截器已 toast
    return
  }
  await tick(false) // 首拉全量日志（after=0）；非终态则启动轮询
}

onMounted(() => {
  document.addEventListener('visibilitychange', onVisibility)
  void initialLoad()
})

onUnmounted(() => {
  disposed = true
  stopTimer()
  document.removeEventListener('visibilitychange', onVisibility)
})
</script>
