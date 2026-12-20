// @vitest-environment jsdom
// DesignDetail.spec.ts — the version iteration surface: one design, many versions, human confirm.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn() }, errMsg: (e: unknown) => String(e),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))
vi.mock('../../../ui/clipboard', () => ({ copyText: vi.fn() }))
vi.mock('../../../stores/auth', () => ({ useAuth: () => ({ can: () => true }) }))
vi.mock('../../../ui/labels', () => ({ rbacDeniedText: () => '' }))
vi.mock('../../apis/ApiDetailContent.vue', () => ({ default: { template: '<div />' } }))

import { api } from '../../../api/http'
import { confirmDialog } from '../../../ui/feedback'
import DesignDetail from '../DesignDetail.vue'

const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const dialog = confirmDialog as unknown as ReturnType<typeof vi.fn>

const META = {
  id: 1, design_id: 'DS0001', kind: 'enum', ref_id: 1, status: 'confirmed',
  source: 'manual', version: 1, is_current: true, created_at: '', updated_at: '',
}
const VERSIONS = [
  { id: 1, design_id: 'DS0001', kind: 'enum', version: 1, ref_id: 1, status: 'confirmed',
    source: 'manual', is_current: false, created_at: '', updated_at: '' },
  { id: 2, design_id: 'DS0001', kind: 'enum', version: 2, ref_id: 2, status: 'draft',
    source: 'ai', is_current: true, created_at: '', updated_at: '' },
]

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function mountDetail() {
  return mount(DesignDetail, {
    props: { kind: 'enum', designId: 'DS0001' },
    global: { plugins: [i18n], stubs: { 'router-link': { template: '<a><slot /></a>' } } },
  })
}

beforeEach(async () => {
  vi.clearAllMocks()
  dialog.mockResolvedValue(true)
  apiGet.mockImplementation((url: string) => {
    if (url === '/design/registry/DS0001') return Promise.resolve({ data: { ...META } })
    if (url === '/design/registry/DS0001/versions') return Promise.resolve({ data: [...VERSIONS] })
    if (url.startsWith('/design/enum/')) return Promise.resolve({ data: { id: 1, code: 'OrderStatus' } })
    return Promise.resolve({ data: [] })
  })
  apiPost.mockResolvedValue({ data: { version: 3 } })
  apiPut.mockResolvedValue({ data: {} })
})

describe('DesignDetail version iteration', () => {
  it('renders the version table with current / outdated markers', async () => {
    const w = mountDetail()
    await flushPromises()
    const rows = w.findAll('[data-testid="design-version-table"] tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('v1')
    expect(rows[0].text()).toContain('历史版本')
    expect(rows[1].text()).toContain('v2')
    expect(rows[1].text()).toContain('当前版本')
  })

  it('never renders an AI-generated badge', async () => {
    const w = mountDetail()
    await flushPromises()
    expect(w.text()).not.toContain('AI 生成')
    expect(w.text()).not.toContain('人工已确认')
  })

  it('confirms a draft version through the human button', async () => {
    const w = mountDetail()
    await flushPromises()
    await w.find('[data-testid="design-version-confirm"]').trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/design/versions/2/confirm', {}, expect.anything())
  })

  it('creates a new version on top of the current design', async () => {
    const w = mountDetail()
    await flushPromises()
    await w.find('[data-testid="design-new-version"]').trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/design/registry/DS0001/versions', {}, expect.anything())
  })

  it('no deprecated or back-to-draft actions exist', async () => {
    const w = mountDetail()
    await flushPromises()
    expect(w.text()).not.toContain('废弃')
    expect(w.text()).not.toContain('退回草稿')
  })
})
