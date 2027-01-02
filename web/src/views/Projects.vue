<template>
  <div>
    <ReadOnlyBanner :visible="!canWrite" />
    <div class="flex justify-end mb-3">
      <DeniedButton
        class="btn btn-primary btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('proj.create') }}</DeniedButton>
    </div>

    <!-- Multi-select review (2026-12-07 ruling): rows carry no action buttons.
         Edit / members are single-selection actions; delete runs on the whole
         selection through one danger confirm. -->
    <BulkActionBar
      :count="selection.count.value"
      :busy="bulkBusy"
      :done="bulkDone"
      :total="bulkTotal"
      @clear="selection.clear()"
    >
      <template #hint>
        <span v-if="selection.count.value > 1" class="text-xs text-base-content/50">{{ t('bulk.singleOnlyHint') }}</span>
      </template>
      <DeniedButton
        class="btn btn-sm"
        :denied="!canEditSelection"
        :denied-reason="ownerDeniedText"
        :disabled="bulkBusy || selection.count.value !== 1"
        data-testid="proj-bulk-edit"
        @click="bulkEdit"
      >{{ t('proj.edit') }}</DeniedButton>
      <button
        class="btn btn-sm"
        :disabled="bulkBusy || selection.count.value !== 1"
        data-testid="proj-bulk-members"
        @click="bulkMembers"
      >{{ t('proj.members') }}</button>
      <DeniedButton
        class="btn btn-ghost btn-sm text-error"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="bulkBusy"
        data-testid="proj-bulk-delete"
        @click="bulkDelete"
      >{{ t('proj.del') }}</DeniedButton>
    </BulkActionBar>
    <!-- Four-state contract (review #2): failure previously rendered as the empty-guide row,
         misleading an outage for "no data". Skeleton/error wrap the table; empty guide only
         renders when a successful load returned zero rows. -->
    <PageSkeleton v-if="loading" variant="table" :count="4" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />
    <div v-else class="card bg-base-100 shadow-sm overflow-x-auto table-card-rows">
      <table class="table table-zebra">
        <thead><tr>
          <th scope="col" class="w-10 selection-cell">
            <SelectionCheckbox
              :checked="selection.allSelected.value"
              :indeterminate="selection.someSelected.value"
              :label="t('bulk.selectAllAria')"
              :disabled="!pageRows.length"
              data-testid="proj-select-all"
              @toggle="selection.toggleAll()"
            />
          </th>
          <th>{{ t('common.colKey') }}</th><th>{{ t('proj.colName') }}</th><th>{{ t('proj.colGroup') }}</th><th>{{ t('proj.colFeatureCount') }}</th><th>{{ t('proj.colRepoCount') }}</th>
        </tr></thead>
        <tbody>
          <tr v-if="!list.length"><td colspan="6" class="text-center text-base-content/40 py-8">{{ t('proj.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('proj.create') }}</DeniedButton></td></tr>
          <tr
            v-for="row in list"
            :key="row.id"
            :class="[row.id === highlightId ? 'ring-1 ring-primary bg-primary/10' : '', selection.isSelected(row) ? 'bg-primary/5' : '']"
            :data-highlight="row.id === highlightId || undefined"
            :data-selected="selection.isSelected(row) || undefined"
          >
            <td class="w-10 selection-cell" data-label="">
              <SelectionCheckbox
                :checked="selection.isSelected(row)"
                :label="t('bulk.selectRowAria', { name: row.name })"
                :data-testid="`proj-select-${row.id}`"
                @toggle="(shift) => selection.toggle(row, shift)"
              />
            </td>
            <td :data-label="t('common.colKey')">
              <!-- key badge: click copies (also the jumpEntity project target locator) -->
              <button
                class="badge badge-ghost badge-sm font-mono cursor-pointer"
                :title="t('common.copyKey', { key: row.key })"
                :aria-label="t('common.copyKey', { key: row.key })"
                @click="copyKey(row.key)"
              >{{ row.key || `#${row.id}` }}</button>
            </td>
            <td :data-label="t('proj.colName')">
              <!-- project home (/projects/:pkey) — the shareable detail page (human-key cutover) -->
              <router-link v-if="row.key" class="link link-hover" :to="`/projects/${row.key}`">{{ row.name }}</router-link>
              <template v-else>{{ row.name }}</template>
            </td>
            <td :data-label="t('proj.colGroup')">{{ row.group_name }}</td>
            <td :data-label="t('proj.colFeatureCount')" class="tabular-nums">{{ row.feature_count }}</td>
            <td :data-label="t('proj.colRepoCount')">
              <!-- Repo count is clickable: jumps to Repos with ?project= (the Layout syncer adopts it as the global scope, §4.2) -->
              <button class="link link-hover" :title="t('proj.viewRepos', { name: row.name })" @click="goRepos(row)">{{ row.repo_count }}</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <AppModal :open="dlg" :title="form.id ? t('proj.editTitle') : t('proj.create')" @close="dlg = false">
      <div class="flex flex-col gap-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('proj.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('proj.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('proj.errName') }}</p>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('proj.descLegend') }}</legend><textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea></fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('proj.colGroup') }}</legend>
          <select v-model="form.group_name" class="select select-bordered w-full">
            <option v-for="g in groups" :key="g.name" :value="g.name">{{ g.name }}</option>
          </select>
        </fieldset>
        <!-- P2-5: native date inputs + end ≥ start validation -->
        <div class="grid grid-cols-12 cols-1 sm:cols-2 gap-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('proj.start') }}</legend><input v-model="form.start_date" type="date" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('proj.end') }}</legend>
            <input
              v-model="form.end_date" type="date"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.end_date }"
              :aria-invalid="!!errors.end_date"
              :aria-describedby="errors.end_date ? 'err-end_date' : undefined"
            />
            <p v-if="errors.end_date" id="err-end_date" class="text-xs text-error mt-1" role="alert">{{ t('proj.errDateOrder') }}</p>
          </fieldset>
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('proj.save') }}
        </button>
      </div>
    </AppModal>

    <AppModal :open="memberDlg" :title="memberProject ? t('proj.membersTitle', { name: memberProject.name }) : t('proj.membersLabel')" @close="memberDlg = false">
      <div class="overflow-x-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>{{ t('proj.colUserName') }}</th><th>{{ t('proj.colRole') }}</th><th>{{ t('proj.colLead') }}</th><th></th></tr></thead>
          <tbody>
            <tr v-for="m in members" :key="m.user_id">
              <td>{{ m.user?.name || `#${m.user_id}` }}</td>
              <td>
                <!-- Role: owners/sysadmins may change a member's project role in place -->
                <select
                  v-if="isOwner(memberProject)"
                  :data-testid="`proj-member-role-${m.user_id}`"
                  class="select select-bordered select-xs"
                  :value="m.role"
                  :aria-label="t('proj.colRole')"
                  @change="setMemberRole(m, ($event.target as HTMLSelectElement).value)"
                ><option v-for="r in memberRoles" :key="r" :value="r">{{ t(`proj.role_${r}`) }}</option></select>
                <span v-else class="badge badge-sm badge-ghost">{{ t(`proj.role_${m.role}`) }}</span>
              </td>
              <td>
                <!-- Function lead (2026-11-20): per-project designation, owner-only -->
                <select
                  v-if="isOwner(memberProject)"
                  :data-testid="`proj-member-lead-${m.user_id}`"
                  class="select select-bordered select-xs"
                  :value="m.lead_group || ''"
                  :aria-label="t('proj.colLead')"
                  @change="setMemberLead(m, ($event.target as HTMLSelectElement).value)"
                >
                  <option value="">{{ t('proj.leadNone') }}</option>
                  <option v-for="lg in leadGroups" :key="lg" :value="lg">{{ t(`proj.lead_${lg}`) }}</option>
                </select>
                <span v-else-if="m.lead_group" class="badge badge-sm badge-success badge-ghost">{{ t(`proj.lead_${m.lead_group}`) }}</span>
                <span v-else class="text-base-content/40">—</span>
              </td>
              <td class="text-right">
                <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canManageMembers" :denied-reason="deniedText" @click="removeMember(m)">{{ t('proj.removeBtn') }}</DeniedButton>
              </td>
            </tr>
            <tr v-if="membersLoading"><td colspan="4" class="text-center py-4"><span class="loading loading-sm"></span></td></tr>
            <tr v-else-if="!members.length"><td colspan="4" class="text-center opacity-50">{{ t('proj.noMembers') }}</td></tr>
          </tbody>
        </table>
      </div>
      <div class="divider text-xs my-2">{{ t('proj.addMember') }}</div>
      <div class="grid grid-cols-12 gap-2 items-end">
        <fieldset class="fieldset col-span-12 md:col-span-5">
          <legend class="fieldset-legend">{{ t('proj.userLegend') }}</legend>
          <select v-model="memberForm.user_id" class="select select-bordered w-full">
            <option disabled value="">{{ t('proj.pickUser') }}</option>
            <option v-for="u in candidateUsers" :key="u.id" :value="u.id">{{ u.name }}（{{ u.email }}）</option>
          </select>
        </fieldset>
        <fieldset class="fieldset col-span-12 md:col-span-5">
          <legend class="fieldset-legend">{{ t('proj.colRole') }}</legend>
          <select v-model="memberForm.role" class="select select-bordered w-full">
            <option v-for="r in memberRoles" :key="r" :value="r">{{ t(`proj.role_${r}`) }}</option>
          </select>
        </fieldset>
        <DeniedButton class="btn btn-primary col-span-12 md:col-span-2" :denied="!canManageMembers" :denied-reason="deniedText" @click="addMember">{{ t('proj.addBtn') }}</DeniedButton>
      </div>
      <div class="modal-action">
        <button class="btn" @click="memberDlg = false">{{ t('proj.close') }}</button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import ReadOnlyBanner from '../ui/ReadOnlyBanner.vue'
import { copyText } from '../ui/clipboard'
import AppModal from '../ui/AppModal.vue'
import PageSkeleton from '../ui/PageSkeleton.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import BulkActionBar from '../ui/BulkActionBar.vue'
import SelectionCheckbox from '../ui/SelectionCheckbox.vue'
import { useBulkSelection } from '../ui/useBulkSelection'
import ErrorState from '../ui/ErrorState.vue'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useForm } from '../ui/useForm'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'

