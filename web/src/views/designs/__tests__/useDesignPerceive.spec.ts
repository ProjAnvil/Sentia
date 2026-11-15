// @vitest-environment jsdom
// useDesignPerceive.spec.ts — the batch perception state machine (design-auto-perception
// Task 14): dispatch → poll (1.5s first GET / 2s fixed / 4s→8s backoff / 2h budget → 30s
// heartbeat that never stops before terminal), append-retry, confirm-all, page-load adopt,
// dismiss-vs-polling, and the disposed sentinel. Driven with fake timers + manually
// resolved api deferreds routed by URL (the composable is presentation-free: no
// i18n/toast imports to mock). Created outside a component instance, so Vue warns about
// onUnmounted having no host instance; that warning is expected and silenced here
// (useRepoScan precedent).
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../../../api/http', () => ({ api: { get: vi.fn(), post: vi.fn() } }))

import { api } from '../../../api/http'
import { useAuth } from '../../../stores/auth'
import { currentProjectId } from '../../../stores/project'
import {
  useDesignPerceive,
  PERCEIVE_FIRST_POLL_MS,
  PERCEIVE_POLL_MS,
  PERCEIVE_SLOWDOWN_AFTER_MS,
  PERCEIVE_HEARTBEAT_MS,
} from '../useDesignPerceive'

let warnSpy: ReturnType<typeof vi.spyOn>
beforeEach(() => {
  vi.useFakeTimers()
  warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {})
  localStorage.clear()
  // Fresh pinia per test: the adoption key is user-scoped through the auth store
  // (final review I3); the default session has no user loaded, so unless a test sets
  // one the key falls back to the legacy kind-only shape.
  setActivePinia(createPinia())
  currentProjectId.value = 0
  ;(api.get as unknown as ReturnType<typeof vi.fn>).mockReset()
  ;(api.post as unknown as ReturnType<typeof vi.fn>).mockReset()
})
afterEach(() => {
  warnSpy.mockRestore()
  vi.useRealTimers()
  localStorage.clear()
})

// ---------- api mock: URL-routed deferred queues the tests settle by hand ----------
interface CallD {
  url: string
  body?: any
  resolve: (v: { data: any }) => void
  reject: (e?: unknown) => void
  settled: boolean
}
const calls: CallD[] = []
function mockApi() {
  calls.length = 0
  ;(api.get as unknown as ReturnType<typeof vi.fn>).mockImplementation((url: string) =>
    new Promise<{ data: any }>((resolve, reject) => calls.push({ url, resolve, reject, settled: false })))
  ;(api.post as unknown as ReturnType<typeof vi.fn>).mockImplementation((url: string, body?: any) =>
    new Promise<{ data: any }>((resolve, reject) => calls.push({ url, body, resolve, reject, settled: false })))
}
const pending = (url: string) => calls.filter((c) => !c.settled && c.url === url)
function settle(url: string, data: any, idx = 0) {
  const c = pending(url)[idx]
  if (!c) throw new Error(`no pending call for ${url} (idx ${idx})`)
  c.settled = true
  c.resolve({ data })
}
function fail(url: string, err: unknown, idx = 0) {
  const c = pending(url)[idx]
  if (!c) throw new Error(`no pending call for ${url} (idx ${idx})`)
  c.settled = true
  c.reject(err)
}
const bodies = (url: string) => calls.filter((c) => c.url === url).map((c) => c.body)
const countGets = (url: string) =>
  (api.get as unknown as ReturnType<typeof vi.fn>).mock.calls.filter(([u]: any[]) => u === url).length
const flush = () => vi.advanceTimersByTimeAsync(0)

// ---------- backend wire fixtures (server.go perceptionBatchViewDTO shape) ----------
function rv(p: Record<string, any>) {
  return { repo_id: 0, name: '', status: 'queued', task_id: 0, drafts: {}, draft_ids: {}, error: null, ...p }
}
function bv(state: string, repos: any[]) {
  const by: Record<string, number> = {}
  repos.forEach((r) => { by[r.status] = (by[r.status] || 0) + 1 })
  return { state, total: repos.length, by_state: by, repos }
}

