<template>
  <!-- PasswordInput: input with an eye toggle (onboarding UI spec §2.2).
       Plain passthrough of modelValue; the page owns validation and testids. -->
  <div class="join w-full">
    <input
      :type="visible ? 'text' : 'password'"
      :value="modelValue"
      class="input input-bordered w-full join-item"
      :placeholder="placeholder"
      :data-testid="testId"
      autocomplete="new-password"
      @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />
    <button
      type="button"
      class="btn btn-neutral join-item"
      :aria-label="visible ? $t('common.hide') : $t('common.show')"
      :data-testid="toggleTestId"
      @click="visible = !visible"
    >
      <svg v-if="!visible" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
      <svg v-else xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c6.5 0 10 7 10 7a13.16 13.16 0 0 1-1.67 2.68"/><path d="M6.61 6.61A13.5 13.5 0 0 0 2 11s3.5 7 10 7a9.74 9.74 0 0 0 5.39-1.61"/><line x1="2" x2="22" y1="2" y2="22"/></svg>
    </button>
  </div>
</template>

<script setup lang="ts">
// Visible state is local; the parent stays unaware of the toggle.
import { ref } from 'vue'

defineProps<{
  modelValue: string
  placeholder?: string
  testId: string
  toggleTestId: string
}>()

defineEmits<{ 'update:modelValue': [value: string] }>()

const visible = ref(false)
</script>
