<template>
  <!-- Toast notifications: container is polite; error items get role=alert; action buttons btn-xs btn-ghost (P2-3) -->
  <div class="toast toast-bottom toast-end z-[100]" aria-live="polite">
    <div
      v-for="t in toasts"
      :key="t.id"
      class="toast-item alert text-sm py-2"
      :class="[alertClass(t.type), { 'toast-item-leave': t.leaving }]"
      :role="t.type === 'error' ? 'alert' : 'status'"
      :data-code="t.code || undefined"
    >
      <span class="whitespace-pre-wrap">{{ t.msg }}</span>
      <span v-if="t.count > 1" class="badge badge-sm badge-ghost font-mono">×{{ t.count }}</span>
      <button v-if="t.action" class="btn btn-xs btn-ghost" @click="onAction(t)">{{ t.action.label }}</button>
    </div>
  </div>

  <!-- Confirm dialog (renders the queue head only, the rest wait unrendered; showModal provides Tab trapping/top-layer, P2-1) -->
  <dialog ref="confirmDlg" class="modal" @cancel.prevent="doConfirm(false)">
    <div v-if="confirmQueue[0]" class="modal-box">
      <h3 class="font-bold text-lg">{{ confirmQueue[0].title }}</h3>
      <p class="py-4">{{ confirmQueue[0].text }}</p>
      <div class="modal-action">
        <button ref="confirmCancelBtn" class="btn" :disabled="settling" @click="doConfirm(false)">
          {{ confirmQueue[0].cancelText }}
        </button>
        <button
          class="btn"
          :class="confirmQueue[0].tone === 'danger' ? 'btn-error' : 'btn-primary'"
          :disabled="settling"
          @click="doConfirm(true)"
        >
          {{ confirmQueue[0].confirmText }}
        </button>
      </div>
    </div>
    <form method="dialog" class="modal-backdrop" @click="doConfirm(false)">
      <button>close</button>
    </form>
  </dialog>

  <!-- Prompt dialog (same queueing structure) -->
  <dialog ref="promptDlg" class="modal" @cancel.prevent="doPrompt(null)">
    <div v-if="promptQueue[0]" class="modal-box">
      <h3 v-if="promptQueue[0].title" class="font-bold text-lg">{{ promptQueue[0].title }}</h3>
      <fieldset class="fieldset mt-2">
        <legend class="fieldset-legend">{{ promptQueue[0].label }}</legend>
        <input
          v-model="promptQueue[0].value"
          class="input w-full"
          :required="promptQueue[0].required"
          @keydown.enter="okPrompt"
        />
      </fieldset>
      <div class="modal-action">
        <button class="btn" :disabled="settlingPrompt" @click="doPrompt(null)">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="settlingPrompt" @click="okPrompt">{{ t('common.ok') }}</button>
      </div>
    </div>
  </dialog>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toasts, confirmQueue, settleConfirm, promptQueue, settlePrompt, type Toast } from './feedback'

const { t } = useI18n()

function alertClass(type: string) {
  return { success: 'alert-success', error: 'alert-error', warning: 'alert-warning', info: 'alert-info' }[type] || 'alert-info'
}

// Toast action: run the callback and immediately dismiss this item
function onAction(t: Toast) {
  t.action?.onClick()
  const i = toasts.findIndex((x) => x.id === t.id)
  if (i >= 0) toasts.splice(i, 1)
}

// settling guards against double-clicks: buttons disable right after resolve, so rapid clicks cannot settle the next queued item
const settling = ref(false)
const settlingPrompt = ref(false)

function doConfirm(v: boolean) {
  if (settling.value) return
  settling.value = true
  settleConfirm(v)
  nextTick(() => (settling.value = false))
}

function doPrompt(v: string | null) {
  if (settlingPrompt.value) return
  settlingPrompt.value = true
  settlePrompt(v)
  nextTick(() => (settlingPrompt.value = false))
}

function okPrompt() {
  const item = promptQueue[0]
  if (!item) return
  if (item.required && !item.value.trim()) return
  doPrompt(item.value)
}

// Focus management: when a dialog opens, focus moves to the cancel button (safe default — Enter must not accidentally confirm a dangerous action),
// and on close focus returns to the trigger element. showModal()/close() are driven by queue length (P2-1 native top-layer).
const confirmCancelBtn = ref<HTMLButtonElement>()
const confirmDlg = ref<HTMLDialogElement>()
const promptDlg = ref<HTMLDialogElement>()
let triggerEl: HTMLElement | null = null
let promptTriggerEl: HTMLElement | null = null

watch(
  () => (confirmQueue.length ? confirmQueue[0].id : null),
  async (id, oldId) => {
    if (id && !oldId) {
      if (document.activeElement !== promptDlg.value) triggerEl = (document.activeElement as HTMLElement) || null
      await nextTick()
      confirmDlg.value?.showModal()
      confirmCancelBtn.value?.focus()
    }
    if (!id && oldId) {
      confirmDlg.value?.close()
      triggerEl?.focus?.()
      triggerEl = null
    }
  },
)

watch(
  () => (promptQueue.length ? promptQueue[0].id : null),
  async (id, oldId) => {
    if (id && !oldId) {
      if (document.activeElement !== confirmDlg.value) promptTriggerEl = (document.activeElement as HTMLElement) || null
      await nextTick()
      promptDlg.value?.showModal()
      await nextTick()
      promptDlg.value?.querySelector<HTMLInputElement>('input')?.focus()
    }
    if (!id && oldId) {
      promptDlg.value?.close()
      promptTriggerEl?.focus?.()
      promptTriggerEl = null
    }
  },
)
</script>
