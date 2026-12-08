<template>
  <span class="inline-flex items-center align-middle whitespace-nowrap">
    <span class="badge badge-sm" :class="STATUS_BADGE_CLASS[normalized]">{{ t(STATUS_LABEL_KEY[normalized]) }}</span>
    <span v-if="source === 'ai'" class="badge badge-outline badge-sm ml-1">{{ t('designs.aiGenerated') }}</span>
  </span>
</template>

<script setup lang="ts">
// Shared status badge for all four design kinds. The registry stores the five-state enum; legacy
// rows carry "draft"/"confirmed" and are normalized here so list and detail agree. One inline-flex
// wrapper keeps both badges on one line when the label grows from draft to human-confirmed.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { normalizeDesignStatus, STATUS_BADGE_CLASS, STATUS_LABEL_KEY } from './status'

const props = defineProps<{ status: string; source?: string }>()
const normalized = computed(() => normalizeDesignStatus(props.status))
const { t } = useI18n()
</script>
