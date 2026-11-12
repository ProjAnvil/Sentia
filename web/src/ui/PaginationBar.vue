<template>
  <!-- With total===0 the whole bar is not rendered; with a single page only the summary text renders, no buttons -->
  <div v-if="total > 0" class="flex flex-wrap items-center justify-between gap-2 mt-3">
    <nav v-if="totalPages > 1" :aria-label="t('pager.aria')" class="join">
      <button
        class="join-item btn btn-sm"
        :disabled="page <= 1"
        :aria-label="t('pager.prev')"
        @click="$emit('update:page', page - 1)"
      >«</button>
      <template v-for="(p, i) in pages" :key="`${p}-${i}`">
        <span v-if="p === '…'" class="join-item btn btn-sm btn-disabled">…</span>
        <button
          v-else
          class="join-item btn btn-sm"
          :class="p === page ? 'btn-primary' : ''"
          :aria-current="p === page ? 'page' : undefined"
          @click="$emit('update:page', p)"
        >{{ p }}</button>
      </template>
      <button
        class="join-item btn btn-sm"
        :disabled="page >= totalPages"
        :aria-label="t('pager.next')"
        @click="$emit('update:page', page + 1)"
      >»</button>
    </nav>
    <div v-else></div>
    <div class="flex items-center gap-2">
      <span class="text-xs text-base-content/60">{{ t('pager.summary', { first, last, total }) }}</span>
      <select
        class="select select-bordered select-xs"
        :value="pageSize"
        :aria-label="t('pager.sizeAria')"
        @change="onSizeChange"
      >
        <option v-for="s in sizes" :key="s" :value="s">{{ t('pager.perPage', { n: s }) }}</option>
      </select>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = withDefaults(
  defineProps<{
    total: number
    page: number
    pageSize: number
    sizes?: number[]
  }>(),
  { sizes: () => [20, 50] },
)

const emit = defineEmits<{ 'update:page': [n: number]; 'update:pageSize': [n: number] }>()

const totalPages = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))
const first = computed(() => (props.page - 1) * props.pageSize + 1)
const last = computed(() => Math.min(props.total, props.page * props.pageSize))

// Beyond 7 pages, collapse to 1 … 4 [5] 6 … 20
const pages = computed<(number | '…')[]>(() => {
  const tp = totalPages.value
  if (tp <= 7) return Array.from({ length: tp }, (_, i) => i + 1)
  const cur = props.page
  const out: (number | '…')[] = [1]
  const from = Math.max(2, cur - 1)
  const to = Math.min(tp - 1, cur + 1)
  if (from > 2) out.push('…')
  for (let i = from; i <= to; i++) out.push(i)
  if (to < tp - 1) out.push('…')
  out.push(tp)
  return out
})

function onSizeChange(e: Event) {
  emit('update:pageSize', Number((e.target as HTMLSelectElement).value))
}
</script>
