<template>
  <div>
    <div class="tabs tabs-bordered mb-4">
      <button class="tab" :class="{ 'tab-active': tab === 'users' }" @click="tab = 'users'">人员</button>
      <button class="tab" :class="{ 'tab-active': tab === 'matrix' }" @click="tab = 'matrix'">角色 × 动作矩阵</button>
    </div>

    <div v-if="tab === 'users'">
      <div class="flex justify-end mb-3">
        <button class="btn btn-primary btn-sm" @click="openCreate">邀请人员</button>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <table class="table table-zebra">
          <thead><tr><th>姓名</th><th>邮箱</th><th>组</th><th>激活组</th><th>管理员</th><th></th></tr></thead>
          <tbody>
            <tr v-for="row in users" :key="row.id">
              <td>{{ row.name }}</td>
              <td>{{ row.email }}</td>
              <td>
                <span v-for="g in (row.groups || '').split('|').filter(Boolean)" :key="g" class="badge badge-xs badge-ghost mr-1">{{ g }}</span>
              </td>
              <td>{{ row.active_group }}</td>
              <td><span v-if="row.is_admin" class="badge badge-xs badge-error">admin</span></td>
              <td class="text-right whitespace-nowrap">
                <button class="btn btn-xs btn-ghost text-primary" @click="editGroups(row)">编辑组</button>
                <button class="btn btn-xs btn-ghost" @click="resetPwd(row)">重置密码</button>
                <button class="btn btn-xs btn-ghost text-error" @click="del(row)">删除</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else class="card bg-base-100 shadow-sm">
      <table class="table table-zebra table-sm">
        <thead><tr><th>动作</th><th v-for="g in roles" :key="g" class="text-center">{{ g }}</th></tr></thead>
        <tbody>
          <tr v-for="action in actions" :key="action">
            <td class="font-mono text-xs">{{ action }}</td>
            <td v-for="g in roles" :key="g" class="text-center">
              <input
                type="checkbox"
                class="toggle toggle-sm"
                :checked="isAllowed(g, action)"
                @change="(e: Event) => toggle(g, action, (e.target as HTMLInputElement).checked)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">邀请人员</h3>
        <div class="space-y-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">邮箱</legend><input v-model="form.email" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">姓名</legend><input v-model="form.name" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">初始密码</legend><input v-model="form.password" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">组</legend>
            <div class="flex gap-3 flex-wrap">
              <label v-for="g in groupNames" :key="g" class="label cursor-pointer gap-1">
                <input v-model="form.groups" type="checkbox" class="checkbox checkbox-sm" :value="g" />
                <span class="label-text text-sm">{{ g }}</span>
              </label>
            </div>
          </fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="dlg = false">取消</button>
          <button class="btn btn-primary" @click="save">创建</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast, promptDialog, confirmDialog } from '../ui/feedback'

const users = ref<any[]>([])
const matrix = ref<any[]>([])
const groups = ref<any[]>([])
const tab = ref<'users' | 'matrix'>('users')
const dlg = ref(false)
const form = ref<any>({ email: '', name: '', password: '', groups: ['开发'] })

const roles = ['产品', '开发', '测试', '运维', '架构', 'admin']
const groupNames = computed(() => groups.value.map((g) => g.name))
const actions = computed(() => [...new Set(matrix.value.map((m: any) => m.action))].sort())

async function load() {
  const [{ data: u }, { data: m }, { data: g }] = await Promise.all([
    api.get('/users'), api.get('/matrix'), api.get('/groups'),
  ])
  users.value = u
  matrix.value = m
  groups.value = g
}
const isAllowed = (role: string, action: string) =>
  matrix.value.some((m: any) => m.role === role && m.action === action && m.allowed)

async function toggle(role: string, action: string, allowed: boolean) {
  try { await api.put('/matrix', { role, action, allowed }); load() }
  catch (e) { toast(errMsg(e), 'error') }
}
function openCreate() { form.value = { email: '', name: '', password: '', groups: ['开发'] }; dlg.value = true }
async function save() {
  try { await api.post('/users', form.value); dlg.value = false; load() }
  catch (e) { toast(errMsg(e), 'error') }
}
async function editGroups(row: any) {
  const value = await promptDialog('组（用 | 分隔）', `编辑 ${row.name} 的组`, row.groups || '')
  if (value === null) return
  const wanted = value.split('|').filter(Boolean)
  const current = (row.groups || '').split('|').filter(Boolean)
  for (const g of groupNames.value) {
    const should = wanted.includes(g)
    const has = current.includes(g)
    if (should !== has) await api.post(`/users/${row.id}/groups`, { group: g, member: should })
  }
  load()
}
async function resetPwd(row: any) {
  const value = await promptDialog('新密码', `重置 ${row.name} 的密码`)
  if (value === null) return
  await api.post(`/users/${row.id}/password`, { password: value })
  toast('已重置', 'success')
}
async function del(row: any) {
  if (!(await confirmDialog(`删除用户 ${row.name}？`))) return
  await api.delete(`/users/${row.id}`)
  load()
}
onMounted(load)
</script>
