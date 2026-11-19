<template>
  <div>
    <ReadOnlyBanner :visible="!canWrite" />
    <div class="flex justify-end items-center mb-3 flex-wrap gap-2">
      <!-- Microservice filter (2026-11-18): top-right, beside the create entry -->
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
      >{{ t('db.register') }}</DeniedButton>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="rows"
      :loading="loading"
      :error="error"
      :columns="5"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('db.searchPh'), predicate: matchDb }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('db.colName') }}</th><th>{{ t('db.colRepo') }}</th><th>{{ t('db.colType') }}</th><th>{{ t('db.colSnapshot') }}</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td>{{ row.name }}</td>
          <td>{{ row.repo_name }}</td>
          <td><span class="badge badge-xs badge-ghost">{{ row.db_type }}</span></td>
          <td>v{{ row.latest_snapshot }}</td>
          <td class="text-right whitespace-nowrap">
            <DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="snapshot(row)">{{ t('db.snapshotBtn') }}</DeniedButton>
            <button class="btn btn-xs btn-ghost" @click="showDiffs(row)">{{ t('db.diffHistory') }}</button>
            <button class="btn btn-xs btn-ghost" @click="showSnaps(row)">{{ t('db.snapshotHistory') }}</button>
            <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="del(row)">{{ t('db.del') }}</DeniedButton>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('db.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('db.registerBtn') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('db.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('db.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Register (AppModal + useForm: name/DSN required) -->
    <AppModal :open="dlg" :title="t('db.register')" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('db.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('db.colRepo') }}</legend>
          <select v-model="form.repo_id" class="select select-bordered w-full">
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('db.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('db.errName') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('db.colType') }}</legend>
          <select v-model="form.db_type" class="select select-bordered w-full">
            <option value="sqlite">SQLite</option><option value="mysql">MySQL</option><option value="postgres">PostgreSQL</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">DSN<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.dsn"
            class="input input-bordered w-full"
            :placeholder="t('db.dsnPh')"
            :class="{ 'input-error': errors.dsn }"
            :aria-invalid="!!errors.dsn"
            :aria-describedby="errors.dsn ? 'err-dsn' : undefined"
          />
          <p v-if="errors.dsn" id="err-dsn" class="text-xs text-error mt-1" role="alert">{{ t('db.errDsn') }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('db.registerBtn') }}
        </button>
      </div>
    </AppModal>

    <!-- Diff history (A2: structured added/removed/changed sections; DiffView line-level fallback when the shape doesn't fit) -->
    <AppModal :open="diffDlg" :title="t('db.diffHistory')" max-w="max-w-2xl" @close="diffDlg = false">
      <div class="max-h-[60vh] overflow-y-auto space-y-3">
        <div v-for="d in diffViews" :key="d.id" class="bg-base-200 rounded p-3">
          <div class="text-sm font-medium mb-1">v{{ d.from_version }} → v{{ d.to_version }}</div>
          <template v-if="d.structured">
            <!-- + added -->
            <div v-if="d.added.length" class="mb-1">
              <div class="text-xs font-semibold text-success">{{ t('db.diffAdded') }}</div>
              <div v-for="(it, i) in d.added" :key="i" class="text-xs font-mono text-success whitespace-pre-wrap break-all">+ {{ it }}</div>
            </div>
            <!-- - removed -->
            <div v-if="d.removed.length" class="mb-1">
              <div class="text-xs font-semibold text-error">{{ t('db.diffRemoved') }}</div>
              <div v-for="(it, i) in d.removed" :key="i" class="text-xs font-mono text-error whitespace-pre-wrap break-all">- {{ it }}</div>
            </div>
            <!-- ~ changed -->
            <div v-if="d.changed.length">
              <div class="text-xs font-semibold text-warning">{{ t('db.diffChanged') }}</div>
              <div v-for="(it, i) in d.changed" :key="i" class="text-xs font-mono text-warning whitespace-pre-wrap break-all">~ {{ it }}</div>
            </div>
            <p v-if="!d.added.length && !d.removed.length && !d.changed.length" class="text-xs text-base-content/40">{{ t('db.diffNone') }}</p>
          </template>
          <!-- Fallback: line-level diff of the pretty-printed from/to snapshots -->
          <DiffView v-else :lines="d.lines" :empty-text="t('db.diffSame')" />
        </div>
        <p v-if="!diffViews.length" class="text-sm text-base-content/40 text-center py-6">{{ t('db.noDiffs') }}</p>
      </div>
      <div class="modal-action"><button class="btn" @click="diffDlg = false">{{ t('db.close') }}</button></div>
    </AppModal>

    <AppModal :open="snapDlg" :title="t('db.snapshotHistory')" max-w="max-w-2xl" @close="snapDlg = false">
      <div class="max-h-[60vh] overflow-y-auto space-y-3">
        <details v-for="s in snaps" :key="s.id" class="collapse collapse-arrow bg-base-200">
          <summary class="collapse-title text-sm font-medium">v{{ s.version }} · {{ s.created_at }}</summary>
          <div class="collapse-content"><pre class="text-xs whitespace-pre-wrap">{{ pretty(s.schema_json) }}</pre></div>
        </details>
        <p v-if="!snaps.length" class="text-sm text-base-content/40 text-center py-6">{{ t('db.noSnaps') }}</p>
      </div>
      <div class="modal-action"><button class="btn" @click="snapDlg = false">{{ t('db.close') }}</button></div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import ReadOnlyBanner from '../ui/ReadOnlyBanner.vue'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import DiffView from '../ui/DiffView.vue'
import { lineDiff } from '../ui/diff'
import { useForm } from '../ui/useForm'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'
import type { DiffLine } from '../ui/diff'

const { t } = useI18n()
const auth = useAuth()
// Material-domain write gate (2026-11-19 read-only visibility ruling): follows the backend's
// material:write guards on POST/DELETE /databases — entity:write must not grant datasource CRUD.
const canWrite = computed(() => auth.can('material:write'))
const deniedText = rbacDeniedText(['material:write'])

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const saving = ref(false)
const diffDlg = ref(false)
const snapDlg = ref(false)
const snaps = ref<any[]>([])

// P1-7 jump context (database entity target page). Human-key cutover: ?focus=<key> resolves
// to the row id once the list lands (watch attached after `list` below).
const highlightId = ref<number | null>(null)
const focusKey = ref('')
onMounted(() => {
  const f = route.query.focus
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  focusKey.value = String(Array.isArray(f) ? f[0] : f || '')
  if (focusKey.value || kw) router.replace({ query: {} })
})

// msgs are truthy markers; display copy comes from t('db.err*') in the template (locale-safe)
const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: 'name' }],
    dsn: [{ type: 'required', msg: 'dsn' }],
  },
  { repo_id: null as number | null, name: '', db_type: 'sqlite', dsn: '' },
)

