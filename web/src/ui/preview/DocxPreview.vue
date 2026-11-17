<template>
  <!-- docx-preview renders real DOM (never v-html strings): renderAsync mounts into the
       container refs below. The isolation wrapper (spec §8) is a ShadowRoot — docx-preview
       injects its <style> element into the style host, and a plain (non-shadow) container
       would let those rules leak document-wide; inside the shadow tree they are scoped both
       ways (docx styles stay in, daisyUI/tailwind stay out). -->
  <div class="flex flex-col gap-2">
    <div v-if="loading" class="py-10 text-center">
      <span class="loading loading-spinner loading-md"></span>
    </div>
    <ErrorState v-else-if="err" :error="err" :title="t('fd.prdPreviewLoadFailed')" @retry="resetAndLoad()" />
    <!-- scoped wrapper: every render creates a fresh inner div + shadow root (attachShadow
         twice on one element throws), so re-renders replace the child wholesale -->
    <div
      v-show="!loading && !err"
      ref="host"
      class="docx-preview-scope max-h-[65vh] overflow-auto bg-base-200 rounded-box p-2"
    ></div>
  </div>
</template>

<script setup lang="ts">
// DocxPreview (PRD multiformat spec §8): docx-preview renderAsync(blob, bodyContainer,
// styleContainer). Blob arrives via the shared usePrdBlob handle; each render builds a new
// shadow tree (style host first, body host second) so a retry after failure starts clean.
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { renderAsync } from 'docx-preview'
import ErrorState from '../ErrorState.vue'
import { usePrdBlob } from './usePrdBlob'
import type { PrdPreviewFile } from './kind'

const props = defineProps<{ featureId: number | string; doc: PrdPreviewFile }>()
const { t } = useI18n()

const host = ref<HTMLDivElement>()
const handle = usePrdBlob({ featureId: () => props.featureId, docId: () => props.doc.id })
const { blob, loading, load } = handle

// renderAsync failure (corrupt docx / unsupported zip): same ErrorState shape as fetch errors
const renderError = ref<any>(null)
const err = computed(() => handle.error.value || renderError.value)

async function render() {
  if (!blob.value || !host.value) return
  const wrap = document.createElement('div')
  const styleContainer = document.createElement('div')
  const bodyContainer = document.createElement('div')
  wrap.append(styleContainer, bodyContainer)
  // reset + remount: replacing the child gives every render a pristine shadow root
  host.value.replaceChildren(wrap)
  wrap.attachShadow({ mode: 'open' }).append(styleContainer, bodyContainer)
  await renderAsync(blob.value, bodyContainer, styleContainer)
}

async function resetAndLoad() {
  renderError.value = null
  await load()
  try {
    await render()
  } catch (e) {
    renderError.value = e
  }
}

onMounted(resetAndLoad)
</script>
