<script setup lang="ts">
// ToolTimeline: the agent "doing things" strip (UIUX spec §1, agent-tools 2026-11-21) —
// a compact vertical timeline above the answer bubble. Three user-selected densities:
// compact (summary only) / balanced (default: summary + running/failed/denied rows) /
//Detailed (every step with its stage report). A live turn (or any running step) pins
// the strip open: the timeline cannot be downgraded until the turn finishes, then the
// user's saved choice is restored. Everything derives from the existing ToolEvent
// stream — no new SSE event name is introduced.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '../Icon.vue'
import type { ToolEvent } from '../useChatStream'

const props = defineProps<{ events: ToolEvent[]; live: boolean }>()

const { t } = useI18n()
type Density = 'compact' | 'balanced' | 'detailed'
const densities: Density[] = ['compact', 'balanced', 'detailed']
const userDensity = ref<Density>('balanced')
const manualExpanded = ref(false)
// Per-row expansion of the kbcli_search stage report (index + pipeline stages).
const stageOpen = ref<Record<number, boolean>>({})

function stagesOf(row: Row): Record<string, any>[] {
  const stages = row.card && row.card.kind === 'kb_search' ? row.card.stages : null
  return Array.isArray(stages) ? stages : []
}

// tool_start rows are superseded by their matching tool_end; the timeline keeps one
// row per call with its final status (running while no end has arrived).
interface Row {
  id: number
  name: string
  status: 'running' | 'ok' | 'failed' | 'denied'
  content?: string
  card?: Record<string, any> | null
}
const FAILURE_RE = /^\s*(?:error|failed|failure|permission_denied|denied)\b/i
const rows = computed<Row[]>(() => {
  const out: Row[] = []
  // Calls are keyed by invocation, not tool name: one turn can legitimately run
  // kbcli_search twice, and a name-only index leaves the first row stuck in
  // "running" while both ends are applied to the last row.
  const pending = new Map<string, Row[]>()
  let nextID = 0
  for (const ev of props.events) {
    if (ev.type === 'tool_start' && ev.name) {
      const row: Row = { id: ++nextID, name: ev.name, status: 'running' }
      out.push(row)
      const queue = pending.get(ev.name) ?? []
      queue.push(row)
      pending.set(ev.name, queue)
    } else if (ev.type === 'tool_end' && ev.name) {
      const queue = pending.get(ev.name)
      const match = queue && queue.length ? queue.shift()! : null
      const row = match ?? { id: ++nextID, name: ev.name, status: 'ok' as const }
      row.status = ev.denied ? 'denied' : FAILURE_RE.test(ev.content || '') ? 'failed' : 'ok'
      row.content = ev.content
      row.card = ev.card ?? null
      if (!match) out.push(row)
    }
  }
  return out
})

const toolCount = computed(() => rows.value.length)
const pendingConfirm = computed(() => props.events.some((e) => e.type === 'confirmation_request'))
const summaryLabel = computed(() =>
  t('chat.toolsSummary', { n: toolCount.value }) + (pendingConfirm.value ? ` · ${t('chat.toolsPendingConfirm')}` : ''),
)
const hasRunning = computed(() => rows.value.some((r) => r.status === 'running'))
// A streaming turn pins the strip at full detail; the saved choice comes back on done.
const pinned = computed(() => props.live || hasRunning.value)
const density = computed(() => (pinned.value ? 'detailed' : userDensity.value))
const densityLabel = computed(() => t(`chat.density${density.value[0].toUpperCase()}${density.value.slice(1)}`))
const important = (r: Row) => r.status === 'running' || r.status === 'failed' || r.status === 'denied'
const visibleRows = computed<Row[]>(() => {
  if (density.value === 'detailed' || manualExpanded.value) return rows.value
  if (density.value === 'compact') return []
  return rows.value.filter(important)
})
const showSummary = computed(() => density.value !== 'detailed' && !manualExpanded.value)
// A user-selected Detailed density opens stage reports up front. The live-forced
// pin keeps the historic toggle-first behaviour (a streaming turn must not spam
// half-finished stage reports).
const stagesOpenByDefault = computed(() => userDensity.value === 'detailed' && !pinned.value)
const stageVisible = (i: number) => stageOpen.value[i] ?? stagesOpenByDefault.value
const stateLabel = (status: Row['status']) =>
  t(`chat.toolState${status[0].toUpperCase()}${status.slice(1)}`)

