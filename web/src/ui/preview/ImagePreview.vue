<template>
  <!-- Inline <img> on the blob URL + a self-made lightbox (spec §8 ruling: AppModal + img,
       no external viewer dependency). Click the preview to enlarge; Esc/backdrop close ride
       AppModal's native <dialog> behavior. -->
  <div class="flex flex-col gap-2">
    <div v-if="loading" class="py-10 text-center">
      <span class="loading loading-spinner loading-md"></span>
    </div>
    <ErrorState v-else-if="error" :error="error" :title="t('fd.prdPreviewLoadFailed')" @retry="load()" />
    <div v-else-if="objectUrl" class="flex justify-center">
      <img
        :src="objectUrl"
        :alt="doc.name"
        class="max-h-[60vh] rounded cursor-zoom-in"
        :title="t('fd.prdImageZoomTitle')"
        @click="zoomed = true"
      />
    </div>

    <!-- lightbox: same blob URL, unconstrained width inside the widened modal -->
    <AppModal :open="zoomed" :title="doc.name" max-w="max-w-4xl" @close="zoomed = false">
      <img :src="objectUrl" :alt="doc.name" class="w-full rounded" />
    </AppModal>
  </div>
</template>

<script setup lang="ts">
// ImagePreview (PRD multiformat spec §8): the simplest child — blob → object URL → <img>.
// The object URL lifecycle (revoke on unmount/reload) rides the shared usePrdBlob handle.
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppModal from '../AppModal.vue'
import ErrorState from '../ErrorState.vue'
import { usePrdBlob } from './usePrdBlob'
import type { PrdPreviewFile } from './kind'

const props = defineProps<{ featureId: number | string; doc: PrdPreviewFile }>()
const { t } = useI18n()

const { objectUrl, loading, error, load } = usePrdBlob({ featureId: () => props.featureId, docId: () => props.doc.id })
const zoomed = ref(false)

onMounted(load)
</script>
