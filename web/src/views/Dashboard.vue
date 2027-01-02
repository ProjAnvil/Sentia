<template>
  <!-- One 12-column grid for the page. Every section spans the full row; inner
       groups use the same 12-column grid so no row mixes two grid systems. -->
  <div class="grid grid-cols-12 gap-4 lg:gap-6">
    <!-- First-load skeleton: stat-card area + placeholders for the metric groups below -->
    <template v-if="loading">
      <div class="col-span-12"><PageSkeleton variant="cards" :count="8" /></div>
      <div class="col-span-12 grid grid-cols-12 gap-3">
        <div class="col-span-12 md:col-span-6"><PageSkeleton variant="cards" :count="3" /></div>
        <div class="col-span-12 md:col-span-6"><PageSkeleton variant="cards" :count="3" /></div>
      </div>
    </template>

    <div v-else-if="error" class="col-span-12">
      <ErrorState :error="error" :title="t('dash.loadFailed')" @retry="reload" />
    </div>

    <template v-else>
      <!-- Core data first: the headline counters and the single primary action stay
           inside the first viewport on desktop. -->
      <section class="col-span-12">
        <div class="grid grid-cols-12 gap-3">
          <div v-for="(v, k) in stats.features_by_state || {}" :key="k" class="col-span-12 sm:col-span-6 lg:col-span-3 xl:col-span-2">
            <div class="stat bg-base-100 shadow-sm rounded-lg h-full p-4">
              <div class="stat-title text-xs text-left">{{ featureStateName(String(k)) }}</div>
              <div class="stat-value text-2xl font-semibold text-right tabular-nums">{{ v }}</div>
            </div>
          </div>
          <div class="col-span-12 sm:col-span-6 lg:col-span-3 xl:col-span-2">
            <div class="stat bg-base-100 shadow-sm rounded-lg h-full p-4">
              <div class="stat-title text-xs text-left">{{ t('stats.featureTotal') }}</div>
              <div class="stat-value text-2xl font-semibold text-right tabular-nums">{{ stats.feature_total || 0 }}</div>
            </div>
          </div>
        </div>
        <!-- Single primary action, at the bottom-right end of the core-data block -->
        <div class="flex justify-end mt-3">
          <button
            class="btn btn-primary btn-sm min-h-10"
            @click="router.push('/features/new')"
          >{{ t('feat.create') }}</button>
        </div>
      </section>

      <!-- First-use guide -->
      <section v-if="onboarding && !onboarding.done" class="col-span-12 card bg-base-100 shadow-sm">
        <div class="card-body p-4">
          <div class="flex items-center justify-between flex-wrap gap-3">
            <h3 class="text-base font-semibold">{{ t('dash.welcomeTitle') }}</h3>
            <span class="text-xs text-base-content/50">{{ t('dash.welcomeHint') }}</span>
          </div>
          <ul class="mt-3 flex flex-col gap-3">
            <li v-for="(s, i) in onboarding.steps" :key="s.key" class="flex items-center gap-3 flex-wrap">
              <span
                class="w-6 h-6 rounded-full flex items-center justify-center text-xs shrink-0"
                :class="s.done ? 'bg-success text-success-content' : 'bg-base-300 text-base-content/60'"
              >{{ s.done ? '✓' : Number(i) + 1 }}</span>
              <span class="text-sm" :class="s.done ? 'line-through text-base-content/40' : ''">{{ s.label }}</span>
              <span v-if="s.optional" class="badge badge-xs badge-ghost">{{ t('dash.optional') }}</span>
              <router-link v-if="!s.done" :to="s.route" class="btn btn-sm btn-outline ml-auto min-h-10">{{ t('dash.goSetup') }}</router-link>
            </li>
          </ul>
        </div>
      </section>

      <!-- Agent-tools leftover #3: assistance requests routed to me from chat permission cards -->
      <section v-if="assistNotes.length" class="col-span-12 card bg-base-100 shadow-sm">
        <div class="card-body p-4">
          <h3 class="text-base font-semibold">{{ t('dash.assistTitle', { n: assistNotes.length }) }}</h3>
          <div
            v-for="n in assistNotes"
            :key="n.id"
            class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
          >
            <span class="badge badge-sm badge-primary badge-outline">AI</span>
            <span>{{ t('dash.assistFrom', { name: n.from_user }) }}</span>
            <code class="text-xs">{{ JSON.parse(n.payload_json || '{}').action }}</code>
            <span v-if="JSON.parse(n.payload_json || '{}').message" class="text-base-content/60">{{ JSON.parse(n.payload_json).message }}</span>
            <button class="btn btn-sm btn-ghost ml-auto min-h-10" data-testid="assist-read" @click="readAssist(n)">{{ t('dash.assistRead') }}</button>
          </div>
        </div>
      </section>

      <!-- C3: gate approvals awaiting me (zero pending renders nothing; 30s visibility-aware polling) -->
      <section v-if="pending.length" class="col-span-12 card bg-base-100 shadow-sm">
        <div class="card-body p-4">
          <div class="flex items-center justify-between flex-wrap gap-3">
            <h3 class="text-base font-semibold">{{ t('dash.pendingTitle', { n: pending.length }) }}</h3>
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
              <span class="text-xs tabular-nums" :class="waitOverdue(p.waiting_seconds) ? 'text-error font-medium' : 'text-base-content/50'">
                {{ t('dash.waited', { dur: fmtWaitSeconds(p.waiting_seconds) }) }}{{ waitOverdue(p.waiting_seconds) ? t('dash.waitOverdue') : '' }}
              </span>
              <button class="btn btn-sm btn-primary btn-outline ml-auto min-h-10" @click="goPending(p)">{{ t('dash.goHandle') }}</button>
            </div>
          </template>
        </div>
      </section>

      <!-- Supervision queue: AI outputs waiting for a human decision (deliveries, design
           versions, defect drafts). Rendered only when something waits. -->
      <section v-if="supervisedTotal" class="col-span-12 card bg-base-100 shadow-sm" data-testid="supervision-card">
        <div class="card-body p-4">
          <div class="flex items-center justify-between flex-wrap gap-3">
            <h3 class="text-base font-semibold">{{ t('dash.supervisionTitle', { n: supervisedTotal }) }}</h3>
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
            <span class="text-xs tabular-nums" :class="waitOverdue(r.waiting_seconds) ? 'text-error font-medium' : 'text-base-content/50'">
              {{ t('dash.waited', { dur: fmtWaitSeconds(r.waiting_seconds) }) }}{{ waitOverdue(r.waiting_seconds) ? t('dash.waitOverdue') : '' }}
            </span>
            <button class="btn btn-sm btn-primary btn-outline ml-auto min-h-10" @click="goReview(r)">{{ t('dash.goHandle') }}</button>
          </div>
          <div
            v-for="d in designs"
            :key="`design:${d.registry_design_id}`"
            class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
          >
            <span class="badge badge-sm badge-outline">{{ t('dash.svDesign') }}</span>
            <button class="link link-primary" @click="goDesign(d)">{{ d.title }}</button>
            <span class="text-base-content/60">{{ d.kind }} · v{{ d.version }}</span>
            <button class="btn btn-sm btn-primary btn-outline ml-auto min-h-10" @click="goDesign(d)">{{ t('dash.goHandle') }}</button>
          </div>
          <div
            v-for="d in defectDrafts"
            :key="`draft:${d.id}`"
            class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap text-sm"
          >
            <span class="badge badge-sm badge-outline">{{ t('dash.svDefectDraft') }}</span>
            <button class="link link-primary" @click="goDraft(d)">{{ d.title }}</button>
            <span class="text-base-content/60">{{ d.feature_title }}</span>
            <span class="text-xs tabular-nums" :class="waitOverdue(d.waiting_seconds) ? 'text-error font-medium' : 'text-base-content/50'">
              {{ t('dash.waited', { dur: fmtWaitSeconds(d.waiting_seconds) }) }}{{ waitOverdue(d.waiting_seconds) ? t('dash.waitOverdue') : '' }}
            </span>
            <button class="btn btn-sm btn-primary btn-outline ml-auto min-h-10" @click="goDraft(d)">{{ t('dash.goHandle') }}</button>
          </div>
        </div>
      </section>

      <!-- Resource + cycle metrics: one card, two 12-column halves split by a hairline -->
      <section class="col-span-12 card bg-base-100 shadow-sm">
        <div class="card-body p-4">
          <div class="grid grid-cols-12 gap-4">
            <div class="col-span-12 lg:col-span-6 flex flex-col gap-2">
              <p>{{ t('dash.repoCount', { n: stats.repo_count || 0 }) }}</p>
              <p>{{ t('dash.apiCount', { n: stats.api_count || 0 }) }}</p>
              <p>{{ t('dash.probeCount', { n: stats.probe_count || 0 }) }}</p>
            </div>
            <div class="col-span-12 lg:col-span-6 flex flex-col gap-2 lg:border-l lg:border-base-200 lg:pl-6">
              <p>{{ t('dash.releasedCount', { n: stats.cycle?.released || 0 }) }}</p>
              <p>{{ t('dash.avgCycleDays', { n: fmtDays(stats.cycle?.avg_cycle_days) }) }}</p>
              <p class="text-xs text-base-content/50 max-w-[65ch] leading-relaxed">{{ t('dash.northStar') }}</p>
            </div>
          </div>
        </div>
      </section>

      <!-- Process metrics: one heading level below the page sections, three equal cells -->
      <section class="col-span-12 mt-8">
        <h3 class="text-lg font-semibold mb-3">{{ t('dash.processTitle') }}</h3>
        <div class="grid grid-cols-12 gap-3">
          <div class="col-span-12 md:col-span-4 card bg-base-100 shadow-sm">
            <div class="card-body p-4 text-left">
              <div class="text-2xl font-semibold text-right tabular-nums">{{ (stats.process?.gate_pass_rate ?? 0).toFixed(0) }}%</div>
              <div class="text-xs text-base-content/60">{{ t('dash.gatePassRate', { approved: stats.process?.gate_approves || 0, total: (stats.process?.gate_approves || 0) + (stats.process?.gate_rejects || 0) }) }}</div>
            </div>
          </div>
          <div class="col-span-12 md:col-span-4 card bg-base-100 shadow-sm">
            <div class="card-body p-4 text-left">
              <div class="text-2xl font-semibold text-right tabular-nums">{{ latestMonthCount }}</div>
              <div class="text-xs text-base-content/60">{{ t('dash.monthlyWorkflows') }}</div>
            </div>
          </div>
          <div class="col-span-12 md:col-span-4 card bg-base-100 shadow-sm">
            <div class="card-body p-4 text-left">
              <div class="text-2xl font-semibold text-right tabular-nums">{{ stats.process?.chatbot_weekly_active || 0 }}</div>
              <div class="text-xs text-base-content/60">{{ t('dash.chatbotWeekly') }}</div>
            </div>
          </div>
        </div>
        <div v-if="(stats.process?.workflows_done_months || []).length" class="card bg-base-100 shadow-sm mt-3">
          <div class="card-body p-4">
            <p v-for="m in stats.process.workflows_done_months" :key="m.month" class="text-sm max-w-[65ch] leading-relaxed">
              {{ t('dash.monthWorkflow', { month: m.month, count: m.count }) }}
            </p>
          </div>
        </div>
      </section>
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
