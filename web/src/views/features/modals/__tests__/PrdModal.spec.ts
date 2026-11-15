// @vitest-environment jsdom
// PrdModal.spec.ts (batch3 task E step 10): the PRD-upload modal with useLongTask
// migrated inside — empty submit (no file, no url) warns and fires nothing; the
// url path posts FormData carrying the url, toasts the parsed char count and
// emits close+saved (the parent reloads); the file input rides the same channel.
// jsdom ships no dialog.showModal — the prototype shim keeps the REAL AppModal
// running (ReleaseModal.spec pattern).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({ toast: vi.fn() }))

import PrdModal from '../PrdModal.vue'
import { api } from '../../../../api/http'
import { toast } from '../../../../ui/feedback'

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function mountModal(open = true) {
  return mount(PrdModal, { props: { open, featureId: 7 }, global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  ;(api.post as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { chars: 120 } })
})

describe('PrdModal', () => {
  it('empty submit: warning toast, no request, no emits', async () => {
    const w = mountModal()
    await w.findAll('button').find((b) => b.text() === '解析并写入')!.trigger('click')
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('请选择文件或填写链接', 'warning')
    expect(api.post).not.toHaveBeenCalled()
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')).toBeUndefined()
  })

  it('url path: FormData carries the url to /features/:id/prd, success toasts chars and emits close+saved', async () => {
    const w = mountModal()
    await w.find('input.input-bordered').setValue('https://example.com/prd.pdf')
    await w.findAll('button').find((b) => b.text() === '解析并写入')!.trigger('click')
    await flushPromises()
    expect(api.post).toHaveBeenCalledTimes(1)
    const [path, body] = (api.post as ReturnType<typeof vi.fn>).mock.calls[0]
    expect(path).toBe('/features/7/prd')
    expect(body).toBeInstanceOf(FormData)
    expect((body as FormData).get('url')).toBe('https://example.com/prd.pdf')
    expect(toast).toHaveBeenCalledWith('PRD 已解析（120 字）', 'success')
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('cancel emits close alone (failure toasts ride the http interceptor — the task has no catch, byte-identical to the shell)', async () => {
    const w = mountModal()
    await w.findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toBeUndefined()
  })

  it('useLongTask wiring: both buttons disable while the parse runs and re-enable after it lands', async () => {
    let resolvePost!: (v: any) => void
    ;(api.post as ReturnType<typeof vi.fn>).mockImplementationOnce(() => new Promise((r) => { resolvePost = r }))
    const w = mountModal()
    await w.find('input.input-bordered').setValue('https://example.com/prd.pdf')
    const submit = () => w.findAll('button').find((b) => b.text() === '解析并写入')!
    const cancel = () => w.findAll('button').find((b) => b.text() === '取消')!
    await submit().trigger('click')
    await flushPromises()
    expect(submit().attributes('disabled')).toBeDefined()
    expect(cancel().attributes('disabled')).toBeDefined()
    expect(w.emitted('close')).toBeUndefined()

    resolvePost({ data: { chars: 5 } })
    await flushPromises()
    expect(submit().attributes('disabled')).toBeUndefined()
    expect(cancel().attributes('disabled')).toBeUndefined()
    expect(w.emitted('saved')).toHaveLength(1)
  })
})
