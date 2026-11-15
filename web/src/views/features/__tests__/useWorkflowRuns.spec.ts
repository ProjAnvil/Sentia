// @vitest-environment jsdom
// useWorkflowRuns.spec.ts (batch3 task E step 11): the workflow layer on the ctx —
// (1) the pure diff classification (classifyNodeChange / runTerminalTone: the
// onNodeChanged/onRunChanged decision cores, including the done-flap suppression),
// (2) the page-load baseline reset + polling sync through the direct pageData watch,
// (3) a poll cycle diffing node/run transitions into toasts + the terminal reload
// with no false diffs on a repeat cycle, (4) refreshAfterOp's two modes
// (polling tick vs full load), (5) the action set (start/pause/resume/decide incl.
// the B4:SR shard encoding/rerun/branch) and the E4 pin helpers.
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { computed, defineComponent, h, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import type { FeatureDetailCtx } from '../useFeatureDetail'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({
  toast: vi.fn(),
  promptDialog: vi.fn(async () => null),
}))

import { useWorkflowRuns, classifyNodeChange, runTerminalTone } from '../useWorkflowRuns'
import { api } from '../../../api/http'
import { toast, promptDialog } from '../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// minimal ctx fixture: the field set useWorkflowRuns destructures
function makeCtx(f: { runs?: any[]; nodes?: Record<number, any[]>; canWrite?: boolean; canConfirm?: boolean } = {}) {
  return {
    fid: computed(() => '7'),
    runs: ref<any[]>(f.runs ?? []),
    nodes: ref<Record<number, any[]>>(f.nodes ?? {}),
    canWrite: computed(() => f.canWrite ?? true),
    canConfirm: computed(() => f.canConfirm ?? true),
    load: vi.fn(),
    pageData: ref<any>(null),
    activeRun: ref<number | null>(null),
  }
}

