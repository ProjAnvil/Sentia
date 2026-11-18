<template>
  <!-- Right slide-over sub-page (2026-11-18 ruling): design-management details render
       here instead of modals — a wide panel docked right, collapsed via the » button
       in its top-right corner. Teleported to body; pages keep their own layout. -->
  <Teleport to="body">
    <Transition name="detail-panel">
      <div
        v-if="open"
        class="fixed inset-y-0 right-0 z-40 w-full max-w-3xl bg-base-100 shadow-2xl border-l border-base-200 flex flex-col"
        data-testid="detail-panel"
      >
        <div class="flex items-center gap-2 px-4 py-3 border-b border-base-200 flex-wrap">
          <h3 class="font-semibold text-sm flex-1 min-w-0 truncate">{{ title }}</h3>
          <button
            class="btn btn-xs btn-ghost"
            :aria-label="t('common.collapseDetail')"
            :title="t('common.collapseDetail')"
            data-testid="detail-panel-close"
            @click="emit('close')"
          ><Icon name="chevron-right" :size="16" /></button>
        </div>
        <div class="flex-1 overflow-y-auto p-4 text-sm" data-testid="detail-panel-body">
          <slot />
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from './Icon.vue'

const { t } = useI18n()

const props = defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: [] }>()

// Esc collapses too (keyboard parity with the » button)
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
watch(
  () => props.open,
  (open) => {
    if (open) document.addEventListener('keydown', onKey)
    else document.removeEventListener('keydown', onKey)
  },
  { immediate: true },
)
onBeforeUnmount(() => document.removeEventListener('keydown', onKey))
</script>

<style scoped>
.detail-panel-enter-active,
.detail-panel-leave-active {
  transition: transform 0.2s ease, opacity 0.2s ease;
}
.detail-panel-enter-from,
.detail-panel-leave-to {
  transform: translateX(24px);
  opacity: 0;
}
</style>
