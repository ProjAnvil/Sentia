<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="openCreate">接入代码库</button>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>名称</th><th>项目</th><th>地址 / 路径</th><th>文件</th><th>API 分组</th><th>接口</th><th>数据库</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td>{{ row.name }}</td>
            <td>{{ row.project_name }}</td>
            <td class="max-w-56 truncate" :title="row.url">{{ row.url }}</td>
            <td>{{ row.file_count }}</td>
            <td class="max-w-64">
              <div class="flex flex-wrap gap-1">
                <span v-for="n in groupNamesOf(row.id)" :key="n" class="badge badge-ghost badge-sm">{{ n }}</span>
                <span v-if="!groupNamesOf(row.id).length" class="text-xs text-base-content/30">—</span>
              </div>
            </td>
            <td>{{ row.api_count }}</td>
            <td>{{ row.db_count }}</td>
            <td class="text-right whitespace-nowrap">
              <button class="btn btn-xs btn-ghost text-primary" @click="scan(row)">感知索引</button>
              <button class="btn btn-xs btn-ghost" @click="openAttach(row)">分组挂靠</button>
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

    <dialog class="modal" :open="groupDlg">
      <div class="modal-box max-w-xl">
        <h3 class="font-bold text-lg mb-3">分组挂靠 · {{ attachRepo?.name }}</h3>
        <div class="max-h-[45vh] overflow-y-auto flex flex-col gap-1">
          <label v-for="g in knotGroups" :key="g.id" class="label cursor-pointer justify-start gap-2 py-1">
            <input v-model="attachIds" type="checkbox" class="checkbox checkbox-sm checkbox-primary" :value="g.id" />
            <span class="label-text">{{ g.name }}</span>
          </label>
          <div v-if="!knotGroups.length" class="text-sm text-base-content/40 py-4 text-center">Knot 尚无分组</div>
        </div>
        <div v-if="orphanNames.length" class="mt-3 rounded-lg border border-warning/40 bg-warning/10 p-2 text-warning">
          <div class="text-xs font-medium">以下分组未挂靠任何代码库,不进图谱与 B3 探索</div>
          <div class="mt-1 flex flex-wrap gap-1">
            <span v-for="n in orphanNames" :key="n" class="badge badge-warning badge-sm">{{ n }}</span>
          </div>
        </div>
        <p class="mt-3 text-xs text-base-content/50">保存后将重建图谱边,并影响 B3 探索的接口范围与接口计数</p>
        <div class="modal-action">
          <button class="btn" @click="groupDlg = false">取消</button>
          <button class="btn btn-primary" @click="saveAttach">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="groupDlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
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

// ---------- API 分组挂靠（ADR 0003，主入口） ----------
const groupDlg = ref(false)
const knotGroups = ref<any[]>([]) // GET /knot/groups（Knot 信封 {data:[{id,name}]}）
const repoLinks = ref<{ repo_id: number; group_id: number }[]>([]) // GET /repo-groups 全量映射
const attachRepo = ref<any>(null)
const attachIds = ref<number[]>([]) // modal 勾选，允许空数组 = 全部解绑

const orphanNames = computed(() => {
  const used = new Set(repoLinks.value.map((l) => l.group_id))
  return knotGroups.value.filter((g) => !used.has(g.id)).map((g) => g.name)
})

function groupNamesOf(repoId: number): string[] {
  const ids = new Set(repoLinks.value.filter((l) => l.repo_id === repoId).map((l) => l.group_id))
  return knotGroups.value.filter((g) => ids.has(g.id)).map((g) => g.name)
}

async function loadGroupRefs() {
  // chips 数据源：一次 /repo-groups 建 repo→groupIds 映射 + 一次 /knot/groups 取分组名
  const [{ data: kg }, { data: links }] = await Promise.all([api.get('/knot/groups'), api.get('/repo-groups')])
  knotGroups.value = kg.data || []
  repoLinks.value = links || []
}

async function openAttach(row: any) {
  attachRepo.value = row
  try {
    const { data } = await api.get(`/repos/${row.id}/groups`)
    // 竞态守卫：响应乱序完成时，仅当发起请求的行仍是当前行才回显，避免 A 的挂靠被写进 B
    if (attachRepo.value?.id !== row.id) return
    attachIds.value = data.groupIds || []
    groupDlg.value = true
  } catch (e) {
    // 失败时 modal 保持未开启，状态一致；toast 风格与本文件 save/scan 对齐
    toast(errMsg(e), 'error')
  }
}

async function saveAttach() {
  if (!attachRepo.value) return
  try {
    // PUT 全量替换语义：全部取消勾选时也必须发出空数组，不能静默跳过
    await api.put(`/repos/${attachRepo.value.id}/groups`, { groupIds: attachIds.value })
    groupDlg.value = false
    toast('挂靠已保存,图谱将重建', 'success')
    await Promise.all([load(), loadGroupRefs()]) // 刷新列表（api_count）与 chips / 孤儿提示
  } catch {
    // 失败 toast（含 403）由 http.ts 拦截器统一弹出
  }
}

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
onMounted(() => {
  load()
  loadGroupRefs()
})
</script>
