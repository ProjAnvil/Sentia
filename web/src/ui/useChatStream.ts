// useChatStream: the /chat SSE client (chat-daisyui-redesign spec §3 + agent-tools
// spec 2026-11-21). Transport stays fetch + ReadableStream — EventSource cannot POST
// the Bearer header. Frames split on the blank line; a malformed data payload drops
// the frame, never the stream. One AbortController per send gives the UI a real stop
// (partial text is kept; the backend persists what it already streamed).
//
// Agent turns add three event names (tool_start / tool_end / confirmation_request)
// and a second entry point — resume() — that answers a paused confirmation through
// the same SSE surface (body carries resume{thread_id,decision} instead of a message).
import { ref } from 'vue'
import { i18n } from '../i18n'
import { currentProjectId } from '../stores/project'

export interface StreamCitation {
  // Entity citations carry type/id; KB evidence carries number/kb/path instead.
  entity_type?: string
  entity_id?: number
  title?: string
  excerpt?: string
  // kbcli evidence rides the same citations event (S3): number/kb/path/lines
  // are supplied by the engine, never reordered by the host.
  number?: number
  kb?: string
  path?: string
  lines?: string
  source?: string
  heading?: string
}

// Citations from one turn can arrive through several `citations` events (prep
// hits, then tool evidence). Identify a row by its source (KB evidence) or its
// entity (regular retrieval) so a later event merges into the existing row
// instead of replacing the whole drawer. The ledger number stays attached to
// the evidence even when its excerpt is refreshed.
export function citationKey(c: StreamCitation): string {
  if (c.kb || c.path) return `src:${c.kb || ''}|${c.path || ''}|${c.lines || ''}`
  return `ent:${c.entity_type || ''}|${c.entity_id ?? 0}`
}

export function mergeCitations(existing: StreamCitation[], incoming: StreamCitation[]): StreamCitation[] {
  const out = [...existing]
  const position = new Map(out.map((c, i) => [citationKey(c), i]))
  for (const citation of incoming) {
    const key = citationKey(citation)
    const at = position.get(key)
    if (at === undefined) {
      position.set(key, out.length)
      out.push(citation)
    } else {
      out[at] = { ...out[at], ...citation }
    }
  }
  return out
}

export interface StaleIndex {
  kb: string
  built_at: string
  fields?: string[]
}

export interface StreamAnswer {
  text: string
  citations?: StreamCitation[]
  impacts?: { type: string; id: number; name: string; depth: number; via?: string }[]
  degraded?: boolean
  intent?: string
  confirmation?: { thread_id: string; actions: { name: string; args: Record<string, unknown>; summary: string }[] }
  tool_events?: Record<string, unknown>[]
}

export interface ToolEvent {
  type: 'tool_start' | 'tool_end' | 'confirmation_request' | 'confirmation_decided'
  name?: string
  args?: Record<string, unknown>
  denied?: boolean
  content?: string
  card?: Record<string, any> | null
  confirmation?: StreamAnswer['confirmation']
  decision?: string
  thread_id?: string
}

export interface ChatStreamEvents {
  /** The server-side session id (lazily created sessions land here first). */
  onSession?(id: number): void
  /** Incremental answer text (per model call on the agent path). */
  onDelta?(text: string): void
  /** Retrieval meta (citations event): fires after prep, before the first delta. */
  onMeta?(citations: StreamCitation[], memorySummary: string): void
  /** Agent tool lifecycle (agent-tools spec): start / end of one tool call. */
  onToolEvent?(ev: ToolEvent): void
  /** The agent paused on a write confirmation: render the ConfirmCard. */
  onConfirm?(payload: NonNullable<StreamAnswer['confirmation']>): void
  /** Terminal success with the full answer payload. */
  onDone?(ans: StreamAnswer): void
  /** Stream-level failure (network / error event). User aborts do NOT land here. */
  onError?(err: Error): void
  /** The user pressed stop — the partial text stays on screen. */
  onAborted?(): void
}

