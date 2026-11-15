// @vitest-environment jsdom
// AcceptanceTab.spec.ts (batch3 task E step 6): the B7 acceptance report as an
// inject-based tab — the sharded matrix fixture (repo groups, per-shard rows,
// covered/uncovered, stats bar, requirement-entry summary, entry-level legacy
// section, AI conclusion), the legacy requirement-entry fallback when no system
// requirements exist, the B7 gate buttons' disabled states, and the
// approve/reject flows (approve skips confirmation, reject prompts a required
// comment and targets B6; since step 11 both refresh through the workflow
// layer's refreshAfterOp fast path — ctx.load() only without the layer).
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../../i18n/zh-CN'
import { FeatureDetailKey, type FeatureDetailCtx } from '../../useFeatureDetail'
import { WorkflowRunsKey } from '../../useWorkflowRuns'

vi.mock('../../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../../ui/feedback', () => ({
  toast: vi.fn(),
  promptDialog: vi.fn(async () => null),
}))

import AcceptanceTab from '../AcceptanceTab.vue'
import { api } from '../../../../api/http'
import { toast, promptDialog } from '../../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// ctx fixture: same field set the tab injects; sysreqGroups mirrors the ctx's
// grouping logic (backend order preserved, grouped by repo_id). The workflow
// layer rides along as a refreshAfterOp spy (the step-11 fast path); pass
// noWorkflowLayer to exercise the ctx.load() fallback.
function mountTab(f: {
  requirements?: any[]
  sysreqs?: any[]
  test_cases?: any[]
  acceptance?: string
  runs?: any[]
  nodes?: Record<number, any[]>
  canConfirm?: boolean
  noWorkflowLayer?: boolean
} = {}) {
  const requirements = ref<any[]>(f.requirements ?? [])
  const sysreqs = ref<any[]>(f.sysreqs ?? [])
  const artifacts = ref<any>({ test_cases: f.test_cases ?? [], acceptance: f.acceptance })
  const runs = ref<any[]>(f.runs ?? [])
  const nodes = ref<Record<number, any[]>>(f.nodes ?? {})
  const canConfirm = computed(() => f.canConfirm ?? true)
  const load = vi.fn()
  const refreshAfterOp = vi.fn()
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
    requirements, sysreqs, artifacts, runs, nodes, canConfirm,
    confirmDeniedText: '无审批权限', load, sysreqGroups, reqAmbiguity,
  } as unknown as FeatureDetailCtx
  const provide: Record<symbol, any> = { [FeatureDetailKey as symbol]: ctx }
  if (!f.noWorkflowLayer) provide[WorkflowRunsKey as symbol] = { refreshAfterOp }
  const w = mount(AcceptanceTab, { global: { plugins: [i18n], provide } })
  return { w, load, refreshAfterOp }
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
    { id: 23, title: 'TC-存量', result: 'pass', requirement_id: 2 },
  ],
  acceptance: 'AI 结论：整体风险可控',
}

const GATE = { runs: [{ id: 5, status: 'waiting_gate' }], nodes: { 5: [{ node_id: 'B7', status: 'waiting_gate' }] } }

beforeEach(() => {
  vi.clearAllMocks()
})

