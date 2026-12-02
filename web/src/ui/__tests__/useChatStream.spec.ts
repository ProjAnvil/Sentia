// @vitest-environment jsdom
// useChatStream.spec.ts: the /chat SSE client (chat-daisyui-redesign §3) — frame parsing
// (session/delta/citations/done/error), malformed-frame tolerance, unknown-event skipping,
// and the abort path (onAborted, never onError). fetch is stubbed with a ReadableStream
// so the reader loop runs against real byte framing. jsdom docblock: the composable reads
// the Bearer token from localStorage at send time.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { useChatStream, staleIndexOf, mergeCitations, citationKey } from '../useChatStream'
import { currentProjectId } from '../../stores/project'
import { i18n } from '../../i18n'

function sseBody(frames: string[]): ReadableStream<Uint8Array> {
  const enc = new TextEncoder()
  return new ReadableStream({
    start(ctrl) {
      for (const f of frames) ctrl.enqueue(enc.encode(f))
      ctrl.close()
    },
  })
}

function stubFetch(frames: string[]) {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, body: sseBody(frames) })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

beforeEach(() => {
  localStorage.setItem('sentia_token', 'test-token')
})

describe('useChatStream', () => {
  it('dispatches session → citations → delta → done in order', async () => {
    stubFetch([
      'event: session\ndata: {"session_id":7}\n\n',
      'event: citations\ndata: {"citations":[{"entity_type":"api","entity_id":1,"title":"t"}],"memory":"m"}\n\n',
      'event: delta\ndata: {"text":"hel"}\n\n',
      'event: delta\ndata: {"text":"lo"}\n\n',
      'event: done\ndata: {"text":"hello","citations":[{"entity_type":"api","entity_id":1,"title":"t"}],"impacts":[],"degraded":true,"intent":"general"}\n\n',
    ])
    const order: string[] = []
    const s = useChatStream()
    await s.send(0, 'q', {
      onSession: (id) => order.push(`session:${id}`),
      onMeta: (cites, mem) => order.push(`citations:${cites.length}:${mem}`),
      onDelta: (tx) => order.push(`delta:${tx}`),
      onDone: (ans) => order.push(`done:${ans.degraded}`),
      onError: () => order.push('error'),
      onAborted: () => order.push('aborted'),
    })
    expect(order).toEqual(['session:7', 'citations:1:m', 'delta:hel', 'delta:lo', 'done:true'])
    expect(s.streaming.value).toBe(false)
  })

  it('sends the selected project and app locale with the chat body', async () => {
    const fetchMock = stubFetch(['event: done\ndata: {"text":"ok"}\n\n'])
    const previousProject = currentProjectId.value
    const previousLocale = i18n.global.locale.value
    currentProjectId.value = 42
    i18n.global.locale.value = 'en-US'
    try {
      await useChatStream().send(0, 'q', {})
      const body = JSON.parse(String(fetchMock.mock.calls[0][1]?.body))
      expect(body.project_id).toBe(42)
      expect(body.language).toBe('en-US')
    } finally {
      currentProjectId.value = previousProject
      i18n.global.locale.value = previousLocale
    }
  })

  it('drops malformed frames and unknown event names without losing the stream', async () => {
    stubFetch([
      'event: delta\ndata: {broken json}\n\n',
      'event: future_event\ndata: {"x":1}\n\n',
      'event: delta\ndata: {"text":"ok"}\n\n',
    ])
    const deltas: string[] = []
    const s = useChatStream()
    await s.send(0, 'q', { onDelta: (t) => deltas.push(t), onError: () => deltas.push('ERR') })
    expect(deltas).toEqual(['ok'])
  })

  it('error event exits through onError with the payload text', async () => {
    stubFetch(['event: error\ndata: {"error":"boom","code":"INTERNAL_ERROR"}\n\n'])
    const errs: string[] = []
    const s = useChatStream()
    await s.send(0, 'q', { onError: (e) => errs.push(e.message) })
    expect(errs).toEqual(['boom'])
    expect(s.streaming.value).toBe(false)
  })

  it('stop() aborts the reader: onAborted fires, onError stays silent', async () => {
    const enc = new TextEncoder()
    // The mock body mirrors the browser behavior the abort relies on: cancelling the
    // fetch's signal errors the stream, so the pending read() rejects with AbortError.
    let failStream: (() => void) | null = null
    const body = new ReadableStream({
      start(ctrl) {
        ctrl.enqueue(enc.encode('event: delta\ndata: {"text":"partial"}\n\n'))
        failStream = () => ctrl.error(new DOMException('The operation was aborted.', 'AbortError'))
      },
    })
    vi.stubGlobal('fetch', vi.fn((_url: string, init?: RequestInit) => {
      init?.signal?.addEventListener('abort', () => failStream?.(), { once: true })
      return Promise.resolve({ ok: true, body })
    }))
    const seen: string[] = []
    const s = useChatStream()
    const p = s.send(0, 'q', {
      onDelta: () => seen.push('delta'),
      onError: () => seen.push('error'),
      onAborted: () => seen.push('aborted'),
    })
    await new Promise((r) => setTimeout(r, 20))
    s.stop()
    await p
    expect(seen).toContain('delta')
    expect(seen).toContain('aborted')
    expect(seen).not.toContain('error')
    expect(s.streaming.value).toBe(false)
  })

  it('merges citations across events without losing ledger numbers or entity citations', () => {
    const entity = { entity_type: 'api', entity_id: 1, title: 'API' }
    const firstEvidence = { number: 7, kb: 'docs', path: '/kb/a.md', lines: '1-2', title: 'A' }
    const secondEvidence = { number: 3, kb: 'docs', path: '/kb/b.md', lines: '5-6', title: 'B' }
    const first = mergeCitations([], [entity, firstEvidence])
    const merged = mergeCitations(first, [secondEvidence, { ...firstEvidence, excerpt: 'later' }, entity])
    expect(merged, 'no duplicate rows after a second citations event').toHaveLength(3)
    expect(merged.map((c) => c.number ?? null), 'ledger numbers stay stable, entity citations keep the index fallback').toEqual([null, 7, 3])
    expect(merged[1].excerpt, 'the newer copy of a duplicate is merged in').toBe('later')
    expect(citationKey(merged[0]), 'entity citations keep their own identity').toContain('ent:')
    expect(citationKey(firstEvidence), 'evidence identity is source based').toContain('src:')
  })

  it('carries kbcli evidence and tool_end card on the existing SSE event names', async () => {
    const evidence = { number: 1, kb: 'docs', path: '/kb/a.md', lines: '10-20', title: 'Retry policy' }
    const card = {
      kind: 'kb_search',
      stages: [{ name: 'retrieval', ran: 'hybrid', duration_ms: 12 }],
      indexes: [{ kb: 'docs', built_at: '2026-12-01T00:00:00Z', stale: true, stale_fields: ['config'] }],
      evidence: [evidence],
    }
    stubFetch([
      `event: citations\ndata: ${JSON.stringify({ citations: [evidence] })}\n\n`,
      `event: tool_end\ndata: ${JSON.stringify({ name: 'kbcli_search', card })}\n\n`,
      'event: done\ndata: {"text":"answer [1]"}\n\n',
    ])
    const seen: Record<string, any> = {}
    await useChatStream().send(0, 'q', {
      onMeta: (cites) => { seen.citations = cites },
      onToolEvent: (ev) => { seen.tool = ev },
    })
    expect(seen.citations[0], 'KB evidence fields survive the citations event').toEqual(evidence)
    expect(seen.tool.card.stages, 'stage reports ride tool_end.card').toEqual(card.stages)
    expect(seen.tool.card.indexes, 'index status rides tool_end.card').toEqual(card.indexes)
    const stale = staleIndexOf([seen.tool])
    expect(stale, 'stale index is detected').not.toBeNull()
    expect(stale?.kb, 'stale index id is reported').toBe('docs')
    expect(stale?.built_at, 'build time is reported').toBe('2026-12-01T00:00:00Z')
    expect(staleIndexOf([{ type: 'tool_end', card: { indexes: [{ kb: 'docs', stale: false }] } }]), 'fresh index is not stale').toBeNull()
  })

})