const { t } = useI18n()
const auth = useAuth()
const projectStore = useProject()
const route = useRoute()
const router = useRouter()

// P1-7 jump targeting (project entity target page): row highlight + scroll; query cleared after consumption (?project= kept).
// Human-key cutover: ?focus= arrives as the project KEY — rows land async, so the key → row.id
// resolution runs once the list is in (unresolvable key = highlight silently skipped, jump.ts degrade semantics).
const highlightId = ref<number | null>(null)
const focusKey = ref('')
let highlightTimer: ReturnType<typeof setTimeout> | null = null
onMounted(() => {
  const f = route.query.focus
  const key = String(Array.isArray(f) ? f[0] : f || '')
  if (key) {
    focusKey.value = key
    const rest = { ...route.query }
    delete rest.focus
    delete rest.keyword
    router.replace({ query: rest })
  }
})
onUnmounted(() => {
  if (highlightTimer) clearTimeout(highlightTimer)
})
// Backend project writes (create/update/delete) require material:write (sidebar IA §3/D4
// moved project CRUD out of feature:write; this gate lagged and let product-role users
// open the form only to hit a 403 toast — caught by the e2e baseline repair batch).
const canWrite = computed(() => auth.can('material:write'))
const deniedText = rbacDeniedText(['material:write'])

