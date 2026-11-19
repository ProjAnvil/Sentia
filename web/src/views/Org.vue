<template>
  <div>
    <!-- ARIA tabs (review #15): Plugins.vue already uses the role=tab pattern; arrow keys
         roam focus, roving tabindex follows the daisyUI tab-active styling. -->
    <div class="tabs tabs-bordered mb-4" role="tablist" :aria-label="t('org.tabsLabel')" @keydown="onTabKeydown">
      <button role="tab" class="tab" :class="{ 'tab-active': tab === 'users' }" :aria-selected="tab === 'users'" :tabindex="tab === 'users' ? 0 : -1" @click="tab = 'users'">{{ t('org.usersTab') }}</button>
      <button role="tab" class="tab" :class="{ 'tab-active': tab === 'matrix' }" :aria-selected="tab === 'matrix'" :tabindex="tab === 'matrix' ? 0 : -1" @click="tab = 'matrix'">{{ t('org.matrixTab') }}</button>
      <button role="tab" class="tab" :class="{ 'tab-active': tab === 'menuvis' }" :aria-selected="tab === 'menuvis'" :tabindex="tab === 'menuvis' ? 0 : -1" @click="openMenuVis()">{{ t('org.menuVisTab') }}</button>
    </div>

    <div v-if="tab === 'users'">
      <!-- Four-state contract (review #2): users GET failure previously rendered an empty
           table — migrated to useAsyncPage; the banner below stays gated on loaded data. -->
      <PageSkeleton v-if="loading" variant="table" :count="4" />
      <ErrorState v-else-if="error" :error="error" @retry="reload" />
      <template v-else>
      <!-- Empty-state guide (onboarding spec UI §4.4): only the bootstrap admin
           exists. Gated on users being loaded so populated orgs never see the
           banner flash before the first GET resolves (review M7). -->
      <div v-if="users.length > 0 && nonAdminCount === 0" role="status" class="alert alert-info text-sm mb-3">
        <span>{{ t('org.emptyGuide') }}</span>
      </div>
      <div class="flex justify-end mb-3 gap-2">
        <DeniedButton
          class="btn btn-sm"
          :denied="!canOrg"
          :denied-reason="orgDeniedText"
          data-testid="org-preset-open"
          @click="presetDlg = true"
        >{{ t('org.presetBtn') }}</DeniedButton>
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canOrg"
          :denied-reason="orgDeniedText"
          @click="openCreate"
        >{{ t('org.invite') }}</DeniedButton>
      </div>
      <div class="card bg-base-100 shadow-sm overflow-x-auto">
        <table data-testid="org-users-table" class="table table-zebra">
          <thead><tr><th>{{ t('org.name') }}</th><th>{{ t('org.email') }}</th><th>{{ t('org.groups') }}</th><th>{{ t('org.activeGroup') }}</th><th>{{ t('org.admin') }}</th><th>{{ t('org.credentialStatus') }}</th><th></th></tr></thead>
          <tbody>
            <tr v-for="row in users" :key="row.id">
              <td><span class="inline-flex items-center gap-1.5"><UserAvatar :name="row.name" size="sm" /><span>{{ row.name }}</span></span></td>
              <td>{{ row.email }}</td>
              <td>
                <span v-for="g in (row.groups || '').split('|').filter(Boolean)" :key="g" class="badge badge-xs badge-ghost mr-1">{{ g }}</span>
              </td>
              <td>{{ row.active_group }}</td>
              <td><span v-if="row.is_admin" class="badge badge-xs badge-error">admin</span></td>
              <td><CredentialCell :user-id="row.id" :state="row.credential_state || 'normal'" /></td>
              <td class="text-right whitespace-nowrap">
                <DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canOrg" :denied-reason="orgDeniedText" @click="editGroups(row)">{{ t('org.editGroups') }}</DeniedButton>
                <DeniedButton class="btn btn-xs btn-ghost" :denied="!canOrg" :denied-reason="orgDeniedText" @click="resetPwd(row)">{{ t('org.resetPwd') }}</DeniedButton>
                <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canOrg" :denied-reason="orgDeniedText" @click="del(row)">{{ t('org.del') }}</DeniedButton>
              </td>
            </tr>
            <tr v-if="!users.length"><td colspan="7" class="text-center text-base-content/40 py-8">{{ t('org.noUsers') }}</td></tr>
          </tbody>
        </table>
      </div>
      </template>
    </div>

    <div v-else-if="tab === 'matrix'" class="card bg-base-100 shadow-sm overflow-x-auto">
      <!-- Final review M-4: a failed page load used to render a header-only empty matrix
           here (error read as "no data" again). Empty state mirrors the users tab. -->
      <div v-if="!actions.length" class="text-center text-base-content/40 py-8">{{ t('org.noUsers') }}</div>
      <table v-else class="table table-zebra table-sm">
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
        <DeniedButton
          class="btn btn-sm"
          :denied="!canMatrix"
          :denied-reason="matrixDeniedText"
          @click="resetMenuVis"
        >{{ t('org.resetAll') }}</DeniedButton>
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

    <!-- Invite member (onboarding UI spec §4.5): auto-generate by default, manual
         password folded into an advanced section; success reveals the credentials
         once inside the modal before it closes. -->
    <AppModal :open="dlg" :title="t('org.invite')" data-testid="org-invite-modal" @close="closeInvite">
      <div v-if="!createdCred" class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('org.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('org.email') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.email"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.email }"
            :aria-invalid="!!errors.email"
            :aria-describedby="errors.email ? 'err-email' : undefined"
            data-testid="org-invite-email-input"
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
            data-testid="org-invite-name-input"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('org.errName') }}</p>
        </fieldset>
        <fieldset class="fieldset border-t border-base-200 pt-2">
          <label class="label cursor-pointer gap-2 justify-start" data-testid="org-invite-autogen-toggle">
            <input v-model="autoGen" type="checkbox" class="toggle toggle-sm" />
            <span class="label-text text-sm">{{ t('org.inviteAutoGenLabel') }}</span>
            <span class="label-text text-xs text-base-content/50">{{ t('org.inviteAutoGen') }}</span>
          </label>
        </fieldset>
        <fieldset v-if="!autoGen" class="fieldset">
          <legend class="fieldset-legend text-xs">{{ t('org.inviteManualAdvanced') }}</legend>
          <input
            v-model="form.password"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.password }"
            :aria-invalid="!!errors.password"
            :aria-describedby="errors.password ? 'err-password' : undefined"
            data-testid="org-invite-manual-input"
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

      <!-- Created state: the generated credentials are shown exactly once here -->
      <div v-else class="space-y-3" data-testid="org-invite-created">
        <div role="status" class="alert alert-success text-sm">
          <span>{{ t('org.inviteCreatedHint') }}</span>
        </div>
        <table class="table table-sm">
          <tbody>
            <tr>
              <td class="w-24">{{ t('org.email') }}</td>
              <td>{{ createdCred.email }}</td>
            </tr>
            <tr>
              <td>{{ t('org.initialPassword') }}</td>
              <td class="font-mono text-xs" data-testid="org-invite-created-password">{{ createdCred.password }}</td>
            </tr>
          </tbody>
        </table>
        <button class="btn btn-outline btn-sm w-full" @click="copyCreated">{{ t('common.copy') }}</button>
      </div>

      <div class="modal-action">
        <button class="btn" @click="closeInvite">{{ createdCred ? t('common.ok') : t('org.cancel') }}</button>
        <button v-if="!createdCred" class="btn btn-primary" :disabled="saving" data-testid="org-invite-create" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('org.create') }}
        </button>
      </div>
    </AppModal>

    <!-- Provision by role (onboarding spec UI §4.4): the preset panel in a modal
         host — the re-entry point after the wizard was skipped. -->
    <AppModal :open="presetDlg" :title="t('org.presetBtn')" @close="presetDlg = false">
      <PresetProvision @finish="onPresetFinish" />
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, promptDialog, confirmDialog } from '../ui/feedback'
import AppModal from '../ui/AppModal.vue'
import CredentialCell from '../ui/CredentialCell.vue'
import PresetProvision from '../ui/PresetProvision.vue'
import PageSkeleton from '../ui/PageSkeleton.vue'
import UserAvatar from '../ui/UserAvatar.vue'
import ErrorState from '../ui/ErrorState.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useAsyncPage } from '../ui/useAsyncPage'
import { copyText } from '../ui/clipboard'
import { useForm } from '../ui/useForm'
import { actionName, rbacDeniedText, groupName, menuLabel } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canOrg = computed(() => auth.can('org:write'))
const canMatrix = computed(() => auth.can('matrix:write'))
const orgDeniedText = rbacDeniedText(['org:write'])
const matrixDeniedText = rbacDeniedText(['matrix:write'])

