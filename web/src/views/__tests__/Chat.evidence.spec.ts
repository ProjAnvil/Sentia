// @vitest-environment jsdom
// S4.6 — kbcli evidence in the chat surface: the existing citations drawer shows
// KB id/path/line range/open target, and a stale index shows a build-time marker
// under the answer. No SSE event name changes.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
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

const evidence = {
  number: 1, kb: 'docs', path: '/kb/retry.md', lines: '10-20', title: 'Retry policy',
  excerpt: 'retry twice',
}
const frames = [
  `event: session\ndata: {"session_id":7}\n\n`,
  `event: citations\ndata: ${JSON.stringify({ citations: [evidence] })}\n\n`,
  `event: tool_start\ndata: {"name":"kbcli_search","args":{"query":"retry"}}\n\n`,
  `event: tool_end\ndata: ${JSON.stringify({
    name: 'kbcli_search',
    card: {
      kind: 'kb_search',
      stages: [{ name: 'retrieval', ran: 'hybrid', duration_ms: 12 }],
      indexes: [{ kb: 'docs', built_at: '2026-12-01T00:00:00Z', stale: true, stale_fields: ['config'] }],
      evidence: [evidence],
    },
  })}\n\n`,
  'event: delta\ndata: {"text":"See [1]"}\n\n',
  `event: done\ndata: ${JSON.stringify({ text: 'See [1]', citations: [evidence] })}\n\n`,
]

function stubStream(streamFrames = frames) {
  const enc = new TextEncoder()
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
    ok: true,
    body: new ReadableStream({
      start(ctrl) {
        for (const f of streamFrames) ctrl.enqueue(enc.encode(f))
        ctrl.close()
      },
    }),
  }))
}

async function mountAndSend(streamFrames?: string[]) {
  stubStream(streamFrames)
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  const w = mount(Chat, { global: { plugins: [i18n, pinia] } })
  await flushPromises()
  await new Promise((r) => setTimeout(r, 30))
  await flushPromises()
  const input = w.find('textarea')?.exists() ? w.find('textarea') : w.find('input[type="text"]')
  await input.setValue('retry policy')
  await w.findAll('button').find((b: any) => b.text().includes('发送'))!.trigger('click')
  await new Promise((r) => setTimeout(r, 30))
  await flushPromises()
  return w
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.setItem('sentia_token', 't')
  apiGet.mockImplementation(() => Promise.resolve({ data: [] }))
})

describe('S4.6 chat evidence', () => {
  it('renders KB id, path, line range and an open target in the citations drawer', async () => {
    const w = await mountAndSend()
    const badge = w.find('[data-testid^="chat-cite-badge-"]')
    expect(badge.exists(), 'citation badge is rendered').toBe(true)
    await badge.trigger('click')
    await flushPromises()
    const drawer = w.find('[data-testid="chat-retrieval-drawer"]').text()
    expect(drawer, 'KB id is shown').toContain('docs')
    expect(drawer, 'evidence path is shown').toContain('/kb/retry.md')
    expect(drawer, 'line range is shown').toContain('10')
    expect(drawer, 'open source target is shown').toContain('查看源文件')
    w.unmount()
  })

  it('merges repeated citations events and renders ledger numbers instead of array indexes', async () => {
    const evidenceA = { number: 7, kb: 'docs', path: '/kb/a.md', lines: '1-2', title: 'A' }
    const evidenceB = { number: 3, kb: 'docs', path: '/kb/b.md', lines: '5-6', title: 'B' }
    const w = await mountAndSend([
      `event: citations\ndata: ${JSON.stringify({ citations: [evidenceA] })}\n\n`,
      `event: citations\ndata: ${JSON.stringify({ citations: [evidenceB, { ...evidenceA, excerpt: 'later copy' }] })}\n\n`,
      `event: done\ndata: ${JSON.stringify({ text: 'answer', citations: [evidenceA] })}\n\n`,
    ])
    const badge = w.find('[data-testid^="chat-cite-badge-"]')
    await badge.trigger('click')
    await flushPromises()
    const items = w.findAll('[data-testid="citation-item"]')
    expect(items.length, 'two unique citations survive the second event').toBe(2)
    expect(items[0].text(), 'the first row keeps its ledger number 7').toContain('[7]')
    expect(items[1].text(), 'the second row keeps its ledger number 3').toContain('[3]')
    expect(items[0].text(), 'the duplicate carries the newer excerpt').toContain('later copy')
    w.unmount()
  })

  it('shows the stale-index build-time marker under the answer', async () => {
    const w = await mountAndSend()
    expect(w.text(), 'stale marker is rendered').toContain('索引构建于')
    expect(w.text(), 'marker carries the build time').toContain('2026-12-01')
    w.unmount()
  })
})
