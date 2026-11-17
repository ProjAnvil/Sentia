// @vitest-environment jsdom
// ImpactModal.spec.ts (batch3 task E step 10): the impact-surface modal — open
// with a row { type, id } fetches the graph (api.get /graph/impact, depth 2),
// renders the material rows (type badge / depth / up- and downstream) and the
// empty state; row clicks and Enter route through jumpEntity; close cancels
// without fetching. The dialog shim keeps the REAL AppModal running
// (ReleaseModal.spec pattern); jumpEntity is mocked to observe the jumps.
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({ toast: vi.fn() }))
vi.mock('../../../../ui/jump', () => ({ jumpEntity: vi.fn() }))
// human-key cutover: the modal title resolves the target's key through the cached bridge —
// mocked so the api spy count stays a pure graph-impact assertion
vi.mock('../../../../ui/entityKeys', () => ({ entityKeyOf: vi.fn(async () => 'F0007') }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))

import ImpactModal from '../ImpactModal.vue'
import { api } from '../../../../api/http'
import { jumpEntity } from '../../../../ui/jump'

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const IMPACTS = [
  { type: 'repo', id: 101, name: 'core-banking', depth: 1, via: 'out' },
  { type: 'api', id: 9, name: 'GET /balance', depth: 2, via: 'in' },
]

function mountModal(open = true, row: any = { type: 'feature', id: 7 }) {
  return mount(ImpactModal, { props: { open, row }, global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: IMPACTS })
})

describe('ImpactModal', () => {
  it('open fetches the graph once (depth 2) and renders rows with direction labels', async () => {
    const w = mountModal()
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(1)
    expect(api.get).toHaveBeenCalledWith('/graph/impact', { params: { entity_type: 'feature', entity_id: 7, depth: 2 } })
    expect(w.find('h3').text()).toBe('影响面 · feature F0007')
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('core-banking')
    expect(rows[0].text()).toContain('下游')
    expect(rows[1].text()).toContain('上游')
  })

  it('row click and Enter both jump through jumpEntity', async () => {
    const w = mountModal()
    await flushPromises()
    await w.findAll('tbody tr')[0].trigger('click')
    await w.findAll('tbody tr')[1].trigger('keydown.enter')
    expect(jumpEntity).toHaveBeenCalledTimes(2)
    expect(jumpEntity).toHaveBeenCalledWith(expect.anything(), 'repo', 101, 'core-banking')
    expect(jumpEntity).toHaveBeenCalledWith(expect.anything(), 'api', 9, 'GET /balance')
  })

  it('empty result renders the no-impact empty state; close cancels without fetching', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: [] })
    const w = mountModal()
    await flushPromises()
    expect(w.text()).toContain('无关联物料')

    const closed = mountModal(false)
    await flushPromises()
    expect(closed.emitted('close')).toBeUndefined()
    expect(api.get).toHaveBeenCalledTimes(1) // only the open instance fetched
  })
})
