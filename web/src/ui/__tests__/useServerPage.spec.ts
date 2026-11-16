// useServerPage.spec.ts — shared server-pagination orchestration extracted from the
// Repos/Defects/Features list pages (platform hardening Task 4). Pins the composable
// contract the three pages previously carried as ~90-line inline copies:
//   - fetch orchestration: page/size always travel, the caller's fetch builds params;
//     a fetchSeq discards stale responses (success AND failure) once a newer one exists;
//   - loading flags: initialLoading (first page without data → skeleton) vs
//     serverLoading (page-in-flight → pager spinner only, rows stay mounted);
//   - filter change → page=1 reset, batched in one flush with the keyword→q promotion
//     (a same-tick clearFilters must produce ONE unfiltered fetch, not a stale-q
//     request followed by a correction);
//   - keyword → q: 300ms debounce (useDebouncedSearch contract), clearing is immediate;
//   - last-page clamp: empty items + total>0 + page>lastPage → reset to the last valid
//     page and refetch it once (never when items exist, total=0, or clamp:false — and
//     never a loop, same-value page writes are guarded);
//   - URL two-way sync for the declared queryKeys: mount reads seed the state silently
//     (no echo back into the URL), changes mirror via router.replace spread-merged with
//     foreign params (?project= is Layout-owned); page=1/empty values are omitted;
//     undeclared filters (Defects' feature_id) reset+refetch but never touch the URL;
//   - seedQ hook (Repos' one-shot ?keyword jump): the alternate seed lands in q+keyword
//     without ever being mirrored.
// Created outside a component instance (useDebouncedSearch.spec precedent): Vue's
// onMounted/onUnmounted warnings are expected and silenced; the mount fetch is driven
// by calling load() directly (the page specs pin the onMounted wiring instead).
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { nextTick, ref } from 'vue'

const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, any> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { useServerPage, type UseServerPageOptions } from '../useServerPage'

let warnSpy: ReturnType<typeof vi.spyOn>
beforeEach(() => {
  vi.useFakeTimers()
  warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {})
  routeMock.query = {}
})
afterEach(() => {
  warnSpy.mockRestore()
  vi.useRealTimers()
})