// Four-state data source (review #2): the three base GETs are page-level per the
// useAsyncPage contract (_silent — failures surface via ErrorState, not toasts).
interface OrgPageData { users: any[]; matrix: any[]; groups: any[] }
const { data, loading, error, reload } = useAsyncPage<OrgPageData>(async () => {
  const [{ data: u }, { data: m }, { data: g }] = await Promise.all([
    api.get('/users', { _silent: true }),
    api.get('/matrix', { _silent: true }),
    api.get('/groups', { _silent: true }),
  ])
  return { users: u || [], matrix: m || [], groups: g || [] }
})
const users = computed(() => data.value?.users || [])
const matrix = computed(() => data.value?.matrix || [])
const groups = computed(() => data.value?.groups || [])
const tab = ref<'users' | 'matrix' | 'menuvis'>('users')
// Roving tabindex support (review #15): ArrowLeft/Right move between the three tabs.
const TAB_ORDER = ['users', 'matrix', 'menuvis'] as const
function onTabKeydown(e: KeyboardEvent) {
  const idx = TAB_ORDER.indexOf(tab.value)
  const delta = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
  if (!delta) return
  e.preventDefault()
  // Capture currentTarget synchronously — it is nulled after event dispatch, so reading
  // it inside rAF was always null and focus never moved (final review I-1).
  const list = e.currentTarget as HTMLElement
  const next = TAB_ORDER[(idx + delta + TAB_ORDER.length) % TAB_ORDER.length]
  tab.value = next
  if (next === 'menuvis') openMenuVis()
  // Focus the newly active tab once Vue re-renders tabindex (microtask < rAF)
  requestAnimationFrame(() => {
    list?.querySelector<HTMLElement>('[tabindex="0"]')?.focus()
  })
}
const dlg = ref(false)
const saving = ref(false)
// Onboarding spec UI §4.4/§4.5: preset modal host + invite autogen state
const presetDlg = ref(false)
const autoGen = ref(true)
const createdCred = ref<{ email: string; password: string } | null>(null)
const nonAdminCount = computed(() => users.value.filter((u: any) => !u.is_admin).length)

