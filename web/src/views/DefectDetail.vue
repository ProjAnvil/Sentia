<template>
  <div>
    <!-- Four-state contract: skeleton / error (retry + go back) / not found (go back) / content -->
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('defect.loadFailed')">
      <button class="btn btn-sm btn-outline" @click="reload">{{ t('defect.retry') }}</button>
      <button class="btn btn-sm" @click="router.push('/defects')">{{ t('defect.backToList') }}</button>
    </ErrorState>
    <NotFoundState
      v-else-if="notFound"
      :title="t('defect.notFoundTitle')"
      :desc="t('defect.notFoundDesc')"
      :back-to="{ text: t('defect.backToList'), to: '/defects' }"
    />

    <template v-else>
      <div class="breadcrumbs breadcrumbs-text-sm mb-3">
        <ul>
          <li><router-link to="/defects">{{ t('menu.defects') }}</router-link></li>
          <li class="opacity-60" aria-current="page"><span class="badge badge-ghost badge-sm font-mono">{{ defect.key }}</span> {{ defect.title }}</li>
        </ul>
      </div>

      <!-- Header card: key + title + severity/status badges + linkage chips + flow actions -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-5">
          <div class="flex items-start gap-3 flex-wrap">
            <div class="flex items-center gap-2 flex-wrap min-w-0">
              <h3 class="text-lg font-bold truncate"><span class="badge badge-ghost badge-sm font-mono align-middle">{{ defect.key }}</span> {{ defect.title }}</h3>
              <span class="badge" :class="defectSeverityBadgeClass(defect.severity)">{{ defectSeverityName(defect.severity) }}</span>
              <span class="badge" :class="defectStatusBadgeClass(defect.status)">{{ defectStatusName(defect.status) }}</span>
            </div>
            <!-- Flow button group per the state machine (spec §11): server rejects illegal edges with 409 -->
            <div class="flex items-center gap-2 ml-auto flex-wrap">
              <DeniedButton
                v-for="b in flowButtons"
                :key="b.to"
                class="btn btn-sm"
                :class="b.cls"
                :denied="!canWrite"
                :denied-reason="deniedText"
                :disabled="transitioning === b.to"
                @click="transition(b.to)"
              >
                <span v-if="transitioning === b.to" class="loading loading-spinner loading-sm"></span>
                {{ b.label }}
              </DeniedButton>
            </div>
          </div>

          <!-- Linkage chips (spec §11): feature / repo always (when set); pipeline run + test case only when non-zero.
               Labels prefer the carried title/name; keys resolve through jumpEntity's cached bridges on click. -->
          <div class="flex items-center gap-1.5 mt-2 flex-wrap">
            <button
              v-if="defect.feature_id"
              class="badge badge-ghost badge-sm hover:badge-primary"
              :title="t('defect.viewFeature')"
              @click="jumpEntity(router, 'feature', defect.feature_id, defect.feature_title)"
            >{{ defect.feature_title || `#${defect.feature_id}` }}</button>
            <button
              v-if="defect.repo_id"
              class="badge badge-ghost badge-sm hover:badge-primary"
              :title="t('defect.viewRepo')"
              @click="jumpEntity(router, 'repo', defect.repo_id, defect.repo_name)"
            >{{ defect.repo_name || `#${defect.repo_id}` }}</button>
            <button
              v-if="defect.pipeline_run_id"
              class="badge badge-ghost badge-sm hover:badge-primary cursor-pointer"
              :title="t('defect.viewPipeline')"
              @click="goPipeline"
            >{{ t('defect.pipelineChip', { key: pipelineKey || `#${defect.pipeline_run_id}` }) }}</button>
            <button
              v-if="defect.test_case_id"
              class="badge badge-ghost badge-sm hover:badge-primary"
              :title="t('defect.viewCase')"
              @click="jumpEntity(router, 'testcase', defect.test_case_id)"
            >{{ t('defect.caseChip', { key: caseKey || `#${defect.test_case_id}` }) }}</button>
            <span class="text-xs text-base-content/50">{{ t('defect.metaLine', { source: sourceName(defect.source), by: defect.created_by, created: fmtTime(defect.created_at), updated: fmtTime(defect.updated_at) }) }}</span>
          </div>
        </div>
      </div>

      <div class="grid xl:grid-cols-2 gap-4 mt-4">
        <!-- Fields card: description + reproduction trio; edit modal gated by defect:write -->
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-5">
            <div class="flex items-center justify-between mb-1">
              <h4 class="font-semibold">{{ t('defect.detailsTitle') }}</h4>
              <DeniedButton
                class="btn btn-xs btn-ghost"
                :denied="!canWrite"
                :denied-reason="deniedText"
                @click="openEdit"
              >{{ t('defect.edit') }}</DeniedButton>
            </div>
            <dl class="text-sm space-y-3">
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.description') }}</dt>
                <dd class="whitespace-pre-wrap bg-base-200 rounded p-3">{{ defect.description || '—' }}</dd>
              </div>
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.preconditions') }}</dt>
                <dd class="whitespace-pre-wrap bg-base-200 rounded p-3">{{ defect.preconditions || '—' }}</dd>
              </div>
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.steps') }}</dt>
                <dd class="whitespace-pre-wrap bg-base-200 rounded p-3">{{ defect.steps || '—' }}</dd>
              </div>
              <div>
                <dt class="text-xs text-base-content/50 mb-1">{{ t('defect.expected') }}</dt>
                <dd class="whitespace-pre-wrap bg-base-200 rounded p-3">{{ defect.expected || '—' }}</dd>
              </div>
            </dl>
          </div>
        </div>

        <!-- Status history: simple list (badge + actor + time, spec §11 says no timeline) -->
        <div class="card bg-base-100 shadow-sm self-start">
          <div class="card-body p-5">
            <h4 class="font-semibold mb-1">{{ t('defect.historyTitle') }}</h4>
            <ul v-if="events.length" class="text-sm">
              <li
                v-for="e in events"
                :key="e.id"
                class="flex items-center gap-2 py-2 border-b border-base-200 last:border-0 flex-wrap"
              >
                <span class="badge badge-sm" :class="defectStatusBadgeClass(e.from_status)">{{ defectStatusName(e.from_status) }}</span>
                <span class="text-base-content/40" aria-hidden="true">→</span>
                <span class="badge badge-sm" :class="defectStatusBadgeClass(e.to_status)">{{ defectStatusName(e.to_status) }}</span>
                <span class="text-xs text-base-content/60">{{ e.actor }}</span>
                <span class="text-xs text-base-content/40 ms-auto">{{ fmtTime(e.at) }}</span>
              </li>
            </ul>
            <p v-else class="text-sm text-base-content/40 py-2">{{ t('defect.historyEmpty') }}</p>
          </div>
        </div>
      </div>

      <!-- Edit dialog (defect:write): full-replace PUT (feature required, §14.5); status never changes here (transition endpoint owns it) -->
      <AppModal :open="editDlg" :title="t('defect.editTitle')" max-w="max-w-2xl" @close="editDlg = false">
        <div class="space-y-3">
          <p class="text-xs text-base-content/40 -mt-1">{{ t('defect.requiredHint') }}</p>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.colTitle') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.title"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.title }"
              :aria-invalid="!!errors.title"
              :aria-describedby="errors.title ? 'err-dd-title' : undefined"
            />
            <p v-if="errors.title" id="err-dd-title" class="text-xs text-error mt-1" role="alert">{{ t('defect.errTitle') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.colSeverity') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <select v-model="form.severity" class="select select-bordered w-full">
              <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
            </select>
          </fieldset>
          <!-- Feature is required (§14.5: backend rejects feature_id<=0 on the full-replace PUT); a
               legacy orphan row (feature_id=0) presets to the disabled placeholder and must be re-linked to save -->
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('defect.colFeature') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <select
              v-model="form.feature_id"
              class="select select-bordered w-full"
              :class="{ 'select-error': errors.feature_id }"
              :aria-invalid="!!errors.feature_id"
              :aria-describedby="errors.feature_id ? 'err-dd-feature' : undefined"
            >
              <option :value="0" disabled>{{ t('defect.pickFeature') }}</option>
              <option v-for="f in features" :key="f.id" :value="f.id">{{ f.key || `#${f.id}` }} {{ f.title }}</option>
            </select>
            <p v-if="errors.feature_id" id="err-dd-feature" class="text-xs text-error mt-1" role="alert">{{ t('defect.errFeature') }}</p>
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
          <button class="btn" @click="editDlg = false">{{ t('defect.cancel') }}</button>
          <button class="btn btn-primary" :disabled="submitting" @click="save">
            <span v-if="submitting" class="loading loading-spinner loading-sm"></span>
            {{ t('defect.save') }}
          </button>
        </div>
      </AppModal>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { getDefect, updateDefect, transitionDefect, listDefectEvents, type Defect, type DefectEvent } from '../api/defects'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import { useForm } from '../ui/useForm'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { jumpEntity } from '../ui/jump'
import { entityKeyOf, pipelineUrl, resolveDefectByKeys } from '../ui/entityKeys'
import {
  DEFECT_SEVERITIES,
  defectSeverityName, defectSeverityBadgeClass, defectStatusName, defectStatusBadgeClass, rbacDeniedText,
} from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuth()

const canWrite = computed(() => auth.can('defect:write'))
// wont_fix reopen is admin-only server-side; the affordance mirrors that flag from /auth/me
const isAdmin = computed(() => !!auth.user?.is_admin)
const deniedText = rbacDeniedText(['defect:write'])

// Human-key cutover: the route addresses the defect by /projects/:pkey/defects/:dkey; the
// numeric id resolves through the project's defect list (entityKeys), then every API call
// below keeps using it.
const id = ref(0)
const events = ref<DefectEvent[]>([])
// Linkage-chip key labels (pipeline run / test case), warmed async from the cached bridges
const pipelineKey = ref('')
const caseKey = ref('')

// One fetcher resolves the keys then loads defect + events in parallel (both _silent: failures
// surface via ErrorState, no toast); route param changes drop old data and return to the
// skeleton (useAsyncPage watchDeps). The project's defect list already returns full rows, so
// the resolved row doubles as the defect payload.
const { data: defectRef, loading, error, notFound, reload } = useAsyncPage(async () => {
  const ref = await resolveDefectByKeys(String(route.params.pkey || ''), String(route.params.dkey || ''))
  if (!ref) throw Object.assign(new Error('defect key not found'), { response: { status: 404 } })
  id.value = ref.id
  const [d, e] = await Promise.all([getDefect(ref.id, true), listDefectEvents(ref.id, true)])
  events.value = (e.data || []) as DefectEvent[]
  // warm chip labels (fire-and-forget; the chips keep their #id fallback until resolved)
  pipelineKey.value = ''
  caseKey.value = ''
  const d0 = d.data as Defect
  if (d0.pipeline_run_id) void entityKeyOf('pipeline', d0.pipeline_run_id).then((k) => k && (pipelineKey.value = k))
  if (d0.test_case_id) void entityKeyOf('testcase', d0.test_case_id).then((k) => k && (caseKey.value = k))
  return d0
}, { watchDeps: () => [route.params.pkey, route.params.dkey] })
const defect = computed(() => defectRef.value as Defect)

// Pipeline chip: nested key route via the cached bridges (async click, jumpEntity pattern)
async function goPipeline() {
  if (!defect.value?.pipeline_run_id) return
  const url = await pipelineUrl(defect.value.pipeline_run_id)
  if (url) router.push(url)
}

// Local datetime (YYYY-MM-DD HH:mm) for the meta line and history rows
function fmtTime(v: string): string {
  if (!v) return '—'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

const sourceName = (s: string) => {
  const key = `defect.source.${s}`
  const v = t(key)
  return v === key ? s : v
}

// ---------- flow actions (state machine per spec §11) ----------
interface FlowBtn { to: string; label: string; cls: string }

const flowButtons = computed<FlowBtn[]>(() => {
  const s = defect.value?.status
  if (!s) return []
  const btns: FlowBtn[] = []
  if (s === 'open') {
    btns.push({ to: 'in_progress', label: t('defect.flow.start'), cls: 'btn-primary' })
  } else if (s === 'in_progress') {
    btns.push({ to: 'fixed', label: t('defect.flow.fix'), cls: 'btn-primary' })
  } else if (s === 'fixed') {
    btns.push({ to: 'verified', label: t('defect.flow.verify'), cls: 'btn-success' })
    btns.push({ to: 'open', label: t('defect.flow.reopen'), cls: 'btn-ghost' })
  }
  if (s !== 'wont_fix') {
    // Any non-terminal state (verified included) can be closed as wont_fix
    btns.push({ to: 'wont_fix', label: t('defect.flow.wont_fix'), cls: 'btn-ghost' })
  } else if (isAdmin.value) {
    btns.push({ to: 'open', label: t('defect.flow.reopen'), cls: 'btn-ghost' })
  }
  return btns
})

const transitioning = ref('')
// No permission guards: flow/edit entries are DeniedButtons, which intercept a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
async function transition(to: string) {
  if (transitioning.value) return
  transitioning.value = to
  try {
    await transitionDefect(id.value, to)
    toast(t('defect.transitionToast', { status: defectStatusName(to) }), 'success')
    await reload()
  } catch {
    // 409 DEFECT_STATE_INVALID / 403 PERM_DENIED toast via the http.ts interceptor
  } finally {
    transitioning.value = ''
  }
}

// ---------- edit dialog ----------
const editDlg = ref(false)
const features = ref<any[]>([])
const repos = ref<any[]>([])

const { form, errors, submitting, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('defect.err*') in the template (locale-safe)
    title: [{ type: 'required', msg: 'title' }],
    // min 1: 0 is the disabled placeholder (backend §14.5 requires feature_id > 0 on the full-replace PUT)
    feature_id: [{ type: 'min', value: 1, msg: 'feature' }],
  },
  { title: '', severity: 'minor', feature_id: 0, repo_id: 0, description: '', preconditions: '', steps: '', expected: '' },
)

function openEdit() {
  if (!defect.value) return
  reset({
    title: defect.value.title,
    severity: defect.value.severity,
    feature_id: defect.value.feature_id || 0, // legacy orphan (0) falls to the placeholder: must re-link to save
    repo_id: defect.value.repo_id || 0,
    description: defect.value.description || '',
    preconditions: defect.value.preconditions || '',
    steps: defect.value.steps || '',
    expected: defect.value.expected || '',
  })
  editDlg.value = true
}

// Option lists load once on first open (full lists: _skipProject bypasses the project injection)
watch(
  () => editDlg.value,
  async (open) => {
    if (!open || features.value.length) return
    try {
      const [f, r] = await Promise.all([
        api.get('/features', { _silent: true, _skipProject: true }),
        api.get('/repos', { _silent: true, _skipProject: true }),
      ])
      features.value = f.data || []
      repos.value = r.data || []
    } catch {
      // Failures toast via the interceptor; selects simply stay empty and can be retried on reopen
    }
  },
)

async function save() {
  await run(async () => {
    try {
      await updateDefect(id.value, {
        title: form.title,
        severity: form.severity,
        feature_id: form.feature_id,
        repo_id: form.repo_id || 0,
        description: form.description,
        preconditions: form.preconditions,
        steps: form.steps,
        expected: form.expected,
      })
      toast(t('defect.savedToast'), 'success')
      editDlg.value = false
      await reload()
    } catch {
      // Failure toasts come from the http.ts interceptor; the modal stays open for retry
    }
  })
}
</script>
