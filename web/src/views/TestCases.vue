<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="openCreate">新建用例</button>
    </div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>标题</th><th>关联需求</th><th>结果</th><th>执行环境</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td>{{ row.title }}</td>
            <td class="max-w-44 truncate">{{ row.requirement_title }}</td>
            <td><span class="badge badge-sm" :class="row.result === 'pass' ? 'badge-success' : row.result === 'fail' ? 'badge-error' : 'badge-ghost'">{{ row.result || '未执行' }}</span></td>
            <td class="max-w-56 truncate text-xs" :title="row.env_runtime">{{ row.env_runtime }}</td>
            <td class="text-right whitespace-nowrap">
              <button class="btn btn-xs btn-ghost text-success" @click="setResult(row, 'pass')">通过</button>
              <button class="btn btn-xs btn-ghost text-error" @click="setResult(row, 'fail')">失败</button>
              <button class="btn btn-xs btn-ghost text-error" @click="del(row)">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">新建用例</h3>
        <div class="space-y-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">Feature ID</legend><input v-model.number="form.feature_id" type="number" min="1" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">标题</legend><input v-model="form.title" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">前置条件</legend><textarea v-model="form.preconditions" class="textarea textarea-bordered w-full"></textarea></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">步骤</legend><textarea v-model="form.steps" class="textarea textarea-bordered w-full" rows="3"></textarea></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">预期结果</legend><textarea v-model="form.expected" class="textarea textarea-bordered w-full"></textarea></fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="dlg = false">取消</button>
          <button class="btn btn-primary" @click="save">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'

const list = ref<any[]>([])
const dlg = ref(false)
const form = ref<any>({ feature_id: 1, title: '', preconditions: '', steps: '', expected: '' })

async function load() {
  const { data } = await api.get('/test-cases')
  list.value = data
}
function openCreate() { form.value = { feature_id: 1, title: '', preconditions: '', steps: '', expected: '' }; dlg.value = true }
async function save() {
  try { await api.post('/test-cases', form.value); dlg.value = false; load() }
  catch (e: any) { toast(e?.response?.data?.error || '保存失败', 'error') }
}
async function setResult(row: any, result: string) {
  await api.put(`/test-cases/${row.id}`, { ...row, result })
  load()
}
async function del(row: any) {
  if (!(await confirmDialog(`删除用例 ${row.title}？`))) return
  await api.delete(`/test-cases/${row.id}`)
  load()
}
onMounted(load)
</script>
