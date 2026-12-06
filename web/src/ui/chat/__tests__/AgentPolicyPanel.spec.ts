// @vitest-environment jsdom
// AgentPolicyPanel.spec.ts — the chat permission config (agent-tools spec §12):
// rows grouped by risk tier, the active option highlighted, PUT on change with
// default-equal choices sent as resets, and the override badge on customized rows.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import AgentPolicyPanel from '../AgentPolicyPanel.vue'

const api = vi.fn()
vi.mock('../../../api/http', () => ({
  api: { get: (...a: any[]) => api(...a), put: (...a: any[]) => api(...a) },
  errMsg: () => 'err',
}))
vi.mock('../../feedback', () => ({ toast: vi.fn() }))

const i18n = createI18n({
  legacy: false,
  locale: 'zh-CN',
  messages: { 'zh-CN': { chat: {
    policyTitle: 'Agent 权限', policyHint: 'x', panelCurrentRoundHint: '当前轮次不受影响，设置将在下一轮对话生效。',
    policyWrites: '写操作（默认需确认）', policyReads: '只读操作（默认允许）', policyCustom: '已自定义',
    policy_ask: '需确认', policy_allow: '自动允许', policy_deny: '禁用', policySaved: '已更新 {tool}', policyLabel: '工具权限',
  } } },
})

const rows = [
  { name: 'sentia_create_feature', description: 'create a feature', risk: 'write', default: 'ask', override: '', effective: 'ask' },
  { name: 'sentia_search_entities', description: 'search', risk: 'readonly', default: 'allow', override: 'deny', effective: 'deny' },
]

function mountPanel() {
  return mount(AgentPolicyPanel, {
    props: { open: true },
    global: {
      plugins: [i18n],
      // DetailPanel teleports to body and renders through Transition + Icon;
      // stub both so the rows land inside the test wrapper.
      stubs: { teleport: true, transition: true, Icon: true },
    },
  })
}

describe('AgentPolicyPanel', () => {
  beforeEach(() => api.mockReset())

  it('renders risk-tier groups and the active option pressed', async () => {
    api.mockResolvedValueOnce({ data: { policies: rows } })
    const w = mountPanel()
    await flushPromises()
    expect(w.get('[data-testid="chat-policy-round-hint"]').text()).toContain('当前轮次不受影响')
    const cards = w.findAll('[data-testid="policy-row"]')
    expect(cards).toHaveLength(2)
    const write = cards[0]
    expect(write.find('[data-testid="policy-ask"]').attributes('aria-pressed')).toBe('true')
    expect(write.find('[data-testid="policy-allow"]').attributes('aria-pressed')).toBe('false')
    // customized readonly row carries the override badge
    expect(cards[1].find('[data-testid="policy-override"]').exists()).toBe(true)
    expect(cards[1].find('[data-testid="policy-deny"]').attributes('aria-pressed')).toBe('true')
  })

  it('PUTs on change; an already-active option is a no-op', async () => {
    // Stateful mock: GET returns the current rows; a PUT (detected by its tool
    // body) flips the write row to allow, the refetch lands it.
    let writeEffective = 'ask'
    api.mockImplementation((url: string, body?: any) => {
      if (body && body.tool) {
        writeEffective = body.policy === '' ? 'ask' : body.policy
        return Promise.resolve({ data: { ok: true } })
      }
      return Promise.resolve({ data: { policies: [
        { ...rows[0], effective: writeEffective, override: writeEffective === 'ask' ? '' : writeEffective },
        rows[1],
      ] } })
    })
    const w = mountPanel()
    await flushPromises()
    await w.findAll('[data-testid="policy-row"]')[0].find('[data-testid="policy-allow"]').trigger('click')
    await flushPromises()
    expect(api).toHaveBeenCalledWith('/chat/tool-policies', { tool: 'sentia_create_feature', policy: 'allow' }, expect.anything())
    // effective is now allow → clicking allow again fires nothing.
    const before = api.mock.calls.length
    await w.findAll('[data-testid="policy-row"]')[0].find('[data-testid="policy-allow"]').trigger('click')
    await flushPromises()
    expect(api.mock.calls.length).toBe(before)
  })
})
