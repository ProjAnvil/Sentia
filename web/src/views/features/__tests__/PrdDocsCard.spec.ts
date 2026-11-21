// @vitest-environment jsdom
// PrdDocsCard.spec.ts (PRD multiformat spec §8): the feature's PRD document list — row
// rendering (format badge / status incl. the transcribing done/total cursor / parse stats), the
// 5s transcription polling lifecycle (runs ONLY while a doc lags, stops once all catch up),
// download (?download=1 + saveBlob), the prd:write-gated delete (confirm → DELETE → toast →
// silent reload) and the initial-load error state. PrdFilePreview is stubbed — its shell has
// its own spec; this one stays on the list contract. Fake timers drive usePolling's 5s tick.
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createPinia, setActivePinia } from 'pinia'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.message || e?.message || 'api error'),
}))
const listPrdDocs = vi.fn()
const deletePrdDoc = vi.fn()
const getPrdFile = vi.fn()
vi.mock('../../../api/features', () => ({
  listPrdDocs: (...a: any[]) => listPrdDocs(...a),
  deletePrdDoc: (...a: any[]) => deletePrdDoc(...a),
  getPrdFile: (...a: any[]) => getPrdFile(...a),
}))
const toast = vi.fn()
const confirmDialog = vi.fn()
vi.mock('../../../ui/feedback', () => ({
  toast: (...a: any[]) => toast(...a),
  confirmDialog: (...a: any[]) => confirmDialog(...a),
}))
vi.mock('../../../ui/preview/PrdFilePreview.vue', () => ({
  default: {
    name: 'PrdFilePreviewStub',
    props: ['open', 'file', 'featureId'],
    emits: ['close'],
    template: '<div v-if="open" class="prd-preview-stub">preview:{{ file?.name }}</div>',
  },
}))

import PrdDocsCard from '../PrdDocsCard.vue'
import { useAuth } from '../../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// Fixture rows: doc 9 lags transcription (1/2), doc 10 is fully done
function doc(id: number, over: Partial<Record<string, any>> = {}) {
  return {
    id, original_name: `prd-${id}.pdf`, mime_type: 'application/pdf', size: 2048,
    sha256: `s${id}`, chars: 120, tables: 2, images: 2, images_done: 2,
    status: 'ready', degraded: '[]', source: 'upload', ...over,
  }
}

// One pinia per mount, set active so in-test useAuth() touches the SAME store instance the
// component resolved (default: admin so the delete DeniedButton fires the real handler; the
// denied path mounts with a plain user).
function mountCard(asAdmin = true) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuth(pinia)
  // direct state writes (the $patch overload chokes on the ternary's union shape)
  auth.user = asAdmin ? { id: 1, is_admin: true } : { id: 2, is_admin: false }
  auth.groups = []
  auth.matrix = []
  return mount(PrdDocsCard, { props: { featureId: 7 }, global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  confirmDialog.mockResolvedValue(true)
})
afterEach(() => {
  vi.useRealTimers()
})

