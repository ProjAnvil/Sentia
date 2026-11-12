<template>
  <div
    role="alert"
    class="alert alert-error shadow-sm my-6 mx-auto max-w-xl flex-col items-center gap-2 text-center"
    :data-code="error?.code || error?.response?.data?.code"
  >
    <span class="font-semibold">{{ title ?? t('errstate.title') }}</span>
    <span class="text-sm">{{ t('errstate.hint', { msg: errMsg(error) }) }}</span>
    <div class="flex gap-2 mt-1">
      <slot name="action">
        <button class="btn btn-sm btn-outline" @click="$emit('retry')">{{ t('errstate.retry') }}</button>
      </slot>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { errMsg } from '../api/http'

const { t } = useI18n()

// no title default: the template falls back to t('errstate.title') so a locale switch stays live
defineProps<{ error: any; title?: string }>()
defineEmits<{ retry: [] }>()
</script>
