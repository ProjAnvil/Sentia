// 长任务耗时反馈（P1-6 §A5）：按钮 spinner 由调用方绑定 running；
// 本 composable 提供 elapsed 秒计数 + 防重入 + 卸载清理 interval。
// 反馈阶梯：<1s 仅 spinner；1–10s「{label}中… 已 n 秒」；>10s 追加次行
// 「任务较大，可能需要 1–2 分钟，可先处理其他页面」（hint/slow 两个出口）。
// 不接 usePolling：这些端点是同步 await、无进度流可轮询。
import { computed, onUnmounted, ref } from 'vue'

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
    if (running.value) return // 防重入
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
    return `${opts.label}中… 已 ${elapsed.value} 秒`
  })
  const slow = computed(() => running.value && elapsed.value > 10)

  onUnmounted(clear)

  return { run, running, elapsed, hint, slow }
}
