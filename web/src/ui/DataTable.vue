<template>
  <div>
    <!-- Table-level tri-state: first-load skeleton / error retry / not found -->
    <PageSkeleton v-if="loading" variant="table" :count="6" />
    <ErrorState v-else-if="error" :error="error" :title="t('table.loadFailed')" @retry="$emit('retry')" />
    <NotFoundState v-else-if="notFound" :title="t('table.notFoundTitle')" :desc="t('table.notFoundDesc')" />

    <template v-else>
      <!-- Search row (rendered when searchable is on; right side is a toolbar extension slot) -->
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
        <!-- Horizontal scrolling lives inside the card (table scrolls when columns are many / screens are narrow); pages no longer wrap their own overflow-x-auto -->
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
                  >{{ emptyText ?? t('table.empty') }}</slot>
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
import { useI18n } from 'vue-i18n'
import PageSkeleton from './PageSkeleton.vue'
import ErrorState from './ErrorState.vue'
import NotFoundState from './NotFoundState.vue'
import PaginationBar from './PaginationBar.vue'
import { useDebouncedSearch } from './useDebouncedSearch'

const { t } = useI18n()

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
    // v-model:keyword (optionally controlled externally, e.g. Audit's "clear filters" resetting search in one click)
    keyword?: string
    // P1-7 jump targeting: highlight the target row. The page binds on the #row slot
    // `:class="highlighted && 'ring-1 ring-primary bg-primary/10'"` and
    // `:data-highlight="highlighted || undefined"` (DataTable handles scrolling and the 1.5s flash).
    highlightId?: number | string
  }>(),
  {
    loading: false,
    error: null,
    notFound: false,
    // no emptyText default: the template falls back to t('table.empty') so a locale switch stays live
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

// ---------- Search (useDebouncedSearch local mode) ----------
const searchCfg = computed(() =>
  props.searchable === true
    ? { placeholder: t('table.search'), predicate: (row: any, kw: string) => JSON.stringify(row).toLowerCase().includes(kw.toLowerCase()) }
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
const searchPlaceholder = computed(() => searchCfg.value?.placeholder || t('table.search'))

// After the data source refreshes (reload swapped the array reference), re-filter with the current keyword if a search is active
watch(
  () => props.rows,
  () => search.refresh(),
)

// Empty keyword → show all rows directly; non-empty → show filtered results
const displayRows = computed(() => (kw.value ? search.results.value : props.rows))

// ---------- Pagination (controlled page + internal pageSize) ----------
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

// pageSize change / data shrink leaving the current page out of range → clamp to the last page
watch(totalPages, (tp) => {
  if (currentPage.value > tp) currentPage.value = tp
})

// ---------- Jump targeting (P1-7): highlightId change → row highlight + scroll + 1.5s flash ----------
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
    // Search debounce pending / data not arrived: wait up to another 5×200ms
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
