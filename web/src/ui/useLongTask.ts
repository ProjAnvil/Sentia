// Long-task elapsed feedback (P1-6 §A5): callers bind the button spinner to running;
// this composable provides the elapsed-seconds counter + re-entrancy guard + interval cleanup on unmount.
// Feedback ladder (SCV scan-frontend spec §4 tiering; copy lives with the callers): <1s spinner only;
// 1–10s "{label} running… n seconds elapsed" (hint outlet); >10s "may take several minutes";
// >60s a second tier naming the current stage (scan consumers read the raw `elapsed` outlet for that).
// Deliberately not wired to usePolling: the endpoints themselves are synchronous awaits; the SCV scan
// polls its own progress endpoint via useRepoScan while this counter feeds the hint ladder.
import { computed, onUnmounted, ref } from 'vue'
import { i18n } from '../i18n'

export function useLongTask<A extends any[]>(
  fn: (...args: A) => Promise<any>,
  opts: { label: string },
) {
  const running = ref(false)
  const elapsed = ref(0)
  let timer: ReturnType<typeof setInterval> | null = null

  function clear() {
    if (timer) clearInterval(timer)
    timer = null
  }

  async function run(...args: A): Promise<any> {
    if (running.value) return // re-entrancy guard
    running.value = true
    elapsed.value = 0
    clear()
    timer = setInterval(() => {
      elapsed.value++
    }, 1000)
    try {
      return await fn(...args)
    } finally {
      running.value = false
      elapsed.value = 0
      clear()
    }
  }

  const hint = computed(() => {
    if (!running.value || elapsed.value < 1) return ''
    // common.longTaskHint ('{label}中… 已 {n} 秒'): label comes from the caller's t() key (scan.taskLabel etc.)
    return i18n.global.t('common.longTaskHint', { label: opts.label, n: elapsed.value })
  })
  const slow = computed(() => running.value && elapsed.value > 10)

  onUnmounted(clear)

  return { run, running, elapsed, hint, slow }
}
