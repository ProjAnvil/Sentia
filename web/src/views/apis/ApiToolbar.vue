<template>
  <!-- Toolbar: search join + microservice filter (2026-11-18: repos filter the groups,
       grouping itself stays functional) + entry buttons — create API / import / create
       group as peers, bulk delete (multi-select) and export de-emphasized last. -->
  <div class="flex gap-2 mb-3 flex-wrap items-center">
    <div class="join">
      <input v-model.trim="keyword" class="input input-bordered input-sm join-item w-64" :placeholder="t('apis.searchPh')" />
      <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item"><span class="loading loading-spinner loading-xs"></span></span>
    </div>
    <select
      v-model.number="repoFilter"
      class="select select-bordered select-sm w-44"
      :aria-label="t('apis.repoFilterAria')"
      data-testid="apis-repo-filter"
    >
      <option :value="0">{{ t('apis.repoFilterAll') }}</option>
      <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
    </select>
    <DeniedButton class="btn btn-primary btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="$emit('create-api')"><Icon name="plus" :size="16" />{{ t('apis.createApi') }}</DeniedButton>
    <DeniedButton class="btn btn-outline btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="$emit('import')"><Icon name="upload" :size="16" />{{ t('apis.importBtn') }}</DeniedButton>
    <DeniedButton class="btn btn-outline btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="$emit('create-group')"><Icon name="folder-plus" :size="16" />{{ t('apis.createGroup') }}</DeniedButton>
    <DeniedButton
      class="btn btn-outline btn-sm text-error"
      :denied="!canWrite"
      :denied-reason="deniedText"
      :disabled="!checkedCount || bulkBusy"
      :title="canWrite ? t('apis.bulkDeleteTitle', { n: checkedCount }) : deniedText"
      data-testid="apis-bulk-delete"
      @click="$emit('bulk-delete')"
    ><span v-if="bulkBusy" class="loading loading-spinner loading-xs"></span>{{ t('apis.bulkDelete', { n: checkedCount }) }}</DeniedButton>
    <button class="btn btn-ghost btn-sm" :disabled="exportDisabled" @click="$emit('export')">{{ t('apis.exportBtn') }}</button>
  </div>
</template>

<script setup lang="ts">
// No local business logic: keyword/repoFilter are plain model passthroughs, buttons only emit.
import { useI18n } from 'vue-i18n'
import Icon from '../../ui/Icon.vue'
import DeniedButton from '../../ui/DeniedButton.vue'
import type { RepoItem } from './types'

const keyword = defineModel<string>('keyword', { required: true })
const repoFilter = defineModel<number>('repoFilter', { required: true })

defineProps<{
  repos: RepoItem[]
  canWrite: boolean
  deniedText: string
  searching: boolean
  exportDisabled: boolean
  checkedCount: number
  bulkBusy: boolean
}>()

defineEmits<{
  'create-api': []
  'create-group': []
  import: []
  export: []
  'bulk-delete': []
}>()

const { t } = useI18n()
</script>
