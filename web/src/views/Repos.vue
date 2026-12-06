<template>
  <div>
    <ReadOnlyBanner :visible="!canWrite" />
    <!-- Toolbar row (D3): filter bar left, actions right (ml-auto). Kept as the page's own
         row above the DataTable card — the #toolbar slot wraps its content in a right-pinned
         fit-content div, so a left filter group cannot span the row from inside it. -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <div class="join">
        <!-- Keyword → q: 300ms debounce (useDebouncedSearch contract); the server owns filtering -->
        <input
          v-model.trim="keyword"
          class="input input-bordered input-sm join-item w-56"
          :placeholder="t('repo.searchPh')"
          :aria-label="t('repo.searchAria')"
          type="search"
        />
        <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
          <span class="loading loading-spinner loading-xs"></span>
        </span>
        <!-- Project scope: the same useProject store as the sidebar switcher (KB precedent,
             not a second source of truth). All-projects = 0 → the http interceptor sends nothing. -->
        <select
          class="select select-bordered select-sm join-item"
          :aria-label="t('repo.filterProject')"
          :value="project.projectId"
          @change="onProjectChange"
        >
          <option :value="0">{{ t('common.allProjects') }}</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <!-- Structure status (D-2 vocabulary: fresh/stale/none/unavailable); '' = all -->
        <select
          v-model="statusFilter"
          class="select select-bordered select-sm join-item"
          :aria-label="t('repo.filterStatus')"
        >
          <option value="">{{ t('repo.allStatuses') }}</option>
          <option v-for="s in STRUCT_STATUS_OPTIONS" :key="s.value" :value="s.value">{{ t(s.label) }}</option>
        </select>
      </div>
      <!-- Aggregate scan badge (D3): any in-flight scan (own or adopted, visible page or
           still polling off-page) collapses into one toolbar indicator -->
      <span v-if="runningScans > 0" class="badge badge-info badge-sm gap-1">
        <span class="loading loading-spinner loading-xs" :aria-hidden="true"></span>{{ t('repo.scanningN', { n: runningScans }) }}
      </span>
      <div class="ml-auto flex items-center gap-2">
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canCreate"
          :denied-reason="createDeniedText"
          @click="openCreate"
        >{{ t('repo.add') }}</DeniedButton>
        <!-- Scan import (RepoScan P0): batch registration via directory probing -->
        <DeniedButton
          class="btn btn-sm"
          :denied="!canCreate"
          :denied-reason="createDeniedText"
          @click="scanDlg = true"
        >{{ t('repo.scanBtn') }}</DeniedButton>
      </div>
    </div>

    <!-- Bulk action bar: every write action opens from a selection. Rows carry no action buttons. -->
    <div
      v-if="selectedCount > 0"
      class="flex flex-wrap items-center gap-2 mb-3 rounded-box border border-primary/30 bg-primary/5 px-3 py-2"
      role="region"
      :aria-label="t('repo.bulkAria')"
    >
      <span class="badge badge-primary badge-sm" aria-live="polite" aria-atomic="true">{{ t('repo.selectedN', { n: selectedCount }) }}</span>
      <button class="btn btn-ghost btn-xs" @click="clearSelection">{{ t('repo.clearSelection') }}</button>
      <span class="text-xs text-base-content/50 hidden sm:inline">{{ t('repo.selectionScopeHint') }}</span>
      <span v-if="bulkBusy" class="text-xs text-base-content/60">{{ t('repo.bulkProgress', { done: bulkDone, total: bulkTotal }) }}</span>
      <div class="ml-auto flex items-center gap-2">
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          :disabled="bulkBusy || !!scanningId"
          @click="bulkScan(false)"
        >
          <span v-if="bulkBusy" class="loading loading-spinner loading-xs"></span>{{ t('repo.bulkIndex') }}
        </DeniedButton>
        <DeniedButton
          class="btn btn-sm"
          :denied="!canPerceive"
          :denied-reason="perceiveDeniedText"
          :disabled="bulkBusy"
          @click="bulkDesign"
        >{{ t('repo.bulkDesign') }}</DeniedButton>
        <DeniedButton
          class="btn btn-ghost btn-sm text-error"
          :denied="!canWrite"
          :denied-reason="deniedText"
          :disabled="bulkBusy || !!scanningId"
          @click="bulkForce"
        >{{ t('repo.bulkForce') }}</DeniedButton>
      </div>
    </div>

    <DataTable
      v-model:page="page"
      mode="server"
      :region-label="t('repo.tableRegionAria')"
      :rows="list"
      :total="total"
      :page-size="pageSize"
      :loading="initialLoading"
      :server-loading="serverLoading"
      :error="error"
      :columns="9"
      :highlight-id="highlightId"
      @request-change="onRequestChange"
      @page-rows-change="handlePageRows"
      @retry="load"
    >
      <template #columns>
        <th scope="col" class="w-10">
          <input
            type="checkbox"
            class="checkbox checkbox-sm align-middle"
            :aria-label="t('repo.selectAllAria')"
            :aria-checked="allPageSelected ? 'true' : somePageSelected ? 'mixed' : 'false'"
            :checked="allPageSelected"
            :indeterminate.prop="somePageSelected"
            :disabled="!pageRows.length"
            @change="toggleSelectPage"
          />
        </th>
        <th scope="col">{{ t('repo.colName') }}</th><th scope="col">{{ t('repo.colProject') }}</th><th scope="col">{{ t('repo.colUrl') }}</th><th scope="col">{{ t('repo.colFiles') }}</th><th scope="col">{{ t('repo.colApiGroups') }}</th><th scope="col">{{ t('repo.colApis') }}</th><th scope="col">{{ t('repo.colDatabases') }}</th><th scope="col">{{ t('repo.colStatus') }}</th>
      </template>
      <template #row="{ row, highlighted }">
        <tr
          :class="[highlighted ? 'ring-1 ring-primary bg-primary/10' : '', selectedIds.has(row.id) ? 'bg-primary/5 border-l-2 border-primary' : '']"
          :data-highlight="highlighted || undefined"
          :data-selected="selectedIds.has(row.id) || undefined"
        >
          <td class="w-10 align-top">
            <input
              type="checkbox"
              class="checkbox checkbox-sm align-middle"
              :aria-label="t('repo.selectRowAria', { name: row.name })"
              :checked="selectedIds.has(row.id)"
              @change="toggleRow(row)"
            />
          </td>
          <td>
            <router-link
              v-if="row.key"
              class="link link-hover font-medium"
              :aria-label="t('repo.openDetail', { name: row.name })"
              :to="`/materials/repos/${row.key}`"
            >{{ row.name }}</router-link>
            <span v-else>{{ row.name }}</span>
          </td>
          <td>
            <template v-if="row.project_id">{{ row.project_name }}</template>
            <!-- Unlinked badge links to the detail page, where project attachment is edited. -->
            <template v-else>
              <router-link
                v-if="isAllProjects && row.key"
                class="badge badge-ghost badge-sm text-base-content/50 hover:badge-warning"
                :title="t('repo.unlinkedTitle')"
                :to="`/materials/repos/${row.key}`"
              >{{ t('label.unlinkedProject') }}</router-link>
              <span v-else class="text-xs text-base-content/40">—</span>
            </template>
          </td>
          <!-- Long paths must wrap inside the cell; truncate made this column push into the Files column. -->
          <td class="align-top min-w-0">
            <div class="w-40 sm:w-56 max-w-full break-all whitespace-normal font-mono text-xs leading-snug" :title="row.url">{{ row.url }}</div>
          </td>
          <td class="whitespace-nowrap">{{ row.file_count }}</td>
          <td class="max-w-64">
            <!-- P1-2: attach editing converges on the APIs page; read-only badges + jump here (P1-7 targeting) -->
            <div class="flex flex-wrap gap-1">
              <button
                v-for="g in groupsOf(row.id)"
                :key="g.id"
                class="badge badge-ghost badge-sm hover:badge-primary"
                :title="t('repo.manageAttachTitle', { name: g.name })"
                @click="router.push({ path: '/apis', query: { group: String(g.id) } })"
              >{{ g.name }}</button>
              <span v-if="!groupsOf(row.id).length" class="text-xs text-base-content/30">—</span>
            </div>
          </td>
          <td class="whitespace-nowrap">{{ row.api_count }}</td>
          <td class="whitespace-nowrap">{{ row.db_count }}</td>
          <!-- Status column is read-only: retries and dispatch live in the bulk toolbar. -->
          <td class="min-w-48">
            <!-- D-2 structure badge: fresh/stale only; none/unavailable render nothing. -->
            <span
              v-if="row.structure_status === 'fresh' || row.structure_status === 'stale'"
              class="badge badge-xs"
              :class="[
                row.structure_status === 'fresh' ? 'badge-success badge-soft' : 'badge-warning',
                row.structure_status === 'stale' ? 'tooltip tooltip-left' : '',
              ]"
              :data-tip="row.structure_status === 'stale' ? t('graph.stateStale') : undefined"
              :aria-label="row.structure_status === 'stale' ? t('graph.stateStale') : t('graph.stateFresh')"
            >{{ t('scv.badgeGraph') }}</span>
            <ScanStatusInline
              :repo-id="row.id"
              :state="scanStateOf(row.id)"
              :hint="scanningId === row.id ? scanHint : ''"
              :elapsed="scanningId === row.id ? scanElapsed : 0"
              :actions="false"
            />
            <!-- AI perception status: running=indeterminate while polling; failed=backend Result copy visible inline -->
            <div v-if="perceiveState(row.id)" class="w-full">
              <p v-if="perceiveState(row.id).phase === 'running'" class="text-xs text-base-content/50 mt-0.5">{{ t('perceive.running') }}</p>
              <p v-else-if="perceiveState(row.id).phase === 'failed'" class="text-xs text-error mt-0.5" role="alert">{{ t('perceive.failed') }}：{{ perceiveState(row.id).message }}</p>
              <progress v-if="perceiveState(row.id).phase === 'running'" class="progress progress-info w-full h-1" :aria-hidden="true"></progress>
            </div>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <!-- Server mode: sourceTotal is the envelope total — 0 with active filters is a
             filtered-empty (offer to clear), 0 without filters is the true empty guide -->
        <template v-if="sourceTotal === 0 && !q && !statusFilter">
          {{ t('repo.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canCreate" :denied-reason="createDeniedText" @click="openCreate">{{ t('repo.add') }}</DeniedButton>
          {{ t('repo.or') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canCreate" :denied-reason="createDeniedText" @click="scanDlg = true">{{ t('repo.scanBtn') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('repo.emptyFiltered') }} <button class="btn btn-xs" @click="clearFilters">{{ t('repo.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Register / edit (AppModal + useForm, A3) -->
    <AppModal :open="dlg" :title="form.id ? t('repo.editTitle') : t('repo.add')" max-w="max-w-xl" @close="dlg = false">
      <!-- Create dialog tabs (S4.5): the manual path stays the default; SCV only lists what
           SCV detected, and registration still goes through POST /repos. Editing keeps the
           original single form (no tabs) — the SCV tab is an add-only entry. -->
      <div v-if="!form.id" class="tabs tabs-bordered mb-3" role="tablist" :aria-label="t('repo.add')">
        <button
          type="button" role="tab" class="tab"
          :class="{ 'tab-active': createTab === 'manual' }"
          :aria-selected="createTab === 'manual' ? 'true' : 'false'"
          @click="createTab = 'manual'"
        >{{ t('repo.add') }}</button>
        <button
          type="button" role="tab" class="tab"
          :class="{ 'tab-active': createTab === 'scv' }"
          :aria-selected="createTab === 'scv' ? 'true' : 'false'"
          @click="createTab = 'scv'; loadSCV()"
        >{{ t('repo.scv.tab') }}</button>
      </div>
      <div v-if="!form.id && createTab === 'scv'" class="space-y-3">
        <div>
          <h4 class="text-sm font-semibold">{{ t('repo.scv.title') }}</h4>
          <p class="text-xs text-base-content/50">{{ t('repo.scv.subtitle') }}</p>
        </div>
        <div v-if="scvInfo" class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-base-content/60">
          <span>{{ t('repo.scv.homeLabel', { path: scvInfo.home }) }}</span>
          <span>{{ t('repo.scv.analysisLabel', { path: scvInfo.analysis }) }}</span>
          <span>{{ t('repo.scv.reposDirLabel', { path: scvInfo.repos_dir }) }}</span>
        </div>
        <p v-if="!scvRepos.length" class="text-xs text-base-content/40">{{ t('repo.scv.empty') }}</p>
        <table v-else class="table table-sm">
          <thead><tr><th>{{ t('repo.scv.colName') }}</th><th>{{ t('repo.scv.colHead') }}</th><th>{{ t('repo.scv.colPath') }}</th><th>{{ t('repo.scv.colStatus') }}</th></tr></thead>
          <tbody>
            <tr v-for="repo in scvRepos" :key="repo.path">
              <td>{{ repo.name }}</td>
              <td class="font-mono text-xs">{{ repo.head }}</td>
              <td class="text-xs"><div class="w-40 sm:w-52 max-w-full break-all whitespace-normal font-mono" :title="repo.path">{{ repo.path }}</div></td>
              <td>
                <span v-if="repo.added" class="badge badge-ghost badge-sm">{{ t('repo.scv.added') }}</span>
                <DeniedButton
                  v-else
                  class="btn btn-primary btn-xs"
                  :denied="!canCreate"
                  :denied-reason="createDeniedText"
                  :disabled="savingForm"
                  @click="addSCVRepo(repo)"
                >{{ t('repo.scv.add') }}</DeniedButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('repo.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repo.colProject') }}</legend>
          <select v-model="form.project_id" class="select select-bordered w-full">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repo.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('repo.errName') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('repo.urlLegend') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <div class="join w-full">
            <input
              v-model="form.url"
              class="input input-bordered join-item w-full"
              :placeholder="t('repo.urlPh')"
              :class="{ 'input-error': errors.url }"
              :aria-invalid="!!errors.url"
              :aria-describedby="errors.url ? 'err-url' : undefined"
            />
            <!-- Browse: raises the server-side directory browser for local-path cases (git remote URLs need no browsing) -->
            <button class="btn join-item" type="button" :title="t('repo.browseTitle')" @click="browseDlg = true">{{ t('scan.browse') }}</button>
          </div>
          <p v-if="errors.url" id="err-url" class="text-xs text-error mt-1" role="alert">{{ t(errors.url) }}</p>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('repo.tokenLegend') }}</legend><input v-model="form.token" type="password" class="input input-bordered w-full" :placeholder="t('repo.tokenPh')" /></fieldset>
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('repo.branchLegend') }}</legend><input v-model="form.branch_strategy" class="input input-bordered w-full" placeholder="trunk-based / gitflow" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('repo.defaultBranchLegend') }}</legend><input v-model="form.default_branch" class="input input-bordered w-full" placeholder="main" /></fieldset>
        </div>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('repo.descLegend') }}</legend><textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea></fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="savingForm" @click="save">
          <span v-if="savingForm" class="loading loading-spinner loading-sm"></span>{{ t('repo.save') }}
        </button>
      </div>
      <FolderPicker :open="browseDlg" :initial="form.url" @close="browseDlg = false" @pick="form.url = $event" />
    </AppModal>

    <!-- Scan import (RepoScan P0): directory probe → preview checkboxes → batch registration -->
    <ScanImportDialog
      :open="scanDlg"
      :projects="projects"
      :default-project-id="project.projectId || null"
      @close="scanDlg = false"
      @imported="load"
    />

  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { listSCVRepos, type SCVRepo, type SCVResponse } from '../api/kb'
