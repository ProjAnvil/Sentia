<template>
  <div>
    <!-- Toolbar row (D5, T4 layout precedent): filter bar left in a join, actions right.
         Kept as the page's own row above the DataTable card — the #toolbar slot wraps its
         content in a right-pinned fit-content div, so a left filter group cannot span the
         row from inside it. -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <div class="join">
        <!-- Keyword → q: 300ms debounce (useDebouncedSearch contract); the server owns
             filtering — q matches the defect TITLE only (the former client predicate also
             matched feature/repo names; documented D5 narrowing) -->
        <input
          v-model.trim="keyword"
          class="input input-bordered input-sm join-item w-56"
          :placeholder="t('defect.searchPh')"
          :aria-label="t('defect.searchAria')"
          type="search"
        />
        <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
          <span class="loading loading-spinner loading-xs"></span>
        </span>
        <!-- Feature filter (S10 review gap): same /features option list the create modal
             uses, wired to the server-side ?feature_id= param; 0 = no filter. Deliberately
             NOT mirrored into the URL (spec D5 param list is ?page&q&status&severity). -->
        <select v-model="featureId" class="select select-bordered select-sm join-item w-40" :aria-label="t('defect.filterFeature')">
          <option :value="0">{{ t('defect.allFeatures') }}</option>
          <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
        </select>
        <select v-model="severity" class="select select-bordered select-sm join-item w-32" :aria-label="t('defect.filterSeverity')">
          <option value="">{{ t('defect.allSeverities') }}</option>
          <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
        </select>
        <select v-model="status" class="select select-bordered select-sm join-item w-32" :aria-label="t('defect.filterStatus')">
          <option value="">{{ t('defect.allStatuses') }}</option>
          <option v-for="s in DEFECT_STATUSES" :key="s" :value="s">{{ defectStatusName(s) }}</option>
        </select>
      </div>
      <div class="ml-auto flex items-center gap-2">
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="openCreate"
        >{{ t('defect.create') }}</DeniedButton>
      </div>
    </div>

    <DataTable
      v-model:page="page"
      mode="server"
      :rows="list"
      :total="total"
      :page-size="pageSize"
      :loading="initialLoading"
      :server-loading="serverLoading"
      :error="error"
      :columns="6"
      @request-change="onRequestChange"
      @retry="load"
    >
      <template #columns>
        <th>{{ t('defect.colTitle') }}</th><th>{{ t('defect.colSeverity') }}</th><th>{{ t('defect.colStatus') }}</th><th>{{ t('defect.colSource') }}</th><th>{{ t('defect.colFeature') }}</th><th>{{ t('defect.colRepo') }}</th>
      </template>
      <template #row="{ row }">
        <tr>
          <td class="max-w-64 truncate">
            <!-- Title is the row's single navigation entry into the detail page -->
            <button
              class="btn btn-xs btn-ghost btn-link px-0 font-normal no-underline"
              :aria-label="t('defect.viewDefect', { id: row.id, title: row.title })"
              :title="t('defect.viewDefect', { id: row.id, title: row.title })"
              @click="router.push(`/defects/${row.id}`)"
            >{{ row.title }}</button>
          </td>
          <td><span class="badge badge-sm" :class="defectSeverityBadgeClass(row.severity)">{{ defectSeverityName(row.severity) }}</span></td>
          <td><span class="badge badge-sm" :class="defectStatusBadgeClass(row.status)">{{ defectStatusName(row.status) }}</span></td>
          <td class="text-xs">{{ sourceName(row.source) }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.feature_title">{{ row.feature_title || '—' }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.repo_name">{{ row.repo_name || '—' }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <!-- Server mode: sourceTotal is the envelope total — 0 with active filters is a
             filtered-empty (offer to clear), 0 without filters is the true empty guide -->
        <template v-if="sourceTotal === 0 && !q && !status && !severity && !featureId">
          {{ t('defect.emptyGuide') }}
        </template>
        <template v-else>
          {{ t('defect.emptyFiltered') }} <button class="btn btn-xs" @click="clearFilters">{{ t('defect.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Create dialog (spec §11 MVP): title + severity + feature required; status/source are server-set (open/manual) -->
    <AppModal :open="dlg" :title="t('defect.create')" max-w="max-w-2xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-1">{{ t('defect.requiredHint') }}</p>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colTitle') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.title"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.title }"
            :aria-invalid="!!errors.title"
            :aria-describedby="errors.title ? 'err-d-title' : undefined"
            :placeholder="t('defect.titlePh')"
          />
          <p v-if="errors.title" id="err-d-title" class="text-xs text-error mt-1" role="alert">{{ t('defect.errTitle') }}</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colSeverity') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.severity"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.severity }"
            :aria-invalid="!!errors.severity"
            :aria-describedby="errors.severity ? 'err-d-severity' : undefined"
          >
            <option value="" disabled>{{ t('defect.pickSeverity') }}</option>
            <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
          </select>
          <p v-if="errors.severity" id="err-d-severity" class="text-xs text-error mt-1" role="alert">{{ t('defect.errSeverity') }}</p>
        </fieldset>

        <!-- Feature is required (§14.5: backend rejects feature_id<=0 with 400 VALIDATION_INVALID_PARAM);
             the disabled placeholder mirrors the severity pattern — no "unlinked" option exists anymore -->
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colFeature') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.feature_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.feature_id }"
            :aria-invalid="!!errors.feature_id"
            :aria-describedby="errors.feature_id ? 'err-d-feature' : undefined"
          >
            <option :value="0" disabled>{{ t('defect.pickFeature') }}</option>
            <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
          </select>
          <p v-if="errors.feature_id" id="err-d-feature" class="text-xs text-error mt-1" role="alert">{{ t('defect.errFeature') }}</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colRepo') }}</legend>
          <select v-model="form.repo_id" class="select select-bordered w-full">
            <option :value="0">{{ t('defect.noRepo') }}</option>
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.description') }}</legend>
          <textarea v-model="form.description" class="textarea textarea-bordered w-full" rows="3"></textarea>
        </fieldset>
        <!-- Reproduction trio aligned with the TestCase model (spec §11 MVP field set) -->
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.preconditions') }}</legend>
          <textarea v-model="form.preconditions" class="textarea textarea-bordered w-full" rows="2"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.steps') }}</legend>
          <textarea v-model="form.steps" class="textarea textarea-bordered w-full" rows="3"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.expected') }}</legend>
          <textarea v-model="form.expected" class="textarea textarea-bordered w-full" rows="2"></textarea>
        </fieldset>
      </div>

      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('defect.cancel') }}</button>
        <button class="btn btn-primary" :disabled="submitting" @click="save">
          <span v-if="submitting" class="loading loading-spinner loading-sm"></span>
          {{ t('defect.createBtn') }}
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
import { createDefect, listDefects, type Defect, type DefectFilters } from '../api/defects'
import { useDebouncedSearch } from '../ui/useDebouncedSearch'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import {
  DEFECT_SEVERITIES, DEFECT_STATUSES,
  defectSeverityName, defectSeverityBadgeClass, defectStatusName, defectStatusBadgeClass, rbacDeniedText,
} from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
// Source display rides the pre-landed defect.source.* i18n keys (sidebar IA S4); raw value as fallback
const sourceName = (s: string) => {
  const key = `defect.source.${s}`
  const v = t(key)
  return v === key ? s : v
}
const auth = useAuth()
const route = useRoute()
const router = useRouter()
const canWrite = computed(() => auth.can('defect:write'))
const deniedText = rbacDeniedText(['defect:write'])

// ---------- Server pagination state (D5): page/size + q/status/severity/feature filters ----------
const dlg = ref(false)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('') // filter-bar input; debounced into q below
const q = ref('') // server-side title LIKE ('' = omitted from the request, T2 carry ruling)
// Server-side filters; empty string / 0 = no filter (omitted, never sent empty)
const status = ref('')
const severity = ref('')
const featureId = ref(0)

// URL seed (?page&q&status&severity, read in setup BEFORE the watchers below exist):
// pre-seeded values must not echo back into the URL — mount reads are silent by
// construction. Unknown status/severity values are dropped (never sent as-is).
{
  const qp = Number(Array.isArray(route.query.page) ? route.query.page[0] : route.query.page)
  if (Number.isFinite(qp) && qp > 1) page.value = qp
  q.value = keyword.value = typeof route.query.q === 'string' ? route.query.q : ''
  const st = typeof route.query.status === 'string' ? route.query.status : ''
  if ((DEFECT_STATUSES as readonly string[]).includes(st)) status.value = st
  const sv = typeof route.query.severity === 'string' ? route.query.severity : ''
  if ((DEFECT_SEVERITIES as readonly string[]).includes(sv)) severity.value = sv
}

// ---------- Server page fetch (T2 envelope via the T3 DataTable server mode) ----------
// Replaces the former useAsyncPage full-list fetch: the page always sends page+size (they
// flip the envelope shape) and OMITS empty q/status/severity and 0 feature_id (the T2
// carry ruling — empty-string params must be dropped, not sent). project_id is never set
// here: the global switcher's http interceptor injects it (all-projects = 0 → nothing sent).
const list = ref<Defect[]>([]) // current server page items
const total = ref(0) // envelope total (drives PaginationBar)
const serverLoading = ref(false) // page-in-flight: pager-side spinner only (rows stay mounted)
const initialLoading = ref(true) // first page without data: full skeleton via DataTable loading
const error = ref<any>(null)
let fetchSeq = 0

async function load() {
  const my = ++fetchSeq
  serverLoading.value = true
  error.value = null
  try {
    const filters: DefectFilters = { page: page.value, size: pageSize.value }
    if (q.value) filters.q = q.value
    if (status.value) filters.status = status.value
    if (severity.value) filters.severity = severity.value
    if (featureId.value) filters.feature_id = featureId.value
    const { data } = await listDefects(filters)
    if (my !== fetchSeq) return // stale response: a newer page/filter is already in flight
    // Progressive envelope: page/size always present here → {items,total}; the bare-array
    // branch is only a defensive fallback if a caller ever drops the params
    const env = Array.isArray(data) ? { items: data, total: data.length } : data || {}
    list.value = env.items || []
    total.value = env.total ?? list.value.length
    // Last-page clamp (T4 parity): a shrink can leave the current page out of range
    // (empty items with total>0) — without this, the empty slot renders the
    // filtered-empty copy with no filters active and a dead clear button. Reset to the
    // last valid page; the page watcher refetches once (this response is superseded via
    // the seq, and a same-value assignment can never loop because the clamp only fires
    // when page > totalPages).
    const lastPage = Math.max(1, Math.ceil(total.value / pageSize.value))
    if (!list.value.length && total.value > 0 && page.value > lastPage) {
      page.value = lastPage
      return
    }
  } catch (e) {
    if (my === fetchSeq) error.value = e
  } finally {
    if (my === fetchSeq) {
      serverLoading.value = false
      initialLoading.value = false
    }
  }
}

// ---------- Keyword debounce → q (useDebouncedSearch 300ms contract, P0-5) ----------
// The composable supplies debounce + the input spinner; the fetcher only promotes the
// settled keyword into q — the fetch itself is owned by the watch below (q is one of
// several server params there). Clearing the box is immediate in the composable (no
// fetcher call), so the empty value is promoted by the watch here; it sits BEFORE the
// fetch watch so a same-tick clear (clearFilters) batches into ONE unfiltered fetch
// instead of leaving a stale-q request in flight.
const { searching } = useDebouncedSearch({
  mode: 'server',
  keyword,
  server: {
    fetcher: async (kw: string) => {
      q.value = kw
      return { items: list.value, total: total.value }
    },
  },
})
watch(keyword, (v) => {
  if (!v && q.value) q.value = ''
})

function clearFilters() {
  keyword.value = ''
  status.value = ''
  severity.value = ''
  featureId.value = 0
}

// Filter change resets the page (Review Focus 2: a deep page under a new filter would
// render an out-of-range empty state). Runs BEFORE the fetch watch below (registration
// order), so a reset + q change batch into ONE fetch with page=1.
watch([q, status, severity, featureId], () => {
  if (page.value !== 1) page.value = 1
})
// A project switch never reaches this watch live: Layout's router-view :key remounts the
// page, which re-reads the URL seeds and refetches under the interceptor-injected scope.
watch([page, pageSize, q, status, severity, featureId], () => load())

// ---------- URL sync (?page&q&status&severity → router.replace; spread-merged, Layout owns ?project=) ----------
// page=1 / empty values are OMITTED for clean shareable URLs; the spread keeps every
// other query param (?project=, future tabs) intact. feature_id stays out (spec D5).
// Debounce for q arrives free: q itself only changes after the 300ms keyword debounce.
watch([page, q, status, severity], () => {
  const next: Record<string, any> = { ...route.query }
  let changed = false
  const setParam = (key: string, val: string | number | undefined) => {
    const cur = route.query[key]
    const curS = Array.isArray(cur) ? String(cur[0]) : cur === undefined ? undefined : String(cur)
    const s = val === '' || val === undefined ? undefined : String(val)
    if (s === curS) return
    if (s === undefined) delete next[key]
    else next[key] = s
    changed = true
  }
  setParam('page', page.value > 1 ? page.value : undefined)
  setParam('q', q.value)
  setParam('status', status.value)
  setParam('severity', severity.value)
  if (changed) router.replace({ query: next })
})

// ---------- Pager turns (DataTable server mode contract) ----------
// Page turns flow through v-model:page → the fetch watch. request-change only needs to
// adopt a page-size change (a same-flush page reset already rides the v-model).
function onRequestChange(p: { page: number; pageSize: number }) {
  if (p.pageSize !== pageSize.value) pageSize.value = p.pageSize
}

// ---------- shared option lists (toolbar feature filter + create dialog) ----------
// Full lists (_skipProject bypasses the project injection) loaded once on mount; both the
// toolbar feature filter and the create-dialog selects consume this single cache. These
// ride the legacy bare-array shape (no pagination params → no envelope flip).
const features = ref<any[]>([])
const repos = ref<any[]>([])
const optionsLoaded = ref(false)
async function loadOptions() {
  if (optionsLoaded.value) return
  try {
    const [f, r] = await Promise.all([
      api.get('/features', { _silent: true, _skipProject: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
    ])
    features.value = f.data || []
    repos.value = r.data || []
    optionsLoaded.value = true
  } catch {
    // Failures toast via the interceptor; selects simply stay empty and can be retried on reopen
  }
}

// ---------- create dialog ----------

const { form, errors, submitting, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('defect.err*') in the template (locale-safe)
    title: [{ type: 'required', msg: 'title' }],
    severity: [{ type: 'required', msg: 'severity' }],
    // min 1: 0 is the disabled placeholder (backend §14.5 requires feature_id > 0 on create)
    feature_id: [{ type: 'min', value: 1, msg: 'feature' }],
  },
  { title: '', severity: '', feature_id: 0, repo_id: 0, description: '', preconditions: '', steps: '', expected: '' },
)

// No permission guard: the create entry is a DeniedButton, which intercepts a denied
// click with an explaining toast before this handler can run (disabled-semantics matrix).
function openCreate() {
  reset()
  dlg.value = true
  loadOptions()
}

async function save() {
  await run(async () => {
    try {
      await createDefect({
        title: form.title,
        severity: form.severity,
        feature_id: form.feature_id,
        repo_id: form.repo_id || 0,
        description: form.description,
        preconditions: form.preconditions,
        steps: form.steps,
        expected: form.expected,
      })
      dlg.value = false
      load()
    } catch {
      // Failure toasts come from the http.ts interceptor; the modal stays open for retry
    }
  })
}

onMounted(() => {
  load()
  loadOptions()
})
</script>