function deferred<T>() {
  let resolve!: (v: T) => void
  let reject!: (e: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

// Default wiring: a mirrored string filter (status, validated a|b) + a transient number
// filter (featureId, Defects' shape) — enough surface for every rule below.
function setup(over: {
  query?: Record<string, any>
  fetch?: UseServerPageOptions['fetch']
  clamp?: boolean
  seedQ?: UseServerPageOptions['seedQ']
  extraWatchSources?: UseServerPageOptions['extraWatchSources']
} = {}) {
  if (over.query) routeMock.query = over.query
  const fetch = over.fetch ?? vi.fn(async () => ({ items: [], total: 0 }))
  const keyword = ref('')
  const status = ref('')
  const featureId = ref(0)
  const sp = useServerPage({
    fetch,
    keyword,
    filters: { status, featureId },
    queryKeys: { status: { key: 'status', values: ['a', 'b'] } },
    ...(over.clamp === undefined ? {} : { clamp: over.clamp }),
    ...(over.seedQ ? { seedQ: over.seedQ } : {}),
    ...(over.extraWatchSources ? { extraWatchSources: over.extraWatchSources } : {}),
  })
  return { sp, fetch, keyword, status, featureId }
}

// Watcher flush + immediate-resolving fetch chain: three microtask rounds settle any
// load() → clamp → refetch cascade the assertions below trigger.
const settle = async () => {
  await nextTick()
  await nextTick()
  await nextTick()
}
const settleDebounce = async () => vi.advanceTimersByTimeAsync(301).then(() => settle())

describe('mount URL seed (silent read, no echo)', () => {
  it('seeds page/q/mirrored filters from the query; load() sends them as-is', async () => {
    const { sp, fetch, keyword, status } = setup({ query: { page: '3', q: 'pay', status: 'b' } })
    expect(sp.page.value).toBe(3)
    expect(sp.q.value).toBe('pay')
    expect(keyword.value).toBe('pay')
    expect(status.value).toBe('b')
    await sp.load()
    expect(fetch).toHaveBeenCalledWith(3, 20, 'pay', { status: 'b', featureId: 0 })
  })

  it('drops unknown mirrored seed values (never sent as-is) and ignores junk pages', async () => {
    const { sp, fetch, status } = setup({ query: { page: '0', status: 'zzz', q: '' } })
    expect(sp.page.value).toBe(1)
    expect(status.value).toBe('')
    expect(sp.q.value).toBe('')
    await sp.load()
    expect(fetch).toHaveBeenCalledWith(1, 20, '', { status: '', featureId: 0 })
  })

  it('seeded state never echoes back into the URL (replace stays untouched through the first load)', async () => {
    const { sp } = setup({ query: { page: '2', q: 'pay', status: 'a' } })
    await sp.load()
    await settle()
    expect(routerMock.replace).not.toHaveBeenCalled()
  })

  it('seedQ hook (Repos ?keyword one-shot): the alternate seed lands in q+keyword, unmirrored', async () => {
    const { sp, fetch, keyword } = setup({
      query: { keyword: 'core' },
      seedQ: (query) => (typeof query.q === 'string' && query.q) || (typeof query.keyword === 'string' ? query.keyword : ''),
    })
    expect(sp.q.value).toBe('core')
    expect(keyword.value).toBe('core')
    await settleDebounce() // the seeded keyword never re-triggers the debounce
    expect(fetch).not.toHaveBeenCalled()
    await sp.load()
    expect(fetch).toHaveBeenCalledWith(1, 20, 'core', { status: '', featureId: 0 })
    expect(JSON.stringify(routerMock.replace.mock.calls)).not.toContain('"q"')
  })

  it('keyword is optional: a consumer without a search box needs no dummy ref (?q still seeds + fetches)', async () => {
    routeMock.query = { q: 'pay' }
    const fetch = vi.fn(async () => ({ items: [], total: 0 }))
    const sp = useServerPage({ fetch })
    expect(sp.q.value).toBe('pay')
    await sp.load()
    expect(fetch).toHaveBeenCalledWith(1, 20, 'pay', {})
    expect(sp.items.value).toEqual([])
  })
})

describe('keyword → q (300ms debounce, immediate clear)', () => {
  it('promotes the settled keyword into q and fetches once with the page reset', async () => {
    const { sp, fetch, keyword } = setup()
    await sp.load()
    await settle()
    sp.page.value = 3
    await settle()
    expect(fetch).toHaveBeenCalledTimes(2)
    keyword.value = 'pay'
    await settleDebounce()
    expect(sp.q.value).toBe('pay')
    expect(fetch).toHaveBeenCalledTimes(3) // exactly one debounced fetch
    expect(fetch).toHaveBeenLastCalledWith(1, 20, 'pay', { status: '', featureId: 0 })
  })

  it('clearing the keyword clears q immediately (before the 300ms window) and batches with a filter clear into ONE fetch', async () => {
    const { sp, fetch, keyword, status } = setup({ query: { q: 'pay' } })
    await sp.load()
    await settle()
    sp.page.value = 3
    await settle()
    expect(fetch).toHaveBeenCalledTimes(2)
    keyword.value = ''
    status.value = '' // same-tick clearFilters shape: one batched unfiltered fetch
    await settle()
    expect(sp.q.value).toBe('')
    expect(fetch).toHaveBeenCalledTimes(3)
    expect(fetch).toHaveBeenLastCalledWith(1, 20, '', { status: '', featureId: 0 })
  })
})

describe('filter change resets the page (one batched fetch)', () => {
  it('a mirrored filter change from a deep page resets to page=1 in the SAME fetch', async () => {
    const { sp, fetch, status } = setup()
    await sp.load()
    await settle()
    sp.page.value = 3
    await settle()
    expect(fetch).toHaveBeenLastCalledWith(3, 20, '', expect.anything())
    status.value = 'a'
    await settle()
    expect(fetch).toHaveBeenCalledTimes(3)
    expect(fetch).toHaveBeenLastCalledWith(1, 20, '', { status: 'a', featureId: 0 })
  })

  it('a transient filter (feature_id shape) resets+refetches but never writes the URL', async () => {
    const { sp, fetch, featureId } = setup()
    await sp.load()
    await settle()
    sp.page.value = 3
    await settle()
    routerMock.replace.mockClear() // the parking turn mirrored ?page — not under test here
    featureId.value = 7
    await settle()
    expect(fetch).toHaveBeenLastCalledWith(1, 20, '', { status: '', featureId: 7 })
    expect(routerMock.replace).not.toHaveBeenCalled() // transient: no URL source, no mirror
  })

  it('extraWatchSources refetch WITHOUT a page reset (Repos project-scope shape)', async () => {
    const scope = ref(0)
    const { sp, fetch } = setup({ extraWatchSources: [() => scope.value] })
    await sp.load()
    await settle()
    sp.page.value = 2
    await settle()
    scope.value = 5
    await settle()
    expect(fetch).toHaveBeenLastCalledWith(2, 20, '', expect.anything())
    expect(fetch).toHaveBeenCalledTimes(3)
  })
})

describe('last-page clamp after data shrink', () => {
  it('empty items + total>0 + page>lastPage → clamp to the last valid page and refetch it once', async () => {
    const pages = [{ items: [], total: 41 }, { items: [{ id: 1 }], total: 41 }]
    const { sp, fetch } = setup({ query: { page: '5' }, fetch: vi.fn(async () => pages.shift()) })
    await sp.load()
    await settle()
    expect(sp.page.value).toBe(3) // ceil(41/20)
    expect(fetch).toHaveBeenCalledTimes(2) // initial + the clamped refetch, no storm
    expect(fetch).toHaveBeenLastCalledWith(3, 20, '', expect.anything())
    expect(sp.items.value).toEqual([{ id: 1 }])
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: '3' } }) // URL follows the clamp
  })

  it('no clamp when the page still holds items, when total=0, or with clamp:false', async () => {
    const withItems = setup({ query: { page: '5' }, fetch: vi.fn(async () => ({ items: [{ id: 1 }], total: 41 })) })
    await withItems.sp.load()
    await settle()
    expect(withItems.sp.page.value).toBe(5)
    expect(withItems.fetch).toHaveBeenCalledTimes(1)

    const emptyTotal = setup({ query: { page: '3' }, fetch: vi.fn(async () => ({ items: [], total: 0 })) })
    await emptyTotal.sp.load()
    await settle()
    expect(emptyTotal.sp.page.value).toBe(3) // true filtered-empty: the clear entry stays reachable
    expect(emptyTotal.fetch).toHaveBeenCalledTimes(1)

    const noClamp = setup({ query: { page: '5' }, fetch: vi.fn(async () => ({ items: [], total: 41 })), clamp: false })
    await noClamp.sp.load()
    await settle()
    expect(noClamp.sp.page.value).toBe(5)
    expect(noClamp.fetch).toHaveBeenCalledTimes(1)
  })

  it('never loops: a still-empty answer on the last valid page settles there', async () => {
    const { sp, fetch } = setup({ query: { page: '5' }, fetch: vi.fn(async () => ({ items: [], total: 41 })) })
    await sp.load()
    await settle()
    expect(sp.page.value).toBe(3)
    expect(fetch).toHaveBeenCalledTimes(2)
    await settle()
    expect(fetch).toHaveBeenCalledTimes(2) // page == lastPage → the guard cannot re-fire
  })
})

