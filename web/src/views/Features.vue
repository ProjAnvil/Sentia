<template>
  <div>
    <div class="flex justify-between mb-3">
      <button class="btn btn-secondary btn-sm" @click="openKickoff">上传 PRD 开工</button>
      <button class="btn btn-primary btn-sm" @click="openCreate">新建功能</button>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead>
          <tr><th>ID</th><th>标题</th><th>项目</th><th>状态</th><th>迭代</th><th>创建人</th></tr>
        </thead>
        <tbody>
          <tr v-for="row in list" :key="row.id" class="hover cursor-pointer" @click="$router.push(`/features/${row.id}`)">
            <td>{{ row.id }}</td>
            <td>{{ row.title }}</td>
            <td>{{ row.project_name }}</td>
            <td><span class="badge badge-sm" :class="stateClass(row.state)">{{ row.state }}</span></td>
            <td>{{ row.sprint_name }}</td>
            <td>{{ row.created_by }}</td>
          </tr>
          <tr v-if="!list.length"><td colspan="6" class="text-center text-base-content/40">暂无数据</td></tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="kickoffDlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-1">上传 PRD 开工</h3>
        <p class="text-xs text-base-content/50 mb-3">解析 PRD → 创建 feature → 自动执行 B1 解析需求条目</p>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">项目</legend>
            <select v-model="kickoff.project_id" class="select select-bordered w-full">
              <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">标题</legend><input v-model="kickoff.title" class="input input-bordered w-full" placeholder="留空取文件名" /></fieldset>
          <input ref="kickoffFile" type="file" accept=".pdf,.txt,.md" class="file-input file-input-bordered w-full" />
          <div class="divider text-xs">或</div>
          <input v-model="kickoff.url" class="input input-bordered w-full" placeholder="PRD 链接（http/https）" />
        </div>
        <div class="modal-action">
          <button class="btn" @click="kickoffDlg = false">取消</button>
          <button class="btn btn-secondary" :class="{ loading: kicking }" @click="kickoffStart">开工</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="kickoffDlg = false"><button>close</button></form>
    </dialog>

    <dialog class="modal" :open="dlg">
      <div class="modal-box max-w-xl">
        <h3 class="font-bold text-lg mb-3">新建功能</h3>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">项目</legend>
            <select v-model="form.project_id" class="select select-bordered w-full">
              <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">标题</legend>
            <input v-model="form.title" class="input input-bordered w-full" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">PRD 描述</legend>
            <textarea v-model="form.description" class="textarea textarea-bordered w-full" rows="6"></textarea>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">迭代</legend>
            <select v-model="form.iteration_id" class="select select-bordered w-full">
              <option :value="null">（不挂迭代）</option>
              <option v-for="sp in sprints" :key="sp.id" :value="sp.id">{{ sp.name }}</option>
            </select>
          </fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="dlg = false">取消</button>
          <button class="btn btn-primary" @click="create">创建</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'

const list = ref<any[]>([])
const projects = ref<any[]>([])
const sprints = ref<any[]>([])
const loading = ref(false)
const dlg = ref(false)
const form = ref<any>({ project_id: null, title: '', description: '', iteration_id: null })
const kickoffDlg = ref(false)
const kickoffFile = ref<HTMLInputElement>()
const kicking = ref(false)
const kickoff = ref<any>({ project_id: null, title: '', url: '' })
const router = useRouter()

const stateClass = (s: string) =>
  ({ draft: 'badge-ghost', specified: 'badge-info', planned: 'badge-warning', in_test: 'badge-warning', accepted: 'badge-success', released: 'badge-success', archived: 'badge-ghost' } as any)[s] || 'badge-ghost'

async function load() {
  loading.value = true
  try {
    const [{ data: f }, { data: p }] = await Promise.all([api.get('/features'), api.get('/projects')])
    list.value = f
    projects.value = p
  } finally {
    loading.value = false
  }
}

function openCreate() {
  form.value = { project_id: projects.value[0]?.id, title: '', description: '', iteration_id: null }
  api.get('/sprints').then(({ data }) => (sprints.value = data))
  dlg.value = true
}

async function create() {
  try {
    const { data } = await api.post('/features', form.value)
    dlg.value = false
    toast('已创建', 'success')
    router.push(`/features/${data.id}`)
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

// 上传 PRD 开工：建 feature → 解析 PRD → 启动 workflow（B1 自动执行）。
async function openKickoff() {
  kickoff.value = { project_id: projects.value[0]?.id, title: '', url: '' }
  kickoffDlg.value = true
}
async function kickoffStart() {
  const file = kickoffFile.value?.files?.[0]
  if (!file && !kickoff.value.url) {
    toast('请选择文件或填写链接', 'warning')
    return
  }
  kicking.value = true
  try {
    const { data: feat } = await api.post('/features', {
      project_id: kickoff.value.project_id,
      title: kickoff.value.title || file?.name?.replace(/\.(pdf|txt|md)$/i, '') || '新 PRD',
      description: '',
    })
    const formData = new FormData()
    if (file) formData.append('file', file)
    else formData.append('url', kickoff.value.url)
    const { data: prd } = await api.post(`/features/${feat.id}/prd`, formData)
    await api.post(`/features/${feat.id}/runs`, {})
    toast(`已解析 PRD（${prd.chars} 字），workflow 启动`, 'success')
    kickoffDlg.value = false
    router.push(`/features/${feat.id}`)
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    kicking.value = false
  }
}

onMounted(load)
</script>
