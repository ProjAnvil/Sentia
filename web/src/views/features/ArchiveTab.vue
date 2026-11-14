<script setup lang="ts">
// 交付档案 tab（knowledge-archive spec §5.1/§5.3/§5.4）：组件自治拉取 onMounted，featureId
// 变化重拉（过滤复位）。状态机 loading/empty/error/ready；列表由服务端按 created_at 倒序
// 返回（§5.1 裁定），前端不再排序。chips 过滤纯客户端；卡片点击向上 emit open(record)，
// 详情 modal 由 T8 接入。请求走 api/featureRecords（_silent：失败由本组件 alert+重试呈现，
// 不吃统一 toast，spec §5.3）。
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
// feature 切换：重拉并把过滤复位为「全部」，避免残留筛选让新档案一进来就是空列表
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

    <!-- 加载：skeleton ×3（卡片形状）；tab 挂载即同步渲染，100ms 内出骨架（§5.3） -->
    <div v-if="status === 'loading'" data-testid="archive-skeleton" class="flex flex-col gap-2" aria-hidden="true">
      <div v-for="i in 3" :key="i" class="skeleton h-16 rounded-lg border border-base-300"></div>
    </div>

    <!-- 失败：原位 alert + 重试（_silent 不走统一 toast，§5.3） -->
    <div v-else-if="status === 'error'" data-testid="archive-error" role="alert" class="alert alert-error py-2">
      <span class="text-sm">{{ t('features.archive.loadError', { msg: errorMsg }) }}</span>
      <button data-testid="archive-retry" type="button" class="btn btn-xs" @click="load">{{ t('features.archive.retry') }}</button>
    </div>

    <!-- 空：真无记录带自动归档 hint；仅过滤后为空只出主文案（对齐 PresetProvision 空态样式） -->
    <div
      v-else-if="!filtered.length"
      :data-testid="records.length ? 'archive-filtered-empty' : 'archive-empty'"
      class="border border-dashed border-base-300 rounded py-8 text-center text-sm text-base-content/50"
    >
      <p>{{ t('features.archive.empty') }}</p>
      <p v-if="!records.length" class="mt-1 text-xs">{{ t('features.archive.emptyHint') }}</p>
    </div>

    <!-- ready：倒序由服务端保证，按序渲染单一时间轴（§5.1）；卡片 open 向上转发（T8 modal） -->
    <TransitionGroup v-else tag="div" name="archive-filter" class="flex flex-col gap-2">
      <ArchiveRecordCard v-for="r in filtered" :key="r.id" :record="r" @open="emit('open', $event)" />
    </TransitionGroup>
  </div>
</template>

<style scoped>
/* chip 过滤 150ms ease-out 淡入淡出（spec §5.3，CSS 即可） */
.archive-filter-enter-active,
.archive-filter-leave-active {
  transition: opacity 150ms ease-out;
}
.archive-filter-enter-from,
.archive-filter-leave-to {
  opacity: 0;
}
</style>
