<script setup lang="ts">
// B2 attach-adjustment modal (batch3 task E step 10): the shell's repoDlg
// AppModal block moved in verbatim — §4 modal contract (props { open,
// featureId, row, allRepos } + close/saved emits). The open watch drafts the
// requirement's current attachments into the checkboxes (and the first
// reason); saveRepos (replaceRequirementRepos, full replacement) lives inside
// — repo names resolve against the allRepos prop, the reason defaults to
// fd.manualReason when blank — and emits saved upward; the parent reloads.
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { replaceRequirementRepos } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import AppModal from '../../../ui/AppModal.vue'

const props = defineProps<{ open: boolean; featureId?: number | string; row?: any; allRepos?: any[] }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const repoPick = ref<number[]>([])
const repoReason = ref('')
// immediate covers a parent mounting with open already true; drafts mirror the
// shell's former editRepos reset byte-for-byte
watch(() => props.open, (v) => {
  if (!v) return
  repoPick.value = (props.row?.repos || []).map((x: any) => x.repo_id)
  repoReason.value = (props.row?.repos || [])[0]?.reason || ''
}, { immediate: true })

async function saveRepos() {
  const repos = repoPick.value.map((id) => {
    const r = (props.allRepos || []).find((x) => x.id === id)
    return { repo_id: id, repo_name: r?.name || '', reason: repoReason.value || t('fd.manualReason') }
  })
  try {
    await replaceRequirementRepos(props.row.id, repos)
    emit('close')
    toast(t('fd.attachSavedToast'), 'success')
    emit('saved')
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>

<template>
  <!-- B2 attach adjustment (AppModal) -->
  <AppModal :open="open" :title="t('fd.repoDlgTitle')" @close="emit('close')">
    <p class="text-xs text-base-content/50 mb-3">{{ t('fd.repoDlgHint') }}</p>
    <div class="flex flex-col gap-2 max-h-64 overflow-y-auto">
      <label v-for="r in allRepos" :key="r.id" class="flex items-center gap-2">
        <input v-model="repoPick" type="checkbox" class="checkbox checkbox-sm" :value="r.id" />
        <span class="text-sm">{{ r.name }}</span>
        <span class="text-xs text-base-content/50 truncate">{{ r.description }}</span>
      </label>
    </div>
    <fieldset class="fieldset mt-3"><legend class="fieldset-legend">{{ t('fd.fieldReason') }}</legend><input v-model="repoReason" class="input input-bordered w-full" :placeholder="t('fd.optionalPh')" /></fieldset>
    <div class="modal-action">
      <button class="btn" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" @click="saveRepos">{{ t('fd.save') }}</button>
    </div>
  </AppModal>
</template>
