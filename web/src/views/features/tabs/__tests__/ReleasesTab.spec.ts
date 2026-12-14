// @vitest-environment jsdom
// ReleasesTab.spec.ts (batch3 task E step 5): the releases tab as a props-style
// component (appendix §4) — rows from the releases prop, the danger-confirmed
// archive flow (confirmDialog → archiveReleaseApi → reload emit, archiving id as
// a two-way prop), the gate-denied edit affordance, and ReleaseModal saved
// bubbling up as reload. The modal is stubbed at the mount boundary; the archive
// danger-confirm contract is asserted through the mocked ui/feedback confirmDialog.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'
import { createPinia, setActivePinia } from 'pinia'
import { useAuth } from '../../../../stores/auth'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({
  toast: vi.fn(),
  confirmDialog: vi.fn(async () => true),
}))

import ReleasesTab from '../ReleasesTab.vue'
import { api } from '../../../../api/http'
import { toast, confirmDialog } from '../../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// ReleaseModal boundary stub: mirrors the tab's bindings (open / row) and lets
// tests emit close/saved.
const ReleaseModalStub = defineComponent({
  name: 'ReleaseModal',
  props: { open: Boolean, row: { type: Object, default: null } },
  emits: ['close', 'saved'],
  setup(props, { emit }) {
    return () =>
      h('div', { class: 'rel-modal-stub', 'data-open': String(props.open), 'data-row-id': String(props.row?.id ?? '') }, [
        h('button', { class: 'rm-close', onClick: () => emit('close') }, 'close'),
        h('button', { class: 'rm-saved', onClick: () => emit('saved') }, 'saved'),
      ])
  },
})

const RELS = [
  { id: 3, version: 'v1.2.0', status: 'draft', release_note: '首发说明：余额查询' },
  { id: 4, version: 'v1.1.0', status: 'archived', release_note: '历史说明' },
]

