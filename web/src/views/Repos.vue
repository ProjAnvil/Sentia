<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="openCreate">接入代码库</button>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>名称</th><th>项目</th><th>地址 / 路径</th><th>文件</th><th>接口</th><th>数据库</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td>{{ row.name }}</td>
            <td>{{ row.project_name }}</td>
            <td class="max-w-56 truncate" :title="row.url">{{ row.url }}</td>
            <td>{{ row.file_count }}</td>
            <td>{{ row.api_count }}</td>
            <td>{{ row.db_count }}</td>
            <td class="text-right whitespace-nowrap">
              <button class="btn btn-xs btn-ghost text-primary" @click="scan(row)">感知索引</button>
              <button class="btn btn-xs btn-ghost" @click="showFiles(row)">文件</button>
              <button class="btn btn-xs btn-ghost" @click="showKB(row)">KB</button>
              <button class="btn btn-xs btn-ghost" @click="openEdit(row)">编辑</button>
              <button class="btn btn-xs btn-ghost text-error" @click="del(row)">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box max-w-xl">
        <h3 class="font-bold text-lg mb-3">{{ form.id ? '编辑代码库' : '接入代码库' }}</h3>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">项目</legend>
            <select v-model="form.project_id" class="select select-bordered w-full">
              <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">名称</legend><input v-model="form.name" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">地址 / 本地路径</legend><input v-model="form.url" class="input input-bordered w-full" placeholder="git 地址或本地目录路径" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">访问 Token</legend><input v-model="form.token" type="password" class="input input-bordered w-full" placeholder="落库前加密" /></fieldset>
          <div class="grid grid-cols-2 gap-3">
            <fieldset class="fieldset"><legend class="fieldset-legend">分支策略</legend><input v-model="form.branch_strategy" class="input input-bordered w-full" placeholder="trunk-based / gitflow" /></fieldset>
            <fieldset class="fieldset"><legend class="fieldset-legend">默认分支</legend><input v-model="form.default_branch" class="input input-bordered w-full" placeholder="main" /></fieldset>
          </div>
          <fieldset class="fieldset"><legend class="fieldset-legend">描述</legend><textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea></fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="dlg = false">取消</button>
          <button class="btn btn-primary" @click="save">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>

    <dialog class="modal" :open="fileDlg">
      <div class="modal-box max-w-2xl">
        <h3 class="font-bold text-lg mb-3">文件索引 · {{ current?.name }}</h3>
        <div class="max-h-[60vh] overflow-y-auto">
          <table class="table table-zebra table-sm">
            <thead><tr><th>路径</th><th>大小</th><th>哈希</th></tr></thead>
            <tbody>
              <tr v-for="f in files" :key="f.path"><td class="text-xs">{{ f.path }}</td><td>{{ f.size }}</td><td class="text-xs">{{ f.content_hash }}</td></tr>
            </tbody>
          </table>
        </div>
        <div class="modal-action"><button class="btn" @click="fileDlg = false">关闭</button></div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="fileDlg = false"><button>close</button></form>
    </dialog>

    <dialog class="modal" :open="kbDlg">
      <div class="modal-box max-w-3xl">
        <h3 class="font-bold text-lg mb-3">感知 KB · {{ current?.name }}</h3>
        <div v-if="!kbDocs.length" class="text-sm text-base-content/40 py-6 text-center">尚未感知，点击「感知索引」生成</div>
        <div v-else>
          <div class="tabs tabs-bordered mb-2">
            <button v-for="k in kbDocs" :key="k.kind" class="tab" :class="{ 'tab-active': kbTab === k.kind }" @click="kbTab = k.kind">{{ k.kind }}</button>
          </div>
          <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[55vh] overflow-auto">{{ kbDocs.find((k) => k.kind === kbTab)?.content }}</pre>
        </div>
        <div class="modal-action"><button class="btn" @click="kbDlg = false">关闭</button></div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="kbDlg = false"><button>close</button></form>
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
const form = ref<any>({})
const fileDlg = ref(false)
const kbDlg = ref(false)
const files = ref<any[]>([])
const kbDocs = ref<any[]>([])
const kbTab = ref('')
const current = ref<any>(null)

async function load() {
  const [{ data }, { data: p }] = await Promise.all([api.get('/repos'), api.get('/projects')])
  list.value = data
  projects.value = p
}
function openCreate() { form.value = { project_id: projects.value[0]?.id, name: '', url: '', token: '', branch_strategy: '', default_branch: 'main', description: '' }; dlg.value = true }
function openEdit(row: any) { form.value = { ...row, token: '' }; dlg.value = true }
async function save() {
  try {
    if (form.value.id) await api.put(`/repos/${form.value.id}`, form.value)
    else await api.post('/repos', form.value)
    dlg.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function scan(row: any) {
  try {
    const { data } = await api.post(`/repos/${row.id}/scan`, { force: true })
    toast(`已感知 ${data.files} 个文件${data.head ? '，HEAD ' + data.head.slice(0, 8) : ''}`, 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function showFiles(row: any) {
  current.value = row
  const { data } = await api.get(`/repos/${row.id}/files`)
  files.value = data
  fileDlg.value = true
}
async function showKB(row: any) {
  current.value = row
  const { data } = await api.get(`/repos/${row.id}/kb`)
  kbDocs.value = data
  kbTab.value = data[0]?.kind || ''
  kbDlg.value = true
}
async function del(row: any) {
  if (!(await confirmDialog(`删除代码库 ${row.name}？`))) return
  await api.delete(`/repos/${row.id}`)
  load()
}
onMounted(load)
</script>