// Project ownership (2026-11-20 ruling): the creator/admin owns the project's content and
// configuration; rows carry my_role from the backend. The edit gate and the in-modal
// role/lead selects hang off this; material:write keeps create/delete only.
const isAdmin = computed(() => !!auth.user?.is_admin)
function isOwner(row: any): boolean {
  return !!row && (isAdmin.value || row.my_role === 'owner')
}
const ownerDeniedText = computed(() => t('proj.ownerDenied'))
// Member add/remove follows the org:write overlay (owner/maintainer) — an owner without
// material:write still manages their project's members.
const canManageMembers = computed(() => isOwner(memberProject.value) || canWrite.value)
const memberRoles = ['owner', 'maintainer', 'member']
const leadGroups = ['product', 'development', 'testing', 'operations']

// Four-state data source (review #2): _silent per the useAsyncPage contract — failures
// surface through ErrorState, not toasts. list/groups read off the page data.
const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: p }, { data: g }] = await Promise.all([
    api.get('/projects', { _silent: true }),
    api.get('/groups', { _silent: true }),
  ])
  // After the project set changes (create/delete), sync the top-bar switcher dropdown
  projectStore.ensureLoaded(true)
  return { list: p || [], groups: g || [] }
})
const list = computed(() => data.value?.list || [])
const groups = computed(() => data.value?.groups || [])

