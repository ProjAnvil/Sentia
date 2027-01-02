<script setup lang="ts">
// PRD upload modal (A5, batch3 task E step 10; multiformat spec §8): the shell's prdDlg
// AppModal block moved in verbatim — §4 modal contract (props { open, featureId } + close/saved
// emits). useLongTask migrated inside (the elapsed counter / slow hint / re-entry
// guard ride the modal's own lifecycle now); file-or-url drafts into FormData and
// uploadPrd's success closes + reloads through the saved emit (the parent owns
// load()). The sync endpoint can't be aborted, so the copy promises no cancel.
// Multiformat: accept spans .pdf/.docx/.xlsx/.txt/.md (backend whitelist, spec §3); the
// success toast reports the product shape N chars / M tables / K images; duplicated=true (same-feature
// sha256) gets its own gentler toast instead of the parse summary.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { uploadPrd } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import { useLongTask } from '../../../ui/useLongTask'
import AppModal from '../../../ui/AppModal.vue'

const props = defineProps<{ open: boolean; featureId: number | string }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const prdFile = ref<HTMLInputElement>()
const prdUrl = ref('')

// ---------- PRD upload (A5: useLongTask adds the elapsed counter) ----------
const prdTask = useLongTask(async () => {
  const form = new FormData()
  const file = prdFile.value?.files?.[0]
  if (file) form.append('file', file)
  else if (prdUrl.value) form.append('url', prdUrl.value)
  else { toast(t('fd.prdMissingToast'), 'warning'); return }
  const { data } = await uploadPrd(props.featureId, form)
  if (data?.duplicated) toast(t('fd.prdDuplicatedToast'), 'info')
  else toast(t('fd.prdParsedToast', { n: data?.chars ?? 0, tables: data?.tables ?? 0, images: data?.images ?? 0 }), 'success')
  emit('close')
  prdUrl.value = ''
  emit('saved')
}, { label: t('fd.prdTaskLabel') })
</script>

<template>
  <!-- Upload PRD (AppModal; A5 elapsed counter, cancelling doesn't abort the request) -->
  <AppModal :open="open" :title="t('fd.uploadPrd')" @close="emit('close')">
    <div class="flex flex-col gap-3">
      <input ref="prdFile" type="file" accept=".pdf,.docx,.xlsx,.txt,.md" class="file-input file-input-bordered w-full" />
      <div class="divider text-xs">{{ t('fd.or') }}</div>
      <input v-model="prdUrl" class="input input-bordered w-full" :placeholder="t('fd.prdUrlPh')" />
      <!-- A5: elapsed counter (>10s appends a second-line hint); the sync endpoint can't be aborted, so the copy promises no cancel -->
      <p v-if="prdTask.running.value" class="text-xs text-base-content/60">{{ prdTask.hint.value || t('fd.prdParsing') }}</p>
      <p v-if="prdTask.slow.value" class="text-xs text-base-content/40">{{ t('fd.prdSlowHint') }}</p>
    </div>
    <div class="modal-action">
      <button class="btn" :disabled="prdTask.running.value" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="prdTask.running.value" @click="prdTask.run()">
        <span v-if="prdTask.running.value" class="loading loading-spinner loading-sm"></span>{{ t('fd.prdSubmit') }}
      </button>
    </div>
  </AppModal>
</template>
