<template>
  <!-- Toolbar (structure frozen for e2e): search join (join self-hosted, only moved) +
       entry buttons — create API / import / create group as peers, export de-emphasized last. -->
  <div class="flex gap-2 mb-3 flex-wrap items-center">
    <div class="join">
      <input v-model.trim="keyword" class="input input-bordered input-sm join-item w-64" :placeholder="t('apis.searchPh')" />
      <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item"><span class="loading loading-spinner loading-xs"></span></span>
    </div>
    <button class="btn btn-primary btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="$emit('create-api')"><Icon name="plus" :size="16" />{{ t('apis.createApi') }}</button>
    <button class="btn btn-outline btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="$emit('import')"><Icon name="upload" :size="16" />{{ t('apis.importBtn') }}</button>
    <button class="btn btn-outline btn-sm" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="$emit('create-group')"><Icon name="folder-plus" :size="16" />{{ t('apis.createGroup') }}</button>
    <button class="btn btn-ghost btn-sm" :disabled="exportDisabled" @click="$emit('export')">{{ t('apis.exportBtn') }}</button>
  </div>
</template>

<script setup lang="ts">
// No local business logic: keyword is a plain model passthrough, buttons only emit.
import { useI18n } from 'vue-i18n'
import Icon from '../../ui/Icon.vue'

const keyword = defineModel<string>('keyword', { required: true })

defineProps<{
  canWrite: boolean
  deniedText: string
  searching: boolean
  exportDisabled: boolean
}>()

defineEmits<{
  'create-api': []
  'create-group': []
  import: []
  export: []
}>()

const { t } = useI18n()
</script>