// Multi-select review (2026-12-07 ruling): Projects renders the whole list (no
// pagination), so the selection model watches a plain mirror of `list`. A reload
// swaps the array and clips ids that left the visible set.
const pageRows = ref<any[]>([])
watch(list, (rows) => { pageRows.value = rows as any[] }, { immediate: true })
const selection = useBulkSelection<any>({ rows: pageRows })
const bulkBusy = ref(false)
const bulkDone = ref(0)
const bulkTotal = ref(0)
// Edit and members are single-selection dialogs; delete acts on the whole set.
const singleRow = computed(() => (selection.count.value === 1 ? selection.selectedRows.value[0] : null))
const canEditSelection = computed(() => !!singleRow.value && isOwner(singleRow.value))
// ?focus=<key> → row highlight (declared after list: the watcher needs it live; immediate
// covers the data-already-landed race, one-shot after a successful resolution)
watch(list, (rows) => {
  if (!focusKey.value || !rows?.length) return
  const row = rows.find((r) => String(r.key || '') === focusKey.value)
  if (!row) return
  focusKey.value = ''
  highlightId.value = row.id
  nextTick(() => document.querySelector('[data-highlight]')?.scrollIntoView({ block: 'center' }))
  highlightTimer = setTimeout(() => (highlightId.value = null), 2500)
}, { immediate: true })
const dlg = ref(false)
const saving = ref(false)

// Member management (C3)
const memberDlg = ref(false)
const memberProject = ref<any>(null)
const members = ref<any[]>([])
const users = ref<any[]>([])
// Review #9: the empty row used to flash while the fetch was in flight — gate it on load state
const membersLoading = ref(false)
const memberForm = ref<{ user_id: number | ''; role: string }>({ user_id: '', role: 'member' })
// The dropdown lists only non-members, avoiding a silent upsert role change on selection
const candidateUsers = computed(() =>
  users.value.filter((u: any) => !members.value.some((m: any) => m.user_id === u.id)),
)

// A3: name required; end ≥ start (custom)
// msgs are truthy markers; display copy comes from t('proj.err*') in the template (locale-safe)
const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: 'name' }],
    end_date: [
      {
        type: 'custom',
        msg: 'date-order',
        check: (_v: string, f: any) => !f.start_date || !f.end_date || f.end_date >= f.start_date,
      },
    ],
  },
  // This is the DB group-name seed value (matches GET /groups rows), not display copy; left verbatim like the Org.vue ruling
  { id: null as number | null, name: '', description: '', group_name: '开发', start_date: '', end_date: '' },
)

// Jump to that project's repo list: ?project=<key> is adopted by the Layout syncer as the globally selected project (§4.2)
function goRepos(row: any) {
  if (!row.key) return
  router.push({ path: '/materials/repos', query: { project: String(row.key) } })
}
// Key badge copy affordance (same contract as the Features list)
async function copyKey(key?: string) {
  if (!key) return
  const ok = await copyText(key)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}
