<script setup lang="ts">
// Release editing modal (batch3 task E step 5): the shell's relDlg AppModal block
// moved in verbatim — §4 modal contract (props { open, featureId, row } +
// close/saved emits). The form drafts a copy of the row on open; saveRelease
// (updateRelease) lives inside and emits saved upward — the parent reloads.
// featureId stays in the interface for §4 symmetry; the update endpoint
// addresses the row by its own id. Ruling #4: both markdown notes ride the
// unified Vditor editor, v-if'd on open so each open/close cycle mounts and
// destroys the editor instances cleanly.
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { updateRelease as updateReleaseApi } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import AppModal from '../../../ui/AppModal.vue'
import MarkdownEditor from '../../../ui/MarkdownEditor.vue'

const props = defineProps<{ open: boolean; featureId?: number | string; row?: any }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const relForm = ref<any>({})
// immediate covers a parent mounting with open already true (the tab always mounts closed);
// the note fields normalize to '' so the editors' string modelValue is never undefined
watch(() => props.open, (v) => {
  if (v) relForm.value = { release_note: '', rollback_note: '', ...(props.row || {}) }
}, { immediate: true })

async function saveRelease() {
  try {
    await updateReleaseApi(relForm.value.id, relForm.value)
    emit('close')
    toast(t('fd.relSavedToast'), 'success')
    emit('saved')
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>

<template>
  <!-- Release editing (AppModal); the editors exist only while the dialog is open -->
  <AppModal :open="open" :title="t('fd.relEditTitle', { version: relForm.version || '' })" @close="emit('close')">
    <div v-if="open" class="space-y-3">
      <fieldset class="fieldset"><legend class="fieldset-legend">Release Note</legend><MarkdownEditor v-model="relForm.release_note" min-height="200px" testid="md-editor-rel-note" /></fieldset>
      <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.fieldRollback') }}</legend><MarkdownEditor v-model="relForm.rollback_note" min-height="160px" testid="md-editor-rel-rollback" /></fieldset>
    </div>
    <div class="modal-action">
      <button class="btn" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" @click="saveRelease">{{ t('fd.save') }}</button>
    </div>
  </AppModal>
</template>