import { toast, confirmDialog } from '../ui/feedback'
import ReadOnlyBanner from '../ui/ReadOnlyBanner.vue'
import { useServerPage } from '../ui/useServerPage'
import { cachedLabelOf } from '../ui/entityKeys'
import { useLongTask } from '../ui/useLongTask'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import ScanImportDialog from '../ui/ScanImportDialog.vue'
import ScanStatusInline from '../ui/ScanStatusInline.vue'
import FolderPicker from '../ui/FolderPicker.vue'
import { useRepoScan, type RepoScanState, type ScanResult } from '../ui/useRepoScan'
import { useForm } from '../ui/useForm'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'
import { rbacDeniedText } from '../ui/labels'

const { t } = useI18n()

const auth = useAuth()
// Material-domain write gate (2026-11-19 read-only visibility ruling): the page is now visible
// to every feature:read member; its repo-lifecycle writes follow the backend's material:write
// (materials_guard_test contract) — development's entity:write must NOT grant repo CRUD here.
const canWrite = computed(() => auth.can('material:write'))
const deniedText = rbacDeniedText(['material:write'])
// Repo creation follows POST /repos: material:write globally or kb:add in the
// selected project. Edit/delete/scan stay on the stricter material:write.
const canCreate = computed(() => auth.can('material:write') || auth.can('kb:add'))
const createDeniedText = rbacDeniedText(['material:write', 'kb:add'])
// AI perception dispatch keeps its own entity:write gate (backend /perceive guard unchanged).
const canPerceive = computed(() => auth.can('entity:write'))
const perceiveDeniedText = rbacDeniedText(['entity:write'])
const project = useProject()
// The unlinked badge shows only in the "all projects" view (with a specific project selected the backend filters strictly; unlinked rows don't appear)
const isAllProjects = computed(() => project.projectId === 0)

