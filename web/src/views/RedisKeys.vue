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
      :columns="10"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('rk.searchPh'), predicate: matchKey }"
      @retry="reload"
    >
      <template #toolbar>
        <!-- AI batch perception entry (spec §5.1/5.4): beside the create button, one instance per page -->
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
        >{{ t('rk.create') }}</DeniedButton>
      </template>
      <template #columns>
        <th>{{ t('designs.designId') }}</th><th>{{ t('rk.colKey') }}</th><th>TTL</th><th>{{ t('rk.colValueStruct') }}</th><th>{{ t('rk.colSerialization') }}</th><th>{{ t('rk.colScenario') }}</th><th>{{ t('rk.colRepo') }}</th><th>{{ t('rk.colFeature') }}</th><th>{{ t('designs.status') }}</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr
          :class="[highlighted ? 'ring-1 ring-primary bg-primary/10' : '', 'cursor-pointer hover:bg-base-200/60']"
          :data-highlight="highlighted || undefined"
          data-testid="design-row"
          @click="openDetail(row, $event)"
        >
          <td><DesignIdCell :design-id="registry.metaOf(row.id)?.design_id" /></td>
          <td><code class="text-xs">{{ row.key_pattern }}</code></td>
          <td>{{ row.ttl }}</td>
          <td>{{ row.value_struct }}</td>
          <td>{{ row.serialization }}</td>
          <td class="max-w-64 truncate" :title="row.scenario">{{ row.scenario }}</td>
          <td>{{ row.repo_name }}</td>
          <td>{{ features.find(f => f.id === row.feature_id)?.title || '—' }}</td>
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
          {{ t('rk.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('rk.register') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('rk.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('rk.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Entry (AppModal + useForm: key, purpose required; edit locks repo ownership and the
         natural key (repo_id, key_pattern) — the legacy PUT full-replaces content only) -->
    <AppModal :open="dlg" :title="editing ? t('rk.editTitle') : t('rk.entryTitle')" @close="dlg = false">
      <div class="flex flex-col gap-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('rk.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.colRepo') }}</legend>
          <!-- repo ownership is immutable after create (PUT rejects repo_id changes), locked when editing -->
          <select v-model="form.repo_id" class="select select-bordered w-full" :disabled="!!editing">
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.featureOptional') }}</legend>
          <select v-model="form.feature_id" class="select select-bordered w-full">
            <option :value="0">{{ t('rk.noFeature') }}</option>
            <option v-for="f in features" :key="f.id" :value="f.id">{{ f.title }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.colKey') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <!-- key_pattern is the natural key (repo_id, key_pattern), immutable after create -->
          <input
            v-model="form.key_pattern"
            class="input input-bordered w-full"
            placeholder="acct:balance:{uid}"
            :class="{ 'input-error': errors.key_pattern }"
            :aria-invalid="!!errors.key_pattern"
            :aria-describedby="errors.key_pattern ? 'err-key_pattern' : undefined"
            :disabled="!!editing"
          />
          <p v-if="errors.key_pattern" id="err-key_pattern" class="text-xs text-error mt-1" role="alert">{{ t('rk.errKey') }}</p>
        </fieldset>
        <div class="grid grid-cols-12 cols-1 sm:cols-3 gap-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">TTL</legend><input v-model="form.ttl" class="input input-bordered w-full" placeholder="300s" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('rk.colValueStruct') }}</legend><input v-model="form.value_struct" class="input input-bordered w-full" placeholder="string / hash" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('rk.colSerialization') }}</legend><input v-model="form.serialization" class="input input-bordered w-full" placeholder="json / protobuf" /></fieldset>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.colScenario') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <textarea
            v-model="form.scenario"
            class="textarea textarea-bordered w-full"
            :class="{ 'textarea-error': errors.scenario }"
            :aria-invalid="!!errors.scenario"
            :aria-describedby="errors.scenario ? 'err-scenario' : undefined"
          ></textarea>
          <p v-if="errors.scenario" id="err-scenario" class="text-xs text-error mt-1" role="alert">{{ t('rk.errScenario') }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('designs.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('rk.save') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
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
const registry = useDesignRegistry('cache')
// The whole row is the navigation target; no dedicated detail button.
const openDetail = useDesignRowNav<RedisKeyRow>('cache', (r) => registry.metaOf(r.id)?.design_id)

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')

// P1-7 jump context (redis_key entity target page)
const highlightId = ref<number | null>(null)
onMounted(() => {
  const focus = Number(route.query.focus)
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  if (focus > 0) highlightId.value = focus
  if (focus > 0 || kw) router.replace({ query: {} })
})

const { form, errors, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('rk.err*') in the template (locale-safe)
    key_pattern: [{ type: 'required', msg: 'key_pattern' }],
    scenario: [{ type: 'required', msg: 'scenario' }],
  },
  { repo_id: null as number | null, feature_id: 0, key_pattern: '', ttl: '', value_struct: '', serialization: '', scenario: '' },
)

// List projection of GET /design/cache (joins repo_name server-side; status/source power the
// shared draft cells, spec §5.4; renamed from /redis-keys in platform-hardening §3)
interface RedisKeyRow {
  id: number
  repo_id: number
  repo_name: string
  feature_id: number
  key_pattern: string
  ttl: string
  value_struct: string
  serialization: string
  scenario: string
  status: string
  source: string
}

// Migrated onto useDesignsCrud (Task 15, spec §5.4): dialog state machine, draft
// confirm/reject, delete and RBAC are the shared ones; the legacy domain stays explicit —
// the 3-way load (keys + repos + features), the search predicate, and the PUT echo body
// (repo_id/key_pattern immutable; status/source never travel: transitions go through
// confirm/reject, §4.4).
const crud = useDesignsCrud<RedisKeyRow>({
  apiBase: '/design/cache',
  displayName: (row) => row.key_pattern,
  i18nKeys: {
    rejectText: 'designs.rejectText', rejectTitle: 'designs.rejectTitle',
    deleteText: 'designs.deleteTextRedis', deleteTitle: 'designs.deleteTitle',
  },
  load: async (): Promise<{ list: RedisKeyRow[]; repos: any[]; features: any[] }> => {
    const [{ data: l }, { data: r }, { data: f }] = await Promise.all([
      api.get('/design/cache', { _silent: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
      api.get('/features', { _silent: true, _skipProject: true }),
    ])
    return { list: l || [], repos: r || [], features: f || [] }
  },
  // PUT full replacement (legacy family): repo ownership and the natural key echo the row;
  // content fields come from the form. status/source are server-managed (confirm/reject).
  buildPutBody: (editing, form) => ({
    id: editing.id,
    repo_id: editing.repo_id,
    key_pattern: editing.key_pattern,
    feature_id: form.feature_id,
    ttl: form.ttl,
    value_struct: form.value_struct,
    serialization: form.serialization,
    scenario: form.scenario,
  }),
  reset,
  createForm: () => ({ repo_id: repos.value[0]?.id ?? null }),
  editForm: (row) => ({ repo_id: row.repo_id, feature_id: row.feature_id || 0, key_pattern: row.key_pattern, ttl: row.ttl || '', value_struct: row.value_struct || '', serialization: row.serialization || '', scenario: row.scenario || '' }),
  onMutated: registry.reload,
})
const { data, loading, error, reload, list, canWrite, deniedText, dlg, saving, editing, openCreate, openEdit, submit, confirmRow, rejectRow, del } = crud
const save = () => submit(run, form)

const repos = computed(() => data.value?.repos || [])
const features = computed(() => data.value?.features || [])

const matchKey = (row: any, kw: string) =>
  `${row.key_pattern} ${row.scenario || ''} ${row.repo_name || ''}`.toLowerCase().includes(kw.toLowerCase())

// ---------- Batch AI perception (design-auto-perception Task 15; composable = T14) ----------
// ONE instance per page (polling/adopt/single-flight live inside it). The strip's chip
// toggles the page-side draft filter below; the table keeps working while a poll runs.
const {
  repos: perceiveRepos, reposLoading, phase, perRepo, summary,
  error: perceiveError, stripVisible, pollSlowdown,
  dispatch, retryFailed, confirmAll, dismissStrip, restoreStrip,
} = useDesignPerceive('redis_key')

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