describe('useDesignPerceive — dispatch / poll / terminal', () => {
  it('dispatch → optimistic running → first poll at 1.5s → done with zero drafts; polling stops at terminal', async () => {
    mockApi()
    const s = useDesignPerceive('enum')
    settle('/repos', [{ id: 1, name: 'repo-a' }, { id: 2, name: 'repo-b' }])
    await flush()
    expect(s.repos.value).toEqual([{ id: 1, name: 'repo-a' }, { id: 2, name: 'repo-b' }])
    expect(s.reposLoading.value).toBe(false)
    expect(s.phase.value).toBe('idle')

    void s.dispatch([1, 2])
    expect(s.phase.value).toBe('running') // optimistic, before the network
    expect(bodies('/perceive-batch')[0]).toEqual({ repo_ids: [1, 2], kinds: ['enum'] })
    settle('/perceive-batch', { batch_id: 7, accepted: [1, 2], skipped: [] })
    await flush()
    expect(localStorage.getItem('perceive.batch.enum')).toBe('7')

    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS - 1)
    expect(pending('/perception/batch/7').length).toBe(0) // the first poll lands only at 1.5s
    await vi.advanceTimersByTimeAsync(1)
    settle('/perception/batch/7', bv('running', [
      rv({ repo_id: 1, name: 'repo-a', status: 'running' }),
      rv({ repo_id: 2, name: 'repo-b', status: 'queued' }),
    ]))
    await flush()
    expect(s.phase.value).toBe('running')
    expect(s.perRepo.value).toEqual([
      { repo_id: 1, name: 'repo-a', status: 'running', drafts: 0, draft_ids: [], error: '' },
      { repo_id: 2, name: 'repo-b', status: 'queued', drafts: 0, draft_ids: [], error: '' },
    ])

    await vi.advanceTimersByTimeAsync(PERCEIVE_POLL_MS) // fixed 2s cadence
    settle('/perception/batch/7', bv('done', [
      rv({ repo_id: 1, name: 'repo-a', status: 'done' }),
      rv({ repo_id: 2, name: 'repo-b', status: 'done' }),
    ]))
    await flush()
    expect(s.phase.value).toBe('done')
    expect(s.summary.value).toEqual({ accepted: 2, skipped: [], drafts: 0, failed: 0 })
    await vi.advanceTimersByTimeAsync(60_000)
    expect(pending('/perception/batch/7').length).toBe(0) // terminal stopped the loop
  })

  it('terminal with drafts exposes kind-scoped draft_ids + summary; confirmAll posts them, returns counts, clears the stored batch', async () => {
    mockApi()
    const s = useDesignPerceive('database')
    void s.dispatch([1, 2])
    settle('/perceive-batch', { batch_id: 9, accepted: [1, 2], skipped: [{ repo_id: 3, reason: 'forbidden' }] })
    await flush()
    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS)
    settle('/perception/batch/9', bv('done', [
      rv({ repo_id: 1, name: 'a', status: 'done', drafts: { database: 2, enum: 4 }, draft_ids: { database: [11, 12], enum: [40] } }),
      rv({ repo_id: 2, name: 'b', status: 'done', drafts: { database: 1 }, draft_ids: { database: [13] } }),
    ]))
    await flush()
    expect(s.phase.value).toBe('done')
    expect(s.perRepo.value.map((r) => r.draft_ids)).toEqual([[11, 12], [13]]) // enum ids filtered out
    expect(s.summary.value).toEqual({ accepted: 2, skipped: [{ repo_id: 3, reason: 'forbidden' }], drafts: 3, failed: 0 })

    const p = s.confirmAll()
    expect(bodies('/designs/confirm-batch')[0]).toEqual({ items: [{ kind: 'database', ids: [11, 12, 13] }] })
    settle('/designs/confirm-batch', { confirmed: 2, skipped: 1, forbidden: [] })
    await expect(p).resolves.toEqual({ confirmed: 2, skipped: 1 })
    expect(localStorage.getItem('perceive.batch.database')).toBeNull()
    // the confirmed draft lists drain — a second call is a no-op (no request)
    expect(await s.confirmAll()).toBeNull()
    expect(bodies('/designs/confirm-batch').length).toBe(1)
  })

  it('confirmAll without terminal draft ids is a no-op returning null', async () => {
    mockApi()
    const s = useDesignPerceive('enum')
    expect(await s.confirmAll()).toBeNull()
    expect(bodies('/designs/confirm-batch').length).toBe(0)
  })

  it('partial_failed presents the retry summary; retryFailed appends with batch_id + failed repo ids, skipping merges across both 202s', async () => {
    mockApi()
    const s = useDesignPerceive('redis_key')
    void s.dispatch([1, 2, 3])
    settle('/perceive-batch', { batch_id: 5, accepted: [1, 2], skipped: [{ repo_id: 3, reason: 'forbidden' }] })
    await flush()
    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS)
    settle('/perception/batch/5', bv('partial_failed', [
      rv({ repo_id: 1, name: 'a', status: 'failed', error: 'boom' }),
      rv({ repo_id: 2, name: 'b', status: 'failed', error: 'bang' }),
    ]))
    await flush()
    expect(s.phase.value).toBe('partial_failed')
    expect(s.summary.value).toEqual({ accepted: 2, skipped: [{ repo_id: 3, reason: 'forbidden' }], drafts: 0, failed: 2 })
    expect(s.perRepo.value[0].error).toBe('boom')

    void s.retryFailed()
    expect(bodies('/perceive-batch')[1]).toEqual({ repo_ids: [1, 2], kinds: ['redis_key'], batch_id: 5 })
    // another session grabbed repo 2 first → it comes back skipped as running
    settle('/perceive-batch', { batch_id: 5, accepted: [1], skipped: [{ repo_id: 2, reason: 'running' }] })
    await flush()
    expect(s.phase.value).toBe('running')

    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS)
    settle('/perception/batch/5', bv('running', [rv({ repo_id: 1, status: 'running' }), rv({ repo_id: 2, status: 'running' })]))
    await flush()
    await vi.advanceTimersByTimeAsync(PERCEIVE_POLL_MS)
    settle('/perception/batch/5', bv('done', [
      rv({ repo_id: 1, name: 'a', status: 'done', drafts: { redis_key: 1 }, draft_ids: { redis_key: [41] } }),
      rv({ repo_id: 2, name: 'b', status: 'done' }),
    ]))
    await flush()
    expect(s.phase.value).toBe('done')
    // skipped = dispatch 202 ∪ retry 202; accepted = the latest 202's count
    expect(s.summary.value).toEqual({
      accepted: 1,
      skipped: [{ repo_id: 3, reason: 'forbidden' }, { repo_id: 2, reason: 'running' }],
      drafts: 1,
      failed: 0,
    })
  })

  it('dispatch rejection surfaces the backend code+message (BATCH_EMPTY) and never starts polling', async () => {
    mockApi()
    const s = useDesignPerceive('enum')
    const p = s.dispatch([1])
    fail('/perceive-batch', { response: { status: 400, data: { code: 'PERCEPTION_BATCH_EMPTY', error: 'perception batch empty' } } })
    await p // dispatch never rejects; the failure is state, not an exception
    expect(s.phase.value).toBe('failed')
    expect(s.error.value).toBe('perception batch empty')
    expect(s.errorCode.value).toBe('PERCEPTION_BATCH_EMPTY')
    expect(localStorage.getItem('perceive.batch.enum')).toBeNull()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(countGets('/perception/batch/7')).toBe(0)
    expect(pending('/perceive-batch').length).toBe(0)
  })

  it("dispatch('all') carries all:true plus the current project id; project 0 omits project_id", async () => {
    mockApi()
    currentProjectId.value = 3
    const s = useDesignPerceive('enum')
    void s.dispatch('all')
    expect(bodies('/perceive-batch')[0]).toEqual({ all: true, project_id: 3, kinds: ['enum'] })
    fail('/perceive-batch', { response: { status: 400, data: { code: 'PERCEPTION_BATCH_EMPTY', error: 'empty' } } })
    await flush()

    currentProjectId.value = 0
    const s2 = useDesignPerceive('redis_key')
    void s2.dispatch('all')
    expect(bodies('/perceive-batch')[1]).toEqual({ all: true, kinds: ['redis_key'] })
  })

  it('dispatch while a batch is live is a no-op (single flight)', async () => {
    mockApi()
    const s = useDesignPerceive('enum')
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 2, accepted: [1], skipped: [] })
    await flush()
    void s.dispatch([9])
    expect(bodies('/perceive-batch').length).toBe(1)
  })
})

