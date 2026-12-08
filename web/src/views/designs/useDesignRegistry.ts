// useDesignRegistry.ts — one cached GET /design/registry?kind= per design list page. The registry
// owns the DS design id and the product-level status; list pages merge it by ref_id so every row
// shows its own id and status. Failures degrade to the row's legacy status (never hide rows).
import { computed, ref } from 'vue'
import { api } from '../../api/http'
import { normalizeDesignStatus, type DesignKind, type DesignRegistryRow, type DesignStatus } from './status'

export function useDesignRegistry(kind: DesignKind) {
  const rows = ref<DesignRegistryRow[]>([])
  const loading = ref(false)
  const error = ref('')
  const byRefId = computed(() => {
    const m = new Map<number, DesignRegistryRow>()
    for (const r of rows.value) m.set(r.ref_id, r)
    return m
  })

  async function reload(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      const { data } = await api.get('/design/registry', { params: { kind }, _silent: true })
      rows.value = Array.isArray(data) ? data : []
    } catch {
      rows.value = []
      error.value = 'registry'
    } finally {
      loading.value = false
    }
  }

  /** Registry row for a source design id; undefined when the registry is unavailable. */
  function metaOf(id: number): DesignRegistryRow | undefined {
    return byRefId.value.get(id)
  }

  /** Status for a row: registry first, legacy row literal as fallback. */
  function statusOf(id: number, legacy?: string): DesignStatus {
    return normalizeDesignStatus(metaOf(id)?.status || legacy)
  }

  void reload()
  return { rows, loading, error, byRefId, reload, metaOf, statusOf }
}
