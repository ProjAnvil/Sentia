<template>
  <!-- System-requirements (spec docs) page — docs-unification 2026-11-20: a system requirement IS its spec
       document, so this page is the unified docs browser fixed to the spec kind. All table,
       detail-panel, finalize and agent-revision logic lives in views/docs/DocsView.vue. -->
  <DocsView kind="spec" />
</template>

<script setup lang="ts">
import DocsView from './docs/DocsView.vue'
</script>
