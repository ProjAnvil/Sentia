<template>
  <div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>版本</th><th>功能</th><th>状态</th><th>CI Webhook</th><th>创建时间</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td class="font-mono">{{ row.version }}</td>
            <td>{{ row.feature_title }}</td>
            <td><span class="badge badge-sm" :class="row.status === 'archived' ? 'badge-success' : 'badge-ghost'">{{ row.status }}</span></td>
            <td class="max-w-48 truncate text-xs" :title="row.webhook_status">{{ row.webhook_status }}</td>
            <td class="text-xs">{{ row.created_at }}</td>
            <td class="text-right whitespace-nowrap">
              <button class="btn btn-xs btn-ghost" @click="preview(row)">查看</button>
              <button v-if="row.status === 'draft'" class="btn btn-xs btn-ghost text-primary" @click="archive(row)">归档</button>
              <button class="btn btn-xs btn-ghost" @click="resend(row)">重发 Webhook</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box max-w-2xl">
        <h3 class="font-bold text-lg mb-3">{{ current?.version }}</h3>
        <h4 class="font-medium text-sm mt-1">Release Note</h4>
        <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 mt-1 max-h-56 overflow-auto">{{ current?.release_note }}</pre>
        <h4 class="font-medium text-sm mt-3">回滚说明</h4>
        <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 mt-1 max-h-40 overflow-auto">{{ current?.rollback_note }}</pre>
        <div class="modal-action"><button class="btn" @click="dlg = false">关闭</button></div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/http'
import { toast } from '../ui/feedback'

const list = ref<any[]>([])
const dlg = ref(false)
const current = ref<any>(null)

async function load() {
  const { data } = await api.get('/releases')
  list.value = data
}
function preview(row: any) { current.value = row; dlg.value = true }
async function archive(row: any) {
  await api.post(`/releases/${row.id}/archive`)
  toast('已归档', 'success')
  load()
}
async function resend(row: any) {
  await api.post(`/releases/${row.id}/resend-webhook`)
  toast('已触发重发', 'success')
  setTimeout(load, 1500)
}
onMounted(load)
</script>
