// Row-click navigation shared by the four design list pages. A design row is the
// navigation target — there is no dedicated detail button or link. The DS key lives
// in app_design_registry, so a row without one stays inert instead of routing to a
// broken URL. Clicks that originate from an interactive control inside the row keep
// their own meaning (checkbox, action button, link, editable field).
import { useRouter } from 'vue-router'
import type { DesignKind } from './status'

const ROW_INTERACTIVE_SELECTOR = 'a, button, input, select, textarea, label, [role="button"], [data-no-row-nav]'

/** True when a row click must NOT navigate: a control owns it, or text is being selected. */
export function isRowInteractiveClick(e?: MouseEvent): boolean {
  const target = e?.target as HTMLElement | null
  if (target?.closest(ROW_INTERACTIVE_SELECTOR)) return true
  const selection = typeof window === 'undefined' ? null : window.getSelection?.()
  return !!selection && !selection.isCollapsed && !!selection.toString()
}

/** Build the row-click handler for a design list page. */
export function useDesignRowNav<T extends { id: number }>(
  kind: DesignKind,
  designIdOf: (row: T) => string | undefined,
) {
  const router = useRouter()
  return function openDetail(row: T, e?: MouseEvent) {
    if (isRowInteractiveClick(e)) return
    const designId = designIdOf(row)
    if (!designId) return
    void router.push(`/design/${kind}/${designId}`)
  }
}
