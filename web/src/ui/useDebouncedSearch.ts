// 搜索防抖 + 竞态守卫（P0-5），逻辑抽自 APIs.vue 的服务端搜索实现。
// 契约见 docs/specs/2026-11-11-uiux-p0-design.md §2.5：
// - keyword 清空 → 立即复位（local 模式回到全量、server 模式清结果），不发请求；
// - 过期响应丢弃（内置递增 seq）；
// - server 模式请求带 _silent: true（错误由列表自己的 ErrorState 或空结果提示承接）；
// - server fetcher 可返回数组或 { items, total }（total 用于 truncated 提示）。
import { onUnmounted, ref, watch, type Ref } from 'vue'

export interface UseDebouncedSearchOpts {
  debounce?: number
  mode: 'local' | 'server'
  local?: { source: () => any[]; predicate: (row: any, kw: string) => boolean }
  server?: { fetcher: (kw: string) => Promise<any[] | { items: any[]; total?: number }> }
  // 外部受控 keyword（如 DataTable 的 v-model:keyword / Audit 的「清除筛选」），不传则内部创建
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
        // 请求 _silent：错误不发 toast，过期/失败一律复位为空结果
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
