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

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="rows"
      :loading="loading"
      :error="error"
      :columns="8"
      :searchable="{ placeholder: t('designs.searchEnum'), predicate: matchRow }"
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
        <select
          v-model.number="repoFilter"
          class="select select-bordered select-sm w-40"
          :aria-label="t('designs.repoFilterAria')"
          data-testid="designs-repo-filter"
        >
          <option :value="0">{{ t('designs.repoFilterAll') }}</option>
          <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="openCreate"
        >{{ t('designs.createEnum') }}</DeniedButton>
      </template>
      <template #columns>
        <th>{{ t('designs.designId') }}</th><th>{{ t('designs.name') }}</th><th>{{ t('designs.code') }}</th><th>{{ t('designs.description') }}</th><th>{{ t('designs.values') }}</th><th>{{ t('designs.repo') }}</th><th>{{ t('designs.status') }}</th><th></th>
      </template>
      <template #row="{ row }">
        <tr class="cursor-pointer hover:bg-base-200/60" data-testid="design-row" @click="openDetail(row, $event)">
          <td><DesignIdCell :design-id="registry.metaOf(row.id)?.design_id" /></td>
          <td>{{ row.name }}</td>
          <td><code class="text-xs">{{ row.code }}</code></td>
          <td class="max-w-48 truncate" :title="row.description">{{ row.description || '—' }}</td>
          <td class="max-w-48 truncate" :title="row.values_json"><code class="text-xs">{{ row.values_json || '—' }}</code></td>
          <td>{{ repoName(row.repo_id) }}</td>
          <td><DesignStatusCell :status="registry.statusOf(row.id, row.status)" :source="row.source" /></td>
          <td class="text-right whitespace-nowrap" @click.stop>
            <DraftActionsCell
              :status="registry.statusOf(row.id, row.status)"
              :can-write="canWrite"
              :denied-text="deniedText"
              @confirm="confirmRow(row)"
              @reject="rejectRow(row)"
              @edit="openEdit(row)"
              @delete="del(row)"
            />
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('designs.emptyEnum') }}——<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('designs.register') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('designs.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('designs.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Create/edit (AppModal + useForm: name/code required, ValuesJSON validated via JSON.parse) -->
    <AppModal :open="dlg" :title="editing ? t('designs.editEnum') : t('designs.createEnum')" @close="dlg = false">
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
            <input
              v-model="form.name"
              class="input input-bordered w-full"
              :placeholder="t('designs.namePh')"
              :class="{ 'input-error': errors.name }"
              :aria-invalid="!!errors.name"
            />
            <p v-if="errors.name" class="text-xs text-error mt-1" role="alert">{{ t('designs.errName') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('designs.code') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <!-- code is the natural key (repo, code), immutable after create -->
            <input
              v-model="form.code"
              class="input input-bordered w-full"
              :placeholder="t('designs.codePh')"
              :class="{ 'input-error': errors.code }"
              :aria-invalid="!!errors.code"
              :disabled="!!editing"
            />
            <p v-if="errors.code" class="text-xs text-error mt-1" role="alert">{{ t('designs.errCode') }}</p>
          </fieldset>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.description') }}</legend>
          <textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.valuesJson') }}</legend>
          <textarea
            v-model="form.values_json"
            class="textarea textarea-bordered w-full font-mono text-xs"
            :class="{ 'textarea-error': errors.values_json }"
            :aria-invalid="!!errors.values_json"
            placeholder='{"ACTIVE": 1, "FROZEN": 2}'
          ></textarea>
          <p v-if="errors.values_json" class="text-xs text-error mt-1" role="alert">{{ t('designs.errJson') }}</p>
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
import { api } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import { useDesignsCrud } from './designs/useDesignsCrud'
import { useDesignPerceive } from './designs/useDesignPerceive'
import PerceiveToolbar from './designs/PerceiveToolbar.vue'
import PerceiveStatusStrip from './designs/PerceiveStatusStrip.vue'
import DesignStatusCell from './designs/DesignStatusCell.vue'
import DraftActionsCell from './designs/DraftActionsCell.vue'
import DesignIdCell from './designs/DesignIdCell.vue'
import { useDesignRegistry } from './designs/useDesignRegistry'
import { useDesignRowNav } from './designs/useDesignRowNav'

const { t } = useI18n()

// Unified identity: the DS key and lifecycle status live in app_design_registry, not in the
// per-kind table. Merge them into each row so every design owns an id and a status.
const registry = useDesignRegistry('enum')
// The whole row is the navigation target; no dedicated detail button.
const openDetail = useDesignRowNav<EnumDesignRow>('enum', (r) => registry.metaOf(r.id)?.design_id)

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
    code: [{ type: 'required', msg: 'code' }],
    values_json: [{ type: 'custom', msg: 'json', check: (v) => isJSON(String(v ?? '')) }],
  },
  { repo_id: null as number | null, name: '', code: '', description: '', values_json: '' },
)

// List projection of GET /design/enum (project_id must ride along: the PUT echo below needs it;
// renamed from /enum-designs in platform-hardening §3)
interface EnumDesignRow {
  id: number
  repo_id: number
  project_id: number
  name: string
  code: string
  description: string
  values_json: string
  status: string
  source: string
}

// Domain differences stay explicit in this config: the 2-way load, the code column/search
// predicate below, and the PUT echo body (code immutable after create, name editable).
// Everything else — dialog state machine, draft confirm/reject, delete, RBAC — is shared
// in useDesignsCrud.
const crud = useDesignsCrud<EnumDesignRow>({
  apiBase: '/design/enum',
  displayName: (row) => row.code,
  i18nKeys: {
    rejectText: 'designs.rejectText', rejectTitle: 'designs.rejectTitle',
    deleteText: 'designs.deleteTextEnum', deleteTitle: 'designs.deleteTitle',
  },
  load: async (): Promise<{ list: EnumDesignRow[]; repos: any[] }> => {
    const [{ data: l }, { data: r }] = await Promise.all([
      api.get('/design/enum', { _silent: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
    ])
    return { list: l || [], repos: r || [] }
  },
  // PUT full replacement: repo_id/project_id/code/status/source echo the current row (the
  // server rejects repo_id changes; code is the natural key (repo, code), immutable after
  // create — unlike the DB page, enum name stays editable and comes from the form)
  buildPutBody: (editing, form) => ({
    id: editing.id,
    repo_id: editing.repo_id,
    project_id: editing.project_id,
    code: editing.code,
    name: form.name,
    description: form.description,
    values_json: form.values_json,
    status: editing.status,
    source: editing.source,
  }),
  reset,
  createForm: () => ({ repo_id: repos.value[0]?.id ?? null }),
  editForm: (row) => ({ repo_id: row.repo_id, name: row.name, code: row.code, description: row.description, values_json: row.values_json || '' }),
  onMutated: registry.reload,
})
const { data, loading, error, reload, list, canWrite, deniedText, dlg, saving, editing, openCreate, openEdit, submit, confirmRow, rejectRow, del } = crud
const save = () => submit(run, form)

const repos = computed(() => data.value?.repos || [])

const repoName = (id: number) => repos.value.find((r) => r.id === id)?.name || '—'
const matchRow = (row: any, kw: string) =>
  `${row.name} ${row.code} ${row.description || ''} ${repoName(row.repo_id)}`.toLowerCase().includes(kw.toLowerCase())

// ---------- Batch AI perception (design-auto-perception Task 15; composable = T14) ----------
// ONE instance per page (polling/adopt/single-flight live inside it). The strip's chip
// toggles the page-side draft filter below; the table keeps working while a poll runs.
const {
  repos: perceiveRepos, reposLoading, phase, perRepo, summary,
  error: perceiveError, stripVisible, pollSlowdown,
  dispatch, retryFailed, confirmAll, dismissStrip, restoreStrip,
} = useDesignPerceive('enum')

const draftOnly = ref(false)
// Microservice filter (2026-11-18): show designs by system dimension, not one flat pile
const repoFilter = ref(0)
// Client-side status filter bound to the strip chip/badge (spec §5.3) — the list itself
// never reloads mid-poll; only the visible slice narrows.
const rows = computed(() =>
  list.value.filter((r) => (!repoFilter.value || r.repo_id === repoFilter.value) && (!draftOnly.value || r.status === 'draft')))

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
