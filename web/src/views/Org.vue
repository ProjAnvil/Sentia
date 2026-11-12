<template>
  <div>
    <div class="tabs tabs-bordered mb-4">
      <button class="tab" :class="{ 'tab-active': tab === 'users' }" @click="tab = 'users'">{{ t('org.usersTab') }}</button>
      <button class="tab" :class="{ 'tab-active': tab === 'matrix' }" @click="tab = 'matrix'">{{ t('org.matrixTab') }}</button>
      <button class="tab" :class="{ 'tab-active': tab === 'menuvis' }" @click="openMenuVis()">{{ t('org.menuVisTab') }}</button>
    </div>

    <div v-if="tab === 'users'">
      <div class="flex justify-end mb-3">
        <button
          class="btn btn-primary btn-sm"
          :class="{ 'btn-disabled': !canOrg }"
          :title="canOrg ? undefined : orgDeniedText"
          @click="openCreate"
        >{{ t('org.invite') }}</button>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <table class="table table-zebra">
          <thead><tr><th>{{ t('org.name') }}</th><th>{{ t('org.email') }}</th><th>{{ t('org.groups') }}</th><th>{{ t('org.activeGroup') }}</th><th>{{ t('org.admin') }}</th><th></th></tr></thead>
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
                <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canOrg }" :title="canOrg ? undefined : orgDeniedText" @click="editGroups(row)">{{ t('org.editGroups') }}</button>
                <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canOrg }" :title="canOrg ? undefined : orgDeniedText" @click="resetPwd(row)">{{ t('org.resetPwd') }}</button>
                <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canOrg }" :title="canOrg ? undefined : orgDeniedText" @click="del(row)">{{ t('org.del') }}</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else-if="tab === 'matrix'" class="card bg-base-100 shadow-sm">
      <table class="table table-zebra table-sm">
        <thead><tr><th>{{ t('org.action') }}</th><th v-for="g in roles" :key="g" class="text-center">{{ groupName(g) }}</th></tr></thead>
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
        >{{ t('org.resetAll') }}</button>
      </div>
      <div class="overflow-x-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>{{ t('org.menu') }}</th><th v-for="r in mvRoles" :key="r" class="text-center">{{ groupName(r) }}</th></tr></thead>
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
    <AppModal :open="dlg" :title="t('org.invite')" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('org.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('org.email') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.email"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.email }"
            :aria-invalid="!!errors.email"
            :aria-describedby="errors.email ? 'err-email' : undefined"
          />
          <p v-if="errors.email" id="err-email" class="text-xs text-error mt-1" role="alert">{{ t('org.errEmail') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('org.name') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('org.errName') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('org.initialPassword') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.password"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.password }"
            :aria-invalid="!!errors.password"
            :aria-describedby="errors.password ? 'err-password' : undefined"
          />
          <p v-if="errors.password" id="err-password" class="text-xs text-error mt-1" role="alert">{{ t('org.errPassword') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('org.groups') }}</legend>
          <div class="flex gap-3 flex-wrap">
            <label v-for="g in groupNames" :key="g" class="label cursor-pointer gap-1">
              <input v-model="form.groups" type="checkbox" class="checkbox checkbox-sm" :value="g" />
              <span class="label-text text-sm">{{ g }}</span>
            </label>
          </div>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('org.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('org.create') }}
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
    // msgs are truthy markers; display copy comes from t('org.err*') in the template (locale-safe)
    email: [{ type: 'required', msg: 'email' }],
    name: [{ type: 'required', msg: 'name' }],
    password: [{ type: 'required', msg: 'password' }],
  },
  // '开发' is a DB group name (demo seed), not UI copy — it must reference the group by its stored name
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
// Group header labels (sidebar IA §2 groups) ride the org.menuGroup.* dictionary keys
const MENU_GROUP_KEYS: Record<string, string> = {
  'main.flow': 'org.menuGroup.flow', 'main.design': 'org.menuGroup.design',
  'main.kb': 'org.menuGroup.kb', 'main.materials': 'org.menuGroup.materials',
  'settings.ai': 'org.menuGroup.ai', 'settings.env': 'org.menuGroup.env',
  main: 'org.menuGroup.home', settings: 'org.menuGroup.settings',
}
const menuGroupTitle = (g: string) => {
  const key = MENU_GROUP_KEYS[g]
  return key ? t(key) : g
}

const mvDerived = (role: string, key: string) =>
  (mv.value?.derived || []).some((d: any) => d.role === role && d.menu_key === key && d.visible)
const mvOverride = (role: string, key: string) =>
  (mv.value?.overrides || []).some((o: any) => o.role === role && o.menu_key === key && o.hidden)

// Three-state semantics (spec §12): derived-invisible → disabled with guidance to the matrix tab;
// derived-visible + override hidden → unchecked but toggleable back (DELETE); otherwise checked
// toggleable (PUT hidden). The admin column is locked — is_admin bypasses the overlay entirely.
const mvCell = (role: string, m: any): { checked: boolean; disabled: boolean; title?: string } => {
  if (role === 'admin') return { checked: true, disabled: true, title: t('org.mvAdminTitle') }
  if (!mvDerived(role, m.key)) {
    return {
      checked: false,
      disabled: true,
      title: t('org.mvDerivedHidden', { action: actionName(m.required_action) }),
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
  if (!(await confirmDialog(t('org.mvResetConfirm'), t('org.resetAll')))) return
  try {
    await api.post('/menu-visibility/reset')
    toast(t('org.mvResetDone'), 'success')
    await loadMenuVis()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
function openCreate() {
  if (!canOrg.value) return
  // '开发' again references the DB group name, not copy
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
  const value = await promptDialog(t('org.editGroupsLabel', { sep: '|' }), t('org.editGroupsTitle', { name: row.name }), row.groups || '')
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
  const value = await promptDialog(t('org.newPassword'), t('org.resetPwdTitle', { name: row.name }))
  if (value === null) return
  await api.post(`/users/${row.id}/password`, { password: value })
  toast(t('org.resetDone'), 'success')
}
async function del(row: any) {
  if (!canOrg.value) return
  if (!(await confirmDialog(t('org.deleteConfirm', { name: row.name })))) return
  await api.delete(`/users/${row.id}`)
  load()
}
onMounted(load)
</script>
