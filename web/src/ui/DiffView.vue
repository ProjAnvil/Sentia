<template>
  <!-- Line-level diff rendering (P1-3 §A2): oldNo | newNo | text; monospace, scrollable, long CJK lines wrap -->
  <p v-if="!lines.length" class="text-sm text-base-content/40 py-6 text-center">{{ emptyText ?? t('common.diffEmpty') }}</p>
  <div
    v-else
    class="max-h-[28rem] overflow-auto rounded border border-base-200 bg-base-100 font-mono text-xs leading-5"
  >
    <div
      v-for="(l, i) in lines"
      :key="i"
      class="flex items-start transition-colors duration-150 hover:bg-base-200/50"
      :class="rowClass(l)"
    >
      <span class="w-10 shrink-0 text-right pr-2 select-none text-base-content/30">{{ l.oldNo ?? '' }}</span>
      <span class="w-10 shrink-0 text-right pr-2 select-none text-base-content/30 border-l border-base-200/70">{{ l.newNo ?? '' }}</span>
      <span class="w-9 shrink-0 text-center select-none" aria-hidden="true">{{ l.type === 'add' ? '+' : l.type === 'del' ? '−' : '' }}</span>
      <span class="flex-1 min-w-0 pr-2 whitespace-pre-wrap break-all">{{ l.text }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { DiffLine } from './diff'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

// no emptyText default: the template falls back to t('common.diffEmpty') so a locale switch stays live
defineProps<{ lines: DiffLine[]; emptyText?: string }>()

// Line coloring (§0.4): added bg-success/10 text-success, removed bg-error/10 text-error, context default
function rowClass(l: DiffLine): string {
  if (l.type === 'add') return 'bg-success/10 text-success'
  if (l.type === 'del') return 'bg-error/10 text-error'
  return ''
}
</script>
