<template>
  <div>
    <!-- Global workflows list (2026-11-15): every B1-B8 run across features —
         waiting gates first (my-group / assigned-to-me badges), each row
         expandable into the RunChain stepper, gate assignment for gate:confirm
         holders. Four states + 10s silent polling; approval itself stays on
         FeatureDetail (?run= deep link), this page is the oversight list. -->
    <div class="flex justify-between items-center mb-3 flex-wrap gap-2">
      <select
        v-model="filter"
        class="select select-bordered select-sm w-36"
        :aria-label="t('workflows.filterAria')"
        data-testid="wf-filter"
      >
        <option value="all">{{ t('workflows.filterAll') }}</option>
        <option value="waiting">{{ t('workflows.filterWaiting') }}</option>
      </select>
      <span class="text-xs text-base-content/40">{{ t('workflows.runCount', { n: rows.length }) }}</span>
    </div>

    <!-- Polling degraded banner (P0-2 contract): ≥3 consecutive silent failures -->
    <div v-if="degraded" class="alert alert-warning text-sm mb-3">{{ t('workflows.degraded') }}</div>

    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />

    <template v-else-if="rows.length">
      <div
        v-for="r in rows"
        :key="r.id"
        class="card bg-base-100 shadow-sm mb-2"
        data-testid="wf-run-row"
      >
        <div class="card-body p-4">
          <div class="flex items-center gap-2 flex-wrap text-sm">
            <!-- Feature deep link carries ?run=<run key> (FeatureDetail scrolls to / pins that run);
                 human-key cutover: the URL is the nested /projects/:pkey/features/:fkey form -->
            <button
              class="link link-hover font-medium"
              :aria-label="t('workflows.viewFeature', { title: r.feature_name })"
              data-testid="wf-feature-link"
              @click="goRun(r)"
            >{{ r.feature_name }}</button>
            <span class="badge badge-ghost badge-xs font-mono">{{ t('workflows.runLabel', { key: r.key }) }}</span>
            <span class="badge badge-xs" :class="runStatusBadgeClass(r.status)">{{ runStatusName(r.status) }}</span>
            <span v-if="isMyGroupGate(r)" class="badge badge-xs badge-warning" data-testid="wf-my-group">{{ t('workflows.badgeMyGroup') }}</span>
            <span v-if="isAssignedToMe(r)" class="badge badge-xs badge-info" data-testid="wf-assigned-me">{{ t('workflows.badgeAssignedToMe') }}</span>
            <span class="text-xs text-base-content/50">{{ t('workflows.colInitiator') }}：{{ r.created_by || '—' }} · {{ fmtDate(r.updated_at) }}</span>
            <span v-if="r.current" class="text-xs text-base-content/70 ms-auto flex items-center gap-1 flex-wrap">
              {{ t('workflows.currentNode') }}：
              <span class="font-medium">{{ r.current.node_id }} {{ r.current.title }}</span>
              <span class="badge badge-ghost badge-xs">{{ groupName(r.current.gate_role) }}</span>
              <span v-if="r.current.assignee" class="badge badge-soft badge-info badge-xs">{{ t('workflows.assigneeBadge', { name: r.current.assignee }) }}</span>
            </span>
            <!-- Assignment: waiting gates only, expressed through DeniedButton (denied users get
                 the rbacDeniedText toast, never a silent no-op); the picker lists owning-group members -->
            <DeniedButton
              v-if="r.status === 'waiting_gate' && r.current"
              class="btn btn-xs btn-outline"
              :denied="!canConfirm"
              :denied-reason="rbacDeniedText(['gate:confirm'])"
              data-testid="wf-assign-btn"
              @click="openAssign(r)"
            >{{ t('workflows.assign') }}</DeniedButton>
            <button
              class="btn btn-xs btn-ghost"
              :aria-expanded="expanded[r.id] ? 'true' : 'false'"
              :data-testid="`wf-toggle-${r.id}`"
              @click="toggleChain(r)"
            >{{ expanded[r.id] ? t('workflows.collapse') : t('workflows.expand') }}</button>
          </div>
          <!-- Expanded chain: nodes fetched on open; a failed fetch keeps the chain with the pending fallback -->
          <div v-if="expanded[r.id]" class="mt-1">
            <RunChain :nodes="nodeMaps[r.id] || new Map()" />
          </div>
        </div>
      </div>
    </template>

    <!-- Empty states: unfiltered guide vs filtered no-hit -->
    <div v-else class="card bg-base-100 shadow-sm">
      <div class="card-body p-6 text-sm text-base-content/50 text-center">
        <template v-if="filter === 'all'">
          {{ t('workflows.emptyGuide') }}
          <router-link class="btn btn-xs btn-ghost text-primary" to="/features">{{ t('workflows.goFeatures') }}</router-link>
        </template>
        <template v-else>{{ t('workflows.emptyFiltered') }}</template>
      </div>
    </div>

    <!-- Assign dialog: owning-group members only; assignment marks ownership and
         never blocks other members from confirming (confirmation stays on FeatureDetail) -->
    <AppModal :open="!!assignTarget" :title="t('workflows.assignTitle')" @close="closeAssign">
      <p v-if="assignTarget" class="text-xs text-base-content/50 mb-3">
        {{ t('workflows.assignHint', { group: groupName(assignTarget.current!.gate_role) }) }}
      </p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('workflows.assignPick') }}</legend>
        <div v-if="assignLoading" class="text-xs text-base-content/40 py-2">{{ t('common.loading') }}</div>
        <select
          v-else-if="assignCandidates.length"
          v-model="assignUserId"
          class="select select-bordered w-full"
          data-testid="wf-assign-select"
        >
          <option v-for="u in assignCandidates" :key="u.id" :value="u.id">{{ u.name }}（{{ u.email }}）</option>
        </select>
        <p v-else class="text-xs text-warning">{{ t('workflows.assignNone') }}</p>
      </fieldset>
      <div class="modal-action">
        <button class="btn" @click="closeAssign">{{ t('common.cancel') }}</button>
        <button
          class="btn btn-primary"
          :disabled="!assignUserId || assignBusy"
          data-testid="wf-assign-confirm"
          @click="confirmAssign"
        >
          <span v-if="assignBusy" class="loading loading-spinner loading-sm"></span>{{ t('workflows.assignConfirm') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { featureRefOf, projectKeyOf } from '../ui/entityKeys'
import { listAllRuns, assignNode } from '../api/workflows'
import { getRunNodes } from '../api/features'
import { useAsyncPage } from '../ui/useAsyncPage'
import { usePolling } from '../ui/usePolling'
import { runStatusName, runStatusBadgeClass, groupName, rbacDeniedText } from '../ui/labels'
import { fmtDate } from '../ui/format'
import { toast } from '../ui/feedback'
import { useAuth } from '../stores/auth'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import AppModal from '../ui/AppModal.vue'
import RunChain from './workflows/RunChain.vue'

const { t } = useI18n()
const auth = useAuth()

// ---------- list: four states + filter ----------
const filter = ref<'all' | 'waiting'>('all')

// Page-load read is _silent (listAllRuns): failures render via ErrorState, never toast
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await listAllRuns()
  return (data || []) as any[]
})

