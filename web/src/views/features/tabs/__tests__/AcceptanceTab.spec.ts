// @vitest-environment jsdom
// AcceptanceTab.spec.ts: the B7 acceptance report as an inject-based read-only
// tab — the sharded matrix fixture (repo groups, per-shard rows, covered/
// uncovered, stats bar, requirement-entry summary, AI conclusion) and the
// empty state. Gate decisions live on /workflows (2026-11-18 ruling): no
// approve/reject entries here anymore.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'
import { FeatureDetailKey, type FeatureDetailCtx } from '../../useFeatureDetail'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))

import AcceptanceTab from '../AcceptanceTab.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// ctx fixture: same field set the tab injects; sysreqGroups mirrors the ctx's
// grouping logic (backend order preserved, grouped by repo_id).
function mountTab(f: {
  requirements?: any[]
  sysreqs?: any[]
  test_cases?: any[]
  acceptance?: string
} = {}) {
  const requirements = ref<any[]>(f.requirements ?? [])
  const sysreqs = ref<any[]>(f.sysreqs ?? [])
  const artifacts = ref<any>({ test_cases: f.test_cases ?? [], acceptance: f.acceptance })
  const sysreqGroups = computed(() => {
    const groups: { repoId: number; repoName: string; items: any[] }[] = []
    const idx = new Map<number, number>()
    for (const sr of sysreqs.value) {
      const rid = sr.repo_id || 0
      if (!idx.has(rid)) {
        idx.set(rid, groups.length)
        groups.push({ repoId: rid, repoName: sr.repo_name || `#${rid}`, items: [] })
      }
      groups[idx.get(rid)!].items.push(sr)
    }
    return groups
  })
  const reqAmbiguity = (rid: number) => requirements.value.find((r) => r.id === rid)?.ambiguity || ''
  const ctx = {
    requirements, sysreqs, artifacts, sysreqGroups, reqAmbiguity,
  } as unknown as FeatureDetailCtx
  const w = mount(AcceptanceTab, { global: { plugins: [i18n], provide: { [FeatureDetailKey as symbol]: ctx } } })
  return { w }
}

const SHARDED = {
  requirements: [
    { id: 1, title: '余额查询', ambiguity: '金额口径待澄清' },
    { id: 2, title: '流水导出' },
  ],
  sysreqs: [
    { id: 11, repo_id: 101, repo_name: 'core-banking', requirement_id: 1, requirement_title: '余额查询', title: '余额查询-分片' },
    { id: 12, repo_id: 101, repo_name: 'core-banking', title: 'core 技术需求' },
    { id: 13, repo_id: 102, repo_name: 'portal', requirement_id: 2, requirement_title: '流水导出', title: '流水-分片' },
  ],
  test_cases: [
    { id: 21, title: 'TC-正常', result: 'pass', system_requirement_id: 11 },
    { id: 22, title: 'TC-失败', result: 'fail', system_requirement_id: 12 },
  ],
  acceptance: 'AI 结论：整体风险可控',
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('AcceptanceTab', () => {
  it('sharded matrix: repo groups, per-shard coverage/fail rows, stats bar, entry summary, AI conclusion', () => {
    const { w } = mountTab(SHARDED)
    // stats bar
    const stats = w.find('.flex.flex-wrap.gap-1\\.5')
    expect(stats.text()).toContain('系统需求 3')
    expect(stats.text()).toContain('已覆盖 2')
    expect(stats.text()).toContain('未覆盖 1')
    expect(stats.text()).toContain('通过 1')
    expect(stats.text()).toContain('失败 1')
    expect(stats.text()).toContain('未执行 0')

    // shard matrix: two repo groups in backend order, rows = system requirements
    const groups = w.findAll('.p-3.border-b')
    expect(groups.map((g) => g.find('button').text())).toEqual(['core-banking', 'portal'])
    const core = groups[0].findAll('tbody tr')
    expect(core).toHaveLength(2)
    expect(core[0].text()).toContain('余额查询-分片')
    expect(core[0].text()).toContain('（余额查询）')
    expect(core[0].text()).toContain('⚠') // ambiguity rides the entry via reqAmbiguity
    expect(core[0].text()).toContain('TC-正常 · 通过')
    expect(core[0].find('td:last-child .badge').classes()).toContain('badge-success')
    expect(core[1].classes()).toContain('bg-error/5') // shard with a failing case
    expect(core[1].text()).toContain('TC-失败 · 失败')
    const portal = groups[1].findAll('tbody tr')
    expect(portal).toHaveLength(1)
    expect(portal[0].text()).toContain('（无关联用例）')
    expect(portal[0].find('td:last-child .badge').text()).toBe('未覆盖 ⚠')

    // requirement-entry summary (one level up from shards)
    expect(w.text()).toContain('需求条目汇总')
    expect(w.text()).toContain('系统需求 1 条，已覆盖 1 条') // the covered requirement → SR11 covered
    expect(w.text()).toContain('系统需求 1 条，已覆盖 0 条') // the uncovered requirement → SR13 uncovered

    // AI conclusion collapses into details
    expect(w.find('details').text()).toContain('AI 结论：整体风险可控')
  })

  it('empty: no system requirements shows the empty state, no gate entries anywhere', () => {
    const { w } = mountTab()
    expect(w.text()).toContain('尚无系统需求分片')
    expect(w.findAll('table')).toHaveLength(0)
    expect(w.findAll('button').map((b) => b.text())).not.toContain('通过验收（B7 审批）→')
  })
})
