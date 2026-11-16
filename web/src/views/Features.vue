<template>
  <div>
    <!-- Toolbar row (D5, T4 layout precedent): filter bar left in a join, actions right -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <div class="join">
        <!-- Keyword → q: 300ms debounce (useDebouncedSearch contract); the server owns
             filtering — q matches the TITLE only (the former client predicate also
             matched project_name; documented D5 narrowing) -->
        <input
          v-model.trim="keyword"
          class="input input-bordered input-sm join-item w-56"
          :placeholder="t('feat.searchPh')"
          :aria-label="t('feat.searchAria')"
          type="search"
        />
        <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
          <span class="loading loading-spinner loading-xs"></span>
        </span>
        <!-- Status filter (D5): options mirror the legal model.FeatureStates list (an
             unknown value is a backend 400 on the paginated endpoint, never a filter) -->
        <select v-model="statusFilter" class="select select-bordered select-sm join-item w-36" :aria-label="t('feat.filterStatus')">
          <option value="">{{ t('feat.allStatuses') }}</option>
          <option v-for="s in FEATURE_STATES" :key="s" :value="s">{{ featureStateName(s) }}</option>
        </select>
      </div>
      <div class="ml-auto flex items-center gap-2">
        <DeniedButton
          class="btn btn-secondary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="openKickoff"
        >{{ t('feat.kickoff') }}</DeniedButton>
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="openCreate"
        >{{ t('feat.create') }}</DeniedButton>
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
        <th>ID</th><th>{{ t('feat.colTitle') }}</th><th>{{ t('feat.colProject') }}</th><th>{{ t('feat.colState') }}</th><th>{{ t('feat.colSprint') }}</th><th>{{ t('feat.colCreator') }}</th>
      </template>
      <template #row="{ row }">
        <!-- B1: keyboard path for clickable rows (tabindex + enter + aria-label) -->
        <tr
          class="hover cursor-pointer"
          tabindex="0"
          :aria-label="t('feat.viewFeature', { id: row.id, title: row.title })"
          @click="$router.push(`/features/${row.id}`)"
          @keydown.enter="$router.push(`/features/${row.id}`)"
        >
          <td>{{ row.id }}</td>
          <td>{{ row.title }}</td>
          <td>{{ row.project_name }}</td>
          <td><span class="badge badge-sm" :class="featureStateBadgeClass(row.state)">{{ featureStateName(row.state) }}</span></td>
          <td>{{ row.sprint_name }}</td>
          <td>{{ row.created_by }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <!-- Server mode: sourceTotal is the envelope total — 0 with active filters is a
             filtered-empty (offer to clear), 0 without filters is the true empty guide -->
        <template v-if="sourceTotal === 0 && !q && !statusFilter">
          {{ t('feat.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-secondary" :denied="!canWrite" :denied-reason="deniedText" @click="openKickoff">{{ t('feat.kickoff') }}</DeniedButton> {{ t('feat.or') }} <DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('feat.create') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('feat.emptyFiltered') }} <button class="btn btn-xs" @click="clearFilters">{{ t('feat.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Upload PRD to start (AppModal) -->
    <AppModal :open="kickoffDlg" :title="t('feat.kickoff')" @close="closeKickoff">
      <p class="text-xs text-base-content/50 mb-3">{{ t('feat.kickoffDesc') }}</p>

      <!-- Three-step stepper: failures stop at the failed step; retries resume from it (reusing the feature created this session) -->
      <ul class="steps steps-horizontal w-full mb-4">
        <li
          v-for="(name, i) in kickSteps"
          :key="i"
          class="step text-xs"
          :class="stepClass(i + 1)"
          :data-content="stepContent(i + 1)"
        >{{ name }}</li>
      </ul>

      <div class="space-y-3">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colProject') }}</legend>
          <select v-model="kickoff.project_id" class="select select-bordered w-full" :disabled="kickBusy || !!createdId">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('feat.colTitle') }}</legend><input v-model="kickoff.title" class="input input-bordered w-full" :placeholder="t('feat.titlePh')" :disabled="kickBusy || !!createdId" /></fieldset>
        <input ref="kickoffFile" type="file" accept=".pdf,.txt,.md" class="file-input file-input-bordered w-full" :disabled="kickBusy" />
        <div class="divider text-xs">{{ t('feat.or') }}</div>
        <input v-model="kickoff.url" class="input input-bordered w-full" :placeholder="t('feat.urlPh')" :disabled="kickBusy || !!createdId" />
      </div>

      <!-- In-place failure notice: same view as the stepper; retry doesn't repeat succeeded steps -->
      <div v-if="kickFailed" class="alert alert-error text-sm mt-3">
        <span>{{ kickErrorText }}</span>
      </div>

      <div class="modal-action">
        <button class="btn" @click="closeKickoff">{{ t('common.cancel') }}</button>
        <button v-if="kickFailed" class="btn btn-sm btn-outline" @click="kickoffStart">{{ retryText }}</button>
        <button v-if="kickFailed && createdId" class="btn btn-sm btn-ghost" @click="goFeaturePage">{{ t('feat.goFeatureUpload') }}</button>
        <button v-if="!kickFailed" class="btn btn-secondary" :disabled="kickBusy" @click="kickoffStart">
          <span v-if="kickBusy" class="loading loading-spinner loading-sm"></span>{{ kickBusyText }}
        </button>
      </div>
    </AppModal>

    <!-- Create feature (AppModal + useForm: project, title required) -->
    <AppModal :open="dlg" :title="t('feat.create')" max-w="max-w-xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('feat.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colProject') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.project_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.project_id }"
            :aria-invalid="!!errors.project_id"
            :aria-describedby="errors.project_id ? 'err-project_id' : undefined"
          >
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
          <p v-if="errors.project_id" id="err-project_id" class="text-xs text-error mt-1" role="alert">{{ t('feat.errProject') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colTitle') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.title"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.title }"
            :aria-invalid="!!errors.title"
            :aria-describedby="errors.title ? 'err-title' : undefined"
          />
          <p v-if="errors.title" id="err-title" class="text-xs text-error mt-1" role="alert">{{ t('feat.errTitle') }}</p>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('feat.description') }}</legend><textarea v-model="form.description" class="textarea textarea-bordered w-full" rows="6"></textarea></fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colSprint') }}</legend>
          <select v-model="form.iteration_id" class="select select-bordered w-full">
            <option :value="null">{{ t('feat.noSprint') }}</option>
            <option v-for="sp in sprints" :key="sp.id" :value="sp.id">{{ sp.name }}</option>
          </select>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="creating" @click="create">
          <span v-if="creating" class="loading loading-spinner loading-sm"></span>{{ t('feat.createBtn') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useDebouncedSearch } from '../ui/useDebouncedSearch'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import { FEATURE_STATES, featureStateName, featureStateBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('feature:write'))
const deniedText = rbacDeniedText(['feature:write'])

const route = useRoute()
const router = useRouter()

// ---------- Server pagination state (D5): page/size + q/status filters ----------
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('') // filter-bar input; debounced into q below
const q = ref('') // server-side title LIKE ('' = omitted from the request, T2 carry ruling)
const statusFilter = ref('') // model.FeatureStates value; '' = all

// URL seed (?page&q&status, read in setup BEFORE the watchers below exist): pre-seeded
// values must not echo back into the URL — mount reads are silent by construction.
// Unknown status seeds are dropped: the paginated /features endpoint 400s them.
{
  const qp = Number(Array.isArray(route.query.page) ? route.query.page[0] : route.query.page)
  if (Number.isFinite(qp) && qp > 1) page.value = qp
  q.value = keyword.value = typeof route.query.q === 'string' ? route.query.q : ''
  const st = typeof route.query.status === 'string' ? route.query.status : ''
  if ((FEATURE_STATES as readonly string[]).includes(st)) statusFilter.value = st
}

const sprints = ref<any[]>([])
const dlg = ref(false)
const creating = ref(false)

const { form, errors, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('feat.err*') in the template (locale-safe)
    project_id: [{ type: 'required', msg: 'project' }],
    title: [{ type: 'required', msg: 'title' }],
  },
  { project_id: null as number | null, title: '', description: '', iteration_id: null as number | null },
)

// ---------- Server page fetch (T2 envelope via the T3 DataTable server mode) ----------
// Replaces the former useAsyncPage full-list fetch: the page always sends page+size (they
// flip the envelope shape) and OMITS empty q/status (the T2 carry ruling — empty-string
// params must be dropped, not sent). project_id is never set here: the global switcher's
// http interceptor injects it (all-projects = 0 → nothing sent).
const list = ref<any[]>([]) // current server page items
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
    const params: Record<string, any> = { page: page.value, size: pageSize.value }
    if (q.value) params.q = q.value
    if (statusFilter.value) params.status = statusFilter.value
    const { data } = await api.get('/features', { params, _silent: true })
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

// Option list for the create/kickoff dialogs (registry small table, legacy bare array)
const projects = ref<any[]>([])
function loadProjects() {
  api.get('/projects', { _silent: true }).then(({ data }: any) => {
    projects.value = data || []
  }).catch(() => { /* dialogs degrade to an empty project select */ })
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
  statusFilter.value = ''
}

// Filter change resets the page (Review Focus 2: a deep page under a new filter would
// render an out-of-range empty state). Runs BEFORE the fetch watch below (registration
// order), so a reset + q change batch into ONE fetch with page=1.
watch([q, statusFilter], () => {
  if (page.value !== 1) page.value = 1
})
// A project switch never reaches this watch live: Layout's router-view :key remounts the
// page, which re-reads the URL seeds and refetches under the interceptor-injected scope.
watch([page, pageSize, q, statusFilter], () => load())

// ---------- URL sync (?page&q&status → router.replace; spread-merged, Layout owns ?project=) ----------
// page=1 / empty values are OMITTED for clean shareable URLs; the spread keeps every
// other query param (?project=, future tabs) intact. Debounce for q arrives free: q
// itself only changes after the 300ms keyword debounce.
watch([page, q, statusFilter], () => {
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
  setParam('status', statusFilter.value)
  if (changed) router.replace({ query: next })
})

// ---------- Pager turns (DataTable server mode contract) ----------
// Page turns flow through v-model:page → the fetch watch. request-change only needs to
// adopt a page-size change (a same-flush page reset already rides the v-model).
function onRequestChange(p: { page: number; pageSize: number }) {
  if (p.pageSize !== pageSize.value) pageSize.value = p.pageSize
}

// No permission guards: kickoff/create entries are DeniedButtons, which intercept a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
function openCreate() {
  reset({ project_id: projects.value[0]?.id ?? null })
  api.get('/sprints', { _skipProject: true }).then(({ data }) => (sprints.value = data))
  dlg.value = true
}

async function create() {
  await run(async () => {
    creating.value = true
    try {
      const { data } = await api.post('/features', form)
      dlg.value = false
      router.push(`/features/${data.id}`)
    } catch (e) {
      toast(errMsg(e), 'error')
    } finally {
      creating.value = false
    }
  })
}

// First page fetch + the projects option list (create/kickoff dialogs share it)
onMounted(() => {
  load()
  loadProjects()
})

// ---------- Upload PRD to start (P0-4: failure recovery, no rollback) ----------
// Three requests in a row: create feature → parse PRD → start run. Any step failing: stay on the failed step and retry in place,
// reusing the already-created feat.id in-session to resume from the failed step (never re-creating); closing the dialog in a failed state toasts
// that the feature is kept, eliminating silent orphans.
const kickoffDlg = ref(false)
const kickoffFile = ref<HTMLInputElement>()
const kickoff = ref<any>({ project_id: null, title: '', url: '' })
const kickBusy = ref(false)
// kickStep: 0=not started, 1..3=current step; kickFailed: 0=no failure, 1..3=the failed step
const kickStep = ref(0)
const kickFailed = ref(0)
const kickErr = ref('')
const createdId = ref<number | null>(null)
const createdTitle = ref('')
const prdChars = ref(0)
const kickSteps = computed(() => [t('feat.stepCreate'), t('feat.stepParse'), t('feat.stepRun')])

const kickBusyText = computed(() =>
  ({ 1: t('feat.busyCreate'), 2: t('feat.busyParse'), 3: t('feat.busyRun') } as any)[kickStep.value] || t('feat.kickoffBtn'),
)
const retryText = computed(() =>
  ({ 1: t('feat.retry'), 2: t('feat.retryParse'), 3: t('feat.retryRun') } as any)[kickFailed.value] || t('feat.retry'),
)
const kickErrorText = computed(() => {
  const msg = kickErr.value
  if (kickFailed.value === 1) return t('feat.errStep1', { msg })
  if (kickFailed.value === 2) return t('feat.errStep2', { title: createdTitle.value, id: createdId.value, msg })
  if (kickFailed.value === 3) return t('feat.errStep3', { chars: prdChars.value, msg })
  return ''
})

function stepClass(n: number) {
  if (kickFailed.value === n) return 'step-error'
  if (n < kickStep.value || kickStep.value === 4) return 'step-primary'
  if (n === kickStep.value) return 'step-primary'
  return ''
}
function stepContent(n: number) {
  if (kickFailed.value === n) return '✕'
  if (n < kickStep.value || kickStep.value === 4) return '✓'
  return String(n)
}

function openKickoff() {
  kickoff.value = { project_id: projects.value[0]?.id, title: '', url: '' }
  kickStep.value = 0
  kickFailed.value = 0
  kickErr.value = ''
  createdId.value = null
  createdTitle.value = ''
  prdChars.value = 0
  kickoffDlg.value = true
}

// Closing the dialog in a failed state: feature kept → toast (with a "go upload" action, P2-3 action slot); silent when step 1 failed (no entity)
function closeKickoff() {
  if (kickFailed.value && createdId.value) {
    toast(t('feat.keptToast', { title: createdTitle.value, id: createdId.value }), 'info', {
      action: { label: t('feat.goUpload'), onClick: goFeaturePage },
    })
  }
  kickoffDlg.value = false
}

function goFeaturePage() {
  kickoffDlg.value = false
  if (createdId.value) router.push(`/features/${createdId.value}`)
}

async function kickoffStart() {
  if (kickBusy.value) return
  // Validate input on first start or when retrying a failed step 1 (no entity to reuse yet); step 2/3 retries skip it (resuming)
  if (!createdId.value) {
    const file = kickoffFile.value?.files?.[0]
    if (!file && !kickoff.value.url) {
      toast(t('feat.errNoFile'), 'warning')
      return
    }
  }
  kickBusy.value = true
  kickErr.value = ''
  try {
    // Step 1: create the feature (only if not yet created this session — retries never re-create)
    if (!createdId.value) {
      kickStep.value = 1
      kickFailed.value = 0
      const file = kickoffFile.value?.files?.[0]
      const { data: feat } = await api.post('/features', {
        project_id: kickoff.value.project_id,
        title: kickoff.value.title || file?.name?.replace(/\.(pdf|txt|md)$/i, '') || t('feat.untitledPrd'),
        description: '',
      })
      createdId.value = feat.id
      createdTitle.value = feat.title || kickoff.value.title
    }

    // Step 2: parse the PRD (the file input keeps the chosen file; retries resume directly)
    kickStep.value = 2
    kickFailed.value = 0
    const formData = new FormData()
    const file = kickoffFile.value?.files?.[0]
    if (file) formData.append('file', file)
    else formData.append('url', kickoff.value.url)
    const { data: prd } = await api.post(`/features/${createdId.value}/prd`, formData)
    prdChars.value = prd.chars

    // Step 3: start the workflow
    kickStep.value = 3
    kickFailed.value = 0
    await api.post(`/features/${createdId.value}/runs`, {})

    kickStep.value = 4
    toast(t('feat.kickoffDoneToast', { chars: prd.chars }), 'success')
    kickoffDlg.value = false
    router.push(`/features/${createdId.value}`)
  } catch (e) {
    kickFailed.value = kickStep.value
    kickErr.value = errMsg(e)
    // Operation-failure toasts come from the http.ts interceptor; the stepper + inline alert carry the details
  } finally {
    kickBusy.value = false
  }
}
</script>
