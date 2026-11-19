<script setup lang="ts">
// Delivery-archive record detail modal (knowledge-archive spec §5.3/§5.4): the full text is
// lazily fetched via getFeatureRecord on first open and cached by recordId (reopens hit the
// cache without a repeat request); a featureId change clears the cache — the same id record
// under a new feature is fetched again (§5.3 ruling). Failures stay inside the modal
// (alert-error + retry, no auto-close, no unified toast); Esc/backdrop/close button all
// funnel through AppModal into the close emit and the parent flips open. Badge copy and
// class come from the ui/labels.ts single source (same as ArchiveRecordCard); the meta row
// first renders the list projection (record prop), then defers to detail once it arrives
// (indexed_at may have been updated).
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import { getFeatureRecord } from '../../api/featureRecords'
import type { FeatureRecord, FeatureRecordDetail } from './types'
import AppModal from '../../ui/AppModal.vue'
import StatusBadge from '../../ui/StatusBadge.vue'
import { indexedBadge, recordTypeBadgeClass, recordTypeName } from '../../ui/labels'

const props = defineProps<{
  open: boolean
  featureId: number | string
  record: FeatureRecord | null
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

const detail = ref<FeatureRecordDetail | null>(null)
const status = ref<'loading' | 'ready' | 'error'>('loading')
const errorMsg = ref('')
// recordId → detail cache: failures are not cached (a retry refetches naturally), a hit skips the request
const cache = new Map<string, FeatureRecordDetail>()

// Display source: use detail once it arrives, otherwise the list projection (meta row visible immediately, no blank)
const active = computed(() => detail.value ?? props.record)
const indexed = computed(() => indexedBadge(active.value?.indexed_at))

async function load() {
  const rec = props.record
  if (!rec) return
  const hit = cache.get(String(rec.id))
  if (hit) {
    detail.value = hit
    status.value = 'ready'
    return
  }
  // Drop the previous record's leftover body; the loading state belongs to the current record only
  detail.value = null
  status.value = 'loading'
  try {
    const resp = await getFeatureRecord(props.featureId, rec.id)
    cache.set(String(rec.id), resp.data)
    detail.value = resp.data
    status.value = 'ready'
  } catch (e) {
    errorMsg.value = errMsg(e)
    status.value = 'error' // keep the modal open: in-place retry, no auto-close (§5.3)
  }
}

// feature switch: all cached records of the old feature are invalidated (records belong to their feature, §5.3)
watch(
  () => props.featureId,
  () => cache.clear(),
)
// Every open (or record switch while open) lands on the right detail: cache hit or lazy fetch
watch(
  () => [props.open, props.record?.id] as const,
  ([open]) => {
    if (open) load()
  },
)
</script>

<template>
  <AppModal :open="open" :title="record?.title ?? ''" max-w="max-w-3xl" @close="emit('close')">
    <!-- Loading: spinner + detailLoading copy -->
    <div
      v-if="status === 'loading'"
      data-testid="archive-detail-loading"
      class="py-10 text-center text-sm text-base-content/60"
    >
      <span class="loading loading-spinner loading-md"></span>
      <p class="mt-2">{{ t('features.archive.detailLoading') }}</p>
    </div>

    <!-- Failure: alert + retry (the _silent request skips the unified toast; the modal stays open) -->
    <div v-else-if="status === 'error'" data-testid="archive-detail-error" role="alert" class="alert alert-error py-2">
      <span class="text-sm">{{ t('features.archive.detailError', { msg: errorMsg }) }}</span>
      <button data-testid="archive-detail-retry" type="button" class="btn btn-xs" @click="load">
        {{ t('features.archive.retry') }}
      </button>
    </div>

    <template v-else>
      <!-- Meta row: type badge + created_at + index badge (when indexed, the title hovers the indexed-at time) -->
      <div v-if="active" data-testid="archive-record-meta" class="mb-2 flex flex-wrap items-center gap-2">
        <StatusBadge size="sm" class="shrink-0" :name="recordTypeName(active.source_type)" :cls="recordTypeBadgeClass(active.source_type)" />
        <span class="font-mono text-xs text-base-content/60">{{ active.created_at }}</span>
        <StatusBadge size="sm" class="shrink-0" :name="indexed.name" :cls="indexed.cls" :title="active.indexed_at || undefined" />
      </div>
      <!-- Archive full text: read-only pre, scrolls within 70vh -->
      <pre
        data-testid="archive-record-content"
        class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[70vh] overflow-auto"
      >{{ detail?.content }}</pre>
    </template>

    <div class="modal-action">
      <button data-testid="archive-detail-close" type="button" class="btn" @click="emit('close')">{{ t('fd.close') }}</button>
    </div>
  </AppModal>
</template>
