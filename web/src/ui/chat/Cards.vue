<script setup lang="ts">
// PermissionCard + ResultCard (UIUX spec §3/§4, agent-tools 2026-11-21): one renderer
// for a tool card payload. kind=permission names the missing action and the holders
// (name + lane); entity kinds (feature/defect/run) link through the key-URL system
// (?focus=, card-as-entry-point); kind=plan previews what a confirmed start creates.
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { jumpEntity } from '../jump'

const props = defineProps<{ card: Record<string, any> }>()
const emit = defineEmits<{ (e: 'notify', userId: number, name: string): void }>()
const { t } = useI18n()
const router = useRouter()

const isPermission = () => props.card?.kind === 'permission'
const isPlan = () => props.card?.kind === 'plan'
const entityKinds: Record<string, string> = { feature: 'feature', defect: 'defect', run: 'run' }
const jump = () => {
  const kind = entityKinds[props.card?.kind]
  if (kind) jumpEntity(router, kind, props.card.id, props.card.title)
}
</script>

<template>
  <!-- PermissionCard: who holds the action -->
  <div v-if="isPermission()" class="alert alert-warning text-sm py-2 w-full max-w-[80%] flex items-start" data-testid="permission-card">
    <div class="flex-1">
      <p class="font-medium">{{ card.granted ? t('chat.permYouHold', { action: card.action }) : t('chat.permMissing', { action: card.action }) }}</p>
      <ul v-if="card.holders?.length" class="mt-1 space-y-0.5">
        <li v-for="h in card.holders" :key="h.user_id" class="flex items-center gap-2">
          <span class="font-medium">{{ h.name }}</span>
          <span class="badge badge-ghost badge-xs">{{ h.role || t('chat.permMember') }}</span>
          <span v-if="h.lead" class="badge badge-outline badge-xs">{{ t('chat.permLead') }}</span>
          <span class="badge badge-xs badge-ghost">{{ t('chat.permVia.' + h.via) }}</span>
          <button
            class="btn btn-xs btn-outline ml-auto"
            data-testid="perm-notify"
            @click="emit('notify', h.user_id, h.name)"
          >{{ t('chat.permNotify') }}</button>
        </li>
      </ul>
      <p v-else class="text-base-content/70 mt-1">{{ t('chat.permNoHolder') }}</p>
      <p v-if="card.hint" class="text-base-content/60 mt-1">{{ card.hint }}</p>
    </div>
  </div>

  <!-- ResultCard: an entity the agent created/read — the card IS the entry point -->
  <div v-else-if="entityKinds[card?.kind]" class="card bg-base-100 border border-base-300 w-full max-w-[80%]" data-testid="result-card">
    <div class="card-body p-3 flex-row items-center gap-3">
      <div class="flex-1 min-w-0">
        <div class="flex items-center gap-2">
          <span v-if="card.key" class="badge badge-primary badge-outline font-mono">{{ card.key }}</span>
          <span class="text-sm font-medium truncate">{{ card.title }}</span>
        </div>
        <p class="text-xs text-base-content/50">{{ t('chat.resultKind.' + card.kind) }}</p>
      </div>
      <button class="btn btn-outline btn-sm" @click="jump">{{ t('chat.resultOpen') }}</button>
    </div>
  </div>

  <!-- plan preview -->
  <div v-else-if="isPlan()" class="card bg-base-100 border border-base-300 w-full max-w-[80%]" data-testid="plan-card">
    <div class="card-body p-3 gap-1 text-sm">
      <h4 class="font-semibold">{{ t('chat.planTitle') }}</h4>
      <p><span class="font-mono">{{ card.feature_key }}</span> {{ card.feature_title }} <span class="badge badge-ghost badge-xs ml-1">{{ card.feature_state }}</span></p>
      <p v-if="card.prd_chars">{{ t('chat.planPrd', { name: card.prd_source, n: card.prd_chars }) }}</p>
      <p v-else class="text-base-content/60">{{ t('chat.planNoPrd') }}</p>
      <p class="text-base-content/70">{{ card.will_create }}</p>
    </div>
  </div>
</template>
