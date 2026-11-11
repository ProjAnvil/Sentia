<template>
  <!-- Toast 通知：容器 polite；error 项 role=alert；动作按钮 btn-xs btn-ghost（P2-3） -->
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

  <!-- Confirm 对话框（渲染队列首项，其余排队不渲染；showModal 提供 Tab 困住/top-layer，P2-1） -->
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

  <!-- Prompt 对话框（同构队列化） -->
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
        <button class="btn" :disabled="settlingPrompt" @click="doPrompt(null)">取消</button>
        <button class="btn btn-primary" :disabled="settlingPrompt" @click="okPrompt">确定</button>
      </div>
    </div>
  </dialog>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { toasts, confirmQueue, settleConfirm, promptQueue, settlePrompt, type Toast } from './feedback'

function alertClass(type: string) {
  return { success: 'alert-success', error: 'alert-error', warning: 'alert-warning', info: 'alert-info' }[type] || 'alert-info'
}

// toast 动作：执行回调并立即关闭该条
function onAction(t: Toast) {
  t.action?.onClick()
  const i = toasts.findIndex((x) => x.id === t.id)
  if (i >= 0) toasts.splice(i, 1)
}

// settling 防双击：resolve 后按钮立即 disabled，避免连点误 settle 下一个排队项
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

// 焦点管理：弹窗打开时焦点移到取消按钮（安全默认，危险操作不让回车误确认），
// 关闭后还原到触发元素。showModal()/close() 由队列长度驱动（P2-1 原生 top-layer）。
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