describe('race guard (fetchSeq)', () => {
  it('a stale response resolving after a newer one is discarded entirely', async () => {
    const slow = deferred<{ items: any[]; total: number }>()
    let call = 0
    const { sp, fetch, status } = setup({
      fetch: vi.fn(() => {
        call++
        return call === 1 ? slow.promise : Promise.resolve({ items: [{ id: 2 }], total: 2 })
      }),
    })
    sp.load() // call 1 parks on the deferred (never awaited)
    status.value = 'a'
    await settle() // call 2 resolves first
    expect(sp.items.value).toEqual([{ id: 2 }])
    expect(sp.total.value).toBe(2)
    slow.resolve({ items: [{ id: 1 }], total: 99 })
    await slow.promise
    await settle()
    expect(sp.items.value).toEqual([{ id: 2 }]) // discarded
    expect(sp.total.value).toBe(2)
    expect(sp.serverLoading.value).toBe(false)
    expect(sp.initialLoading.value).toBe(false)
  })

  it('a stale rejection never raises error (the newer response owns the state)', async () => {
    const slow = deferred<{ items: any[]; total: number }>()
    let call = 0
    const { sp, status } = setup({
      fetch: vi.fn(() => {
        call++
        return call === 1 ? slow.promise : Promise.resolve({ items: [{ id: 2 }], total: 2 })
      }),
    })
    sp.load() // call 1 parks on the deferred (never awaited)
    status.value = 'a'
    await settle()
    slow.reject(new Error('stale boom'))
    await settle()
    expect(sp.error.value).toBe(null)
    expect(sp.items.value).toEqual([{ id: 2 }])
  })

  it('the latest failure surfaces as error and the next success clears it', async () => {
    let fail = true
    const { sp } = setup({ fetch: vi.fn(async () => {
      if (fail) throw new Error('boom')
      return { items: [{ id: 1 }], total: 1 }
    }) })
    await sp.load()
    expect(sp.error.value).toBeInstanceOf(Error)
    expect(sp.serverLoading.value).toBe(false)
    expect(sp.initialLoading.value).toBe(false) // ErrorState replaces the skeleton
    fail = false
    await sp.load()
    expect(sp.error.value).toBe(null)
    expect(sp.items.value).toEqual([{ id: 1 }])
  })
})

