// @vitest-environment jsdom
// DeclareModal.spec.ts (batch3 task E step 10): the microservice-declaration
// modal — open drafts the PRD-level declarations (selected prop) into the
// checkboxes, derived repos render the derived tag; save fires
// replaceFeatureRepos (api.put /features/:id/repos full replacement) with the
// picked ids, toasts and emits close+saved; the no-repos hint renders when the
// list is empty. The dialog shim keeps the REAL AppModal running
// (ReleaseModal.spec pattern).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({ toast: vi.fn() }))

import DeclareModal from '../DeclareModal.vue'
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
  { id: 101, name: 'core-banking' },
  { id: 102, name: 'portal' },
]

function mountModal(open = true, extra: Record<string, any> = {}) {
  return mount(DeclareModal, {
    props: { open, featureId: 7, allRepos: ALL_REPOS, selected: [101], derivedIds: [102], ...extra },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('DeclareModal', () => {
  it('open drafts the declarations: declared repo checked; derived repo carries the derived tag', async () => {
    const w = mountModal()
    const boxes = w.findAll('input.checkbox')
    expect((boxes[0].element as HTMLInputElement).checked).toBe(true)
    expect((boxes[1].element as HTMLInputElement).checked).toBe(false)
    expect(w.findAll('label')[1].text()).toContain('（条目已挂靠）')
  })

  it('toggle + save: full replacement with the picked ids, zh toast, close + saved emits', async () => {
    const w = mountModal()
    await w.findAll('input.checkbox')[1].setValue(true)
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/features/7/repos', { repoIds: [101, 102] })
    expect(toast).toHaveBeenCalledWith('微服务声明已保存', 'success')
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('cancel emits close alone; empty repo list renders the no-repos hint', async () => {
    const w = mountModal()
    await w.findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(api.put).not.toHaveBeenCalled()

    const empty = mountModal(true, { allRepos: [] })
    expect(empty.text()).toContain('（尚无代码库可声明）')
  })
})