const route = useRoute()
const router = useRouter()
// ---------- Server pagination (D3): orchestration in useServerPage, page owns vocabulary ----------
// P1-7 row highlight target (one-shot ?focus); declared early because the list watcher
// resolves it against the first fetched page.
const highlightId = ref<number | null>(null)
// Filter-bar refs stay page-owned (v-model targets + the page's clear button); everything
// the three list pages duplicated (fetch seq, initialLoading vs serverLoading, filter→
// page=1 reset ordering, last-page clamp, ?page&q&status URL two-way with no-echo seeds)
// lives in useServerPage (platform hardening Task 4).
const keyword = ref('') // filter-bar input; debounced into q by the composable
const statusFilter = ref('') // fresh/stale/none/unavailable; '' = all
// Structure-status select options: values are the T1 filter vocabulary; labels ride the
// graph.* domain terms (short forms derived from the stateFresh/stateStale sentences)
const STRUCT_STATUS_OPTIONS = [
  { value: 'fresh', label: 'repo.statusFresh' },
  { value: 'stale', label: 'repo.statusStale' },
  { value: 'none', label: 'repo.statusNone' },
  { value: 'unavailable', label: 'repo.statusUnavailable' },
] as const
const STRUCT_STATUS_VALUES = STRUCT_STATUS_OPTIONS.map((o) => o.value)