function mountWf(ctx: ReturnType<typeof makeCtx>) {
  let wf: ReturnType<typeof useWorkflowRuns> | undefined
  const Harness = defineComponent({
    setup() {
      wf = useWorkflowRuns(ctx as unknown as FeatureDetailCtx)
      return () => h('div')
    },
  })
  mount(Harness, { global: { plugins: [i18n] } })
  return wf!
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('classifyNodeChange (onNodeChanged decision core)', () => {
  it('progression → done announces; a done flap stays silent', () => {
    expect(classifyNodeChange('pending', 'done')).toBe('done')
    expect(classifyNodeChange('running', 'done')).toBe('done')
    expect(classifyNodeChange('waiting_gate', 'done')).toBe('done')
    expect(classifyNodeChange('done', 'pending')).toBeNull() // flap back: not announced
    expect(classifyNodeChange('done', 'done')).toBeNull()
  })

  it('failed / rejected / waiting_gate key off the landing state alone', () => {
    expect(classifyNodeChange('running', 'failed')).toBe('failed')
    expect(classifyNodeChange('done', 'failed')).toBe('failed')
    expect(classifyNodeChange('waiting_gate', 'rejected')).toBe('rejected')
    expect(classifyNodeChange('pending', 'waiting_gate')).toBe('gate')
    expect(classifyNodeChange('running', 'running')).toBeNull()
    expect(classifyNodeChange('pending', 'pending')).toBeNull()
  })
})

describe('runTerminalTone (onRunChanged decision core)', () => {
  it('done → success toast + reload; failed/rejected → error; anything else not terminal', () => {
    expect(runTerminalTone('done')).toBe('success')
    expect(runTerminalTone('failed')).toBe('error')
    expect(runTerminalTone('rejected')).toBe('error')
    expect(runTerminalTone('running')).toBeNull()
    expect(runTerminalTone('paused')).toBeNull()
    expect(runTerminalTone('waiting_gate')).toBeNull()
  })
})

describe('useWorkflowRuns composable', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('page load: pageData watch resets baselines and starts polling only while a run is active', async () => {
    vi.useFakeTimers()
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/features/7/runs') return Promise.resolve({ data: [{ id: 5, status: 'done' }] })
      return Promise.resolve({ data: [] })
    })
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    // terminal-only page: polling must not start (timer advances fire no requests)
    ctx.pageData.value = { f: {} }
    ctx.runs.value = [{ id: 5, status: 'done' }]
    ctx.nodes.value = { 5: [{ node_id: 'B1', step: 1, status: 'done' }] }
    await flushPromises()
    await vi.advanceTimersByTimeAsync(30_000)
    expect(api.get).not.toHaveBeenCalled()
    expect(wf.degraded.value).toBe(false)
    expect(wf.activeRunRow.value).toBeNull()
  })

  it('poll diff: node and run transitions toast, terminal runs reload, repeat cycles stay silent', async () => {
    vi.useFakeTimers()
    let runStatus = 'waiting_gate'
    let b4 = 'waiting_gate'
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/features/7/runs') return Promise.resolve({ data: [{ id: 5, status: runStatus }] })
      if (path === '/runs/5/nodes') {
        return Promise.resolve({ data: [
          { node_id: 'B1', step: 1, status: 'done' },
          { node_id: 'B4', step: 2, status: b4 },
        ] })
      }
      return Promise.resolve({ data: [] })
    })
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    // initial landing: run waiting_gate + B4 waiting_gate → baselines + polling starts
    ctx.pageData.value = { f: {} }
    ctx.runs.value = [{ id: 5, status: 'waiting_gate' }]
    ctx.nodes.value = { 5: [{ node_id: 'B1', step: 1, status: 'done' }, { node_id: 'B4', step: 2, status: 'waiting_gate' }] }
    ctx.activeRun.value = 5
    await flushPromises()

    // next cycle: B4 clears the gate, run lands done
    runStatus = 'done'
    b4 = 'done'
    await vi.advanceTimersByTimeAsync(5_000)
    expect(toast).toHaveBeenCalledWith('Run #5：B4 已完成', 'success')
    expect(toast).toHaveBeenCalledWith('Run #5 已完成', 'success')
    expect(ctx.load).toHaveBeenCalledTimes(1) // terminal → one full reload

    // repeat cycle with identical statuses: no false diffs, no extra toasts
    const calls = (toast as ReturnType<typeof vi.fn>).mock.calls.length
    await vi.advanceTimersByTimeAsync(5_000)
    expect((toast as ReturnType<typeof vi.fn>).mock.calls.length).toBe(calls)
    expect(wf.activeRunRow.value?.id).toBe(5)
  })

  it('node failure announces the error tier; the run stays non-terminal (no reload)', async () => {
    vi.useFakeTimers()
    let b3 = 'running'
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/features/7/runs') return Promise.resolve({ data: [{ id: 5, status: 'running' }] })
      if (path === '/runs/5/nodes') return Promise.resolve({ data: [{ node_id: 'B3', step: 1, status: b3 }] })
      return Promise.resolve({ data: [] })
    })
    const ctx = makeCtx()
    mountWf(ctx)
    ctx.pageData.value = { f: {} }
    ctx.runs.value = [{ id: 5, status: 'running' }]
    ctx.nodes.value = { 5: [{ node_id: 'B3', step: 1, status: 'running' }] }
    ctx.activeRun.value = 5
    await flushPromises() // the activeRun switch (null→5) silently lands the baseline
    b3 = 'failed'
    await vi.advanceTimersByTimeAsync(5_000)
    expect(toast).toHaveBeenCalledWith('Run #5：B3 执行失败', 'error')
    expect(ctx.load).not.toHaveBeenCalled() // run still running: no terminal reload
  })

  it('refreshAfterOp: polling tick while live, full load when idle; autoRefresh off stops polling', async () => {
    vi.useFakeTimers()
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/features/7/runs') return Promise.resolve({ data: [{ id: 5, status: 'running' }] })
      if (path === '/runs/5/nodes') return Promise.resolve({ data: [{ node_id: 'B3', step: 1, status: 'running' }] })
      return Promise.resolve({ data: [] })
    })
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    ctx.pageData.value = { f: {} }
    ctx.runs.value = [{ id: 5, status: 'running' }]
    ctx.nodes.value = { 5: [] }
    ctx.activeRun.value = 5
    await flushPromises()
    const before = (api.get as ReturnType<typeof vi.fn>).mock.calls.length

    // live polling: one immediate tick (runs refetched), no full load
    wf.refreshAfterOp()
    await flushPromises()
    expect((api.get as ReturnType<typeof vi.fn>).mock.calls.length).toBeGreaterThan(before)
    expect(ctx.load).not.toHaveBeenCalled()

    // opt-out stops polling; the same call now full-reloads
    wf.autoRefresh.value = false
    await flushPromises()
    wf.refreshAfterOp()
    expect(ctx.load).toHaveBeenCalledTimes(1)
  })

  it('pause/resume: toasts + refresh; resume restores polling immediately', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/features/7/runs') return Promise.resolve({ data: [{ id: 5, status: 'waiting_gate' }] })
      if (path === '/runs/5/nodes') return Promise.resolve({ data: [] })
      return Promise.resolve({ data: [] })
    })
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    ctx.runs.value = [{ id: 5, status: 'waiting_gate' }]
    ctx.activeRun.value = 5
    await wf.pause()
    expect(api.post).toHaveBeenCalledWith('/runs/5/pause')
    expect(toast).toHaveBeenCalledWith('Run #5 已暂停，可随时恢复', 'success')
    expect(ctx.load).toHaveBeenCalledTimes(1) // idle polling → full reload path

    ctx.runs.value = [{ id: 5, status: 'paused' }]
    await wf.resume()
    expect(api.post).toHaveBeenCalledWith('/runs/5/resume')
    expect(toast).toHaveBeenCalledWith('Run #5 已恢复，从断点继续', 'success')
  })

  it('start: launches the run, toasts and enters polling (immediate tick)', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/features/7/runs') return Promise.resolve({ data: [{ id: 9, status: 'running' }] })
      if (path === '/runs/9/nodes') return Promise.resolve({ data: [] })
      return Promise.resolve({ data: [] })
    })
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    await wf.start()
    expect(api.post).toHaveBeenCalledWith('/features/7/runs', {})
    expect(toast).toHaveBeenCalledWith('workflow 已启动', 'success')
    expect(api.get).toHaveBeenCalledWith('/features/7/runs', { _silent: true }) // polling tick fired
  })

  it('decide: approve posts directly; reject prompts and carries the B4:SR shard encoding', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    ctx.runs.value = [{ id: 5, status: 'waiting_gate' }]
    ctx.activeRun.value = 5

    await wf.decide(5, 'B7', true)
    expect(api.post).toHaveBeenCalledWith('/runs/5/nodes/B7/approve', { comment: '确认' })

    ;(promptDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce('覆盖不足')
    wf.rejectTargets.value['B4'] = 'B4'
    wf.rejectSRs.value['B4'] = 11
    await wf.decide(5, 'B4', false)
    expect(api.post).toHaveBeenCalledWith('/runs/5/nodes/B4/reject', { comment: '覆盖不足', reject_target: 'B4:SR11' })

    // cancelled prompt sends nothing
    await wf.decide(5, 'B4', false)
    expect(api.post).toHaveBeenCalledTimes(2)
  })

  it('rerun / branch: posts and refreshes; branch toasts the forked run id', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { run_id: 12 } })
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    ctx.runs.value = [{ id: 5, status: 'failed' }]
    ctx.activeRun.value = 5
    await wf.rerun(5, 'B3')
    expect(api.post).toHaveBeenCalledWith('/runs/5/nodes/B3/rerun')
    expect(ctx.load).toHaveBeenCalledTimes(1)
    await wf.branch(5, 'B3')
    expect(api.post).toHaveBeenCalledWith('/runs/5/nodes/B3/branch')
    expect(toast).toHaveBeenCalledWith('已分叉为 Run #12', 'success')
  })

  it('E4 pins + stepper helpers: tplPinsTitle / activeSpecPin / nodesBefore / stepClass', () => {
    const ctx = makeCtx()
    const wf = mountWf(ctx)
    const pinned = { id: 5, status: 'paused', template_versions: JSON.stringify({ spec: { name: 'spec', version: 3 }, plan: { name: 'plan', version: 2 } }) }
    ctx.runs.value = [pinned]
    ctx.activeRun.value = 5
    ctx.nodes.value = { 5: [
      { node_id: 'B1', step: 1, status: 'done' },
      { node_id: 'B4', step: 2, status: 'waiting_gate' },
      { node_id: 'B5', step: 3, status: 'failed' },
    ] }
    expect(wf.activeSpecPin.value).toBe(3)
    expect(wf.tplPinsTitle(pinned)).toBe('模板 pin：spec@v3 · plan@v2')
    expect(wf.tplPinsTitle({ id: 6, status: 'done' })).toBe('')
    expect(wf.nodesBefore(ctx.nodes.value[5][1]).map((n: any) => n.node_id)).toEqual(['B1'])
    expect(wf.stepClass({ status: 'done' })).toBe('step-success')
    expect(wf.stepClass({ status: 'failed' })).toBe('step-error')
    // waiting_gate renders step-warning, shared by the plain and paused-run presentations
    expect(wf.stepClass({ status: 'waiting_gate' })).toBe('step-warning')
    expect(wf.stepClass({ status: 'pending' })).toBe('')
  })
})
