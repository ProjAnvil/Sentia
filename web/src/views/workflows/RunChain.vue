<script setup lang="ts">
// RunChain (workflows page): the horizontal stage bar for one run — the run's
// single-line progress overview AND its navigation: clicking a stage dot selects
// that stage, whose content renders in the panel below the bar (2026-11-18
// ruling: no per-stage cards, the dots are the affordance). The eight stages
// mirror the backend model.WorkflowSteps semantics — runtime node data
// (status / assignee) is passed in as a Map keyed by node_id, so the component
// owns presentation only and stays free of fetching. Stage labels come from the
// i18n dictionaries; node Bx codes and owning-group badges are deliberately NOT
// rendered (stage names only).
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

// Static chain definition (backend WorkflowSteps): id per stage (machine key only)
const STEPS = ['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7', 'B8'] as const

const props = defineProps<{
  /** runtime node rows keyed by node_id; missing keys render as pending */
  nodes?: Map<string, any>
  /** the selected stage id (its content shows in the panel below) */
  selected?: string
}>()

const emit = defineEmits<{ select: [id: string] }>()

interface ChainStep {
  id: string
  status: string
  waiting: boolean
}

const steps = computed<ChainStep[]>(() =>
  STEPS.map((id) => {
    const n = props.nodes?.get(id)
    const status = n?.status || 'pending'
    return { id, status, waiting: status === 'waiting_gate' }
  }),
)

// Step glyph: done=success, failed/rejected=error, waiting_gate=warning
function stepClass(s: ChainStep): string {
  if (s.status === 'done') return 'step-success'
  if (s.status === 'failed' || s.status === 'rejected') return 'step-error'
  if (s.status === 'waiting_gate') return 'step-warning'
  return ''
}
</script>

<template>
  <!-- Horizontal stage bar: one line of progress; each dot selects its stage -->
  <div class="overflow-x-auto">
    <ul class="steps steps-horizontal w-full min-w-[640px] text-xs">
      <li
        v-for="s in steps"
        :key="s.id"
        class="step cursor-pointer"
        :class="stepClass(s)"
        :data-content="''"
        :data-testid="`wf-step-${s.id}`"
        :data-current="s.waiting ? 'true' : undefined"
        :data-selected="selected === s.id ? 'true' : undefined"
        :aria-label="t('workflows.openStage', { title: t(`workflows.steps.${s.id}`) })"
        :aria-pressed="selected === s.id ? 'true' : 'false'"
        role="button"
        :title="t(`workflows.steps.${s.id}`)"
        @click="emit('select', s.id)"
      >
        <span class="whitespace-nowrap" :class="selected === s.id ? 'font-semibold text-primary' : ''">{{ t(`workflows.steps.${s.id}`) }}</span>
      </li>
    </ul>
  </div>
</template>
