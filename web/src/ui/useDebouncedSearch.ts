// Search debounce + race guard (P0-5), logic extracted from APIs.vue's server-side search.
// Contract in docs/specs/2026-11-11-uiux-p0-design.md §2.5:
// - clearing keyword → immediate reset (local mode back to the full list, server mode clears results), no request fired;
// - stale responses discarded (built-in incrementing seq);
// - server-mode requests carry _silent: true (errors are handled by the list's own ErrorState or empty-result notice);
// - the server fetcher may return an array or { items, total } (total drives the truncated notice).
import { onUnmounted, ref, watch, type Ref } from 'vue'

export interface UseDebouncedSearchOpts {
  debounce?: number
  mode: 'local' | 'server'
  local?: { source: () => any[]; predicate: (row: any, kw: string) => boolean }
  server?: { fetcher: (kw: string) => Promise<any[] | { items: any[]; total?: number }> }
  // Externally controlled keyword (e.g. DataTable's v-model:keyword / Audit's "clear filters"); created internally when omitted
  keyword?: Ref<string>
}

export function useDebouncedSearch(opts: UseDebouncedSearchOpts): {
  keyword: Ref<string>
  results: Ref<any[]>
  searching: Ref<boolean>
  total: Ref<number>
  refresh: () => void
} {
  const delay = opts.debounce ?? 300
  const keyword = opts.keyword ?? ref('')
  const results = ref<any[]>([])
  const searching = ref(false)
  const total = ref(0)
  let timer: ReturnType<typeof setTimeout> | undefined
  let seq = 0
  let disposed = false

  function reset() {
    results.value = []
    total.value = 0
    searching.value = false
  }

  async function run() {
    const kw = keyword.value
    if (!kw) return
    if (opts.mode === 'local' && opts.local) {
      const my = ++seq
      const filtered = opts.local.source().filter((row) => opts.local!.predicate(row, kw))
      if (disposed || my !== seq || kw !== keyword.value) return
      results.value = filtered
      total.value = filtered.length
      searching.value = false
    } else if (opts.server) {
      const my = ++seq
      try {
        const res = await opts.server.fetcher(kw)
        if (disposed || my !== seq || kw !== keyword.value) return
        if (Array.isArray(res)) {
          results.value = res
          total.value = res.length
        } else {
          results.value = res.items || []
          total.value = res.total ?? (res.items || []).length
        }
      } catch {
        // Requests are _silent: no toast on error; stale/failed responses always reset to empty results
        if (!disposed && my === seq) reset()
      } finally {
        if (!disposed && my === seq) searching.value = false
      }
    }
  }

  watch(keyword, (kw) => {
    clearTimeout(timer)
    if (!kw) {
      seq++
      reset()
      return
    }
    searching.value = true
    timer = setTimeout(run, delay)
  })

  onUnmounted(() => {
    disposed = true
    clearTimeout(timer)
  })

  return { keyword, results, searching, total, refresh: () => { if (keyword.value) run() } }
}
