// pipelineStage.ts: stage-dot helpers for pipeline lists (sidebar IA S6): the 4-stage order,
// stage-name resolution, and the daisyUI status-component coloring shared by FeatureDetail's executions tab.
// Lifted verbatim from the retired Pipelines.vue list (semantics identical to PipelineDetail.stageClass).
// i18n (P1 Task 6): stage display names now resolve through the pd.stage.* dictionary entries —
// single source with PipelineDetail's progress bar (the retired local zh table had drifted on
// the reporting stage name). Locale-reactive when called from render contexts.
import { i18n } from '../i18n'

// Stage order matches the backend stage field semantics (stage is kept after entering a terminal state,
// never cleared — failed/rejected stops at the failed stage).
export const PIPELINE_STAGES = ['dispatching', 'coding', 'testing', 'reporting'] as const

export function pipelineStageName(st: string): string {
  return i18n.global.t(`pd.stage.${st}`)
}

// Stage dot coloring: check terminal states first (stage kept, not cleared) —
// success all green; failed/rejected by last stage: completed segments green + failed segment error;
// cancelled lights only passed segments and grays the rest; non-terminal by current stage:
// completed segments green, current segment pulsing. Empty string = default base color (unreached).
export function stageDotClass(p: { status: string; stage: string }, i: number): string {
  const cur = PIPELINE_STAGES.indexOf(p.stage as (typeof PIPELINE_STAGES)[number])
  if (p.status === 'success') return 'status-success'
  if (p.status === 'failed' || p.status === 'rejected') {
    if (cur < 0) return ''
    if (i < cur) return 'status-success'
    return i === cur ? 'status-error' : ''
  }
  if (p.status === 'cancelled') return cur >= 0 && i < cur ? 'status-success' : ''
  if (p.stage && cur >= 0) {
    if (i < cur) return 'status-success'
    if (i === cur) return 'status-primary animate-pulse'
  }
  return ''
}
