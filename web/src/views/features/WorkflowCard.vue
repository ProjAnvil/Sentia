<script setup lang="ts">
// Workflow card (batch3 task E step 11): the runs menu + node stepper moved in
// verbatim from the shell's workflow column — injects both layers: the page ctx
// (FeatureDetailKey: runs/nodes/sysreqs, permissions, denied texts) and the
// workflow layer (WorkflowRunsKey: activeRun/activeRunRow/acting/degraded/
// autoRefresh, pause/resume/decide/rerun/branch, stepClass/nodesBefore, the E4
// template pins and the §9.4 c reject-target selects). The three paused
// presentations (pause button swap / run badge / warning bar + step-warning)
// and the degraded banner live here; the ?run= scroll target is the shell's
// grid wrapper, so the card itself carries no scroll logic.
import { computed, inject } from 'vue'
import { useI18n } from 'vue-i18n'
import { runStatusName, nodeStatusName, nodeStatusBadgeClass, groupName } from '../../ui/labels'
import DeniedButton from '../../ui/DeniedButton.vue'
import { FeatureDetailKey } from './useFeatureDetail'
import { WorkflowRunsKey } from './useWorkflowRuns'

const { t } = useI18n()
const { runs, nodes, sysreqs, canWrite, canConfirm, deniedText, confirmDeniedText } = inject(FeatureDetailKey)!
const {
  activeRun, activeRunRow, acting, degraded, autoRefresh,
  pause: pauseRun, resume: resumeRun, decide, rerun, branch,
  stepClass, nodesBefore, tplPinsTitle, activeSpecPin,
  rejectTargets, rejectSRs,
} = inject(WorkflowRunsKey)!

const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s } }
// E4: the active run's full pin list (badge title; the spec pin itself renders as spec@vN)
const activePinsTitle = computed(() => tplPinsTitle(activeRunRow.value) || undefined)
</script>

