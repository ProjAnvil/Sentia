// @vitest-environment jsdom
// ReqModal.spec.ts (batch3 task E step 10): the requirement-entry edit modal —
// the open watch drafts the row's title/description/ambiguity; save fires
// updateRequirement (api.put /requirements/:id) with the edited body and emits
// close+saved; cancel emits close alone; errors toast without emits. The
// dialog shim keeps the REAL AppModal running (ReleaseModal.spec pattern).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({ toast: vi.fn() }))

import ReqModal from '../ReqModal.vue'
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

const ROW = { id: 3, title: '余额查询', description: '查询对公账户余额', ambiguity: '金额口径待澄清' }

function mountModal(open = false, row: any = ROW) {
  return mount(ReqModal, { props: { open, featureId: 7, row }, global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('ReqModal', () => {
  it('open drafts the row: all three fields prefilled', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    const [title, desc, amb] = [
      w.find('input.input-bordered'),
      w.find('textarea'),
      w.findAll('input.input-bordered')[1],
    ]
    expect((title.element as HTMLInputElement).value).toBe('余额查询')
    expect((desc.element as HTMLTextAreaElement).value).toBe('查询对公账户余额')
    expect((amb.element as HTMLInputElement).value).toBe('金额口径待澄清')
  })

  it('edit + save: updateRequirement with the drafted body, close + saved emits', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    await w.find('input.input-bordered').setValue('余额查询（修订）')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/requirements/3', {
      id: 3,
      title: '余额查询（修订）',
      description: '查询对公账户余额',
      ambiguity: '金额口径待澄清',
    })
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('save error: error toast, no emits; cancel emits close alone', async () => {
    ;(api.put as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    const w = mountModal()
    await w.setProps({ open: true })
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')).toBeUndefined()

    await w.findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(api.put).toHaveBeenCalledTimes(1)
  })
})
