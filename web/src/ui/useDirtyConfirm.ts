// UIUX-G (2026-11-15 review wave): the dirty-guard discard confirm existed
// only inside KnowledgeBase; every other long-text editor (FeatureDetail
// spec/plan, later req/release/attach) dropped drafts silently. This
// composable packages the KB pattern: clean state resolves without a dialog,
// dirty state asks through the queued confirmDialog with a danger tone
// (discarding unsaved work is destructive). Uses i18n.global like
// ui/feedback.ts so it works both inside and outside a component instance.
import { i18n } from '../i18n'
import { confirmDialog } from './feedback'

export interface UseDirtyConfirmOptions {
  isDirty: () => boolean
  // Copy overrides (UIUX-G closeout): callers whose guard guards a specific
  // document (KnowledgeBase's four-doc editor) pass their own title/message.
  // Getters, evaluated lazily at confirm time so a locale switch between setup
  // and the dialog is honored; omitted = common.discard* defaults (FeatureDetail).
  title?: () => string
  message?: () => string
}

export function useDirtyConfirm(opts: UseDirtyConfirmOptions) {
  async function confirmDiscard(): Promise<boolean> {
    if (!opts.isDirty()) return true
    const message = opts.message?.() ?? i18n.global.t('common.discardConfirm')
    const title = opts.title?.() ?? i18n.global.t('common.discardTitle')
    return confirmDialog(message, title, { tone: 'danger' })
  }
  return { confirmDiscard }
}
