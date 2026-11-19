// useChatStream: the /chat SSE client (chat-daisyui-redesign spec §3). Transport stays
// fetch + ReadableStream — EventSource cannot POST the Bearer header (the api/sse.ts
// subscribe helper is GET-only and reserved for /runs/:id/events). Frames split on the
// blank line; a malformed data payload drops the frame, never the stream. One
// AbortController per send gives the UI a real stop (partial text is kept; the backend
// persists what it already streamed).
import { ref } from 'vue'

export interface StreamCitation {
  entity_type: string
  entity_id: number
  title: string
  excerpt?: string
}

export interface StreamAnswer {
  text: string
  citations?: StreamCitation[]
  impacts?: { type: string; id: number; name: string; depth: number; via?: string }[]
  degraded?: boolean
  intent?: string
}

export interface ChatStreamEvents {
  /** The server-side session id (lazily created sessions land here first). */
  onSession?(id: number): void
  /** Incremental answer text. */
  onDelta?(text: string): void
  /** Retrieval meta (citations event): fires after prep, before the first delta. */
  onMeta?(citations: StreamCitation[], memorySummary: string): void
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

  async function send(sessionId: number, message: string, ev: ChatStreamEvents): Promise<void> {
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
        body: JSON.stringify({ session_id: sessionId, message }),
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

  function stop() {
    ctrl?.abort()
  }

  return { streaming, send, stop }
}
