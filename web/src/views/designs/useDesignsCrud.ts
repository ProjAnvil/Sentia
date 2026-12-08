// useDesignsCrud — the shared script-layer state machine for the two draft-design list
// pages (DatabaseDesigns / EnumDesigns, batch3 task D). The pages differ only in
// columns, form rules and the PUT echo body (domain facts that stay explicit in each
// page via the config below); everything isomorphic — page data loading, the create/
// edit dialog state, draft confirm/reject, delete with danger confirm, and the RBAC
// write affordances — lives here once.
//
// Behavior contract (carried byte-for-byte from the pre-extraction pages):
// - openCreate/openEdit/del carry NO permission guard: their entry points are
//   DeniedButtons, which intercept a denied click with an explaining toast first
//   (disabled-semantics matrix, ee328e8). The draft confirm/reject handlers keep
//   their guard — those buttons are v-if-hidden for readers (belt) and this is
//   the suspenders.
// - submit(): PUT is a full replacement — buildPutBody must echo the row's immutable
//   fields (the server answers 400 "repo change not allowed" otherwise); POST sends
//   the form object as-is.
// - every mutation ends with reload(); a failure toasts errMsg and keeps the dialog
//   open for correction.
import { computed, ref, type ComputedRef, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast, confirmDialog } from '../../ui/feedback'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { rbacDeniedText } from '../../ui/labels'
import { useAuth } from '../../stores/auth'

export interface DesignsCrudConfig<T extends { id: number }> {
  /** REST base: '/design/db' | '/design/enum' | '/design/cache' (platform hardening §3 rename) */
  apiBase: string
  /** confirm/reject/delete copy identity — the row's display name (name for DB rows, code for enums) */
  displayName: (row: T) => string
  i18nKeys: { rejectText: string; rejectTitle: string; deleteText: string; deleteTitle: string }
  /** page fetcher (its own concurrent request set); the returned `list` feeds the table, the rest is page extras */
  load: () => Promise<{ list: T[] } & Record<string, any>>
  /** PUT full-replacement body: MUST echo the row's immutable fields (repo_id/name/status/source…) */
  buildPutBody: (editing: T, form: Record<string, any>) => Record<string, unknown>
  /** useForm stays page-side (rules/defaults are domain-specific); the composable drives it through reset */
  reset: (next?: Record<string, any>) => void
  /** reset payload for the create dialog (repo default from the loaded repos) */
  createForm: () => Record<string, any>
  /** reset payload echoing the row for the edit dialog */
  editForm: (row: T) => Record<string, any>
  /** side load to refresh after a mutation (e.g. the unified design registry) */
  onMutated?: () => void
}

export function useDesignsCrud<T extends { id: number }>(cfg: DesignsCrudConfig<T>) {
  const { t } = useI18n()
  const auth = useAuth()
  const canWrite = computed(() => auth.can('entity:write'))
  const deniedText = rbacDeniedText(['entity:write'])

  const dlg = ref(false)
  const saving = ref(false)
  // Row being edited (PUT full replacement must echo back immutable fields like repo_id,
  // preventing the 400 "repo change not allowed")
  const editing = ref<T | null>(null) as Ref<T | null>

  const { data, loading, error, reload } = useAsyncPage(cfg.load)
  const list = computed(() => data.value?.list || []) as ComputedRef<T[]>

  function openCreate() {
    editing.value = null
    cfg.reset(cfg.createForm())
    dlg.value = true
  }
  function openEdit(row: T) {
    editing.value = row
    cfg.reset(cfg.editForm(row))
    dlg.value = true
  }

  /** run comes from the page's useForm (validate-then-submit); body is the form object */
  async function submit(run: (fn: () => Promise<void>) => Promise<void>, body: Record<string, any>) {
    await run(async () => {
      saving.value = true
      try {
        if (editing.value) {
          await api.put(`${cfg.apiBase}/${editing.value.id}`, cfg.buildPutBody(editing.value, body))
        } else {
          await api.post(cfg.apiBase, body)
        }
        dlg.value = false
        reload()
        cfg.onMutated?.()
      } catch (e) { toast(errMsg(e), 'error') }
      finally { saving.value = false }
    })
  }

  // Draft finalization: draft → confirmed (DEFINES graph edges land via rebuild, idempotent)
  async function confirmRow(row: T) {
    if (!canWrite.value) return
    try {
      await api.post(`${cfg.apiBase}/${row.id}/confirm`)
      reload()
      cfg.onMutated?.()
    } catch (e) { toast(errMsg(e), 'error') }
  }
  // Reject = delete the row (draft discarded)
  async function rejectRow(row: T) {
    if (!canWrite.value) return
    const ok = await confirmDialog(
      t(cfg.i18nKeys.rejectText, { name: cfg.displayName(row) }),
      t(cfg.i18nKeys.rejectTitle),
      { tone: 'danger', confirmText: t('designs.rejectBtn'), cancelText: t('designs.cancel') },
    )
    if (!ok) return
    try {
      await api.post(`${cfg.apiBase}/${row.id}/reject`)
      reload()
      cfg.onMutated?.()
    } catch (e) { toast(errMsg(e), 'error') }
  }
  async function del(row: T) {
    const ok = await confirmDialog(
      t(cfg.i18nKeys.deleteText, { name: cfg.displayName(row) }),
      t(cfg.i18nKeys.deleteTitle),
      { tone: 'danger', confirmText: t('designs.del'), cancelText: t('designs.cancel') },
    )
    if (!ok) return
    try {
      await api.delete(`${cfg.apiBase}/${row.id}`)
      reload()
      cfg.onMutated?.()
    } catch (e) { toast(errMsg(e), 'error') }
  }

  return {
    data, loading, error, reload,
    list, canWrite, deniedText,
    dlg, saving, editing,
    openCreate, openEdit, submit, confirmRow, rejectRow, del,
  }
}
