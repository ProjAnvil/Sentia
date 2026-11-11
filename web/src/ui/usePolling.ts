// 可见性感知轮询（P0-2）：5s 基准间隔，连续失败 ×1.5 退避封顶 30s，
// document.hidden 时暂停定时器、回到可见立即 tick 一次再恢复。
// 契约见 docs/specs/2026-11-11-uiux-p0-design.md §2.3：
// - 401 由 http.ts 拦截器直接跳登录，组件卸载（onUnmounted stop）自然停止，不计入退避；
// - fn 未返回时跳过本次触发（防重入，不并发堆叠）；
// - fn 内的请求必须 _silent: true（失败由 degraded 降级条呈现，避免 toast 轰炸）；
// - tick：操作后手动刷新用，立即执行一次且不改退避/降级状态。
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
    if (pauseWhenHidden && document.hidden) return // 回到可见时由 visibilitychange 恢复
    clearTimer()
    timer = setTimeout(fire, currentInterval)
  }

  async function fire() {
    if (!active.value) return
    if (running) {
      schedule() // 防重入：上一轮未结束，跳过本次触发
      return
    }
    running = true
    try {
      await fn()
      failures = 0
      currentInterval = interval // 任一次成功立即回基准间隔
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
      // tick 不改退避/降级状态（「不清退避」），失败静默，由下个定时周期接管
    } finally {
      running = false
    }
  }

  function onVisibility() {
    if (!pauseWhenHidden) return
    if (document.hidden) {
      clearTimer()
    } else if (active.value) {
      tick() // 覆盖后台 tab timer throttle：回来立即补齐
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
