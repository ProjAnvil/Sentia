// @vitest-environment jsdom
// ArchiveTab.spec.ts: archive tab state machine (knowledge-archive spec §5.1/§5.3) —
// loading skeleton ×3 → ready renders server order (no client resort), empty dashed
// state, inline error + retry, chips client-side filter, featureId-change refetch.
// api/http is mocked so the REAL api/featureRecords module runs: this restores the
// T6 handoff assertions — request URL, the `_silent` request attribute, and
// resp.data.records parsing.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))

import ArchiveTab from '../ArchiveTab.vue'
import { api } from '../../../api/http'
import type { FeatureRecord, RecordSourceType } from '../types'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const rec = (
  id: number,
  source_type: RecordSourceType,
  title: string,
  created_at: string,
  indexed_at: string | null = null,
): FeatureRecord => ({ id, source_type, title, created_at, indexed_at })

// Server already returns created_at desc (spec §5.1): 3 newest → 1 oldest. The tab
// must render as-is; a client-side sort of any kind reorders this and fails below.
const MIXED: FeatureRecord[] = [
  rec(3, 'release_pkg', '发布包 v1.2', '2026-11-12 18:00', '2026-11-12 18:05'),
  rec(2, 'final_spec', '对公账户余额查询 spec 定稿 v2', '2026-11-11 10:00'),
  rec(1, 'final_spec', '对公账户余额查询 spec 定稿 v1', '2026-11-10 09:00', '2026-11-10 09:10'),
]

const ids = (w: ReturnType<typeof mountTab>) =>
  w.findAll('[data-testid^="archive-record-"]').map((c) => c.attributes('data-testid'))

function mountTab(featureId: number | string = 7) {
  return mount(ArchiveTab, { props: { featureId }, global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('ArchiveTab', () => {
  it('loading: 3 card-shaped skeletons while the silent list request is in flight', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockReturnValue(new Promise(() => {}))
    const w = mountTab()
    expect(w.findAll('[data-testid="archive-skeleton"] .skeleton')).toHaveLength(3)
    // T6 handoff: real featureRecords module → exact URL + _silent, exactly one call per mount
    expect(api.get).toHaveBeenCalledTimes(1)
    expect(api.get).toHaveBeenCalledWith('/features/7/records', { _silent: true })
  })

  it('ready: renders cards in server order (desc) and parses resp.data.records', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { records: MIXED } })
    const w = mountTab()
    await flushPromises()
    expect(ids(w)).toEqual(['archive-record-3', 'archive-record-2', 'archive-record-1'])
    // subtitle copy rides the tab header (features.archive.subtitle)
    expect(w.text()).toContain('按 feature 聚合的 spec 定稿与发布包只读记录')
  })

  it('empty: dashed empty state with copy and hint', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { records: [] } })
    const w = mountTab()
    await flushPromises()
    const empty = w.find('[data-testid="archive-empty"]')
    expect(empty.exists()).toBe(true)
    expect(empty.classes()).toContain('border-dashed')
    expect(empty.text()).toContain('暂无归档记录')
    expect(empty.text()).toContain('spec 定稿（B4）与发布（B8）后将自动归档')
  })

  it('error: inline alert-error with msg, retry refetches and recovers', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockRejectedValueOnce({ message: 'socket hang up' })
    const w = mountTab()
    await flushPromises()
    const alertEl = w.find('[data-testid="archive-error"]')
    expect(alertEl.exists()).toBe(true)
    expect(alertEl.classes()).toContain('alert-error')
    expect(alertEl.text()).toContain('档案加载失败：socket hang up')

    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { records: MIXED } })
    await w.find('[data-testid="archive-retry"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(2)
    expect(ids(w)).toHaveLength(3)
  })

  it('chips: all/final-spec/release-package filter the timeline client-side with btn-active state', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { records: MIXED } })
    const w = mountTab()
    await flushPromises()
    const all = w.find('[data-testid="archive-filter-all"]')
    const spec = w.find('[data-testid="archive-filter-final_spec"]')
    const rel = w.find('[data-testid="archive-filter-release_pkg"]')
    expect(all.text()).toBe('全部')
    expect(spec.text()).toBe('spec 定稿')
    expect(rel.text()).toBe('发布包')
    expect(all.classes()).toContain('btn-active')
    expect(ids(w)).toHaveLength(3)

    await spec.trigger('click')
    expect(spec.classes()).toContain('btn-active')
    expect(all.classes()).not.toContain('btn-active')
    expect(ids(w)).toEqual(['archive-record-2', 'archive-record-1'])

    await rel.trigger('click')
    expect(rel.classes()).toContain('btn-active')
    expect(ids(w)).toEqual(['archive-record-3'])

    await all.trigger('click')
    expect(ids(w)).toEqual(['archive-record-3', 'archive-record-2', 'archive-record-1'])
  })

  it('filter with no matches keeps the dashed empty block but drops the auto-archive hint', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { records: [MIXED[0]] } })
    const w = mountTab()
    await flushPromises()
    await w.find('[data-testid="archive-filter-final_spec"]').trigger('click')
    const empty = w.find('[data-testid="archive-filtered-empty"]')
    expect(empty.exists()).toBe(true)
    expect(empty.classes()).toContain('border-dashed')
    expect(empty.text()).toContain('暂无归档记录')
    expect(empty.text()).not.toContain('自动归档')
  })

  it('featureId change: refetches the new feature and resets the filter', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { records: MIXED } })
    const w = mountTab(7)
    await flushPromises()
    await w.find('[data-testid="archive-filter-final_spec"]').trigger('click')

    await w.setProps({ featureId: 8 })
    await flushPromises()
    expect(api.get).toHaveBeenCalledTimes(2)
    expect(api.get).toHaveBeenLastCalledWith('/features/8/records', { _silent: true })
    expect(w.find('[data-testid="archive-filter-all"]').classes()).toContain('btn-active')
    expect(ids(w)).toHaveLength(3)
  })

  it('forwards card clicks up as open(record) (T8 wires the modal)', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: { records: MIXED } })
    const w = mountTab()
    await flushPromises()
    await w.find('[data-testid="archive-record-2"]').trigger('click')
    expect(w.emitted('open')).toEqual([[MIXED[1]]])
  })
})
