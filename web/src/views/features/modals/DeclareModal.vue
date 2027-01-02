<script setup lang="ts">
// Microservice-declaration modal (§9.2, batch3 task E step 10): the shell's
// declareDlg AppModal block moved in verbatim — §4 modal contract (props
// { open, featureId, allRepos, selected, derivedIds } + close/saved emits).
// The open watch drafts the PRD-level declarations (feature_repos) into the
// checkboxes; entry-level inferred repos render the derived tag (the header
// card passes the derived id set). saveDeclare (replaceFeatureRepos, ADR 0003
// full replacement) lives inside and emits saved upward — the parent reloads.
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { replaceFeatureRepos } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import AppModal from '../../../ui/AppModal.vue'

const props = defineProps<{ open: boolean; featureId: number | string; allRepos?: any[]; selected?: number[]; derivedIds?: number[] }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const declarePick = ref<number[]>([])
const declaring = ref(false)

// immediate covers a parent mounting with open already true; drafts mirror the
// shell's former openDeclare reset byte-for-byte
watch(() => props.open, (v) => {
  if (v) declarePick.value = [...(props.selected || [])]
}, { immediate: true })

async function saveDeclare() {
  declaring.value = true
  try {
    await replaceFeatureRepos(props.featureId, declarePick.value)
    emit('close')
    toast(t('fd.declareSavedToast'), 'success')
    emit('saved')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    declaring.value = false
  }
}
</script>

<template>
  <!-- Microservice declarations (§9.2): feature_repos full replacement (ADR 0003 style, PUT /features/:id/repos) -->
  <AppModal :open="open" :title="t('fd.declareDlgTitle')" @close="emit('close')">
    <p class="text-xs text-base-content/50 mb-3">
      {{ t('fd.declareHint') }}
    </p>
    <div class="flex flex-col gap-2 max-h-64 overflow-y-auto">
      <label v-for="r in allRepos" :key="r.id" class="flex items-center gap-2">
        <input v-model="declarePick" type="checkbox" class="checkbox checkbox-sm" :value="r.id" />
        <span class="text-sm">{{ r.name }}</span>
        <span v-if="derivedIds?.includes(r.id)" class="text-xs text-base-content/40">{{ t('fd.derivedTag') }}</span>
      </label>
      <p v-if="!allRepos?.length" class="text-xs text-base-content/40">{{ t('fd.noReposToDeclare') }}</p>
    </div>
    <div class="modal-action">
      <button class="btn" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="declaring" @click="saveDeclare">
        <span v-if="declaring" class="loading loading-spinner loading-sm"></span>{{ t('fd.save') }}
      </button>
    </div>
  </AppModal>
</template>
