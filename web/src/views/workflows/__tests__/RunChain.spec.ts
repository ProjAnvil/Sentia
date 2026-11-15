// @vitest-environment jsdom
// RunChain.spec.ts (workflows page, 2026-11-15): the B1-B8 chain visualization —
// static eight-step definition (order/titles/gate roles mirror model.WorkflowSteps
// semantics), node status glyphs reusing the WorkflowCard stepper language
// (step-success / step-error / step-warning), the current gate highlight carrying
// its owning-group badge plus the assignee marker, and the missing-node fallback
// (a chain step without runtime data renders as pending, never disappears).
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import RunChain from '../RunChain.vue'

const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })

// node fixture helper: a Map keyed by node_id carrying only what the chain reads
// (status/assignee) — the page owns fetching, the component owns presentation
function nodes(entries: Record<string, any> = {}) {
  return new Map(Object.entries(entries))
}

function mountChain(map?: Map<string, any>) {
  return mount(RunChain, { global: { plugins: [i18n] }, props: { nodes: map } })
}

const stepIds = (w: ReturnType<typeof mountChain>) =>
  w.findAll('li.step').map((s) => s.attributes('data-testid')?.replace('wf-step-', ''))

describe('RunChain', () => {
  it('renders the eight steps in B1→B8 order with static titles and owning groups', () => {
    const w = mountChain()
    const steps = w.findAll('li.step')
    expect(steps).toHaveLength(8)
    expect(stepIds(w)).toEqual(['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7', 'B8'])
    // static titles/gate roles mirror the backend WorkflowSteps semantics
    expect(steps[0].text()).toContain('B1')
    expect(steps[0].text()).toContain('上传产品文档')
    expect(steps[0].text()).toContain('产品') // groupName badge
    expect(steps[3].text()).toContain('生成 spec')
    expect(steps[3].text()).toContain('架构') // B4 → architect
    expect(steps[5].text()).toContain('生成测试用例')
    expect(steps[5].text()).toContain('测试') // B6 → testing
    expect(steps[7].text()).toContain('发布文档填写')
    expect(steps[7].text()).toContain('运维') // B8 → operations
  })

  it('status glyphs follow each node status: done→success, failed/rejected→error, waiting_gate→warning, pending/running→plain', () => {
    const w = mountChain(
      nodes({
        B1: { status: 'done' },
        B2: { status: 'failed' },
        B3: { status: 'waiting_gate' },
        B4: { status: 'rejected' },
        B6: { status: 'running' },
        B8: { status: 'done' },
      }),
    )
    const cls = (id: string) => w.find(`[data-testid="wf-step-${id}"]`).classes()
    expect(cls('B1')).toContain('step-success')
    expect(cls('B2')).toContain('step-error')
    expect(cls('B3')).toContain('step-warning')
    expect(cls('B4')).toContain('step-error')
    expect(cls('B6')).not.toContain('step-success')
    expect(cls('B6')).not.toContain('step-warning')
    // status badge text rides the labels single source (nodeStatusName)
    expect(w.find('[data-testid="wf-step-B1"]').text()).toContain('已完成')
    expect(w.find('[data-testid="wf-step-B2"]').text()).toContain('失败')
  })

  it('current gate: the waiting node is marked data-current and carries the assignee badge', () => {
    const w = mountChain(nodes({ B1: { status: 'done' }, B2: { status: 'done' }, B3: { status: 'waiting_gate', assignee: '张三' } }))
    const current = w.find('[data-testid="wf-step-B3"]')
    expect(current.attributes('data-current')).toBe('true')
    expect(current.text()).toContain('当前') // current-gate marker
    expect(current.text()).toContain('指派给 张三') // assignee ownership marker
    // non-waiting steps never carry the highlight
    expect(w.find('[data-testid="wf-step-B1"]').attributes('data-current')).toBeUndefined()
    expect(w.find('[data-testid="wf-step-B5"]').attributes('data-current')).toBeUndefined()
  })

  it('missing node data falls back to pending: the step renders (never disappears) without a glyph class', () => {
    const w = mountChain(nodes({ B8: { status: 'done' } }))
    const steps = w.findAll('li.step')
    expect(steps).toHaveLength(8) // all eight static steps stay rendered
    for (const id of ['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7']) {
      const el = w.find(`[data-testid="wf-step-${id}"]`)
      expect(el.classes()).not.toContain('step-success')
      expect(el.classes()).not.toContain('step-error')
      expect(el.classes()).not.toContain('step-warning')
      expect(el.text()).toContain('待执行') // nodeStatusName('pending')
    }
    expect(w.find('[data-testid="wf-step-B8"]').classes()).toContain('step-success')
  })
})
