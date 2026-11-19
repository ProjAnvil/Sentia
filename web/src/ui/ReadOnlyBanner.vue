<script setup lang="ts">
// ReadOnlyBanner: page-level read-only notice (2026-11-19 read-only visibility ruling). Renders
// when the viewer holds no write permission on the page's surfaces (parent passes a computed
// boolean); dismissal is per-mount state only (route change resets it, nothing persisted).
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from './Icon.vue'

defineProps<{ visible: boolean }>()
const dismissed = ref(false)
const { t } = useI18n()
</script>

<template>
  <div v-if="visible && !dismissed" role="status" class="alert alert-info alert-soft py-2 px-3 text-sm mb-4" data-testid="readonly-banner">
    <Icon name="lock" :size="16" />
    <span class="flex-1">{{ t('common.readonlyBanner') }}</span>
    <button class="btn btn-ghost btn-xs btn-square" :aria-label="t('common.close')" @click="dismissed = true">
      <Icon name="x" :size="14" />
    </button>
  </div>
</template>
