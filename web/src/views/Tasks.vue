<template>
  <!-- Tasks (plan docs) page — docs-unification 2026-11-20: tasks are the plan documents of
       system requirements (one row per system requirement that HAS plan versions). Shares the
       unified docs browser with the spec page; all logic lives in views/docs/DocsView.vue. -->
  <DocsView kind="plan" />
</template>

<script setup lang="ts">
import DocsView from './docs/DocsView.vue'
</script>
