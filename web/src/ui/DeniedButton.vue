<template>
  <!-- Transparent wrapper: attrs (class / data-testid / title / :disabled …) and the default
       slot fall through to the native button. A parent :disabled stays a real state disable
       (removed from interaction, no toast); `denied` alone keeps the button focusable and
       activatable so it can explain itself — the two disabled semantics never mix here. -->
  <button
    class="btn-denied"
    :class="{ 'btn-disabled': denied }"
    :aria-disabled="denied || undefined"
    :title="denied ? deniedReason : undefined"
    @click="onClick"
  >
    <slot />
  </button>
</template>

<script setup lang="ts">
// DeniedButton — the permission-denied expression of the disabled-semantics matrix
// (docs/specs/2026-11-15-rbac-denied-expression-matrix.md). WAI-ARIA draws the line the
// native `disabled` attribute cannot: state-disabled means "removed from interaction",
// while aria-disabled means "focusable, activatable, and the author explains why".
// A denied user clicking/Enter-ing this button gets a warning toast (rbacDeniedText
// copy, passed as deniedReason) and the click never reaches the page handler — the old
// pattern (btn-disabled class + silent handler return) gave touch and keyboard zero
// feedback (UIUX mode-debt C). style.css restores pointer-events for .btn-denied:
// daisyUI maps .btn-disabled/:disabled/[aria-disabled=true] to pointer-events:none,
// which would swallow the very click that is supposed to explain the denial.
import { toast } from './feedback'

const props = withDefaults(
  defineProps<{
    /** true = the current user lacks the required action: explain instead of acting */
    denied?: boolean
    /** warning copy for the toast and the hover title when denied (rbacDeniedText) */
    deniedReason?: string
  }>(),
  { denied: false, deniedReason: undefined },
)

const emit = defineEmits<{ click: [ev: MouseEvent] }>()

function onClick(ev: MouseEvent) {
  if (props.denied) {
    // Keep the swallowed click from bubbling into row/group handlers around the button
    ev.stopPropagation()
    ev.preventDefault()
    if (props.deniedReason) toast(props.deniedReason, 'warning')
    return
  }
  emit('click', ev)
}
</script>
