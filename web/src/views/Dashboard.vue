<template>
  <div>
    <!-- First-load skeleton: stat-card area + placeholders for resource/process metric cards below -->
    <template v-if="loading">
      <PageSkeleton variant="cards" :count="8" />
      <div class="grid md:grid-cols-2 gap-3 mt-4">
        <PageSkeleton variant="cards" :count="3" />
        <PageSkeleton variant="cards" :count="3" />
      </div>
    </template>

    <ErrorState v-else-if="error" :error="error" :title="t('dash.loadFailed')" @retry="reload" />

    <template v-else>
      <!-- First-use guide -->
      <div v-if="onboarding && !onboarding.done" class="card bg-gradient-to-br from-primary/10 to-base-100 shadow-sm mb-4">
        <div class="card-body p-5">
          <div class="flex items-center justify-between flex-wrap gap-2">
            <h3 class="font-bold">{{ t('dash.welcomeTitle') }}</h3>
            <span class="text-xs text-base-content/50">{{ t('dash.welcomeHint') }}</span>
          </div>
          <ul class="mt-3 space-y-2">
            <li v-for="(s, i) in onboarding.steps" :key="s.key" class="flex items-center gap-3">
              <span
                class="w-6 h-6 rounded-full flex items-center justify-center text-xs shrink-0"
                :class="s.done ? 'bg-success text-success-content' : 'bg-base-300 text-base-content/60'"
              >{{ s.done ? '✓' : Number(i) + 1 }}</span>
              <span class="text-sm" :class="s.done ? 'line-through text-base-content/40' : ''">{{ s.label }}</span>
              <span v-if="s.optional" class="badge badge-xs badge-ghost">{{ t('dash.optional') }}</span>
              <router-link v-if="!s.done" :to="s.route" class="btn btn-xs btn-outline ml-auto">{{ t('dash.goSetup') }}</router-link>
            </li>
          </ul>
        </div>
      </div>

      <!-- Agent-tools leftover #3: assistance requests routed to me from chat permission cards -->
      <div v-if="assistNotes.length" class="card bg-base-100 shadow-sm mb-4">
        <div class="card-body p-5">
          <h3 class="font-bold">{{ t('dash.assistTitle', { n: assistNotes.length }) }}</h3>
          <div
            v-for="n in assistNotes"
            :key="n.id"
            class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
          >
            <span class="badge badge-sm badge-primary badge-outline">AI</span>
            <span>{{ t('dash.assistFrom', { name: n.from_user }) }}</span>
            <code class="text-xs">{{ JSON.parse(n.payload_json || '{}').action }}</code>
            <span v-if="JSON.parse(n.payload_json || '{}').message" class="text-base-content/60">{{ JSON.parse(n.payload_json).message }}</span>
            <button class="btn btn-xs btn-ghost ml-auto" data-testid="assist-read" @click="readAssist(n)">{{ t('dash.assistRead') }}</button>
          </div>
        </div>
      </div>

      <!-- C3: gate approvals awaiting me (zero pending renders nothing; 30s visibility-aware polling) -->
      <div v-if="pending.length" class="card bg-base-100 shadow-sm mb-4">
        <div class="card-body p-5">
          <div class="flex items-center justify-between flex-wrap gap-2">
            <h3 class="font-bold">{{ t('dash.pendingTitle', { n: pending.length }) }}</h3>
            <span class="text-xs text-base-content/50">{{ t('dash.pendingRefresh') }}</span>
          </div>
          <!-- Degraded banner (reuses base semantics, compact) -->
          <div v-if="pendingPolling.degraded.value" class="text-xs text-warning bg-warning/10 rounded px-2 py-1 inline-block">
            {{ t('dash.pendingDegraded') }}
          </div>
          <!-- With n>5, grouped subheadings by gate_role -->
          <template v-for="grp in pendingGroups" :key="grp.role">
            <p v-if="pendingGroups.length > 1" class="text-xs font-semibold text-base-content/50 mt-2 mb-1">{{ grp.role }}（{{ grp.items.length }}）</p>
            <div
              v-for="p in grp.items"
              :key="`${p.run_id}:${p.node_id}`"
              class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
            >
              <!-- Text-noise pass: the group heading already names the role when grouped -->
              <span v-if="pendingGroups.length === 1" class="badge badge-sm badge-outline">{{ p.gate_role }}</span>
              <button
                class="link link-primary"
                @click="goPending(p)"
                >{{ p.feature_title }}</button>
              <span class="text-base-content/60">{{ p.title }}</span>
              <span v-for="r in (p.repos || []).slice(0, 2)" :key="r" class="badge badge-ghost badge-xs">{{ r }}</span>
              <span v-if="(p.repos || []).length > 2" class="badge badge-ghost badge-xs">+{{ p.repos.length - 2 }}</span>
              <span class="text-xs" :class="waitOverdue(p.waiting_seconds) ? 'text-error font-medium' : 'text-base-content/50'">
                {{ t('dash.waited', { dur: fmtWaitSeconds(p.waiting_seconds) }) }}{{ waitOverdue(p.waiting_seconds) ? t('dash.waitOverdue') : '' }}
              </span>
              <button class="btn btn-xs btn-primary ml-auto" @click="goPending(p)">{{ t('dash.goHandle') }}</button>
            </div>
          </template>
        </div>
      </div>

      <!-- Supervision queue: AI outputs waiting for a human decision (deliveries, design
           versions, defect drafts). Rendered only when something waits. -->
      <div v-if="supervisedTotal" class="card bg-base-100 shadow-sm mb-4" data-testid="supervision-card">
        <div class="card-body p-5">
          <div class="flex items-center justify-between flex-wrap gap-2">
            <h3 class="font-bold">{{ t('dash.supervisionTitle', { n: supervisedTotal }) }}</h3>
            <span class="text-xs text-base-content/50">{{ t('dash.pendingRefresh') }}</span>
          </div>
          <!-- Same polling source as the gate card: stale rows must not read as fresh. -->
          <div v-if="pendingPolling.degraded.value" class="text-xs text-warning bg-warning/10 rounded px-2 py-1 inline-block">
            {{ t('dash.pendingDegraded') }}
          </div>
          <div
            v-for="r in reviews"
            :key="`review:${r.pipeline_id}`"
            class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
          >
            <span class="badge badge-sm badge-outline">{{ t('dash.svReview') }}</span>
            <button class="link link-primary" @click="goReview(r)">{{ r.feature_title }}</button>
            <span class="text-base-content/60">{{ r.pipeline_key }}</span>
            <span class="text-xs" :class="waitOverdue(r.waiting_seconds) ? 'text-error font-medium' : 'text-base-content/50'">
              {{ t('dash.waited', { dur: fmtWaitSeconds(r.waiting_seconds) }) }}{{ waitOverdue(r.waiting_seconds) ? t('dash.waitOverdue') : '' }}
            </span>
            <button class="btn btn-xs btn-primary ml-auto" @click="goReview(r)">{{ t('dash.goHandle') }}</button>
          </div>
          <div
            v-for="d in designs"
            :key="`design:${d.registry_design_id}`"
            class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
          >
            <span class="badge badge-sm badge-outline">{{ t('dash.svDesign') }}</span>
            <button class="link link-primary" @click="goDesign(d)">{{ d.title }}</button>
            <span class="text-base-content/60">{{ d.kind }} · v{{ d.version }}</span>
            <button class="btn btn-xs btn-primary ml-auto" @click="goDesign(d)">{{ t('dash.goHandle') }}</button>
          </div>
          <div
            v-for="d in defectDrafts"
            :key="`draft:${d.id}`"
            class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
          >
            <span class="badge badge-sm badge-outline">{{ t('dash.svDefectDraft') }}</span>
            <button class="link link-primary" @click="goDraft(d)">{{ d.title }}</button>
            <span class="text-base-content/60">{{ d.feature_title }}</span>
            <span class="text-xs" :class="waitOverdue(d.waiting_seconds) ? 'text-error font-medium' : 'text-base-content/50'">
              {{ t('dash.waited', { dur: fmtWaitSeconds(d.waiting_seconds) }) }}{{ waitOverdue(d.waiting_seconds) ? t('dash.waitOverdue') : '' }}
            </span>
            <button class="btn btn-xs btn-primary ml-auto" @click="goDraft(d)">{{ t('dash.goHandle') }}</button>
          </div>
        </div>
      </div>

      <div class="grid grid-cols-2 md:grid-cols-4 xl:grid-cols-8 gap-3">
        <div v-for="(v, k) in stats.features_by_state || {}" :key="k" class="stat bg-base-100 shadow-sm place-items-center">
          <div class="stat-title text-xs">{{ featureStateName(String(k)) }}</div>
          <div class="stat-value text-2xl text-primary">{{ v }}</div>
        </div>
        <div class="stat bg-base-100 shadow-sm place-items-center">
          <div class="stat-title text-xs">{{ t('stats.featureTotal') }}</div>
          <div class="stat-value text-2xl text-primary">{{ stats.feature_total || 0 }}</div>
        </div>
      </div>

      <div class="grid md:grid-cols-2 gap-3 mt-4">
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-4">
            <p>{{ t('dash.repoCount', { n: stats.repo_count || 0 }) }}</p>
            <p>{{ t('dash.apiCount', { n: stats.api_count || 0 }) }}</p>
            <p>{{ t('dash.probeCount', { n: stats.probe_count || 0 }) }}</p>
          </div>
        </div>
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-4">
            <p>{{ t('dash.releasedCount', { n: stats.cycle?.released || 0 }) }}</p>
            <p>{{ t('dash.avgCycleDays', { n: fmtDays(stats.cycle?.avg_cycle_days) }) }}</p>
            <p class="text-xs text-base-content/50">{{ t('dash.northStar') }}</p>
          </div>
        </div>
      </div>

      <h4 class="font-semibold mt-6 mb-2">{{ t('dash.processTitle') }}</h4>
      <div class="grid md:grid-cols-3 gap-3">
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-4 text-center">
            <div class="text-2xl font-bold text-primary">{{ (stats.process?.gate_pass_rate ?? 0).toFixed(0) }}%</div>
            <div class="text-xs text-base-content/60">{{ t('dash.gatePassRate', { approved: stats.process?.gate_approves || 0, total: (stats.process?.gate_approves || 0) + (stats.process?.gate_rejects || 0) }) }}</div>
          </div>
        </div>
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-4 text-center">
            <div class="text-2xl font-bold">{{ latestMonthCount }}</div>
            <div class="text-xs text-base-content/60">{{ t('dash.monthlyWorkflows') }}</div>
          </div>
        </div>
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-4 text-center">
            <div class="text-2xl font-bold">{{ stats.process?.chatbot_weekly_active || 0 }}</div>
            <div class="text-xs text-base-content/60">{{ t('dash.chatbotWeekly') }}</div>
          </div>
        </div>
      </div>
      <div v-if="(stats.process?.workflows_done_months || []).length" class="card bg-base-100 shadow-sm mt-3">
        <div class="card-body p-4">
          <p v-for="m in stats.process.workflows_done_months" :key="m.month" class="text-sm">
            {{ t('dash.monthWorkflow', { month: m.month, count: m.count }) }}
          </p>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
