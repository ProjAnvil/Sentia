<template>
  <section class="flex flex-col gap-4" data-testid="execgov-overview">
    <div>
      <h1 class="text-base font-semibold">{{ t('execgovOverview.title') }}</h1>
      <p class="text-xs text-base-content/50">{{ t('execgovOverview.subtitle') }}</p>
    </div>

    <div v-if="loadError" role="alert" class="alert alert-error text-sm" data-testid="execgov-overview-error">
      <span>{{ loadError }}</span>
      <button class="btn btn-xs" @click="load">{{ t('errstate.retry') }}</button>
    </div>
    <div v-else-if="loading" class="flex flex-col gap-2" role="status" :aria-label="t('execgovOverview.title')">
      <div v-for="i in 4" :key="i" class="skeleton h-16 w-full"></div>
    </div>
    <template v-else>
      <div class="grid grid-cols-12 cols-1 sm:cols-2 lg:grid-cols-12 lg:cols-4 gap-2">
        <div class="stat bg-base-100 border border-base-300 rounded-lg p-3">
          <div class="stat-title text-xs">{{ t('execgovOverview.running') }}</div>
          <div class="stat-value text-2xl" data-testid="execgov-stat-running">{{ stats.running }}</div>
        </div>
        <div class="stat bg-base-100 border border-base-300 rounded-lg p-3">
          <div class="stat-title text-xs">{{ t('execgovOverview.finished') }}</div>
          <div class="stat-value text-2xl">{{ stats.finished }}</div>
        </div>
        <div class="stat bg-base-100 border border-base-300 rounded-lg p-3">
          <div class="stat-title text-xs">{{ t('execgovOverview.failed') }}</div>
          <div class="stat-value text-2xl">{{ stats.failed }}</div>
        </div>
        <div class="stat bg-base-100 border border-base-300 rounded-lg p-3">
          <div class="stat-title text-xs">{{ t('execgovOverview.timeout') }}</div>
          <div class="stat-value text-2xl">{{ stats.timeout }}</div>
        </div>
      </div>

      <div class="card bg-base-100 shadow-sm" data-testid="execgov-dashboard">
        <div class="card-body p-4 gap-3">
          <h2 class="text-sm font-semibold">{{ t('execgovOverview.dashboard') }}</h2>
          <div class="grid md:grid-cols-12 md:cols-2 gap-4">
            <div>
              <div class="flex gap-4 text-xs text-base-content/60 mb-2">
                <span class="inline-flex items-center gap-2"><i class="w-2 h-2 rounded-sm bg-success"></i>{{ t('execgovOverview.success') }}</span>
                <span class="inline-flex items-center gap-2"><i class="w-2 h-2 rounded-sm bg-error"></i>{{ t('execgovOverview.failed') }}</span>
              </div>
              <div class="flex items-end gap-2 h-20 border-b border-base-300">
                <div
                  v-for="p in outcomes"
                  :key="p.date"
                  class="flex-1 flex flex-col justify-end items-center gap-2 h-full"
                  data-testid="execgov-outcome-bar"
                  :title="`${p.date}: ${p.success} / ${p.failed}`"
                >
                  <span class="w-full bg-success rounded-t-sm" :style="{ height: `${barHeight(p.success, outcomeMax)}%` }"></span>
                  <span class="w-full bg-error rounded-t-sm" :style="{ height: `${barHeight(p.failed, outcomeMax)}%` }"></span>
                  <span class="text-[10px] text-base-content/40">{{ p.date.slice(5) }}</span>
                </div>
              </div>
            </div>
            <div>
              <div class="flex gap-4 text-xs text-base-content/60 mb-2">
                <span>{{ t('execgovOverview.avgDuration') }}</span>
                <span>{{ t('execgovOverview.p95Duration') }}</span>
              </div>
              <svg viewBox="0 0 280 80" class="w-full h-20" role="img" :aria-label="t('execgovOverview.avgDuration')">
                <polyline :points="durationPolyline('avg_seconds')" fill="none" class="stroke-primary" stroke-width="2" />
                <polyline :points="durationPolyline('p95_seconds')" fill="none" class="stroke-error" stroke-width="1" stroke-dasharray="4 3" />
                <circle
                  v-for="(p, i) in durationTrend"
                  :key="p.date"
                  :cx="durationX(i)"
                  :cy="durationY(p.avg_seconds)"
                  r="2.5"
                  class="fill-primary"
                  data-testid="execgov-duration-point"
                />
              </svg>
            </div>
          </div>
        </div>
      </div>

      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 gap-3">
          <div class="flex flex-wrap items-end gap-2">
            <label class="form-control">
              <span class="label-text text-xs">{{ t('execgovOverview.allKinds') }}</span>
              <select v-model="filters.kind" class="select select-bordered select-sm" data-testid="execgov-filter-kind">
                <option value="">{{ t('execgovOverview.allKinds') }}</option>
                <option v-for="k in KINDS" :key="k" :value="k">{{ k }}</option>
              </select>
            </label>
            <label class="form-control">
              <span class="label-text text-xs">{{ t('execgovOverview.allStatus') }}</span>
              <select v-model="filters.status" class="select select-bordered select-sm" data-testid="execgov-filter-status">
                <option value="">{{ t('execgovOverview.allStatus') }}</option>
                <option v-for="s in STATUSES" :key="s" :value="s">{{ s }}</option>
              </select>
            </label>
            <label class="form-control">
              <span class="label-text text-xs">{{ t('execgovOverview.projectId') }}</span>
              <input v-model.number="filters.project_id" type="number" min="0" class="input input-bordered input-sm w-28" data-testid="execgov-filter-project" />
            </label>
            <button type="button" class="btn btn-sm" data-testid="execgov-refresh" @click="load">{{ t('execgovOverview.refresh') }}</button>
          </div>

          <div class="overflow-x-auto table-card-rows">
            <table class="table table-sm">
              <thead>
                <tr>
                  <th>{{ t('execgovOverview.id') }}</th>
                  <th>{{ t('execgovOverview.kind') }}</th>
                  <th>{{ t('execgovOverview.project') }}</th>
                  <th>{{ t('execgovOverview.status') }}</th>
                  <th>{{ t('execgovOverview.started') }}</th>
                  <th>{{ t('execgovOverview.deadline') }}</th>
                  <th>{{ t('execgovOverview.progress') }}</th>
                  <th>{{ t('execgovOverview.duration') }}</th>
                  <th>{{ t('execgovOverview.reason') }}</th>
                  <th>{{ t('execgovOverview.actions') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="run in visibleRuns" :key="run.id" data-testid="execgov-run-row">
                  <td class="font-mono text-xs">{{ run.id }}</td>
                  <td>
                    <div>{{ run.kind }}</div>
                    <div v-if="runDetail(run)" class="text-[11px] text-base-content/50 font-mono" data-testid="execgov-run-detail">
                      {{ runDetail(run) }}
                    </div>
                  </td>
                  <td>{{ run.project_id > 0 ? run.project_id : t('execgovOverview.systemProject') }}</td>
                  <td>
                    <span class="badge badge-xs" :class="badgeClass(run)">{{ displayStatus(run) }}</span>
                  </td>
                  <td class="text-xs">{{ format(run.started_at) }}</td>
                  <td class="text-xs">{{ format(run.deadline) }}</td>
                  <td class="text-xs">{{ format(run.last_progress_at) }}</td>
                  <td class="text-xs tabular-nums" :data-testid="`execgov-duration-${run.id}`">{{ formatDuration(run) }}</td>
                  <td class="text-xs">{{ run.termination_reason || '-' }}</td>
                  <td class="flex gap-2">
                    <button type="button" class="btn btn-ghost btn-xs" :data-testid="`execgov-events-${run.id}`" @click="openEvents(run)">
                      {{ t('execgovOverview.events') }}
                    </button>
                    <button
                      v-if="run.status === 'running'"
                      type="button"
                      class="btn btn-error btn-xs"
                      :disabled="!canStop || stoppingId === run.id"
                      :data-testid="`execgov-stop-${run.id}`"
                      @click="stop(run)"
                    >{{ stoppingId === run.id ? t('execgovOverview.stopping') : t('execgovOverview.stop') }}</button>
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-if="!visibleRuns.length" class="text-center text-sm text-base-content/40 py-6">{{ t('execgovOverview.noRuns') }}</p>
          </div>
        </div>
      </div>

      <div v-if="selected" class="card bg-base-100 shadow-sm" data-testid="execgov-events-panel">
        <div class="card-body p-4">
          <h2 class="text-sm font-semibold">{{ t('execgovOverview.events') }} · {{ selected.id }}</h2>
          <ul class="flex flex-col text-xs font-mono gap-2 max-h-64 overflow-y-auto">
            <li v-for="ev in events" :key="ev.seq" data-testid="execgov-event-row">
              [{{ ev.seq }}] {{ ev.type }} {{ ev.channel }} {{ ev.payload }}
            </li>
          </ul>
        </div>
      </div>

      <div v-if="canGrant" class="card bg-base-100 shadow-sm" data-testid="execgov-grants">
        <div class="card-body p-4 gap-3">
          <div>
            <h2 class="text-sm font-semibold">{{ t('execgovOverview.grantTitle') }}</h2>
            <p class="text-xs text-base-content/50">{{ t('execgovOverview.grantHint') }}</p>
          </div>
          <form class="flex flex-wrap items-end gap-2" @submit.prevent="grant">
            <select v-model="grantForm.scope" class="select select-bordered select-sm" data-testid="execgov-grant-scope">
              <option value="global">{{ t('execgovOverview.global') }}</option>
              <option value="project">{{ t('execgovOverview.project') }}</option>
            </select>
            <input v-if="grantForm.scope === 'project'" v-model.number="grantForm.project_id" type="number" min="1" class="input input-bordered input-sm w-28" :placeholder="t('execgovOverview.projectId')" data-testid="execgov-grant-project" />
            <select v-model="grantForm.principal_type" class="select select-bordered select-sm" data-testid="execgov-grant-type">
              <option value="role">{{ t('execgovOverview.role') }}</option>
              <option value="user">{{ t('execgovOverview.user') }}</option>
            </select>
            <select v-if="grantForm.principal_type === 'role'" v-model="grantForm.principal_role" class="select select-bordered select-sm" data-testid="execgov-grant-role">
              <option v-for="r in ROLES" :key="r" :value="r">{{ r }}</option>
            </select>
            <input v-else v-model.number="grantForm.user_id" type="number" min="1" class="input input-bordered input-sm w-28" :placeholder="t('execgovOverview.userId')" data-testid="execgov-grant-user" />
            <select v-model="grantForm.action" class="select select-bordered select-sm" data-testid="execgov-grant-action">
              <option value="execgov:read">{{ t('execgovOverview.read') }}</option>
              <option value="execgov:stop">{{ t('execgovOverview.stopRight') }}</option>
            </select>
            <button type="submit" class="btn btn-primary btn-sm" data-testid="execgov-grant-submit">{{ t('execgovOverview.grant') }}</button>
          </form>
          <div class="overflow-x-auto">
            <table class="table table-sm">
              <tbody>
                <tr v-for="g in grants" :key="`${g.scope}:${g.project_id}:${g.principal_type}:${g.principal_role || g.user_id}:${g.action}`" data-testid="execgov-grant-row">
                  <td>{{ g.scope }} {{ g.project_id || '' }}</td>
                  <td>{{ g.principal_type }} {{ g.principal_role || g.user_id }}</td>
                  <td>{{ g.action }}</td>
                  <td><button type="button" class="btn btn-ghost btn-xs" @click="revoke(g)">{{ t('execgovOverview.revoke') }}</button></td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm" data-testid="agent-dispatch-ledger">
        <div class="card-body p-4">
          <h2 class="text-sm font-semibold">{{ t('execgovOverview.dispatchTitle') }}</h2>
          <p class="text-xs text-base-content/50">{{ t('execgovOverview.dispatchHint') }}</p>
          <div class="overflow-x-auto">
            <table class="table table-xs">
              <thead><tr>
                <th>{{ t('execgovOverview.dispatchStage') }}</th>
                <th>{{ t('execgovOverview.dispatchAgent') }}</th>
                <th>{{ t('execgovOverview.project') }}</th>
                <th>{{ t('execgovOverview.status') }}</th>
              </tr></thead>
              <tbody>
                <tr v-for="d in dispatches" :key="d.id" data-testid="agent-dispatch-row">
                  <td class="font-mono text-xs">{{ d.stage }}</td>
                  <td class="font-mono text-xs">{{ d.agent_id }}</td>
                  <td class="text-xs">{{ d.project_id || t('execgovOverview.systemProject') }}</td>
                  <td class="text-xs">{{ d.status }}</td>
                </tr>
                <tr v-if="!dispatches.length"><td colspan="4" class="text-center text-xs text-base-content/40">{{ t('execgovOverview.dispatchEmpty') }}</td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  listExecGovRuns,
  getExecGovEvents,
  stopExecGovRun,
  listExecGovGrants,
  putExecGovGrant,
  listAgentDispatches,
  type AgentDispatch,
  type ExecGovRun,
  type ExecGovEvent,
  type ExecGovStats,
  type ExecGovGrant,
} from '../../api/execgov'
import { errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const KINDS = ['agent.run', 'perception.run', 'scv.subprocess', 'scv.embed', 'kbcli.query', 'kbcli.index', 'kbcli.rebuild', 'tool.command', 'tool.test']
const STATUSES = ['running', 'success', 'failed']
const ROLES = ['product', 'development', 'testing', 'operations', 'architect', 'project_admin']

const canStop = computed(() => !!auth.user?.is_admin || auth.can('matrix:write') || auth.can('execgov:stop'))
const canGrant = computed(() => !!auth.user?.is_admin || auth.can('matrix:write') || auth.can('execgov:grant'))
const filters = reactive({ kind: '', status: '', project_id: 0 })
const runs = ref<ExecGovRun[]>([])
const stats = ref<ExecGovStats>({ running: 0, finished: 0, failed: 0, timeout: 0, outcomes: [], duration_trend: [] })
const loadError = ref('')
const loading = ref(true)
const stoppingId = ref('')
const selected = ref<ExecGovRun | null>(null)
const events = ref<ExecGovEvent[]>([])
const grants = ref<ExecGovGrant[]>([])
const dispatches = ref<AgentDispatch[]>([])
const grantForm = reactive<ExecGovGrant>({
  scope: 'global', project_id: 0, principal_type: 'role', principal_role: 'operations', user_id: 0,
  action: 'execgov:read',
})

const visibleRuns = computed(() => runs.value.filter((r) =>
  (!filters.kind || r.kind === filters.kind) &&
  (!filters.status || r.status === filters.status) &&
  (!filters.project_id || r.project_id === filters.project_id),
))
const outcomes = computed(() => stats.value.outcomes || [])
const durationTrend = computed(() => stats.value.duration_trend || [])
const outcomeMax = computed(() => Math.max(1, ...outcomes.value.flatMap((p) => [p.success, p.failed])))
const durationMax = computed(() => Math.max(1, ...durationTrend.value.flatMap((p) => [p.p95_seconds, p.avg_seconds])))

function barHeight(value: number, max: number): number {
  if (!value || !max) return 0
  return Math.max(6, (value / max) * 100)
}
function durationX(index: number): number {
  if (durationTrend.value.length <= 1) return 140
  return 10 + (index * 260) / (durationTrend.value.length - 1)
}
function durationY(seconds: number): number {
  return 72 - (seconds / durationMax.value) * 62
}
function durationPolyline(key: 'avg_seconds' | 'p95_seconds'): string {
  return durationTrend.value.map((point, i) => `${durationX(i)},${durationY(point[key])}`).join(' ')
}
function elapsedMs(run: ExecGovRun): number {
  if (typeof run.duration_ms === 'number' && run.duration_ms > 0) return run.duration_ms
  const start = new Date(run.started_at).getTime()
  const end = run.finished_at ? new Date(run.finished_at).getTime() : Date.now()
  return Number.isNaN(start) || Number.isNaN(end) ? 0 : Math.max(0, end - start)
}
function formatDuration(run: ExecGovRun): string {
  const seconds = Math.round(elapsedMs(run) / 1000)
  if (seconds < 60) return `${seconds} ${t('execgovOverview.seconds')}`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) {
    const rest = seconds % 60
    return rest ? `${minutes} ${t('execgovOverview.minutes')} ${rest} ${t('execgovOverview.seconds')}` : `${minutes} ${t('execgovOverview.minutes')}`
  }
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  return rest ? `${hours} ${t('execgovOverview.hours')} ${rest} ${t('execgovOverview.minutes')}` : `${hours} ${t('execgovOverview.hours')}`
}

function format(v: string | null): string {
  if (!v) return '-'
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? v : d.toLocaleString()
}
// AI perception runs carry the dispatch context in metadata_json: the repo and
// the requested design kinds (enum/database/redis_key), plus the draft count
// once the run has finished. Show it inline so the overview tells what was probed.
function runDetail(run: ExecGovRun): string {
  if (run.kind !== 'perception.run' || !run.metadata_json) return ''
  try {
    const meta = JSON.parse(run.metadata_json) as Record<string, unknown>
    const parts: string[] = []
    if (typeof meta.repo_name === 'string' && meta.repo_name) {
      parts.push(meta.repo_name)
    } else if (meta.repo_id) {
      parts.push(`${t('execgovOverview.repo')} #${String(meta.repo_id)}`)
    }
    if (typeof meta.kinds === 'string' && meta.kinds) parts.push(meta.kinds)
    if (typeof meta.drafts === 'number') parts.push(`${meta.drafts} ${t('execgovOverview.drafts')}`)
    if (typeof meta.batch_id === 'number' && meta.batch_id > 0) {
      parts.push(`${t('execgovOverview.batch')} #${meta.batch_id}`)
    }
    return parts.join(' · ')
  } catch {
    return ''
  }
}
function isStale(run: ExecGovRun): boolean {
  if (run.status !== 'running' || !run.last_progress_at) return false
  return Date.now() - new Date(run.last_progress_at).getTime() > 60_000
}
function displayStatus(run: ExecGovRun): string {
  return isStale(run) ? t('execgovOverview.stale') : run.status
}
function badgeClass(run: ExecGovRun): string {
  if (isStale(run) || run.status === 'failed') return 'badge-error'
  if (run.status === 'running') return 'badge-warning'
  return 'badge-success'
}

async function load() {
  loadError.value = ''
  try {
    const data = await listExecGovRuns({ kind: filters.kind || undefined, limit: 100 })
    runs.value = data.runs || []
    stats.value = data.stats || stats.value
    try { dispatches.value = await listAgentDispatches() } catch { /* ledger is secondary */ }
  } catch (e) {
    loadError.value = errMsg(e)
  } finally {
    loading.value = false
  }
}
async function loadEvents() {
  if (!selected.value) return
  try {
    const data = await getExecGovEvents(selected.value.id)
    events.value = data.events || []
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
function openEvents(run: ExecGovRun) {
  selected.value = run
  events.value = []
  void loadEvents()
}
async function stop(run: ExecGovRun) {
  if (!canStop.value || run.status !== 'running') return
  stoppingId.value = String(run.id)
  try {
    await stopExecGovRun(run.id)
    toast(t('execgovOverview.stopped'), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    stoppingId.value = ''
  }
}
async function loadGrants() {
  if (!canGrant.value) return
  try {
    grants.value = await listExecGovGrants('')
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
async function grant() {
  const g: ExecGovGrant = {
    scope: grantForm.scope,
    project_id: grantForm.scope === 'project' ? grantForm.project_id : 0,
    principal_type: grantForm.principal_type,
    principal_role: grantForm.principal_type === 'role' ? grantForm.principal_role : undefined,
    user_id: grantForm.principal_type === 'user' ? grantForm.user_id : 0,
    action: grantForm.action,
    allowed: true,
  }
  try {
    await putExecGovGrant(g)
    toast(t('execgovOverview.grantSaved'), 'success')
    await loadGrants()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
async function revoke(g: ExecGovGrant) {
  try {
    await putExecGovGrant({ ...g, allowed: false })
    await loadGrants()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

watch(() => grantForm.scope, (scope) => {
  if (scope === 'global') grantForm.project_id = 0
})
watch(() => grantForm.principal_type, (type) => {
  if (type === 'role') {
    grantForm.user_id = 0
    if (!grantForm.principal_role) grantForm.principal_role = ROLES[0]
  } else {
    grantForm.principal_role = undefined
  }
})

let timer: number | undefined
onMounted(() => {
  void load()
  void loadGrants()
  timer = window.setInterval(() => {
    void load()
    void loadEvents()
  }, 5000)
})
onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer)
})
</script>
