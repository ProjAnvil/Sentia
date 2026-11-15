<template>
  <!-- role: "alert" (default, inline data-404s — assertive, announced on insertion) or
       "status" (static route-level pages like /404 where an alert would rudely
       interrupt screen-reader output — batch-1 final review M-6). -->
  <div
    :role="alert === false ? 'status' : 'alert'"
    class="alert alert-warning shadow-sm my-6 mx-auto max-w-xl flex-col items-center gap-2 text-center"
  >
    <span class="font-semibold">⚠ {{ title }}</span>
    <span class="text-sm">{{ desc }}</span>
    <router-link v-if="backTo" :to="backTo.to" class="btn btn-sm mt-1">{{ backTo.text }}</router-link>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  title: string
  desc: string
  backTo?: { text: string; to: string }
  alert?: boolean
}>()
</script>