describe('PrdDocsCard', () => {
  it('renders rows: format badge, transcribing cursor, stats; empty list renders nothing', async () => {
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9, { images_done: 1 }), doc(10)] } })
    const w = mountCard()
    await flushPromises()
    expect(listPrdDocs).toHaveBeenCalledWith(7)
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('prd-9.pdf')
    expect(rows[0].text()).toContain('转录中 1/2')
    expect(rows[0].text()).toContain('120 字 / 2 表 / 2 图')
    expect(rows[0].text()).toContain('2 KB')
    expect(rows[1].text()).toContain('已就绪')
    // format badge rides the name cell
    expect(rows[1].find('td').text()).toContain('PDF')
  })

  it('empty list: the card stays out of the page (upload button is the empty state)', async () => {
    listPrdDocs.mockResolvedValue({ data: { items: [] } })
    const w = mountCard()
    await flushPromises()
    expect(w.find('table').exists()).toBe(false)
    expect(w.find('.prd-preview-stub').exists()).toBe(false)
  })

  it('polls every 5s only while a document lags, and stops when all catch up', async () => {
    vi.useFakeTimers()
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9, { images_done: 1 })] } })
    const w = mountCard()
    await vi.advanceTimersByTimeAsync(0) // settle the mount fetch (fake timers own setTimeout)
    expect(listPrdDocs).toHaveBeenCalledTimes(1) // mount fetch; polling armed but not fired yet

    await vi.advanceTimersByTimeAsync(5000)
    expect(listPrdDocs).toHaveBeenCalledTimes(2)

    // transcription finished server-side → the next poll flips lagging → polling stops
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9)] } })
    await vi.advanceTimersByTimeAsync(5000)
    expect(listPrdDocs).toHaveBeenCalledTimes(3)
    await vi.advanceTimersByTimeAsync(30000)
    expect(listPrdDocs).toHaveBeenCalledTimes(3) // stopped: no further fetches
    w.unmount()
  })

  it('initial load failure: inline alert + retry refetches', async () => {
    listPrdDocs.mockRejectedValueOnce(new Error('net down'))
    const w = mountCard()
    await flushPromises()
    expect(w.find('[role="alert"]').text()).toContain('net down')
    listPrdDocs.mockResolvedValue({ data: { items: [doc(10)] } })
    await w.find('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(w.find('tbody tr').text()).toContain('prd-10.pdf')
  })

  it('preview click opens the PrdFilePreview shell with the doc mapped', async () => {
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9)] } })
    const w = mountCard()
    await flushPromises()
    expect(w.find('.prd-preview-stub').exists()).toBe(false)
    await w.findAll('tbody button').find((b) => b.text() === '预览')!.trigger('click')
    expect(w.find('.prd-preview-stub').text()).toBe('preview:prd-9.pdf')
  })

  it('download: fetches with download=1 and saves the blob', async () => {
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9)] } })
    const w = mountCard()
    await flushPromises()
    Object.defineProperty(URL, 'createObjectURL', { configurable: true, value: vi.fn(() => 'blob:x') })
    Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, value: vi.fn() })
    getPrdFile.mockResolvedValue({ data: new Blob(['bin']) })
    await w.findAll('tbody button').find((b) => b.text() === '下载')!.trigger('click')
    await flushPromises()
    expect(getPrdFile).toHaveBeenCalledWith(7, 9, true)
    expect(URL.createObjectURL).toHaveBeenCalledTimes(1)
  })

  it('delete: confirm → DELETE → toast → silent reload', async () => {
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9)] } })
    const w = mountCard()
    await flushPromises()
    deletePrdDoc.mockResolvedValue({ data: { ok: true } })
    await w.findAll('tbody button').find((b) => b.text() === '删除')!.trigger('click')
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledWith('删除 PRD 文档「prd-9.pdf」？原件、解析产物与向量索引将一并删除，此操作不可撤销。', '删除 PRD 文档', { tone: 'danger', confirmText: '确认删除' })
    expect(deletePrdDoc).toHaveBeenCalledWith(7, 9)
    expect(toast).toHaveBeenCalledWith('已删除', 'success')
    expect(listPrdDocs).toHaveBeenCalledTimes(2) // silent reload after delete
  })

  it('delete declined: no request, no toast', async () => {
    confirmDialog.mockResolvedValue(false)
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9)] } })
    const w = mountCard()
    await flushPromises()
    await w.findAll('tbody button').find((b) => b.text() === '删除')!.trigger('click')
    await flushPromises()
    expect(deletePrdDoc).not.toHaveBeenCalled()
    expect(toast).not.toHaveBeenCalled()
  })

  it('prd:write denied: the delete button explains instead of acting (DeniedButton semantics)', async () => {
    listPrdDocs.mockResolvedValue({ data: { items: [doc(9)] } })
    const w = mountCard(false)
    await flushPromises()
    const del = w.findAll('tbody button').find((b) => b.text() === '删除')!
    expect(del.attributes('aria-disabled')).toBe('true')
    await del.trigger('click')
    await flushPromises()
    expect(confirmDialog).not.toHaveBeenCalled()
    expect(deletePrdDoc).not.toHaveBeenCalled()
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('编辑 PRD 与规格'), 'warning')
  })
})
