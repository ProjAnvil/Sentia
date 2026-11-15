<script setup lang="ts">
// RunChain (workflows page, 2026-11-15): the B1-B8 chain visualization for one
// run. The eight steps are a static definition mirroring the backend
// model.WorkflowSteps semantics (node id + owning gate role; titles live in the
// i18n dictionaries so both locales render) — runtime node data (status /
// assignee) is passed in by the caller as a Map keyed by node_id, so the
// component owns presentation only and stays free of fetching. Visual language
// reuses the WorkflowCard stepper: daisyUI steps + stepClass glyphs
// (success/error/warning) + the labels single source for badge text; the
// current gate additionally carries data-current and the assignee marker.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { groupName, nodeStatusName, nodeStatusBadgeClass } from '../../ui/labels'

const { t } = useI18n()

// Static chain definition (backend WorkflowSteps): id + owning gate role per step
const STEPS = [
  { id: 'B1', role: 'product' },
  { id: 'B2', role: 'development' },
  { id: 'B3', role: 'development' },
  { id: 'B4', role: 'architect' },
  { id: 'B5', role: 'development' },
  { id: 'B6', role: 'testing' },
  { id: 'B7', role: 'product' },
  { id: 'B8', role: 'operations' },
] as const

const props = defineProps<{
  /** runtime node rows keyed by node_id; missing keys render as pending */
  nodes?: Map<string, any>
}>()

interface ChainStep {
  id: string
  role: string
  status: string
  assignee: string
  waiting: boolean
}

const steps = computed<ChainStep[]>(() =>
  STEPS.map((s) => {
    const n = props.nodes?.get(s.id)
    const status = n?.status || 'pending'
    return { id: s.id, role: s.role, status, assignee: n?.assignee || '', waiting: status === 'waiting_gate' }
  }),
)

// Step glyph: same mapping as useWorkflowRuns.stepClass (WorkflowCard's stepper)
function stepClass(s: ChainStep): string {
  if (s.status === 'done') return 'step-success'
  if (s.status === 'failed' || s.status === 'rejected') return 'step-error'
  if (s.status === 'waiting_gate') return 'step-warning'
  return ''
}
</script>

<template>
  <ul class="steps steps-vertical w-full">
    <li
      v-for="s in steps"
      :key="s.id"
      class="step"
      :class="stepClass(s)"
      :data-content="''"
      :data-testid="`wf-step-${s.id}`"
      :data-current="s.waiting ? 'true' : undefined"
    >
      <div class="w-full text-left">
        <div class="flex items-center gap-2 flex-wrap">
          <span class="font-medium">{{ s.id }} {{ t(`workflows.steps.${s.id}`) }}</span>
          <span class="badge badge-ghost badge-xs">{{ groupName(s.role) }}</span>
          <span v-if="s.waiting" class="badge badge-xs badge-primary">{{ t('workflows.currentStep') }}</span>
          <span class="badge badge-xs" :class="nodeStatusBadgeClass(s.status)">{{ nodeStatusName(s.status) }}</span>
          <span v-if="s.assignee" class="badge badge-xs badge-soft badge-info">{{ t('workflows.assigneeBadge', { name: s.assignee }) }}</span>
        </div>
      </div>
    </li>
  </ul>
</template>
