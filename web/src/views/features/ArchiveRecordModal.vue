<script setup lang="ts">
// 交付档案记录详情 modal（knowledge-archive spec §5.3/§5.4）：首开懒拉全文 getFeatureRecord，
// 按 recordId 缓存（重复开走缓存不重复请求）；featureId 变化即清缓存——同 id 记录在新 feature
// 下重新拉取（§5.3 裁定）。失败留在 modal 内（alert-error + 重试，不自动关，不弹统一 toast），
// Esc/backdrop/关闭按钮全部经 AppModal 汇聚为 emit close，由父组件翻转 open。徽标文案与
// class 走 ui/labels.ts 单源（同 ArchiveRecordCard）；meta 行先渲染列表投影（record prop），
// 详情返回后以 detail 为准（indexed_at 可能已更新）。
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import { getFeatureRecord } from '../../api/featureRecords'
import type { FeatureRecord, FeatureRecordDetail } from './types'
import AppModal from '../../ui/AppModal.vue'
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
// recordId → 详情缓存：失败不落缓存（重试自然重拉），命中即免请求
const cache = new Map<string, FeatureRecordDetail>()

// 展示源：详情已到用详情，未到用列表投影（meta 行即刻可见，不白屏）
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
  // 清掉上一条记录的残留正文，加载态只属于当前记录
  detail.value = null
  status.value = 'loading'
  try {
    const resp = await getFeatureRecord(props.featureId, rec.id)
    cache.set(String(rec.id), resp.data)
    detail.value = resp.data
    status.value = 'ready'
  } catch (e) {
    errorMsg.value = errMsg(e)
    status.value = 'error' // modal 保持打开：原位重试，不自动 close（§5.3）
  }
}

// feature 切换：旧 feature 的缓存记录全部失效（记录归属 feature，§5.3）
watch(
  () => props.featureId,
  () => cache.clear(),
)
// 每次打开（或打开状态下换记录）落到正确详情：命中缓存或发起懒加载
watch(
  () => [props.open, props.record?.id] as const,
  ([open]) => {
    if (open) load()
  },
)
</script>

<template>
  <AppModal :open="open" :title="record?.title ?? ''" max-w="max-w-3xl" @close="emit('close')">
    <!-- 加载：spinner + detailLoading 文案 -->
    <div
      v-if="status === 'loading'"
      data-testid="archive-detail-loading"
      class="py-10 text-center text-sm text-base-content/60"
    >
      <span class="loading loading-spinner loading-md"></span>
      <p class="mt-2">{{ t('features.archive.detailLoading') }}</p>
    </div>

    <!-- 失败：alert + 重试（_silent 请求不走统一 toast，modal 不自动关） -->
    <div v-else-if="status === 'error'" data-testid="archive-detail-error" role="alert" class="alert alert-error py-2">
      <span class="text-sm">{{ t('features.archive.detailError', { msg: errorMsg }) }}</span>
      <button data-testid="archive-detail-retry" type="button" class="btn btn-xs" @click="load">
        {{ t('features.archive.retry') }}
      </button>
    </div>

    <template v-else>
      <!-- meta 行：类型徽标 + created_at + 索引徽标（已入索引时 title 悬浮展示入索引时间） -->
      <div v-if="active" data-testid="archive-record-meta" class="mb-2 flex flex-wrap items-center gap-2">
        <span class="badge badge-sm shrink-0" :class="recordTypeBadgeClass(active.source_type)">
          {{ recordTypeName(active.source_type) }}
        </span>
        <span class="font-mono text-xs text-base-content/60">{{ active.created_at }}</span>
        <span class="badge badge-sm shrink-0" :class="indexed.cls" :title="active.indexed_at || undefined">{{ indexed.name }}</span>
      </div>
      <!-- 归档全文：只读 pre，70vh 内滚动 -->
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
