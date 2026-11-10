<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="openCreate">新建迭代</button>
    </div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>名称</th><th>开始</th><th>结束</th><th>功能数</th><th></th></tr></thead>
        <tbody>
          <template v-for="row in list" :key="row.id">
            <tr>
              <td>
                <button class="link link-hover" @click="toggle(row)">
                  {{ expanded[row.id] ? '▾' : '▸' }} {{ row.name }}
                </button>
              </td>
              <td>{{ row.start_date }}</td>
              <td>{{ row.end_date }}</td>
              <td>{{ row.feature_count }}</td>
              <td class="text-right whitespace-nowrap">
                <button class="btn btn-xs btn-ghost" @click="exportCSV(row)">导出 CSV</button>
                <button class="btn btn-xs btn-ghost text-error" @click="del(row)">删除</button>
              </td>
            </tr>
            <tr v-if="expanded[row.id]">
              <td colspan="5">
                <table v-if="(sprintFeatures[row.id] || []).length" class="table table-sm">
                  <thead><tr><th>ID</th><th>标题</th><th>状态</th></tr></thead>
                  <tbody>
                    <tr v-for="f in sprintFeatures[row.id]" :key="f.id">
                      <td>{{ f.id }}</td>
                      <td>{{ f.title }}</td>
                      <td><span class="badge badge-xs badge-ghost">{{ f.state }}</span></td>
                    </tr>
                  </tbody>
                </table>
                <p v-else class="text-xs text-base-content/40">（该迭代下暂无功能）</p>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">新建迭代</h3>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">项目</legend>
            <select v-model="form.project_id" class="select select-bordered w-full">
              <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">名称</legend><input v-model="form.name" class="input input-bordered w-full" /></fieldset>
          <div class="grid grid-cols-2 gap-3">
            <fieldset class="fieldset"><legend class="fieldset-legend">开始</legend><input v-model="form.start_date" class="input input-bordered w-full" placeholder="2026-11-01" /></fieldset>
            <fieldset class="fieldset"><legend class="fieldset-legend">结束</legend><input v-model="form.end_date" class="input input-bordered w-full" placeholder="2026-11-14" /></fieldset>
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
const projects = ref<any[]>([])
const dlg = ref(false)
const form = ref<any>({ project_id: null, name: '', start_date: '', end_date: '' })
const expanded = ref<Record<number, boolean>>({})
const sprintFeatures = ref<Record<number, any[]>>({})

async function load() {
  const [{ data }, { data: p }] = await Promise.all([api.get('/sprints'), api.get('/projects')])
  list.value = data
  projects.value = p
}
async function toggle(row: any) {
  expanded.value[row.id] = !expanded.value[row.id]
  if (expanded.value[row.id] && !sprintFeatures.value[row.id]) {
    const { data } = await api.get('/features', { params: { sprint_id: row.id } })
    sprintFeatures.value[row.id] = data
  }
}
async function exportCSV(row: any) {
  const { data } = await api.get('/features', { params: { sprint_id: row.id } })
  const rows = [['id', 'title', 'state', 'project_name']]
  for (const f of data) rows.push([f.id, `"${String(f.title || '').replace(/"/g, '""')}"`, f.state, f.project_name || ''])
  const csv = '﻿' + rows.map(r => r.join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = `sprint-${row.id}-${row.name}.csv`
  a.click()
}
function openCreate() { form.value = { project_id: projects.value[0]?.id, name: '', start_date: '', end_date: '' }; dlg.value = true }
async function save() {
  try { await api.post('/sprints', form.value); dlg.value = false; load() }
  catch (e) { toast(errMsg(e), 'error') }
}
async function del(row: any) {
  if (!(await confirmDialog(`删除迭代 ${row.name}？`))) return
  await api.delete(`/sprints/${row.id}`)
  load()
}
onMounted(load)
</script>
