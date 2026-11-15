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
// alert defaults to true: without the explicit default, Vue's Boolean-prop casting makes an
// ABSENT alert prop false, silently flipping every inline data-404 to role=status (broke the
// defect deep-link e2e; only the static route-level 404 opts out with :alert="false").
withDefaults(
  defineProps<{
    title: string
    desc: string
    backTo?: { text: string; to: string }
    alert?: boolean
  }>(),
  { alert: true },
)
</script>
