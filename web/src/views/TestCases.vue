<template>
  <div>
    <div class="flex justify-end mb-3">
      <DeniedButton
        class="btn btn-primary btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('tc.create') }}</DeniedButton>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('tc.searchPh'), predicate: matchCase }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('tc.colTitle') }}</th><th>{{ t('tc.colRequirement') }}</th><th>{{ t('tc.colResult') }}</th><th>{{ t('tc.colEnv') }}</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr
          :class="[highlighted ? 'ring-1 ring-primary bg-primary/10' : '', 'hover cursor-pointer']"
          :data-highlight="highlighted || undefined"
          tabindex="0"
          :aria-label="t('tc.viewCase', { key: row.key, title: row.title })"
          @click="onRowClick($event, row)"
          @keydown.enter="onRowClick($event, row)"
        >
          <td>{{ row.title }}</td>
          <td class="max-w-44 truncate">{{ row.requirement_title }}</td>
          <td><StatusBadge size="sm" :name="testResultName(row.result)" :cls="testResultBadgeClass(row.result)" /></td>
          <td class="max-w-56 truncate text-xs" :title="row.env_runtime">{{ row.env_runtime }}</td>
          <td class="text-right whitespace-nowrap">
            <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" @click="openEdit(row)">{{ t('tc.edit') }}</DeniedButton>
            <DeniedButton class="btn btn-xs btn-ghost text-success" :denied="!canWrite" :denied-reason="deniedText" @click="setResult(row, 'pass')">{{ t('tc.pass') }}</DeniedButton>
            <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="setResult(row, 'fail')">{{ t('tc.fail') }}</DeniedButton>
            <!-- Inline actions "always 2 + more▾" (P2-8): delete goes into the dropdown -->
            <div v-if="canWrite" class="dropdown dropdown-end inline-block">
              <button class="btn btn-xs btn-ghost" tabindex="0" :aria-label="t('tc.moreAria')">{{ t('tc.more') }}</button>
              <ul tabindex="0" class="dropdown-content menu bg-base-100 rounded-box z-10 p-1 shadow border border-base-200 min-w-28">
                <li class="menu-title text-xs">{{ t('tc.actions') }}</li>
                <li><button class="text-error" style="min-height: 36px" @click="del(row)">{{ t('tc.del') }}</button></li>
              </ul>
            </div>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('tc.emptyGuide') }} <DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('tc.create') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('tc.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('tc.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- C2: create/edit share TestCaseDialog (required feature dropdown, kills the feature_id:1 hardcode) -->
    <TestCaseDialog :open="dlg" :case-id="editId" @close="dlg = false" @saved="onSaved" />

    <!-- Case detail panel (2026-11-22): clicking a row shows the content here instead of
         forcing the edit dialog; ?case=<key> syncs the address bar (shareable deep link) -->
    <TestCaseDetailPanel :open="detailOpen" :row="detailRow" @close="closeDetail" @edit="openEdit" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import TestCaseDialog from '../ui/TestCaseDialog.vue'
import TestCaseDetailPanel from './TestCaseDetailPanel.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import { testResultName, testResultBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('testcase:write'))
const deniedText = rbacDeniedText(['testcase:write'])

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const editId = ref<number | null>(null)

// P1-7 jump context: ?focus=<key>&keyword={title} locates the row (replace drops the query after consumption).
// Human-key cutover: focus arrives as the case KEY — resolution to the row id waits for the list.
const highlightId = ref<number | null>(null)
const focusKey = ref('')
onMounted(() => {
  const f = route.query.focus
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  focusKey.value = String(Array.isArray(f) ? f[0] : f || '')
  // Clear consumed jump params but PRESERVE ?case= (shared deep links).
  if (focusKey.value || kw) {
    const rest = { ...route.query }
    delete rest.focus
    delete rest.keyword
    router.replace({ query: rest })
  }
})

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/test-cases', { _silent: true })
  return data || []
})
const list = computed(() => data.value || [])
watch(list, (rows) => {
  if (!rows?.length) return
  if (focusKey.value) {
    const row = rows.find((r) => String(r.key || '') === focusKey.value)
    if (row) {
      focusKey.value = ''
      highlightId.value = row.id
    }
  }
  // Shared link (?case=TC0001 / numeric id): open the detail panel on arrival.
  if (pendingCase.value) {
    const row = rows.find((r) => (r.key || String(r.id)) === pendingCase.value)
    if (row) openDetail(row)
    pendingCase.value = ''
  }
}, { immediate: true })

const matchCase = (row: any, kw: string) =>
  `${row.title} ${row.requirement_title || ''}`.toLowerCase().includes(kw.toLowerCase())

// No permission guards: every write entry is a DeniedButton, which intercepts a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
function openCreate() {
  editId.value = null
  dlg.value = true
}
function openEdit(row: any) {
  editId.value = row.id
  dlg.value = true
}
function onSaved() {
  dlg.value = false
  reload()
}

// ---------- Case detail panel + URL sync (?case=<key|id>, Releases pattern) ----------
// The panel state lives in the address bar — a colleague can open the same case
// straight from a shared link. openDetail prefers the human key, falling back to the
// numeric id; deep-link mount resolution runs once the list has landed (above).
const detailOpen = ref(false)
const detailRow = ref<any>(null)
const pendingCase = ref(String(Array.isArray(route.query.case) ? route.query.case[0] : route.query.case || ''))
function syncCaseQuery(v: string) {
  const rest = { ...route.query }
  if (v) rest.case = v
  else delete rest.case
  router.replace({ query: rest })
}
function openDetail(row: any) {
  detailRow.value = row
  detailOpen.value = true
  syncCaseQuery(row.key || String(row.id))
}
function closeDetail() {
  detailOpen.value = false
  syncCaseQuery('')
}
// Row click opens the panel; interactive cells (buttons/dropdowns) never trigger it —
// DeniedButton re-emits the native click, so a .stop modifier on the handler would not
// stop the real bubbling (declared-emits fallthrough), hence the closest() guard here.
function onRowClick(e: MouseEvent | KeyboardEvent, row: any) {
  if ((e.target as HTMLElement).closest('button, a, input, select, textarea, label, .dropdown')) return
  openDetail(row)
}
async function setResult(row: any, result: string) {
  try {
    await api.put(`/test-cases/${row.id}`, { ...row, result })
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function del(row: any) {
  if (!(await confirmDialog(t('tc.deleteConfirm', { title: row.title }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/test-cases/${row.id}`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>
