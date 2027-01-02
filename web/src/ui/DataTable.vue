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
          <!-- A non-login name + autocomplete/PM-ignore hints stop password managers from
               prefilling a saved username into the shared search box. -->
          <input
            v-model.trim="kw"
            class="input input-bordered input-sm join-item w-64"
            :placeholder="searchPlaceholder"
            type="search"
            name="table-search"
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            data-lpignore="true"
            data-1p-ignore
            data-form-type="other"
          />
          <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
            <span class="loading loading-spinner loading-xs"></span>
          </span>
        </div>
        <div class="ml-auto"><slot name="toolbar"></slot></div>
      </div>

      <div class="card bg-base-100 shadow-sm" :class="cardRows ? 'table-card-rows' : ''">
        <!-- Horizontal scrolling lives inside the card (tables with fewer than 5 columns keep it on mobile);
             wider tables render as card rows below md (see .table-card-rows in style.css).
             D6: the scrollable table wrapper is a labelled, keyboard-focusable region (applies in BOTH modes) -->
        <div class="overflow-x-auto" role="region" tabindex="0" :aria-label="regionLabel ?? t('table.regionAria')">
          <table ref="tableEl" class="table table-zebra" :class="size === 'sm' ? 'table-sm' : ''">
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
                    :source-total="isServer ? (total ?? 0) : rows.length"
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
        :page-size="innerSize"
        :total="pagerTotal"
        :sizes="pageSizes"
        :loading="isServer && serverLoading"
        @update:page-size="onPageSizeChange"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUpdated, ref, watch } from 'vue'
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
    // Scale-readiness D2: server pagination mode. In 'server' mode `rows` is already
    // the server-sliced current page — no internal slicing, no internal keyword
    // filtering (the server owns q). The pager is driven by `total` and pager turns
    // emit request-change {page,pageSize} for the parent to fetch; rows are never
    // cleared during a fetch (serverLoading spins the pager side only).
    mode?: 'client' | 'server'
    total?: number
    serverLoading?: boolean
    // spec §4: per-instance label for the scrollable table region. Unset keeps
    // the shared table.regionAria dictionary value; a page mounting TWO tables
    // (master + detail) sets distinct labels so screen readers announce two
    // distinguishable regions instead of two identical ones.
    regionLabel?: string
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
    mode: 'client',
    total: 0,
    serverLoading: false,
    regionLabel: undefined,
  },
)

const emit = defineEmits<{
  'update:page': [n: number]
  'update:keyword': [v: string]
  retry: []
  // Server mode: a pager turn / page-size change the parent should fetch
  'request-change': [payload: { page: number; pageSize: number }]
  // Visible-page hook (adopt-style consumers): the currently rendered page's rows.
  // unknown[] (spec §4): the component never inspects row shape, and consumers
  // (e.g. the Repos adopt sweep) narrow rows themselves — a typed payload beats
  // the old any[] escape hatch at the vue-tsc gate.
  'page-rows-change': [rows: unknown[]]
}>()

const isServer = computed(() => props.mode === 'server')
// Mobile layout: tables with 5+ columns become card rows instead of a squeezed
// horizontal table; narrower tables keep the horizontal-scroll region.
const cardRows = computed(() => (props.columns ?? 4) >= 5)
const tableEl = ref<HTMLTableElement>()
// Card rows need a field name per cell; copy the header text onto each td as a
// presentational attribute. Row DOM comes from the parent's #row slot, so this
// runs after mount and after every update (no behavior or data changes).
function syncCardLabels() {
  if (!cardRows.value || !tableEl.value) return
  const labels = [...(tableEl.value.tHead?.rows[0]?.cells ?? [])].map(c => c.textContent?.trim() || '')
  for (const tr of tableEl.value.tBodies[0]?.rows ?? []) {
    if (tr.cells.length === 1 && tr.cells[0].hasAttribute('colspan')) continue
    ;[...tr.cells].forEach((td, i) => {
      if (labels[i]) td.setAttribute('data-label', labels[i])
    })
  }
}
onMounted(syncCardLabels)
onUpdated(syncCardLabels)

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
// (client mode only — server pages are never locally filtered)
watch(
  () => props.rows,
  () => {
    if (!isServer.value) search.refresh()
  },
)