const {
  page, pageSize, q, items: list, total, serverLoading, initialLoading, error, load, onRequestChange, searching,
} = useServerPage({
  // The page owns the param vocabulary: page+size always travel (they flip the envelope
  // shape), empty q/structure_status are OMITTED (T1 ruling — empty-string params are
  // dropped, not sent), and project_id is never set here — the global switcher's http
  // interceptor injects it (all-projects = 0 → nothing sent).
  fetch: async (p, size, qv, f) => {
    const params: Record<string, any> = { page: p, size }
    if (qv) params.q = qv
    if (f.status) params.structure_status = f.status
    const { data } = await api.get('/repos', { params, _silent: true })
    return data
  },
  keyword,
  filters: { status: statusFilter },
  queryKeys: { status: { key: 'status', values: STRUCT_STATUS_VALUES } },
  // project.projectId normally can't change under a live instance (Layout's router-view
  // :key remounts the page), but keeping it as an explicit source makes the fetch
  // contract complete and survives any future change to that remount.
  extraWatchSources: [() => project.projectId],
  // No seedQ override: ?q belongs to the user's own search only. Legacy ?keyword
  // deep links must never prefill the box (repo jumps land on the detail page now).
})
const scanDlg = ref(false)
const browseDlg = ref(false)

// ---------- Bulk selection: current page only ----------
// Server pagination renders one page at a time. Hidden selections must not survive a
// page/filter/scope change, otherwise a bulk write would target off-screen rows.
const selectedIds = reactive(new Set<number>())
const pageRows = ref<any[]>([])
const bulkBusy = ref(false)
const bulkDone = ref(0)
const bulkTotal = ref(0)
const selectedCount = computed(() => selectedIds.size)
const selectedRows = computed(() => pageRows.value.filter((r) => selectedIds.has(r.id)))
const pageIds = computed(() => pageRows.value.map((r) => r.id))
const allPageSelected = computed(() => pageIds.value.length > 0 && pageIds.value.every((id) => selectedIds.has(id)))
const somePageSelected = computed(() => !allPageSelected.value && pageIds.value.some((id) => selectedIds.has(id)))

