// @vitest-environment jsdom
// WorkflowCard.spec.ts (batch3 task E step 11): the workflow column as a dual-inject
// component (FeatureDetailKey + WorkflowRunsKey) — run menu with active selection and
// paused badge, node stepper (status badges, gate comment, output JSON pretty-print),
// the D triple paused presentation (pause button swap / run badge / warning bar) with
// step-warning on the current node, the degraded banner, the autoRefresh toggle, gate
// approve/reject RBAC denial (btn-disabled + denied title), the reject-target select
// fed by nodesBefore, the §9.4 c B4:SR shard select appearing only for a B4 target
// with system requirements, the no-runs empty state, and the E4 spec pin badge with
// the full pin list in its title.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import { FeatureDetailKey, type FeatureDetailCtx } from '../useFeatureDetail'
import { WorkflowRunsKey, type WorkflowRuns } from '../useWorkflowRuns'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))

import WorkflowCard from '../WorkflowCard.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

// node fixture: B1/B4 done, B5 gate (waiting) — B5's reject-target select lists B1
// and B4 (nodesBefore), so picking B4 exercises the §9.4 c shard encoding path
const NODES = {
  5: [
    { node_id: 'B1', title: 'PRD 解析', step: 1, status: 'done', gate_role: 'ai', output_json: '{"k": 1}' },
    { node_id: 'B4', title: '分片生成', step: 2, status: 'done', gate_role: 'human' },
    { node_id: 'B5', title: '计划生成', step: 3, status: 'waiting_gate', gate_role: 'human', gate_comment: '请确认计划' },
    { node_id: 'B6', title: '用例生成', step: 4, status: 'failed', error: 'boom' },
  ],
}

