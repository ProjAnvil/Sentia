// @vitest-environment jsdom
// Phase 3 chat shell contract: one right-panel state machine (none/evidence),
// one merged citation ledger, and keyboard-safe focus handling. Tool permissions
// are admin-owned in Settings → Chat Settings, so the chat must not render a
// policy entry or fetch the tool-policy API at all.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { nextTick } from 'vue'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))
const routerMock = vi.hoisted(() => ({ push: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMock }))

import { api } from '../../api/http'
import Chat from '../Chat.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const numbered = { number: 4, kb: 'docs', path: '/kb/retry.md', title: 'Retry policy', excerpt: 'retry twice' }

function framesFor(citations: any[], answer: string): string[] {
  return [
    `event: session\ndata: {"session_id":7}\n\n`,
    `event: citations\ndata: ${JSON.stringify({ citations })}\n\n`,
    `event: delta\ndata: ${JSON.stringify({ text: answer })}\n\n`,
    `event: done\ndata: ${JSON.stringify({ text: answer, citations })}\n\n`,
  ]
}

function stubStream(frames: string[]) {
  const enc = new TextEncoder()
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
    ok: true,
    body: new ReadableStream({
      start(ctrl) {
        for (const frame of frames) ctrl.enqueue(enc.encode(frame))
        ctrl.close()
      },
    }),
  }))
}

