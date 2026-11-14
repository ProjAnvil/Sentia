<script setup lang="ts">
// 交付档案记录卡片（knowledge-archive spec §5.2/§5.4）：纯展示，整卡可点 emit open(record)。
// 徽标文案与 class 全走 ui/labels.ts 单源（spec §5.2：类型徽标 + title truncate + 索引徽标右置；
// created_at 第二行 font-mono 弱化）。索引徽标两态由 indexedBadge(indexed_at) 翻转，
// 已入索引时 title 悬浮展示入索引时间；待索引（warning=未完成，非故障）无 title。
import { computed } from 'vue'
import type { FeatureRecord } from './types'
import { indexedBadge, recordTypeBadgeClass, recordTypeName } from '../../ui/labels'

const props = defineProps<{ record: FeatureRecord }>()
const emit = defineEmits<{ open: [record: FeatureRecord] }>()

const indexed = computed(() => indexedBadge(props.record.indexed_at))
</script>

<template>
  <button
    type="button"
    class="block w-full rounded-lg border border-base-300 bg-base-100 p-3 text-left cursor-pointer hover:bg-base-200/60 transition-colors duration-100 active:scale-[0.995]"
    :data-testid="`archive-record-${record.id}`"
    @click="emit('open', record)"
  >
    <div class="flex items-center gap-2">
      <span class="badge shrink-0" :class="recordTypeBadgeClass(record.source_type)">{{ recordTypeName(record.source_type) }}</span>
      <span class="min-w-0 flex-1 truncate font-medium">{{ record.title }}</span>
      <span class="badge shrink-0" :class="indexed.cls" :title="record.indexed_at || undefined">{{ indexed.name }}</span>
    </div>
    <div class="mt-1 font-mono text-xs text-base-content/50">{{ record.created_at }}</div>
  </button>
</template>
