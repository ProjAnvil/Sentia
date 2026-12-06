<script setup lang="ts">
// ChatRightPanel: the chat's ONE addressable right-hand panel (evidence ledger or
// policy sub-page — mutually exclusive by Chat.vue's state machine). Replaces the
// daisyUI drawer checkbox hack. Owns the sticky header, the evidence toggle, and
// the focus trap; content arrives through the default slot and inherits the chat
// tokens because the panel lives inside .chat-shell (no body teleport).
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '../Icon.vue'

const props = defineProps<{
  open: boolean
  title: string
  evidenceOn: boolean
  count?: number
}>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'toggle-evidence'): void }>()
const { t } = useI18n()

const panelRef = ref<HTMLElement>()
const closeBtn = ref<HTMLButtonElement>()
let trigger: HTMLElement | null = null

function focusables(): HTMLElement[] {
  const root = panelRef.value
  if (!root) return []
  return Array.from(
    root.querySelectorAll<HTMLElement>(
      'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
    ),
  ).filter((el) => el.getAttribute('aria-hidden') !== 'true')
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    emit('close')
    return
  }
  if (e.key !== 'Tab') return
  const items = focusables()
  if (!items.length) return
  const first = items[0]
  const last = items[items.length - 1]
  if (e.shiftKey && (document.activeElement === first || !rootHasFocus())) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && (document.activeElement === last || !rootHasFocus())) {
    e.preventDefault()
    first.focus()
  }
}
function rootHasFocus(): boolean {
  return !!panelRef.value && panelRef.value.contains(document.activeElement)
}

watch(
  () => props.open,
  async (open) => {
    if (open) {
      trigger = document.activeElement instanceof HTMLElement ? document.activeElement : null
      await nextTick()
      closeBtn.value?.focus()
      document.addEventListener('keydown', onKey, true)
    } else {
      document.removeEventListener('keydown', onKey, true)
      // Closing returns focus to whatever opened the panel (badge, shield, toggle).
      if (trigger?.isConnected) trigger.focus()
      trigger = null
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => document.removeEventListener('keydown', onKey, true))
</script>

<template>
  <aside
    v-if="props.open"
    :id="'chat-right-panel'"
    ref="panelRef"
    class="chat-panel"
    role="complementary"
    :aria-label="props.title"
    data-testid="chat-retrieval-drawer"
  >
    <div class="chat-panel-inner" data-testid="detail-panel">
      <header class="chat-panel-header">
        <h2 class="chat-fs-14 font-semibold truncate flex-1 min-w-0">{{ props.title }}</h2>
        <span v-if="props.count != null" class="badge badge-ghost badge-sm">{{ props.count }}</span>
        <button
          type="button"
          class="chat-icon-btn"
          data-testid="chat-evidence-toggle"
          :aria-label="props.evidenceOn ? t('chat.evidenceToggleOff') : t('chat.evidenceToggleOn')"
          :title="props.evidenceOn ? t('chat.evidenceToggleOff') : t('chat.evidenceToggleOn')"
          :aria-pressed="props.evidenceOn"
          aria-controls="chat-right-panel"
          @click="emit('toggle-evidence')"
        >
          <Icon name="book-open" :size="16" />
          <span class="sr-only">{{ props.evidenceOn ? t('chat.evidenceToggleOn') : t('chat.evidenceToggleOff') }}</span>
        </button>
        <button
          ref="closeBtn"
          type="button"
          class="chat-icon-btn"
          :aria-label="t('common.close')"
          :title="t('common.close')"
          data-testid="detail-panel-close"
          @click="emit('close')"
        ><Icon name="x" :size="16" /></button>
      </header>
      <div class="chat-panel-body" data-testid="detail-panel-body">
        <slot />
      </div>
    </div>
  </aside>
</template>

<style scoped>
.chat-panel-inner { display: flex; flex: 1; flex-direction: column; min-height: 0; }
.chat-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border: 1px solid var(--chat-border);
  border-radius: 8px;
  background: var(--chat-surface);
  color: var(--chat-text-secondary);
  cursor: pointer;
}
.chat-icon-btn:hover { background: var(--chat-surface-hover); color: var(--chat-text); }
.chat-icon-btn[aria-pressed='true'] {
  background: var(--chat-accent-soft);
  border-color: var(--chat-accent);
  color: var(--chat-accent);
}
</style>