export function useChatStream() {
  const streaming = ref(false)
  let ctrl: AbortController | null = null

  async function run(body: Record<string, unknown>, ev: ChatStreamEvents): Promise<void> {
    if (streaming.value) return
    streaming.value = true
    ctrl = new AbortController()
    try {
      const resp = await fetch('/api/chat', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${localStorage.getItem('sentia_token')}`,
        },
        // The chat turn is project-scoped and locale-shaped: kbcli_search uses
        // the selected project's knowledge bases, engine.Lang follows the app locale.
        body: JSON.stringify({
          ...body,
          project_id: currentProjectId.value,
          language: String(i18n.global.locale.value),
        }),
        signal: ctrl.signal,
      })
      if (!resp.ok || !resp.body) throw new Error('request failed')
      const reader = resp.body.getReader()
      const decoder = new TextDecoder()
      let buf = ''
      for (;;) {
        const { done: eof, value } = await reader.read()
        if (eof) break
        buf += decoder.decode(value, { stream: true })
        const frames = buf.split('\n\n')
        buf = frames.pop() || ''
        for (const frame of frames) {
          const lines = frame.split('\n')
          const name = lines[0]?.replace('event: ', '').trim()
          const dataLine = lines.find((l) => l.startsWith('data: '))
          if (!dataLine) continue
          let payload: any
          try {
            payload = JSON.parse(dataLine.slice(6))
          } catch {
            continue // malformed frame: drop the frame, keep the stream
          }
          switch (name) {
            case 'session':
              ev.onSession?.(Number(payload.session_id))
              break
            case 'delta':
              ev.onDelta?.(String(payload.text ?? ''))
              break
            case 'citations':
              ev.onMeta?.(payload.citations || [], String(payload.memory ?? ''))
              break
            case 'tool_start':
              ev.onToolEvent?.({ type: 'tool_start', name: payload.name, args: payload.args })
              break
            case 'tool_end':
              ev.onToolEvent?.({ type: 'tool_end', name: payload.name, denied: !!payload.denied, content: payload.content, card: payload.card })
              break
            case 'confirmation_request':
              ev.onToolEvent?.({ type: 'confirmation_request', confirmation: payload, thread_id: payload.thread_id })
              ev.onConfirm?.(payload)
              break
            case 'done':
              ev.onDone?.(payload as StreamAnswer)
              break
            case 'error':
              throw new Error(String(payload.error ?? 'stream error'))
            default:
              break // unknown event names stay ignored (forward compatibility)
          }
        }
      }
    } catch (e: any) {
      if (e?.name === 'AbortError') ev.onAborted?.()
      else ev.onError?.(e instanceof Error ? e : new Error(String(e)))
    } finally {
      streaming.value = false
      ctrl = null
    }
  }

  async function send(sessionId: number, message: string, ev: ChatStreamEvents): Promise<void> {
    return run({ session_id: sessionId, message }, ev)
  }

  /** Answer a paused confirmation: approve | reject, same SSE surface. */
  async function resume(sessionId: number, threadId: string, decision: 'approve' | 'reject', ev: ChatStreamEvents): Promise<void> {
    return run({ session_id: sessionId, resume: { thread_id: threadId, decision } }, ev)
  }

  function stop() {
    ctrl?.abort()
  }

  return { streaming, send, resume, stop }
}

// staleIndexOf reads the stale marker from the existing tool_end.card.indexes
// payload. The engine owns the ranking and the staleness judgement; the host
// only turns the marker into a build-time notice under the answer.
export function staleIndexOf(events: ToolEvent[]): StaleIndex | null {
  for (const ev of events) {
    const indexes = ev.card?.indexes
    if (!Array.isArray(indexes)) continue
    for (const index of indexes) {
      if (index?.stale) {
        return {
          kb: String(index.kb ?? ''),
          built_at: String(index.built_at ?? ''),
          fields: Array.isArray(index.stale_fields) ? index.stale_fields.map(String) : [],
        }
      }
    }
  }
  return null
}
