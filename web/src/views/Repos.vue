<template>
  <div>
    <div class="flex justify-end gap-2 mb-3">
      <DeniedButton
        class="btn btn-primary btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('repo.add') }}</DeniedButton>
      <!-- Scan import (RepoScan P0): batch registration via directory probing -->
      <DeniedButton
        class="btn btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="scanDlg = true"
      >{{ t('repo.scanBtn') }}</DeniedButton>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="8"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('repo.searchPh'), predicate: matchRepo }"
      @retry="load"
    >
      <template #columns>
        <th>{{ t('repo.colName') }}</th><th>{{ t('repo.colProject') }}</th><th>{{ t('repo.colUrl') }}</th><th>{{ t('repo.colFiles') }}</th><th>{{ t('repo.colApiGroups') }}</th><th>{{ t('repo.colApis') }}</th><th>{{ t('repo.colDatabases') }}</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td>{{ row.name }}</td>
          <td>
            <template v-if="row.project_id">{{ row.project_name }}</template>
            <!-- Project-unlinked badge (§4.1/§4.2): shown only in the "all projects" view; click to attach -->
            <template v-else>
              <DeniedButton
                v-if="isAllProjects"
                class="badge badge-ghost badge-sm text-base-content/50 hover:badge-warning"
                :denied="!canWrite"
                :denied-reason="deniedText"
                :title="canWrite ? t('repo.unlinkedTitle') : deniedText"
                @click="openAttachProject(row)"
              >{{ unlinkedProjectLabel }}</DeniedButton>
              <span v-else class="text-xs text-base-content/40">—</span>
            </template>
          </td>
          <td class="max-w-56">
            <!-- Truncated column: daisyUI tooltip shows the full value on hover (the former :title converged into data-tip) -->
            <div class="tooltip tooltip-left" :data-tip="row.url"><span class="block truncate">{{ row.url }}</span></div>
          </td>
          <td>{{ row.file_count }}</td>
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
          <td>{{ row.api_count }}</td>
          <td>{{ row.db_count }}</td>
          <td class="text-right whitespace-nowrap">
            <!-- P2-8: always-on top actions + more▾; A5: row-level long-task disable guards re-entry -->
            <DeniedButton
              class="btn btn-xs btn-ghost text-primary"
              :denied="!canWrite"
              :denied-reason="deniedText"
              :data-testid="`repo-scan-${row.id}`"
              :disabled="scanningId === row.id"
              @click="scan(row)"
            >
              <span v-if="scanningId === row.id" class="loading loading-spinner loading-xs"></span>{{ t('repo.perceptionIndex') }}
            </DeniedButton>
            <div class="dropdown dropdown-end inline-block" :class="{ 'opacity-50': scanningId === row.id }">
              <button class="btn btn-xs btn-ghost" tabindex="0" :disabled="scanningId === row.id" :aria-label="t('repo.moreAria')">{{ t('repo.more') }}</button>
              <ul tabindex="0" class="dropdown-content menu bg-base-100 rounded-box z-10 p-1 shadow border border-base-200 min-w-28">
                <!-- Force rebuild (SCV P1a Task 4): skips the incremental check; danger confirm dialog before the full rescan.
                     Disabled while ANY scan is in flight: scan() no-ops on the scanningId lock, and a confirmed
                     destructive action must never silently do nothing (delete-item convention: plain :disabled,
                     daisyUI menu dims it). -->
                <li>
                  <button
                    style="min-height: 36px"
                    class="text-error"
                    :data-testid="`repo-scan-force-${row.id}`"
                    :disabled="!canWrite || !!scanningId"
                    @click="scanForce(row)"
                  >{{ t('scv.forceAction') }}</button>
                </li>
                <!-- AI perception design (Task 10): entity:write gate; dispatch → 2s latest polling; done turns the menu item into "view draft" -->
                <li>
                  <button
                    style="min-height: 36px"
                    :class="{ 'text-primary': canWrite }"
                    :disabled="!canWrite || perceivePhase(row.id) === 'running'"
                    @click="perceive(row)"
                  >
                    <span v-if="perceivePhase(row.id) === 'running'" class="loading loading-spinner loading-xs"></span>
                    {{ perceivePhase(row.id) === 'done' ? t('perceive.viewDrafts') : t('perceive.action') }}
                  </button>
                </li>
                <!-- Browse-code drawer (Task 4A): read-only action, no canWrite gate (same as "file/KB") -->
                <li><button style="min-height: 36px" @click="openCodeBrowser(row)">{{ t('repoBrowser.browse') }}</button></li>
                <!-- UIUX-H busy: file/KB fetch their payload before the modal opens — the
                     clicked item disables and spins until it lands (busyMenuId single-flight) -->
                <li>
                  <button style="min-height: 36px" :disabled="busyMenuId === row.id" @click="showFiles(row)">
                    <span v-if="busyMenuId === row.id" class="loading loading-spinner loading-xs"></span>{{ t('repo.filesBtn') }}
                  </button>
                </li>
                <li>
                  <button style="min-height: 36px" :disabled="busyMenuId === row.id" @click="showKB(row)">
                    <span v-if="busyMenuId === row.id" class="loading loading-spinner loading-xs"></span>KB
                  </button>
                </li>
                <li><button style="min-height: 36px" :class="{ 'text-primary': canWrite }" :disabled="!canWrite" @click="openEdit(row)">{{ t('repo.edit') }}</button></li>
                <li class="border-t border-base-200"><button class="text-error" style="min-height: 36px" :disabled="!canWrite" @click="del(row)">{{ t('repo.del') }}</button></li>
              </ul>
            </div>
            <!-- D-2 structure badge (SCV P1a Task 5): fresh/stale only — none/unavailable render nothing;
                 the fresh tooltip (nodes/edges counts) is deferred until the read side feeds it -->
            <span
              v-if="row.structure_status === 'fresh' || row.structure_status === 'stale'"
              class="badge badge-xs ml-1"
              :class="[
                row.structure_status === 'fresh' ? 'badge-success badge-soft' : 'badge-warning',
                row.structure_status === 'stale' ? 'tooltip tooltip-left' : '',
              ]"
              :data-tip="row.structure_status === 'stale' ? t('graph.stateStale') : undefined"
              :data-testid="`repo-structure-badge-${row.id}`"
            >{{ t('scv.badgeGraph') }}</span>
            <!-- A5/SCV P1a Task 5: inline scan status (StagePills + terminal summary + retry matrix) -->
            <ScanStatusInline
              :repo-id="row.id"
              :state="scanStateOf(row.id)"
              :hint="scanningId === row.id ? scanHint : ''"
              :elapsed="scanningId === row.id ? scanElapsed : 0"
              @retry="(force) => onScanRetry(row, force)"
              @go-env="router.push('/settings/probes')"
            />
            <!-- AI perception status (Task 10): running=indeterminate while polling; failed=backend Result copy visible inline -->
            <div v-if="perceiveState(row.id)" class="w-full">
              <p v-if="perceiveState(row.id).phase === 'running'" class="text-xs text-base-content/50 mt-0.5">{{ t('perceive.running') }}</p>
              <p v-else-if="perceiveState(row.id).phase === 'failed'" class="text-xs text-error mt-0.5" role="alert">{{ t('perceive.failed') }}：{{ perceiveState(row.id).message }}</p>
              <progress v-if="perceiveState(row.id).phase === 'running'" class="progress progress-info w-full h-1" :aria-hidden="true"></progress>
            </div>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('repo.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('repo.add') }}</DeniedButton>
          {{ t('repo.or') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="scanDlg = true">{{ t('repo.scanBtn') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('repo.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('repo.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Register / edit (AppModal + useForm, A3) -->
    <AppModal :open="dlg" :title="form.id ? t('repo.editTitle') : t('repo.add')" max-w="max-w-xl" @close="dlg = false">
      <div class="space-y-3">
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

    <!-- Attach project (§4.2 inline quick entry: the convergence point for unlinked repos) -->
    <AppModal :open="attachDlg" :title="t('repo.attachProjectTitle')" @close="attachDlg = false">
      <p class="text-xs text-base-content/50 mb-3">{{ t('repo.attachProjectHint', { name: attachRepo?.name }) }}</p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('repo.colProject') }}<span class="text-error" aria-hidden="true">*</span></legend>
        <select
          v-model="attachProjectId"
          class="select select-bordered w-full"
          :class="{ 'select-error': attachErr }"
          :aria-invalid="!!attachErr"
          :aria-describedby="attachErr ? 'err-attach-project' : undefined"
        >
          <option disabled :value="0">{{ t('repo.pickProject') }}</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <p v-if="attachErr" id="err-attach-project" class="text-xs text-error mt-1" role="alert">{{ t('repo.errPickProject') }}</p>
      </fieldset>
      <div class="modal-action">
        <button class="btn" @click="attachDlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="attaching" @click="saveAttachProject">
          <span v-if="attaching" class="loading loading-spinner loading-sm"></span>{{ t('repo.save') }}
        </button>
      </div>
    </AppModal>

    <AppModal :open="fileDlg" :title="t('repo.filesTitle', { name: current?.name || '' })" max-w="max-w-2xl" @close="fileDlg = false">
      <div class="max-h-[60vh] overflow-y-auto">
        <table class="table table-zebra table-sm">
          <thead><tr><th>{{ t('repo.colPath') }}</th><th>{{ t('repo.colSize') }}</th><th>{{ t('repo.colHash') }}</th></tr></thead>
          <tbody>
            <tr v-for="f in files" :key="f.path"><td class="text-xs">{{ f.path }}</td><td>{{ f.size }}</td><td class="text-xs">{{ f.content_hash }}</td></tr>
          </tbody>
        </table>
      </div>
      <div class="modal-action"><button class="btn" @click="fileDlg = false">{{ t('repo.close') }}</button></div>
    </AppModal>

    <AppModal :open="kbDlg" :title="t('repo.kbTitle', { name: current?.name || '' })" max-w="max-w-3xl" @close="kbDlg = false">
      <div v-if="!kbDocs.length" class="text-sm text-base-content/40 py-6 text-center">{{ t('repo.kbEmpty') }}</div>
      <div v-else>
        <div class="tabs tabs-bordered mb-2">
          <button v-for="k in kbDocs" :key="k.kind" class="tab" :class="{ 'tab-active': kbTab === k.kind }" @click="kbTab = k.kind">{{ k.kind }}</button>
        </div>
        <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[55vh] overflow-auto">{{ kbDocs.find((k) => k.kind === kbTab)?.content }}</pre>
      </div>
      <div class="modal-action"><button class="btn" @click="kbDlg = false">{{ t('repo.close') }}</button></div>
    </AppModal>

    <!-- Scan import (RepoScan P0): directory probe → preview checkboxes → batch registration -->
    <ScanImportDialog
      :open="scanDlg"
      :projects="projects"
      :default-project-id="project.projectId || null"
      @close="scanDlg = false"
      @imported="load"
    />

    <!-- Code-browsing drawer (Task 4A): async component + v-if — shiki and language chunks load only on first open -->
    <RepoBrowser
      v-if="codeDlg"
      :open="codeDlg"
      :repo-id="codeRepo?.id || 0"
      :repo-name="codeRepo?.name || ''"
      @close="codeDlg = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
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
import { rbacDeniedText, unlinkedProjectLabel } from '../ui/labels'

// Code-browsing drawer (Task 4A): defineAsyncComponent code-splitting — shiki only enters that async chunk
const RepoBrowser = defineAsyncComponent(() => import('../ui/RepoBrowser.vue'))
const { t } = useI18n()

const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])
const project = useProject()
// The unlinked badge shows only in the "all projects" view (with a specific project selected the backend filters strictly; unlinked rows don't appear)
const isAllProjects = computed(() => project.projectId === 0)

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const fileDlg = ref(false)
const kbDlg = ref(false)
const scanDlg = ref(false)
const browseDlg = ref(false)
const files = ref<any[]>([])
const kbDocs = ref<any[]>([])
const kbTab = ref('')
const current = ref<any>(null)

// P1-7 jump context (repo entity target page)
const highlightId = ref<number | null>(null)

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

const { data: pageData, loading, error, reload: load } = useAsyncPage(async () => {
  const [{ data }, { data: p }] = await Promise.all([
    api.get('/repos', { _silent: true }),
    api.get('/projects', { _silent: true }),
  ])
  return { list: data || [], projects: p }
})
const list = computed(() => pageData.value?.list || [])
const projects = computed(() => pageData.value?.projects || [])

const matchRepo = (row: any, kw: string) =>
  `${row.name} ${row.project_name || ''} ${row.url || ''}`.toLowerCase().includes(kw.toLowerCase())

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
function openCreate() {
  reset({ project_id: projects.value[0]?.id ?? null, default_branch: 'main' })
  dlg.value = true
}
function openEdit(row: any) {
  reset({ ...row, token: '' })
  dlg.value = true
}

async function save() {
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
const { stateOf: scanStateOf, start: startScan, adopt: adoptScans, clearUnseen } = useRepoScan({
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
      const name = (list.value || []).find((r: any) => r.id === repoId)?.name || `#${repoId}`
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
    r.scv?.graph ? { action: { label: t('scv.viewGraph'), onClick: () => openCodeBrowser(row) } } : undefined,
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

// Inline retry events from ScanStatusInline: force rebuild keeps the T4 danger confirm
// (destructive: overwrites kb:write manual edits); a plain retry goes straight through.
async function onScanRetry(row: any, force: boolean) {
  if (force) return scanForce(row)
  scan(row, false)
}

// Force rebuild (SCV P1a Task 4): kb.regenConfirm precedent — danger confirm with the action as
// the confirm button copy, then the regular scan path with force:true (shares the scanningId lock).
async function scanForce(row: any) {
  if (!canWrite.value) return
  const ok = await confirmDialog(t('scv.forceConfirm', { name: row.name }), t('scv.forceConfirmTitle'), {
    confirmText: t('scv.forceAction'),
    tone: 'danger',
  })
  if (!ok) return
  scan(row, true)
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
function designPathOf(kinds: string): string {
  const set = new Set((kinds || '').split(',').map((k) => k.trim()))
  if (set.has('enum')) return '/enum-designs'
  if (set.has('database')) return '/database-designs'
  return '/redis-keys'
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
  if (!canWrite.value) return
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

// Once the list is ready, adopt in-flight tasks (restore polling after reload/navigation; rows with local state are left alone)
let perceptionsResumed = false
watch(list, (rows) => {
  if (perceptionsResumed || !rows.length) return
  perceptionsResumed = true
  rows.forEach(async (row: any) => {
    if (perceiveDisposed || perceiveStates.value[row.id]) return
    try {
      const { data } = await api.get(`/repos/${row.id}/perception/latest`, { _silent: true })
      if (perceiveDisposed) return // unmounted during the await: don't adopt, don't restore polling
      if (data.status === 'queued' || data.status === 'running') {
        perceiveStates.value[row.id] = { phase: 'running' }
        schedulePerceivePoll(row, 1)
      }
    } catch { /* 404 no task, ignore */ }
  })
})

onUnmounted(() => {
  perceiveDisposed = true // set the sentinel before clearing timers: in-flight GET responses hit no-ops the whole way
  perceiveTimers.forEach((timer) => clearTimeout(timer))
  perceiveTimers.clear()
})

// SCV P1a Task 5 + PM-P0-5 — page-load scan adopt sweep (perceive precedent): once the list is
// ready, silent progress GETs over the visible rows restore the inline running state for scans
// this page didn't start (reload / other tab / another user). Terminal entries adopt as the
// row's inline last outcome with the one-shot adoptedUnseen mention (see the useRepoScan onTerminal handler).
let scansAdopted = false
watch(list, (rows) => {
  if (scansAdopted || !rows.length) return
  scansAdopted = true
  adoptScans(rows)
})

// ---------- Attaching unlinked projects (§4.2: dropdown changes project_id, PUT /repos/:id) ----------
const attachDlg = ref(false)
const attachRepo = ref<any>(null)
const attachProjectId = ref(0)
const attachErr = ref('')
const attaching = ref(false)

function openAttachProject(row: any) {
  attachRepo.value = row
  attachProjectId.value = 0
  attachErr.value = ''
  attachDlg.value = true
}

async function saveAttachProject() {
  if (!attachProjectId.value) {
    attachErr.value = 'project' // truthy marker; display copy via t('repo.errPickProject') in the template
    return
  }
  attaching.value = true
  try {
    // Full body (same path as the edit form): an empty token keeps the original ciphertext
    await api.put(`/repos/${attachRepo.value.id}`, { ...attachRepo.value, project_id: attachProjectId.value })
    attachDlg.value = false
    toast(t('repo.attachedToast', { name: projects.value.find((p) => p.id === attachProjectId.value)?.name || '' }), 'success')
    load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    attaching.value = false
  }
}

// UIUX-H busy: the More menu's file/KB entries await their payload before the modal
// opens — this single-flight lock disables the clicked item (with a spinner) so a slow
// GET reads as busy instead of a dead click (same shape as scanningId above).
const busyMenuId = ref<number | null>(null)
async function showFiles(row: any) {
  if (busyMenuId.value !== null) return
  busyMenuId.value = row.id
  try {
    current.value = row
    const { data } = await api.get(`/repos/${row.id}/files`)
    files.value = data
    fileDlg.value = true
  } finally {
    busyMenuId.value = null
  }
}

// ---------- Code-browsing drawer (Task 4A): open/close controlled by this component; RepoBrowser only takes repoId ----------
const codeDlg = ref(false)
const codeRepo = ref<any>(null)

function openCodeBrowser(row: any) {
  codeRepo.value = row
  codeDlg.value = true
}
async function showKB(row: any) {
  if (busyMenuId.value !== null) return
  busyMenuId.value = row.id
  try {
    current.value = row
    const { data } = await api.get(`/repos/${row.id}/kb`)
    kbDocs.value = data
    kbTab.value = data[0]?.kind || ''
    kbDlg.value = true
  } finally {
    busyMenuId.value = null
  }
}
async function del(row: any) {
  if (!canWrite.value) return
  if (!(await confirmDialog(t('repo.deleteConfirm', { name: row.name }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/repos/${row.id}`)
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

onMounted(() => {
  // P1-7: consume ?focus/&keyword (from impact-surface/Chat jumps), then replace to drop the query
  const focus = Number(route.query.focus)
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  if (focus > 0) highlightId.value = focus
  if (focus > 0 || kw) router.replace({ query: {} })
  // Badge data source (attach editing lives on the APIs page; read-only display here)
  loadGroupRefs()
})
</script>
