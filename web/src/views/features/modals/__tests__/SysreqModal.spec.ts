// @vitest-environment jsdom
// SysreqModal.spec.ts (batch3 task E step 7): the system-requirement create/edit
// modal — the useForm required rules moved in from the shell (title required,
// repo required via the custom >0 check): submitting an empty/new form shows both
// errors, focuses nothing server-side and emits nothing; a shown error clears on
// input (useForm liveness). The open watch drafts the row exactly as the former
// openSysreq reset did; save fires create (POST /features/:id/system-requirements)
// or update (PUT /system-requirements/:id) by row id, then close+saved with the
// zh toast; requirement_id 0 rides the body as the technical-requirement marker.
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

import SysreqModal from '../SysreqModal.vue'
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

const ALL_REPOS = [{ id: 101, name: 'core-banking' }, { id: 102, name: 'portal' }]
const REQUIREMENTS = [{ id: 1, title: '余额查询', ambiguity: '金额口径待澄清' }, { id: 2, title: '流水导出' }]
const ROW = { id: 12, repo_id: 101, requirement_id: 1, title: '余额查询-分片', description: '分片描述' }

function mountModal(props: Partial<InstanceType<typeof SysreqModal>['$props']> = {}) {
  return mount(SysreqModal, {
    props: {
      open: false, featureId: 7, row: null,
      allRepos: ALL_REPOS, requirements: REQUIREMENTS, featureTitle: '对公账户余额查询',
      ...props,
    },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('SysreqModal', () => {
  it('open without a row drafts the create form: create title, cleared fields, repo on the disabled placeholder', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    expect(w.find('h3').text()).toBe('新建系统需求')
    expect((w.find('input.input').element as HTMLInputElement).value).toBe('')
    const selects = w.findAll('select')
    expect((selects[0].element as HTMLSelectElement).value).toBe('0') // microservice select placeholder
    expect((selects[1].element as HTMLSelectElement).value).toBe('0') // the no-matching-requirement option
  })

  it('open with a row drafts the edit form (former openSysreq reset mapping), hint carries the feature title', async () => {
    const w = mountModal({ row: ROW })
    await w.setProps({ open: true })
    expect(w.find('h3').text()).toBe('编辑系统需求')
    expect((w.find('input.input').element as HTMLInputElement).value).toBe('余额查询-分片')
    const selects = w.findAll('select')
    expect((selects[0].element as HTMLSelectElement).value).toBe('101')
    expect((selects[1].element as HTMLSelectElement).value).toBe('1')
    expect(w.find('p.text-xs.text-base-content\\/40').text()).toContain('归属业务需求：对公账户余额查询')
    // requirement options mark ambiguous entries
    expect(selects[1].text()).toContain('（歧义⚠）')
  })

  it('useForm required rules: empty submit shows both errors and sends nothing', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    const alerts = w.findAll('[role="alert"]')
    expect(alerts.map((a) => a.text())).toEqual(['请选择微服务', '请输入标题'])
    expect(w.find('input.input').attributes('aria-invalid')).toBe('true')
    expect(api.post).not.toHaveBeenCalled()
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')).toBeUndefined()
  })

  it('useForm liveness: filling the title clears its error, repo stays blocked until picked', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await w.find('input.input').setValue('新分片标题')
    await flushPromises()
    const alerts = w.findAll('[role="alert"]')
    expect(alerts).toHaveLength(1)
    expect(alerts[0].text()).toBe('请选择微服务')
    await w.findAll('select')[0].setValue('101')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(w.findAll('[role="alert"]')).toHaveLength(0)
  })

  it('save create: POST /features/:id/system-requirements with the drafted body, close+saved and the zh toast', async () => {
    const w = mountModal()
    await w.setProps({ open: true })
    await w.find('input.input').setValue('新分片标题')
    await w.findAll('select')[0].setValue('101')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/features/7/system-requirements', {
      title: '新分片标题', description: '', repo_id: 101, requirement_id: 0,
    })
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toHaveLength(1)
    expect(toast).toHaveBeenCalledWith('系统需求已保存', 'success')
  })

  it('save edit: PUT /system-requirements/:id by the row id (feature route unused)', async () => {
    const w = mountModal({ row: ROW })
    await w.setProps({ open: true })
    await w.find('input.input').setValue('余额查询-分片（修订）')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/system-requirements/12', {
      title: '余额查询-分片（修订）', description: '分片描述', repo_id: 101, requirement_id: 1,
    })
    expect(api.post).not.toHaveBeenCalled()
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('save error: toast the error, no close/saved emits', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    const w = mountModal()
    await w.setProps({ open: true })
    await w.find('input.input').setValue('新分片标题')
    await w.findAll('select')[0].setValue('102')
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(w.emitted('close')).toBeUndefined()
    expect(w.emitted('saved')).toBeUndefined()
  })

  it('cancel emits close alone; the row object itself is never mutated', async () => {
    const row = { ...ROW }
    const w = mountModal({ row })
    await w.setProps({ open: true })
    await w.find('input.input').setValue('草稿改动')
    await w.findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
    expect(w.emitted('saved')).toBeUndefined()
    expect(api.put).not.toHaveBeenCalled()
    expect(row.title).toBe('余额查询-分片') // the form drafts a copy, never the row
  })
})
