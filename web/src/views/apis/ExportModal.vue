<template>
  <!-- Export (scope radio + format select + blob download) — verbatim move from APIs.vue. -->
  <AppModal :open="dlg" :title="t('apis.exportTitle')" @close="dlg = false">
    <div class="space-y-3">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('apis.scopeLegend') }}</legend>
        <div class="flex flex-col gap-1">
          <label class="label cursor-pointer justify-start gap-2">
            <input v-model="exportScope" type="radio" value="group" class="radio radio-sm" />
            <span class="label-text">{{ t('apis.exportGroupScope', { n: apis.length }) }}</span>
          </label>
          <label class="label cursor-pointer justify-start gap-2" :class="{ 'opacity-50': !checkedIds.length }">
            <input v-model="exportScope" type="radio" value="selected" class="radio radio-sm" :disabled="!checkedIds.length" />
            <span class="label-text">{{ t('apis.exportSelectedScope', { n: checkedIds.length }) }}</span>
          </label>
        </div>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('apis.formatLegend') }}</legend>
        <select v-model="exportFormat" class="select select-bordered w-full">
          <option value="openapi">OpenAPI 3.0</option>
          <option value="html">{{ t('apis.exportHtml') }}</option>
          <option value="postman">Postman Collection</option>
          <option value="json">{{ t('apis.exportKnot') }}</option>
        </select>
      </fieldset>
    </div>
    <div class="modal-action">
      <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="!exportIds.length" @click="doExport">{{ t('apis.downloadBtn') }}</button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
// Download orchestration: POST /knot/export (blob) → filename from content-disposition,
// falling back to knot-export.<ext>. Blob error bodies are parsed for the coded message.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import AppModal from '../../ui/AppModal.vue'
import type { ApiItem } from './types'

const props = defineProps<{ apis: ApiItem[]; checkedIds: number[] }>()

const { t } = useI18n()

const dlg = ref(false)
const exportScope = ref<'group' | 'selected'>('group')
const exportFormat = ref('openapi')
const exportIds = computed(() => (exportScope.value === 'selected' ? props.checkedIds : props.apis.map((a) => a.id)))

defineExpose({
  open() {
    exportScope.value = props.checkedIds.length ? 'selected' : 'group'
    dlg.value = true
  },
})

async function doExport() {
  try {
    const { data, headers } = await api.post('/knot/export', { apiIds: exportIds.value, format: exportFormat.value }, { responseType: 'blob' })
    const m = /filename="?([^";]+)"?/.exec(headers['content-disposition'] || '')
    const blob = data instanceof Blob ? data : new Blob([data])
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = m?.[1] || `knot-export.${exportFormat.value === 'html' ? 'html' : 'json'}`
    a.click()
    URL.revokeObjectURL(a.href)
    dlg.value = false
  } catch (e) {
    let msg = errMsg(e)
    if (e?.response?.data instanceof Blob) {
      try { msg = JSON.parse(await e.response.data.text()).error || msg } catch { /* keep default */ }
    }
    toast(msg, 'error')
  }
}
</script>
