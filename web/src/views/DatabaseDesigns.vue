<template>
  <div>
    <!-- Batch perception strip (spec 5.2/5.3): running per-repo badges or the terminal
         summary + confirm-all; rendered only while a batch is known and not dismissed -->
    <PerceiveStatusStrip
      v-if="stripVisible && phase !== 'idle'"
      v-model:draft-filter-on="draftOnly"
      :phase="phase"
      :per-repo="perRepo"
      :summary="summary"
      :repos="perceiveRepos"
      :poll-slowdown="pollSlowdown"
      :error="perceiveError"
      :confirming="confirming"
      @dismiss="onDismissStrip"
      @confirm-all="onConfirmAll"
      @retry-failed="retryFailed()"
    />

    <!-- Multi-select review (2026-12-07 ruling): one Confirm and one Reject for the whole
         selection. Rows no longer carry their own confirm/reject buttons. -->
    <BulkActionBar
      :count="selection.count.value"
      :region-label="t('designs.bulkAria')"
      :selected-text="t('bulk.selectedN', { n: selection.count.value })"
      :clear-text="t('bulk.clear')"
      :busy="bulkBusy"
      :done="bulkDone"
      :total="bulkTotal"
      :progress-text="t('bulk.progress', { done: bulkDone, total: bulkTotal })"
      @clear="selection.clear()"
    >
      <template #hint>
        <span v-if="selection.count.value > reviewableRows.length" class="text-xs text-base-content/50">
          {{ t('designs.bulkDraftHint', { n: reviewableRows.length, total: selection.count.value }) }}
        </span>
      </template>
      <DeniedButton
        class="btn btn-primary btn-sm btn-outline min-h-10"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="bulkBusy || reviewableRows.length === 0"
        data-testid="db-bulk-confirm"
        @click="bulkConfirm"
      >{{ t('designs.confirmBtn') }}</DeniedButton>
      <DeniedButton
        class="btn btn-ghost btn-sm text-error"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="bulkBusy || reviewableRows.length === 0"
        data-testid="db-bulk-reject"
        @click="bulkReject"
      >{{ t('designs.rejectBtn') }}</DeniedButton>
    </BulkActionBar>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="rows"
      :loading="loading"
      :error="error"
      :columns="7"
      :searchable="{ placeholder: t('designs.searchDatabase'), predicate: matchRow }"
      @page-rows-change="onPageRows"
      @retry="reload"
    >
      <template #toolbar>
        <!-- AI batch perception entry (spec 5.1): beside the create button, one instance per page -->
        <PerceiveToolbar
          :repos="perceiveRepos"
          :loading="reposLoading"
          :phase="phase"
          :can-write="canWrite"
          :denied-text="deniedText"
          :strip-visible="stripVisible"
          @dispatch="onPerceive"
          @restore="restoreStrip()"
        />
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="openCreate"
        >{{ t('designs.createDatabase') }}</DeniedButton>
      </template>
      <template #columns>
        <th scope="col" class="w-10 selection-cell">
          <SelectionCheckbox
            :checked="selection.allSelected.value"
            :indeterminate="selection.someSelected.value"
            :label="t('designs.bulkSelectAllAria')"
            :disabled="!pageRows.length"
            data-testid="db-select-all"
            @toggle="selection.toggleAll()"
          />
        </th>
        <th>{{ t('designs.designId') }}</th><th>{{ t('designs.name') }}</th><th>{{ t('designs.database') }}</th><th>{{ t('designs.repo') }}</th><th>{{ t('designs.status') }}</th><th></th>
      </template>
      <template #row="{ row }">
        <tr
          class="cursor-pointer hover:bg-base-200/60"
          data-testid="design-row"
          @click="openDetail(row, $event)"
        >
          <td class="w-10 selection-cell" @click.stop>
            <SelectionCheckbox
              :checked="selection.isSelected(row)"
              :label="t('designs.bulkSelectRowAria', { name: row.name })"
              :data-testid="`db-select-${row.id}`"
              @toggle="(shift) => selection.toggle(row, shift)"
            />
          </td>
          <td><DesignIdCell :design-id="registry.metaOf(row.id)?.design_id" /></td>
          <td>{{ row.name }}</td>
          <td>{{ dbName(row.database_id) }}</td>
          <td>{{ repoName(row.repo_id) }}</td>
          <td><DesignStatusCell :status="registry.statusOf(row.id, row.status)" :source="row.source" /></td>
          <td class="text-right whitespace-nowrap" @click.stop>
            <DraftActionsCell
              :status="registry.statusOf(row.id, row.status)"
              :can-write="canWrite"
              :denied-text="deniedText"
              bulk
              @edit="openEdit(row)"
              @delete="del(row)"
            />
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('designs.emptyDatabase') }}——<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('designs.register') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('designs.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('designs.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Create/edit (AppModal + useForm: name required, TablesJSON validated via JSON.parse) -->
    <AppModal :open="dlg" :title="editing ? t('designs.editDatabase') : t('designs.createDatabase')" @close="dlg = false">
      <div class="flex flex-col gap-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('designs.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.repo') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <!-- repo ownership is immutable after create (PUT rejects repo_id changes), locked when editing -->
          <select
            v-model="form.repo_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.repo_id }"
            :disabled="!!editing"
          >
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
          <p v-if="errors.repo_id" class="text-xs text-error mt-1" role="alert">{{ t('designs.errRepo') }}</p>
        </fieldset>
        <div class="grid grid-cols-12 cols-1 sm:cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('designs.name') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <!-- name is the natural key (repo, name), immutable after create -->
            <input
              v-model="form.name"
              class="input input-bordered w-full"
              :placeholder="t('designs.dbNamePh')"
              :class="{ 'input-error': errors.name }"
              :aria-invalid="!!errors.name"
              :disabled="!!editing"
            />
            <p v-if="errors.name" class="text-xs text-error mt-1" role="alert">{{ t('designs.errName') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('designs.database') }}</legend>
            <select v-model="form.database_id" class="select select-bordered w-full">
              <option :value="0">{{ t('designs.noDatabase') }}</option>
              <option v-for="d in databases" :key="d.id" :value="d.id">{{ d.name }}</option>
            </select>
          </fieldset>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.description') }}</legend>
          <textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.tablesJson') }}</legend>
          <textarea
            v-model="form.tables_json"
            class="textarea textarea-bordered w-full font-mono text-xs"
            :class="{ 'textarea-error': errors.tables_json }"
            :aria-invalid="!!errors.tables_json"
            placeholder='{"users": {"columns": ["id", "name"]}}'
          ></textarea>
          <p v-if="errors.tables_json" class="text-xs text-error mt-1" role="alert">{{ t('designs.errJson') }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('designs.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('designs.save') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import BulkActionBar from '../ui/BulkActionBar.vue'
import SelectionCheckbox from '../ui/SelectionCheckbox.vue'
import { useBulkSelection } from '../ui/useBulkSelection'
import { useForm } from '../ui/useForm'
import { useDesignsCrud } from './designs/useDesignsCrud'
import { useDesignPerceive } from './designs/useDesignPerceive'
import PerceiveToolbar from './designs/PerceiveToolbar.vue'
import PerceiveStatusStrip from './designs/PerceiveStatusStrip.vue'
import DesignStatusCell from './designs/DesignStatusCell.vue'
import DraftActionsCell from './designs/DraftActionsCell.vue'
import DesignIdCell from './designs/DesignIdCell.vue'
import { useDesignRegistry } from './designs/useDesignRegistry'
import { isDraftLike } from './designs/status'
import { useDesignRowNav } from './designs/useDesignRowNav'

const { t } = useI18n()

// Unified identity: the DS key and lifecycle status live in app_design_registry, not in the
// per-kind table. Merge them into each row so every design owns an id and a status.
const registry = useDesignRegistry('db')

const page = ref(1)
const keyword = ref('')

// Only empty/valid JSON passes (a structured editor is out of scope this phase; textarea + JSON.parse validation)
const isJSON = (v: string) => {
  if (!v.trim()) return true
  try { JSON.parse(v); return true } catch { return false }
}

const { form, errors, run, reset } = useForm(
  {
    repo_id: [{ type: 'custom', msg: 'repo', check: (v) => !!v }],
    name: [{ type: 'required', msg: 'name' }],
    tables_json: [{ type: 'custom', msg: 'json', check: (v) => isJSON(String(v ?? '')) }],
  },
  { repo_id: null as number | null, name: '', database_id: 0, description: '', tables_json: '' },
)

// List projection of GET /design/db (repo_name resolution happens client-side via /repos;
// renamed from /database-designs in platform-hardening §3)
interface DbDesignRow {
  id: number
  repo_id: number
  database_id: number
  name: string
  description: string
  tables_json: string
  status: string
  source: string
}

// Domain differences stay explicit in this config: the 3-way load (designs + repos +
// databases), the search predicate below, and the PUT echo body. Everything else —
// dialog state machine, draft confirm/reject, delete, RBAC — is shared in useDesignsCrud.
const crud = useDesignsCrud<DbDesignRow>({
  apiBase: '/design/db',
  displayName: (row) => row.name,
  i18nKeys: {
    rejectText: 'designs.rejectText', rejectTitle: 'designs.rejectTitle',
    deleteText: 'designs.deleteTextDatabase', deleteTitle: 'designs.deleteTitle',
  },
  load: async (): Promise<{ list: DbDesignRow[]; repos: any[]; databases: any[] }> => {
    const [{ data: l }, { data: r }, { data: db }] = await Promise.all([
      api.get('/design/db', { _silent: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
      api.get('/databases', { _silent: true }),
    ])
    return { list: l || [], repos: r || [], databases: db || [] }
  },
  // PUT full replacement: repo_id/name/status/source echo the current row (the server
  // rejects repo_id changes; name is the natural key (repo, name), immutable after create)
  buildPutBody: (editing, form) => ({
    id: editing.id,
    repo_id: editing.repo_id,
    database_id: form.database_id,
    name: editing.name,
    description: form.description,
    tables_json: form.tables_json,
    status: editing.status,
    source: editing.source,
  }),
  reset,
  createForm: () => ({ repo_id: repos.value[0]?.id ?? null }),
  editForm: (row) => ({ repo_id: row.repo_id, name: row.name, database_id: row.database_id || 0, description: row.description, tables_json: row.tables_json || '' }),
  onMutated: registry.reload,
})
const { data, loading, error, reload, list, canWrite, deniedText, dlg, saving, editing, openCreate, openEdit, submit, del } = crud
const save = () => submit(run, form)

const repos = computed(() => data.value?.repos || [])
const databases = computed(() => data.value?.databases || [])

const repoName = (id: number) => repos.value.find((r) => r.id === id)?.name || '—'
const dbName = (id: number) => (id ? databases.value.find((d) => d.id === id)?.name || '—' : '—')
const matchRow = (row: any, kw: string) =>
  `${row.name} ${row.description || ''} ${repoName(row.repo_id)} ${dbName(row.database_id)}`.toLowerCase().includes(kw.toLowerCase())

// ---------- Batch AI perception (design-auto-perception Task 15; composable = T14) ----------
// ONE instance per page (polling/adopt/single-flight live inside it). The strip's chip
// toggles the page-side draft filter below; the table keeps working while a poll runs.
const {
  repos: perceiveRepos, reposLoading, phase, perRepo, summary,
  error: perceiveError, stripVisible, pollSlowdown,
  dispatch, retryFailed, confirmAll, dismissStrip, restoreStrip,
} = useDesignPerceive('database')

const draftOnly = ref(false)

// ---------- Multi-select review (bulk confirm / reject) ----------
// DataTable's page-rows hook feeds the shared selection model: only rendered rows
// can be selected, and a page turn / search / filter change clears them.
const pageRows = ref<DbDesignRow[]>([])
const selection = useBulkSelection<DbDesignRow>({
  rows: pageRows,
  resetOn: [page, keyword, draftOnly],
})
function onPageRows(rows: unknown[]) {
  pageRows.value = rows as DbDesignRow[]
}
const bulkBusy = ref(false)
const bulkDone = ref(0)
const bulkTotal = ref(0)
// Only draft-like designs are actionable. A selection that also holds confirmed
// rows still counts in the bar, but the two buttons act on the draft subset.
const reviewableRows = computed(() =>
  selection.selectedRows.value.filter((r) => isDraftLike(registry.statusOf(r.id, r.status))))
// The whole row is the navigation target; the DS key comes from the registry.
const openDetail = useDesignRowNav<DbDesignRow>('db', (r) => registry.metaOf(r.id)?.design_id)

// Confirm rides the transactional batch endpoint (one graph rebuild, one registry
// sync); reject has no batch endpoint, so it is a serial queue over the per-id path.
async function bulkConfirm() {
  if (!canWrite.value || bulkBusy.value) return
  const rows = reviewableRows.value.slice()
  if (!rows.length) return
  bulkBusy.value = true
  bulkDone.value = 0
  bulkTotal.value = rows.length
  try {
    const { data: res } = await api.post('/designs/confirm-batch', {
      items: [{ kind: 'database', ids: rows.map((r) => r.id) }],
    })
    bulkDone.value = rows.length
    toast(t('designs.perceive.confirmedAll', {
      confirmed: res?.confirmed ?? rows.length, skipped: res?.skipped ?? 0,
    }), 'success')
    selection.clear()
    reload()
    registry.reload()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    bulkBusy.value = false
    bulkDone.value = 0
    bulkTotal.value = 0
  }
}

async function bulkReject() {
  if (!canWrite.value || bulkBusy.value) return
  const rows = reviewableRows.value.slice()
  if (!rows.length) return
  const ok = await confirmDialog(
    t('designs.bulkRejectText', { n: rows.length }),
    t('designs.bulkRejectTitle'),
    { tone: 'danger', confirmText: t('designs.rejectBtn'), cancelText: t('designs.cancel') },
  )
  if (!ok) return
  bulkBusy.value = true
  bulkDone.value = 0
  bulkTotal.value = rows.length
  let done = 0
  try {
    for (const row of rows) {
      try {
        await api.post(`/design/db/${row.id}/reject`)
        done++
      } catch (e) {
        toast(errMsg(e), 'error')
      }
      bulkDone.value++
    }
    if (done) toast(t('designs.bulkRejected', { n: done }), 'success')
    selection.clear()
    reload()
    registry.reload()
  } finally {
    bulkBusy.value = false
    bulkDone.value = 0
    bulkTotal.value = 0
  }
}

// Client-side status filter bound to the strip chip/badge (spec §5.3) — the list itself
// never reloads mid-poll; only the visible slice narrows.
const rows = computed(() => (draftOnly.value ? list.value.filter((r) => r.status === 'draft') : list.value))

// Empty selection guard (T14 binding): dispatch([]) would 400 PERCEPTION_BATCH_EMPTY —
// the toolbar only ever emits 'all' or a non-empty single-repo id, but the page holds the
// guard as the last line of defense.
async function onPerceive(target: number[] | 'all') {
  if (target !== 'all' && target.length === 0) return
  await dispatch(target)
}

// Confirm-all (spec 5.3): confirmDialog default tone enumerating per-repo counts + the
// "other drafts unaffected" note; the double-click guard is ours (T14 binding) — the
// strip button disables while `confirming` spans the dialog AND the POST.
const confirming = ref(false)
async function onConfirmAll() {
  if (confirming.value) return
  confirming.value = true
  try {
    const withDrafts = perRepo.value.filter((r) => r.draft_ids.length > 0)
    const n = withDrafts.reduce((s, r) => s + r.draft_ids.length, 0)
    const byRepo = withDrafts.map((r) => `${r.name}×${r.draft_ids.length}`).join(' · ')
    const ok = await confirmDialog(
      t('designs.perceive.confirmAllText', { n, repos: byRepo }),
      t('designs.perceive.confirmAllTitle'),
      { confirmText: t('designs.perceive.confirmAll', { n }), cancelText: t('designs.cancel') },
    )
    if (!ok) return
    const res = await confirmAll()
    if (res) {
      // {confirmed, skipped} both reported (spec v1.2: manual rejects make confirmed < N)
      toast(t('designs.perceive.confirmedAll', { confirmed: res.confirmed, skipped: res.skipped }), 'success')
      // The drained batch hides its filter row; drop the draft slice with it, or the
      // freshly-confirmed list would read as empty (client-side filter, no other toggle).
      draftOnly.value = false
      reload()
    }
  } finally {
    confirming.value = false
  }
}

// Dismissing the terminal strip removes the only visible filter toggle with it — always
// drop the draft slice so the table never ends up filtered with no way back.
function onDismissStrip() {
  draftOnly.value = false
  dismissStrip()
}

// One reload when the batch settles (spec §5.2: the list never refreshes mid-poll to
// avoid pagination jumps; adopt-terminal on mount lands here from 'idle' → no fetch).
watch(phase, (nv, ov) => {
  if ((nv === 'done' || nv === 'partial_failed') && ov === 'running') reload()
})
</script>