function clearSelection() {
  selectedIds.clear()
}
function toggleRow(row: any) {
  if (selectedIds.has(row.id)) selectedIds.delete(row.id)
  else selectedIds.add(row.id)
}
function toggleSelectPage() {
  if (allPageSelected.value) pageIds.value.forEach((id) => selectedIds.delete(id))
  else pageIds.value.forEach((id) => selectedIds.add(id))
}
watch([page, pageSize, q, statusFilter, () => project.projectId], clearSelection)

// One-shot jump params, consumed once the current page lands (server pagination only
// renders one page, so a target off-page is simply skipped — no hidden q filter).
// ?focus → row highlight; ?select → preselect a row so the user can act from the bulk
// bar. Both accept a repo human key OR a numeric id (the degraded jump uses the id).
const focusKey = ref('')
const selectKey = ref('')
{
  const query = route.query
  const first = (v: unknown) => String(Array.isArray(v) ? v[0] : v || '')
  focusKey.value = first(query.focus)
  selectKey.value = first(query.select)
}
function rowByLocator(rows: any[], locator: string) {
  return rows.find((r) => String(r.key || '') === locator || String(r.id) === locator)
}
watch(list, (rows) => {
  if (!rows?.length) return
  if (selectKey.value) {
    const row = rowByLocator(rows, selectKey.value)
    if (row) {
      selectedIds.add(row.id)
      selectKey.value = ''
    }
  }
  if (focusKey.value) {
    const row = rowByLocator(rows, focusKey.value)
    if (!row) return
    focusKey.value = ''
    highlightId.value = row.id
  }
}, { immediate: true })

// ---------- API group badge data source (read-only; editing converges on the APIs page, P1-2) ----------
const knotGroups = ref<any[]>([]) // GET /knot/groups (Knot envelope {data:[{id,name}]})
const repoLinks = ref<{ repo_id: number; group_id: number }[]>([]) // GET /repo-groups full mapping

function groupsOf(repoId: number): { id: number; name: string }[] {
  const ids = new Set(repoLinks.value.filter((l) => l.repo_id === repoId).map((l) => l.group_id))
  return knotGroups.value.filter((g) => ids.has(g.id)).map((g) => ({ id: g.id, name: g.name }))
}

async function loadGroupRefs() {
  const [{ data: kg }, { data: links }] = await Promise.all([
    api.get('/knot/groups', { _silent: true }),
    api.get('/repo-groups', { _silent: true }),
  ])
  knotGroups.value = kg.data || []
  repoLinks.value = links || []
}

// Option list for the scope select + the register/attach modals
const projects = ref<any[]>([])

function clearFilters() {
  keyword.value = ''
  statusFilter.value = ''
  clearSelection()
}

// Project scope select (KB precedent): strip ?page first (a deep page from another scope
// is stale), then hand off to the global store — Layout's router-view :key remounts this
// page, which re-reads the URL seeds and refetches under the interceptor-injected scope.
async function onProjectChange(e: Event) {
  const id = Number((e.target as HTMLSelectElement).value) || 0
  if (id === project.projectId) return
  if (route.query.page !== undefined) {
    try {
      await router.replace({ query: { ...route.query, page: undefined } })
    } catch {
      /* a rejected replace must not swallow the scope handoff — the remount re-reads the URL */
    }
  }
  project.setProject(id)
}

// ---------- Register / edit form (useForm, A3: name required, URL required + pattern) ----------
const dlg = ref(false)
// msgs are markers; display copy comes from t('repo.err*') in the template (locale-safe).
// The url field has two rules (required + pattern), so its msgs carry t-keys and the
// template renders t(errors.url) to keep the which-rule distinction locale-safe.
const { form, errors, submitting: savingForm, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: 'name' }],
    url: [
      { type: 'required', msg: 'repo.errUrl' },
      { type: 'pattern', value: /^(https?:\/\/|\/|\w)/, msg: 'repo.urlPh' },
    ],
  },
  { id: null as number | null, project_id: null as number | null, name: '', url: '', token: '', branch_strategy: '', default_branch: 'main', description: '' },
)

// No permission guard here: the toolbar/empty-state entries are DeniedButtons, which
// intercept a denied click with an explaining toast before this handler can run.
// SCV tab state (S4.5): detection is read-only; the list is loaded on first open
// and refreshed on tab switch. Both SCV layouts are flattened for display.
const createTab = ref<'manual' | 'scv'>('manual')
const scvInfo = ref<SCVResponse | null>(null)
const scvRepos = computed<SCVRepo[]>(() => scvInfo.value?.sources.flatMap((s) => s.repos) || [])

async function loadSCV() {
  try {
    const { data } = await listSCVRepos()
    scvInfo.value = data
  } catch {
    scvInfo.value = null // interceptor already toasted; the empty state says none detected
  }
}

