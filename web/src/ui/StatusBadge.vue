<template>
  <!-- Status badge shell (componentized cleanup 2026-11-20): the badge + size + labels.ts
       class/name trio that ~20 list rows / detail headers rendered inline. The caller keeps
       owning the vocabulary — name comes from the labels.ts *Name() twin (locale-aware t()
       inside), cls from the matching *BadgeClass() — so no display mapping moves into here;
       extra utility classes (shrink-0 …) and attrs (:title) ride Vue attr fallthrough. -->
  <span class="badge" :class="[sizeClass, cls]">{{ name }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    /** Display text, already resolved via a labels.ts *Name() function. */
    name: string
    /** Badge classes from the labels.ts *BadgeClass() twin (badge-soft default matches every map's fallback). */
    cls?: string
    /** daisyUI badge size; md renders the bare `badge` shell (no extra class). */
    size?: 'xs' | 'sm' | 'md'
  }>(),
  { cls: 'badge-soft', size: 'md' },
)

const sizeClass = computed(() => (props.size === 'md' ? undefined : `badge-${props.size}`))
</script>