// Rows: waiting gates surface first (the actionable queue), the rest keep the
// server's updated_at DESC order (stable sort preserves it within each bucket)
const rows = computed(() => {
  const list = (data.value || []).filter((r) => filter.value === 'all' || r.status === 'waiting_gate')
  return [...list].sort((a, b) => {
    const aw = a.status === 'waiting_gate' ? 0 : 1
    const bw = b.status === 'waiting_gate' ? 0 : 1
    return aw - bw
  })
})

// 10s silent polling (P0-2): visibility-aware, backoff handled by the base;
// reload keeps existing data mounted (useAsyncPage never re-skeletons with data)
const polling = usePolling(() => reload(), { interval: 10000 })
const degraded = polling.degraded
polling.start()

// ---------- row badges ----------
// My-group gate: the waiting gate's owning group is among my groups
const isMyGroupGate = (r: any) =>
  r.status === 'waiting_gate' && !!r.current?.gate_role && auth.groups.includes(r.current.gate_role)
// Assigned to me: the current gate's ownership marker carries my name
const isAssignedToMe = (r: any) => !!r.current?.assignee && r.current.assignee === auth.user?.name

const canConfirm = computed(() => auth.can('gate:confirm'))

// Deep link to the feature page pinning this run: nested key URL + ?run=<run key>
// (human-key cutover; featureRefOf/projectKeyOf are session-cached id→key bridges)
const router = useRouter()
async function goRun(r: any) {
  const ref = await featureRefOf(Number(r.feature_id))
  if (!ref) return
  const pkey = await projectKeyOf(ref.project_id)
  if (pkey) router.push(`/projects/${pkey}/features/${ref.key}?run=${r.key}`)
}

// ---------- expandable chain ----------
const expanded = ref<Record<number, boolean>>({})
const nodeMaps = ref<Record<number, Map<string, any>>>({})

async function toggleChain(r: any) {
  expanded.value[r.id] = !expanded.value[r.id]
  if (expanded.value[r.id]) {
    // Fetch-on-open (silent): the expanded chain reads this snapshot; the next
    // open re-fetches, and a failed fetch leaves the pending fallback chain
    try {
      const { data: ns } = await getRunNodes(r.id)
      nodeMaps.value[r.id] = new Map((ns || []).map((n: any) => [n.node_id, n]))
    } catch { /* silent: RunChain renders the pending fallback */ }
  }
}

// ---------- assign flow ----------
const assignTarget = ref<any>(null)
const assignCandidates = ref<any[]>([])
const assignUserId = ref<number>(0)
const assignLoading = ref(false)
const assignBusy = ref(false)

async function openAssign(r: any) {
  assignTarget.value = r
  assignUserId.value = 0
  assignLoading.value = true
  try {
    const { data } = await api.get('/users', { _silent: true })
    // Owning-group members only (user.groups is the backend's pipe-joined string):
    // the backend re-validates gateRoleAllowed anyway — the filter is UX, not the gate
    const role = r.current?.gate_role
    assignCandidates.value = (data || []).filter((u: any) => (u.groups || '').split('|').includes(role))
  } catch {
    assignCandidates.value = [] // the modal shows the empty-group notice
  } finally {
    assignLoading.value = false
  }
}

function closeAssign() {
  assignTarget.value = null
}

async function confirmAssign() {
  const r = assignTarget.value
  if (!r || !assignUserId.value) return
  assignBusy.value = true
  try {
    const name = assignCandidates.value.find((u) => u.id === assignUserId.value)?.name || ''
    await assignNode(r.id, r.current!.node_id, assignUserId.value)
    toast(t('workflows.assignedToast', { name }), 'success')
    closeAssign()
    reload() // errors surface through the four-state contract, not toasts
  } catch {
    // interceptor toasts the coded failure (GATE_ROLE_REQUIRED / GATE_NOT_WAITING / …)
  } finally {
    assignBusy.value = false
  }
}
</script>
