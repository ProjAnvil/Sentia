<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="openCreate">新建项目</button>
    </div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>ID</th><th>名称</th><th>归属组</th><th>功能数</th><th>代码库数</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td>{{ row.id }}</td>
            <td>{{ row.name }}</td>
            <td>{{ row.group_name }}</td>
            <td>{{ row.feature_count }}</td>
            <td>{{ row.repo_count }}</td>
            <td class="text-right">
              <button class="btn btn-xs btn-ghost text-primary" @click="openEdit(row)">编辑</button>
              <button class="btn btn-xs btn-ghost text-error" @click="del(row)">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">{{ form.id ? '编辑项目' : '新建项目' }}</h3>
        <div class="space-y-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">名称</legend><input v-model="form.name" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">描述</legend><textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea></fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">归属组</legend>
            <select v-model="form.group_name" class="select select-bordered w-full">
              <option v-for="g in groups" :key="g.name" :value="g.name">{{ g.name }}</option>
            </select>
          </fieldset>
          <div class="grid grid-cols-2 gap-3">
            <fieldset class="fieldset"><legend class="fieldset-legend">开始</legend><input v-model="form.start_date" class="input input-bordered w-full" placeholder="2026-11-01" /></fieldset>
            <fieldset class="fieldset"><legend class="fieldset-legend">结束</legend><input v-model="form.end_date" class="input input-bordered w-full" placeholder="2026-12-31" /></fieldset>
          </div>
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
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'

const list = ref<any[]>([])
const groups = ref<any[]>([])
const dlg = ref(false)
const form = ref<any>({})

async function load() {
  const [{ data }, { data: g }] = await Promise.all([api.get('/projects'), api.get('/groups')])
  list.value = data
  groups.value = g
}
function openCreate() { form.value = { name: '', description: '', group_name: '开发', start_date: '', end_date: '' }; dlg.value = true }
function openEdit(row: any) { form.value = { ...row }; dlg.value = true }
async function save() {
  try {
    if (form.value.id) await api.put(`/projects/${form.value.id}`, form.value)
    else await api.post('/projects', form.value)
    dlg.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function del(row: any) {
  if (!(await confirmDialog(`删除项目 ${row.name}？`))) return
  await api.delete(`/projects/${row.id}`)
  load()
}
onMounted(load)
</script>
