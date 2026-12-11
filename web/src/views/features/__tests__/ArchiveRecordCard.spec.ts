// @vitest-environment jsdom
// ArchiveRecordCard.spec.ts: pure-display record card (knowledge-archive spec §5.2) —
// type badge copy/class from labels.ts single source, title truncation, two-state
// index badge (pending warning / done ghost + hover time title), click emits open(record).
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ArchiveRecordCard from '../ArchiveRecordCard.vue'
import type { FeatureRecord } from '../types'

const record = (over: Partial<FeatureRecord> = {}): FeatureRecord => ({
  id: 11,
  source_type: 'final_spec',
  title: '对公账户余额查询 spec 定稿 v3',
  created_at: '2026-11-12 14:30',
  indexed_at: null,
  ...over,
})

function mountCard(r: FeatureRecord) {
  return mount(ArchiveRecordCard, { props: { record: r } })
}

describe('ArchiveRecordCard', () => {
  it('renders the final_spec type badge, truncated title and mono created_at with the record testid', () => {
    const w = mountCard(record())
    const card = w.find('[data-testid="archive-record-11"]')
    expect(card.exists()).toBe(true)
    // whole card is the click target (cursor-pointer, spec §5.2)
    expect(card.classes()).toContain('cursor-pointer')

    // type badge: copy + class both from labels.ts (finalized spec → badge-soft badge-info)
    const badges = w.findAll('.badge')
    expect(badges[0].classes()).toContain('badge-soft')
    expect(badges[0].classes()).toContain('badge-info')
    expect(badges[0].text()).toBe('spec 定稿')

    // title row: font-medium + truncate per §5.2 layout contract
    expect(card.find('.font-medium.truncate').text()).toBe('对公账户余额查询 spec 定稿 v3')

    // second line: created_at muted mono timestamp
    expect(card.find('.font-mono').text()).toBe('2026-11-12 14:30')
    expect(card.find('.font-mono').classes()).toContain('text-base-content/50')
  })

  it('renders the release_pkg variant with the success type badge', () => {
    const w = mountCard(record({ id: 12, source_type: 'release_pkg', title: '发布包 v1.2' }))
    const badges = w.findAll('.badge')
    expect(badges[0].classes()).toContain('badge-success')
    expect(badges[0].text()).toBe('发布包')
    expect(w.find('[data-testid="archive-record-12"]').text()).toContain('发布包 v1.2')
  })

  it('pending index: badge-warning pending-index copy, no hover time title', () => {
    const w = mountCard(record({ indexed_at: null }))
    const indexed = w.findAll('.badge')[1]
    expect(indexed.classes()).toContain('badge-warning')
    expect(indexed.text()).toBe('待索引')
    expect(indexed.attributes('title')).toBeUndefined()
  })

  it('indexed: badge-ghost indexed copy with the indexed_at time as hover title', () => {
    const w = mountCard(record({ indexed_at: '2026-11-12 14:35' }))
    const indexed = w.findAll('.badge')[1]
    expect(indexed.classes()).toContain('badge-ghost')
    expect(indexed.text()).toBe('已入索引')
    expect(indexed.attributes('title')).toBe('2026-11-12 14:35')
  })

  it('emits open with the whole record on card click', async () => {
    const r = record({ indexed_at: '2026-11-12 14:35' })
    const w = mountCard(r)
    await w.find('[data-testid="archive-record-11"]').trigger('click')
    expect(w.emitted('open')).toEqual([[r]])
  })
})
