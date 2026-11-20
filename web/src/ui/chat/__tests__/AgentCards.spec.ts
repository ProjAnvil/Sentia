// @vitest-environment jsdom
// AgentCards.spec.ts — the agent tool-layer chat components (agent-tools spec
// 2026-11-21): ToolTimeline (one row per call, superseded tool_start rows merged into
// their tool_end, collapsed summary for finished turns) and ConfirmCard (pending
// buttons emit the decision; terminal states render one-line records).
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ToolTimeline from '../ToolTimeline.vue'
import ConfirmCard from '../ConfirmCard.vue'

const i18n = createI18n({
  legacy: false,
  locale: 'zh-CN',
  messages: { 'zh-CN': { chat: {
    toolsSummary: '执行了 {n} 个操作', toolsPendingConfirm: '1 个待确认',
    confirmTitle: '待确认的操作（{n} 项）', confirmApprove: '确认执行', confirmCancel: '取消',
    confirmExecuting: '执行中…', confirmApproved: '已确认执行', confirmRejected: '已取消', confirmExpired: '确认已过期，请重新发起',
  } } },
})

const mountTT = (events: any[], live: boolean) =>
  mount(ToolTimeline, { props: { events, live }, global: { plugins: [i18n] } })

describe('ToolTimeline', () => {
  it('shows one row per call with its final status (start merged into end)', () => {
    const w = mountTT([
      { type: 'tool_start', name: 'sentia_search_entities' },
      { type: 'tool_end', name: 'sentia_search_entities' },
      { type: 'tool_end', name: 'sentia_get_run_status' },
    ], true)
    expect(w.findAll('li')).toHaveLength(2)
    expect(w.findAll('li')[0].text()).toContain('sentia_search_entities')
  })

  it('flags denied rows and keeps running rows dotted while live', () => {
    const w = mountTT([
      { type: 'tool_start', name: 'sentia_create_feature' },
      { type: 'tool_end', name: 'sentia_create_defect', denied: true, content: 'PERMISSION_DENIED' },
    ], true)
    const rows = w.findAll('li')
    expect(rows[0].find('.loading-dots').exists()).toBe(true)
    expect(rows[1].text()).toContain('PERMISSION_DENIED')
  })

  it('collapses to a summary when the turn is finished, expands on click', async () => {
    const w = mountTT([{ type: 'tool_end', name: 'sentia_search_entities' }], false)
    expect(w.find('[data-testid="tool-timeline-summary"]').text()).toContain('1')
    expect(w.findAll('li')).toHaveLength(0)
    await w.find('[data-testid="tool-timeline-summary"]').trigger('click')
    expect(w.findAll('li')).toHaveLength(1)
  })
})

const conf = { thread_id: 'chat-1-1', actions: [{ name: 'sentia_create_feature', args: { title: 'X' }, summary: 'create' }] }

describe('ConfirmCard', () => {
  it('pending state emits approve/reject decisions', async () => {
    const w = mount(ConfirmCard, { props: { confirmation: conf, state: 'pending' }, global: { plugins: [i18n] } })
    await w.find('[data-testid="confirm-approve"]').trigger('click')
    expect(w.emitted('decision')?.[0]).toEqual(['approve'])
    await w.find('[data-testid="confirm-cancel"]').trigger('click')
    expect(w.emitted('decision')?.[1]).toEqual(['reject'])
  })

  it('terminal states render records without buttons', () => {
    for (const state of ['approved', 'rejected', 'expired', 'executing'] as const) {
      const w = mount(ConfirmCard, { props: { confirmation: conf, state }, global: { plugins: [i18n] } })
      expect(w.find('[data-testid="confirm-approve"]').exists()).toBe(false)
      expect(w.find('[data-testid="confirm-cancel"]').exists()).toBe(false)
    }
    const done = mount(ConfirmCard, { props: { confirmation: conf, state: 'approved' }, global: { plugins: [i18n] } })
    expect(done.find('[data-testid="confirm-approved"]').exists()).toBe(true)
  })
})
