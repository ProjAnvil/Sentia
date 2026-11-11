// Page four-state contract (P0-1): loading (skeleton) / error (retryable) / notFound (can go back) / data (incl. empty state).
// Rules in docs/specs/2026-11-11-uiux-p0-design.md §2.1:
// - race guard: an internal seq increments; on reload, old in-flight responses (success or failure) are discarded;
// - 404 detection: e?.response?.status === 404 → notFound=true, otherwise → error=e;
// - loading is true only when there is no old data to show (silent refreshes with existing data never fall back to skeleton);
// - page-level requests inside the fetcher must carry _silent: true (failures surface via ErrorState, no toast);
// - unmount safety: promises resolving after unmount never write state.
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
  // Initial loading follows immediate: the first frame (the render before onMounted(reload)) already shows the skeleton,
  // otherwise, with loading/error/notFound all false, the page enters the content branch with empty data (FeatureDetail
  // once threw a TypeError reading feature.id on the first frame because of this).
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
  // Route param change (e.g. /features/1 → /features/2): drop old data, return to skeleton and reload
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
