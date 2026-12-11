// @vitest-environment jsdom
// Audit.spec.ts — platform hardening T5: the audit page's time-range filter moves
// from a client-side select over loaded rows to SERVER-SIDE since quick chips
// (today / last 7 days / last 30 days / all) written into GET /audit?since=<RFC3339>.
// Pins:
//   - four chips render with the existing audit.* i18n keys (zh + en parity);
//   - default (all) loads /audit with NO since param — keyset behavior unchanged;
//   - picking a chip REFETCHES with params.since set to an RFC3339 instant at the
//     chip's boundary (local midnight for today, now-Nd otherwise), tolerance ±2min;
//   - switching back to all refetches without since;
//   - load-older carries since together with the before_id keyset cursor.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn(), patch: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn() }))

import { api } from '../../api/http'
import Audit from '../Audit.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

const row = (id: number, ts: string) => ({ id, ts, user_name: 'u', action: 'repo.create', entity_type: 'repo', entity_id: id, detail: '' })

beforeEach(() => {
  vi.clearAllMocks()
  apiGet.mockImplementation((url: string, cfg?: any) => {
    const p = cfg?.params || {}
    if (p.before_id) return Promise.resolve({ data: [row(p.before_id - 1, '2026-11-01T00:00:00Z')] })
    return Promise.resolve({ data: [row(30, '2026-11-16T10:00:00Z'), row(20, '2026-11-16T08:00:00Z'), row(10, '2026-11-16T06:00:00Z')] })
  })
})

const mountPage = () => mount(Audit, { global: { plugins: [i18n] } })
const chip = (w: ReturnType<typeof mount>, text: string) =>
  w.findAll('button').find((b) => b.text() === text)!

const calls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/audit')
const lastParams = () => calls().at(-1)![1]?.params || {}

// The since an RFC3339 chip writes must sit within ±2min of the expected boundary.
function expectSinceNear(actual: unknown, expectedMs: number) {
  expect(typeof actual).toBe('string')
  expect(String(actual)).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/)
  const diff = Math.abs(new Date(String(actual)).getTime() - expectedMs)
  if (diff > 2 * 60 * 1000) throw new Error(`since ${actual} is ${diff}ms from the expected boundary`)
}

describe('Audit — server-side since quick chips (platform hardening T5)', () => {
  it('renders the four chips (all/today/last 7 days/last 30 days); the range select is gone', async () => {
    const w = mountPage()
    await flushPromises()
    for (const text of ['全部', '今天', '近 7 天', '近 30 天']) {
      expect(chip(w, text), text).toBeTruthy()
    }
    // the old client-side range select (audit.timeRange) no longer renders
    expect(w.findAll('select').some((s) => (s.element.closest('label')?.textContent || '').includes('时间范围'))).toBe(false)
  })

  it('default load fetches /audit WITHOUT since (keyset behavior unchanged)', async () => {
    const w = mountPage()
    await flushPromises()
    expect(calls().length).toBeGreaterThan(0)
    expect(lastParams().since).toBeUndefined()
    expect(w.text()).toContain('3') // filterScope count over the loaded 3 rows
  })

  it('last 7 days refetches with since ~ now-7d; last 30 days with since ~ now-30d; today with since = local midnight', async () => {
    const w = mountPage()
    await flushPromises()
    await chip(w, '近 7 天').trigger('click')
    await flushPromises()
    expect(calls().length).toBe(2)
    expectSinceNear(lastParams().since, Date.now() - 7 * 86400000)

    await chip(w, '近 30 天').trigger('click')
    await flushPromises()
    expect(calls().length).toBe(3)
    expectSinceNear(lastParams().since, Date.now() - 30 * 86400000)

    await chip(w, '今天').trigger('click')
    await flushPromises()
    const now = new Date()
    expectSinceNear(lastParams().since, new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime())
  })

  it('switching back to all refetches without since', async () => {
    const w = mountPage()
    await flushPromises()
    await chip(w, '近 7 天').trigger('click')
    await flushPromises()
    expect(lastParams().since).toBeDefined()
    await chip(w, '全部').trigger('click')
    await flushPromises()
    expect(calls().length).toBe(3)
    expect(lastParams().since).toBeUndefined()
  })

  it('load-older carries since together with the before_id keyset cursor', async () => {
    const w = mountPage()
    await flushPromises()
    await chip(w, '近 7 天').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === '加载更早的记录')!.trigger('click')
    await flushPromises()
    const p = lastParams()
    expect(p.before_id).toBe(10) // smallest id currently loaded
    expectSinceNear(p.since, Date.now() - 7 * 86400000)
  })
})
