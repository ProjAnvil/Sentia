// @vitest-environment jsdom
// useRepoScan.spec.ts — the per-repo scan state machine (SCV P1a Task 5):
// stage folding, poll scheduling (1.5s first GET / 2s fixed / 4s→8s backoff / 150 cap),
// POST-responses-as-single-source-of-truth, locked adoption, page-load adopt sweep and
// the disposed sentinel. Driven with fake timers + manually resolved api deferreds
// (the composable is presentation-free: no i18n/toast imports to mock).
// Created outside a component instance, so Vue warns about onUnmounted having no host
// instance; that warning is expected and silenced here (useDebouncedSearch precedent).
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { nextTick } from 'vue'

vi.mock('../../api/http', () => ({ api: { get: vi.fn(), post: vi.fn() } }))

import { api } from '../../api/http'
import { SCAN_MAX_POLLS, stagePills, useRepoScan } from '../useRepoScan'

let warnSpy: ReturnType<typeof vi.spyOn>
beforeEach(() => {
  vi.useFakeTimers()
  warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {})
  ;(api.get as unknown as ReturnType<typeof vi.fn>).mockReset()
  ;(api.post as unknown as ReturnType<typeof vi.fn>).mockReset()
})
afterEach(() => {
  warnSpy.mockRestore()
  vi.useRealTimers()
})

