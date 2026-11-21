<template>
  <!-- Read-side counterpart of MarkdownEditor: renders the sanitized markdown pipeline
       (renderMarkdown) with mermaid fences (useMermaidIn) and — when an assetUrl
       resolver is given — hydrates RELATIVE image refs (`assets/<file>`) through authed
       blob fetches (the editor inserts relative refs; <img> can't send the auth header). -->
  <div ref="root" class="markdown-view" :data-testid="testid" v-html="html"></div>
</template>

<script setup lang="ts">
// MarkdownView (2026-11-21): the ONE read-only markdown surface for item fields whose
// create/edit forms ride MarkdownEditor (defect description, feature description …).
// Docs pages keep their own rendering (DocsView detail) — this component serves the
// entity-field surfaces and must stay dependency-free beyond the shared pipeline.
import { computed, onBeforeUnmount, onMounted, ref, watch, nextTick } from 'vue'
import { api } from '../api/http'
import { renderMarkdown } from './markdown'
import { useMermaidIn } from './useMermaid'

const props = withDefaults(
  defineProps<{
    /** raw markdown source */
    source: string
    /** resolves a relative ref (`assets/x.png`) to an authed API path; unset → refs render literally */
    assetUrl?: (ref: string) => string
    /** e2e hook */
    testid?: string
  }>(),
  { testid: undefined, assetUrl: undefined },
)

const root = ref<HTMLElement | null>(null)
// Embedded fragment headings must not join the page outline: a description's "# title"
// would render an <h1> that outranks the page's own headings (the feature card's h3)
// and pollutes heading-role queries. Demote to styled non-heading blocks — DocsView's
// full-page rendering keeps real headings; this demotion is the fragment contract.
const html = computed(() =>
  renderMarkdown(props.source || '')
    .replace(/<h([1-6])>/g, '<div class="md-h$1" data-md-h="$1">')
    .replace(/<\/h[1-6]>/g, '</div>'),
)
useMermaidIn(root, () => html.value)

// ---------- relative-ref image hydration (authed blobs) ----------
// Simpler than the editor's pool (display surfaces show a handful of images): one
// in-flight promise per ref, a shared object-URL cache, everything revoked on unmount.
const ASSET_PLACEHOLDER = 'data:image/gif;base64,R0lGODlhAQABAAAAACw='
const blobUrls = new Map<string, string>()
const inflight = new Map<string, Promise<void>>()

function hydrate(): void {
  if (!root.value || !props.assetUrl) return
  for (const img of Array.from(root.value.querySelectorAll<HTMLImageElement>('img[src^="assets/"]'))) {
    const ref = img.getAttribute('src') || ''
    const path = props.assetUrl(ref)
    img.setAttribute('data-asset-src', ref)
    img.src = ASSET_PLACEHOLDER
    void (async () => {
      const cached = blobUrls.get(path)
      if (cached) {
        img.src = cached
        return
      }
      let p = inflight.get(path)
      if (!p) {
        p = (async () => {
          try {
            const { data } = await api.get(path, { responseType: 'blob', _silent: true })
            blobUrls.set(path, URL.createObjectURL(data as Blob))
          } catch { /* failed hydration keeps the transparent placeholder */ }
          finally { inflight.delete(path) }
        })()
        inflight.set(path, p)
      }
      await p
      const url = blobUrls.get(path)
      if (url && img.isConnected) img.src = url
    })()
  }
}

watch([() => html.value, () => props.assetUrl], () => void nextTick().then(hydrate), { flush: 'post' })
onMounted(hydrate)

onBeforeUnmount(() => {
  for (const url of blobUrls.values()) URL.revokeObjectURL(url)
  blobUrls.clear()
})
</script>

<style scoped>
/* Demoted heading blocks (see html computed): visible hierarchy without page-outline
   semantics. :deep is required — the nodes arrive through v-html, outside the scope. */
.markdown-view :deep([data-md-h='1']), .markdown-view :deep([data-md-h='2']) {
  font-weight: 700;
  font-size: 1rem;
  margin: 0.6em 0 0.25em;
}
.markdown-view :deep([data-md-h='3']), .markdown-view :deep([data-md-h='4']),
.markdown-view :deep([data-md-h='5']), .markdown-view :deep([data-md-h='6']) {
  font-weight: 600;
  font-size: 0.95rem;
  margin: 0.5em 0 0.25em;
}
</style>