describe('AcceptanceTab', () => {
  it('sharded matrix: repo groups, per-shard coverage/fail rows, stats bar, entry summary, legacy section, AI conclusion', () => {
    const { w } = mountTab(SHARDED)
    // stats bar
    const stats = w.find('.flex.flex-wrap.gap-1\\.5')
    expect(stats.text()).toContain('系统需求 3')
    expect(stats.text()).toContain('已覆盖 2')
    expect(stats.text()).toContain('未覆盖 1')
    expect(stats.text()).toContain('通过 2')
    expect(stats.text()).toContain('失败 1')
    expect(stats.text()).toContain('未执行 0')

    // shard matrix: two repo groups in backend order, rows = system requirements
    const groups = w.findAll('.p-2.border-b')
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

    // entry-level legacy test-case section keeps the entry × case basis
    expect(w.text()).toContain('条目级存量用例（未挂分片）')
    expect(w.text()).toContain('TC-存量 · 通过')

    // AI conclusion collapses into details
    expect(w.find('details').text()).toContain('AI 结论：整体风险可控')
  })

  it('legacy fallback: without system requirements the requirement-entry matrix renders (same basis as the B7 engine)', () => {
    const { w } = mountTab({
      requirements: [{ id: 1, title: '余额查询' }, { id: 2, title: '流水导出' }],
      sysreqs: [],
      test_cases: [{ id: 21, title: 'TC-正常', result: 'pass', requirement_id: 1 }],
    })
    const stats = w.find('.flex.flex-wrap.gap-1\\.5')
    expect(stats.text()).toContain('需求 2')
    expect(stats.text()).toContain('已覆盖 1')
    expect(stats.text()).toContain('未覆盖 1')
    // exactly one matrix table, no repo groups, no shard-era sections
    expect(w.findAll('table')).toHaveLength(1)
    expect(w.text()).not.toContain('需求条目汇总')
    expect(w.text()).not.toContain('条目级存量用例（未挂分片）')
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('余额查询')
    expect(rows[0].text()).toContain('TC-正常 · 通过')
    expect(rows[1].text()).toContain('（无关联用例）')
    expect(rows[1].find('td:last-child .badge').text()).toBe('未覆盖 ⚠')
  })

  it('empty: no requirements and no sysreqs shows the B1 empty state', () => {
    const { w } = mountTab()
    expect(w.text()).toContain('B1 尚未产出需求条目')
    expect(w.findAll('table')).toHaveLength(0)
  })

  it('B7 buttons: disabled without a waiting_gate B7 run; btn-disabled + denied title without gate:confirm', () => {
    // no gate: buttons disabled via the disabled attr, title explains why (no btn-disabled — canConfirm is true)
    const idle = mountTab(SHARDED)
    const approveIdle = idle.w.findAll('button').find((b) => b.text() === '通过验收（B7 审批）→')!
    expect(approveIdle.attributes('disabled')).toBeDefined()
    expect(approveIdle.classes()).not.toContain('btn-disabled')
    expect(approveIdle.attributes('title')).toBe('B7 未处于等待审批状态')

    // gate present but canConfirm false: aria-disabled + btn-disabled + denied title (the native
    // disabled attr rides b7GateRun only — state and permission never share one expression)
    const denied = mountTab({ ...SHARDED, ...GATE, canConfirm: false })
    const rejectDenied = denied.w.findAll('button').find((b) => b.text() === '驳回至 B6（重新生成用例）')!
    expect(rejectDenied.attributes('aria-disabled')).toBe('true')
    expect(rejectDenied.classes()).toContain('btn-disabled')
    expect(rejectDenied.attributes('disabled')).toBeUndefined()
    expect(rejectDenied.attributes('title')).toBe('无审批权限')
  })

  it('approve B7: fires the approve endpoint without confirmation, toasts and refreshes via the workflow fast path', async () => {
    const { w, load, refreshAfterOp } = mountTab({ ...SHARDED, ...GATE })
    const approve = w.findAll('button').find((b) => b.text() === '通过验收（B7 审批）→')!
    expect(approve.attributes('disabled')).toBeUndefined()
    await approve.trigger('click')
    await flushPromises()
    expect(promptDialog).not.toHaveBeenCalled() // gate approve skips confirmation by convention
    expect(api.post).toHaveBeenCalledWith('/runs/5/nodes/B7/approve', { comment: '确认' })
    expect(toast).toHaveBeenCalledWith('B7 验收已通过，进入 B8 发布文档', 'success')
    expect(refreshAfterOp).toHaveBeenCalledTimes(1) // step-11 fast path: polling tick, not a bare load
    expect(load).not.toHaveBeenCalled()
  })

  it('reject B7: required-comment prompt; cancel sends nothing, confirm rejects back to B6 and refreshes', async () => {
    const { w, refreshAfterOp } = mountTab({ ...SHARDED, ...GATE })
    const reject = w.findAll('button').find((b) => b.text() === '驳回至 B6（重新生成用例）')!
    await reject.trigger('click')
    await flushPromises()
    expect(promptDialog).toHaveBeenCalledWith('驳回意见（必填）', '驳回验收至 B6', '', true)
    expect(api.post).not.toHaveBeenCalled() // cancelled prompt: nothing fires

    ;(promptDialog as ReturnType<typeof vi.fn>).mockResolvedValueOnce('用例覆盖不足')
    await reject.trigger('click')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/runs/5/nodes/B7/reject', { comment: '用例覆盖不足', reject_target: 'B6' })
    expect(toast).toHaveBeenCalledWith('已驳回至 B6：workflow 将重新生成测试用例', 'success')
    expect(refreshAfterOp).toHaveBeenCalledTimes(1)
  })

  it('without the workflow layer (isolated mount): the B7 actions fall back to ctx.load()', async () => {
    const { w, load } = mountTab({ ...SHARDED, ...GATE, noWorkflowLayer: true })
    const approve = w.findAll('button').find((b) => b.text() === '通过验收（B7 审批）→')!
    await approve.trigger('click')
    await flushPromises()
    expect(api.post).toHaveBeenCalledWith('/runs/5/nodes/B7/approve', { comment: '确认' })
    expect(load).toHaveBeenCalledTimes(1)
  })
})
