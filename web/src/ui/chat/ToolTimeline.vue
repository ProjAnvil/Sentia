<script setup lang="ts">
// ToolTimeline: the agent "doing things" strip (UIUX spec §1, agent-tools 2026-11-21) —
// a compact vertical timeline above the answer bubble. Live turns show the running
// step with dots; finished turns collapse to a one-line summary (click to expand —
// once expanded by hand it never re-collapses). Failed/denied rows carry the inline
// reason; rows with a result card emit card-view so the parent renders it below.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ToolEvent } from '../useChatStream'

const props = defineProps<{ events: ToolEvent[]; live: boolean }>()

const { t } = useI18n()
const expanded = ref(false)
// Per-row expansion of the kbcli_search stage report (index + pipeline stages).
const stageOpen = ref<Record<number, boolean>>({})

function stagesOf(row: Row): Record<string, any>[] {
  const stages = row.card && row.card.kind === 'kb_search' ? row.card.stages : null
  return Array.isArray(stages) ? stages : []
}

// tool_start rows are superseded by their matching tool_end; the timeline keeps one
// row per call with its final status (running while no end has arrived).
interface Row { name: string; status: 'running' | 'ok' | 'denied'; content?: string; card?: Record<string, any> | null }
const rows = computed<Row[]>(() => {
  const out: Row[] = []
  const idx = new Map<string, Row>()
  for (const ev of props.events) {
    if (ev.type === 'tool_start' && ev.name) {
      const row: Row = { name: ev.name, status: 'running' }
      out.push(row)
      idx.set(ev.name, row)
    } else if (ev.type === 'tool_end' && ev.name) {
      const row = idx.get(ev.name) ?? { name: ev.name, status: 'ok' as const }
      row.status = ev.denied ? 'denied' : 'ok'
      row.content = ev.content
      row.card = ev.card ?? null
      if (!idx.has(ev.name)) out.push(row)
    }
  }
  return out
})

const toolCount = computed(() => rows.value.length)
const pendingConfirm = computed(() => props.events.some((e) => e.type === 'confirmation_request'))
const summaryLabel = computed(() =>
  t('chat.toolsSummary', { n: toolCount.value }) + (pendingConfirm.value ? ` · ${t('chat.toolsPendingConfirm')}` : ''),
)
const collapsed = computed(() => !props.live && !expanded.value)
</script>

<template>
  <div v-if="rows.length" class="text-xs" data-testid="tool-timeline">
    <button
      v-if="collapsed"
      class="btn btn-ghost btn-xs gap-1 text-base-content/60"
      data-testid="tool-timeline-summary"
      @click="expanded = true"
    >{{ summaryLabel }}</button>
    <ul v-else class="timeline timeline-compact timeline-vertical gap-0.5">
      <li v-for="(r, i) in rows" :key="i">
        <div class="timeline-middle">
          <span v-if="r.status === 'running'" class="loading loading-dots loading-xs"></span>
          <span v-else-if="r.status === 'denied'" class="text-error">✕</span>
          <span v-else class="text-success">✓</span>
        </div>
        <div class="timeline-end timeline-box py-1 px-2 bg-base-200/60 border-base-300">
          <span class="font-mono">{{ r.name }}</span>
          <p v-if="r.status === 'denied' && r.content" class="text-error/80 line-clamp-2">{{ r.content }}</p>
          <template v-if="stagesOf(r).length">
            <button
              type="button"
              class="btn btn-ghost btn-xs gap-1 text-base-content/60"
              data-testid="tool-timeline-stages-toggle"
              @click="stageOpen[i] = !stageOpen[i]"
            >{{ t('chat.kbStages') }} ({{ stagesOf(r).length }})</button>
            <div v-if="stageOpen[i]" class="mt-1 space-y-0.5" data-testid="tool-timeline-stages">
              <div class="text-[11px] opacity-60">{{ t('chat.kbStages') }}</div>
              <div class="grid grid-cols-[1fr_1fr_auto] gap-2 text-[11px] font-semibold opacity-60">
                <span>{{ t('chat.kb.stageName') }}</span>
                <span>{{ t('chat.kb.stageStatus') }}</span>
                <span>{{ t('chat.kb.stageDuration') }}</span>
              </div>
              <div
                v-for="(stage, si) in stagesOf(r)" :key="si"
                class="grid grid-cols-[1fr_1fr_auto] gap-2 font-mono text-[11px] opacity-70"
              >
                <span>{{ stage.name }}</span>
                <span>{{ stage.ran || stage.configured || '-' }}
                  <span v-if="stage.error" class="text-error/80"> · {{ stage.error }}</span>
                </span>
                <span>{{ stage.duration_ms != null ? `${stage.duration_ms}ms` : '—' }}</span>
              </div>
            </div>
          </template>
        </div>
      </li>
    </ul>
  </div>
</template>