function cycleDensity() {
  if (pinned.value) return
  const next = (densities.indexOf(userDensity.value) + 1) % densities.length
  userDensity.value = densities[next]
  manualExpanded.value = false
}
</script>

<template>
  <div v-if="rows.length" class="chat-tool-timeline text-xs" data-testid="tool-timeline">
    <div class="flex items-center gap-1 flex-wrap">
      <button
        v-if="showSummary"
        class="chat-tool-summary chat-muted"
        data-testid="tool-timeline-summary"
        @click="manualExpanded = true"
      >{{ summaryLabel }}</button>
      <button
        class="chat-density-btn chat-subtle"
        type="button"
        data-testid="tool-density"
        :aria-label="t('chat.densityLabel')"
        :title="pinned ? t('chat.toolStateRunning') : t('chat.densityLabel')"
        :disabled="pinned"
        :aria-disabled="pinned"
        @click="cycleDensity"
      >{{ densityLabel }}</button>
    </div>
    <ul v-if="visibleRows.length" class="chat-tool-list">
      <li v-for="(r, i) in visibleRows" :key="`${r.name}-${i}`" class="chat-tool-row">
        <span class="chat-tool-status" :class="`chat-tool-status-${r.status}`">
          <span v-if="r.status === 'running'" class="loading loading-dots loading-xs"></span>
          <Icon v-else-if="r.status === 'ok'" name="check" :size="13" />
          <Icon v-else name="x" :size="13" />
          <span class="sr-only">{{ stateLabel(r.status) }}</span>
        </span>
        <div class="chat-tool-detail">
          <span class="font-mono">{{ r.name }}</span>
          <p v-if="r.status === 'failed' || r.status === 'denied'" class="chat-tool-error">{{ r.content }}</p>
          <p v-else-if="r.content && density === 'detailed'" class="chat-muted line-clamp-2">{{ r.content }}</p>
          <template v-if="stagesOf(r).length">
            <button
              type="button"
              class="chat-tool-summary chat-muted"
              data-testid="tool-timeline-stages-toggle"
              @click="stageOpen[i] = !stageVisible(i)"
            >{{ t('chat.kbStages') }} ({{ stagesOf(r).length }})</button>
            <div v-if="stageVisible(i)" class="chat-stages" data-testid="tool-timeline-stages">
              <div class="chat-fs-11 chat-subtle">{{ t('chat.kbStages') }}</div>
              <div class="chat-fs-11 chat-muted chat-stage-grid">
                <span>{{ t('chat.kb.stageName') }}</span>
                <span>{{ t('chat.kb.stageStatus') }}</span>
                <span>{{ t('chat.kb.stageDuration') }}</span>
              </div>
              <div
                v-for="(stage, si) in stagesOf(r)" :key="si"
                class="chat-fs-11 chat-stage-grid font-mono"
              >
                <span>{{ stage.name }}</span>
                <span>{{ stage.ran || stage.configured || '-' }}
                  <span v-if="stage.error" class="chat-tool-error"> · {{ stage.error }}</span>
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

<style scoped>
.chat-tool-timeline { margin-bottom: 4px; }
.chat-tool-summary,
.chat-density-btn {
  border: 0;
  background: transparent;
  font: inherit;
  cursor: pointer;
  padding: 0 6px;
  border-radius: 999px;
}
.chat-tool-summary:hover,
.chat-density-btn:hover:not(:disabled) { background: var(--chat-surface-hover); color: var(--chat-text); }
.chat-density-btn:disabled { cursor: default; opacity: .7; }
.chat-tool-list { display: flex; flex-direction: column; gap: 4px; }
.chat-tool-row { display: flex; align-items: flex-start; gap: 8px; }
.chat-tool-status { display: inline-flex; align-items: center; min-width: 16px; padding-top: 2px; }
.chat-tool-status-ok { color: var(--chat-success); }
.chat-tool-status-failed,
.chat-tool-status-denied { color: var(--chat-danger); }
.chat-tool-status-running { color: var(--chat-accent); }
.chat-tool-detail {
  flex: 1;
  min-width: 0;
  border: 1px solid var(--chat-border);
  border-radius: 8px;
  background: var(--chat-surface-sunken);
  padding: 4px 8px;
}
.chat-tool-error { color: var(--chat-danger); }
.chat-stages { margin-top: 4px; }
.chat-stage-grid { display: grid; grid-template-columns: 1fr 1fr auto; gap: 8px; }
</style>