// No permission guards: every write entry is a DeniedButton, which intercepts a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
function openCreate() {
  // The fallback matches the DB group-name seed (see the useForm initial-state ruling)
  reset({ group_name: groups.value[0]?.name || '开发' })
  dlg.value = true
}
function openEdit(row: any) {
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
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
// Selection-driven writes. Edit / members open the single selected project;
// delete runs a serial queue so one failure never stops the rest, and failed
// rows stay selected for a retry.
function bulkEdit() {
  if (bulkBusy.value || selection.count.value !== 1) return
  const row = singleRow.value
  if (row) openEdit(row)
}
function bulkMembers() {
  if (bulkBusy.value || selection.count.value !== 1) return
  const row = singleRow.value
  if (row) openMembers(row)
}
async function runBulk(task: (row: any) => Promise<void>) {
  const rows = selection.selectedRows.value.slice()
  if (!rows.length) return { ok: 0, fail: 0 }
  bulkBusy.value = true
  bulkDone.value = 0
  bulkTotal.value = rows.length
  let ok = 0
  let fail = 0
  try {
    for (const row of rows) {
      try {
        await task(row)
        ok++
        selection.selectedKeys.delete(row.id)
      } catch { fail++ /* errors already toasted uniformly by the http interceptor */ }
      bulkDone.value++
    }
  } finally {
    bulkBusy.value = false
    bulkDone.value = 0
    bulkTotal.value = 0
    reload()
  }
  return { ok, fail }
}
async function bulkDelete() {
  if (!canWrite.value || bulkBusy.value) return
  const rows = selection.selectedRows.value.slice()
  if (!rows.length) return
  const confirmed = await confirmDialog(
    t('bulk.deleteConfirmN', { n: rows.length }),
    undefined,
    { confirmText: t('proj.del'), tone: 'danger' },
  )
  if (!confirmed) return
  const { ok, fail } = await runBulk((row) => api.delete(`/projects/${row.id}`))
  if (!ok && !fail) return
  if (fail) toast(t('bulk.partialDone', { ok, fail }), 'warning')
  else toast(t('bulk.allDone', { n: ok }), 'success')
}

async function openMembers(row: any) {
  memberProject.value = row
  memberForm.value = { user_id: '', role: 'member' }
  members.value = []
  users.value = []
  membersLoading.value = true
  memberDlg.value = true
    try {
    const [{ data: m }, { data: u }] = await Promise.all([
      api.get(`/projects/${row.id}/members`), api.get('/users'),
    ])
    if (memberProject.value?.id !== row.id) return // race guard: already switched to another project, drop the stale response
    members.value = m
    users.value = u
  } catch (e) { toast(errMsg(e), 'error') }
  // Guard by row.id (final review M-5): a stale openMembers(A) finishing after the user
  // switched to project B must not clear B's loading flag and flash the empty row.
  finally { if (memberProject.value?.id === row.id) membersLoading.value = false }
}
async function loadMembers() {
  const { data } = await api.get(`/projects/${memberProject.value.id}/members`)
  members.value = data
}
async function addMember() {
  if (!memberForm.value.user_id) { toast(t('proj.errPickUser'), 'warning'); return }
  try {
    await api.post(`/projects/${memberProject.value.id}/members`, {
      user_id: memberForm.value.user_id,
      role: memberForm.value.role,
    })
    memberForm.value = { user_id: '', role: 'member' }
    loadMembers()
  } catch { /* errors already toasted uniformly by the http interceptor (e.g. 403) */ }
}
// In-place role change (owner/sysadmin only — the API enforces the same server-side).
async function setMemberRole(m: any, role: string) {
  try {
    await api.post(`/projects/${memberProject.value.id}/members`, { user_id: m.user_id, role })
    toast(t('proj.roleUpdated', { name: m.user?.name || m.user_id }), 'success')
    loadMembers()
  } catch { loadMembers() /* errors already toasted by the interceptor; restore the select */ }
}
// Function-lead designation (2026-11-20): rides the project overlay (template:write et al).
async function setMemberLead(m: any, leadGroup: string) {
  try {
    await api.put(`/projects/${memberProject.value.id}/members/${m.user_id}/lead`, { lead_group: leadGroup })
    toast(t('proj.leadUpdated', { name: m.user?.name || m.user_id, lead: leadGroup ? t(`proj.lead_${leadGroup}`) : t('proj.leadNone') }), 'success')
    loadMembers()
  } catch { loadMembers() }
}
async function removeMember(m: any) {
  const name = m.user?.name || `#${m.user_id}`
  if (!(await confirmDialog(t('proj.removeConfirm', { name }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/projects/${memberProject.value.id}/members/${m.user_id}`)
    loadMembers()
  } catch { /* errors already toasted uniformly by the http interceptor (e.g. 403) */ }
}
</script>
