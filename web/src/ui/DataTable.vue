<template>
  <div>
    <!-- 表格级三态：首载骨架 / 错误重试 / 不存在 -->
    <PageSkeleton v-if="loading" variant="table" :count="6" />
    <ErrorState v-else-if="error" :error="error" title="列表加载失败" @retry="$emit('retry')" />
    <NotFoundState v-else-if="notFound" title="找不到该内容" desc="内容可能已被删除，或链接不正确。" />

    <template v-else>
      <!-- 搜索行（searchable 开启时渲染；右侧为工具扩展位） -->
      <div v-if="searchable || $slots.toolbar" class="flex flex-wrap items-center gap-2 mb-3">
        <div v-if="searchable" class="join">
          <input
            v-model.trim="kw"
            class="input input-bordered input-sm join-item w-64"
            :placeholder="searchPlaceholder"
            type="search"
          />
          <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
            <span class="loading loading-spinner loading-xs"></span>
          </span>
        </div>
        <div class="ml-auto"><slot name="toolbar"></slot></div>
      </div>

      <div class="card bg-base-100 shadow-sm">
        <!-- 横向滚动内置于卡内（列多/窄屏时表内滚动），页面不再自包 overflow-x-auto -->
        <div class="overflow-x-auto">
          <table class="table table-zebra" :class="size === 'sm' ? 'table-sm' : ''">
            <thead>
              <tr><slot name="columns"></slot></tr>
            </thead>
            <tbody ref="tbodyEl">
              <template v-for="(row, i) in pageRows" :key="row.id ?? i">
                <slot name="row" :row="row" :index="firstIndex + i" :highlighted="row.id === flashId"></slot>
              </template>
              <tr v-if="!pageRows.length">
                <td :colspan="columns" class="text-center text-base-content/40 py-8">
                  <slot
                    name="empty"
                    :keyword="kw"
                    :source-total="rows.length"
                    :filtered-total="displayRows.length"
                  >{{ emptyText }}</slot>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <PaginationBar
        v-if="paginated"
        v-model:page="currentPage"
        v-model:page-size="innerSize"
        :total="displayRows.length"
        :sizes="pageSizes"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import PageSkeleton from './PageSkeleton.vue'
import ErrorState from './ErrorState.vue'
import NotFoundState from './NotFoundState.vue'
import PaginationBar from './PaginationBar.vue'
import { useDebouncedSearch } from './useDebouncedSearch'

const props = withDefaults(
  defineProps<{
    rows: any[]
    loading?: boolean
    error?: any
    notFound?: boolean
    emptyText?: string
    searchable?: boolean | { placeholder: string; predicate: (row: any, kw: string) => boolean }
    paginated?: boolean
    pageSize?: number
    page?: number
    pageSizes?: number[]
    columns?: number
    size?: '' | 'sm'
    // v-model:keyword（可选外部受控，如 Audit 的「清除筛选」一键重置搜索）
    keyword?: string
    // P1-7 跳转定位：目标行高亮。行元素由页面在 #row 插槽上绑定
    // `:class="highlighted && 'ring-1 ring-primary bg-primary/10'"` 与
    // `:data-highlight="highlighted || undefined"`（DataTable 负责滚动与 1.5s 闪烁）。
    highlightId?: number | string
  }>(),
  {
    loading: false,
    error: null,
    notFound: false,
    emptyText: '暂无数据',
    searchable: false,
    paginated: true,
    pageSize: 20,
    page: 1,
    pageSizes: () => [20, 50],
    columns: 4,
    size: '',
    keyword: undefined,
    highlightId: undefined,
  },
)

const emit = defineEmits<{ 'update:page': [n: number]; 'update:keyword': [v: string]; retry: [] }>()

// ---------- 搜索（useDebouncedSearch local 模式） ----------
const searchCfg = computed(() =>
  props.searchable === true
    ? { placeholder: '搜索', predicate: (row: any, kw: string) => JSON.stringify(row).toLowerCase().includes(kw.toLowerCase()) }
    : props.searchable || null,
)
const innerKeyword = ref('')
const search = useDebouncedSearch({
  mode: 'local',
  keyword: computed({
    get: () => props.keyword ?? innerKeyword.value,
    set: (v) => {
      if (props.keyword !== undefined) emit('update:keyword', v)
      else innerKeyword.value = v
    },
  }),
  local: {
    source: () => props.rows,
    predicate: (row, kw) => searchCfg.value?.predicate(row, kw) ?? true,
  },
})
const kw = search.keyword
const searching = search.searching
const searchPlaceholder = computed(() => searchCfg.value?.placeholder || '搜索')

// 数据源刷新（reload 换了数组引用）后，若处于搜索态则用当前关键词重新过滤
watch(
  () => props.rows,
  () => search.refresh(),
)

// keyword 为空 → 直接展示全量 rows；非空 → 展示过滤结果
const displayRows = computed(() => (kw.value ? search.results.value : props.rows))

// ---------- 分页（受控 page + 内部 pageSize） ----------
const currentPage = computed({
  get: () => props.page,
  set: (v: number) => emit('update:page', v),
})
const innerSize = ref(props.pageSize)
watch(
  () => props.pageSize,
  (v) => (innerSize.value = v),
)
const totalPages = computed(() => Math.max(1, Math.ceil(displayRows.value.length / innerSize.value)))
const firstIndex = computed(() => (currentPage.value - 1) * innerSize.value)
const pageRows = computed(() =>
  props.paginated ? displayRows.value.slice(firstIndex.value, firstIndex.value + innerSize.value) : displayRows.value,
)

// pageSize 变化 / 数据缩短导致当前页超界 → 钳制到最后一页
watch(totalPages, (tp) => {
  if (currentPage.value > tp) currentPage.value = tp
})

// ---------- 跳转定位（P1-7）：highlightId 变化 → 行高亮 + 滚动 + 1.5s 闪烁 ----------
const tbodyEl = ref<HTMLTableSectionElement>()
const flashId = ref<number | string | null>(null)
let flashTimer: ReturnType<typeof setTimeout> | null = null

function clearFlash() {
  if (flashTimer) clearTimeout(flashTimer)
  flashTimer = null
  flashId.value = null
}

function tryHighlight(attempt: number) {
  const hid = props.highlightId
  if (hid === undefined || hid === null) return
  const idx = displayRows.value.findIndex((r) => r.id === hid)
  if (idx < 0) {
    // 搜索防抖未定 / 数据未到：最多再等 5×200ms
    if (attempt < 5) setTimeout(() => tryHighlight(attempt + 1), 200)
    return
  }
  if (props.paginated) {
    const page = Math.floor(idx / innerSize.value) + 1
    if (page !== currentPage.value) currentPage.value = page
  }
  clearFlash()
  flashId.value = hid
  nextTick(() => {
    tbodyEl.value?.querySelector('[data-highlight]')?.scrollIntoView({ block: 'center' })
  })
  flashTimer = setTimeout(clearFlash, 1500)
}

watch(
  () => props.highlightId,
  (v) => {
    if (v === undefined || v === null) {
      clearFlash()
      return
    }
    tryHighlight(0)
  },
  { immediate: true },
)
</script>
