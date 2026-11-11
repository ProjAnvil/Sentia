<template>
  <div
    role="alert"
    class="alert alert-error shadow-sm my-6 mx-auto max-w-xl flex-col items-center gap-2 text-center"
    :data-code="error?.code || error?.response?.data?.code"
  >
    <span class="font-semibold">{{ title }}</span>
    <span class="text-sm">{{ errMsg(error) }}。请检查网络连接后重试。</span>
    <div class="flex gap-2 mt-1">
      <slot name="action">
        <button class="btn btn-sm btn-outline" @click="$emit('retry')">重试</button>
      </slot>
    </div>
  </div>
</template>

<script setup lang="ts">
import { errMsg } from '../api/http'

withDefaults(defineProps<{ error: any; title?: string }>(), { title: '加载失败' })
defineEmits<{ retry: [] }>()
</script>
