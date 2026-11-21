<template>
  <!-- Preview shell (PRD multiformat spec §8): AppModal wrapper + mime dispatch. The async
       children each land in their own chunk (defineAsyncComponent, CodeViewer convention —
       pdf.js/SheetJS/docx-preview never touch the main bundle); download and close live HERE
       so every format shares one escape hatch (download stays available in the failure states
       too — a broken preview never blocks retrieving the original). -->
  <AppModal :open="open" :title="file?.name || t('fd.prdPreview')" max-w="max-w-4xl" @close="emit('close')">
    <div class="min-h-40">
      <div v-if="loading" class="py-10 text-center">
        <span class="loading loading-spinner loading-md"></span>
      </div>
      <ErrorState v-else-if="error" :error="error" :title="t('fd.prdPreviewLoadFailed')" @retry="load()" />
      <!-- text/* fallback: no dedicated component — decode and show in a plain pre -->
      <pre
        v-else-if="kind === 'text' && text"
        class="text-xs font-mono whitespace-pre bg-base-200 rounded-box p-3 m-0 max-h-[60vh] overflow-auto"
      >{{ text }}</pre>
      <!-- format-specific preview: blob fetch + failure state live inside the child -->
      <component
        :is="child"
        v-else-if="child"
        :key="file!.id"
        :feature-id="featureId"
        :doc="file!"
      />
      <!-- unknown mime: no guess, point at the download button below -->
      <div v-else-if="kind === 'unsupported'" role="note" class="alert alert-info py-3">
        <span class="text-sm">{{ t('fd.prdPreviewUnsupported') }}</span>
      </div>
    </div>
    <div class="modal-action">
      <button class="btn btn-sm" :disabled="downloading" @click="download">
        <span v-if="downloading" class="loading loading-spinner loading-xs"></span>{{ t('fd.prdPreviewDownload') }}
      </button>
      <button class="btn btn-sm" @click="emit('close')">{{ t('fd.close') }}</button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
// PrdFilePreview (PRD multiformat spec §8): dispatcher by mime whitelist (kind.ts single
// source — also the unit-test surface). pdf/docx/xlsx/image map to lazy child components;
// txt/md decode inline (nothing heavier than a <pre> is worth a chunk); anything else shows
// the unsupported hint while the download button keeps working. The download always re-fetches
// with ?download=1 through the authenticated api client (a bare link could not carry the
// Bearer token) and hands the blob to saveBlob.
import { computed, ref, defineAsyncComponent, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppModal from '../AppModal.vue'
import ErrorState from '../ErrorState.vue'
import { getPrdFile } from '../../api/features'
import { saveBlob } from '../download'
import { previewKindFor, type PrdPreviewFile } from './kind'
import { usePrdBlob } from './usePrdBlob'

const props = defineProps<{ open: boolean; file: PrdPreviewFile | null; featureId: number | string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

const kind = computed(() => (props.file ? previewKindFor(props.file.mime) : 'unsupported'))

// Lazy children (spec §8: lazy code-splitting — main-bundle impact stays under the 3KB budget)
const CHILDREN = {
  pdf: defineAsyncComponent(() => import('./PdfPreview.vue')),
  docx: defineAsyncComponent(() => import('./DocxPreview.vue')),
  xlsx: defineAsyncComponent(() => import('./XlsxPreview.vue')),
  image: defineAsyncComponent(() => import('./ImagePreview.vue')),
} as const
const child = computed(() => CHILDREN[kind.value as keyof typeof CHILDREN] || null)

// ---------- text/* fallback (inline — rides the shell's own blob handle) ----------
const text = ref('')
const handle = usePrdBlob({
  featureId: () => props.featureId,
  docId: () => props.file?.id ?? 0,
})
const loading = computed(() => kind.value === 'text' && handle.loading.value)
const error = computed(() => (kind.value === 'text' ? handle.error.value : null))

async function load() {
  text.value = ''
  if (!props.file || kind.value !== 'text') return
  await handle.load()
  if (handle.blob.value) text.value = await handle.blob.value.text()
}

// Re-fetch when the dialog (re)opens with a file, or the file changes underneath it.
watch(
  () => [props.open, props.file?.id],
  ([open]) => {
    if (open) load()
  },
  { immediate: true },
)

// ---------- download (always present: available in every state incl. child failure states) ----------
const downloading = ref(false)
async function download() {
  if (!props.file) return
  downloading.value = true
  try {
    const { data } = await getPrdFile(props.featureId, props.file.id, true)
    saveBlob(data, props.file.name)
  } catch { /* interceptor already toasted the mapped envelope code */ }
  finally { downloading.value = false }
}
</script>
