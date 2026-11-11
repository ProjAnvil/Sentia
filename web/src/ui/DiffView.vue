<template>
  <!-- 行级 diff 渲染（P1-3 §A2）：oldNo | newNo | 文本；等宽、可滚动、中文长行换行 -->
  <p v-if="!lines.length" class="text-sm text-base-content/40 py-6 text-center">{{ emptyText }}</p>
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

withDefaults(defineProps<{ lines: DiffLine[]; emptyText?: string }>(), { emptyText: '两个版本内容相同' })

// 行着色（§0.4）：新增 bg-success/10 text-success、删除 bg-error/10 text-error、上下文默认
function rowClass(l: DiffLine): string {
  if (l.type === 'add') return 'bg-success/10 text-success'
  if (l.type === 'del') return 'bg-error/10 text-error'
  return ''
}
</script>
