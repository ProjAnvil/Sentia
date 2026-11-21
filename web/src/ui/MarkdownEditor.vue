<template>
  <!-- Vditor attaches itself to this host (it takes over the element's children).
       min-height rides the container so the prop unit ('260px', '40vh'…) is honored
       verbatim; the numeric value is also passed to Vditor for its internal layout. -->
  <div ref="host" class="markdown-editor" :style="{ minHeight }" :data-testid="testid || 'md-editor'"></div>
</template>

<script setup lang="ts">
// MarkdownEditor (ruling #4, 2026-11-20): the ONE Vditor-based markdown editor every
// editing surface rides (docs manual editor, spec/plan drafts, templates, KB docs,
// release notes, and — since 2026-11-21 — the defect/feature item forms). Lazy-loads
// the vditor module + its stylesheet on mount so routes without an editor never pay
// for it. Runtime assets (lute, i18n, icons, highlight) self-host under
// public/vditor (scripts/copy-vditor.mjs) via cdn:'/vditor' — no third-party CDN.
// Mode 'wysiwyg' by default (2026-11-21 ruling); cache off (drafts are owned by each
// surface's own save/dirty logic, never by browser localStorage).
//
// Document assets (docs-assets ruling, 2026-11-20): when the edited doc IS a
// system-requirement doc (docType+docId set), images upload into that doc's asset
// folder and the editor inserts the RELATIVE reference (`assets/<file>`) so the
// markdown stays portable. Local file upload/paste rides Vditor's upload option
// (custom handler → POST /docs/:type/:id/assets, multipart files[0..n]); pasted
// ONLINE image URLs are intercepted on the host (capture) and POSTed as {urls:[…]}
// for server-side download + binary verification. Relative refs inside the rendered
// markdown can't ride <img src> (the asset API needs the Authorization HEADER), so
// a MutationObserver hydrates them from authed blob fetches (object URLs revoked on
// unmount — CommentThread attachment lifecycle precedent). Surfaces without a doc
// identity (templates/KB/release notes) keep the plain editor: no upload button.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from './feedback'

const props = withDefaults(
  defineProps<{
    modelValue: string
    placeholder?: string
    /** CSS min-height for the editor container (any unit), default 260px */
    minHeight?: string
    /** optional toolbar override (Vditor item names / custom prefix items) */
    toolbar?: Array<string | EditorMenuItem>
    /** e2e hook: distinct data-testid when a page mounts several editors */
    testid?: string
    /** document identity for asset uploads (spec|plan = system-requirement doc kinds) */
    docType?: 'spec' | 'plan'
    /** system-requirement id owning the asset folder; unset/0 → no upload affordance */
    docId?: number
    /** context-scoped upload for item forms with no document identity yet (2026-11-21):
     *  routes uploads to POST /md-assets?ctx=…, gated by the entity's own write action */
    assetCtx?: 'defect' | 'feature' | 'testcase'
  }>(),
  { placeholder: '', minHeight: '260px', docType: undefined, docId: undefined, assetCtx: undefined },
)

const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const { t, locale } = useI18n()
const host = ref<HTMLElement | null>(null)
let vditor: any = null

// Structural stand-in for Vditor's (unexported) IMenuItem: a custom toolbar button
// that inserts the prefix/suffix around the selection.
interface EditorMenuItem {
  name: string
  tip?: string
  prefix?: string
  suffix?: string
  icon?: string
  hotkey?: string
}

// One stored asset row (POST /docs/:type/:id/assets response): ref is the RELATIVE
// markdown reference the editor inserts; url is the authed API path readers resolve
// it through.
interface DocAssetRow {
  name: string
  ref: string
  url: string
}

// Asset wiring is live for a fully-identified doc (docId 0 = "no shard picked") or a
// context-scoped item form (assetCtx — POST /md-assets, no document folder yet).
const hasDoc = () => !!props.docType && !!props.docId && props.docId > 0
const hasUpload = () => hasDoc() || !!props.assetCtx

// Lean toolbar (emoji deliberately off): headings 1-3 as prefix items (Vditor's
// built-in "headings" is an h1-h6 dropdown — heavier than the lean set), the common
// marks, then history + view controls. 'upload' joins only when a doc identity is
// set (the button is dead weight everywhere else — templates/KB/release notes have
// no asset backend).
const heading = (n: number): EditorMenuItem => ({
  name: `heading-${n}`,
  tip: `H${n}`,
  prefix: `${'#'.repeat(n)} `,
  icon: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="16" height="16"><text x="12" y="17" text-anchor="middle" font-size="13" font-weight="600" fill="currentColor" font-family="sans-serif">H${n}</text></svg>`,
})
const DEFAULT_TOOLBAR: Array<string | EditorMenuItem> = [
  heading(1), heading(2), heading(3),
  'bold', 'italic', 'strike', '|',
  'list', 'ordered-list', 'check', 'quote', 'line', 'code', 'inline-code', 'link', 'table', '|',
  'undo', 'redo', 'fullscreen', 'edit-mode',
]
function toolbarFor(): Array<string | EditorMenuItem> {
  if (props.toolbar) return props.toolbar
  if (!hasUpload()) return DEFAULT_TOOLBAR
  const out = [...DEFAULT_TOOLBAR]
  out.splice(out.indexOf('link') + 1, 0, 'upload')
  return out
}

// ---------- asset ingestion (both upload paths share the insert + error policy) ----------

// Insert each stored row as a RELATIVE reference (docs-assets ruling): the markdown
// source stays portable; resolution is the renderer's job. insertValue is programmatic —
// it fires no DOM input event — so each insert is followed by a synchronous emit (the
// async processed callback would land the model only after Vditor's processing cycle,
// racing a save fired right after the upload).
function insertMd(text: string) {
  vditor?.insertValue(text)
  const v = vditor?.getValue()
  if (v !== undefined && v !== props.modelValue) emit('update:modelValue', v)
}
function insertAssetRows(rows: DocAssetRow[]) {
  for (const row of rows) {
    if (row?.ref) insertMd(`![](${row.ref})\n`)
  }
}

// Vditor's custom upload handler (toolbar button + local image file paste both land
// here): multipart files[0..n] → rows. Doc identity routes into the document's asset
// folder; assetCtx routes to the context-scoped bucket (same row shape). Null return =
// success; a string return is shown through Vditor's default error tip.
async function uploadDocAssets(files: File[]): Promise<string | null> {
  if (!files.length || !hasUpload()) return null
  const form = new FormData()
  files.forEach((f, i) => form.append(`files[${i}]`, f))
  const url = hasDoc()
    ? `/docs/${props.docType}/${props.docId}/assets`
    : '/md-assets'
  if (!hasDoc()) form.append('ctx', props.assetCtx!)
  try {
    const { data } = await api.post(url, form, {
      _silent: true, // the catch below owns the toast (one, with our wording)
      headers: { 'Content-Type': 'multipart/form-data' },
    })
    insertAssetRows(Array.isArray(data) ? data : [])
    return null
  } catch (e) {
    toast(t('md.uploadFailed'), 'error')
    return errMsg(e) // Vditor tip carries the backend message (e.g. size/MIME rejection)
  }
}

// Bare online-image URL (docs-assets ruling: png/jpg/jpeg/gif/webp, optional ?query/#frag).
const IMG_URL_RE = /^https?:\/\/\S+\.(?:png|jpe?g|gif|webp)(?:[?#]\S*)?$/i

// Host-level paste interception (capture + stopPropagation, so Vditor's own paste
// handling — which would insert the URL text — never sees the event). Vditor's
// handler re-inserts content manually rather than relying on the default action, so
// plain preventDefault would NOT be enough; stopping propagation at the host is the
// deterministic interception. Local image FILES are left untouched (they route
// through Vditor's upload pipeline → uploadDocAssets).
function onHostPaste(e: ClipboardEvent) {
  if (!vditor || !hasDoc() || e.defaultPrevented) return
  const cd = e.clipboardData
  if (!cd || (cd.files && cd.files.length > 0)) return
  const text = (cd.getData('text/plain') || '').trim()
  if (!IMG_URL_RE.test(text)) return
  e.preventDefault()
  e.stopPropagation()
  void ingestOnlineImage(text)
}

// Server-side download + binary verification of a pasted online image. On rejection
// (non-image/private address/too large) the ORIGINAL URL lands as plain text — the
// paste must never silently eat the user's clipboard content.
async function ingestOnlineImage(url: string): Promise<void> {
  try {
    const { data } = await api.post(`/docs/${props.docType}/${props.docId}/assets`, { urls: [url] }, {
      _silent: true,
    })
    insertAssetRows(Array.isArray(data) ? data : [])
  } catch {
    toast(t('md.pasteFetchFailed'), 'warning')
    insertMd(url)
  }
}

// ---------- relative-asset image rendering (authed blobs, <img> can't send headers) ----------

// IR mode renders `![](assets/x.png)` against the page URL → a broken <img>. The
// asset API needs the Authorization HEADER, so matching imgs are hydrated from
// authed blob fetches and object URLs (revoked on unmount/identity swap — the
// CommentThread attachment lifecycle pattern).
const ASSET_PLACEHOLDER = 'data:image/gif;base64,R0lGODlhAQABAAAAACw=' // 1×1 transparent gif
const ASSET_FETCH_LIMIT = 4 // concurrent authed fetches per editor (bulk pastes stay polite)

const assetURLs = new Map<string, string>() // api path → object URL
const assetInflight = new Map<string, Promise<void>>()
let assetFetchActive = 0
const assetFetchQueue: Array<() => void> = []
let assetObserver: MutationObserver | null = null
let assetsDisposed = false

function acquireFetchSlot(): Promise<void> {
  if (assetFetchActive < ASSET_FETCH_LIMIT) {
    assetFetchActive++
    return Promise.resolve()
  }
  return new Promise((resolve) => assetFetchQueue.push(() => {
    assetFetchActive++
    resolve()
  }))
}
function releaseFetchSlot(): void {
  assetFetchActive = Math.max(0, assetFetchActive - 1)
  assetFetchQueue.shift()?.()
}

// api path for one relative ref (`assets/x.png` → /docs/<type>/<id>/assets/x.png, or
// /md-files/<name> in the context-scoped mode; baseURL '/api' rides the shared axios
// instance, auth header included).
function assetApiPath(src: string): string {
  if (!hasDoc()) return `/md-files/${src.replace(/^assets\//, '')}`
  return `/docs/${props.docType}/${props.docId}/assets/${src.replace(/^assets\//, '')}`
}

// Mark + hydrate every rendered relative-ref img. The immediate placeholder keeps
// the broken-image glyph off while the blob loads; idempotent — hydrated imgs no
// longer match `img[src^="assets/"]`. data-asset-src keeps the original relative ref
// so a doc-identity swap can restore the node for re-hydration.
function hydrateAssetImgs(): void {
  if (!host.value || !hasUpload()) return
  for (const img of Array.from(host.value.querySelectorAll<HTMLImageElement>('img[src^="assets/"]'))) {
    const ref = img.getAttribute('src') || ''
    const path = assetApiPath(ref)
    img.setAttribute('data-asset-src', ref)
    img.setAttribute('data-asset', path)
    img.src = ASSET_PLACEHOLDER
    void loadAsset(path, img)
  }
}

async function loadAsset(path: string, img: HTMLImageElement): Promise<void> {
  const cached = assetURLs.get(path)
  if (cached) {
    img.src = cached
    return
  }
  // Dedup: concurrent renders of the same ref share one fetch.
  const existing = assetInflight.get(path)
  if (existing) {
    await existing
    const url = assetURLs.get(path)
    if (url && img.isConnected) img.src = url
    return
  }
  const p = (async () => {
    await acquireFetchSlot()
    try {
      const { data } = await api.get(path, { responseType: 'blob', _silent: true })
      if (assetsDisposed) {
        URL.revokeObjectURL(URL.createObjectURL(data as Blob))
        return
      }
      assetURLs.set(path, URL.createObjectURL(data as Blob))
    } catch { /* failed hydration keeps the transparent placeholder */ }
    finally {
      releaseFetchSlot()
      assetInflight.delete(path)
    }
  })()
  assetInflight.set(path, p)
  await p
  const url = assetURLs.get(path)
  if (url && img.isConnected) img.src = url
}

function startAssetHydration(): void {
  if (!host.value || !hasUpload() || assetObserver) return
  assetObserver = new MutationObserver(hydrateAssetImgs)
  assetObserver.observe(host.value, { childList: true, subtree: true, attributes: true, attributeFilter: ['src'] })
  hydrateAssetImgs()
}

function stopAssetHydration(): void {
  assetObserver?.disconnect()
  assetObserver = null
  for (const url of assetURLs.values()) URL.revokeObjectURL(url)
  assetURLs.clear()
  // Return hydrated nodes to their relative refs: the object URLs above are dead, and
  // a follow-up startAssetHydration (identity swap) picks the nodes back up fresh.
  for (const img of host.value?.querySelectorAll<HTMLImageElement>('[data-asset-src]') || []) {
    img.src = img.getAttribute('data-asset-src') || ''
  }
}

onMounted(async () => {
  const [{ default: Vditor }] = await Promise.all([
    import('vditor'),
    import('vditor/dist/index.css'),
  ] as const)
  if (!host.value) return // unmounted while the chunk loaded
  vditor = new Vditor(host.value, {
    // WYSIWYG by default (2026-11-21 ruling): what item-form writers see is what they get; the
    // toolbar 'edit-mode' switcher still offers IR/SV for power users.
    mode: 'wysiwyg',
    lang: locale.value === 'zh-CN' ? 'zh_CN' : 'en_US',
    cdn: '/vditor',
    cache: { enable: false },
    placeholder: props.placeholder || undefined,
    minHeight: Number.parseInt(props.minHeight, 10) || undefined,
    value: props.modelValue,
    toolbar: toolbarFor(),
    preview: { hljs: { enable: true, style: 'github', lineNumber: false } },
    // The upload key must be ABSENT without any upload wiring: Vditor's option merge
    // copies own properties verbatim, and upload:undefined would break its paste
    // path (options.upload.url access on undefined).
    ...(hasUpload()
      ? { upload: { accept: 'image/*' as const, multiple: true, handler: uploadDocAssets } }
      : {}),
    input: (value: string) => {
      // Echo guard: a programmatic setValue re-fires input with the prop's own
      // value — only genuine edits (value ≠ modelValue) emit upward.
      if (value !== props.modelValue) emit('update:modelValue', value)
    },
  })
  // Synchronous bridge: Vditor fires its processed input callback asynchronously (a
  // wholesale DOM insert lands in the model only after its processing cycle). A raw DOM
  // input listener on the editing surface mirrors the current text upward immediately —
  // the processed callback above then re-emits the normalized value, still behind the
  // same echo guard, so consumers reading the model right after an insert stay in step.
  // Delegated on the host (capture): Vditor re-creates the editing surface on re-renders,
  // so a listener bound to the pre itself would be dropped with the node.
  host.value.addEventListener('input', () => {
    if (!vditor) return
    const v = vditor.getValue()
    if (v !== props.modelValue) emit('update:modelValue', v)
  }, true)
  // Online-image-URL paste interception (capture, before Vditor's own paste handling).
  host.value.addEventListener('paste', onHostPaste, true)
  // Relative-ref img hydration (IR preview re-renders continuously; the observer is
  // the only reliable hook into Vditor's DOM churn).
  startAssetHydration()
})

// External modelValue changes (draft reset, row switch, save landing) push into the
// editor; the echo guard above keeps the round trip from re-emitting.
watch(
  () => props.modelValue,
  (v) => { if (vditor && v !== vditor.getValue()) vditor.setValue(v) },
)

// Doc identity swap (same mounted editor editing another document): the hydrated
// blobs belong to the previous doc's folder — drop them and re-hydrate against the
// new identity.
watch(
  () => [props.docType, props.docId] as const,
  () => {
    stopAssetHydration()
    if (vditor) startAssetHydration()
  },
)

onBeforeUnmount(() => {
  assetsDisposed = true
  stopAssetHydration()
  vditor?.destroy()
  vditor = null
})

defineExpose({
  focus: () => { vditor?.focus() },
  getValue: (): string => vditor?.getValue() ?? props.modelValue,
})
</script>