const { form, errors, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('org.err*') in the template (locale-safe)
    email: [{ type: 'required', msg: 'email' }],
    name: [{ type: 'required', msg: 'name' }],
    // With autogen on (default) there is no password input — the rule must be
    // conditional or run() silently blocks the whole submit (review C1).
    password: [{ type: 'custom', msg: 'password', check: () => autoGen.value || String(form.password).trim() !== '' }],
  },
  // '开发' is a DB group name (demo seed), not UI copy — it must reference the group by its stored name
  { email: '', name: '', password: '', groups: ['开发'] },
)

// i18n DR3: matrix columns = English group keys (existing role_matrix.role values already migrated to English); header display goes through the dictionary
const roles = ['product', 'development', 'testing', 'operations', 'architect', 'admin']
const groupNames = computed(() => groups.value.map((g) => g.name))
const actions = computed(() => [...new Set(matrix.value.map((m: any) => m.action))].sort())

const isAllowed = (role: string, action: string) =>
  matrix.value.some((m: any) => m.role === role && m.action === action && m.allowed)

async function toggle(role: string, action: string, allowed: boolean) {
  if (!canMatrix.value) return
  try { await api.put('/matrix', { role, action, allowed }); reload() }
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
// Group header labels (sidebar IA 2026-11-19 groups) ride the org.menuGroup.* dictionary keys
const MENU_GROUP_KEYS: Record<string, string> = {
  'main.flagship': 'org.menuGroup.flagship',
  'main.product': 'org.menuGroup.product', 'main.dev': 'org.menuGroup.dev',
  'main.test': 'org.menuGroup.test', 'main.ops': 'org.menuGroup.ops', 'main.meta': 'org.menuGroup.meta',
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
  if (!(await confirmDialog(t('org.mvResetConfirm'), t('org.resetAll'), { tone: 'danger' }))) return
  try {
    await api.post('/menu-visibility/reset')
    toast(t('org.mvResetDone'), 'success')
    await loadMenuVis()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}
// The button-only handlers carry no permission guard: their entries are DeniedButtons,
// which intercept a denied click with an explaining toast first (disabled-semantics matrix).
// The matrix/menu-vis checkbox handlers keep their guards — inputs use a real :disabled.
function openCreate() {
  // Default group = first of the server's group list: demo seeds use the
  // Chinese display name ('开发') while a cold install seeds English keys
  // (product/…), so hardcoding either breaks the other (review C1, layer 2).
  reset({ groups: groupNames.value.length ? [groupNames.value[0]] : [] })
  autoGen.value = true
  createdCred.value = null
  dlg.value = true
}

// With autogen on, the password field is skipped entirely and the server
// generates; the response echoes the plaintext exactly once (spec §6.2).
async function save() {
  await run(async () => {
    saving.value = true
    try {
      const body: Record<string, unknown> = {
        email: form.email,
        name: form.name,
        groups: form.groups,
        generate_password: autoGen.value,
      }
      if (!autoGen.value) body.password = form.password
      const { data } = await api.post('/users', body)
      if (autoGen.value && data.initial_password) {
        createdCred.value = { email: form.email, password: data.initial_password }
      } else {
        dlg.value = false
      }
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}

function closeInvite() {
  dlg.value = false
  createdCred.value = null
}

async function copyCreated() {
  if (!createdCred.value) return
  const text = `${createdCred.value.email} / ${createdCred.value.password}`
  const ok = await copyText(text)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

function onPresetFinish(rows: Array<{ email: string }>) {
  presetDlg.value = false
  reload()
  // UI spec §4.4: provisioning from the members page toasts the outcome too.
  if (rows.length) toast(t('preset.toastCreated', { n: rows.length }), 'success')
}
async function editGroups(row: any) {
  const value = await promptDialog(t('org.editGroupsLabel', { sep: '|' }), t('org.editGroupsTitle', { name: row.name }), row.groups || '')
  if (value === null) return
  const wanted = value.split('|').filter(Boolean)
  const current = (row.groups || '').split('|').filter(Boolean)
  try {
    for (const g of groupNames.value) {
      const should = wanted.includes(g)
      const has = current.includes(g)
      if (should !== has) await api.post(`/users/${row.id}/groups`, { group: g, member: should })
    }
  } catch { /* errors already toasted uniformly by the http interceptor */ }
  reload()
}
// Reset = reissue an initial password (spec §6.2): the server mints a fresh
// mnemonic, the member returns to init; the plaintext shows in the toast once
// and stays viewable via the credential cell until first-login completion.
async function resetPwd(row: any) {
  if (!(await confirmDialog(t('org.resetPwdTitle', { name: row.name }), undefined, { tone: 'danger' }))) return
  try {
    const { data } = await api.post(`/users/${row.id}/password`, { generate_password: true })
    toast(`${t('org.resetDone')} ${data.initial_password}`, 'success')
    reload()
  } catch (e) { toast(errMsg(e), 'error', e?.code) }
}
async function del(row: any) {
  if (!(await confirmDialog(t('org.deleteConfirm', { name: row.name }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/users/${row.id}`)
  } catch { /* errors already toasted uniformly by the http interceptor (e.g. 403) */ }
  reload()
}
</script>
