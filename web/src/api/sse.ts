// SSE 订阅预留（本期仅建签名，不迁移 Chat.vue，见 P0-2 规格 §2.3）：
// 后端将来暴露 GET /api/runs/:id/events（seq 递增模型已在
// internal/store/agent.go 的 ListEventsAfter 中）后，用 subscribe(url, { onEvent })
// 替换 usePolling——前提是状态变化 → UI 反应的逻辑已收敛到 onNodeChanged 类回调。
// 指数退避重连：1s/2s/4s…封顶 30s，复用 usePolling 的 degraded 降级条 UI。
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
        /* 非 JSON 载荷按原样透传 */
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
