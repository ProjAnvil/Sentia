// Phase-1 archive copy lock (knowledge-archive spec §8): the exact zh/en values are
// contractual: e2e selects the tab by name ('Delivery Archive' in en, its zh counterpart, E1) and the
// pending-index badge by text (E5). parity.spec.ts guards key sets only;
// this spec pins the 15 phase-1 values verbatim (fd.tabRecords + features.archive.* ×14).
// Docs-unification 2026-11-20: the spec record type is the FINALIZED spec (frozen→final).
import { describe, expect, it } from 'vitest'
import zh from '../zh-CN'
import en from '../en-US'

describe('feature archive i18n keys (spec §8 phase 1)', () => {
  it('zh-CN carries the exact mandated copy', () => {
    expect(zh.fd.tabRecords).toBe('交付档案')
    expect(zh.features.archive).toEqual({
      subtitle: '按 feature 聚合的 spec 定稿与发布包只读记录',
      filterAll: '全部', filterSpec: 'spec 定稿', filterRelease: '发布包',
      typeSpec: 'spec 定稿', typeRelease: '发布包',
      indexed: '已入索引', pending: '待索引',
      empty: '暂无归档记录',
      emptyHint: 'spec 定稿（B4）与发布（B8）后将自动归档',
      loadError: '档案加载失败：{msg}',
      retry: '重试',
      detailLoading: '加载记录内容中…',
      detailError: '内容加载失败：{msg}',
    })
  })

  it('en-US mirrors the same keys with the mandated English copy', () => {
    expect(en.fd.tabRecords).toBe('Delivery Archive')
    expect(en.features.archive).toEqual({
      subtitle: 'Read-only history of finalized specs and release packages',
      filterAll: 'All', filterSpec: 'Spec Final', filterRelease: 'Release Packages',
      typeSpec: 'Spec Final', typeRelease: 'Release Package',
      indexed: 'Indexed', pending: 'Pending index',
      empty: 'No archive records yet',
      emptyHint: 'Finalize a spec (B4) or publish (B8) and records will appear here',
      loadError: 'Failed to load archive: {msg}',
      retry: 'Retry',
      detailLoading: 'Loading record content…',
      detailError: 'Failed to load content: {msg}',
    })
  })
})
