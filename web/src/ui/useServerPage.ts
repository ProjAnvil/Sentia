// useServerPage.ts — shared server-pagination orchestration for the list pages
// (platform hardening Task 4; previously a ~90-line inline copy in Repos/Defects/Features).
// The composable owns everything the three pages duplicated:
//   - page/pageSize/items/total state + the loading pair (initialLoading = first page
//     without data → DataTable skeleton; serverLoading = page-in-flight → pager spinner
//     only, rows stay mounted);
//   - fetch orchestration with a fetchSeq stale guard (a newer page/filter in flight
//     discards late responses, success AND failure);
//   - the 300ms keyword → q promotion (useDebouncedSearch contract: clearing is
//     immediate, the input spinner comes along) with the clear-watch registered BEFORE
//     the fetch watch, so a same-tick clearFilters batches into ONE unfiltered fetch;
//   - filter change → page=1 reset, batched into the same fetch (registration order);
//   - last-page clamp on shrink: empty items + total>0 + page>lastPage → jump to the
//     last valid page and let the page watcher refetch it once (a same-value assignment
//     can never loop because the clamp only fires when page > lastPage);
//   - URL two-way sync for the declared queryKeys: mount reads seed the state silently
//     (seeding happens before any watcher exists — no echo), changes mirror via
//     router.replace spread-merged with foreign params (?project= is Layout-owned);
//     page=1 / empty values are omitted; undeclared filters stay transient.
// The page keeps what makes it a page: its own filter refs (declared here by name), the
// fetch body builder (which params travel and under which names), adopt side-channels on
// the visible rows, and Repos' one-shot ?keyword&focus consume (seedQ hook + its strip).
import { onMounted, ref, watch, type Ref, type WatchSource } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDebouncedSearch } from './useDebouncedSearch'

/** URL mirror declaration for one filter: param name + the legal seed vocabulary. */
export interface ServerPageQueryKey {
  /** URL query param this filter mirrors (may differ from its fetch-param name). */
  key: string
  /** Legal values: unknown URL seeds are dropped, never sent (blind filters / 400s).
   *  STRING-ONLY by design: URL params are strings, so a numeric vocab would never
   *  validate a seed (strParam stringifies) and the mirror would render 0 as '0'. A
   *  consumer with numeric filter state declares the string vocab and maps at fetch. */
  values?: readonly string[]
}

export interface UseServerPageOptions {
  /** Page-sliced fetcher: sends page+size (always) + non-empty q/filters (T1/T2 carry
   *  ruling: empty-string params are dropped, never sent); resolves the envelope
   *  ({items,total}; the bare-array shape is tolerated as a defensive fallback). */
  fetch: (page: number, size: number, q: string, filters: Record<string, any>) => Promise<any>
  /** The filter-bar keyword ref (v-model.trim on the input). Optional — created
   *  internally when omitted, so a consumer without a search box needs no dummy ref.
   *  The composable owns the debounce → q promotion and mirrors URL seeds into it. */
  keyword?: Ref<string>
  /** Page-owned filter refs by name: every change resets page=1 and refetches. */
  filters?: Record<string, Ref<any>>
  /** URL contract: filter name → mirror declaration ('q' reserves q's own param key,
   *  default 'q'). Filters without an entry are transient (reset+fetch, no URL). */
  queryKeys?: { q?: string } & Record<string, string | ServerPageQueryKey>
  /** Extra fetch watch sources (Repos: the global project switcher id — a scope change
   *  refetches WITHOUT the filter-style page reset). */
  extraWatchSources?: WatchSource[]
  /** Last-page clamp on shrink (default true). */
  clamp?: boolean
  /** Overrides the mount q seed (Repos: ?q falls back to the one-shot ?keyword jump,
   *  which seeds the same pipeline but is consumed-once and never mirrored). */
  seedQ?: (query: Record<string, any>) => string
}

const strParam = (v: unknown): string => (typeof v === 'string' ? v : '')

