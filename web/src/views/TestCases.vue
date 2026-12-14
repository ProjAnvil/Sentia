<template>
  <div>
    <div class="flex justify-end mb-3">
      <button v-if="route.query.system_requirement_id" class="btn btn-sm btn-ghost mr-auto" @click="router.replace({ path: '/test-cases' })">
        {{ t('kanban.allCases') }}
      </button>
      <DeniedButton
        class="btn btn-primary btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('tc.create') }}</DeniedButton>
    </div>

    <!-- Every write action opens from a selection. Rows carry no action buttons:
         pass / fail / delete are batch operations, and a per-row delete button
         sitting next to a per-row pass button is a mis-click hazard. -->
    <BulkActionBar
      :count="selection.count.value"
      :region-label="t('tc.bulkAria')"
      :busy="bulkBusy"
      :done="bulkDone"
      :total="bulkTotal"
      @clear="selection.clear()"
    >
      <template #hint>
        <span v-if="selection.count.value > 1" class="text-xs text-base-content/50">{{ t('tc.bulkEditOnlyOne') }}</span>
      </template>
      <DeniedButton
        class="btn btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="bulkBusy || selection.count.value !== 1"
        :title="selection.count.value !== 1 ? t('tc.bulkEditOnlyOne') : undefined"
        data-testid="tc-bulk-edit"
        @click="bulkEdit"
      >{{ t('tc.bulkEdit') }}</DeniedButton>
      <DeniedButton
        class="btn btn-sm btn-outline btn-success"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="bulkBusy"
        data-testid="tc-bulk-pass"
        @click="bulkSetResult('pass')"
      >{{ t('tc.bulkPass') }}</DeniedButton>
      <DeniedButton
        class="btn btn-sm btn-outline btn-error"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="bulkBusy"
        data-testid="tc-bulk-fail"
        @click="bulkSetResult('fail')"
      >{{ t('tc.bulkFail') }}</DeniedButton>
      <DeniedButton
        class="btn btn-ghost btn-sm text-error"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="bulkBusy"
        data-testid="tc-bulk-delete"
        @click="bulkDelete"
      >{{ t('tc.bulkDel') }}</DeniedButton>
    </BulkActionBar>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('tc.searchPh'), predicate: matchCase }"
      @page-rows-change="onPageRows"
      @retry="reload"
    >
      <template #columns>
        <th scope="col" class="w-10 selection-cell">
          <SelectionCheckbox
            :checked="selection.allSelected.value"
            :indeterminate="selection.someSelected.value"
            :label="t('tc.selectAllAria')"
            :disabled="!pageRows.length"
            data-testid="tc-select-all"
            @toggle="selection.toggleAll()"
          />
        </th>
        <th>{{ t('tc.colTitle') }}</th><th>{{ t('tc.colRequirement') }}</th><th>{{ t('tc.colResult') }}</th><th>{{ t('tc.colEnv') }}</th>
      </template>
      <template #row="{ row, highlighted }">
        <tr
          :class="[highlighted ? 'ring-1 ring-primary bg-primary/10' : '', selection.isSelected(row) ? 'bg-primary/5 border-l-2 border-primary' : '', 'hover cursor-pointer']"
          :data-highlight="highlighted || undefined"
          :data-selected="selection.isSelected(row) || undefined"
          tabindex="0"
          :aria-label="t('tc.viewCase', { key: row.key, title: row.title })"
          @click="onRowClick($event, row)"
          @keydown.enter="onRowClick($event, row)"
        >
          <td class="w-10 selection-cell" @click.stop>
            <SelectionCheckbox
              :checked="selection.isSelected(row)"
              :label="t('tc.selectRowAria', { name: row.title })"
              :data-testid="`tc-select-${row.id}`"
              @toggle="(shift) => selection.toggle(row, shift)"
            />
          </td>
          <td>
            <router-link class="link link-primary" :to="`/test-cases/${encodeURIComponent(row.key || row.id)}`">
              {{ row.title || row.key || `#${row.id}` }}
            </router-link>
          </td>
          <td class="max-w-44 truncate">{{ row.requirement_title }}</td>
          <td><StatusBadge size="sm" :name="testResultName(row.result)" :cls="testResultBadgeClass(row.result)" /></td>
          <td class="max-w-56 truncate text-xs" :title="row.env_runtime">{{ row.env_runtime }}</td>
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
import BulkActionBar from '../ui/BulkActionBar.vue'
import SelectionCheckbox from '../ui/SelectionCheckbox.vue'
import { useBulkSelection } from '../ui/useBulkSelection'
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
const list = computed(() => {
  const id = route.query.system_requirement_id
  return id ? (data.value || []).filter((row: { system_requirement_id: number }) => String(row.system_requirement_id) === id) : data.value || []
})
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
    const row = rows.find((r) => r.key === pendingCase.value || String(r.id) === pendingCase.value)
    if (row) openDetail(row)
    pendingCase.value = ''
  }
}, { immediate: true })

