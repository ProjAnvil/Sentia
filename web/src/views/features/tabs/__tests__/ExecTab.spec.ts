// @vitest-environment jsdom
// ExecTab.spec.ts (batch3 task E step 3): the executions tab as a self-contained
// props-style component (ArchiveTab pattern) — loading spinner, inline error +
// retry, empty state with the create-pipeline entry emitted upward, rows filtered
// client-side by feature_id, row click navigating to PipelineDetail, and the 5s
// polling lifecycle owned by the tab (mount starts, unmount stops). api/http is
// mocked so the REAL api/pipelines module runs: the request must keep its exact
// { _silent, _skipProject } shape (T7 pattern).
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
// human-key cutover: the tab reads the page's :pkey for the nested pipeline route
const routeMock = vi.hoisted(() => ({ params: { pkey: 'P0001' }, query: {} as Record<string, string> }))
vi.mock('vue-router', () => ({ useRouter: () => routerMock, useRoute: () => routeMock }))

import ExecTab from '../ExecTab.vue'
import { api } from '../../../../api/http'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const p = (id: number, feature_id: number, status = 'running', stage = 'coding') => ({
  id, key: `PL${String(id).padStart(4, '0')}`, feature_id, status, stage, branch_name: `feat/${id}-branch`, created_at: '2026-11-14 09:30',
})

function mountTab(featureId: number | string = 7) {
  return mount(ExecTab, { props: { featureId }, global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('ExecTab', () => {
  it('loading: spinner while the silent list request is in flight; exact request shape', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockReturnValue(new Promise(() => {}))
    const w = mountTab()
    await nextTick() // onMounted flips execLoading; the re-render lands on the next tick
    expect(w.find('.loading.loading-spinner').exists()).toBe(true)
    // T7 handoff: the real pipelines module must issue exactly one call with the polling markers
    expect(api.get).toHaveBeenCalledTimes(1)
    expect(api.get).toHaveBeenCalledWith('/pipelines', { _silent: true, _skipProject: true })
    w.unmount()
  })

  it('error: inline copy + retry refetches and recovers', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'socket hang up' })
    const w = mountTab()
    await flushPromises()
    const err = w.find('p.text-error')
    expect(err.exists()).toBe(true)
    expect(err.text()).toContain('执行列表加载失败')
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { pipelines: [p(5, 7)] } })
    await err.find('button').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(2)
    expect(w.find('p.text-error').exists()).toBe(false)
    expect(w.text()).toContain('PL0005')
    w.unmount()
  })

  it('empty: dashed copy line + create entry emits openCreate (shell routes to /pipelines/new?feature=)', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { pipelines: [] } })
    const w = mountTab()
    await flushPromises()
    // jsdom's selector engine rejects the `/` in text-base-content/40 — locate by copy instead
    const empty = w.findAll('p').find((x) => x.text().includes('该业务需求还没有执行流水线'))
    expect(empty).toBeDefined()
    expect(empty!.text()).toContain('将定稿的 spec 派发给 Agent')
    const btn = empty!.find('button')
    expect(btn.text()).toBe('新建流水线')
    await btn.trigger('click')
    // the navigation itself stays in the shell (original entry: /pipelines/new?feature=<fid>)
    expect(w.emitted('openCreate')).toHaveLength(1)
    expect(routerMock.push).not.toHaveBeenCalled()
    w.unmount()
  })

  it('rows: client-side feature_id filter, row content, click and Enter navigate to PipelineDetail', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({
      data: { pipelines: [p(5, 7, 'success', 'reporting'), p(9, 42)] }, // 42 = another feature, must be filtered out
    })
    const w = mountTab()
    await flushPromises()
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('PL0005')
    expect(rows[0].text()).toContain('feat/5-branch')
    expect(rows[0].text()).toContain('成功') // pipelineStatusName('success')
    // 4 stage dots per row (PIPELINE_STAGES)
    expect(rows[0].findAll('.status')).toHaveLength(4)

    await rows[0].trigger('click')
    expect(routerMock.push).toHaveBeenCalledWith('/projects/P0001/pipelines/PL0005')
    routerMock.push.mockClear()
    await rows[0].trigger('keydown', { key: 'Enter' })
    expect(routerMock.push).toHaveBeenCalledWith('/projects/P0001/pipelines/PL0005')
    w.unmount()
  })

  it('polling: mount starts the 5s cycle (silent refetch), tab unmount stops it', async () => {
    vi.useFakeTimers()
    try {
      ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { pipelines: [p(5, 7)] } })
      const w = mountTab()
      await flushPromises()
      expect(api.get).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(5000)
      expect(api.get).toHaveBeenCalledTimes(2) // silent poll: no loading flip, same list
      expect(w.find('.loading.loading-spinner').exists()).toBe(false)
      w.unmount()
      await vi.advanceTimersByTimeAsync(15000)
      expect(api.get).toHaveBeenCalledTimes(2) // unmounted: the cycle stopped
    } finally {
      vi.useRealTimers()
    }
  })
})
