<!-- SelectionCheckbox — one native checkbox for both the row cell and the
     tri-state header. `aria-checked="mixed"` is the WAI-ARIA way to announce a
     partial selection; the DOM `indeterminate` property renders the dash.

     Emits `toggle(shift)` from `click` only. A real browser fires `click` then
     `change`; a second `change` listener would toggle the parent state twice and
     cancel the selection. `click` also carries the Shift range intent, which
     `change` does not. The parent owns `checked`, so the native state is a pure
     projection of the selection model. -->
<template>
  <input
    type="checkbox"
    class="checkbox checkbox-sm align-middle"
    :aria-label="label"
    :aria-checked="indeterminate ? 'mixed' : checked ? 'true' : 'false'"
    :checked="checked"
    :indeterminate.prop="indeterminate"
    :disabled="disabled"
    @click="onClick"
  />
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    checked: boolean
    /** Accessible name; must include the row name for row-level checkboxes. */
    label: string
    indeterminate?: boolean
    disabled?: boolean
  }>(),
  { indeterminate: false, disabled: false },
)

const emit = defineEmits<{ toggle: [shift: boolean] }>()

function onClick(e: MouseEvent) {
  emit('toggle', e.shiftKey === true)
}
</script>