import { toast } from '../ui/feedback'
import { usePolling } from '../ui/usePolling'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import { featureStateName } from '../ui/labels'
import { fmtWaitSeconds, waitOverdue } from '../ui/format'

const { t } = useI18n()

// Page data loading follows the four-state contract: requests are _silent (failures render via ErrorState, no longer toast-dependent)
const { data, loading, error, reload } = useAsyncPage(async () => {
  const [st, ob] = await Promise.all([
    api.get('/stats/dashboard', { _silent: true }),
    api.get('/onboarding', { _silent: true }),
  ])
  return { stats: st.data, onboarding: ob.data }
})

// ---------- C3: gate approvals awaiting me ----------
// A separate useAsyncPage (errors silent — the main area already has an ErrorState; a failed pending card just hides) +
// usePolling 30s low-frequency polling (_silent; visibility awareness and backoff are handled by the base).
const { data: pendingData, reload: reloadPending } = useAsyncPage(async () => {
  const { data } = await api.get('/supervision/pending', { _silent: true })
  return data || {}
}, { immediate: false })
const pendingPolling = usePolling(() => reloadPending(), { interval: 30000 })
pendingPolling.start()
reloadPending()

const pending = computed<any[]>(() => pendingData.value?.gates || [])
const reviews = computed<any[]>(() => pendingData.value?.reviews || [])
const designs = computed<any[]>(() => pendingData.value?.designs || [])
const defectDrafts = computed<any[]>(() => pendingData.value?.defect_drafts || [])
// Gates live in their own card above, so the supervision card counts the other three
// queues only. The backend counts.total also includes gates — the two numbers differ by design.
const supervisedTotal = computed(() => reviews.value.length + designs.value.length + defectDrafts.value.length)

