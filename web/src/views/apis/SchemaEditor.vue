<template>
  <!-- P0 (apis-redesign §A.3): the request/response JSON Schema dual textarea, moved verbatim
       from APIs.vue (field-level validation classes/ids are e2e anchors). P1 will add a
       tree/JSON tabbed mode on top without changing the JSON contract. -->
  <fieldset class="fieldset">
    <legend class="fieldset-legend">{{ t('apis.reqLegend') }}</legend>
    <textarea
      v-model="req"
      class="textarea textarea-bordered w-full font-mono text-xs"
      :class="{ 'textarea-error': reqError }"
      rows="4"
      :aria-invalid="!!reqError"
      :aria-describedby="reqError ? 'err-reqSchema' : undefined"
      :placeholder="t('apis.reqPh')"
    ></textarea>
    <p v-if="reqError" id="err-reqSchema" class="text-xs text-error mt-1" role="alert">{{ t('apis.errReqSchema') }}</p>
  </fieldset>
  <fieldset class="fieldset">
    <legend class="fieldset-legend">{{ t('apis.respLegend') }}</legend>
    <textarea
      v-model="resp"
      class="textarea textarea-bordered w-full font-mono text-xs"
      :class="{ 'textarea-error': respError }"
      rows="4"
      :aria-invalid="!!respError"
      :aria-describedby="respError ? 'err-respSchema' : undefined"
      placeholder='{"type":"object","properties":{"ok":{"type":"boolean"}}}'
    ></textarea>
    <p v-if="respError" id="err-respSchema" class="text-xs text-error mt-1" role="alert">{{ t('apis.errRespSchema') }}</p>
  </fieldset>
  <p class="text-xs text-base-content/40">{{ t('apis.schemaHint') }}</p>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const req = defineModel<string>('req', { required: true })
const resp = defineModel<string>('resp', { required: true })

defineProps<{ reqError?: string; respError?: string }>()

const { t } = useI18n()
</script>
