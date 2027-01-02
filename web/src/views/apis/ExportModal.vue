<template>
  <!-- Export (2026-11-18: microservice scope dropdown first, then group/checked refinement
       + format select + blob download). -->
  <AppModal :open="dlg" :title="t('apis.exportTitle')" @close="dlg = false">
    <div class="flex flex-col gap-3">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('apis.exportRepoLegend') }}</legend>
        <select v-model.number="repoScope" class="select select-bordered w-full" data-testid="apis-export-repo">
          <option :value="0">{{ t('apis.repoFilterAll') }}</option>
          <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
        <p class="text-xs text-base-content/50 mt-1">{{ t('apis.exportRepoHint', { n: exportIds.length }) }}</p>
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
// The microservice scope narrows the candidate set first (repo-groups attachment),
// then the radio refines: all in scope vs the checked subset in scope.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import AppModal from '../../ui/AppModal.vue'
import type { ApiItem, RepoGroupLink, RepoItem } from './types'

const props = defineProps<{
  /** every group with its apis (the microservice scope decides what exports) */
  groups: { id: number; apis: ApiItem[] }[]
  repos: RepoItem[]
  repoLinks: RepoGroupLink[]
}>()

const { t } = useI18n()

const dlg = ref(false)
const exportFormat = ref('openapi')
const repoScope = ref(0)

// The export set is exactly the microservice scope: groups attached to the selected
// repo (0 = all groups), every API inside those groups. No second scope selector.
const exportIds = computed(() => {
  const groups = repoScope.value
    ? props.groups.filter((g) => props.repoLinks.some((l) => l.repo_id === repoScope.value && l.group_id === g.id))
    : props.groups
  return groups.flatMap((g) => g.apis.map((a) => a.id))
})

defineExpose({
  open() {
    repoScope.value = 0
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
