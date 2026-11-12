<template>
  <div>
    <div class="tabs tabs-bordered mb-4">
      <button class="tab" :class="{ 'tab-active': tab === 'users' }" @click="tab = 'users'">人员</button>
      <button class="tab" :class="{ 'tab-active': tab === 'matrix' }" @click="tab = 'matrix'">角色 × 动作矩阵</button>
      <button class="tab" :class="{ 'tab-active': tab === 'menuvis' }" @click="openMenuVis()">{{ t('org.menuVisTab') }}</button>
    </div>

    <div v-if="tab === 'users'">
      <div class="flex justify-end mb-3">
        <button
          class="btn btn-primary btn-sm"
          :class="{ 'btn-disabled': !canOrg }"
          :title="canOrg ? undefined : orgDeniedText"
          @click="openCreate"
        >邀请人员</button>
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
                <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canOrg }" :title="canOrg ? undefined : orgDeniedText" @click="editGroups(row)">编辑组</button>
                <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canOrg }" :title="canOrg ? undefined : orgDeniedText" @click="resetPwd(row)">重置密码</button>
                <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canOrg }" :title="canOrg ? undefined : orgDeniedText" @click="del(row)">删除</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else-if="tab === 'matrix'" class="card bg-base-100 shadow-sm">
      <table class="table table-zebra table-sm">
        <thead><tr><th>动作</th><th v-for="g in roles" :key="g" class="text-center">{{ groupName(g) }}</th></tr></thead>
        <tbody>
          <tr v-for="action in actions" :key="action">
            <td class="font-mono text-xs">{{ action }}<span class="text-xs text-base-content/50 ml-1">{{ actionName(action) }}</span></td>
            <td v-for="g in roles" :key="g" class="text-center">
              <input
                type="checkbox"
                class="toggle toggle-sm"
                :disabled="!canMatrix"
                :checked="isAllowed(g, action)"
                @change="(e: Event) => toggle(g, action, (e.target as HTMLInputElement).checked)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Menu visibility (sidebar IA spec §12/D11): deny-only checkbox matrix — rows are registry menus
         grouped with separator header rows, columns the role universe; three-state cells per spec. -->
    <div v-else class="card bg-base-100 shadow-sm">
      <div class="flex justify-end mb-3 px-2 pt-2">
        <button
          class="btn btn-sm"
          :class="{ 'btn-disabled': !canMatrix }"
          :title="canMatrix ? undefined : matrixDeniedText"
          @click="resetMenuVis"
        >恢复全部默认</button>
      </div>
      <div class="overflow-x-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>菜单</th><th v-for="r in mvRoles" :key="r" class="text-center">{{ groupName(r) }}</th></tr></thead>
          <tbody>
            <template v-for="g in mvGroups" :key="g.name">
              <tr class="bg-base-200/50">
                <td :colspan="mvRoles.length + 1" class="font-semibold text-sm py-1.5">{{ menuGroupTitle(g.name) }}</td>
              </tr>
              <tr v-for="m in g.menus" :key="m.key">
                <td class="whitespace-nowrap">
                  <span class="ml-4">{{ menuLabel(m.key, m.label) }}</span>
                  <span class="text-xs text-base-content/40 ml-1 font-mono">{{ m.key }}</span>
                </td>
                <td v-for="r in mvRoles" :key="r" class="text-center">
                  <input
                    type="checkbox"
                    class="checkbox checkbox-sm"
                    :checked="mvCell(r, m).checked"
                    :disabled="mvCell(r, m).disabled"
                    :title="mvCell(r, m).title"
                    @change="(ev: Event) => toggleMenuVis(r, m.key, (ev.target as HTMLInputElement).checked)"
                  />
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Invite member (AppModal + useForm: email/name/initial password required) -->
    <AppModal :open="dlg" title="邀请人员" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">邮箱<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.email"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.email }"
            :aria-invalid="!!errors.email"
            :aria-describedby="errors.email ? 'err-email' : undefined"
          />
          <p v-if="errors.email" id="err-email" class="text-xs text-error mt-1" role="alert">{{ errors.email }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">姓名<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ errors.name }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">初始密码<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.password"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.password }"
            :aria-invalid="!!errors.password"
            :aria-describedby="errors.password ? 'err-password' : undefined"
          />
          <p v-if="errors.password" id="err-password" class="text-xs text-error mt-1" role="alert">{{ errors.password }}</p>
        </fieldset>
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
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>创建
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, promptDialog, confirmDialog } from '../ui/feedback'
import AppModal from '../ui/AppModal.vue'
import { useForm } from '../ui/useForm'
import { actionName, rbacDeniedText, groupName, menuLabel } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canOrg = computed(() => auth.can('org:write'))
const canMatrix = computed(() => auth.can('matrix:write'))
const orgDeniedText = rbacDeniedText(['org:write'])
const matrixDeniedText = rbacDeniedText(['matrix:write'])

const users = ref<any[]>([])
const matrix = ref<any[]>([])
const groups = ref<any[]>([])
const tab = ref<'users' | 'matrix' | 'menuvis'>('users')
const dlg = ref(false)
const saving = ref(false)

