<template>
  <!-- Toast notifications: container is polite; error items get role=alert; action buttons btn-xs btn-ghost (P2-3).
       The host is position:fixed, but a fixed element in the normal flow renders BELOW a native modal dialog's
       top layer (review P1). adoptIntoTopDialog() re-parents it into the topmost open <dialog> when a toast
       arrives — fixed placement is viewport-anchored either way, and as a dialog descendant it paints above
       the backdrop. A capturing 'close' listener moves it back out before a closing dialog hides it. -->
  <div ref="toastHost" class="toast toast-bottom toast-end" aria-live="polite">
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
      <!-- Manual dismiss (review #7, persistent-toast-notifications guide: provide an explicit
           Close button — error toasts used to live 8s with no way to clear them). -->
      <button class="btn btn-xs btn-ghost btn-square" :aria-label="closeToastLabel()" @click="dismiss(t.id)">✕</button>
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
import { nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { toasts, confirmQueue, settleConfirm, promptQueue, settlePrompt, dismiss, type Toast } from './feedback'

// Top-layer adoption (review P1): move the host into the topmost open dialog while toasts exist.
// Guarded notes: the host is the FIRST root of this component's three-root fragment — manual
// re-parenting is safe because FeedbackHost never unmounts (mounted once in App.vue).
// Ordering caveat (batch-1 final M-1): "topmost" is the LAST dialog[open] in document order,
// which matches top-layer stacking for every current code path (confirm/prompt dialogs render
// after page dialogs in App.vue). If two page modals ever open concurrently, revisit with a
// show-order stack instead.
const toastHost = ref<HTMLDivElement>()
function adoptIntoTopDialog() {
  const host = toastHost.value
  if (!host) return
  const open = Array.from(document.querySelectorAll('dialog[open]'))
  const dlg = open[open.length - 1]
  if (dlg && host.parentElement !== dlg) dlg.appendChild(host)
  else if (!dlg && host.parentElement !== document.body) document.body.appendChild(host)
}
// 'close' does not bubble, but the capture phase still reaches document.
document.addEventListener('close', () => {
  // Microtask: let the dialog finish closing, then rescue the host before it is hidden away.
  queueMicrotask(adoptIntoTopDialog)
}, true)
// Deep watch (batch-1 final M-3): a dedup merge only bumps count (length unchanged), so a
// length watch never re-adopted the host into a dialog opened after the first toast — the
// merged failure stayed behind the backdrop for its remaining TTL.
watch(toasts, () => { if (toasts.length > 0) adoptIntoTopDialog() }, { deep: true })
// Route change (batch-1 final M-2): an open dialog unmounted by navigation emits no 'close'
// event, taking the host (and any in-flight toast) down with the view. Re-adopt after each
// navigation rescues it back to the body or into the new page's dialog.
const route = useRoute()
onMounted(() => watch(() => route.fullPath, () => adoptIntoTopDialog()))

const { t } = useI18n()
// The v-for="t in toasts" loop shadows the i18n t inside toast items — indirect through here.
const closeToastLabel = () => t('common.closeToast')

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
