<template>
  <!-- Compact file-type icon: folder (open/closed) or a colored document with a short extension
       label. Decorative — the file name next to it carries the accessible text. -->
  <svg
    :width="size" :height="size" viewBox="0 0 24 24"
    fill="none" aria-hidden="true" class="shrink-0"
  >
    <template v-if="dir">
      <path
        d="M3 7.5a2 2 0 0 1 2-2h3.6l2 2H19a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"
        :fill="FOLDER_COLOR" fill-opacity="0.18" :stroke="FOLDER_COLOR" stroke-width="1.6"
        stroke-linejoin="round"
      />
      <path
        v-if="open" d="M3.6 10.5h16.8l-1.7 8.2a1 1 0 0 1-1 .8H6.3a1 1 0 0 1-1-.8z"
        :fill="FOLDER_COLOR" fill-opacity="0.18" :stroke="FOLDER_COLOR" stroke-width="1.4"
        stroke-linejoin="round"
      />
    </template>
    <template v-else>
      <path
        d="M6.5 2.5h7.5l4.5 4.5V20.5a1 1 0 0 1-1 1h-11a1 1 0 0 1-1-1V3.5a1 1 0 0 1 1-1z"
        :fill="kind.color" fill-opacity="0.14" :stroke="kind.color" stroke-width="1.5"
        stroke-linejoin="round"
      />
      <path d="M14 2.8V7h4.3" fill="none" :stroke="kind.color" stroke-width="1.5" stroke-linejoin="round" />
      <text
        x="11.8" y="17.6" text-anchor="middle" :fill="kind.color"
        font-size="7" font-weight="700" font-family="ui-monospace, SFMono-Regular, monospace"
      >{{ kind.label }}</text>
    </template>
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { fileKindOf, FOLDER_COLOR } from './fileTypes'

const props = withDefaults(defineProps<{
  /** Repo-relative path — the extension (or well-known filename) decides the icon. */
  path: string
  dir?: boolean
  /** Folder expanded state (renders the open-folder shape). */
  open?: boolean
  size?: number
}>(), { dir: false, open: false, size: 16 })

const kind = computed(() => fileKindOf(props.path))
</script>
