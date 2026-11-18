// @vitest-environment jsdom
// ReposModal.spec.ts (batch3 task E step 10): the B2 attach-adjustment modal —
// open drafts the requirement's current attachments into the checkboxes (plus
// the first reason); save fires replaceRequirementRepos (api.put
// /requirements/:id/repos) resolving repo names against the allRepos prop and
// defaulting a blank reason to fd.manualReason, toasts and emits close+saved.
// The dialog shim keeps the REAL AppModal running (ReleaseModal.spec pattern).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({ toast: vi.fn() }))

import ReposModal from '../ReposModal.vue'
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

const ALL_REPOS = [
  { id: 101, name: 'core-banking', description: '核心账务' },
  { id: 102, name: 'portal', description: '渠道前端' },
]
const ROW = { id: 3, title: '余额查询', repos: [{ repo_id: 101, repo_name: 'core-banking', reason: '账务口径' }] }

function mountModal(open = false, row: any = ROW) {
  return mount(ReposModal, {
    props: { open, featureId: 7, row, allRepos: ALL_REPOS },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('ReposModal', () => {
  it('open drafts the row: attached repo checked, reason prefilled', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    const boxes = w.findAll('input.checkbox')
    expect((boxes[0].element as HTMLInputElement).checked).toBe(true)
    expect((boxes[1].element as HTMLInputElement).checked).toBe(false)
    expect((w.find('input.input-bordered').element as HTMLInputElement).value).toBe('账务口径')
  })

  it('toggle + save: full replacement body with names resolved from allRepos; blank reason falls back to manualReason', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    await w.findAll('input.checkbox')[1].setValue(true) // attach portal
    await w.find('input.input-bordered').setValue('') // blank reason falls back to manual-confirm
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/requirements/3/repos', [
      { repo_id: 101, repo_name: 'core-banking', reason: '人工确认' },
      { repo_id: 102, repo_name: 'portal', reason: '人工确认' },
    ])
    expect(toast).toHaveBeenCalledWith('归属已保存', 'success')
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('cancel emits close alone without firing the endpoint; error path toasts without emits', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    await w.findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(api.put).not.toHaveBeenCalled()

    ;(api.put as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    const w2 = mountModal()
    await w2.setProps({ open: true })
    await w2.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(w2.emitted('saved')).toBeUndefined()
  })
})
