<script setup lang="ts">
// ChatCitationList: one renderer for the merged citation ledger, used by both
// evidence states (ON = knowledge-base ledger, OFF = the citations tab). The host
// owns the single merged array; this component only draws it, so row numbers and
// identities never flicker when the toggle flips.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { citationKey, type StreamCitation } from '../useChatStream'
import { cachedEntityKeyOf } from '../entityKeys'
import Icon from '../Icon.vue'

const props = withDefaults(
  defineProps<{
    citations: StreamCitation[]
    loading?: boolean
    emptyText?: string
    highlight?: number | null
  }>(),
  { loading: false, emptyText: '', highlight: null },
)
const emit = defineEmits<{
  (e: 'open-source', citation: StreamCitation): void
  (e: 'jump', citation: StreamCitation): void
}>()
const { t } = useI18n()

const isKBCitation = (c: StreamCitation) => typeof c.kb === 'string' && !!c.kb
function lineRange(c: StreamCitation): { from: number; to: number } | null {
  const m = /^(\d+)(?:-(\d+))?$/.exec(String(c.lines || '').trim())
  if (!m) return null
  return { from: Number(m[1]), to: Number(m[2] || m[1]) }
}
// Ledger numbers come from the engine payload, never from the array position.
const numberAt = (c: StreamCitation, i: number) => c.number ?? i + 1
const keys = computed(() => props.citations.map((c, i) => `${citationKey(c)}#${numberAt(c, i)}`))
function citeLabel(c: StreamCitation): string {
  return cachedEntityKeyOf(c.entity_type, c.entity_id) || `#${c.entity_id}`
}
</script>

<template>
  <div class="chat-cite-list">
    <p v-if="props.loading" class="chat-fs-13 chat-muted py-4 flex items-center gap-2 justify-center">
      <span class="loading loading-dots loading-sm" aria-hidden="true"></span>{{ t('chat.citationsLoading') }}
    </p>
    <p v-else-if="!props.citations.length" class="chat-fs-13 chat-muted py-4 text-center">
      {{ props.emptyText || t('chat.citationsEmpty') }}
    </p>
    <div v-for="(c, j) in props.citations" :key="keys[j]" data-testid="citation-item" class="chat-cite-item">
      <details
        class="chat-evidence-row collapse collapse-arrow"
        :data-testid="`chat-evidence-row-${numberAt(c, j)}`"
        :aria-current="props.highlight === numberAt(c, j) ? 'true' : undefined"
        :open="props.highlight === numberAt(c, j) ? true : undefined"
      >
        <summary class="collapse-title chat-fs-13 font-medium py-2 min-h-0">
          <span class="font-mono chat-muted">[{{ numberAt(c, j) }}]</span> {{ c.title || c.path }}
          <span class="badge badge-outline badge-xs ml-1">{{ c.entity_type || c.kb }}</span>
        </summary>
        <div v-if="isKBCitation(c)" class="collapse-content chat-fs-12">
          <p data-testid="chat-kb-evidence">
            <span class="chat-muted">{{ t('chat.kb.evidenceKb') }}：</span><span class="font-mono">{{ c.kb }}</span>
          </p>
          <p>
            <span class="chat-muted">{{ t('chat.kb.evidencePath') }}：</span><span class="font-mono break-all">{{ c.path }}</span>
          </p>
          <p v-if="lineRange(c)">{{ t('chat.kb.evidenceLines', { from: lineRange(c)!.from, to: lineRange(c)!.to }) }}</p>
          <p class="whitespace-pre-wrap line-clamp-6 chat-muted">{{ c.excerpt }}</p>
          <button class="chat-link-btn mt-1" data-testid="chat-kb-evidence-open" @click="emit('open-source', c)">
            <Icon name="book-open" :size="13" />{{ t('chat.kb.openSource') }}
          </button>
        </div>
        <div v-else class="collapse-content chat-fs-12">
          <p class="whitespace-pre-wrap line-clamp-6 chat-muted">{{ c.excerpt }}</p>
          <button class="chat-link-btn mt-1" @click="emit('jump', c)">
            {{ t('chat.viewCitation') }} <span class="font-mono">{{ citeLabel(c) }}</span>
          </button>
        </div>
      </details>
    </div>
  </div>
</template>

<style scoped>
.chat-cite-list { display: flex; flex-direction: column; gap: 8px; padding: 8px; }
.chat-cite-item { border-radius: 8px; }
.chat-link-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: 0;
  background: transparent;
  color: var(--chat-accent);
  font: inherit;
  cursor: pointer;
  padding: 4px 0;
}
.chat-link-btn:hover { color: var(--chat-accent-hover); }
</style>