// Assistance requests routed to me (agent-tools leftover #3): unread only, same
// 30s silent polling shape as the gate card; mark-read hides the row.
const { data: assistData, reload: reloadAssist } = useAsyncPage(async () => {
  const { data } = await api.get('/chat/notifications', { _silent: true })
  return (data || []).filter((n: any) => !n.read_at || String(n.read_at).startsWith('0001'))
}, { immediate: false })
const assistPolling = usePolling(() => reloadAssist(), { interval: 30000 })
assistPolling.start()
reloadAssist()
const assistNotes = computed<any[]>(() => assistData.value || [])
async function readAssist(n: any) {
  try {
    await api.post(`/chat/notifications/${n.id}/read`, {}, { _silent: true })
    reloadAssist()
  } catch {
    toast(t('common.requestFailed'), 'error')
  }
}
// Pending rows route to /workflows (2026-11-18 ruling): gate decisions live on the
// workflows page; its waiting queue sits at the top.
const router = useRouter()
function goPending(p: any) {
  const q: Record<string, string> = {}
  if (p?.run_key) q.run = String(p.run_key)
  else if (p?.run_id) q.run = String(p.run_id)
  if (p?.node_id) q.node = String(p.node_id)
  router.push({ path: '/workflows', query: q })
}
// Supervision links: delivery review opens the pipeline, design versions open the design
// detail (kind + DS key), defect drafts open the drafts page.
function goReview(r: any) {
  if (r?.project_key && r?.pipeline_key) {
    router.push(`/projects/${r.project_key}/pipelines/${r.pipeline_key}`)
  } else {
    router.push('/system-requirements')
  }
}
function goDesign(d: any) {
  if (d?.kind && d?.registry_design_id) {
    router.push(`/design/${d.kind}/${d.registry_design_id}`)
  } else {
    router.push('/design/db')
  }
}
function goDraft(_d: any) {
  router.push('/defects/drafts')
}
// Ordering stays server-side (longest waiting first); with n>5, grouped by gate_role
const pendingGroups = computed(() => {
  const items = pending.value
  if (items.length <= 5) return [{ role: '', items }]
  const m = new Map<string, any[]>()
  for (const p of items) m.set(p.gate_role, [...(m.get(p.gate_role) || []), p])
  return [...m.entries()].map(([role, list]) => ({ role, items: list }))
})

const stats = computed<any>(() => data.value?.stats || {})
const onboarding = computed<any>(() => data.value?.onboarding || null)
const fmtDays = (v: any) => (v ? Number(v).toFixed(1) : '-')
const latestMonthCount = computed(() => stats.value.process?.workflows_done_months?.[0]?.count ?? 0)
</script>
