// usePrdBlob (PRD multiformat spec §8): the one shared fetch-and-hold lifecycle for every
// preview child — GET /features/:id/prd/:docId/file as a blob (silent: the child renders its own
// ErrorState), a lazily-created object URL (pdf/image), and the revoke discipline (reload and
// unmount both release; a leaked URL pins the whole 20MB original in memory). Consumers that
// need raw bytes (docx renderAsync, xlsx arrayBuffer, text decode) read .blob directly.
import { ref, shallowRef, watch, onUnmounted, type Ref, type ShallowRef } from 'vue'
import { getPrdFile } from '../../api/features'

export interface PrdBlobHandle {
  blob: ShallowRef<Blob | null>
  objectUrl: Ref<string>
  loading: Ref<boolean>
  error: Ref<any>
  /** fetch (or re-fetch) the original; a racing earlier load is discarded via the seq counter */
  load: () => Promise<void>
}

export function usePrdBlob(opts: { featureId: () => number | string; docId: () => number }): PrdBlobHandle {
  const blob = shallowRef<Blob | null>(null)
  const objectUrl = ref('')
  const loading = ref(false)
  const error = ref<any>(null)
  let seq = 0

  function release() {
    if (objectUrl.value) URL.revokeObjectURL(objectUrl.value)
    objectUrl.value = ''
  }

  async function load() {
    const id = ++seq
    loading.value = true
    error.value = null
    try {
      const { data } = await getPrdFile(opts.featureId(), opts.docId(), false)
      if (id !== seq) return // superseded by a newer load
      blob.value = data
    } catch (e) {
      if (id === seq) error.value = e
    } finally {
      if (id === seq) loading.value = false
    }
  }

  // Object URL rides the blob: created on arrival, released on replacement/unmount.
  watch(blob, (b) => {
    release()
    if (b) objectUrl.value = URL.createObjectURL(b)
  })
  onUnmounted(release)

  return { blob, objectUrl, loading, error, load }
}