const matchCase = (row: any, kw: string) =>
  `${row.title} ${row.requirement_title || ''}`.toLowerCase().includes(kw.toLowerCase())

// ---------- Bulk selection ----------
// DataTable owns client-side pagination and search, so the visible page arrives
// through @page-rows-change. Selection never outlives that page: a page turn,
// a keyword change or a reload clears / clips it before any write can run.
const pageRows = ref<any[]>([])
function onPageRows(rows: unknown[]) {
  pageRows.value = rows as any[]
}
const selection = useBulkSelection<any>({
  rows: pageRows,
  resetOn: [page, keyword],
})
const bulkBusy = ref(false)
const bulkDone = ref(0)
const bulkTotal = ref(0)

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

function bulkEdit() {
  if (bulkBusy.value || selection.count.value !== 1) return
  const row = selection.selectedRows.value[0]
  if (row) openEdit(row)
}

// Serial queue: the backend has no batch endpoint. One failure never stops the
// queue; failed rows stay selected so the user can retry without re-finding them.
async function runBulk(task: (row: any) => Promise<void>) {
  const rows = selection.selectedRows.value.slice()
  if (!rows.length) return { ok: 0, fail: 0, firstError: '' }
  bulkBusy.value = true
  bulkDone.value = 0
  bulkTotal.value = rows.length
  let ok = 0
  let fail = 0
  let firstError = ''
  try {
    for (const row of rows) {
      try {
        await task(row)
        ok++
        selection.selectedKeys.delete(row.id)
      } catch (e) {
        fail++
        if (!firstError) firstError = errMsg(e)
      }
      bulkDone.value++
    }
  } finally {
    bulkBusy.value = false
    bulkDone.value = 0
    bulkTotal.value = 0
    reload()
  }
  return { ok, fail, firstError }
}

async function bulkSetResult(result: 'pass' | 'fail') {
  if (!canWrite.value || bulkBusy.value) return
  const label = result === 'pass' ? t('tc.pass') : t('tc.fail')
  const { ok, fail, firstError } = await runBulk((row) => api.put(`/test-cases/${row.id}`, { ...row, result }))
  if (!ok && !fail) return
  if (firstError) toast(firstError, 'error')
  if (fail) toast(t('tc.bulkResultPartial', { ok, fail, result: label }), 'warning')
  else toast(t('tc.bulkResultDone', { n: ok, result: label }), 'success')
}

async function bulkDelete() {
  if (!canWrite.value || bulkBusy.value) return
  const rows = selection.selectedRows.value.slice()
  if (!rows.length) return
  const confirmed = await confirmDialog(
    t('tc.bulkDeleteConfirm', { n: rows.length }),
    t('tc.bulkDeleteTitle'),
    { confirmText: t('tc.bulkDel'), tone: 'danger' },
  )
  if (!confirmed) return
  const { ok, fail, firstError } = await runBulk((row) => api.delete(`/test-cases/${row.id}`))
  if (!ok && !fail) return
  if (firstError) toast(firstError, 'error')
  if (fail) toast(t('tc.bulkDeletePartial', { ok, fail }), 'warning')
  else toast(t('tc.bulkDeleteDone', { n: ok }), 'success')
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
// Row click opens the panel; the selection cell and its checkbox stop the click,
// and the closest() guard covers any other interactive descendant.
function onRowClick(e: MouseEvent | KeyboardEvent, row: any) {
  if ((e.target as HTMLElement).closest('button, a, input, select, textarea, label, .dropdown')) return
  openDetail(row)
}
</script>