export function useServerPage(opts: UseServerPageOptions): {
  page: Ref<number>
  pageSize: Ref<number>
  q: Ref<string>
  items: Ref<any[]>
  total: Ref<number>
  serverLoading: Ref<boolean>
  initialLoading: Ref<boolean>
  error: Ref<any>
  load: () => Promise<void>
  /** DataTable server-mode request-change: adopt only a page-size change (pager turns
   *  already ride v-model:page → the fetch watch). */
  onRequestChange: (p: { page: number; pageSize: number }) => void
  searching: Ref<boolean>
} {
  const route = useRoute()
  const router = useRouter()

  // Keyword defaults to an internal ref (a consumer without a search box passes none);
  // the debounce pipeline then simply idles on an input nobody binds.
  const keyword = opts.keyword ?? ref('')

  const page = ref(1)
  const pageSize = ref(20)
  const q = ref('')
  const items = ref<any[]>([])
  const total = ref(0)
  const serverLoading = ref(false)
  const initialLoading = ref(true)
  const error = ref<any>(null)
  let fetchSeq = 0

  // ---------- URL mount seed (silent by construction: seeded BEFORE any watcher below) ----------
  const qKey = typeof opts.queryKeys?.q === 'string' ? opts.queryKeys.q : 'q'
  const seededQ = opts.seedQ ? opts.seedQ(route.query || {}) : strParam((route.query || {})[qKey])
  if (seededQ) {
    q.value = seededQ
    keyword.value = seededQ
  }
  const qp = Number(Array.isArray(route.query?.page) ? route.query.page[0] : route.query?.page)
  if (Number.isFinite(qp) && qp > 1) page.value = qp
  const filterEntries = Object.entries(opts.filters || {})
  const mirrorOf = (name: string): ServerPageQueryKey | null => {
    if (name === 'q' || !opts.queryKeys) return null
    const decl = opts.queryKeys[name]
    return decl ? (typeof decl === 'string' ? { key: decl } : decl) : null
  }
  for (const [name, r] of filterEntries) {
    const m = mirrorOf(name)
    if (!m) continue
    const seed = strParam((route.query || {})[m.key])
    if (seed && (!m.values || m.values.includes(seed))) r.value = seed
  }

  // ---------- Fetch orchestration (stale-guarded; the caller's fetch builds the params) ----------
  async function load() {
    const my = ++fetchSeq
    serverLoading.value = true
    error.value = null
    try {
      const filters: Record<string, any> = {}
      for (const [name, r] of filterEntries) filters[name] = r.value
      const res = await opts.fetch(page.value, pageSize.value, q.value, filters)
      if (my !== fetchSeq) return // stale response: a newer page/filter is already in flight
      // Progressive envelope: page/size always present here → {items,total}; the bare-array
      // branch is only a defensive fallback if a caller ever drops the params
      const env = Array.isArray(res) ? { items: res, total: res.length } : res || {}
      items.value = env.items || []
      total.value = env.total ?? items.value.length
      // Last-page clamp (client-mode parity): a delete/shrink can leave the current page
      // out of range (empty items with total>0) — without this, the empty slot renders
      // the filtered-empty copy with no filters active and a dead clear button. Reset to
      // the last valid page; the page watcher refetches once.
      if (opts.clamp !== false) {
        const lastPage = Math.max(1, Math.ceil(total.value / pageSize.value))
        if (!items.value.length && total.value > 0 && page.value > lastPage) {
          page.value = lastPage
          return
        }
      }
    } catch (e) {
      if (my === fetchSeq) error.value = e
    } finally {
      if (my === fetchSeq) {
        serverLoading.value = false
        initialLoading.value = false
      }
    }
  }

  // ---------- Keyword debounce → q (useDebouncedSearch 300ms contract) ----------
  // The composable supplies debounce + the input spinner; the fetcher only promotes the
  // settled keyword into q — the fetch itself is owned by the watch below (q is one of
  // several server params there). Clearing the box is immediate in useDebouncedSearch
  // (no fetcher call), so the companion watch below promotes the empty value; it sits
  // BEFORE the fetch watch so a same-tick clear (clearFilters) batches into ONE
  // unfiltered fetch instead of leaving a stale-q request in flight.
  const { searching } = useDebouncedSearch({
    mode: 'server',
    keyword,
    server: {
      fetcher: async (kw: string) => {
        q.value = kw
        return { items: items.value, total: total.value }
      },
    },
  })
  watch(keyword, (v) => {
    if (!v && q.value) q.value = ''
  })

  // Filter change resets the page (a deep page under a new filter would render an
  // out-of-range empty state). Runs BEFORE the fetch watch below (registration order),
  // so a reset + q change batch into ONE fetch with page=1.
  const filterRefs = filterEntries.map(([, r]) => r)
  watch([q, ...filterRefs], () => {
    if (page.value !== 1) page.value = 1
  })
  // A project switch normally never reaches the extra sources live (Layout's router-view
  // :key remounts the page), but keeping them explicit makes the fetch contract complete.
  watch([page, pageSize, q, ...filterRefs, ...(opts.extraWatchSources || [])], () => load())

  // ---------- URL sync (mirrored keys → router.replace; spread-merged, no echo) ----------
  // page=1 / empty values are OMITTED for clean shareable URLs; the spread keeps every
  // other query param (?project=, future tabs) intact. Debounce for q arrives free: q
  // itself only changes after the 300ms keyword debounce.
  const mirrors = filterEntries
    .map(([name, r]) => ({ m: mirrorOf(name), r }))
    .filter((x): x is { m: ServerPageQueryKey; r: Ref<any> } => !!x.m)
  watch([page, q, ...mirrors.map((x) => x.r)], () => {
    const next: Record<string, any> = { ...route.query }
    let changed = false
    const setParam = (key: string, val: string | number | undefined) => {
      const cur = route.query[key]
      const curS = Array.isArray(cur) ? String(cur[0]) : cur === undefined ? undefined : String(cur)
      const s = val === '' || val === undefined ? undefined : String(val)
      if (s === curS) return
      if (s === undefined) delete next[key]
      else next[key] = s
      changed = true
    }
    setParam('page', page.value > 1 ? page.value : undefined)
    setParam(qKey, q.value)
    for (const { m, r } of mirrors) setParam(m.key, String(r.value ?? ''))
    if (changed) router.replace({ query: next })
  })

  // First page fetch on mount (pages' own onMounted side work — one-shot strips, option
  // lists — rides alongside; this composable fires exactly one load).
  onMounted(load)

  function onRequestChange(p: { page: number; pageSize: number }) {
    if (p.pageSize !== pageSize.value) pageSize.value = p.pageSize
  }

  return { page, pageSize, q, items, total, serverLoading, initialLoading, error, load, onRequestChange, searching }
}