const { form, errors, run, reset } = useForm(
  {
    email: [{ type: 'required', msg: '请输入邮箱' }],
    name: [{ type: 'required', msg: '请输入姓名' }],
    password: [{ type: 'required', msg: '请输入初始密码' }],
  },
  { email: '', name: '', password: '', groups: ['开发'] },
)

// i18n DR3: matrix columns = English group keys (existing role_matrix.role values already migrated to English); header display goes through the dictionary
const roles = ['product', 'development', 'testing', 'operations', 'architect', 'admin']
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
  if (!canMatrix.value) return
  try { await api.put('/matrix', { role, action, allowed }); load() }
  catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Menu visibility tab (sidebar IA spec §12/D11, deny-only overlay) ----------
// Snapshot from GET /menu-visibility: menus (enabled registry rows), roles (column universe),
// overrides (deny-only rows), derived (pre-overlay visibility per cell — server mirrors VisibleMenus).
const mv = ref<any>(null)
const mvRoles = computed<string[]>(() => mv.value?.roles || [])
// Registry rows arrive ordered by (group, sort); bucket them into group segments for separator rows.
const mvGroups = computed(() => {
  const out: { name: string; menus: any[] }[] = []
  for (const m of mv.value?.menus || []) {
    const last = out[out.length - 1]
    if (last && last.name === m.group) last.menus.push(m)
    else out.push({ name: m.group, menus: [m] })
  }
  return out
})
// Group header labels (sidebar IA §2 groups; zh copy follows the sidebar's i18n menu.group.* keys).
const MENU_GROUP_TITLES: Record<string, string> = {
  'main.flow': '研发流程', 'main.design': '设计管理', 'main.kb': '知识库', 'main.materials': '物料管理',
  'settings.ai': 'AI 设置', 'settings.env': '组织与环境', main: '主页', settings: '设置',
}
const menuGroupTitle = (g: string) => MENU_GROUP_TITLES[g] || g

const mvDerived = (role: string, key: string) =>
  (mv.value?.derived || []).some((d: any) => d.role === role && d.menu_key === key && d.visible)
const mvOverride = (role: string, key: string) =>
  (mv.value?.overrides || []).some((o: any) => o.role === role && o.menu_key === key && o.hidden)

// Three-state semantics (spec §12): derived-invisible → disabled with guidance to the matrix tab;
// derived-visible + override hidden → unchecked but toggleable back (DELETE); otherwise checked
// toggleable (PUT hidden). The admin column is locked — is_admin bypasses the overlay entirely.
const mvCell = (role: string, m: any): { checked: boolean; disabled: boolean; title?: string } => {
  if (role === 'admin') return { checked: true, disabled: true, title: 'admin 始终可见全部菜单（豁免隐藏）' }
  if (!mvDerived(role, m.key)) {
    return {
      checked: false,
      disabled: true,
      title: `派生不可见：需「${actionName(m.required_action)}」权限，请到「角色 × 动作矩阵」授权`,
    }
  }
  return { checked: !mvOverride(role, m.key), disabled: !canMatrix.value }
}

async function loadMenuVis() {
  const { data } = await api.get('/menu-visibility')
  mv.value = data
}
function openMenuVis() {
  tab.value = 'menuvis'
  if (!mv.value) loadMenuVis().catch((e) => toast(errMsg(e), 'error'))
}

// Per-cell dirty save (spec §12): checked→unchecked PUTs a hidden row, unchecked(overridden)→checked
// DELETEs it; a failed write toasts and the snapshot reload rolls the checkbox back to server truth.
async function toggleMenuVis(role: string, key: string, checked: boolean) {
  if (!canMatrix.value) return
  try {
    if (checked) await api.delete(`/menu-visibility/${role}/${key}`)
    else await api.put('/menu-visibility', { role, menu_key: key, hidden: true })
    await loadMenuVis()
  } catch (e) {
    toast(errMsg(e), 'error')
    await loadMenuVis()
  }
}

async function resetMenuVis() {
  if (!canMatrix.value) return
  if (!(await confirmDialog('恢复全部菜单为默认可见？将清除所有隐藏设置。', '恢复全部默认'))) return
  try {
    await api.post('/menu-visibility/reset')
    toast('已恢复全部默认', 'success')
    await loadMenuVis()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
function openCreate() {
  if (!canOrg.value) return
  reset({ groups: ['开发'] })
  dlg.value = true
}
async function save() {
  await run(async () => {
    saving.value = true
    try {
      await api.post('/users', form)
      dlg.value = false
      load()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
async function editGroups(row: any) {
  if (!canOrg.value) return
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
  if (!canOrg.value) return
  const value = await promptDialog('新密码', `重置 ${row.name} 的密码`)
  if (value === null) return
  await api.post(`/users/${row.id}/password`, { password: value })
  toast('已重置', 'success')
}
async function del(row: any) {
  if (!canOrg.value) return
  if (!(await confirmDialog(`删除用户 ${row.name}？`))) return
  await api.delete(`/users/${row.id}`)
  load()
}
onMounted(load)
</script>
