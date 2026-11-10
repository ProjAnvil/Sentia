<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="dlg = true">注册数据库</button>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>名称</th><th>代码库</th><th>类型</th><th>最新快照</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td>{{ row.name }}</td>
            <td>{{ row.repo_name }}</td>
            <td><span class="badge badge-xs badge-ghost">{{ row.db_type }}</span></td>
            <td>v{{ row.latest_snapshot }}</td>
            <td class="text-right whitespace-nowrap">
              <button class="btn btn-xs btn-ghost text-primary" @click="snapshot(row)">生成快照</button>
              <button class="btn btn-xs btn-ghost" @click="showDiffs(row)">Diff 历史</button>
              <button class="btn btn-xs btn-ghost" @click="showSnaps(row)">快照历史</button>
              <button class="btn btn-xs btn-ghost text-error" @click="del(row)">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">注册数据库</h3>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">代码库</legend>
            <select v-model="form.repo_id" class="select select-bordered w-full">
              <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">名称</legend><input v-model="form.name" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">类型</legend>
            <select v-model="form.db_type" class="select select-bordered w-full">
              <option value="sqlite">SQLite</option><option value="mysql">MySQL</option><option value="postgres">PostgreSQL</option>
            </select>
          </fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">DSN</legend><input v-model="form.dsn" class="input input-bordered w-full" placeholder="SQLite 填文件路径；MySQL/PG 填 DSN（落库前加密）" /></fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="dlg = false">取消</button>
          <button class="btn btn-primary" @click="save">注册</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>

    <dialog class="modal" :open="diffDlg">
      <div class="modal-box max-w-2xl">
        <h3 class="font-bold text-lg mb-3">Diff 历史</h3>
        <div class="max-h-[60vh] overflow-y-auto space-y-3">
          <div v-for="d in diffs" :key="d.id" class="bg-base-200 rounded p-3">
            <div class="text-sm font-medium mb-1">v{{ d.from_version }} → v{{ d.to_version }}</div>
            <pre class="text-xs whitespace-pre-wrap">{{ pretty(d.diff_json) }}</pre>
          </div>
          <p v-if="!diffs.length" class="text-sm text-base-content/40 text-center py-6">无 diff 记录</p>
        </div>
        <div class="modal-action"><button class="btn" @click="diffDlg = false">关闭</button></div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="diffDlg = false"><button>close</button></form>
    </dialog>

    <dialog class="modal" :open="snapDlg">
      <div class="modal-box max-w-2xl">
        <h3 class="font-bold text-lg mb-3">快照历史</h3>
        <div class="max-h-[60vh] overflow-y-auto space-y-3">
          <details v-for="s in snaps" :key="s.id" class="collapse collapse-arrow bg-base-200">
            <summary class="collapse-title text-sm font-medium">v{{ s.version }} · {{ s.created_at }}</summary>
            <div class="collapse-content"><pre class="text-xs whitespace-pre-wrap">{{ pretty(s.schema_json) }}</pre></div>
          </details>
          <p v-if="!snaps.length" class="text-sm text-base-content/40 text-center py-6">无快照</p>
        </div>
        <div class="modal-action"><button class="btn" @click="snapDlg = false">关闭</button></div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="snapDlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'

const list = ref<any[]>([])
const repos = ref<any[]>([])
const dlg = ref(false)
const form = ref<any>({ repo_id: null, name: '', db_type: 'sqlite', dsn: '' })
const diffDlg = ref(false)
const diffs = ref<any[]>([])
const snapDlg = ref(false)
const snaps = ref<any[]>([])

const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s } }

async function load() {
  const [{ data }, { data: r }] = await Promise.all([api.get('/databases'), api.get('/repos')])
  list.value = data
  repos.value = r
}
async function save() {
  try { await api.post('/databases', form.value); dlg.value = false; load() }
  catch (e) { toast(errMsg(e), 'error') }
}
async function snapshot(row: any) {
  try {
    const { data } = await api.post(`/databases/${row.id}/snapshot`)
    toast(`快照 v${data.version} 已生成`, 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function showDiffs(row: any) {
  const { data } = await api.get(`/databases/${row.id}/diffs`)
  diffs.value = data
  diffDlg.value = true
}
async function showSnaps(row: any) {
  const { data } = await api.get(`/databases/${row.id}/snapshots`)
  snaps.value = data
  snapDlg.value = true
}
async function del(row: any) {
  if (!(await confirmDialog(`删除数据库 ${row.name}？`))) return
  await api.delete(`/databases/${row.id}`)
  load()
}
onMounted(load)
</script>
