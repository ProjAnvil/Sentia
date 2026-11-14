<script setup lang="ts">
// Delivery-archive tab (knowledge-archive spec §5.1/§5.3/§5.4): the component fetches on its
// own in onMounted and refetches when featureId changes (filter reset). State machine
// loading/empty/error/ready; the list comes back from the server in created_at DESC order
// (§5.1 ruling), the frontend no longer sorts. Chip filtering is purely client-side; card
// clicks emit open(record) upward, the detail modal is wired in by T8. Requests go through
// api/featureRecords (_silent: failures render as this component's alert + retry and skip
// the unified toast, spec §5.3).
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import { listFeatureRecords } from '../../api/featureRecords'
import type { FeatureRecord, RecordSourceType } from './types'
import ArchiveRecordCard from './ArchiveRecordCard.vue'

const props = defineProps<{ featureId: number | string }>()
const emit = defineEmits<{ open: [record: FeatureRecord] }>()
const { t } = useI18n()

type FilterKey = 'all' | RecordSourceType
const FILTERS: { key: FilterKey; i18nKey: string }[] = [
  { key: 'all', i18nKey: 'features.archive.filterAll' },
  { key: 'frozen_spec', i18nKey: 'features.archive.filterSpec' },
  { key: 'release_pkg', i18nKey: 'features.archive.filterRelease' },
]

const records = ref<FeatureRecord[]>([])
const status = ref<'loading' | 'ready' | 'error'>('loading')
const errorMsg = ref('')
const filter = ref<FilterKey>('all')

const filtered = computed(() =>
  filter.value === 'all' ? records.value : records.value.filter((r) => r.source_type === filter.value),
)

async function load() {
  status.value = 'loading'
  try {
    const resp = await listFeatureRecords(props.featureId)
    records.value = resp.data?.records ?? []
    status.value = 'ready'
  } catch (e) {
    errorMsg.value = errMsg(e)
    status.value = 'error'
  }
}

onMounted(load)
// feature switch: refetch and reset the filter to "all", so a leftover filter does not make a fresh archive start as an empty list
watch(
  () => props.featureId,
  () => {
    filter.value = 'all'
    load()
  },
)
</script>

<template>
  <div data-testid="archive-tab" class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="join">
        <button
          v-for="opt in FILTERS"
          :key="opt.key"
          type="button"
          class="btn btn-xs join-item"
          :class="{ 'btn-active': filter === opt.key }"
          :data-testid="`archive-filter-${opt.key}`"
          :aria-pressed="filter === opt.key"
          @click="filter = opt.key"
        >{{ t(opt.i18nKey) }}</button>
      </div>
      <p class="text-xs text-base-content/60">{{ t('features.archive.subtitle') }}</p>
    </div>

    <!-- Loading: skeleton ×3 (card-shaped); rendered synchronously on tab mount, skeleton within 100ms (§5.3) -->
    <div v-if="status === 'loading'" data-testid="archive-skeleton" class="flex flex-col gap-2" aria-hidden="true">
      <div v-for="i in 3" :key="i" class="skeleton h-16 rounded-lg border border-base-300"></div>
    </div>

    <!-- Failure: in-place alert + retry (_silent skips the unified toast, §5.3) -->
    <div v-else-if="status === 'error'" data-testid="archive-error" role="alert" class="alert alert-error py-2">
      <span class="text-sm">{{ t('features.archive.loadError', { msg: errorMsg }) }}</span>
      <button data-testid="archive-retry" type="button" class="btn btn-xs" @click="load">{{ t('features.archive.retry') }}</button>
    </div>

    <!-- Empty: truly no records shows the auto-archive hint; filtered-to-empty shows the main line only (matching the PresetProvision empty style) -->
    <div
      v-else-if="!filtered.length"
      :data-testid="records.length ? 'archive-filtered-empty' : 'archive-empty'"
      class="border border-dashed border-base-300 rounded py-8 text-center text-sm text-base-content/50"
    >
      <p>{{ t('features.archive.empty') }}</p>
      <p v-if="!records.length" class="mt-1 text-xs">{{ t('features.archive.emptyHint') }}</p>
    </div>

    <!-- ready: DESC order is the server's guarantee, render in order as a single timeline (§5.1); card open forwarded upward (T8 modal) -->
    <TransitionGroup v-else tag="div" name="archive-filter" class="flex flex-col gap-2">
      <ArchiveRecordCard v-for="r in filtered" :key="r.id" :record="r" @open="emit('open', $event)" />
    </TransitionGroup>
  </div>
</template>

<style scoped>
/* chip filter fades in/out with 150ms ease-out (spec §5.3, CSS is enough) */
.archive-filter-enter-active,
.archive-filter-leave-active {
  transition: opacity 150ms ease-out;
}
.archive-filter-enter-from,
.archive-filter-leave-to {
  opacity: 0;
}
</style>
