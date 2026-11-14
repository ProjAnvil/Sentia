// @vitest-environment jsdom
// ArchiveRecordModal.spec.ts: record detail modal (knowledge-archive spec §5.3) — closed modal
// never prefetches; first open lazy-fetches via the REAL api/featureRecords module (URL + _silent,
// T7 mock pattern) and renders the full-content pre + meta row; repeat open reads the per-recordId
// cache (fetch count stays 1); featureId change invalidates the cache; failure renders the inline
// alert and retry recovers without auto-closing; close button / Esc (cancel) / backdrop all emit
// close. jsdom ships no dialog.showModal — the prototype shim keeps the REAL AppModal running
// (focus + cancel wiring included) instead of stubbing it out.
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))

import ArchiveRecordModal from '../ArchiveRecordModal.vue'
import { api } from '../../../api/http'
import type { FeatureRecord, FeatureRecordDetail } from '../types'

// jsdom has no native dialog methods: shim the minimum AppModal relies on (open-attribute
// bookkeeping) so showModal/close never throw and assertions can observe nothing more.
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const REC: FeatureRecord = {
  id: 2,
  source_type: 'frozen_spec',
  title: '对公账户余额查询 spec 冻结 v2',
  created_at: '2026-11-11 10:00',
  indexed_at: null, // list projection says pending; the detail response refreshes it
}
const DETAIL: FeatureRecordDetail = {
  ...REC,
  indexed_at: '2026-11-11 10:05',
  content: '# 对公账户余额查询 spec v2\n\n## 功能范围\n\n第二行全文内容，\n含换行与空格  。',
}

function mountModal(props: { featureId?: number | string; record?: FeatureRecord | null } = {}) {
  return mount(ArchiveRecordModal, {
    props: { open: false, featureId: props.featureId ?? 7, record: props.record ?? REC },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('ArchiveRecordModal', () => {
  it('open: lazy-fetches the detail once and renders the full content pre + meta row', async () => {
    let resolve!: (v: any) => void
    ;(api.get as ReturnType<typeof vi.fn>).mockReturnValue(
      new Promise((r) => {
        resolve = r
      }),
    )
    const w = mountModal()
    // closed modal must not prefetch (lazy: only the first open triggers the request)
    expect(api.get).not.toHaveBeenCalled()

    await w.setProps({ open: true })
    // T6/T7 handoff: the real featureRecords module runs → exact URL + _silent
    expect(api.get).toHaveBeenCalledTimes(1)
    expect(api.get).toHaveBeenCalledWith('/features/7/records/2', { _silent: true })
    // in-flight: spinner + detailLoading copy, no content yet
    expect(w.find('[data-testid="archive-detail-loading"]').exists()).toBe(true)
    expect(w.text()).toContain('加载记录内容中…')
    expect(w.find('[data-testid="archive-record-content"]').exists()).toBe(false)

    resolve({ data: DETAIL })
    await flushPromises()
    const pre = w.find('[data-testid="archive-record-content"]')
    expect(pre.exists()).toBe(true)
    // spec-pinned content surface: full archived text, whitespace-pre-wrap, scrollable cap
    expect(pre.classes()).toContain('whitespace-pre-wrap')
    expect(pre.classes()).toContain('max-h-[70vh]')
    expect(pre.element.textContent).toBe(DETAIL.content)
    // meta row: type badge + created_at + indexed badge (detail refreshes indexed_at → indexed badge flips)
    const meta = w.find('[data-testid="archive-record-meta"]')
    expect(meta.exists()).toBe(true)
    expect(meta.text()).toContain('spec 冻结')
    expect(meta.text()).toContain('2026-11-11 10:00')
    expect(meta.text()).toContain('已入索引')
  })

  it('repeat open of the same record reads the cache: fetch count stays 1', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: DETAIL })
    const w = mountModal()
    await w.setProps({ open: true })
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(1)

    await w.setProps({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(1) // cache hit — no second round trip
    expect(w.find('[data-testid="archive-record-content"]').element.textContent).toBe(DETAIL.content)
  })

  it('featureId change invalidates the cache: the same record id refetches under the new feature (§5.3)', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: DETAIL })
    const w = mountModal({ featureId: 7 })
    await w.setProps({ open: true })
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(1)

    await w.setProps({ open: false })
    await w.setProps({ featureId: 8, open: true })
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(2)
    expect(api.get).toHaveBeenLastCalledWith('/features/8/records/2', { _silent: true })
    expect(w.find('[data-testid="archive-record-content"]').element.textContent).toBe(DETAIL.content)
  })

  it('failure: inline alert with msg + retry recovers; the modal never auto-closes', async () => {
    ;(api.get as ReturnType<typeof vi.fn>)
      .mockRejectedValueOnce({ message: 'socket hang up' })
      .mockResolvedValueOnce({ data: DETAIL })
    const w = mountModal()
    await w.setProps({ open: true })
    await flushPromises()

    const alertEl = w.find('[data-testid="archive-detail-error"]')
    expect(alertEl.exists()).toBe(true)
    expect(alertEl.classes()).toContain('alert-error')
    expect(alertEl.text()).toContain('内容加载失败：socket hang up')
    expect(w.find('[data-testid="archive-record-content"]').exists()).toBe(false)
    expect(w.emitted('close')).toBeUndefined() // failure keeps the modal open

    await w.find('[data-testid="archive-detail-retry"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(2)
    expect(w.find('[data-testid="archive-record-content"]').element.textContent).toBe(DETAIL.content)
    expect(w.emitted('close')).toBeUndefined()
  })

  it('close: close button, Esc (cancel) and backdrop click all emit close', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: DETAIL })
    const w = mountModal()
    await w.setProps({ open: true })
    await flushPromises()

    // Esc on a native dialog fires `cancel`; the real AppModal blocks it and re-emits close
    ;(w.find('dialog').element as HTMLDialogElement).dispatchEvent(new Event('cancel'))
    // backdrop: the modal-backdrop form's button click bubbles to the form handler
    await w.find('.modal-backdrop button').trigger('click')
    // explicit close button inside the modal body
    await w.find('[data-testid="archive-detail-close"]').trigger('click')
    expect(w.emitted('close')).toHaveLength(3)
  })
})
