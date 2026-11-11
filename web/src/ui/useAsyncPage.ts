// 页面四态契约（P0-1）：loading（骨架）/ error（可重试）/ notFound（可返回）/ data（含空态）。
// 规则见 docs/specs/2026-11-11-uiux-p0-design.md §2.1：
// - 竞态守卫：内部递增 seq，reload 时旧请求的响应（无论成败）一律丢弃；
// - 404 判定：e?.response?.status === 404 → notFound=true，其余 → error=e；
// - loading 仅在「没有旧数据可显示」时为 true（已有数据时的静默刷新不回骨架态）；
// - fetcher 内的页面级请求必须带 _silent: true（失败由 ErrorState 呈现，不 toast）；
// - 卸载安全：组件卸载后 resolve 的 promise 不再写状态。
import { ref, onMounted, onUnmounted, watch, type Ref } from 'vue'

export interface UseAsyncPage<T> {
  data: Ref<T | null>
  loading: Ref<boolean>
  error: Ref<any | null>
  notFound: Ref<boolean>
  reload: () => Promise<void>
}

export function useAsyncPage<T>(
  fetcher: () => Promise<T>,
  opts?: { immediate?: boolean; watchDeps?: () => unknown },
): UseAsyncPage<T> {
  const data = ref<T | null>(null) as Ref<T | null>
  // 初始 loading 跟随 immediate：首帧（onMounted(reload) 之前的渲染）就出骨架，
  // 否则 loading/error/notFound 全 false 时页面会走内容分支拿空数据（FeatureDetail
  // 曾因此在首帧读 feature.id 抛 TypeError）。
  const loading = ref(opts?.immediate !== false)
  const error = ref<any | null>(null)
  const notFound = ref(false)
  let seq = 0
  let disposed = false

  async function reload(): Promise<void> {
    const my = ++seq
    if (!data.value) loading.value = true
    error.value = null
    notFound.value = false
    try {
      const res = await fetcher()
      if (disposed || my !== seq) return
      data.value = res
    } catch (e: any) {
      if (disposed || my !== seq) return
      if (e?.response?.status === 404) {
        notFound.value = true
        error.value = null
      } else {
        error.value = e
        notFound.value = false
      }
    } finally {
      if (!disposed && my === seq) loading.value = false
    }
  }

  if (opts?.immediate !== false) onMounted(reload)
  // 路由参数变化（如 /features/1 → /features/2）：丢弃旧数据，回到骨架态重新加载
  if (opts?.watchDeps) {
    watch(opts.watchDeps, () => {
      data.value = null
      error.value = null
      notFound.value = false
      reload()
    })
  }
  onUnmounted(() => {
    disposed = true
  })

  return { data, loading, error, notFound, reload }
}
