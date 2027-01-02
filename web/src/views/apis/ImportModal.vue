<template>
  <!-- Two-step import wizard (wireframes A-3/A-4/A-5, state machine §A.6).
       Step 1 (exclusive render): format badges + hint (frozen e2e copy) + file input + [cancel][preview][import];
       "preview" = dryRun, "import" keeps the direct-submit shortcut (never passes through Step 2).
       Step 2: steps indicator, detected-format badge, four-stat counters, warnings alert
       (server verbatim, untranslated), [back][confirm import] — a failed import keeps file + preview
       and turns the footer into a retry. -->
  <AppModal :open="dlg" :title="t('apis.importTitle')" max-w="max-w-3xl" @close="dlg = false">
    <ul class="steps steps-sm w-full mb-3">
      <li class="step" :class="{ 'step-primary': step === 'preview' }">{{ t('apis.importStep1') }}</li>
      <li class="step" :class="{ 'step-primary': step === 'preview' }">{{ t('apis.importStep2') }}</li>
    </ul>

    <!-- Step 1: choose file -->
    <div v-if="step === 'select'" class="flex flex-col gap-3">
      <div>
        <div class="flex flex-wrap gap-2">
          <span class="badge badge-ghost badge-sm">OpenAPI 3.x</span>
          <span class="badge badge-ghost badge-sm">Postman v2.x</span>
          <span class="badge badge-ghost badge-sm">Knot JSON</span>
        </div>
        <p class="text-sm text-base-content/60 mt-1.5">{{ t('apis.importHint') }}</p>
      </div>
      <input type="file" accept=".json,application/json" class="file-input file-input-bordered w-full" @change="onFile" />
      <!-- read-only picked-file echo; red when the dry run failed format detection (A-5: keep the file, swap it to retry) -->
      <p v-if="file" class="text-xs" :class="detectFailed ? 'text-error' : 'text-base-content/50'">
        {{ t('apis.importFileLine', { name: file.name, size: sizeText }) }}
      </p>
    </div>

    <!-- Step 2: dryRun preview confirmation -->
    <div v-else class="flex flex-col gap-3">
      <div class="flex items-center gap-2 min-w-0">
        <span class="truncate font-mono text-xs">{{ file?.name }}</span>
        <span v-if="preview" class="badge badge-primary badge-sm shrink-0">{{ preview.format }}</span>
      </div>
      <div v-if="preview" class="stats stats-vertical lg:stats-horizontal shadow-sm w-full" aria-live="polite">
        <div class="stat">
          <div class="stat-title">{{ t('apis.statGroupsNew') }}</div>
          <div class="stat-value">{{ preview.groupsCreated }}</div>
        </div>
        <div class="stat">
          <div class="stat-title">{{ t('apis.statGroupsMerged') }}</div>
          <div class="stat-value">{{ preview.groupsMerged }}</div>
        </div>
        <div class="stat">
          <div class="stat-title">{{ t('apis.statApis') }}</div>
          <div class="stat-value">{{ preview.apisImported }}</div>
        </div>
        <div class="stat">
          <div class="stat-title">{{ t('apis.statParams') }}</div>
          <div class="stat-value">{{ preview.parametersImported }}</div>
        </div>
      </div>
      <!-- warnings are produced verbatim by the server (paths etc.); never translated; hidden entirely when empty -->
      <div v-if="preview?.warnings?.length" class="alert alert-warning">
        <div>
          <p class="text-sm font-medium">{{ t('apis.warningsTitle', { n: preview.warnings.length }) }}</p>
          <ul class="list-disc list-inside text-xs opacity-80">
            <li v-for="(w, i) in preview.warnings" :key="i">{{ w }}</li>
          </ul>
        </div>
      </div>
    </div>

    <div class="modal-action">
      <template v-if="step === 'select'">
        <button class="btn" :disabled="busy" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn" :disabled="!file || busy" @click="doImport(true)">
          <span v-if="previewing" class="loading loading-spinner loading-sm"></span>{{ t('apis.previewBtn') }}
        </button>
        <button class="btn btn-primary" :disabled="!file || busy" @click="doImport(false)">
          <span v-if="importing" class="loading loading-spinner loading-sm"></span>{{ t('apis.importBtn') }}
        </button>
      </template>
      <template v-else>
        <button class="btn" :disabled="busy" @click="step = 'select'">{{ t('apis.backToSelect') }}</button>
        <button class="btn btn-primary" :disabled="busy" @click="doImport(false)">
          <span v-if="importing" class="loading loading-spinner loading-sm"></span>
          {{ importing ? t('apis.importingLabel') : confirmFailed ? t('apis.retryImport') : t('apis.confirmImport') }}
        </button>
      </template>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
// State machine (§A.6): idle/file-picked --[preview]--> previewing --200--> previewed
// --[confirm]--> importing --200--> done | failed (footer = retry import, file+preview kept)
// [import] on Step 1 submits directly (legacy shortcut); a dryRun failure stays on Step 1
// with the file kept and its echo line red.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import AppModal from '../../ui/AppModal.vue'

const emit = defineEmits<{ imported: [] }>()

const { t } = useI18n()

const dlg = ref(false)
const step = ref<'select' | 'preview'>('select')
const file = ref<File | null>(null)
// Preview payload contract: {format, groupsCreated, groupsMerged, apisImported, parametersImported, warnings[]}
const preview = ref<any>(null)
const previewing = ref(false)
const importing = ref(false)
const detectFailed = ref(false) // dryRun rejected (e.g. unrecognized format) — file echo turns red
const confirmFailed = ref(false) // confirm import rejected — footer switches to retry-import

const busy = computed(() => previewing.value || importing.value)

defineExpose({
  open() {
    file.value = null
    preview.value = null
    detectFailed.value = false
    confirmFailed.value = false
    step.value = 'select'
    dlg.value = true
  },
})

const sizeText = computed(() => {
  const kb = (file.value?.size || 0) / 1024
  return kb >= 1024 ? `${(kb / 1024).toFixed(1)} MB` : `${kb.toFixed(1)} KB`
})

function onFile(e: Event) {
  file.value = (e.target as HTMLInputElement).files?.[0] || null
  preview.value = null
  detectFailed.value = false
  confirmFailed.value = false
}

async function doImport(dryRun: boolean) {
  if (!file.value || busy.value) return
  const fd = new FormData()
  fd.append('file', file.value)
  if (dryRun) fd.append('dryRun', 'true')
  if (dryRun) previewing.value = true
  else importing.value = true
  try {
    const { data } = await api.post('/knot/import', fd)
    if (dryRun) {
      preview.value = data.data
      detectFailed.value = false
      step.value = 'preview'
    } else {
      toast(t('apis.importedToast', { n: data.data.apisImported }), 'success')
      dlg.value = false
      emit('imported')
    }
  } catch (e) {
    toast(errMsg(e), 'error')
    // Recoverable: the file (and on Step 2 the preview) is kept so a retry needs no re-pick
    if (dryRun) detectFailed.value = true
    else if (step.value === 'preview') confirmFailed.value = true
  } finally {
    previewing.value = false
    importing.value = false
  }
}
</script>