describe('URL mirror (spread-merge, omission, transient filters)', () => {
  it('a page turn mirrors ?page (page>1) and returning to 1 drops it again', async () => {
    const { sp } = setup()
    await sp.load()
    await settle()
    sp.page.value = 2
    await settle()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { page: '2' } })
    routeMock.query = { page: '2' } // simulate the router applying the replace
    sp.page.value = 1
    await settle()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: {} })
  })

  it('mirrors spread-merge foreign params and clear a mirrored filter by removing its param', async () => {
    const { sp, status } = setup({ query: { project: '1', q: 'pay' } })
    await sp.load()
    await settle()
    status.value = 'a'
    await settle()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { project: '1', q: 'pay', status: 'a' } })
    routeMock.query = { project: '1', q: 'pay', status: 'a' }
    status.value = '' // empty value → param removed, foreign params survive
    await settle()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { project: '1', q: 'pay' } })
  })

  it('debounced q mirrors as ?q while page=1 stays omitted', async () => {
    const { keyword } = setup()
    await settleDebounce()
    keyword.value = 'pay'
    await settleDebounce()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { q: 'pay' } })
  })
})

describe('loading flags + pager contract', () => {
  it('initialLoading holds until the first page lands; later turns spin serverLoading only', async () => {
    const first = deferred<{ items: any[]; total: number }>()
    let call = 0
    const { sp } = setup({
      fetch: vi.fn(() => {
        call++
        return call === 1 ? first.promise : Promise.resolve({ items: [{ id: 9 }], total: 9 })
      }),
    })
    expect(sp.initialLoading.value).toBe(true)
    sp.load()
    await settle()
    expect(sp.initialLoading.value).toBe(true) // nothing landed yet
    first.resolve({ items: [{ id: 1 }], total: 1 })
    await first.promise
    await settle()
    expect(sp.initialLoading.value).toBe(false)
    sp.page.value = 2
    await settle()
    expect(sp.items.value).toEqual([{ id: 9 }])
    expect(sp.initialLoading.value).toBe(false) // rows stay mounted, no skeleton
  })

  it('onRequestChange adopts only a real page-size change (the page rides v-model:page)', async () => {
    const { sp, fetch } = setup()
    await sp.load()
    await settle()
    sp.onRequestChange({ page: 2, pageSize: 20 })
    await settle()
    expect(fetch).toHaveBeenCalledTimes(1) // same size → no-op, no refetch
    sp.onRequestChange({ page: 1, pageSize: 50 })
    await settle()
    expect(fetch).toHaveBeenCalledTimes(2)
    expect(fetch).toHaveBeenLastCalledWith(1, 50, '', expect.anything())
  })

  it('tolerates the bare-array envelope fallback (items drive total)', async () => {
    const { sp } = setup({ fetch: vi.fn(async () => [1, 2]) })
    await sp.load()
    expect(sp.items.value).toEqual([1, 2])
    expect(sp.total.value).toBe(2)
  })
})