// Empty keyword → show all rows directly; non-empty → show filtered results.
// Server mode never filters locally: the server owns q; when the built-in search box
// is used at all in server mode, the keyword only flows out via v-model:keyword.
const displayRows = computed(() =>
  isServer.value ? props.rows : kw.value ? search.results.value : props.rows,
)

// ---------- Pagination (client: controlled page + internal pageSize; server: internal page + total) ----------
// Server-mode page state: internal (the pager drives it), initialized from the page
// prop; external page changes (URL sync, filter change → page=1) adopt in silently —
// no request-change echo, the parent is driving that fetch itself.
const serverPage = ref(props.page)
watch(
  () => props.page,
  (v) => {
    if (isServer.value) serverPage.value = v
  },
)
const currentPage = computed({
  get: () => (isServer.value ? serverPage.value : props.page),
  set: (v: number) => {
    if (isServer.value) {
      if (serverPage.value === v) return
      serverPage.value = v
      emit('update:page', v) // stays bindable for URL sync
      emit('request-change', { page: v, pageSize: innerSize.value }) // the parent fetches
    } else {
      emit('update:page', v)
    }
  },
})
const innerSize = ref(props.pageSize)
watch(
  () => props.pageSize,
  (v) => (innerSize.value = v),
)
// Pager total: server mode is driven by the server-reported total, client mode by the
// (locally filtered) row count.
const pagerTotal = computed(() => (isServer.value ? (props.total ?? 0) : displayRows.value.length))
const totalPages = computed(() => Math.max(1, Math.ceil(pagerTotal.value / innerSize.value)))
const firstIndex = computed(() => (currentPage.value - 1) * innerSize.value)
// Server mode renders the parent's rows as-is (the server already sliced the page);
// firstIndex keeps the row slot's global index correct ((page-1)*pageSize + i).
const pageRows = computed(() =>
  isServer.value
    ? displayRows.value
    : props.paginated
      ? displayRows.value.slice(firstIndex.value, firstIndex.value + innerSize.value)
      : displayRows.value,
)

// pageSize change / data shrink leaving the current page out of range → clamp to the last page.
// Client mode only: in server mode an out-of-range page (empty items, total>0) simply
// renders the empty state — the PARENT resets the page on filter change (plan ruling,
// Review Focus 2); DataTable never auto-emits a request-change for it.
watch(totalPages, (tp) => {
  if (!isServer.value && currentPage.value > tp) currentPage.value = tp
})

// Pager page-size change. Client mode keeps the clamp-watch behavior; server mode
// resets to page 1 (the meaning of "page N" changes with the size) and hands the
// effective {page,pageSize} to the parent via request-change.
function onPageSizeChange(size: number) {
  innerSize.value = size
  if (isServer.value) {
    serverPage.value = 1
    emit('update:page', 1)
    emit('request-change', { page: 1, pageSize: size })
  }
}

// Visible-page hook for adopt-style consumers (scale-readiness Task 4): re-emit the
// rendered page's rows whenever they change — on mount, on page turns, and whenever
// the parent swaps the fetched page in. Emits in both modes; non-listeners see nothing.
watch(pageRows, (rows) => emit('page-rows-change', rows), { immediate: true })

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
  if (props.paginated && !isServer.value) {
    const page = Math.floor(idx / innerSize.value) + 1
    if (page !== currentPage.value) currentPage.value = page
  }
  // Server mode: rows hold only the current page — highlight only when the target is
  // on it; cross-page jumps are the parent's concern (no request-change from here).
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
