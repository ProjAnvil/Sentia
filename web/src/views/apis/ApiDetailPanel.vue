<template>
  <!-- API detail (2026-11-18 rework): right slide-over sub-page (DetailPanel). The body is
       ApiDetailContent so the full design detail page can render the very same content inline. -->
  <DetailPanel :open="open" :title="detail?.name || t('apis.detailTitle')" @close="$emit('close')">
    <ApiDetailContent v-if="open" :api-id="apiId" :detail="detail" :loading="loading" />
  </DetailPanel>
</template>

<script setup lang="ts">
// Owns the detail fetch (GET /knot/apis/:id returns the flat parameter rows) because the panel
// title needs the API name; trees/sample JSON/highlighting live in ApiDetailContent.
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../../api/http'
import type { ParamRow } from '../../ui/knotSchema'
import DetailPanel from '../../ui/DetailPanel.vue'
import ApiDetailContent from './ApiDetailContent.vue'

const { t } = useI18n()

const props = defineProps<{ open: boolean; apiId: number | null }>()
defineEmits<{ close: [] }>()

interface DetailRow {
  id: number
  name: string
  endpoint: string
  method: string
  type: string
  note: string | null
  parameters?: ParamRow[]
}

const loading = ref(false)
const detail = ref<DetailRow | null>(null)

watch(
  () => [props.open, props.apiId] as const,
  async ([open, id]) => {
    if (!open || !id) return
    loading.value = true
    detail.value = null
    try {
      const { data } = await api.get(`/knot/apis/${id}`, { _silent: true })
      detail.value = data?.data || data || null
    } catch {
      detail.value = null
    } finally {
      loading.value = false
    }
  },
  { immediate: true },
)
</script>