describe('useDesignPerceive — poll cadence', () => {
  it('backs off 4s→8s after 3 consecutive failures and resets to 2s on success', async () => {
    mockApi()
    const s = useDesignPerceive('enum')
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 6, accepted: [1], skipped: [] })
    await flush()
    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS)
    fail('/perception/batch/6', new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(2000) // fails=1 → still 2s
    fail('/perception/batch/6', new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(2000) // fails=2 → still 2s
    fail('/perception/batch/6', new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(3999) // fails=3 → 4s backoff
    expect(pending('/perception/batch/6').length).toBe(0)
    await vi.advanceTimersByTimeAsync(1)
    fail('/perception/batch/6', new Error('x'))
    await flush()
    await vi.advanceTimersByTimeAsync(7999) // fails=4 → 8s cap
    expect(pending('/perception/batch/6').length).toBe(0)
    await vi.advanceTimersByTimeAsync(1)
    settle('/perception/batch/6', bv('running', [rv({ repo_id: 1, status: 'running' })]))
    await flush()
    await vi.advanceTimersByTimeAsync(1999) // success reset the cadence to 2s
    expect(pending('/perception/batch/6').length).toBe(0)
    await vi.advanceTimersByTimeAsync(1)
    expect(pending('/perception/batch/6').length).toBe(1)
  })

  it('past the 2h budget the cadence degrades to a 30s heartbeat that keeps polling to the eventual terminal', async () => {
    // auto-responding batch GET (running until flipped terminal): advancing a full 2h of
    // 2s polls one-by-one through deferreds would be unwieldy; the responder records fire
    // times so the cadence itself is asserted, grid alignment notwithstanding.
    let state: any = bv('running', [rv({ repo_id: 1, name: 'a', status: 'running' })])
    const firedAt: number[] = []
    calls.length = 0
    ;(api.get as unknown as ReturnType<typeof vi.fn>).mockImplementation((url: string) => {
      if (url === '/perception/batch/7') {
        firedAt.push(Date.now())
        return Promise.resolve({ data: state })
      }
      return new Promise<{ data: any }>(() => {}) // /repos stays pending, irrelevant here
    })
    ;(api.post as unknown as ReturnType<typeof vi.fn>).mockImplementation((url: string, body?: any) =>
      new Promise<{ data: any }>((resolve, reject) => calls.push({ url, body, resolve, reject, settled: false })))
    const s = useDesignPerceive('enum')
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 7, accepted: [1], skipped: [] })
    await flush()

    await vi.advanceTimersByTimeAsync(PERCEIVE_SLOWDOWN_AFTER_MS + 100)
    expect(s.pollSlowdown.value).toBe(true)
    expect(s.phase.value).toBe('running')
    const capIdx = firedAt.length - 1
    await vi.advanceTimersByTimeAsync(3 * PERCEIVE_HEARTBEAT_MS)
    const after = firedAt.slice(capIdx + 1)
    expect(after.length).toBeLessThanOrEqual(4) // 30s heartbeat, not the 2s cadence (~90 fires)
    expect(firedAt[firedAt.length - 1] - firedAt[firedAt.length - 2]).toBe(PERCEIVE_HEARTBEAT_MS)

    state = bv('done', [rv({ repo_id: 1, name: 'a', status: 'done', drafts: { enum: 1 }, draft_ids: { enum: [5] } })])
    await vi.advanceTimersByTimeAsync(2 * PERCEIVE_HEARTBEAT_MS)
    expect(s.phase.value).toBe('done') // the heartbeat delivered the terminal
    expect(s.summary.value?.drafts).toBe(1)
    const stopped = countGets('/perception/batch/7')
    await vi.advanceTimersByTimeAsync(120_000)
    expect(countGets('/perception/batch/7')).toBe(stopped) // terminal stopped the loop
  })
})

