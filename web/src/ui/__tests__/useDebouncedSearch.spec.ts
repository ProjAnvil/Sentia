// useDebouncedSearch.ts — debounce + race-guard contract (task 6), driven with fake timers.
// Created outside a component instance, so Vue warns about onUnmounted having no host
// instance; that warning is expected and silenced here (the seq guard covers staleness).
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { nextTick, ref, type Ref } from 'vue'
import { useDebouncedSearch } from '../useDebouncedSearch'

let warnSpy: ReturnType<typeof vi.spyOn>
beforeEach(() => {
  vi.useFakeTimers()
  warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {})
})
afterEach(() => {
  warnSpy.mockRestore()
  vi.useRealTimers()
})

function deferred<T>() {
  let resolve!: (v: T) => void
  const promise = new Promise<T>((r) => (resolve = r))
  return { promise, resolve }
}

describe('local mode', () => {
  const source = () => [
    { name: 'alpha' },
    { name: 'beta' },
    { name: 'alphabet' },
  ]
  const predicate = (row: { name: string }, kw: string) => row.name.includes(kw)

  it('debounces: nothing runs before the delay, filtered results after', async () => {
    const s = useDebouncedSearch({ mode: 'local', local: { source, predicate } })
    s.keyword.value = 'alpha'
    expect(s.results.value).toEqual([])
    await nextTick() // watcher schedules the timer
    expect(s.searching.value).toBe(true)
    vi.advanceTimersByTime(299)
    expect(s.results.value).toEqual([])
    vi.advanceTimersByTime(1)
    expect(s.results.value).toEqual([{ name: 'alpha' }, { name: 'alphabet' }])
    expect(s.total.value).toBe(2)
    expect(s.searching.value).toBe(false)
  })

  it('honours a custom debounce value', async () => {
    const s = useDebouncedSearch({ debounce: 10, mode: 'local', local: { source, predicate } })
    s.keyword.value = 'beta'
    await nextTick()
    vi.advanceTimersByTime(9)
    expect(s.results.value).toEqual([])
    vi.advanceTimersByTime(1)
    expect(s.results.value).toEqual([{ name: 'beta' }])
  })

  it('clearing the keyword resets immediately without firing the pending request', async () => {
    const pred = vi.fn(predicate)
    const s = useDebouncedSearch({ mode: 'local', local: { source, predicate: pred } })
    s.keyword.value = 'alpha'
    await nextTick()
    s.keyword.value = ''
    await nextTick()
    expect(s.results.value).toEqual([])
    expect(s.total.value).toBe(0)
    expect(s.searching.value).toBe(false)
    vi.advanceTimersByTime(1000)
    expect(pred).not.toHaveBeenCalled()
  })

  it('a new keystroke cancels the previous pending timer', async () => {
    const s = useDebouncedSearch({ debounce: 100, mode: 'local', local: { source, predicate } })
    s.keyword.value = 'al'
    await nextTick()
    s.keyword.value = 'alpha'
    await nextTick()
    vi.advanceTimersByTime(100) // only ONE 100ms window since the last keystroke
    expect(s.results.value).toEqual([{ name: 'alpha' }, { name: 'alphabet' }])
  })

  it('accepts an externally controlled keyword ref', async () => {
    const kw: Ref<string> = ref('')
    const s = useDebouncedSearch({ mode: 'local', local: { source, predicate }, keyword: kw })
    kw.value = 'beta'
    await nextTick()
    vi.advanceTimersByTime(300)
    expect(s.keyword).toBe(kw)
    expect(s.results.value).toEqual([{ name: 'beta' }])
  })

  it('refresh() re-runs immediately, no debounce, only when a keyword is set', async () => {
    const pred = vi.fn(predicate)
    const s = useDebouncedSearch({ mode: 'local', local: { source, predicate: pred } })
    s.refresh()
    expect(pred).not.toHaveBeenCalled() // empty keyword → no-op
    s.keyword.value = 'beta'
    await nextTick()
    s.refresh()
    expect(s.results.value).toEqual([{ name: 'beta' }]) // synchronous local recompute
  })
})

describe('server mode', () => {
  it('resolves array responses into results+total', async () => {
    const fetcher = vi.fn(() => Promise.resolve([1, 2]))
    const s = useDebouncedSearch({ mode: 'server', server: { fetcher } })
    s.keyword.value = 'q'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    expect(fetcher).toHaveBeenCalledWith('q')
    expect(s.results.value).toEqual([1, 2])
    expect(s.total.value).toBe(2)
    expect(s.searching.value).toBe(false)
  })

  it('resolves {items,total} responses, total falls back to items length', async () => {
    const s = useDebouncedSearch({
      mode: 'server',
      server: { fetcher: () => Promise.resolve({ items: [1], total: 99 }) },
    })
    s.keyword.value = 'q'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    expect(s.total.value).toBe(99)
    const s2 = useDebouncedSearch({
      mode: 'server',
      server: { fetcher: () => Promise.resolve({ items: [1, 2, 3] }) },
    })
    s2.keyword.value = 'q'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    expect(s2.total.value).toBe(3)
  })

  it('discards stale responses when a newer keyword resolved first (seq guard)', async () => {
    const slow = deferred<number[]>()
    const fetcher = vi.fn((kw: string) => (kw === 'slow' ? slow.promise : Promise.resolve([2])))
    const s = useDebouncedSearch({ mode: 'server', server: { fetcher } })
    s.keyword.value = 'slow'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300) // fetcher('slow') pending
    s.keyword.value = 'fast'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300) // fetcher('fast') resolves
    expect(s.results.value).toEqual([2])
    slow.resolve([1]) // stale response lands last
    await slow.promise
    await nextTick()
    expect(s.results.value).toEqual([2]) // discarded
  })

  it('a rejected fetcher resets results/total/searching silently', async () => {
    const s = useDebouncedSearch({
      mode: 'server',
      server: { fetcher: () => Promise.resolve([1, 2]) },
    })
    s.keyword.value = 'ok'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    expect(s.results.value).toEqual([1, 2])
    const s2 = useDebouncedSearch({
      mode: 'server',
      server: { fetcher: () => Promise.reject(new Error('boom')) },
    })
    s2.keyword.value = 'bad'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    expect(s2.results.value).toEqual([])
    expect(s2.total.value).toBe(0)
    expect(s2.searching.value).toBe(false)
  })

  it('clearing mid-flight bumps seq so a late response is discarded', async () => {
    const late = deferred<number[]>()
    const s = useDebouncedSearch({ mode: 'server', server: { fetcher: () => late.promise } })
    s.keyword.value = 'q'
    await nextTick()
    await vi.advanceTimersByTimeAsync(300)
    s.keyword.value = ''
    await nextTick()
    late.resolve([9])
    await late.promise
    await nextTick()
    expect(s.results.value).toEqual([])
  })
})
