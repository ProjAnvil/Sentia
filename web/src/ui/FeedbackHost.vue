<template>
  <!-- Toast 通知 -->
  <div class="toast toast-bottom toast-end z-[100]">
    <div v-for="t in toasts" :key="t.id" class="alert text-sm" :class="alertClass(t.type)">
      <span>{{ t.msg }}</span>
    </div>
  </div>

  <!-- Confirm 对话框 -->
  <dialog class="modal" :open="confirmState.open">
    <div class="modal-box">
      <h3 class="font-bold text-lg">{{ confirmState.title }}</h3>
      <p class="py-4">{{ confirmState.text }}</p>
      <div class="modal-action">
        <button class="btn" @click="settleConfirm(false)">取消</button>
        <button class="btn btn-primary" @click="settleConfirm(true)">确定</button>
      </div>
    </div>
    <form method="dialog" class="modal-backdrop" @click="settleConfirm(false)">
      <button>close</button>
    </form>
  </dialog>

  <!-- Prompt 对话框 -->
  <dialog class="modal" :open="promptState.open">
    <div class="modal-box">
      <h3 v-if="promptState.title" class="font-bold text-lg">{{ promptState.title }}</h3>
      <fieldset class="fieldset mt-2">
        <legend class="fieldset-legend">{{ promptState.label }}</legend>
        <input v-model="promptState.value" class="input w-full" :required="promptState.required" @keydown.enter="okPrompt" />
      </fieldset>
      <div class="modal-action">
        <button class="btn" @click="settlePrompt(null)">取消</button>
        <button class="btn btn-primary" @click="okPrompt">确定</button>
      </div>
    </div>
  </dialog>
</template>

<script setup lang="ts">
import { toasts, confirmState, settleConfirm, promptState, settlePrompt } from './feedback'

function alertClass(type: string) {
  return { success: 'alert-success', error: 'alert-error', warning: 'alert-warning', info: 'alert-info' }[type] || 'alert-info'
}

function okPrompt() {
  if (promptState.required && !promptState.value.trim()) return
  settlePrompt(promptState.value)
}
</script>
