<template>
  <!-- Native <dialog>.showModal(): Esc-to-close + top-layer + focus trapping are provided by the browser (B1/P2-1).
       @cancel blocks the native close and emits close instead; the parent flips the open state and a watch then calls dialog.close(),
       guaranteeing a "single source of truth": open=false and the dialog being closed never drift apart. -->
  <dialog
    ref="dlg"
    class="modal"
    :aria-label="title"
    @cancel.prevent="$emit('close')"
  >
    <div class="modal-box" :class="maxW">
      <h3 ref="titleEl" class="font-bold text-lg mb-3" tabindex="-1">{{ title }}</h3>
      <slot></slot>
    </div>
    <form method="dialog" class="modal-backdrop" @click="$emit('close')"><button>close</button></form>
  </dialog>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    maxW?: string // width class applied to modal-box, e.g. 'max-w-2xl'
  }>(),
  { maxW: '' },
)

const emit = defineEmits<{ close: [] }>()

const dlg = ref<HTMLDialogElement>()
const titleEl = ref<HTMLHeadingElement>()
let triggerEl: HTMLElement | null = null

// On open, focus the first interactive element (fallback: the title); on close, restore focus to the trigger element
// (reuses the watch pattern already proven in FeedbackHost.vue).
function firstFocusable(): HTMLElement | null {
  const box = dlg.value?.querySelector('.modal-box')
  if (!box) return null
  return box.querySelector<HTMLElement>('input, select, textarea, button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])')
}

watch(
  () => props.open,
  async (open) => {
    if (open) {
      triggerEl = (document.activeElement as HTMLElement) || null
      await nextTick()
      if (!dlg.value) return
      if (!dlg.value.open) dlg.value.showModal()
      const el = firstFocusable()
      if (el) el.focus()
      else titleEl.value?.focus()
    } else {
      // open=false closes synchronously (including the path where the parent sets it to false directly)
      if (dlg.value?.open) dlg.value.close()
      await nextTick()
      triggerEl?.focus?.()
      triggerEl = null
    }
  },
  { immediate: true },
)
</script>
