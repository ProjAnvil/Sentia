<template>
  <!-- Mono key/version chip (componentized cleanup 2026-11-20): the badge-ghost + font-mono
       shell reused by entity keys (DEF-42), versions (v3) and template-variable chips across
       list rows, breadcrumbs and detail headers. Slot carries the raw text (t() stays at the
       call site where needed); extra utility classes (mr-1 / align-middle / ml-2) ride attr
       fallthrough. Interactive variants (copy/jump buttons) are intentionally NOT migrated —
       they keep their own <button> markup. -->
  <span class="badge badge-ghost font-mono" :class="sizeClass"><slot></slot></span>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    /** daisyUI badge size; sm is the dominant shell across the migrated sites. */
    size?: 'xs' | 'sm' | 'md'
  }>(),
  { size: 'sm' },
)

const sizeClass = computed(() => (props.size === 'md' ? undefined : `badge-${props.size}`))
</script>