// Reuse the manual registration path: prefill the form with the SCV directory
// and let the existing validation + POST /repos + reload handle the write.
async function addSCVRepo(repo: SCVRepo) {
  if (!canCreate.value || repo.added || savingForm.value) return
  reset({ project_id: projects.value[0]?.id ?? null, name: repo.name, url: repo.path, default_branch: 'main' })
  createTab.value = 'manual'
  await save()
}

function openCreate() {
  reset({ project_id: projects.value[0]?.id ?? null, default_branch: 'main' })
  createTab.value = 'manual'
  void loadSCV()
  dlg.value = true
}
async function save() {
  // The dialog's create entries are gated by canCreate; the edit form stays
  // material:write. Keep the handler safe even if a stale dialog is submitted.
  if (form.id ? !canWrite.value : !canCreate.value) return
  await run(async () => {
    try {
      if (form.id) await api.put(`/repos/${form.id}`, form)
      else await api.post('/repos', form)
      dlg.value = false
      load()
    } catch (e) { toast(errMsg(e), 'error') }
  })
}

// ---------- Perception indexing (A5 long task: row-level disable + progress bar + elapsed counter) ----------
// SCV P1a Task 4: default scan is incremental (force:false — HEAD unchanged skips the native chain
// and lets the SCV engine's inner metadata check decide); force:true lives only behind the
// "More ▾" menu's "force rebuild" item with a danger confirm (it overwrites kb:write manual edits).
// SCV P1a Task 5: the per-repo state machine (polling/adopt/terminal states) lives in useRepoScan;
// this layer keeps the scanningId single-flight lock + the useLongTask hint ladder and fires the
// terminal toasts from the state start() resolves with (toasts only for runs this session triggered).
const scanningId = ref<number | null>(null)
// Final-review M1: the adopt sweep can fire onTerminal for many rows at once —
// collapse the row refreshes into one microtask so a 20-row list mounts with
// one GET /repos, not 20 concurrent identical ones.
let scanReloadQueued = false
const { states: scanStates, stateOf: scanStateOf, start: startScan, adopt: adoptScans, clearUnseen } = useRepoScan({
  // Refresh row counts + the D-2 structure badge after every terminal; a terminal this
  // session didn't trigger (adopt sweep / live-polled adopted run) additionally gets its
  // one-shot mention (PM-P0-5) — the scan finished while this page wasn't watching.
  onTerminal: (repoId: number, st: { phase: string; adoptedUnseen?: boolean }) => {
    if (!scanReloadQueued) {
      scanReloadQueued = true
      queueMicrotask(() => {
        scanReloadQueued = false
        load()
      })
    }
    if (!st?.adoptedUnseen) return
    if (st.phase === 'done' || st.phase === 'failed') {
      const name = (list.value || []).find((r: any) => r.id === repoId)?.name || cachedLabelOf('repo', repoId)
      toast(st.phase === 'done' ? t('scv.adoptDone', { name }) : t('scv.adoptFailed', { name }), st.phase === 'done' ? 'success' : 'error')
    }
    clearUnseen(repoId) // skipped terminals render inline only — the mention is consumed silently
  },
})
const { run: runScan, hint: scanHint, elapsed: scanElapsed } = useLongTask(async (row: any, force: boolean) => {
  const st = await startScan(row.id, force)
  if (st) presentScan(row, st)
}, { label: t('repo.perceptionIndex') })

// Terminal toast policy (spec §2): done → existing success toast (+view structure graph action
// when a graph landed); skipped → neutral info, never alert styling; degraded[] → one warning
// toast with the raw reasons; scv.error (partial success) → the success toast still fires, the
// failure renders inline only; failed/locked → the interceptor already toasted / locked stays inline.
function presentScan(row: any, st: RepoScanState) {
  // R1/C1: start() short-circuits with the RUNNING state when the row already has a live run
  // (page-load adopt made it running; scanningId was null so the click reached start()) —
  // only done/skipped are terminals this session may present; anything else is a no-op.
  if (st.phase !== 'done' && st.phase !== 'skipped') return
  if (st.phase === 'skipped') {
    toast(t('scv.skippedToast'), 'info')
    return
  }
  const r: ScanResult = st.result || {}
  const degraded = r.scv?.degraded?.length ? r.scv.degraded : st.degraded
  toast(
    r.head ? t('repo.scannedToastHead', { n: r.files, head: r.head.slice(0, 8) }) : t('repo.scannedToast', { n: r.files }),
    'success',
    r.scv?.graph && row.key ? { action: { label: t('scv.viewGraph'), onClick: () => router.push(`/materials/repos/${row.key}?tab=code`) } } : undefined,
  )
  if (degraded.length) toast(`${t('scv.degradedPartialToast')}：${degraded.join('；')}`, 'warning')
}

async function scan(row: any, force = false) {
  if (!canWrite.value || scanningId.value) return
  scanningId.value = row.id
  try {
    await runScan(row, force)
  } catch {
    // Error toasts come from the interceptor; elapsed resets in the composable
  } finally {
    scanningId.value = null
  }
}

