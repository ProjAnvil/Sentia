<script lang="ts">
// Module scope: warn about each unknown icon name at most once per session.
const warnedNames = new Set<string>()
</script>

<script setup lang="ts">
import { computed } from 'vue'
import { getIconBody } from './icons'

/**
 * Inline lucide-style icon (zero dependency). Decorative by default — the
 * consumer provides the accessible label/name next to it (or hides it fully),
 * hence aria-hidden="true". Color follows `currentColor`.
 */
const props = withDefaults(
  defineProps<{
    /** Icon registry key; unknown names fall back to a placeholder circle (dev: console.warn). */
    name: string
    /** Rendered width/height in px. */
    size?: number
    /** Stroke width (lucide default 2). */
    strokeWidth?: number
  }>(),
  { size: 18, strokeWidth: 2 },
)

// Unknown-name fallback: empty circle placeholder inside the 24×24 grid.
const FALLBACK_BODY = '<circle cx="12" cy="12" r="9" />'

const body = computed(() => {
  const inner = getIconBody(props.name)
  if (inner === undefined) {
    if (import.meta.env.DEV && !warnedNames.has(props.name)) {
      warnedNames.add(props.name)
      console.warn(`[Icon] unknown icon name: "${props.name}"`)
    }
    return FALLBACK_BODY
  }
  return inner
})
</script>

<template>
  <!-- Presentation attrs live on the root; registry bodies carry geometry only. -->
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    :stroke-width="strokeWidth"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    v-html="body"
  />
</template>
