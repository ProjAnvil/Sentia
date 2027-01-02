<script setup lang="ts">
// Requirement-entry edit modal (batch3 task E step 10): the shell's reqDlg
// AppModal block moved in verbatim — §4 modal contract (props { open,
// featureId, row } + close/saved emits). The open watch drafts the row into
// the form exactly as the shell's former editReq reset did; saveReq
// (updateRequirement) lives inside and emits saved upward — the parent
// reloads. The RBAC guard stays at the caller (the table's edit button).
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { updateRequirement } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import AppModal from '../../../ui/AppModal.vue'

const props = defineProps<{ open: boolean; featureId?: number | string; row?: any }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const reqForm = ref<any>({})
// immediate covers a parent mounting with open already true (the table always opens it closed)
watch(() => props.open, (v) => {
  if (v) reqForm.value = { id: props.row.id, title: props.row.title, description: props.row.description, ambiguity: props.row.ambiguity }
}, { immediate: true })

async function saveReq() {
  try {
    await updateRequirement(reqForm.value.id, reqForm.value)
    emit('close')
    emit('saved')
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>

<template>
  <!-- Requirement editing (AppModal) -->
  <AppModal :open="open" :title="t('fd.reqEditTitle')" @close="emit('close')">
    <div class="flex flex-col gap-3">
      <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.title') }}</legend><input v-model="reqForm.title" class="input input-bordered w-full" /></fieldset>
      <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.desc') }}</legend><textarea v-model="reqForm.description" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
      <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.fieldAmbiguity') }}</legend><input v-model="reqForm.ambiguity" class="input input-bordered w-full" /></fieldset>
    </div>
    <div class="modal-action">
      <button class="btn" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" @click="saveReq">{{ t('fd.save') }}</button>
    </div>
  </AppModal>
</template>
