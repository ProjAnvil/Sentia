// @vitest-environment jsdom
// Implementation.page.spec.ts — the 2026-11-22 runs-list redesign. Pins the page contract:
//   - 11 backend statuses collapse into the filter vocabulary: live (queued→reporting +
//     paused) / review (waiting_review) / done (success/failed/cancelled/rejected);
//   - ?status= seeds the filter and filter flips mirror it back (shareable);
//   - card copy: sr_title > feature_title fallback, +n/−m summary parsed from diff_stat;
//   - card = entry: row click resolves pipelineUrl and navigates; the dispatch entry is
//     a DeniedButton (entity:write) routing to /implementation/new;
//   - 10s polling starts only when a live row exists.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/pipelines', () => ({
  listPipelines: vi.fn(),
}))
vi.mock('../../ui/entityKeys', () => ({
  pipelineUrl: vi.fn(async (id: number) => `/projects/P0001/pipelines/PL000${id}`),
}))
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn(), back: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))
vi.mock('../../ui/usePolling', () => ({
  usePolling: vi.fn(() => ({ start: vi.fn(), stop: vi.fn(), tick: vi.fn(), active: { value: false }, degraded: { value: false } })),
}))

import { listPipelines } from '../../api/pipelines'
import { usePolling } from '../../ui/usePolling'
import Implementation from '../Implementation.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const listMock = listPipelines as unknown as ReturnType<typeof vi.fn>

const run = (id: number, over: Record<string, any> = {}) => ({
  id,
  key: `PL000${id}`,
  feature_id: 1,
  feature_title: '对公账户余额查询',
  sr_title: id === 1 ? '余额查询读路径收敛' : '',
  sr_key: id === 1 ? 'SR0001' : '',
  repo_name: 'core-banking',
  branch_name: `sentia/feature-1-${id}`,
  executor: 'claude',
  created_by: 'pm',
  status: 'coding',
  stage: 'coding',
  spec_version: 2,
  diff_stat: '',
  created_at: '2026-11-22T10:00:00Z',
  ...over,
})

const doneRun = (id: number, over: Record<string, any> = {}) =>
  run(id, { status: 'success', diff_stat: JSON.stringify([{ path: 'a.go', add: 10, del: 2 }, { path: 'b.go', add: 4, del: 0 }]), ...over })

function mountPage(rows: any[], query: Record<string, string> = {}) {
  routeMock.query = query
  listMock.mockResolvedValue({ data: { pipelines: rows, summary: {} } })
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(Implementation, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  routeMock.query = {}
})

describe('Implementation — runs list (2026-11-22 redesign)', () => {
  it('renders one card per run with the shard-title fallback and status badge', async () => {
    const w = mountPage([run(1), run(2, { sr_title: '', status: 'waiting_review' })])
    await flushPromises()
    const cards = w.findAll('.card.cursor-pointer')
    expect(cards).toHaveLength(2)
    expect(cards[0].text()).toContain('余额查询读路径收敛')
    expect(cards[0].text()).toContain('SR0001')
    expect(cards[1].text()).toContain('对公账户余额查询') // sr empty → feature title
    w.unmount()
  })

  it('terminal runs show the +n/−m summary parsed from diff_stat; live runs show the in-progress spinner line', async () => {
    const w = mountPage([run(1), doneRun(2)])
    await flushPromises()
    const cards = w.findAll('.card.cursor-pointer')
    expect(cards[0].text()).toContain('进行中')
    expect(cards[1].text()).toContain('+14')
    expect(cards[1].text()).toContain('−2')
    expect(cards[1].text()).toContain('2 个文件')
    w.unmount()
  })

  it('?status= seeds the filter; the chips mirror the query back', async () => {
    const w = mountPage([run(1), doneRun(2), run(3, { status: 'waiting_review' })], { status: 'review' })
    await flushPromises()
    const cards = w.findAll('.card.cursor-pointer')
    expect(cards).toHaveLength(1)
    expect(cards[0].text()).toContain('PL0003')
    // switching to done mirrors ?status=done
    await w.findAll('button').find((b) => b.text() === '已结束')!.trigger('click')
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { status: 'done' } })
    w.unmount()
  })

  it('search matches title/branch/repo/key', async () => {
    const w = mountPage([run(1), run(2, { sr_title: '库存对账', branch_name: 'sentia/feature-9-2' })])
    await flushPromises()
    await w.find('input[type=search]').setValue('库存')
    expect(w.findAll('.card.cursor-pointer')).toHaveLength(1)
    await w.find('input[type=search]').setValue('core-banking')
    expect(w.findAll('.card.cursor-pointer')).toHaveLength(2)
    w.unmount()
  })

  it('card = entry: click resolves pipelineUrl and navigates; start-implementation routes to the wizard', async () => {
    const w = mountPage([doneRun(1)])
    await flushPromises()
    await w.find('.card.cursor-pointer').trigger('click')
    await flushPromises()
    expect(routerMock.push).toHaveBeenCalledWith('/projects/P0001/pipelines/PL0001')
    await w.findAll('button').find((b) => b.text() === '发起实现')!.trigger('click')
    expect(routerMock.push).toHaveBeenCalledWith('/implementation/new')
    w.unmount()
  })

  it('polling starts on mount only when a live run exists', async () => {
    const instances: { start: ReturnType<typeof vi.fn> }[] = []
    ;(usePolling as unknown as ReturnType<typeof vi.fn>).mockImplementation(() => {
      const inst = { start: vi.fn(), stop: vi.fn(), tick: vi.fn(), active: { value: false }, degraded: { value: false } }
      instances.push(inst)
      return inst
    })
    const w = mountPage([doneRun(1)]) // all-terminal → no polling
    await flushPromises()
    expect(instances.at(-1)!.start).not.toHaveBeenCalled()
    const w2 = mountPage([doneRun(1), run(2)]) // one live row → polling starts
    await flushPromises()
    expect(instances.at(-1)!.start).toHaveBeenCalled()
    w.unmount()
    w2.unmount()
  })
})