describe('useDesignPerceive — adopt on mount', () => {
  it('adopts a stored running batch: resumes polling and presents the terminal summary (id kept while drafts are unconfirmed)', async () => {
    mockApi()
    localStorage.setItem('perceive.batch.enum', '12')
    const s = useDesignPerceive('enum')
    settle('/perception/batch/12', bv('running', [rv({ repo_id: 1, name: 'a', status: 'running' })]))
    await flush()
    expect(s.phase.value).toBe('running')
    expect(s.stripVisible.value).toBe(true)
    settle('/repos', [])
    await vi.advanceTimersByTimeAsync(PERCEIVE_POLL_MS) // the adopt GET was the first fetch; next at 2s
    settle('/perception/batch/12', bv('done', [rv({ repo_id: 1, name: 'a', status: 'done', drafts: { enum: 2 }, draft_ids: { enum: [21, 22] } })]))
    await flush()
    expect(s.phase.value).toBe('done')
    expect(s.summary.value?.drafts).toBe(2)
    expect(localStorage.getItem('perceive.batch.enum')).toBe('12')
  })

  it('adopts a stored partial_failed batch: retry state presented and one poll round settles it back at terminal', async () => {
    mockApi()
    localStorage.setItem('perceive.batch.enum', '14')
    const s = useDesignPerceive('enum')
    settle('/perception/batch/14', bv('partial_failed', [rv({ repo_id: 1, name: 'a', status: 'failed', error: 'x' })]))
    await flush()
    expect(s.phase.value).toBe('partial_failed')
    expect(s.summary.value?.failed).toBe(1)
    await vi.advanceTimersByTimeAsync(PERCEIVE_POLL_MS) // resume poll fires (a retry may be in flight elsewhere)
    settle('/perception/batch/14', bv('partial_failed', [rv({ repo_id: 1, name: 'a', status: 'failed', error: 'x' })]))
    await flush()
    expect(s.phase.value).toBe('partial_failed') // loop settled at the same terminal
    await vi.advanceTimersByTimeAsync(60_000)
    expect(pending('/perception/batch/14').length).toBe(0)
  })

  it('adopt of a terminal done batch with no remaining drafts clears the stored id and stays idle', async () => {
    mockApi()
    localStorage.setItem('perceive.batch.enum', '13')
    const s = useDesignPerceive('enum')
    settle('/perception/batch/13', bv('done', [rv({ repo_id: 1, status: 'done' })]))
    await flush()
    expect(s.phase.value).toBe('idle')
    expect(s.summary.value).toBeNull()
    expect(localStorage.getItem('perceive.batch.enum')).toBeNull()
  })

  it('adopt of a stale batch id (404) drops the stored id silently', async () => {
    mockApi()
    localStorage.setItem('perceive.batch.enum', '99')
    const s = useDesignPerceive('enum')
    fail('/perception/batch/99', { response: { status: 404, data: { code: 'PERCEPTION_BATCH_NOT_FOUND' } } })
    await flush()
    expect(s.phase.value).toBe('idle')
    expect(localStorage.getItem('perceive.batch.enum')).toBeNull()
  })
})

