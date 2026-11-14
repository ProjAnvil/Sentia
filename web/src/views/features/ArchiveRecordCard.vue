<script setup lang="ts">
// Delivery-archive record card (knowledge-archive spec §5.2/§5.4): purely presentational, the
// whole card is clickable and emits open(record). Badge copy and class all come from the
// ui/labels.ts single source (spec §5.2: type badge + truncated title + index badge on the
// right; created_at muted in font-mono on the second line). The index badge's two states
// flip via indexedBadge(indexed_at): when indexed the title hovers the indexed-at time;
// pending (warning = not finished, not a fault) has no title.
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
