// Visibility-aware polling (P0-2): 5s base interval, backoff ×1.5 per consecutive failure capped at 30s,
// timers pause while document.hidden, and returning to visible ticks once immediately then resumes.
// Contract in docs/specs/2026-11-11-uiux-p0-design.md §2.3:
// - 401 is redirected to login by the http.ts interceptor; unmounting (onUnmounted stop) stops polling naturally, excluded from backoff;
// - triggers are skipped while fn has not returned (re-entrancy guard, no concurrent stacking);
// - requests inside fn must be _silent: true (failures surface via the degraded banner, avoiding toast spam);
// - tick: for manual refresh after actions; runs once immediately without touching backoff/degraded state.
import { ref, onUnmounted, type Ref } from 'vue'

export interface UsePolling {
  active: Ref<boolean>
  degraded: Ref<boolean>
  start: () => void
  stop: () => void
  tick: () => Promise<void>
}

export function usePolling(
  fn: () => Promise<void>,
  opts?: {
    interval?: number
    maxInterval?: number
    backoffFactor?: number
    failureThreshold?: number
    pauseWhenHidden?: boolean
  },
): UsePolling {
  const interval = opts?.interval ?? 5000
  const maxInterval = opts?.maxInterval ?? 30000
  const factor = opts?.backoffFactor ?? 1.5
  const failureThreshold = opts?.failureThreshold ?? 3
  const pauseWhenHidden = opts?.pauseWhenHidden ?? true

  const active = ref(false)
  const degraded = ref(false)
  let timer: ReturnType<typeof setTimeout> | null = null
  let currentInterval = interval
  let failures = 0
  let running = false

  function clearTimer() {
    if (timer) {
      clearTimeout(timer)
      timer = null
    }
  }

  function schedule() {
    if (!active.value) return
    if (pauseWhenHidden && document.hidden) return // visibilitychange resumes it when back to visible
    clearTimer()
    timer = setTimeout(fire, currentInterval)
  }

  async function fire() {
    if (!active.value) return
    if (running) {
      schedule() // re-entrancy guard: previous round still running, skip this trigger
      return
    }
    running = true
    try {
      await fn()
      failures = 0
      currentInterval = interval // any success resets to the base interval immediately
      degraded.value = false
    } catch {
      failures++
      currentInterval = Math.min(maxInterval, Math.round(currentInterval * factor))
      if (failures >= failureThreshold) degraded.value = true
    } finally {
      running = false
      schedule()
    }
  }

  function start() {
    if (active.value) return
    active.value = true
    schedule()
  }

  function stop() {
    active.value = false
    clearTimer()
  }

  async function tick() {
    if (running) return
    running = true
    try {
      await fn()
    } catch {
      // tick does not touch backoff/degraded state ("does not clear backoff"); failures are silent, the next timer cycle takes over
    } finally {
      running = false
    }
  }

  function onVisibility() {
    if (!pauseWhenHidden) return
    if (document.hidden) {
      clearTimer()
    } else if (active.value) {
      tick() // defeats background-tab timer throttling: catch up immediately on return
      schedule()
    }
  }

  document.addEventListener('visibilitychange', onVisibility)
  onUnmounted(() => {
    document.removeEventListener('visibilitychange', onVisibility)
    stop()
  })

  return { active, degraded, start, stop, tick }
}
