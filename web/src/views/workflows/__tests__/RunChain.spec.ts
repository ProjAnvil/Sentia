// @vitest-environment jsdom
// RunChain.spec.ts: the horizontal stage bar — static eight-stage definition
// (order mirrors model.WorkflowSteps semantics; stage labels only — no Bx node
// codes, no owning-group badges, 2026-11-18 ruling), status glyphs
// (step-success / step-error / step-warning), the current-gate data-current
// marker, and the missing-node fallback (a stage without runtime data renders
// as pending, never disappears).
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

function mountChain(map?: Map<string, any>, extraProps: { selected?: string } = {}) {
  return mount(RunChain, { global: { plugins: [i18n] }, props: { nodes: map, ...extraProps } })
}

const stepIds = (w: ReturnType<typeof mountChain>) =>
  w.findAll('li.step').map((s) => s.attributes('data-testid')?.replace('wf-step-', ''))

describe('RunChain', () => {
  it('renders the eight stages in order with stage titles only — no Bx codes, no group badges', () => {
    const w = mountChain()
    const steps = w.findAll('li.step')
    expect(steps).toHaveLength(8)
    expect(stepIds(w)).toEqual(['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7', 'B8'])
    // stage titles render; the Bx machine ids stay in data-testid only
    expect(steps[0].text()).toContain('需求分析')
    expect(steps[0].text()).not.toContain('B1')
    expect(steps[3].text()).toContain('生成 spec')
    expect(steps[5].text()).toContain('生成测试用例')
    expect(steps[7].text()).toContain('发布文档填写')
    // no owning-group chips anywhere (the zh group names for product/testing collide
    // with stage titles; architect/operations don't — and no .badge may render at all)
    expect(w.text()).not.toContain('架构')
    expect(w.text()).not.toContain('运维')
    expect(w.findAll('.badge').length).toBe(0)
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
  })

  it('current gate: the waiting stage is marked data-current; the marker rides the bar itself', () => {
    const w = mountChain(nodes({ B1: { status: 'done' }, B2: { status: 'done' }, B3: { status: 'waiting_gate', assignee: '张三' } }))
    expect(w.find('[data-testid="wf-step-B3"]').attributes('data-current')).toBe('true')
    // non-waiting stages never carry the highlight
    expect(w.find('[data-testid="wf-step-B1"]').attributes('data-current')).toBeUndefined()
    expect(w.find('[data-testid="wf-step-B5"]').attributes('data-current')).toBeUndefined()
  })

  it('dots are the navigation: clicking a stage emits select; the selected dot is marked', async () => {
    const w = mountChain(nodes({ B1: { status: 'done' }, B2: { status: 'waiting_gate' } }))
    await w.find('[data-testid="wf-step-B4"]').trigger('click')
    expect(w.emitted('select')).toEqual([['B4']])

    const sel = mountChain(nodes({ B1: { status: 'done' } }), { selected: 'B1' })
    const el = sel.find('[data-testid="wf-step-B1"]')
    expect(el.attributes('data-selected')).toBe('true')
    expect(el.attributes('aria-pressed')).toBe('true')
    expect(el.find('span').classes()).toContain('text-primary')
    expect(sel.find('[data-testid="wf-step-B2"]').attributes('data-selected')).toBeUndefined()
  })

  it('missing node data falls back to pending: the stage renders (never disappears) without a glyph class', () => {
    const w = mountChain(nodes({ B8: { status: 'done' } }))
    const steps = w.findAll('li.step')
    expect(steps).toHaveLength(8) // all eight static stages stay rendered
    for (const id of ['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7']) {
      const el = w.find(`[data-testid="wf-step-${id}"]`)
      expect(el.classes()).not.toContain('step-success')
      expect(el.classes()).not.toContain('step-error')
      expect(el.classes()).not.toContain('step-warning')
    }
    expect(w.find('[data-testid="wf-step-B8"]').classes()).toContain('step-success')
  })
})
