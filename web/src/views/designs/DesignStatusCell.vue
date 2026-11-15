<template>
  <span v-if="status === 'draft'" class="badge badge-warning badge-sm">{{ t('designs.draft') }}</span>
  <span v-else class="badge badge-success badge-sm">{{ t('designs.confirmed') }}</span>
  <span v-if="source === 'ai'" class="badge badge-outline badge-sm ml-1">{{ t('designs.aiGenerated') }}</span>
</template>

<script setup lang="ts">
// DesignStatusCell — the draft/confirmed status badge pair (+ optional AI-source badge)
// shared by DatabaseDesigns and EnumDesigns (batch3 task D). Extracted byte-identical
// from the two pages' former inline <td> markup: multi-root fragment, so the spans land
// directly inside the page's <td> with no wrapper element.
import { useI18n } from 'vue-i18n'

defineProps<{ status: string; source?: string }>()

const { t } = useI18n()
</script>
