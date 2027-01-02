<script setup lang="ts">
// ConfirmCard: the HITL confirmation card (UIUX spec §2, agent-tools 2026-11-21) —
// an inline card, never a modal (the no-popup ruling). Lists the pending tool calls
// with their arguments, offers confirm / cancel, and while a resume stream runs shows
// the executing state. Terminal states stay as one-line records.
import { useI18n } from 'vue-i18n'

interface ConfirmAction { name: string; args: Record<string, unknown>; summary: string }
const props = defineProps<{
  confirmation: { thread_id: string; actions: ConfirmAction[] }
  state: 'pending' | 'executing' | 'approved' | 'rejected' | 'expired'
}>()
const emit = defineEmits<{ (e: 'decision', d: 'approve' | 'reject'): void }>()

const { t } = useI18n()
const argLines = (args: Record<string, unknown>) =>
  Object.entries(args)
    .filter(([, v]) => v !== '' && v !== undefined && v !== null)
    .slice(0, 6)
    .map(([k, v]) => `${k}: ${typeof v === 'object' ? JSON.stringify(v) : String(v)}`)
</script>

<template>
  <div
    class="card bg-base-100 border w-full max-w-[80%]"
    :class="state === 'pending' || state === 'executing' ? 'border-primary/40' : 'border-base-300'"
    data-testid="confirm-card"
    role="group"
    :aria-label="t('chat.confirmTitle', { n: confirmation.actions.length })"
  >
    <div class="card-body p-3 gap-2">
      <h4 class="text-sm font-semibold flex items-center gap-2">
        <span v-if="state === 'executing'" class="loading loading-spinner loading-xs" aria-hidden="true"></span>
        <span v-if="state === 'executing'" class="sr-only">{{ t('chat.confirmExecuting') }}</span>
        {{ t('chat.confirmTitle', { n: confirmation.actions.length }) }}
      </h4>

      <div v-for="(a, i) in confirmation.actions" :key="i" class="text-xs bg-base-200/60 rounded-lg p-2">
        <div class="font-mono">{{ a.name }}</div>
        <p v-if="a.summary" class="text-base-content/70 line-clamp-2">{{ a.summary }}</p>
        <ul v-if="argLines(a.args).length" class="flex flex-col mt-1 gap-2 chat-muted">
          <li v-for="line in argLines(a.args)" :key="line" class="font-mono truncate">{{ line }}</li>
        </ul>
      </div>

      <div v-if="state === 'pending'" class="card-actions justify-end">
        <button class="btn btn-ghost btn-sm" data-testid="confirm-cancel" @click="emit('decision', 'reject')">
          {{ t('chat.confirmCancel') }}
        </button>
        <button class="btn btn-primary btn-sm" data-testid="confirm-approve" @click="emit('decision', 'approve')">
          {{ t('chat.confirmApprove') }}
        </button>
      </div>
      <p v-else-if="state === 'executing'" class="text-xs chat-muted">{{ t('chat.confirmExecuting') }}</p>
      <p v-else-if="state === 'approved'" class="text-xs text-success/80" data-testid="confirm-approved">{{ t('chat.confirmApproved') }}</p>
      <p v-else-if="state === 'rejected'" class="text-xs chat-muted" data-testid="confirm-rejected">{{ t('chat.confirmRejected') }}</p>
      <p v-else class="text-xs text-warning/80">{{ t('chat.confirmExpired') }}</p>
    </div>
  </div>
</template>