// ---------- Bulk actions: one serial scan at a time (scanningId single-flight) ----------
// The backend has no batch scan endpoint and rejects concurrent runs (SCV_RUN_LOCKED),
// so a bulk dispatch is a queue over the existing single-repo scan path. A failed,
// skipped or locked row never stops the queue.
async function bulkScan(force: boolean) {
  if (!canWrite.value || bulkBusy.value || scanningId.value) return
  const rows = selectedRows.value.slice()
  if (!rows.length) return
  bulkBusy.value = true
  bulkDone.value = 0
  bulkTotal.value = rows.length
  let done = 0
  let skipped = 0
  let failed = 0
  try {
    for (const row of rows) {
      await scan(row, force)
      bulkDone.value++
      const phase = scanStateOf(row.id)?.phase
      if (phase === 'done') done++
      else if (phase === 'failed') failed++
      else skipped++
    }
    toast(t('repo.bulkIndexDone', { done, skipped, failed }), 'info')
  } finally {
    bulkBusy.value = false
    bulkDone.value = 0
    bulkTotal.value = 0
  }
}

async function bulkForce() {
  if (!canWrite.value || bulkBusy.value || scanningId.value) return
  const n = selectedRows.value.length
  if (!n) return
  const ok = await confirmDialog(t('repo.bulkForceConfirm', { n }), t('repo.bulkForceTitle'), {
    confirmText: t('repo.bulkForce'),
    tone: 'danger',
  })
  if (!ok) return
  await bulkScan(true)
}

async function bulkDesign() {
  if (!canPerceive.value || bulkBusy.value) return
  const rows = selectedRows.value.slice()
  if (!rows.length) return
  bulkBusy.value = true
  bulkDone.value = 0
  bulkTotal.value = rows.length
  let dispatched = 0
  try {
    for (const row of rows) {
      const phase = perceivePhase(row.id)
      if (phase === 'running') {
        bulkDone.value++
        continue
      }
      if (phase === 'done') {
        // A single finished row keeps the old "view drafts" jump; a batch only counts it.
        if (rows.length === 1 && perceiveState(row.id)?.path) await router.push(perceiveState(row.id)!.path!)
        bulkDone.value++
        continue
      }
      await perceive(row)
      dispatched++
      bulkDone.value++
    }
    if (dispatched) toast(t('repo.bulkDesignDone', { n: dispatched }), 'success')
  } finally {
    bulkBusy.value = false
    bulkDone.value = 0
    bulkTotal.value = 0
  }
}

// ---------- AI perception design (Task 10): inline dispatch → 2s latest polling → done jumps to the design page ----------
// State machine (per repo): running (dispatch/queued/running merged) → done|failed.
// done → success toast (a "go confirm" action jumps to the design page) + the menu item becomes a persistent "view draft" entry;
// failed → backend Result copy shown inline + error toast; 409 → the interceptor toasts "already running"
// and polling continues tracking the existing task. Unmount clears all polling timers and sets disposed — if a GET is in flight
// when unmounting, the response must not schedule/change state/toast on return; polling caps at ~5 minutes to avoid hanging.
const PERCEIVE_KINDS = ['enum', 'database', 'redis_key']
const PERCEIVE_POLL_MS = 2000
const PERCEIVE_MAX_POLLS = 150
const perceiveStates = ref<Record<number, { phase: 'running' | 'done' | 'failed'; message?: string; path?: string }>>({})
const perceiveTimers = new Map<number, ReturnType<typeof setTimeout>>()
// Unmount race sentinel: once set by onUnmounted, every polling entry (after each await, before each
// schedule) is a no-op, cutting off the "in-flight GET returns → re-registers a timer" revival chain.
let perceiveDisposed = false

function perceiveState(repoId: number) {
  return perceiveStates.value[repoId] || null
}
function perceivePhase(repoId: number) {
  return perceiveStates.value[repoId]?.phase || ''
}

// kinds (comma-separated string) → draft-confirmation target page: enum first, then database, finally redis_keys
// (targets moved to /design/* in platform hardening §3)
function designPathOf(kinds: string): string {
  const set = new Set((kinds || '').split(',').map((k) => k.trim()))
  if (set.has('enum')) return '/design/enum'
  if (set.has('database')) return '/design/db'
  return '/design/cache'
}

function stopPerceivePoll(repoId: number) {
  const timer = perceiveTimers.get(repoId)
  if (timer) clearTimeout(timer)
  perceiveTimers.delete(repoId)
}

function schedulePerceivePoll(row: any, attempt: number) {
  if (perceiveDisposed) return // after unmount, never register new timers
  stopPerceivePoll(row.id)
  perceiveTimers.set(row.id, setTimeout(() => pollPerceive(row, attempt), PERCEIVE_POLL_MS))
}

async function pollPerceive(row: any, attempt: number) {
  if (perceiveDisposed || perceivePhase(row.id) !== 'running') return // already terminal or reset
  try {
    const { data } = await api.get(`/repos/${row.id}/perception/latest`, { _silent: true })
    if (perceiveDisposed) return // unmount race: the component died during the await; stop here (no state change/no toast/no more scheduling)
    if (data.status === 'done') {
      const path = designPathOf(data.kinds)
      perceiveStates.value[row.id] = { phase: 'done', path }
      toast(t('perceive.doneToast'), 'success', {
        action: { label: t('perceive.goConfirm'), onClick: () => router.push(path) },
      })
      return
    }
    if (data.status === 'failed') {
      const message = data.result || t('perceive.failed')
      perceiveStates.value[row.id] = { phase: 'failed', message }
      toast(`${t('perceive.failed')}：${message}`, 'error')
      return
    }
    // queued/running: keep polling; give up past the cap (no hanging)
    if (attempt >= PERCEIVE_MAX_POLLS) {
      perceiveStates.value[row.id] = { phase: 'failed', message: t('perceive.timeout') }
      return
    }
    schedulePerceivePoll(row, attempt + 1)
  } catch {
    // Silent retry on network jitter (_silent, no toast); give up past the cap
    if (perceiveDisposed) return
    if (attempt >= PERCEIVE_MAX_POLLS) {
      perceiveStates.value[row.id] = { phase: 'failed', message: t('perceive.timeout') }
      return
    }
    schedulePerceivePoll(row, attempt + 1)
  }
}

