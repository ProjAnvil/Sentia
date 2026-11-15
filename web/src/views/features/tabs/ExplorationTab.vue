<script setup lang="ts">
// Exploration tab (batch3 task E step 4): read-only view of the B3 exploration
// artifact — inject-based tab (FeatureDetailKey); artifacts rides the ctx and an
// empty artifact falls back to fd.none. The shell keeps the v-else-if chain slot.
import { inject } from 'vue'
import { useI18n } from 'vue-i18n'
import { FeatureDetailKey } from '../useFeatureDetail'

const { t } = useI18n()
const { artifacts } = inject(FeatureDetailKey)!
</script>

<template>
  <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ artifacts.exploration || t('fd.none') }}</pre>
</template>