describe('useDesignPerceive — strip visibility & lifecycle', () => {
  it('dismissStrip only hides the UI: polling continues to terminal and applies it while hidden; restoreStrip re-shows', async () => {
    mockApi()
    const s = useDesignPerceive('enum')
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 3, accepted: [1], skipped: [] })
    await flush()
    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS)
    settle('/perception/batch/3', bv('running', [rv({ repo_id: 1, status: 'running' })]))
    await flush()
    s.dismissStrip()
    expect(s.stripVisible.value).toBe(false)
    s.restoreStrip()
    expect(s.stripVisible.value).toBe(true)
    s.dismissStrip()
    await vi.advanceTimersByTimeAsync(PERCEIVE_POLL_MS) // the dismiss did not touch the loop
    settle('/perception/batch/3', bv('done', [rv({ repo_id: 1, status: 'done', drafts: { enum: 1 }, draft_ids: { enum: [77] } })]))
    await flush()
    expect(s.phase.value).toBe('done')
    expect(s.summary.value?.drafts).toBe(1)
    expect(localStorage.getItem('perceive.batch.enum')).toBe('3') // unconfirmed drafts stay adoptable
  })

  it('dismissing the summary after confirmAll drops the finished batch state entirely', async () => {
    mockApi()
    const s = useDesignPerceive('enum')
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 8, accepted: [1], skipped: [] })
    await flush()
    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS)
    settle('/perception/batch/8', bv('done', [rv({ repo_id: 1, status: 'done', drafts: { enum: 1 }, draft_ids: { enum: [51] } })]))
    await flush()
    const p = s.confirmAll()
    settle('/designs/confirm-batch', { confirmed: 1, skipped: 0, forbidden: [] })
    await p
    s.dismissStrip()
    expect(s.phase.value).toBe('idle')
    expect(s.summary.value).toBeNull()
    expect(s.perRepo.value).toEqual([])
    expect(localStorage.getItem('perceive.batch.enum')).toBeNull()
  })

  it('component unmount stops every timer (no polling leak); the stored id survives for the next adopt', async () => {
    mockApi()
    let s!: ReturnType<typeof useDesignPerceive>
    const wrapper = mount({ setup() { s = useDesignPerceive('enum'); return () => null } })
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 4, accepted: [1], skipped: [] })
    await flush()
    await vi.advanceTimersByTimeAsync(PERCEIVE_FIRST_POLL_MS)
    settle('/perception/batch/4', bv('running', [rv({ repo_id: 1, status: 'running' })]))
    await flush()
    wrapper.unmount()
    const before = countGets('/perception/batch/4')
    await vi.advanceTimersByTimeAsync(120_000)
    expect(countGets('/perception/batch/4')).toBe(before) // disposed sentinel cut the revival chain
    expect(localStorage.getItem('perceive.batch.enum')).toBe('4')
  })
})