function mountCard(f: {
  runs?: any[]
  nodes?: Record<number, any[]>
  sysreqs?: any[]
  activeRun?: number | null
  runStatus?: string
  degraded?: boolean
  canWrite?: boolean
  canConfirm?: boolean
  templateVersions?: string
} = {}) {
  const runs = ref<any[]>(f.runs ?? [{ id: 5, key: 'WR0005', status: f.runStatus ?? 'waiting_gate', template_versions: f.templateVersions }])
  const nodes = ref<Record<number, any[]>>(f.nodes ?? NODES)
  const sysreqs = ref<any[]>(f.sysreqs ?? [{ id: 11, key: 'SR0011', repo_name: 'core-banking', title: '余额查询分片' }])
  const activeRun = ref<number | null>(f.activeRun ?? 5)
  const canWrite = computed(() => f.canWrite ?? true)
  const canConfirm = computed(() => f.canConfirm ?? true)
  const activeRunRow = computed(() => runs.value.find((r) => r.id === activeRun.value) || null)
  const wf = {
    activeRun,
    activeRunRow,
    acting: ref(false),
    degraded: ref(!!f.degraded),
    autoRefresh: ref(true),
    pause: vi.fn(),
    resume: vi.fn(),
    start: vi.fn(),
    decide: vi.fn(),
    rerun: vi.fn(),
    branch: vi.fn(),
    refreshAfterOp: vi.fn(),
    stepClass: (n: any) => {
      if (n.status === 'done') return 'step-success'
      if (n.status === 'rejected' || n.status === 'failed') return 'step-error'
      if (n.status === 'waiting_gate') return 'step-warning'
      return ''
    },
    nodesBefore: (node: any) => (nodes.value[activeRun.value!] || []).filter((x: any) => x.step < node.step && x.node_id !== node.node_id),
    tplPinsTitle: (run: any) => {
      try {
        const pins = JSON.parse(run?.template_versions || '{}')
        const parts = Object.entries(pins).map(([k, x]: [string, any]) => `${k}@v${x?.version}`)
        return parts.length ? `模板 pin：${parts.join(' · ')}` : ''
      } catch { return '' }
    },
    activeSpecPin: computed(() => {
      try { return JSON.parse(activeRunRow.value?.template_versions || '{}')?.spec?.version ?? null } catch { return null }
    }),
    rejectTargets: ref<Record<string, string>>({}),
    rejectSRs: ref<Record<string, number>>({}),
  } as unknown as WorkflowRuns
  const ctx = {
    runs, nodes, sysreqs, canWrite, canConfirm,
    deniedText: '无编辑权限', confirmDeniedText: '无审批权限',
  } as unknown as FeatureDetailCtx
  const w = mount(WorkflowCard, {
    global: { plugins: [i18n], provide: { [FeatureDetailKey as symbol]: ctx, [WorkflowRunsKey as symbol]: wf } },
  })
  return { w, wf: wf as any, activeRun }
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('WorkflowCard', () => {
  it('run menu: entries with active class; paused run carries the warning badge; empty state without runs', async () => {
    const { w, activeRun } = mountCard({ runs: [{ id: 5, status: 'waiting_gate' }, { id: 6, status: 'paused' }], activeRun: 5 })
    const items = w.findAll('ul.menu a')
    expect(items).toHaveLength(2)
    expect(items[0].classes()).toContain('active')
    expect(items[1].classes()).not.toContain('active')
    expect(items[1].text()).toContain('已暂停') // runStatusName badge
    await items[1].trigger('click')
    expect(activeRun.value).toBe(6) // menu writes the shared selection

    const empty = mountCard({ runs: [], nodes: {}, activeRun: null })
    expect(empty.w.text()).toContain('尚未启动 workflow')
  })

  it('stepper: status badges, gate comment, node error, pretty-printed output JSON', () => {
    const { w } = mountCard()
    const steps = w.findAll('li.step')
    expect(steps).toHaveLength(4)
    expect(steps[0].text()).toContain('B1 PRD 解析')
    expect(steps[0].text()).toContain('已完成')
    expect(steps[0].find('pre').text()).toContain('"k": 1') // pretty-printed JSON
    expect(steps[2].text()).toContain('请确认计划') // gate_comment
    expect(steps[3].text()).toContain('boom') // node error
  })

  it('waiting_gate row: approve/reject gated by canConfirm (aria-disabled + btn-disabled + denied title), branch always available', async () => {
    const { w, wf } = mountCard({ canConfirm: false })
    const approve = w.findAll('button').find((b) => b.text() === '通过')!
    const reject = w.findAll('button').find((b) => b.text() === '驳回')!
    expect(approve.attributes('aria-disabled')).toBe('true')
    expect(approve.classes()).toContain('btn-disabled')
    expect(approve.attributes('title')).toBe('无审批权限')
    expect(reject.attributes('aria-disabled')).toBe('true')
    expect(reject.attributes('title')).toBe('无审批权限')
    // denied activation is swallowed by the DeniedButton wrapper: the layer's decide never fires
    await approve.trigger('click')
    expect(wf.decide).not.toHaveBeenCalled()
    await w.findAll('button').find((b) => b.text() === '分叉')!.trigger('click')
    expect(wf.branch).toHaveBeenCalledWith(5, 'B5')

    const ok = mountCard({ canConfirm: true })
    const okApprove = ok.w.findAll('button').find((b) => b.text() === '通过')!
    expect(okApprove.attributes('aria-disabled')).toBeUndefined()
    await okApprove.trigger('click')
    expect((ok.wf as any).decide).toHaveBeenCalledWith(5, 'B5', true)
  })

  it('reject target select lists preceding nodes; picking B4 reveals the §9.4 c shard select', async () => {
    const { w } = mountCard()
    const sel = w.findAll('select').find((s) => s.findAll('option').some((o) => o.text() === '驳回至 B1'))!
    expect(sel.findAll('option').map((o) => o.text())).toEqual(['重跑本节点', '驳回至 B1', '驳回至 B4']) // nodesBefore of B5: B1 + B4
    expect(w.findAll('select').filter((s) => s.attributes('aria-label') === 'B4 驳回分片')).toHaveLength(0)
    await sel.setValue('B4')
    const shard = w.findAll('select').find((s) => s.attributes('aria-label') === 'B4 驳回分片')!
    // label shows the shard's SR key (numeric id stays the machine value, B4:SR{id} protocol)
    expect(shard.findAll('option').map((o) => o.text())).toEqual(['整节点（不分片）', 'SR0011 · core-banking 余额查询分片'])
  })

  it('failed node renders the rerun action gated by canWrite', async () => {
    const denied = mountCard({ canWrite: false })
    const rerunBtn = denied.w.findAll('button').find((b) => b.text() === '重跑此步')!
    expect(rerunBtn.attributes('aria-disabled')).toBe('true')
    expect(rerunBtn.classes()).toContain('btn-disabled')
    expect(rerunBtn.attributes('title')).toBe('无编辑权限')
    await rerunBtn.trigger('click')
    expect(denied.wf.rerun).not.toHaveBeenCalled()

    const { w, wf } = mountCard()
    await w.findAll('button').find((b) => b.text() === '重跑此步')!.trigger('click')
    expect(wf.rerun).toHaveBeenCalledWith(5, 'B6')
  })

  it('D triple paused presentation: pause button swap, run badge, warning bar + step-warning on the gate node', () => {
    // running/waiting_gate → pause button
    const live = mountCard({ runStatus: 'running' })
    expect(live.w.text()).toContain('暂停')
    expect(live.w.text()).not.toContain('恢复')

    // paused → resume button + banner; the waiting_gate step keeps step-warning
    const paused = mountCard({ runStatus: 'paused' })
    expect(paused.w.text()).toContain('恢复')
    const banner = paused.w.find('[role="status"]')
    expect(banner.text()).toContain('Run WR0005 已手动暂停：节点进度保留')
    const gateStep = paused.w.findAll('li.step').find((s) => s.text().includes('B5'))!
    expect(gateStep.classes()).toContain('step-warning')
  })

  it('degraded banner + autoRefresh toggle rides the workflow layer state', async () => {
    const { w, wf } = mountCard({ degraded: true })
    expect(w.find('.alert-warning').text()).toContain('实时刷新暂时不可用')
    const toggle = w.find('input.toggle')
    expect((toggle.element as HTMLInputElement).checked).toBe(true)
    await toggle.setValue(false)
    expect(wf.autoRefresh.value).toBe(false)
  })

  it('E4 pins: spec@v badge with the full pin list in its title; run menu items carry their pins', () => {
    const { w } = mountCard({ templateVersions: JSON.stringify({ spec: { name: 'spec', version: 3 }, plan: { name: 'plan', version: 2 } }) })
    const badge = w.find('h4 .badge')
    expect(badge.text()).toBe('spec@v3')
    expect(badge.attributes('title')).toBe('模板 pin：spec@v3 · plan@v2')
    expect(w.find('ul.menu a').attributes('title')).toBe('模板 pin：spec@v3 · plan@v2')
  })
})
