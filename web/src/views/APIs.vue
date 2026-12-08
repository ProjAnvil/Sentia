<template>
  <div>
    <!-- Four-state contract: first-load skeleton / error retry / content (empty-group guide + main layout) -->
    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" :title="t('apis.loadFailed')" @retry="reload" />

    <template v-else>
      <!-- Zero groups: dual-entry empty card (wireframe A-1). Toolbar/aside do not render in this
           state; the import entry says "import file" (not the toolbar's plain "import") per §G's naming note.
           Import auto-creates groups from the file, so grouping is no longer a forced first step. -->
      <div v-if="!groups.length" class="card bg-base-100 shadow-sm py-16 text-center">
        <div class="flex justify-center mb-3 text-base-content/40"><Icon name="braces" :size="36" /></div>
        <h3 class="font-bold text-lg mb-2">{{ t('apis.emptyNoGroupsTitle') }}</h3>
        <p class="text-sm text-base-content/60 mb-4">{{ t('apis.emptyNoGroupsDesc') }}</p>
        <div class="flex justify-center gap-2">
          <DeniedButton class="btn btn-primary btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="createGroup">{{ t('apis.createGroup') }}</DeniedButton>
          <DeniedButton class="btn btn-outline btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="openImport"><Icon name="upload" :size="16" />{{ t('apis.emptyImportEntry') }}</DeniedButton>
        </div>
      </div>

      <div v-else class="flex flex-col lg:flex-row gap-4 items-stretch">
        <GroupAside
          :groups="asideGroups" :current-id="currentId" :can-write="canWrite" :denied-text="deniedText" :repos="repos" :repo-links="repoLinks"
          @select="selectGroup" @create="createGroup" @rename="renameGroup" @delete="delGroup" @attach="openAttach"
        />
        <div class="flex-1 min-w-0 w-full">
          <ApiToolbar
            v-model:keyword="keyword" v-model:repo-filter="repoFilter" :repos="repos" :can-write="canWrite" :denied-text="deniedText"
            :searching="searching" :export-disabled="!apis.length" :checked-count="checkedIds.length" :bulk-busy="bulkBusy"
            @create-api="openCreate" @create-group="createGroup" @import="openImport" @export="exportModal?.open()" @bulk-delete="bulkDelete"
          />
          <ApiTable
            v-model="checkedIds" :rows="rows" :search-mode="searchMode" :keyword="keyword" :total="searchTotal"
            :shown="searchRows.length" :truncated="truncated" :can-write="canWrite" :denied-text="deniedText"
            :editing-id="editingId" :acting-id="actingId" :design-rows="designRows"
            @jump-group="jumpToGroup" @open="openDetail" @edit="openEdit" @dup="dup" @open-design="openDesignDetail"
          />
        </div>
      </div>
    </template>

    <ApiFormModal ref="apiForm" :groups="groups" @saved="refresh" />
    <ApiDetailPanel :open="detailOpen" :api-id="detailId" @close="closeDetail" />
    <ImportModal ref="importModal" @imported="refresh" />
    <ExportModal ref="exportModal" :groups="groups" :repos="repos" :repo-links="repoLinks" />
    <GroupModal ref="groupModal" :repos="repos" :repo-links="repoLinks" @saved="onGroupSaved" />
    <AttachModal ref="attachModal" @saved="refresh" />
  </div>
</template>

<script setup lang="ts">
// Page orchestrator (apis-redesign 2026-11-13 §A.3): currentId/checkedIds state, delegation
// to the views/apis/* children and the mutation flows that need cross-child coordination
// (selection after create, refresh after attach). Data loading/search/deep-link live in
// useApisData; each modal owns its own form + save orchestration.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import Icon from '../ui/Icon.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useAuth } from '../stores/auth'
import { rbacDeniedText } from '../ui/labels'
import GroupAside from './apis/GroupAside.vue'
import ApiToolbar from './apis/ApiToolbar.vue'
import ApiTable from './apis/ApiTable.vue'
import ApiFormModal from './apis/ApiFormModal.vue'
import ApiDetailPanel from './apis/ApiDetailPanel.vue'
import ImportModal from './apis/ImportModal.vue'
import ExportModal from './apis/ExportModal.vue'
import GroupModal from './apis/GroupModal.vue'
import AttachModal from './apis/AttachModal.vue'
import { useApisData } from './apis/useApisData'
import { useDesignRegistry } from './designs/useDesignRegistry'
import type { ApiGroup, ApiItem } from './apis/types'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const checkedIds = ref<number[]>([])
const {
  groups, filteredGroups, repos, repoLinks, currentId, repoFilter,
  keyword, searchRows, searchTotal, searching,
  apis, searchMode, truncated, rows,
  selectGroup, jumpToGroup, refresh: refreshApis, loading, error, reload,
} = useApisData(checkedIds)
// Design identity is a separate read plane. Every mutation that reshapes the API list must
// also re-read the registry so newly created/imported designs pick up their DS key.
const { rows: designRows, reload: reloadDesigns } = useDesignRegistry('api')
async function refresh() {
  await refreshApis()
  void reloadDesigns()
}
// The aside mirrors the microservice-filtered group list (filter lives in the toolbar)
const asideGroups = filteredGroups

const apiForm = ref<InstanceType<typeof ApiFormModal>>()
const importModal = ref<InstanceType<typeof ImportModal>>()
const exportModal = ref<InstanceType<typeof ExportModal>>()
const groupModal = ref<InstanceType<typeof GroupModal>>()
const attachModal = ref<InstanceType<typeof AttachModal>>()

// ---------- Groups ----------
// Permission guards are gone from these handlers: every write entry (toolbar/aside/table/
// empty-state) is a DeniedButton in the child components, which intercepts a denied click
// with an explaining toast before the event reaches here (disabled-semantics matrix).
function createGroup() {
  groupModal.value?.open()
}
function renameGroup(g: ApiGroup) {
  groupModal.value?.open(g)
}
// Create success: select the new group + attached/unattached toast (dual copy kept); rename/failure: refresh only
function onGroupSaved(gid: number | null, attached: number | null) {
  if (gid != null) {
    currentId.value = gid
    if (attached !== null) {
      toast(attached ? t('apis.groupCreatedAttached', { n: attached }) : t('apis.groupCreatedUnattached'), attached ? 'success' : 'warning')
    }
  }
  refresh()
}
async function delGroup(g: ApiGroup) {
  if (!(await confirmDialog(t('apis.delGroupConfirm', { name: g.name, n: g.apis.length }), t('apis.delGroupTitle'), { tone: 'danger' }))) return
  try {
    await api.delete(`/knot/groups/${g.id}`)
    toast(t('apis.groupDeletedToast'), 'success')
    refresh()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Attach (P1-2 single edit entry; mapping re-fetched on every open to stay fresh) ----------
async function openAttach(g: ApiGroup) {
  await refresh().catch(() => undefined)
  const attached = new Set(repoLinks.value.filter((l) => l.group_id === g.id).map((l) => l.repo_id))
  attachModal.value?.open(g, repos.value.filter((r) => attached.has(r.id)).map((r) => r.id))
}

// ---------- APIs ----------
// The toolbar only renders with groups present, so openCreate always has candidates;
// the group itself is still an explicit required pick inside the modal (AC-B4).
function openCreate() {
  apiForm.value?.openCreate(currentId.value)
}
// Single-flight edit lock (UIUX-H): openEdit awaits GET /knot/apis/:id (the parameter
// trees only live there) before the modal opens — the clicked row's edit button spins
// and disables for the whole fetch, mirroring Repos' scanningId pattern.
const editingId = ref<number | null>(null)
async function openEdit(row: ApiItem) {
  if (editingId.value !== null) return
  editingId.value = row.id
  try {
    await apiForm.value?.openEdit(row)
  } finally {
    editingId.value = null
  }
}
// Row-level action lock (PM): duplicate is double-click prone during its POST —
// one in-flight action per row, the button disables.
const actingId = ref<number | null>(null)
// Bulk delete (2026-11-18): no per-row delete; multi-select checkboxes + one toolbar
// button with a counted danger confirm.
const bulkBusy = ref(false)
const detailOpen = ref(false)
const detailId = ref<number | null>(null)
// URL sync (?api=<id>, shareable-detail ruling 2026-11-20): the detail panel's state
// lives in the address bar; a shared link opens the same API detail on arrival.
const route = useRoute()
const router = useRouter()
function syncDetailQuery(v: string) {
  const rest = { ...route.query }
  if (v) rest.api = v
  else delete rest.api
  router.replace({ query: rest })
}
function openDetail(row: ApiItem) {
  detailId.value = row.id
  detailOpen.value = true
  syncDetailQuery(String(row.id))
}
function closeDetail() {
  detailOpen.value = false
  syncDetailQuery('')
}
// Row click (any non-interactive cell) opens the unified design detail page; the
// name button keeps the in-page slide-over at ?api=<id>.
function openDesignDetail(designId: string) {
  void router.push(`/design/api/${designId}`)
}
// Deep link: ?api=<id> opens the panel immediately (the panel fetches by id itself).
onMounted(() => {
  const q = String(Array.isArray(route.query.api) ? route.query.api[0] : route.query.api || '')
  if (q && /^\d+$/.test(q)) {
    detailId.value = Number(q)
    detailOpen.value = true
  }
})
async function bulkDelete() {
  if (!checkedIds.value.length || bulkBusy.value) return
  if (!(await confirmDialog(t('apis.bulkDeleteConfirm', { n: checkedIds.value.length }), undefined, { tone: 'danger' }))) return
  bulkBusy.value = true
  const ids = [...checkedIds.value]
  try {
    let failed = 0
    for (const id of ids) {
      try { await api.delete(`/knot/apis/${id}`) } catch { failed++ }
    }
    if (failed) toast(t('apis.bulkDeletePartialToast', { ok: ids.length - failed, fail: failed }), 'warning')
    else toast(t('apis.bulkDeleteToast', { n: ids.length }), 'success')
    checkedIds.value = []
    refresh()
  } finally {
    bulkBusy.value = false
  }
}
async function dup(row: ApiItem) {
  if (actingId.value !== null) return
  actingId.value = row.id
  try {
    await api.post(`/knot/apis/${row.id}/duplicate`)
    toast(t('apis.dupToast'), 'success')
    refresh()
  } catch (e) { toast(errMsg(e), 'error') } finally {
    actingId.value = null
  }
}

// ---------- Import ----------
function openImport() {
  importModal.value?.open()
}
</script>
