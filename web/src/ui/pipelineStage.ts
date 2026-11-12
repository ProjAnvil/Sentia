// pipelineStage.ts: stage-dot helpers for pipeline lists (sidebar IA S6): the 4-stage order,
// zh stage names, and the daisyUI status-component coloring shared by FeatureDetail's executions tab.
// Lifted verbatim from the retired Pipelines.vue list (semantics identical to PipelineDetail.stageClass).

// Stage order matches the backend stage field semantics (stage is kept after entering a terminal state,
// never cleared — failed/rejected stops at the failed stage).
export const PIPELINE_STAGES = ['dispatching', 'coding', 'testing', 'reporting'] as const

export const PIPELINE_STAGE_NAMES: Record<string, string> = {
  dispatching: '下发', coding: '编码', testing: '测试', reporting: '报告',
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