async function perceive(row: any) {
  if (!canPerceive.value) return
  const state = perceiveStates.value[row.id]
  if (state?.phase === 'running') return // re-entrancy guard
  if (state?.phase === 'done' && state.path) return router.push(state.path) // "view draft" jumps to the design page
  perceiveStates.value[row.id] = { phase: 'running' }
  try {
    await api.post(`/repos/${row.id}/perceive`, { kinds: PERCEIVE_KINDS })
  } catch (e: any) {
    if (e?.response?.status !== 409) {
      // 400/403/5xx: the interceptor already toasted; back to idle
      delete perceiveStates.value[row.id]
      return
    }
    // 409: the repo already has a queued/running job (the interceptor toasts "already running") → attach polling to track the existing task
  }
  pollPerceive(row, 0)
}

// Once the list is ready, adopt in-flight tasks — D3 convergence: the sweep rides the
// DataTable page-rows-change hook (see handlePageRows below), so only the RENDERED page's
// rows are probed, never the whole repo total. Rows already checked idle are memoized (both
// sweeps) to keep page flips and list refreshes (delete/terminal reloads) from re-probing
// the same repos.
const perceiveChecked = new Set<number>()
const scanChecked = new Set<number>()

onUnmounted(() => {
  perceiveDisposed = true // set the sentinel before clearing timers: in-flight GET responses hit no-ops the whole way
  perceiveTimers.forEach((timer) => clearTimeout(timer))
  perceiveTimers.clear()
})

// SCV P1a Task 5 + PM-P0-5 — scan adopt sweep (perceive precedent): silent progress GETs
// over the visible rows restore the inline running state for scans this page didn't start
// (reload / other tab / another user). Terminal entries adopt as the row's inline last
// outcome with the one-shot adoptedUnseen mention (see the useRepoScan onTerminal handler).
// useRepoScan.adopt skips rows that already hold state; the scanChecked memo additionally
// stops every list refresh from re-probing rows whose earlier answer was idle (perceive
// parity). Rows that were idle and later START running elsewhere are picked up on the next
// remount — same trade the perceive memo already makes.
function handlePageRows(rows: any[]) {
  pageRows.value = rows
  // Prune ids that left the visible page (delete/reload/scope change).
  const visible = new Set(rows.map((row: any) => row.id))
  selectedIds.forEach((id) => { if (!visible.has(id)) selectedIds.delete(id) })
  if (!rows.length) return
  const freshScans = rows.filter((row: any) => !scanChecked.has(row.id))
  if (freshScans.length) {
    freshScans.forEach((row: any) => scanChecked.add(row.id))
    adoptScans(freshScans)
  }
  rows.forEach(async (row: any) => {
    if (perceiveDisposed || perceiveStates.value[row.id] || perceiveChecked.has(row.id)) return
    perceiveChecked.add(row.id)
    try {
      const { data } = await api.get(`/repos/${row.id}/perception/latest`, { _silent: true })
      if (perceiveDisposed) return // unmounted during the await: don't adopt, don't restore polling
      if (data.status === 'queued' || data.status === 'running') {
        perceiveStates.value[row.id] = { phase: 'running' }
        schedulePerceivePoll(row, 1)
      }
    } catch { /* 404 no task, ignore */ }
  })
}

// Aggregate scanning-N badge (D3): every in-flight scan — own (scanningId implies a
// running state) or adopted, on the visible page or still polling off-page — counts once.
const runningScans = computed(
  () => Object.values(scanStates.value).filter((s) => s.phase === 'running' || s.phase === 'locked').length,
)

onMounted(() => {
  // One-shot consume of legacy jump params. ?keyword is IGNORED (it used to seed q and
  // prefill the box); ?focus only highlights a row on the current page; ?select (detail
  // page empty-state CTA) preselects one row so the bulk bar opens without a per-row
  // action. Strip all three without touching page/q/status/project (q stays owned by
  // the user's own search; no jump-derived q is ever mirrored into the URL).
  const legacy = ['keyword', 'focus', 'select'].some((k) => route.query[k] !== undefined)
  if (legacy) {
    router.replace({
      query: { ...route.query, keyword: undefined, focus: undefined, select: undefined },
    })
  }
  // The first page fetch rides useServerPage's own onMounted; the projects option list
  // and the badge data source load alongside it.
  api.get('/projects', { _silent: true }).then(({ data }: any) => {
    projects.value = data || []
  }).catch(() => { /* select degrades to the all-projects option only */ })
  loadGroupRefs()
})
</script>
