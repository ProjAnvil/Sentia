// SSE subscription placeholder (this phase only builds the signature; Chat.vue is not migrated, see P0-2 spec §2.3):
// once the backend exposes GET /api/runs/:id/events (the increasing-seq model already lives in
// ListEventsAfter in internal/store/agent.go), replace usePolling with subscribe(url, { onEvent })
// — provided state-change → UI-reaction logic has converged into onNodeChanged-style callbacks.
// Exponential-backoff reconnect: 1s/2s/4s… capped at 30s, reusing usePolling's degraded banner UI.
export interface SseEvent {
  event: string
  data: any
}

export function subscribe(
  url: string,
  opts: {
    onEvent: (ev: SseEvent) => void
    onOpen?: () => void
    onError?: (e: any) => void
  },
): { close: () => void } {
  let closed = false
  let retry = 0
  let es: EventSource | null = null

  function connect() {
    if (closed) return
    es = new EventSource(url)
    es.onopen = () => {
      retry = 0
      opts.onOpen?.()
    }
    es.onerror = (e) => {
      es?.close()
      es = null
      if (closed) return
      opts.onError?.(e)
      const delay = Math.min(30000, 1000 * 2 ** retry++)
      setTimeout(connect, delay)
    }
    es.onmessage = (ev: MessageEvent) => {
      let data: any = ev.data
      try {
        data = JSON.parse(ev.data)
      } catch {
        /* non-JSON payloads are passed through as-is */
      }
      opts.onEvent({ event: 'message', data })
    }
  }

  connect()

  return {
    close() {
      closed = true
      es?.close()
      es = null
    },
  }
}
