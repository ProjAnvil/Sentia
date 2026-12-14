<template>
  <DetailPanel :open="open" :title="row?.title || t('tc.detailTitle')" @close="emit('close')">
    <TestCaseDetailBody v-if="row" :row="row" @edit="emit('edit', $event)" />
  </DetailPanel>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { TestCaseRow } from '../api/testCases'
import DetailPanel from '../ui/DetailPanel.vue'
import TestCaseDetailBody from './TestCaseDetailBody.vue'

const { t } = useI18n()
defineProps<{ open: boolean; row: TestCaseRow | null }>()
const emit = defineEmits<{ close: []; edit: [row: TestCaseRow] }>()
</script>
