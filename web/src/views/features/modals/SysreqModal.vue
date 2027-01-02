<script setup lang="ts">
// System requirement create/edit modal (§9.3, batch3 task E step 7): the shell's
// sysreqDlg AppModal block moved in verbatim — §4 modal contract (props { open,
// featureId, row } + close/saved emits). useForm required validation (title +
// repo) moved in with the form; the feature is implicit (it's the current PRD —
// only its title rides featureTitle for the hint), repo required, requirement an
// optional dropdown (ambiguous entries marked with ⚠). The open watch drafts the
// row into the form exactly as the shell's openSysreq reset did; save drafts the
// create/update endpoint by row id and emits saved upward — the parent reloads
// via ctx.load().
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { createSysreq, updateSysreq } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import AppModal from '../../../ui/AppModal.vue'
import { useForm } from '../../../ui/useForm'
import { requirementLayerName } from '../../../ui/labels'

const props = withDefaults(
  defineProps<{ open: boolean; featureId?: number | string; row?: any; allRepos?: any[]; requirements?: any[]; featureTitle?: string }>(),
  { featureId: '', row: null, allRepos: () => [], requirements: () => [], featureTitle: '' },
)
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const sysreqSaving = ref(false)
const { form: sysreqForm, errors: sysreqErrors, run: runSysreqForm, reset: resetSysreqForm } = useForm(
  {
    title: [{ type: 'required', msg: t('fd.errTitleRequired') }],
    repo_id: [{ type: 'custom', msg: t('fd.errRepoRequired'), check: (v) => Number(v) > 0 }],
  },
  { id: null as number | null, repo_id: 0, requirement_id: 0, title: '', description: '' },
)

// draft the row on open (immediate covers a parent mounting with open already true); the field
// mapping is byte-identical to the shell's former openSysreq reset payloads
watch(() => props.open, (v) => {
  if (!v) return
  if (props.row) {
    resetSysreqForm({
      id: props.row.id,
      repo_id: props.row.repo_id,
      requirement_id: props.row.requirement_id || 0,
      title: props.row.title,
      description: props.row.description || '',
    })
  } else {
    resetSysreqForm({ repo_id: 0, requirement_id: 0, title: '', description: '' })
  }
}, { immediate: true })

async function saveSysreq() {
  await runSysreqForm(async () => {
    sysreqSaving.value = true
    try {
      const body = {
        title: sysreqForm.title,
        description: sysreqForm.description,
        repo_id: sysreqForm.repo_id,
        requirement_id: sysreqForm.requirement_id || 0, // 0 = technical requirement with no matching entry
      }
      if (sysreqForm.id) await updateSysreq(sysreqForm.id, body)
      else await createSysreq(props.featureId, body)
      emit('close')
      toast(t('fd.sysreqSavedToast'), 'success')
      emit('saved')
    } catch (e) { toast(errMsg(e), 'error') }
    finally { sysreqSaving.value = false }
  })
}
</script>

<template>
  <!-- System requirement create/edit (§9.3): feature required field hidden (it's the current PRD), repo required,
       requirement optional dropdown (ambiguous entries marked with ⚠) -->
  <AppModal :open="open" :title="sysreqForm.id ? t('fd.sysreqEdit') : t('fd.sysreqNew')" @close="emit('close')">
    <div class="flex flex-col gap-3">
      <p class="text-xs text-base-content/40 -mt-2">{{ t('fd.requiredHint', { title: featureTitle }) }}</p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('fd.fieldRepo') }}<span class="text-error" aria-hidden="true">*</span></legend>
        <select
          v-model="sysreqForm.repo_id"
          class="select select-bordered w-full"
          :class="{ 'select-error': sysreqErrors.repo_id }"
          :aria-invalid="!!sysreqErrors.repo_id"
          :aria-describedby="sysreqErrors.repo_id ? 'err-sysreq-repo' : undefined"
        >
          <option disabled :value="0">{{ t('fd.pickRepo') }}</option>
          <option v-for="r in allRepos" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
        <p v-if="sysreqErrors.repo_id" id="err-sysreq-repo" class="text-xs text-error mt-1" role="alert">{{ sysreqErrors.repo_id }}</p>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('fd.title') }}<span class="text-error" aria-hidden="true">*</span></legend>
        <input
          v-model="sysreqForm.title"
          class="input input-bordered w-full"
          :class="{ 'input-error': sysreqErrors.title }"
          :aria-invalid="!!sysreqErrors.title"
          :aria-describedby="sysreqErrors.title ? 'err-sysreq-title' : undefined"
        />
        <p v-if="sysreqErrors.title" id="err-sysreq-title" class="text-xs text-error mt-1" role="alert">{{ sysreqErrors.title }}</p>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('fd.fieldTrace') }}</legend>
        <select v-model="sysreqForm.requirement_id" class="select select-bordered w-full" :aria-label="t('fd.fieldTraceAria')">
          <option :value="0">{{ t('fd.noReqOption') }}</option>
          <option v-for="r in requirements" :key="r.id" :value="r.id">
            {{ r.title }}<template v-if="r.ambiguity">{{ t('fd.ambiguityTag') }}</template>
          </option>
        </select>
        <p class="text-xs text-base-content/40 mt-1">{{ t('fd.traceHint', { layer: requirementLayerName('business') }) }}</p>
      </fieldset>
      <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('fd.desc') }}</legend><textarea v-model="sysreqForm.description" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
    </div>
    <div class="modal-action">
      <button class="btn" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="sysreqSaving" @click="saveSysreq">
        <span v-if="sysreqSaving" class="loading loading-spinner loading-sm"></span>{{ t('fd.save') }}
      </button>
    </div>
  </AppModal>
</template>
