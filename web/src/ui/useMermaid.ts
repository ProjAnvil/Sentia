// useMermaid (2026-11-20): the wiring helper for every container that mounts
// renderMarkdown output through v-html. v-html replaces innerHTML wholesale without
// any hook the component can observe, so the composable watches the container ref
// itself (mount/remount) plus optional reactive sources (the computed feeding the
// v-html) and re-runs mermaid over the whole subtree after nextTick. renderMermaidIn
// is idempotent (already-rendered diagrams are skipped via data-processed), so a
// coarse re-run is cheap. Errors are swallowed here too — mermaid must never break
// the host surface (mermaid.ts already isolates per-node failures; this guard covers
// the dynamic-chunk load itself).
//
// Usage:
//   const { mdRef } = useMermaid(() => renderedDoc)
//   <div ref="mdRef" class="md-body" v-html="renderedDoc"></div>
// or, when the container already owns a ref (Chat's scroll box):
//   useMermaidIn(msgBox, () => messages.value.map((m) => m.content.length).join())
import { nextTick, onMounted, ref, watch, type Ref } from 'vue'
import { renderMermaidIn } from './mermaid'

type Target = Ref<HTMLElement | null | undefined>

function scheduleRuns(target: Target, sources: Array<() => unknown>): void {
  let scheduled = false
  const run = async () => {
    const el = target.value
    if (!el) return
    try {
      await renderMermaidIn(el)
    } catch { /* chunk load failure: fences stay as their escaped source */ }
  }
  const schedule = () => {
    if (scheduled) return
    scheduled = true
    void nextTick().then(() => {
      scheduled = false
      void run()
    })
  }
  onMounted(schedule)
  // flush:'post' so a remount (v-if/v-else toggle) has its element bound before run.
  watch([() => target.value, ...sources], schedule, { flush: 'post' })
}

export function useMermaid(...sources: Array<() => unknown>): { mdRef: Target } {
  const mdRef = ref<HTMLElement | null>(null)
  scheduleRuns(mdRef, sources)
  return { mdRef }
}

// Same wiring for a container whose ref already exists (no second binding needed).
export function useMermaidIn(target: Target, ...sources: Array<() => unknown>): void {
  scheduleRuns(target, sources)
}
