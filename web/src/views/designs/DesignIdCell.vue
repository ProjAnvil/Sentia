<template>
  <span v-if="!designId" class="text-xs text-base-content/40 font-mono">—</span>
  <span v-else class="font-mono text-xs text-base-content/70" data-testid="design-id-cell">{{ designId }}</span>
</template>

<script setup lang="ts">
// Shared design-identity cell for the four list pages. The DS key is issued by
// app_design_registry. The row itself is the navigation target (see useDesignRowNav),
// so this cell is deliberately plain text: no dedicated detail button or link.
// Multi-root fragment: the cell lands directly in the page's <td>.
defineProps<{ designId?: string }>()
</script>
