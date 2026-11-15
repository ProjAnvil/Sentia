<template>
  <!-- Draft row: confirm/reject (visible to writers only — readers get no draft disposal actions) -->
  <template v-if="status === 'draft'">
    <template v-if="canWrite">
      <button class="btn btn-xs btn-outline btn-primary" @click="$emit('confirm')">{{ t('designs.confirmBtn') }}</button>
      <button class="btn btn-xs btn-ghost text-error" @click="$emit('reject')">{{ t('designs.rejectBtn') }}</button>
    </template>
  </template>
  <!-- Confirmed row: edit/delete (same denied expression as RedisKeys) -->
  <template v-else>
    <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" @click="$emit('edit')">{{ t('designs.edit') }}</DeniedButton>
    <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="$emit('delete')">{{ t('designs.del') }}</DeniedButton>
  </template>
</template>

<script setup lang="ts">
// DraftActionsCell — the row-action cluster shared by DatabaseDesigns and EnumDesigns
// (batch3 task D): draft rows expose confirm/reject to writers only; confirmed rows
// expose edit/delete as DeniedButtons, so a denied click explains itself (ee328e8
// disabled-semantics matrix — the wrapper is kept, not reverted to bare buttons).
// Markup is byte-identical to the pages' former inline template; the page keeps
// owning the handlers, wired through the confirm/reject/edit/delete events.
import { useI18n } from 'vue-i18n'
import DeniedButton from '../../ui/DeniedButton.vue'

defineProps<{ status: string; canWrite: boolean; deniedText: string }>()

defineEmits<{ confirm: []; reject: []; edit: []; delete: [] }>()

const { t } = useI18n()
</script>
