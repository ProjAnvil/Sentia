<template>
  <!-- pdf.js render via vue-pdf-embed: essential build + shared pdfjs-dist instance, so the
       worker URL set once here is the one getDocument actually reads. -->
  <div class="flex flex-col gap-2">
    <div v-if="loading" class="py-10 text-center">
      <span class="loading loading-spinner loading-md"></span>
    </div>
    <ErrorState v-else-if="err" :error="err" :title="t('fd.prdPreviewLoadFailed')" @retry="resetAndLoad()" />
    <VuePdfEmbed
      v-else-if="objectUrl"
      class="pdf-preview-pages bg-base-200 rounded-box p-2 max-h-[65vh] overflow-auto"
      :source="pdfSource"
      :width="pageWidth"
      @loading-failed="onFail"
    />
  </div>
</template>

<script setup lang="ts">
// PdfPreview (PRD multiformat spec §8): blob → object URL → vue-pdf-embed (pdf.js 6.x).
// - cmaps (CJK hard requirement): pdf.js ships CJK CMaps outside the bundle; postinstall copies
//   node_modules/pdfjs-dist/cmaps to public/cmaps and the source object points cMapUrl there —
//   without it CJK PDFs render blank/tofu.
// - worker: the essential build imports pdfjs-dist as an external, so setting
//   GlobalWorkerOptions.workerSrc (re-exported from the SAME module vue-pdf-embed uses) puts
//   parsing on the real worker instead of pdf.js's main-thread fake-worker fallback; Vite's
//   ?url import emits the hashed worker asset. (vite.config aliases the legacy entry these
//   re-exports point at to the modern build — same module instance either way.)
// - enableScripting: explicitly false (spec red line) — pdf.js 6's runtime reads
//   `params.enableScripting === true` (default off); the api.d.ts type simply lags the
//   implementation, hence the untyped key below.
// - failure: fetch errors and pdf.js load errors both land in the ErrorState (retry re-fetches;
//   the shell's download button is the standing fallback).
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import VuePdfEmbed, { GlobalWorkerOptions } from 'vue-pdf-embed/dist/index.essential.mjs'
import pdfWorkerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url'
import ErrorState from '../ErrorState.vue'
import { usePrdBlob, type PrdBlobHandle } from './usePrdBlob'
import type { PrdPreviewFile } from './kind'

GlobalWorkerOptions.workerSrc = pdfWorkerUrl

const props = defineProps<{ featureId: number | string; doc: PrdPreviewFile }>()
const { t } = useI18n()

const handle: PrdBlobHandle = usePrdBlob({ featureId: () => props.featureId, docId: () => props.doc.id })
const { objectUrl, loading, load } = handle

// DocumentInitParameters forwarded verbatim by vue-pdf-embed's source normalizer.
// enableScripting is pdf.js's doc-script switch (runtime reads `=== true`, i.e. default off;
// the api.d.ts type lagging behind the implementation is why the key is untyped) — passed
// explicitly false per the spec ruling so embedded document JS can never activate.
const pdfSource = computed(() => ({
  url: objectUrl.value,
  cMapUrl: '/cmaps/',
  cMapPacked: true,
  enableScripting: false,
}))

// Fit the modal body (max-w-4xl ≈ 896px minus paddings); the container scrolls long documents.
const pageWidth = 820

// pdf.js-level load failure (corrupt/encrypted file): surface as the same ErrorState shape.
const pdfError = ref<any>(null)
function onFail(e: Error) { pdfError.value = e }
const err = computed(() => handle.error.value || pdfError.value)

// Retry clears the pdf.js-level error too (a re-fetch alone would keep the stale load failure).
async function resetAndLoad() {
  pdfError.value = null
  await load()
}

onMounted(load)
</script>
