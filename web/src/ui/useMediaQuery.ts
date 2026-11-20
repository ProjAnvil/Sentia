// Reactive CSS media query (org management tab redo): the org page switches between
// the lg+ two-pane grid and the <lg tabs+drawer layout with real component state
// (which pane is active, dropdown vs drawer attach affordance), so a pure CSS
// responsive swap is not enough. SSR-safe: matchMedia is absent during unit tests /
// build — the composable falls back to the given default and never listens.
import { onMounted, onUnmounted, ref, type Ref } from 'vue'

export function useMediaQuery(query: string, fallback = false): Ref<boolean> {
  const matches = ref(fallback)
  let mql: MediaQueryList | null = null
  const onChange = () => {
    if (mql) matches.value = mql.matches
  }
  onMounted(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return
    mql = window.matchMedia(query)
    matches.value = mql.matches
    mql.addEventListener('change', onChange)
  })
  onUnmounted(() => mql?.removeEventListener('change', onChange))
  return matches
}