function mountTab(props?: {
  releases?: any[]
  canConfirm?: boolean
  confirmDeniedText?: string
  archiving?: number | null
}) {
  return mount(ReleasesTab, {
    props: { releases: RELS, canConfirm: true, ...props },
    global: { plugins: [i18n], stubs: { ReleaseModal: ReleaseModalStub } },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValue(true)
})

describe('ReleasesTab', () => {
  it('requires an operations user and explicit confirmation for each production step', async () => {
    setActivePinia(createPinia())
    const auth = useAuth()
    auth.grantedActions = ['gate:confirm']
    const release = { ...RELS[1], production_status: 'pending' }
    const w = mountTab({ releases: [release] })
    expect(w.text()).toContain('待发布')
    expect(w.find('.btn-primary').exists()).toBe(false)
    auth.groups = ['operations']
    await flushPromises()
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await w.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(api.post).not.toHaveBeenCalled()
    await w.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/releases/4/production', { status: 'deploying' })
    await w.setProps({ releases: [{ ...release, production_status: 'deploying' }] })
    await w.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/releases/4/production', { status: 'released' })
    await w.setProps({ releases: [{ ...release, production_status: 'released' }] })
    expect(w.find('.btn-primary').exists()).toBe(false)
    expect(w.emitted('reload')).toHaveLength(2)
  })

  it('rows: renders each release (version, status badge, note) and the empty fallback', () => {
    const w = mountTab()
    const blocks = w.findAll('.mb-3')
    expect(blocks).toHaveLength(2)
    expect(blocks[0].text()).toContain('v1.2.0')
    expect(blocks[0].text()).toContain('首发说明：余额查询')
    expect(blocks[0].find('span.badge').exists()).toBe(true)
    // archive entry only on draft rows (exact button text; the archived badge reads yi-guidang)
    expect(blocks[0].findAll('button').some((b) => b.text() === '归档')).toBe(true)
    expect(blocks[1].findAll('button').some((b) => b.text() === '归档')).toBe(false)

    const empty = mountTab({ releases: [] })
    expect(empty.text()).toContain('（暂无）')
  })

  it('archive danger flow: confirm declined → no request; confirmed → archiveReleaseApi + reload + archiving two-way id', async () => {
    const w = mountTab()
    const archiveBtn = w.findAll('button').find((b) => b.text() === '归档')!

    // declined: the danger confirm is the only gate, nothing fires
    ;(confirmDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce(false)
    await archiveBtn.trigger('click')
    await flushPromises()
    expect(confirmDialog).toHaveBeenCalledWith('归档后发布单将锁定为只读，不会确认生产上线。此操作不可撤销。', '归档发布单 v1.2.0？', {
      tone: 'danger',
      confirmText: '确认归档',
    })
    expect(api.post).not.toHaveBeenCalled()
    expect(w.emitted('reload')).toBeUndefined()

    // confirmed: archive id flows through the two-way prop, api fires, reload bubbles up
    await archiveBtn.trigger('click')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/releases/3/archive')
    expect(toast).toHaveBeenCalledWith('发布单 v1.2.0 已归档', 'success')
    expect(w.emitted('update:archiving')).toEqual([[3], [null]])
    expect(w.emitted('reload')).toHaveLength(1)
  })

  it('archive error path: toast the error, still clear the archiving id, no reload', async () => {
    ;(api.post as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'boom' })
    const w = mountTab()
    await w.findAll('button').find((b) => b.text() === '归档')!.trigger('click')
    await flushPromises()
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    expect(w.emitted('update:archiving')).toEqual([[3], [null]])
    expect(w.emitted('reload')).toBeUndefined()
  })

  it('edit: gate confirmation permission suffices without feature write', async () => {
    const denied = mountTab({ canConfirm: false, confirmDeniedText: '无审批权限' })
    const deniedBtn = denied.findAll('button').find((b) => b.text() === '编辑')!
    expect(deniedBtn.classes()).toContain('btn-disabled')
    expect(deniedBtn.attributes('title')).toBe('无审批权限')
    await deniedBtn.trigger('click')
    expect(denied.find('.rel-modal-stub').attributes('data-open')).toBe('false')

    const w = mountTab()
    const btn = w.findAll('button').find((b) => b.text() === '编辑')!
    expect(btn.classes()).not.toContain('btn-disabled')
    await btn.trigger('click')
    const stub = w.find('.rel-modal-stub')
    expect(stub.attributes('data-open')).toBe('true')
    expect(stub.attributes('data-row-id')).toBe('3')
    await stub.find('.rm-saved').trigger('click')
    expect(w.emitted('reload')).toHaveLength(1) // modal saved bubbles up as reload
    await stub.find('.rm-close').trigger('click')
    expect(w.emitted('reload')).toHaveLength(1) // close alone never reloads
    expect(w.find('.rel-modal-stub').attributes('data-open')).toBe('false')
  })

  it('archiving prop drives the spinner state on the matching row', () => {
    const w = mountTab({ archiving: 3 })
    const btn = w.findAll('button').find((b) => b.text() === '归档')!
    expect(btn.attributes('disabled')).toBeDefined()
    expect(btn.find('.loading.loading-spinner').exists()).toBe(true)
  })

  // I-2 (batch3 final review): the archive action's backend permission code is gate:confirm
  // (internal/server handleArchiveRelease), not canWrite. canConfirm=false gets the full
  // DeniedButton semantics (aria-disabled + btn-disabled + reason title) and the activation
  // is swallowed at the component: the danger confirm never opens (previously a read-only
  // user would sail through the dialog into POST -> 403) and zero requests fire.
  it('archive: canConfirm-denied keeps aria-disabled + btn-disabled + gate reason, activation swallowed (no confirm dialog, no request)', async () => {
    const w = mountTab({ canConfirm: false, confirmDeniedText: '无审批权限' })
    const archiveBtn = w.findAll('button').find((b) => b.text() === '归档')!
    expect(archiveBtn.attributes('aria-disabled')).toBe('true')
    expect(archiveBtn.classes()).toContain('btn-disabled')
    expect(archiveBtn.attributes('title')).toBe('无审批权限')
    await archiveBtn.trigger('click')
    await flushPromises()
    expect(confirmDialog).not.toHaveBeenCalled()
    expect(api.post).not.toHaveBeenCalled()
    expect(w.emitted('reload')).toBeUndefined()
    expect(w.emitted('update:archiving')).toBeUndefined()
  })
})