<template>
  <!-- Workflow -->
  <div class="xl:col-span-3 card bg-base-100 shadow-sm">
    <div class="card-body p-5">
      <div class="flex items-center justify-between mb-2 flex-wrap gap-2">
        <h4 class="font-semibold flex items-center gap-2">
          {{ t('fd.workflowTitle') }}
          <!-- E4: spec pin of the current run (the full pin sits in the run menu item's title) -->
          <span v-if="activeSpecPin" class="badge badge-ghost badge-xs font-mono" :title="activePinsTitle">spec@v{{ activeSpecPin }}</span>
        </h4>
        <div class="flex items-center gap-2 ml-auto flex-wrap">
          <label class="label cursor-pointer gap-1">
            <span class="label-text text-xs">{{ autoRefresh ? t('fd.autoRefreshOn') : t('fd.autoRefreshOff') }}</span>
            <input v-model="autoRefresh" type="checkbox" class="toggle toggle-xs" />
          </label>
          <!-- D: pause/resume action group (reversible actions skip confirmation) -->
          <button
            v-if="activeRunRow && ['running', 'waiting_gate'].includes(activeRunRow.status)"
            class="btn btn-warning btn-sm"
            :disabled="acting || !canWrite"
            :title="!canWrite ? deniedText : undefined"
            @click="pauseRun"
          >
            <span v-if="acting" class="loading loading-spinner loading-sm"></span>{{ t('fd.pause') }}
          </button>
          <button
            v-if="activeRunRow && activeRunRow.status === 'paused'"
            class="btn btn-primary btn-sm"
            :disabled="acting || !canWrite"
            :title="!canWrite ? deniedText : undefined"
            @click="resumeRun"
          >
            <span v-if="acting" class="loading loading-spinner loading-sm"></span>{{ t('fd.resume') }}
          </button>
        </div>
      </div>
      <!-- Polling degraded banner: appears after ≥3 consecutive failures, disappears on recovery -->
      <div v-if="degraded" class="alert alert-warning text-sm mb-2 transition-all duration-200 ease-out">
        {{ t('fd.degraded') }}
      </div>
      <div v-if="!runs.length" class="text-sm text-base-content/40 py-6 text-center">{{ t('fd.noRuns') }}</div>
      <div v-else class="flex gap-4">
        <ul class="menu w-40 shrink-0">
          <li v-for="r in runs" :key="r.id">
            <a :class="{ active: activeRun === r.id }" :title="tplPinsTitle(r)" tabindex="0" @click="activeRun = r.id" @keydown.enter.prevent="activeRun = r.id">
              <span class="flex-1 font-mono text-xs">{{ r.key }}</span>
              <span v-if="r.status === 'paused'" class="badge badge-warning badge-xs">{{ runStatusName(r.status) }}</span>
            </a>
          </li>
        </ul>
        <div class="flex-1 max-h-[560px] overflow-y-auto pr-2">
          <!-- D: the second of three paused presentations — warning bar atop the node panel -->
          <div v-if="activeRunRow?.status === 'paused'" role="status" class="alert alert-warning text-xs mb-2 py-2">
            {{ t('fd.pausedBanner', { key: activeRunRow.key }) }}
          </div>
          <ul class="steps steps-vertical w-full">
            <li v-for="n in nodes[activeRun] || []" :key="n.node_id" class="step" :class="stepClass(n)" data-content="">
              <div class="w-full text-left">
                <div class="flex items-center gap-2 flex-wrap">
                  <span class="font-medium">{{ n.node_id }} {{ n.title }}</span>
                  <span class="badge badge-ghost badge-xs">{{ groupName(n.gate_role) }}</span>
                  <span class="badge badge-xs" :class="nodeStatusBadgeClass(n.status)">{{ nodeStatusName(n.status) }}</span>
                </div>
                <div v-if="n.gate_comment" class="text-xs text-warning mt-1">{{ t('fd.gateComment', { comment: n.gate_comment }) }}</div>
                <div v-if="n.error" class="text-xs text-error mt-1">{{ n.error }}</div>
                <div v-if="n.status === 'waiting_gate'" class="flex gap-2 mt-2 flex-wrap items-center">
                  <DeniedButton class="btn btn-success btn-xs" :denied="!canConfirm" :denied-reason="confirmDeniedText" @click="decide(activeRun!, n.node_id, true)">{{ t('fd.approve') }}</DeniedButton>
                  <select v-model="rejectTargets[n.node_id]" class="select select-bordered select-xs w-32">
                    <option value="">{{ t('fd.rejectNone') }}</option>
                    <!-- v-for alias `nd`: the i18n `t` must not be shadowed inside this option list -->
                    <option v-for="nd in nodesBefore(n)" :key="nd.node_id" :value="nd.node_id">{{ t('fd.rejectTo', { node: nd.node_id }) }}</option>
                  </select>
                  <!-- §9.4 c: B4 rejection can target a shard rerun (reject_target extended encoding B4:SR{id}) -->
                  <select
                    v-if="rejectTargets[n.node_id] === 'B4' && sysreqs.length"
                    v-model.number="rejectSRs[n.node_id]"
                    class="select select-bordered select-xs w-48"
                    :title="t('fd.rejectShardTitle')"
                    :aria-label="t('fd.rejectShardAria')"
                  >
                    <option :value="0">{{ t('label.shard.rejectNone') }}</option>
                    <!-- label shows the shard's SR key; the option VALUE stays the numeric sysreq id —
                         the B4:SR{id} reject-target encoding (useWorkflowRuns) is a machine protocol
                         the backend parses numerically and must not flip to keys -->
                    <option v-for="sr in sysreqs" :key="sr.id" :value="sr.id">{{ sr.key }} · {{ sr.repo_name }} {{ sr.title }}</option>
                  </select>
                  <DeniedButton class="btn btn-error btn-xs" :denied="!canConfirm" :denied-reason="confirmDeniedText" @click="decide(activeRun!, n.node_id, false)">{{ t('fd.reject') }}</DeniedButton>
                  <button class="btn btn-xs" @click="branch(activeRun!, n.node_id)">{{ t('fd.branch') }}</button>
                </div>
                <div v-if="n.status === 'failed' || n.status === 'rejected'" class="mt-2">
                  <DeniedButton class="btn btn-xs" :denied="!canWrite" :denied-reason="deniedText" @click="rerun(activeRun!, n.node_id)">{{ t('fd.rerun') }}</DeniedButton>
                </div>
                <pre v-if="n.output_json && n.output_json !== '{}'" class="text-xs bg-base-200 rounded p-2 mt-1 max-h-28 overflow-auto">{{ pretty(n.output_json) }}</pre>
              </div>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </div>
</template>