async function mountChat(sessions: any[] = [], frames = framesFor([numbered], 'Answer [4]')): Promise<VueWrapper<any>> {
  stubStream(frames)
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  const wrapper = mount(Chat, { global: { plugins: [i18n, pinia] }, attachTo: document.body })
  await flushPromises()
  const input = wrapper.find('textarea')
  await input.setValue('retry policy')
  await wrapper.findAll('button').find((b) => b.text().includes('发送'))!.trigger('click')
  await new Promise((resolve) => setTimeout(resolve, 30))
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.setItem('sentia_token', 't')
  apiGet.mockImplementation((url: string) => Promise.resolve({
    data: url === '/chat/sessions' ? [] : url.includes('/messages') ? [] : { policies: [] },
  }))
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('Chat.vue right-panel state machine', () => {
  it('has no in-chat policy entry and never fetches tool policies', async () => {
    const wrapper = await mountChat()
    expect(wrapper.find('[data-testid="chat-policy-btn"]').exists(), 'shield entry is gone').toBe(false)
    expect(wrapper.find('[data-testid="policy-row"]').exists(), 'policy rows are gone').toBe(false)
    expect(wrapper.get('[data-testid="chat-retrieval-btn"]').attributes('aria-expanded')).toBe('false')
    expect(
      apiGet.mock.calls.some(([u]: any[]) => String(u).includes('/chat/tool-policies')),
      'tool policies belong to settings only',
    ).toBe(false)

    await wrapper.get('[data-testid^="chat-cite-badge-"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="chat-shell"]').attributes('data-panel')).toBe('evidence')
    expect(wrapper.find('[data-testid="chat-evidence-ledger"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps the evidence trigger at the composer top-right and centers the attachment control', async () => {
    const wrapper = await mountChat()
    const retrieval = wrapper.get('[data-testid="chat-retrieval-btn"]')
    expect(retrieval.element.closest('.chat-composer'), 'evidence trigger lives in the composer').not.toBeNull()
    expect(retrieval.element.closest('[data-testid="chat-composer-toolbar"]'), 'evidence trigger sits in the composer toolbar').not.toBeNull()

    const attach = wrapper.get('[data-testid="chat-attach-btn"]')
    expect(attach.element.parentElement?.className, 'attachment control is vertically centered').toContain('items-center')
    wrapper.unmount()
  })

  it('evidence toggle swaps ledger and three tabs; switching sessions resets the panel', async () => {
    const sessions = [{ id: 1, title: 'Earlier session' }]
    apiGet.mockImplementation((url: string) => Promise.resolve({
      data: url === '/chat/sessions' ? sessions : url.includes('/messages') ? [] : { policies: [] },
    }))
    const wrapper = await mountChat(sessions)
    const shell = wrapper.get('[data-testid="chat-shell"]')

    await wrapper.get('[data-testid^="chat-cite-badge-"]').trigger('click')
    await flushPromises()
    const toggle = wrapper.get('[data-testid="chat-evidence-toggle"]')
    expect(toggle.attributes('aria-pressed')).toBe('true')

    await toggle.trigger('click')
    await flushPromises()
    expect(toggle.attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('[data-testid="chat-evidence-ledger"]').exists()).toBe(false)
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(3)
    await wrapper.findAll('[role="tab"]').find((tab) => tab.text().includes('会话记忆'))!.trigger('click')
    expect(wrapper.text()).toContain('会话摘要将在消息超过阈值后生成')

    // Opening a different session resets panel, toggle, highlight and tab.
    await wrapper.findAll('.chat-session-item')[0].trigger('click')
    await flushPromises()
    expect(shell.attributes('data-panel')).toBe('none')
    expect(wrapper.find('[data-testid="chat-retrieval-drawer"]').exists()).toBe(false)
    expect(wrapper.find('[aria-current="true"][data-testid^="chat-evidence-row-"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('badge and inline [n] both highlight the same ledger row', async () => {
    const wrapper = await mountChat()
    await wrapper.get('[data-testid^="chat-cite-badge-"]').trigger('click')
    await flushPromises()
    let highlighted = wrapper.findAll('[data-testid^="chat-evidence-row-"][aria-current="true"]')
    expect(highlighted).toHaveLength(1)
    expect(highlighted[0].attributes('data-testid')).toBe('chat-evidence-row-4')
    expect(highlighted[0].attributes('open')).toBeDefined()

    await wrapper.get('[data-testid="detail-panel-close"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="chat-retrieval-drawer"]').exists()).toBe(false)

    await wrapper.get('[data-testid="chat-cite-inline-4"]').trigger('click')
    await flushPromises()
    highlighted = wrapper.findAll('[data-testid^="chat-evidence-row-"][aria-current="true"]')
    expect(highlighted).toHaveLength(1)
    expect(highlighted[0].attributes('data-testid')).toBe('chat-evidence-row-4')
    wrapper.unmount()
  })

  it('badge highlights the merged ledger position when an engine number is absent', async () => {
    const bare = { title: 'Bare citation', excerpt: 'from the merged ledger' }
    const wrapper = await mountChat([], framesFor([bare], 'Answer'))
    await wrapper.get('[data-testid^="chat-cite-badge-"]').trigger('click')
    await flushPromises()
    const highlighted = wrapper.findAll('[data-testid^="chat-evidence-row-"][aria-current="true"]')
    expect(highlighted).toHaveLength(1)
    expect(highlighted[0].attributes('data-testid')).toBe('chat-evidence-row-1')
    wrapper.unmount()
  })

  it('traps Tab focus inside the right panel and closes it on Escape', async () => {
    const wrapper = await mountChat()
    const trigger = wrapper.get('[data-testid="chat-retrieval-btn"]')
    ;(trigger.element as HTMLElement).focus()
    await trigger.trigger('click')
    await flushPromises()
    const drawer = wrapper.get('[data-testid="chat-retrieval-drawer"]')
    const toggle = drawer.get('[data-testid="chat-evidence-toggle"]').element as HTMLElement
    const close = drawer.get('[data-testid="detail-panel-close"]').element as HTMLElement
    const focusables = drawer
      .findAll('button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled])')
      .map((el) => el.element as HTMLElement)
    const first = focusables[0]
    const last = focusables[focusables.length - 1]
    expect(document.activeElement).toBe(close)

    toggle.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true }))
    expect(document.activeElement, 'Shift+Tab wraps to the last panel control').toBe(last)

    last.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(document.activeElement, 'Tab wraps to the first panel control').toBe(first)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="chat-retrieval-drawer"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="chat-shell"]').attributes('data-panel')).toBe('none')
    expect(document.activeElement?.getAttribute('data-testid'), 'focus returns to the stable panel trigger').toBe(
      trigger.attributes('data-testid'),
    )
    wrapper.unmount()
  })
})
