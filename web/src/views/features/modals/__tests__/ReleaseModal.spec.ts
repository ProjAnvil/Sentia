// @vitest-environment jsdom
// ReleaseModal.spec.ts (batch3 task E step 5): the release-editing modal — form
// drafts a copy of the row on open (immediate watch covers mount-with-open),
// saveRelease fires updateRelease (api.put /releases/:id) then emits close+saved
// with the zh toast, cancel emits close alone. jsdom ships no dialog.showModal —
// the prototype shim keeps the REAL AppModal running (FeatureDetail.spec pattern).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({ toast: vi.fn() }))

import ReleaseModal from '../ReleaseModal.vue'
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

const ROW = { id: 5, version: 'v1.2.0', release_note: '首发说明', rollback_note: '回滚步骤 A' }

function mountModal(open = false, row: any = ROW) {
  return mount(ReleaseModal, { props: { open, row }, global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('ReleaseModal', () => {
  it('open drafts a copy of the row: title carries the version, both notes prefilled', async () => {
    const w = mountModal()
    expect(w.find('h3').text()).toContain('编辑发布单')
    const notes = w.findAll('textarea')
    expect(notes).toHaveLength(2)
    expect((notes[0].element as HTMLTextAreaElement).value).toBe('')
    await w.setProps({ open: true })
    expect((notes[0].element as HTMLTextAreaElement).value).toBe('首发说明')
    expect((notes[1].element as HTMLTextAreaElement).value).toBe('回滚步骤 A')
    expect(w.find('h3').text()).toBe('编辑发布单 v1.2.0')
  })

  it('edit + save: updateRelease with the drafted body, then close + saved emits and the zh toast', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    const note = w.findAll('textarea')[0]
    await note.setValue('首发说明（修订）')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/releases/5', {
      id: 5,
      version: 'v1.2.0',
      release_note: '首发说明（修订）',
      rollback_note: '回滚步骤 A',
    })
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toHaveLength(1)
    expect(toast).toHaveBeenCalledWith('发布单已保存', 'success')
  })

  it('save error: toast the error, no close/saved emits', async () => {
    ;(api.put as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    const w = mountModal()
    await w.setProps({ open: true })
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')).toBeUndefined()
  })

  it('cancel emits close alone; the row object itself is never mutated', async () => {
    const row = { ...ROW }
    const w = mountModal(false, row)
    await w.setProps({ open: true })
    await w.findAll('textarea')[0].setValue('草稿改动')
    await w.findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toBeUndefined()
    expect(api.put).not.toHaveBeenCalled()
    expect(row.release_note).toBe('首发说明') // the form drafts a copy, never the row
  })
})
