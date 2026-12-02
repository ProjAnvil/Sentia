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

})
