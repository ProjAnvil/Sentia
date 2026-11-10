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
            <td class="text-right whitespace-nowrap">
              <button class="btn btn-xs btn-ghost text-primary" @click="openEdit(row)">编辑</button>
              <button class="btn btn-xs btn-ghost text-primary" @click="openMembers(row)">成员</button>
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

    <dialog class="modal" :open="memberDlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">项目成员{{ memberProject ? ` · ${memberProject.name}` : '' }}</h3>
        <div class="overflow-x-auto">
          <table class="table table-zebra table-sm">
            <thead><tr><th>姓名</th><th>角色</th><th></th></tr></thead>
            <tbody>
              <tr v-for="m in members" :key="m.user_id">
                <td>{{ m.user?.name || `#${m.user_id}` }}</td>
                <td><span class="badge badge-sm badge-ghost">{{ m.role }}</span></td>
                <td class="text-right">
                  <button class="btn btn-xs btn-ghost text-error" @click="removeMember(m)">移除</button>
                </td>
              </tr>
              <tr v-if="!members.length"><td colspan="3" class="text-center opacity-50">暂无成员</td></tr>
            </tbody>
          </table>
        </div>
        <div class="divider text-xs my-2">添加成员</div>
        <div class="grid grid-cols-[1fr_1fr_auto] gap-2 items-end">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">用户</legend>
            <select v-model="memberForm.user_id" class="select select-bordered w-full">
              <option disabled value="">选择用户</option>
              <option v-for="u in candidateUsers" :key="u.id" :value="u.id">{{ u.name }}（{{ u.email }}）</option>
            </select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">角色</legend>
            <input v-model="memberForm.role" class="input input-bordered w-full" placeholder="owner/member" />
          </fieldset>
          <button class="btn btn-primary" @click="addMember">添加</button>
        </div>
        <div class="modal-action">
          <button class="btn" @click="memberDlg = false">关闭</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="memberDlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'

const list = ref<any[]>([])
const groups = ref<any[]>([])
const dlg = ref(false)
const form = ref<any>({})

// 成员管理（C3）
const memberDlg = ref(false)
const memberProject = ref<any>(null)
const members = ref<any[]>([])
const users = ref<any[]>([])
const memberForm = ref<{ user_id: number | ''; role: string }>({ user_id: '', role: 'member' })
// 下拉仅列尚未是成员的用户，避免选中即静默 upsert 改角色
const candidateUsers = computed(() =>
  users.value.filter((u: any) => !members.value.some((m: any) => m.user_id === u.id)),
)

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

async function openMembers(row: any) {
  memberProject.value = row
  memberForm.value = { user_id: '', role: 'member' }
  members.value = []
  users.value = []
  memberDlg.value = true
  try {
    const [{ data: m }, { data: u }] = await Promise.all([
      api.get(`/projects/${row.id}/members`), api.get('/users'),
    ])
    if (memberProject.value?.id !== row.id) return // 竞态守卫：已切换到其他项目，丢弃陈旧响应
    members.value = m
    users.value = u
  } catch (e) { toast(errMsg(e), 'error') }
}
async function loadMembers() {
  const { data } = await api.get(`/projects/${memberProject.value.id}/members`)
  members.value = data
}
async function addMember() {
  if (!memberForm.value.user_id) { toast('请选择用户', 'warning'); return }
  try {
    await api.post(`/projects/${memberProject.value.id}/members`, {
      user_id: memberForm.value.user_id,
      role: memberForm.value.role,
    })
    memberForm.value = { user_id: '', role: 'member' }
    loadMembers()
  } catch { /* 错误已由 http 拦截器统一 toast（如 403） */ }
}
async function removeMember(m: any) {
  const name = m.user?.name || `#${m.user_id}`
  if (!(await confirmDialog(`移除成员 ${name}？`))) return
  try {
    await api.delete(`/projects/${memberProject.value.id}/members/${m.user_id}`)
    loadMembers()
  } catch { /* 错误已由 http 拦截器统一 toast（如 403） */ }
}
onMounted(load)
</script>
