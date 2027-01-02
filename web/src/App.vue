<template>
  <router-view />
  <FeedbackHost />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import FeedbackHost from './ui/FeedbackHost.vue'

// Mobile card rows need a field name for every cell. Copy the header text of each
// .table-card-rows table onto its tds as a presentational data-label attribute.
// The tables come from many views and slots, so one observer covers all of them;
// attribute-only writes never change behavior or data.
function syncCardRowLabels() {
  for (const table of document.querySelectorAll<HTMLTableElement>('.table-card-rows table')) {
    const labels = [...(table.tHead?.rows[0]?.cells ?? [])].map(c => c.textContent?.trim() || '')
    for (const tr of table.tBodies[0]?.rows ?? []) {
      if (tr.cells.length === 1 && tr.cells[0].hasAttribute('colspan')) continue
      ;[...tr.cells].forEach((td, i) => {
        if (labels[i] && td.getAttribute('data-label') !== labels[i]) td.setAttribute('data-label', labels[i])
      })
    }
  }
}

let observer: MutationObserver | null = null
onMounted(() => {
  syncCardRowLabels()
  observer = new MutationObserver(syncCardRowLabels)
  observer.observe(document.getElementById('app')!, { childList: true, subtree: true })
})
onBeforeUnmount(() => observer?.disconnect())
</script>
