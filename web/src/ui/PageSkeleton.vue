<template>
  <div role="status" aria-live="polite" :aria-label="t('common.loading')">
    <!-- cards: mirrors the Dashboard stat-card grid -->
    <div v-if="variant === 'cards'" class="grid grid-cols-12 gap-3">
      <div v-for="i in count" :key="i" class="stat rounded-lg bg-base-100 shadow-sm col-span-12 sm:col-span-6 lg:col-span-3 xl:col-span-2 p-4">
        <div class="skeleton h-3 w-16"></div>
        <div class="skeleton h-8 w-12"></div>
      </div>
    </div>

    <!-- detail: title row + body blocks -->
    <div v-else-if="variant === 'detail'" class="flex flex-col gap-4">
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 gap-3">
          <div class="skeleton h-6 w-64"></div>
          <div class="flex gap-2">
            <div class="skeleton h-4 w-16"></div>
            <div class="skeleton h-4 w-16"></div>
            <div class="skeleton h-4 w-12"></div>
          </div>
          <div class="skeleton h-32 w-full"></div>
        </div>
      </div>
    </div>

    <!-- table: table-structure placeholder (5 columns per row) -->
    <div v-else class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead>
          <tr>
            <th v-for="i in 5" :key="i"><div class="skeleton h-3 w-12"></div></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="i in count" :key="i">
            <td v-for="j in 5" :key="j"><div class="skeleton h-4 w-full"></div></td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{
  variant: 'cards' | 'table' | 'detail'
  count?: number
}>()

const count = computed(() => props.count ?? (props.variant === 'table' ? 6 : 8))
</script>
