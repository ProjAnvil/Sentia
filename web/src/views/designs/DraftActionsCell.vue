<template>
  <!-- Draft row: confirm/reject (visible to writers only — readers get no draft disposal actions).
       In bulk mode the two actions move to the selection bar, so the row renders nothing. -->
  <template v-if="draftLike">
    <template v-if="canWrite && !bulk">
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
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DeniedButton from '../../ui/DeniedButton.vue'
import { isDraftLike, normalizeDesignStatus } from './status'

const props = withDefaults(
  defineProps<{
    status: string
    canWrite: boolean
    deniedText: string
    /** Bulk-review pages own confirm/reject in the selection bar instead of per row. */
    bulk?: boolean
  }>(),
  { bulk: false },
)
// draft and in_review both go through the legacy confirm/reject endpoints.
const draftLike = computed(() => isDraftLike(normalizeDesignStatus(props.status)))

defineEmits<{ confirm: []; reject: []; edit: []; delete: [] }>()

const { t } = useI18n()
</script>
