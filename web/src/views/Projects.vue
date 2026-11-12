<template>
  <div>
    <div class="flex justify-end mb-3">
      <button
        class="btn btn-primary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openCreate"
      >新建项目</button>
    </div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>ID</th><th>名称</th><th>归属组</th><th>功能数</th><th>代码库数</th><th></th></tr></thead>
        <tbody>
          <tr v-if="!list.length"><td colspan="6" class="text-center text-base-content/40 py-8">还没有项目——<button class="btn btn-xs btn-ghost text-primary" @click="openCreate">新建项目</button></td></tr>
          <tr
            v-for="row in list"
            :key="row.id"
            :class="row.id === highlightId ? 'ring-1 ring-primary bg-primary/10' : ''"
            :data-highlight="row.id === highlightId || undefined"
          >
            <td>{{ row.id }}</td>
            <td>{{ row.name }}</td>
            <td>{{ row.group_name }}</td>
            <td>{{ row.feature_count }}</td>
            <td>
              <!-- Repo count is clickable: jumps to Repos with ?project= (the Layout syncer adopts it as the global scope, §4.2) -->
              <button class="link link-hover" :title="`查看「${row.name}」的代码库`" @click="goRepos(row)">{{ row.repo_count }}</button>
            </td>
            <td class="text-right whitespace-nowrap">
              <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openEdit(row)">编辑</button>
              <button class="btn btn-xs btn-ghost text-primary" @click="openMembers(row)">成员</button>
              <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="del(row)">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <AppModal :open="dlg" :title="form.id ? '编辑项目' : '新建项目'" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">名称<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ errors.name }}</p>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">描述</legend><textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea></fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">归属组</legend>
          <select v-model="form.group_name" class="select select-bordered w-full">
            <option v-for="g in groups" :key="g.name" :value="g.name">{{ g.name }}</option>
          </select>
        </fieldset>
        <!-- P2-5: native date inputs + end ≥ start validation -->
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">开始</legend><input v-model="form.start_date" type="date" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">结束</legend>
            <input
              v-model="form.end_date" type="date"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.end_date }"
              :aria-invalid="!!errors.end_date"
              :aria-describedby="errors.end_date ? 'err-end_date' : undefined"
            />
            <p v-if="errors.end_date" id="err-end_date" class="text-xs text-error mt-1" role="alert">{{ errors.end_date }}</p>
          </fieldset>
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>

    <AppModal :open="memberDlg" :title="`项目成员${memberProject ? ` · ${memberProject.name}` : ''}`" @close="memberDlg = false">
      <div class="overflow-x-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>姓名</th><th>角色</th><th></th></tr></thead>
          <tbody>
            <tr v-for="m in members" :key="m.user_id">
              <td>{{ m.user?.name || `#${m.user_id}` }}</td>
              <td><span class="badge badge-sm badge-ghost">{{ m.role }}</span></td>
              <td class="text-right">
                <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="removeMember(m)">移除</button>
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
        <button class="btn btn-primary" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="addMember">添加</button>
      </div>
      <div class="modal-action">
        <button class="btn" @click="memberDlg = false">关闭</button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import AppModal from '../ui/AppModal.vue'
import { useForm } from '../ui/useForm'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'

const auth = useAuth()
const projectStore = useProject()
const route = useRoute()
const router = useRouter()

// P1-7 jump targeting (project entity target page): row highlight + scroll; query cleared after consumption (?project= kept)
const highlightId = ref<number | null>(null)
let highlightTimer: ReturnType<typeof setTimeout> | null = null
onMounted(() => {
  const focus = Number(route.query.focus)
  if (focus > 0) {
    highlightId.value = focus
    const rest = { ...route.query }
    delete rest.focus
    delete rest.keyword
    router.replace({ query: rest })
    nextTick(() => document.querySelector('[data-highlight]')?.scrollIntoView({ block: 'center' }))
    highlightTimer = setTimeout(() => (highlightId.value = null), 1500)
  }
})
onUnmounted(() => {
  if (highlightTimer) clearTimeout(highlightTimer)
})
// Backend project writes (create/update/delete) require feature:write; menu graying reuses org:write (B2 mapping table)
const canWrite = computed(() => auth.can('feature:write'))
const deniedText = rbacDeniedText(['feature:write'])

const list = ref<any[]>([])
const groups = ref<any[]>([])
const dlg = ref(false)
const saving = ref(false)

// Member management (C3)
const memberDlg = ref(false)
const memberProject = ref<any>(null)
const members = ref<any[]>([])
const users = ref<any[]>([])
const memberForm = ref<{ user_id: number | ''; role: string }>({ user_id: '', role: 'member' })
// The dropdown lists only non-members, avoiding a silent upsert role change on selection
const candidateUsers = computed(() =>
  users.value.filter((u: any) => !members.value.some((m: any) => m.user_id === u.id)),
)

// A3: name required; end ≥ start (custom)
const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: '请输入名称' }],
    end_date: [
      {
        type: 'custom',
        msg: '结束日期不能早于开始日期',
        check: (_v: string, f: any) => !f.start_date || !f.end_date || f.end_date >= f.start_date,
      },
    ],
  },
  { id: null as number | null, name: '', description: '', group_name: '开发', start_date: '', end_date: '' },
)

async function load() {
  const [{ data }, { data: g }] = await Promise.all([api.get('/projects'), api.get('/groups')])
  list.value = data
  groups.value = g
  // After the project set changes (create/delete), sync the top-bar switcher dropdown
  projectStore.ensureLoaded(true)
}

// Jump to that project's repo list: ?project= is adopted by the Layout syncer as the globally selected project (§4.2)
function goRepos(row: any) {
  router.push({ path: '/materials/repos', query: { project: String(row.id) } })
}
function openCreate() {
  if (!canWrite.value) return
  reset({ group_name: groups.value[0]?.name || '开发' })
  dlg.value = true
}
function openEdit(row: any) {
  if (!canWrite.value) return
  reset({ ...row })
  dlg.value = true
}
async function save() {
  await run(async () => {
    saving.value = true
    try {
      if (form.id) await api.put(`/projects/${form.id}`, form)
      else await api.post('/projects', form)
      dlg.value = false
      load()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
async function del(row: any) {
  if (!canWrite.value) return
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
    if (memberProject.value?.id !== row.id) return // race guard: already switched to another project, drop the stale response
    members.value = m
    users.value = u
  } catch (e) { toast(errMsg(e), 'error') }
}
async function loadMembers() {
  const { data } = await api.get(`/projects/${memberProject.value.id}/members`)
  members.value = data
}
async function addMember() {
  if (!canWrite.value) return
  if (!memberForm.value.user_id) { toast('请选择用户', 'warning'); return }
  try {
    await api.post(`/projects/${memberProject.value.id}/members`, {
      user_id: memberForm.value.user_id,
      role: memberForm.value.role,
    })
    memberForm.value = { user_id: '', role: 'member' }
    loadMembers()
  } catch { /* errors already toasted uniformly by the http interceptor (e.g. 403) */ }
}
async function removeMember(m: any) {
  if (!canWrite.value) return
  const name = m.user?.name || `#${m.user_id}`
  if (!(await confirmDialog(`移除成员 ${name}？`))) return
  try {
    await api.delete(`/projects/${memberProject.value.id}/members/${m.user_id}`)
    loadMembers()
  } catch { /* errors already toasted uniformly by the http interceptor (e.g. 403) */ }
}
onMounted(load)
</script>
