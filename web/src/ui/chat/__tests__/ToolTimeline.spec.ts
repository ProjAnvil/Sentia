// @vitest-environment jsdom
// ToolTimeline.spec.ts — the kbcli_search row expands into its stage report
// without introducing a new SSE event: stages arrive on the tool_end card.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ToolTimeline from '../ToolTimeline.vue'
import type { ToolEvent } from '../../useChatStream'

const i18n = createI18n({
  legacy: false,
  locale: 'en-US',
  messages: { 'en-US': { chat: {
    toolsSummary: '{n} operations executed', toolsPendingConfirm: '1 awaiting confirmation',
    densityLabel: 'Tool detail density', densityCompact: 'Compact', densityBalanced: 'Balanced', densityDetailed: 'Detailed',
    toolStateRunning: 'Running', toolStateOk: 'Done', toolStateFailed: 'Failed', toolStateDenied: 'Denied',
    kbStages: 'Retrieval stages',
    kb: { stageName: 'Stage', stageStatus: 'Status', stageDuration: 'Duration' },
  } } },
})

const events: ToolEvent[] = [
  { type: 'tool_start', name: 'kbcli_search' },
  {
    type: 'tool_end', name: 'kbcli_search', content: 'evidence',
    card: {
      kind: 'kb_search',
      stages: [{ name: 'index', ran: 'ready', duration_ms: 7 }, { name: 'retrieval', ran: 'hybrid', duration_ms: 12 }],
      evidence: [{ number: 1, kb: 'docs', path: '/kb/a.md' }],
    },
  },
]

describe('ToolTimeline', () => {
  it('expands stage details under kbcli_search', async () => {
    const wrapper = mount(ToolTimeline, {
      props: { events, live: true },
      global: { plugins: [i18n] },
    })
    expect(wrapper.find('[data-testid="tool-timeline-stages"]').exists()).toBe(false)
    const toggle = wrapper.find('[data-testid="tool-timeline-stages-toggle"]')
    expect(toggle.exists()).toBe(true)
    await toggle.trigger('click')
    const detail = wrapper.find('[data-testid="tool-timeline-stages"]')
    expect(detail.exists()).toBe(true)
    expect(detail.text()).toContain('Retrieval stages')
    expect(detail.text()).toContain('retrieval')
    expect(detail.text()).toContain('hybrid')
  })

  it('labels each stage with typed name/status/duration columns', async () => {
    const wrapper = mount(ToolTimeline, {
      props: { events, live: true },
      global: { plugins: [i18n] },
    })
    await wrapper.find('[data-testid="tool-timeline-stages-toggle"]').trigger('click')
    const detail = wrapper.find('[data-testid="tool-timeline-stages"]').text()
    expect(detail, 'stage name header').toContain('Stage')
    expect(detail, 'stage status header').toContain('Status')
    expect(detail, 'stage duration header').toContain('Duration')
    expect(detail, 'duration is rendered').toContain('7ms')
  })

  it('defaults to balanced and cycles detailed → compact for a finished success turn', async () => {
    const success: ToolEvent[] = [
      { type: 'tool_start', name: 'sentia_search_entities' },
      { type: 'tool_end', name: 'sentia_search_entities', content: 'ok' },
      { type: 'tool_end', name: 'sentia_read_file', content: 'ok' },
    ]
    const w = mount(ToolTimeline, { props: { events: success, live: false }, global: { plugins: [i18n] } })
    const density = w.get('[data-testid="tool-density"]')
    expect(density.text(), 'saved default is balanced').toContain('Balanced')
    expect(w.find('[data-testid="tool-timeline-summary"]').exists(), 'all-success turn folds').toBe(true)
    expect(w.findAll('li')).toHaveLength(0)

    await density.trigger('click')
    expect(density.text()).toContain('Detailed')
    expect(w.find('[data-testid="tool-timeline-summary"]').exists()).toBe(false)
    expect(w.findAll('li')).toHaveLength(2)

    await density.trigger('click')
    expect(density.text()).toContain('Compact')
    expect(w.find('[data-testid="tool-timeline-summary"]').exists()).toBe(true)
    expect(w.findAll('li')).toHaveLength(0)
  })

  it('pins detailed while a step is still running, even when the saved density is compact', async () => {
    const w = mount(ToolTimeline, {
      props: { events: [{ type: 'tool_start', name: 'kbcli_search' }], live: false },
      global: { plugins: [i18n] },
    })
    const density = w.get('[data-testid="tool-density"]')
    expect(density.text()).toContain('Detailed')
    expect(density.attributes('disabled')).toBeDefined()
    expect(w.find('[data-testid="tool-timeline-summary"]').exists()).toBe(false)
    expect(w.findAll('li')).toHaveLength(1)
    expect(w.text()).toContain('kbcli_search')
  })

  it('pairs repeated tool calls by invocation instead of tool name', async () => {
    const repeated: ToolEvent[] = [
      { type: 'tool_start', name: 'kbcli_search' },
      { type: 'tool_start', name: 'kbcli_search' },
      { type: 'tool_end', name: 'kbcli_search', content: 'first' },
      { type: 'tool_end', name: 'sentia_read_file', content: 'ok' },
      { type: 'tool_end', name: 'kbcli_search', content: 'second' },
    ]
    const w = mount(ToolTimeline, {
      props: { events: repeated, live: false },
      global: { plugins: [i18n] },
    })
    await w.get('[data-testid="tool-density"]').trigger('click')
    const rows = w.findAll('li')
    expect(rows, 'each call owns one row').toHaveLength(3)
    expect(w.text(), 'no call stays stuck as running').not.toContain('Running')
    expect(rows[0].text()).toContain('first')
    expect(rows[1].text()).toContain('second')
  })

  it('shows failed and denied rows directly in balanced density', () => {
    const w = mount(ToolTimeline, {
      props: { events: [
        { type: 'tool_end', name: 'sentia_read_file', content: 'ok' },
        { type: 'tool_end', name: 'kbcli_search', content: 'Error: index unavailable' },
        { type: 'tool_end', name: 'sentia_create_feature', denied: true, content: 'PERMISSION_DENIED' },
      ], live: false },
      global: { plugins: [i18n] },
    })
    const rows = w.findAll('li')
    expect(rows, 'problem rows are not hidden behind the summary').toHaveLength(2)
    expect(rows[0].text()).toContain('kbcli_search')
    expect(rows[0].text()).toContain('Error: index unavailable')
    expect(rows[1].text()).toContain('sentia_create_feature')
    expect(rows[1].text()).toContain('PERMISSION_DENIED')
    expect(w.text()).not.toContain('sentia_read_file')
  })
})