// Four states + pagination + search (B6: Databases adopts DataTable in one step)
const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: l }, { data: r }] = await Promise.all([
    api.get('/databases', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
  ])
  return { list: l || [], repos: r || [] }
})
const list = computed(() => data.value?.list || [])
// Microservice filter (2026-11-18): show designs by system dimension
const repoFilter = ref(0)
const rows = computed(() => list.value.filter((r: any) => !repoFilter.value || r.repo_id === repoFilter.value))
const repos = computed(() => data.value?.repos || [])
watch(list, (rows) => {
  if (!focusKey.value || !rows?.length) return
  const row = rows.find((r) => String(r.key || '') === focusKey.value)
  if (!row) return
  focusKey.value = ''
  highlightId.value = row.id
}, { immediate: true })

const matchDb = (row: any, kw: string) =>
  `${row.name} ${row.repo_name || ''} ${row.db_type || ''}`.toLowerCase().includes(kw.toLowerCase())

const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s } }

// No permission guards: every write entry is a DeniedButton, which intercepts a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
function openCreate() {
  reset({ repo_id: repos.value[0]?.id ?? null })
  dlg.value = true
}

async function save() {
  await run(async () => {
    saving.value = true
    try {
      await api.post('/databases', form)
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}

async function snapshot(row: any) {
  try {
    const { data } = await api.post(`/databases/${row.id}/snapshot`)
    toast(t('db.snapshotToast', { v: data.version }), 'success')
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Diff history (A2: structured first, falling back to line-level diff) ----------
interface DiffView {
  id: number
  from_version: number
  to_version: number
  structured: boolean
  added: string[]
  removed: string[]
  changed: string[]
  lines: DiffLine[]
}
const diffViews = ref<DiffView[]>([])

async function showDiffs(row: any) {
  // diffs + snapshots fetched together: snapshots are unneeded when a structured key hits; the fallback path uses snapshots for line-level diff
  const [{ data: ds }, { data: sn }] = await Promise.all([
    api.get(`/databases/${row.id}/diffs`, { _silent: true }),
    api.get(`/databases/${row.id}/snapshots`, { _silent: true }),
  ])
  const snapOf = (v: number) => (sn || []).find((s: any) => s.version === v)
  diffViews.value = (ds || []).map((d: any) => {
    const base = { id: d.id, from_version: d.from_version, to_version: d.to_version }
    const parsed = tryParse(d.diff_json)
    // Structured keys (the six keys of backend schemadiff.go); the spec's envisioned added/removed/changed are all compatible
    if (parsed && (parsed.added_tables || parsed.removed_tables || parsed.added_columns || parsed.removed_columns || parsed.changed_columns || parsed.added || parsed.removed || parsed.changed)) {
      const added = [
        ...(parsed.added_tables || []).map((tb: string) => t('db.diffTable', { name: tb })),
        ...(parsed.added || []).map((tb: string) => `${tb}`),
        ...Object.entries(parsed.added_columns || {}).flatMap(([tb, cols]: [string, string[]]) => cols.map((c) => t('db.diffTableCol', { table: tb, column: c }))),
      ]
      const removed = [
        ...(parsed.removed_tables || []).map((tb: string) => t('db.diffTable', { name: tb })),
        ...(parsed.removed || []).map((tb: string) => `${tb}`),
        ...Object.entries(parsed.removed_columns || {}).flatMap(([tb, cols]: [string, string[]]) => cols.map((c) => t('db.diffTableCol', { table: tb, column: c }))),
      ]
      // changed_columns maps table → column names (the backend stores no old/new values), presented as "definition changed"
      const changed = [
        ...(parsed.changed || []).map((tb: string) => `${tb}`),
        ...Object.entries(parsed.changed_columns || {}).flatMap(([tb, cols]: [string, string[]]) => cols.map((c) => t('db.diffColChanged', { table: tb, column: c }))),
      ]
      return { ...base, structured: true, added, removed, changed, lines: [] }
    }
    // Fallback: pretty-print the from/to snapshot schema_json, then line-level diff
    const fromSnap = snapOf(d.from_version)
    const toSnap = snapOf(d.to_version)
    const lines = fromSnap && toSnap ? lineDiff(pretty(fromSnap.schema_json), pretty(toSnap.schema_json)) : []
    return { ...base, structured: false, added: [], removed: [], changed: [], lines }
  })
  diffDlg.value = true
}

function tryParse(s: string): any | null {
  try {
    const v = JSON.parse(s)
    return v && typeof v === 'object' ? v : null
  } catch {
    return null
  }
}

async function showSnaps(row: any) {
  const { data } = await api.get(`/databases/${row.id}/snapshots`)
  snaps.value = data
  snapDlg.value = true
}
async function del(row: any) {
  if (!(await confirmDialog(t('db.deleteConfirm', { name: row.name }), undefined, { tone: 'danger' }))) return
  await api.delete(`/databases/${row.id}`)
  reload()
}
</script>
