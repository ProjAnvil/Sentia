// @vitest-environment jsdom
// UIUX-A (2026-11-15 review wave): the axios interceptor and the view-level
// catch each fire one toast for the SAME failed request within the same tick;
// the dedup merge counted both, so every operation failure rendered as "×2".
// The echo window fix: merges arriving within ECHO_WINDOW are echoes of one
// logical failure and must not increment the counter; a later repeat (a real
// second failure, ≥ human reaction time) still counts.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { toasts, toast } from '../feedback'

describe('toast dedup echo window (UIUX-A)', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    toasts.splice(0, toasts.length)
  })
  afterEach(() => vi.useRealTimers())

  it('same-tick double fire (interceptor + view catch) counts once', () => {
    toast('boom', 'error', 'SCV_RUN_FAILED')
    toast('boom', 'error', 'SCV_RUN_FAILED') // the view catch echo, same tick
    expect(toasts).toHaveLength(1)
    expect(toasts[0].count).toBe(1)
  })

  it('a real repeat after the echo window still counts', () => {
    toast('boom', 'error')
    vi.setSystemTime(Date.now() + 400)
    toast('boom', 'error')
    expect(toasts[0].count).toBe(2)
  })

  it('echo after an aged merge refreshes without recount', () => {
    // t=0: interceptor + its catch echo; t=400: a genuine retry pair.
    toast('boom', 'error')
    toast('boom', 'error')
    vi.setSystemTime(Date.now() + 400)
    toast('boom', 'error')
    toast('boom', 'error')
    expect(toasts).toHaveLength(1)
    expect(toasts[0].count).toBe(2)
  })
})
