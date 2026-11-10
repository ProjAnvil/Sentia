<template>
  <div class="card bg-base-100 shadow-sm">
    <table class="table table-zebra table-sm">
      <thead><tr><th>ID</th><th>时间</th><th>操作人</th><th>动作</th><th>物料类型</th><th>物料 ID</th><th>详情</th></tr></thead>
      <tbody>
        <tr v-for="row in list" :key="row.id">
          <td>{{ row.id }}</td>
          <td class="text-xs whitespace-nowrap">{{ row.ts }}</td>
          <td>{{ row.user_name }}</td>
          <td><code class="text-xs">{{ row.action }}</code></td>
          <td>{{ row.entity_type }}</td>
          <td>{{ row.entity_id }}</td>
          <td class="max-w-md truncate text-xs" :title="row.detail">{{ row.detail }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/http'

const list = ref<any[]>([])
onMounted(async () => {
  const { data } = await api.get('/audit')
  list.value = data
})
</script>