describe('useDesignPerceive — user-scoped adoption key (final review I3)', () => {
  it('a signed-in user stores, adopts and clears under perceive.batch.<userId>.<kind>', async () => {
    mockApi()
    useAuth().user = { id: 42, name: 'u' }
    const s = useDesignPerceive('enum')
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 6, accepted: [1], skipped: [] })
    await flush()
    expect(localStorage.getItem('perceive.batch.42.enum')).toBe('6')
    expect(localStorage.getItem('perceive.batch.enum')).toBeNull() // the legacy key is never written
    s.dispose() // stop the first session's poller; the story continues from the stored key

    // adopt on a fresh mount of the same user resumes from the user-scoped key
    const s2 = useDesignPerceive('enum')
    settle('/perception/batch/6', bv('running', [rv({ repo_id: 1, status: 'running' })]))
    await flush()
    expect(s2.phase.value).toBe('running')

    // confirmAll clears the user-scoped key (the batch story is told)
    await vi.advanceTimersByTimeAsync(PERCEIVE_POLL_MS)
    settle('/perception/batch/6', bv('done', [rv({ repo_id: 1, status: 'done', drafts: { enum: 1 }, draft_ids: { enum: [9] } })]))
    await flush()
    const p = s2.confirmAll()
    settle('/designs/confirm-batch', { confirmed: 1, skipped: 0, forbidden: [] })
    await p
    expect(localStorage.getItem('perceive.batch.42.enum')).toBeNull()
  })

  it("another user's stored batch is not adopted: only the session user's key is read", async () => {
    mockApi()
    localStorage.setItem('perceive.batch.7.enum', '12')
    localStorage.setItem('perceive.batch.enum', '13')
    useAuth().user = { id: 42, name: 'u' }
    const s = useDesignPerceive('enum')
    await flush()
    expect(s.phase.value).toBe('idle') // neither the other user's key nor the legacy key was adopted
    expect(countGets('/perception/batch/12')).toBe(0)
    expect(countGets('/perception/batch/13')).toBe(0)
    expect(localStorage.getItem('perceive.batch.7.enum')).toBe('12') // untouched
  })

  it('no user id loaded yet (null user, or a user object without id) falls back to the kind-only key', async () => {
    mockApi()
    // null user (auth fetch still in flight at mount)
    const s = useDesignPerceive('enum')
    void s.dispatch([1])
    settle('/perceive-batch', { batch_id: 3, accepted: [1], skipped: [] })
    await flush()
    expect(localStorage.getItem('perceive.batch.enum')).toBe('3')

    // a user object without a numeric id keeps the fallback (id 0 is equally not-a-user)
    useAuth().user = { is_admin: true }
    const s2 = useDesignPerceive('enum')
    expect(s2.phase.value).toBe('idle')
    await vi.advanceTimersByTimeAsync(0)
    settle('/perception/batch/3', bv('running', [rv({ repo_id: 1, status: 'running' })]))
    await flush()
    expect(s2.phase.value).toBe('running') // the kind-only key was read and the batch adopted
  })
})
