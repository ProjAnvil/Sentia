<!-- BulkActionBar — the single place where actions that consume a selection live.
     Rows carry no write buttons. The bar is a labelled `role="region"` with a
     polite live count, so a screen reader hears "2 selected" when a checkbox is
     ticked. Focus is NOT stolen from the checkbox: the count is announced by the
     live region, which keeps Shift+click range selection usable.

     Actions are supplied by the page through the default slot, so each page keeps
     its own permission gates and copy. Pass `busy`/`done`/`total` to show serial
     progress; the `status` slot can override the progress line. -->
<template>
  <div
    v-if="count > 0"
    class="flex flex-wrap items-center gap-2 mb-3 rounded-box border border-primary/30 bg-primary/5 px-3 py-2"
    role="region"
    :aria-label="regionLabelValue"
    data-testid="bulk-action-bar"
  >
    <span class="badge badge-primary badge-sm" aria-live="polite" aria-atomic="true">{{ selectedText }}</span>
    <button class="btn btn-ghost btn-xs" @click="$emit('clear')">{{ clearText }}</button>
    <span class="text-xs text-base-content/50 hidden sm:inline">{{ scopeText }}</span>
    <span class="text-xs text-base-content/40 hidden md:inline">{{ escapeText }}</span>
    <slot name="hint"></slot>
    <span v-if="busy" class="text-xs text-base-content/60" role="status">
      <slot name="status">{{ progressText }}</slot>
    </span>
    <div class="ml-auto flex items-center gap-2"><slot /></div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = withDefaults(
  defineProps<{
    count: number
    /** Optional overrides keep page-specific dictionaries intact (e.g. repo.*).
     *  Named `regionLabel`, not `ariaLabel`: vue-tsc treats `aria-label` as a native
     *  attribute and will not map it to a declared camelCase prop. */
    regionLabel?: string
    selectedText?: string
    clearText?: string
    scopeText?: string
    escapeText?: string
    busy?: boolean
    done?: number
    total?: number
    progressText?: string
  }>(),
  { busy: false, done: 0, total: 0 },
)

defineEmits<{ clear: [] }>()
const { t } = useI18n()

const regionLabelValue = computed(() => props.regionLabel ?? t('bulk.aria'))
const selectedText = computed(() => props.selectedText ?? t('bulk.selectedN', { n: props.count }))
const clearText = computed(() => props.clearText ?? t('bulk.clear'))
const scopeText = computed(() => props.scopeText ?? t('bulk.scopeHint'))
const escapeText = computed(() => props.escapeText ?? t('bulk.escapeHint'))
const progressText = computed(
  () => props.progressText ?? t('bulk.progress', { done: props.done, total: props.total }),
)
</script>
