// @vitest-environment jsdom
// PrdFilePreview.spec.ts (PRD multiformat spec §8): the dispatcher's contract — the mime →
// kind table (kind.ts is the single source; heavy children never load here), the inline
// txt/md fallback (blob → decoded <pre>), the unsupported-mime hint, and the standing
// download (?download=1 through the authenticated api client, never a bare link). jsdom ships
// no dialog.showModal — the ReleaseModal prototype shim keeps the REAL AppModal running.
import { describe, expect, it, vi, beforeEach, beforeAll, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import { previewKindFor } from '../kind'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.message || e?.message || 'api error'),
}))
vi.mock('../../../api/features', () => ({ getPrdFile: vi.fn() }))

import PrdFilePreview from '../PrdFilePreview.vue'
import { getPrdFile } from '../../../api/features'

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// jsdom implements neither createObjectURL nor revokeObjectURL — stub the pair (the download
// path hands the blob to a throwaway anchor; jsdom's a.click() is a harmless no-op event)
beforeEach(() => {
  vi.clearAllMocks()
  Object.defineProperty(URL, 'createObjectURL', { configurable: true, value: vi.fn((b: Blob) => `blob:${b.size}`) })
  Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, value: vi.fn() })
})

function mountPreview(mime: string, name = 'a.md') {
  return mount(PrdFilePreview, {
    props: { open: true, featureId: 7, file: { id: 5, name, mime, size: 128 } },
    global: { plugins: [i18n] },
  })
}

describe('previewKindFor (mime dispatch table)', () => {
  it('whitelist mimes map to their preview kinds', () => {
    expect(previewKindFor('application/pdf')).toBe('pdf')
    expect(previewKindFor('application/vnd.openxmlformats-officedocument.wordprocessingml.document')).toBe('docx')
    expect(previewKindFor('application/vnd.openxmlformats-officedocument.spreadsheetml.sheet')).toBe('xlsx')
    expect(previewKindFor('image/png')).toBe('image')
    expect(previewKindFor('image/jpeg')).toBe('image')
    expect(previewKindFor('text/plain')).toBe('text')
    expect(previewKindFor('text/plain; charset=utf-8')).toBe('text')
    expect(previewKindFor('text/markdown; charset=utf-8')).toBe('text')
  })

  it('anything outside the whitelist degrades to unsupported', () => {
    expect(previewKindFor('application/zip')).toBe('unsupported')
    expect(previewKindFor('application/msword')).toBe('unsupported')
    expect(previewKindFor('')).toBe('unsupported')
  })
})

describe('PrdFilePreview shell', () => {
  it('txt/md: fetches the blob and renders the decoded text inline', async () => {
    ;(getPrdFile as ReturnType<typeof vi.fn>).mockResolvedValue({
      data: new Blob(['# 标题\n正文'], { type: 'text/markdown' }),
    })
    const w = mountPreview('text/markdown; charset=utf-8')
    await flushPromises()
    expect(getPrdFile).toHaveBeenCalledWith(7, 5, false)
    expect(w.find('pre').text()).toContain('# 标题')
  })

  it('unsupported mime: hint instead of a preview, and no preview fetch', async () => {
    const w = mountPreview('application/zip', 'a.zip')
    await flushPromises()
    expect(w.find('[role="note"]').text()).toBe('该格式暂不支持在线预览，请下载原件查看。')
    expect(getPrdFile).not.toHaveBeenCalled()
  })

  it('fetch failure: ErrorState with retry re-issues the request', async () => {
    ;(getPrdFile as ReturnType<typeof vi.fn>)
      .mockRejectedValueOnce(Object.assign(new Error('boom'), { response: { status: 404, data: { code: 'PRD_FILE_NOT_FOUND', message: 'missing' } } }))
      .mockResolvedValue({ data: new Blob(['ok'], { type: 'text/plain' }) })
    const w = mountPreview('text/plain', 'a.txt')
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(true)
    await w.find('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(w.find('pre').text()).toBe('ok')
  })

  it('download: re-fetches with ?download=1 and saves under the display name', async () => {
    ;(getPrdFile as ReturnType<typeof vi.fn>).mockResolvedValue({ data: new Blob(['bin']) })
    const w = mountPreview('application/zip', 'a.zip')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === '下载原件')!.trigger('click')
    await flushPromises()
    expect(getPrdFile).toHaveBeenCalledWith(7, 5, true)
    expect(URL.createObjectURL).toHaveBeenCalledTimes(1)
  })

  it('close button emits close', async () => {
    const w = mountPreview('text/plain', 'a.txt')
    await w.findAll('button').find((b) => b.text() === '关闭')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
  })
})