interface Deferred<T> {
  promise: Promise<T>
  resolve: (v: T) => void
  reject: (e?: unknown) => void
}
function deferred<T>(): Deferred<T> {
  let resolve!: (v: T) => void
  let reject!: (e: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

// Queues of in-flight requests: each api call pushes a deferred the test settles by hand
const gets: Deferred<{ data: any }>[] = []
const posts: Deferred<{ data: any }>[] = []
function mockApi() {
  gets.length = 0
  posts.length = 0
  const getMock = api.get as unknown as ReturnType<typeof vi.fn>
  const postMock = api.post as unknown as ReturnType<typeof vi.fn>
  getMock.mockImplementation(() => {
    const d = deferred<{ data: any }>()
    gets.push(d)
    return d.promise
  })
  postMock.mockImplementation(() => {
    const d = deferred<{ data: any }>()
    posts.push(d)
    return d.promise
  })
}
const flush = () => vi.advanceTimersByTimeAsync(0)

describe('stagePills (stage folding)', () => {
  it('maps native synthetic stages onto the canonical order and marks done/current/pending', () => {
    const v = stagePills(['cloning', 'indexing'], 'indexing')
    expect(v.list.map((p) => p.key)).toEqual(['checking', 'preparing', 'perceive', 'finalizing'])
    expect(v.list.map((p) => p.status)).toEqual(['done', 'current', 'pending', 'pending'])
    expect(v.index).toBe(1)
    expect(v.total).toBe(4)
  })

  it('never moves backwards when the engine restarts its own checking stage', () => {
    const v = stagePills(['cloning', 'indexing', 'docs', 'checking', 'perceive', 'finalizing'], 'checking')
    expect(v.index).toBe(3) // furthest stage ever reached (finalizing), not the revisited checking
    expect(v.list[3].status).toBe('current')
  })

  it('appends generating when present and carries unknown engine stages raw in arrival order', () => {
    const v = stagePills(['cloning', 'indexing', 'docs', 'checking', 'perceive', 'finalizing', 'rendering', 'generating'], 'generating')
    expect(v.list.map((p) => p.key)).toEqual(['checking', 'preparing', 'perceive', 'finalizing', 'rendering', 'generating'])
    expect(v.index).toBe(5)
    expect(v.list[4].known).toBe(false) // unknown engine stage carried raw
    expect(v.list[4].status).toBe('done')
    expect(v.list[5]).toMatchObject({ known: true, status: 'current' })
  })
})

describe('useRepoScan state machine', () => {
  it('runs immediately, polls first at 1.5s only, merges progress, then applies the POST body as the single source of truth', async () => {
    mockApi()
    const s = useRepoScan()
    const p = s.start(1, false)
    expect(s.stateOf(1)?.phase).toBe('running') // optimistic running state, before any network

    await vi.advanceTimersByTimeAsync(1499)
    expect(api.get).not.toHaveBeenCalled() // fast scans never pay a poll

    await vi.advanceTimersByTimeAsync(1) // 1.5s: first GET in flight
    expect(api.get).toHaveBeenCalledTimes(1)
    gets[0].resolve({ data: { state: 'running', stage: 'indexing', stages: ['cloning', 'indexing'] } })
    await flush()
    expect(s.stateOf(1)).toMatchObject({ phase: 'running', hasProgress: true, stage: 'indexing' })

    await vi.advanceTimersByTimeAsync(2000) // fixed 2s cadence
    expect(api.get).toHaveBeenCalledTimes(2)

    // POST settles while poll #2 is still in flight
    posts[0].resolve({ data: { files: 3, head: 'abcd1234abcd', scv: { available: true, state: 'done', graph: true } } })
    const st = await p
    expect(st?.phase).toBe('done')
    expect(st?.result?.files).toBe(3)

    // the racing last poll resolves terminal-failed afterwards — it must be discarded
    gets[1].resolve({ data: { state: 'failed', error: { code: 'SCV_RUN_FAILED', message: 'x' } } })
    await flush()
    expect(s.stateOf(1)?.phase).toBe('done')
  })

  it('classifies skipped and fires the terminal hook', async () => {
    mockApi()
    const onTerminal = vi.fn()
    const s = useRepoScan({ onTerminal })
    const p = s.start(2, false)
    posts[0].resolve({ data: { files: 0, head: 'h1', skipped: true, scv: { available: true, state: 'skipped', skipped: true } } })
    const st = await p
    expect(st?.phase).toBe('skipped')
    expect(onTerminal).toHaveBeenCalledWith(2, expect.objectContaining({ phase: 'skipped' }))
  })

  it('non-locked scv.error outranks the skipped classification — partial-success family keeps error visibility', async () => {
    // Outer native skip × failing engine (the SCV_ENV_INCOMPLETE steady state of every
    // periodic round): the POST body carries both skipped:true and a failed scv. The
    // state must land in the done/partial-success family carrying the error (ScanStatusInline
    // then renders the error block with the ENV matrix: env action visible, no retry) —
    // never the neutral skipped copy that hides the failing graph.
    mockApi()
    const s = useRepoScan()
    const p = s.start(6, false)
    posts[0].resolve({
      data: {
        files: 0,
        head: 'h2',
        skipped: true,
        scv: { available: true, state: 'failed', error: { code: 'SCV_ENV_INCOMPLETE', message: 'uv missing' } },
      },
    })
    const st = await p
    expect(st).toMatchObject({ phase: 'done', errorCode: 'SCV_ENV_INCOMPLETE', errorMessage: 'uv missing' })
    expect(st?.result?.skipped).toBe(true) // the raw body still says skipped; only the phase family changes
  })

  it('SCV_RUN_LOCKED → locked phase with adoption polling continuing to the run\'s terminal', async () => {
    mockApi()
    const s = useRepoScan()
    const p = s.start(3, false)
    posts[0].resolve({ data: { files: 0, scv: { available: true, error: { code: 'SCV_RUN_LOCKED', message: 'busy' } } } })
    const st = await p
    expect(st?.phase).toBe('locked')
    expect(st?.errorCode).toBe('SCV_RUN_LOCKED')

    await flush() // adoption polls immediately
    expect(api.get).toHaveBeenCalledTimes(1)
    gets[0].resolve({ data: { state: 'running', stage: 'perceive', stages: ['cloning', 'perceive'] } })
    await flush()
    expect(s.stateOf(3)).toMatchObject({ phase: 'locked', hasProgress: true })

    await vi.advanceTimersByTimeAsync(2000)
    gets[1].resolve({ data: { state: 'done', stages: ['cloning'], degraded: ['llm-unconfigured'] } })
    await flush()
    expect(s.stateOf(3)).toMatchObject({ phase: 'done', result: null, degraded: ['llm-unconfigured'] })
  })

  it('POST rejection → failed with the backend code; network break → empty code', async () => {
    mockApi()
    const s = useRepoScan()
    const p = s.start(4, false)
    posts[0].reject({ response: { data: { code: 'UPSTREAM_UNAVAILABLE', error: 'clone failed' } } })
    expect((await p)?.phase).toBe('failed')
    expect(s.stateOf(4)).toMatchObject({ phase: 'failed', errorCode: 'UPSTREAM_UNAVAILABLE', errorMessage: 'clone failed' })

    const p2 = s.start(5, false)
    posts[1].reject(new Error('network down'))
    const st2 = await p2
    expect(st2?.errorCode).toBe('') // → scv.netUnknown copy in the view
  })

  it('backs off 4s→8s after 3 consecutive failures and resets to 2s on success', async () => {
    mockApi()
    const s = useRepoScan()
    void s.start(1, false)
    await vi.advanceTimersByTimeAsync(1500) // get1 in flight
    gets[0].reject(new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(2000) // fails=1 → still 2s
    gets[1].reject(new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(2000) // fails=2 → still 2s
    gets[2].reject(new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(3999) // fails=3 → 4s backoff
    expect(api.get).toHaveBeenCalledTimes(3)
    await vi.advanceTimersByTimeAsync(1)
    gets[3].reject(new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(7999) // fails=4 → 8s cap
    expect(api.get).toHaveBeenCalledTimes(4)
    await vi.advanceTimersByTimeAsync(1)
    gets[4].resolve({ data: { state: 'running', stage: 'docs', stages: ['docs'] } })
    await flush()
    await vi.advanceTimersByTimeAsync(1999) // had the 8s backoff persisted, nothing would fire yet
    expect(api.get).toHaveBeenCalledTimes(5)
    await vi.advanceTimersByTimeAsync(1) // success reset the cadence to 2s
    expect(api.get).toHaveBeenCalledTimes(6)
  })

  it('stops polling at the 150-poll cap (gaveUpPoll) but still applies the POST body when it lands', async () => {
    mockApi()
    const s = useRepoScan()
    const p = s.start(1, false)
    await vi.advanceTimersByTimeAsync(1500)
    for (let i = 0; i < SCAN_MAX_POLLS; i++) {
      gets[i].resolve({ data: { state: 'running', stage: 'finalizing', stages: ['cloning', 'finalizing'] } })
      await flush()
      if (i < SCAN_MAX_POLLS - 1) await vi.advanceTimersByTimeAsync(2000)
    }
    expect(s.stateOf(1)?.gaveUpPoll).toBe(true)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(api.get).toHaveBeenCalledTimes(SCAN_MAX_POLLS) // no further polls

    posts[0].resolve({ data: { files: 9, head: 'h', scv: { available: true, state: 'done', graph: true } } })
    expect((await p)?.phase).toBe('done') // the await itself never gave up
  })

  it('adopts running rows on page load (inline state + polling); terminal residue adopts inline with adoptedUnseen', async () => {
    mockApi()
    const s = useRepoScan()
    s.adopt([{ id: 7 }, { id: 8 }])
    gets[0].resolve({ data: { state: 'running', stage: 'docs', stages: ['cloning', 'docs'], force: true } })
    gets[1].resolve({ data: { state: 'done', stages: ['cloning'] } })
    await flush()
    expect(s.stateOf(7)).toMatchObject({ phase: 'running', own: false, force: true, hasProgress: true })
    // PM-P0-5: a terminal from the page-load sweep is cross-session residue, but it is still the
    // repo's last outcome — render it inline (persistently visible) and flag it adoptedUnseen so
    // the view can mention it once (Repos.vue toasts done/failed, clears the flag).
    expect(s.stateOf(8)).toMatchObject({ phase: 'done', own: false, adoptedUnseen: true })

    await vi.advanceTimersByTimeAsync(2000) // adopted running row keeps polling; the terminal row never polls
    expect(api.get).toHaveBeenCalledTimes(3)
    gets[2].resolve({ data: { state: 'skipped', stages: ['cloning'] } })
    await flush()
    expect(s.stateOf(7)?.phase).toBe('skipped')
  })

  it('clearUnseen drops the adoptedUnseen flag without touching the terminal state (one-shot mention)', async () => {
    mockApi()
    const s = useRepoScan()
    s.adopt([{ id: 12 }])
    gets[0].resolve({ data: { state: 'failed', stages: ['cloning'], error: { code: 'SCV_RUN_FAILED', message: 'boom' } } })
    await flush()
    expect(s.stateOf(12)).toMatchObject({ phase: 'failed', own: false, adoptedUnseen: true, errorCode: 'SCV_RUN_FAILED' })
    s.clearUnseen(12)
    expect(s.stateOf(12)).toMatchObject({ phase: 'failed' })
    expect(s.stateOf(12)?.adoptedUnseen).toBeFalsy()
  })

  // Final review C1: terminal entries persist server-side until the repo's next
  // scan, and /repos remounts rerun the adopt sweep — the mention must dedupe
  // across visits by started_at (localStorage), or every page visit re-toasts
  // every repo that ever scanned.
  it('terminal mention dedupes across mounts by started_at: same scan is mentioned once, a new scan again', async () => {
    localStorage.clear()
    const startedAt = '2026-11-15T02:40:00Z'
    mockApi()
    const first = useRepoScan()
    first.adopt([{ id: 21 }])
    gets[0].resolve({ data: { state: 'done', stages: ['cloning'], started_at: startedAt } })
    await flush()
    expect(first.stateOf(21)).toMatchObject({ phase: 'done', adoptedUnseen: true })

    // Second mount (fresh composable) sees the SAME persisted terminal — inline
    // state still adopts, but the one-shot mention must not re-arm.
    mockApi()
    const second = useRepoScan()
    second.adopt([{ id: 21 }])
    gets[0].resolve({ data: { state: 'done', stages: ['cloning'], started_at: startedAt } })
    await flush()
    expect(second.stateOf(21)).toMatchObject({ phase: 'done', own: false })
    expect(second.stateOf(21)?.adoptedUnseen).toBeFalsy()

    // A NEW scan (different started_at) of the same repo is mentioned again.
    mockApi()
    const third = useRepoScan()
    third.adopt([{ id: 21 }])
    gets[0].resolve({ data: { state: 'done', stages: ['cloning'], started_at: '2026-11-15T03:40:00Z' } })
    await flush()
    expect(third.stateOf(21)).toMatchObject({ phase: 'done', adoptedUnseen: true })
  })

  it('dispose sentinel: in-flight poll responses after dispose never mutate state or reschedule', async () => {
    mockApi()
    const s = useRepoScan()
    void s.start(1, false)
    await vi.advanceTimersByTimeAsync(1500)
    s.dispose()
    gets[0].resolve({ data: { state: 'running', stage: 'docs', stages: ['docs'] } })
    await flush()
    expect(s.stateOf(1)).toMatchObject({ phase: 'running', hasProgress: false }) // merge skipped
    await vi.advanceTimersByTimeAsync(60_000)
    expect(api.get).toHaveBeenCalledTimes(1) // no revival
  })

  it('start is re-entrant while a run is live', async () => {
    mockApi()
    const s = useRepoScan()
    const p1 = s.start(1, false)
    const st = await s.start(1, true)
    expect(st).toMatchObject({ phase: 'running', force: false }) // guard returns the live state untouched
    expect(api.post).toHaveBeenCalledTimes(1)
    posts[0].resolve({ data: { files: 1, scv: { available: true, state: 'done', graph: true } } })
    expect((await p1)?.phase).toBe('done')
    await nextTick()
  })

  it('C1 pin: start on a row adopted as running returns the running state — never a terminal to present', async () => {
    // Page-load adopt made the row running while scanningId stayed null, so a click reaches
    // start(): it must short-circuit with the live running state (no POST, no terminal).
    // Repos.presentScan guards on exactly this (non done/skipped resolves are no-ops).
    mockApi()
    const s = useRepoScan()
    s.adopt([{ id: 9 }])
    gets[0].resolve({ data: { state: 'running', stage: 'docs', stages: ['cloning', 'docs'] } })
    await flush()
    expect(s.stateOf(9)?.phase).toBe('running')
    const st = await s.start(9, false)
    expect(st).toMatchObject({ phase: 'running', own: false })
    expect(api.post).not.toHaveBeenCalled()
  })

  it('surfaces the 25min sync-await cap neutrally and clears it when the POST settles', async () => {
    mockApi()
    const s = useRepoScan()
    const p = s.start(1, false)
    await vi.advanceTimersByTimeAsync(1500) // first poll fires, left pending — polling stays alive
    expect(api.get).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(25 * 60 * 1000 - 1501)
    expect(s.stateOf(1)?.waitCap).toBe(false)
    await vi.advanceTimersByTimeAsync(1) // 25min budget elapsed, POST still pending
    expect(s.stateOf(1)).toMatchObject({ phase: 'running', waitCap: true }) // neutral: not failed
    posts[0].resolve({ data: { files: 1, head: 'h', scv: { available: true, state: 'done', graph: true } } })
    expect(await p).toMatchObject({ phase: 'done', waitCap: false })
    expect(s.stateOf(1)?.waitCap).toBe(false)
  })
})
