<template>
  <div class="max-w-4xl">
    <div class="flex items-center gap-3 flex-wrap">
      <h3 class="text-lg font-bold">{{ t('pn.title') }}</h3>
      <span class="text-sm text-base-content/50">{{ t('pn.subtitle') }}</span>
    </div>

    <!-- Feature status gate: only planned / implementing can dispatch (same basis as backend validation) -->
    <div v-if="feature && !canDispatch" role="alert" class="alert alert-warning text-sm mt-4">
      <span>{{ t('pn.stateGate', { key: feature.key, title: feature.title, state: feature.state }) }}</span>
    </div>

    <ul class="steps w-full mt-4">
      <li v-for="(name, i) in stepNames" :key="name" class="step" :class="{ 'step-primary': i < step }">{{ name }}</li>
    </ul>

    <!-- (1) Feature + spec version -->
    <div v-if="step === 1" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-4">
        <!-- E2: features fetch failure → inline ErrorState in step 1 (retry refetches only features) -->
        <div v-if="featuresError" role="alert" class="alert alert-error text-sm py-2">
          <span>{{ t('pn.featuresLoadFailed', { msg: featuresError }) }}</span>
          <button class="btn btn-xs btn-outline" @click="loadFeatures">{{ t('pn.retry') }}</button>
        </div>
        <fieldset v-else class="fieldset">
          <legend class="fieldset-legend">Feature</legend>
          <select v-model="featureId" class="select select-bordered w-full" :disabled="loadingFeatures">
            <option :value="null" disabled>{{ loadingFeatures ? t('pn.loadingFeatures') : t('pn.pickFeature') }}</option>
            <option v-for="f in features" :key="f.id" :value="f.id">{{ f.key || `#${f.id}` }} {{ f.title }}（{{ featureStateName(f.state) }}）</option>
          </select>
          <p v-if="!features.length && !loadingSpecs && !loadingFeatures" class="text-xs text-base-content/40">{{ t('pn.noFeatures') }}</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('pn.specVer') }}</legend>
          <div v-if="loadingSpecs" class="text-sm text-base-content/50 py-2 flex items-center gap-2">
            <span class="loading loading-spinner loading-xs"></span>{{ t('pn.loadingSpecs') }}
          </div>
          <p v-else-if="featureId && !wizardSpecGroups.length" class="text-sm text-base-content/50 py-2">
            {{ featureSharded ? t('pn.noSpecSharded') : t('pn.noSpecLegacy') }}
          </p>
          <!-- §9.4: specs grouped by system-requirement shard; a shard reference may leave spec_version empty (at dispatch
               the backend takes the shard's latest frozen version); when the feature has shards, the legacy full group is not a dispatch baseline -->
          <div v-else-if="wizardSpecGroups.length" class="space-y-2">
            <div v-for="g in wizardSpecGroups" :key="g.srId" class="rounded border border-base-200">
              <div class="text-xs font-semibold px-3 py-1.5 bg-base-200/50 rounded-t" :title="g.srId > 0 ? sysreqKeyOf(g.srId) : undefined">{{ specGroupLabel(g) }}</div>
              <div class="flex flex-col divide-y divide-base-200">
                <label v-if="g.srId > 0" class="label cursor-pointer justify-start gap-2 px-3 py-1.5" :title="t('pn.shardRefTitle')">
                  <input v-model="specPick" type="radio" class="radio radio-xs radio-primary" :value="`${g.srId}:`" />
                  <span class="label-text text-sm">{{ t('pn.autoLatestFrozen') }}</span>
                  <span class="text-xs text-base-content/40">{{ t('pn.shardRefHint') }}</span>
                </label>
                <label v-for="v in g.versions" :key="v.version" class="label cursor-pointer justify-start gap-2 px-3 py-1.5">
                  <input v-model="specPick" type="radio" class="radio radio-xs radio-primary" :value="`${g.srId}:${v.version}`" />
                  <span class="label-text text-sm font-mono">v{{ v.version }}</span>
                  <span class="badge badge-xs" :class="v.frozen ? 'badge-success' : 'badge-warning'">{{ v.frozen ? t('pn.frozen') : t('pn.notFrozen') }}</span>
                  <span class="text-xs text-base-content/40 truncate">{{ snippet(v.content) }}</span>
                </label>
              </div>
            </div>
          </div>
          <p v-else class="text-xs text-base-content/40">{{ t('pn.pickFeatureFirst') }}</p>
        </fieldset>
      </div>
    </div>

    <!-- (2) Repo + baseline branch -->
    <div v-else-if="step === 2" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-4">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('pn.repoLegend') }}</legend>
          <!-- scale-readiness D4/T6: the full-list radio card grid is replaced by a
               RepoPicker launcher (single mode, stacked dialog) — server search /
               load-more locate a repo in ≤3 interactions at 100+ repos. The step keeps a
               selected-repo summary line; the card grid's description detail folded into
               the picker's line item (name). -->
          <div class="flex items-center gap-3 flex-wrap">
            <button type="button" class="btn btn-outline btn-sm" @click="repoPickerOpen = true">
              {{ repoId ? t('pn.changeRepo') : t('pn.pickRepo') }}
            </button>
            <span v-if="loadingRepos" class="text-sm text-base-content/50 flex items-center gap-2">
              <span class="loading loading-spinner loading-xs"></span>{{ t('pn.loadingRepos') }}
            </span>
            <template v-else-if="selectedRepo">
              <span class="text-sm font-medium truncate">{{ selectedRepo.name }}</span>
              <span class="text-xs text-base-content/50 truncate">{{ t('pn.defaultBranch', { branch: selectedRepo.default_branch || '—' }) }}</span>
            </template>
            <p v-else-if="!repos.length" class="text-sm text-base-content/50">{{ t('pn.noRepos') }}</p>
          </div>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('pn.branchLegend') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model.trim="baseBranch"
            class="input input-bordered w-full"
            :class="{ 'input-error': branchErrors.baseBranch }"
            :placeholder="selectedRepo?.default_branch || 'main'"
            :aria-invalid="!!branchErrors.baseBranch"
            :aria-describedby="branchErrors.baseBranch ? 'err-baseBranch' : undefined"
          />
          <p v-if="branchErrors.baseBranch" id="err-baseBranch" class="text-xs text-error mt-1" role="alert">{{ t(branchErrors.baseBranch) }}</p>
          <p class="text-xs text-base-content/40">{{ t('pn.branchHint') }}</p>
        </fieldset>
      </div>
    </div>

    <!-- (3) Runner -->
    <div v-else-if="step === 3" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-4">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('pn.executorLegend') }}</legend>
          <div v-if="loadingExecutors" class="text-sm text-base-content/50 py-2 flex items-center gap-2">
            <span class="loading loading-spinner loading-xs"></span>{{ t('pn.probing') }}
          </div>
          <p v-else-if="!executors.length" class="text-sm text-base-content/50 py-2">{{ t('pn.noExecutors') }}</p>
          <div v-else class="grid sm:grid-cols-2 gap-2">
            <label
              v-for="ex in executors" :key="ex.name"
              class="rounded border p-3 flex items-start gap-2"
              :class="[
                ex.available ? 'cursor-pointer' : 'opacity-50 cursor-not-allowed',
                executor === ex.name ? 'border-primary bg-primary/5' : 'border-base-200',
              ]"
            >
              <input v-model="executor" type="radio" class="radio radio-xs radio-primary mt-1" :value="ex.name" :disabled="!ex.available" />
              <div class="min-w-0">
                <div class="text-sm font-medium">{{ ex.name }}</div>
                <div v-if="!ex.available" class="text-xs text-error">{{ t('pn.unavailable', { reason: ex.reason || t('pn.unknownReason') }) }}</div>
                <div v-else class="text-xs text-base-content/50">{{ t('pn.available') }}</div>
              </div>
            </label>
          </div>
        </fieldset>
      </div>
    </div>

    <!-- (4) Confirm -->
    <div v-else-if="step === 4" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-3">
        <h4 class="font-semibold">{{ t('pn.summaryTitle') }}</h4>
        <table class="table table-zebra table-sm">
          <tbody>
            <tr><td class="w-32 text-base-content/60">Feature</td><td class="text-sm"><span class="font-mono">{{ feature?.key }}</span> {{ feature?.title }}</td></tr>
            <tr v-if="selectedShard"><td class="text-base-content/60">{{ t('pn.shardRow') }}</td><td class="text-sm">{{ selectedShard.repo_name }} · {{ selectedShard.title }}<span class="badge badge-xs badge-ghost ml-2 font-mono">{{ selectedShard.key }}</span></td></tr>
            <tr><td class="text-base-content/60">{{ t('pn.specVer') }}</td><td class="text-sm font-mono">{{ selSpecVer ? `v${selSpecVer}` : t('pn.autoLatestFrozen') }}<span v-if="selSpecVer && selectedSpec && !selectedSpec.frozen" class="badge badge-xs badge-warning ml-2">{{ t('pn.notFrozen') }}</span></td></tr>
            <tr><td class="text-base-content/60">{{ t('pn.repoBranchRow') }}</td><td class="text-sm">{{ selectedRepo?.name }} · {{ baseBranch }}</td></tr>
            <tr><td class="text-base-content/60">{{ t('pn.executorRow') }}</td><td class="text-sm">{{ executor }}</td></tr>
          </tbody>
        </table>
        <p class="text-xs text-base-content/50">{{ t('pn.dispatchNote') }}</p>
        <div class="card-actions justify-end">
          <button class="btn btn-primary btn-sm" :disabled="!!dispatchBlock" :title="dispatchBlock" @click="openConfirm">{{ t('pn.confirmDispatch') }}</button>
        </div>
      </div>
    </div>

    <!-- Bottom navigation -->
    <div class="flex items-center gap-2 mt-4">
      <button class="btn btn-sm btn-ghost" @click="router.back()">{{ t('common.cancel') }}</button>
      <div class="ml-auto flex gap-2">
        <button v-if="step > 1" class="btn btn-sm" @click="step--">{{ t('pn.prev') }}</button>
        <button v-if="step < 4" class="btn btn-primary btn-sm" :disabled="!canNext" :title="nextHint" @click="next">{{ t('pn.next') }}</button>
      </div>
    </div>

    <!-- Dispatch confirmation modal (AppModal, E2/P2-1) -->
    <AppModal :open="confirmDlg" :title="t('pn.confirmTitle')" @close="confirmDlg = false">
      <table class="table table-zebra table-sm">
        <tbody>
          <tr><td class="w-28 text-base-content/60">Feature</td><td class="text-sm"><span class="font-mono">{{ feature?.key }}</span> {{ feature?.title }}</td></tr>
          <tr v-if="selectedShard"><td class="text-base-content/60">{{ t('pn.shardRow') }}</td><td class="text-sm">{{ selectedShard.repo_name }} · {{ selectedShard.title }}<span class="badge badge-xs badge-ghost ml-2 font-mono">{{ selectedShard.key }}</span></td></tr>
          <tr><td class="text-base-content/60">{{ t('pn.specVer') }}</td><td class="text-sm font-mono">{{ selSpecVer ? `v${selSpecVer}` : t('pn.autoLatestFrozen') }}<span v-if="selSpecVer && selectedSpec && !selectedSpec.frozen" class="badge badge-xs badge-warning ml-2">{{ t('pn.notFrozen') }}</span></td></tr>
          <tr><td class="text-base-content/60">{{ t('pn.repoBranchRow') }}</td><td class="text-sm">{{ selectedRepo?.name }} · {{ baseBranch }}</td></tr>
          <tr><td class="text-base-content/60">{{ t('pn.executorRow') }}</td><td class="text-sm">{{ executor }}</td></tr>
        </tbody>
      </table>
      <p class="text-xs text-base-content/50 mt-3">{{ t('pn.dispatchNote') }}</p>
      <!-- 409 (e.g. a pipeline already running for the repo) shown inline, modal stays open -->
      <div v-if="submitErr" role="alert" class="alert alert-error text-sm mt-3 py-2">
        <span>{{ submitErr }}</span>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="creating" @click="confirmDlg = false">{{ t('common.cancel') }}</button>
        <DeniedButton
          class="btn btn-primary"
          :denied="!canCreate"
          :denied-reason="deniedText"
          :disabled="creating || !!dispatchBlock"
          :title="!canCreate ? deniedText : dispatchBlock"
          @click="submit"
        >
          <span v-if="creating" class="loading loading-spinner loading-sm"></span>{{ t('pn.confirmDispatch') }}
        </DeniedButton>
      </div>
    </AppModal>

    <!-- Step-2 repo picker (scale-readiness D4/T6): single mode; confirm passes the picked
         id (cancel closes without touching repoId — one-way modelValue, no draft needed).
         The wizard's own /repos prefetch (legacy bare array) keeps feeding the summary /
         default-branch metadata; the picker fetches its searchable list server-side. -->
    <RepoPicker
      :open="repoPickerOpen"
      mode="single"
      :model-value="repoId ?? 0"
      :projects="project.projects"
      :title="t('pn.repoLegend')"
      @confirm="onRepoConfirm"
      @close="repoPickerOpen = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { createPipeline, executors as fetchExecutors } from '../api/pipelines'
import { toast, confirmDialog } from '../ui/feedback'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import RepoPicker from '../ui/RepoPicker.vue'
import { useForm } from '../ui/useForm'
import { featureStateName, rbacDeniedText } from '../ui/labels'
import { groupSpecVersions, specGroupLabel, type SpecGroup, type SpecVerRow } from '../ui/specGroups'
import { projectKeyOf } from '../ui/entityKeys'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'

interface FeatureRow { id: number; key?: string; project_id?: number; title: string; state: string }
interface SysReqRow { id: number; key?: string; repo_id: number; repo_name: string; title: string; requirement_id?: number }
interface RepoRow { id: number; name: string; default_branch: string; description?: string }
interface ExecutorRow { name: string; available: boolean; reason: string }

const auth = useAuth()
// The backend requires entity:write to create a pipeline
const canCreate = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])
// Project facet source for the step-2 picker (final review I3): the useProject option-
// list store — the same cached singleton the sidebar switcher loads, so entering the
// wizard deep (or first) still resolves the facet without a page-specific /projects fetch.
const project = useProject()

const route = useRoute()
const router = useRouter()
const { t } = useI18n()

// Step labels resolve per locale (computed, so a live language switch re-renders the steps bar)
const stepNames = computed(() => [t('pn.stepSpec'), t('pn.stepRepo'), t('pn.stepRunner'), t('pn.stepConfirm')])
const step = ref(1)

// Selection state
const featureId = ref<number | null>(null)
// §9.4 g: the spec selection is encoded `${srId}:${version|''}` — srId>0 = shard reference; version
// empty = latest frozen automatically (spec_version may be omitted); srId=0 = legacy full (version required).
const specPick = ref('')
const repoId = ref<number | null>(null)
const executor = ref('')

// Data
const features = ref<FeatureRow[]>([])
const feature = ref<FeatureRow | null>(null)
const specVersions = ref<SpecVerRow[]>([])
const sysreqs = ref<SysReqRow[]>([])
const artifacts = ref<any>({})
const repos = ref<RepoRow[]>([])
const executors = ref<ExecutorRow[]>([])

// E2: features fetch failure → inline ErrorState in step 1 (retry refetches only features)
const loadingFeatures = ref(false)
const featuresError = ref('')

// E2/A3: baseline-branch field-level validation (nextHint stays as the flow gate)
// msg carries a t-key (Repos url-rule precedent): the template renders t(errors.baseBranch), keeping the message locale-reactive
const { form: branchForm, errors: branchErrors, run: runBranch } = useForm(
  { baseBranch: [{ type: 'required', msg: 'pn.errBranch' }] },
  { baseBranch: '' },
)
const baseBranch = computed({
  get: () => branchForm.baseBranch,
  set: (v: string) => (branchForm.baseBranch = v),
})

// Loading / flow state
const loadingSpecs = ref(false)
const loadingRepos = ref(false)
const loadingExecutors = ref(false)
const executorsLoaded = ref(false)
const confirmDlg = ref(false)
const creating = ref(false)
// Submit conflict (409, e.g. "a pipeline is already running for this repo"): shown inline in the modal, not closed.
const submitErr = ref('')

// Feature status gate: only planned (first run) / implementing (rerun) can dispatch.
const canDispatch = computed(() => !!feature.value && ['planned', 'implementing'].includes(feature.value.state))
// §9.4: flat spec versions grouped by system-requirement shard; when the feature has shards, the legacy full group is not a
// dispatch baseline (srId=0 gets auto-resolved by the backend per repo into a shard; picking a legacy version is meaningless).
const specGroups = computed<SpecGroup[]>(() => groupSpecVersions(specVersions.value))
const featureSharded = computed(() => sysreqs.value.length > 0)
const wizardSpecGroups = computed(() =>
  featureSharded.value ? specGroups.value.filter((g) => g.srId > 0) : specGroups.value,
)
const selSpecSR = computed(() => Number(specPick.value.split(':')[0]) || 0)
const selSpecVer = computed(() => {
  const p = specPick.value.split(':')
  return p.length > 1 && p[1] !== '' ? Number(p[1]) : null
})
const selectedGroup = computed(() => wizardSpecGroups.value.find((g) => g.srId === selSpecSR.value) || null)
const selectedSpec = computed(() =>
  selSpecVer.value == null
    ? null
    : (selectedGroup.value?.versions || []).find((v) => v.version === selSpecVer.value) || null,
)
const selectedShard = computed(() => sysreqs.value.find((s) => s.id === selSpecSR.value) || null)
const selectedRepo = computed(() => repos.value.find((r) => r.id === repoId.value) || null)
// plan pre-check: a missing backend LatestPlan would 400 outright; the frontend gates early (same fields as the FeatureDetail plan tab).
const hasPlan = computed(() => !!artifacts.value?.plan)
// System-requirement shards under the selected repo (§9.4 g: repo consistency check and unique-shard auto-resolution)
const repoShards = computed(() => (repoId.value ? sysreqs.value.filter((s) => s.repo_id === repoId.value) : []))
// Final submission gate: feature status / spec frozen / plan exists (all three strictly validated by the backend);
// any miss disables step 4 and the confirm modal's "confirm dispatch" + a title explaining why.
// Shard auto version (spec_version omitted) → backend takes the latest frozen: that shard must have at least one frozen version.
const dispatchBlock = computed(() => {
  if (!canDispatch.value) return t('pn.stateBlocked', { state: feature.value?.state })
  if (!selSpecSR.value && !selSpecVer.value) return t('pn.errSpec')
  if (selSpecSR.value > 0 && selSpecVer.value == null) {
    if (!selectedGroup.value?.versions.some((v) => v.frozen)) return t('pn.errShardNoFrozen')
  } else if (!selectedSpec.value?.frozen) {
    return t('pn.errSpecNotFrozen')
  }
  if (!hasPlan.value) return t('pn.errNoPlan')
  return undefined
})

// Each step's "next" readiness condition; unready disables the button + a title explaining why.
const canNext = computed(() => !nextHint.value)
const nextHint = computed(() => {
  if (step.value === 1) {
    if (!featureId.value) return t('pn.errFeature')
    if (!specPick.value) return t('pn.errSpec')
    if (!canDispatch.value) return t('pn.stateBlocked', { state: feature.value?.state })
  } else if (step.value === 2) {
    if (!repoId.value) return t('pn.errRepo')
    if (!baseBranch.value) return t('pn.errBranch')
    // §9.4 g: repo × shard consistency (same basis as backend resolvePipelineSystemRequirement)
    if (featureSharded.value) {
      const shards = repoShards.value
      if (!shards.length) return t('pn.errNoShard')
      if (!shards.some((s) => s.id === selSpecSR.value)) {
        return shards.length > 1 ? t('pn.errMultiShards') : t('pn.errShardMismatch')
      }
    }
  } else if (step.value === 3 && !executor.value) {
    return t('pn.errExecutor')
  }
  return undefined
})

// Selecting a repo auto-resolves a unique shard: the spec selection switches to it (empty version = latest frozen automatically;
// not overridden if the user explicitly picked a concrete version of that shard). Multiple shards require a manual pick back in step 1.
watch(repoShards, (list) => {
  if (!featureSharded.value || !repoId.value || list.length !== 1) return
  const only = list[0]
  if (selSpecSR.value === only.id) return
  const frozen = specGroups.value.find((g) => g.srId === only.id)?.versions.find((v) => v.frozen)
  specPick.value = `${only.id}:${frozen ? frozen.version : ''}`
})

const snippet = (s: string) => (s || '').slice(0, 100).replace(/\s+/g, ' ')

// SR-key display through the loaded sysreq rows; SR<id> only when the row is gone (a padded
// id would fabricate a key that may not match the issued one)
const sysreqKeyOf = (srId: number) => sysreqs.value.find((s) => s.id === srId)?.key || `SR${srId}`

async function next() {
  if (!canNext.value) return
  // Unfrozen versions can be selected, but leaving step 1 needs a second confirmation (final submission stays gated; only for previewing later steps).
  if (step.value === 1) {
    const cur = selectedSpec.value
    if (cur && !cur.frozen) {
      const go = await confirmDialog(t('pn.unfrozenText', { version: cur.version }), t('pn.unfrozenTitle'))
      if (!go) return
    }
  }
  // step2: branch field-level validation (nextHint stays the flow gate; visible errors added here)
  if (step.value === 2) {
    const ok = await runBranch(async () => {})
    if (!ok) return
  }
  step.value++
  if (step.value === 3) loadExecutors()
}

function onRepoPick(r: RepoRow) {
  // The branch defaults to the selected repo's default branch (input re-validates errored fields; clears once fixed).
  baseBranch.value = r.default_branch || 'main'
}

// Step-2 RepoPicker confirm (single mode): the picker passes the picked id; the row's
// metadata (default branch) comes from the wizard's own prefetched repos. Cancel never
// lands here — repoId keeps the previously confirmed pick (cancel-revert by construction).
const repoPickerOpen = ref(false)
function onRepoConfirm(value: number[] | number) {
  const id = typeof value === 'number' ? value : Number(value[0]) || 0
  repoId.value = id || null
  const r = repos.value.find((x) => x.id === id)
  if (r) onRepoPick(r)
  repoPickerOpen.value = false
}

async function loadExecutors() {
  if (executorsLoaded.value || loadingExecutors.value) return
  loadingExecutors.value = true
  try {
    const { data } = await fetchExecutors()
    executors.value = data || []
    executorsLoaded.value = true
  } catch { /* the interceptor already toasted */ }
  finally { loadingExecutors.value = false }
}

// Opening the confirm modal: clear the previous submit-conflict notice.
function openConfirm() {
  submitErr.value = ''
  confirmDlg.value = true
}

async function submit() {
  if (creating.value || dispatchBlock.value || !canCreate.value) return
  creating.value = true
  try {
    // §9.4 g: a shard reference carries system_requirement_id; spec_version may be omitted (the backend takes the
    // shard's latest frozen version); the legacy full path requires spec_version.
    const body: { feature_id: number; repo_id: number; base_branch: string; executor: string; spec_version?: number; system_requirement_id?: number } = {
      feature_id: featureId.value!,
      repo_id: repoId.value!,
      base_branch: baseBranch.value,
      executor: executor.value,
    }
    if (selSpecSR.value > 0) {
      body.system_requirement_id = selSpecSR.value
      if (selSpecVer.value) body.spec_version = selSpecVer.value
    } else {
      body.spec_version = selSpecVer.value!
    }
    const { data } = await createPipeline(body)
    toast(t('pn.createdToast', { key: data.key }), 'success')
    submitErr.value = ''
    confirmDlg.value = false
    // Nested key route: pkey from the wizard's feature project (option store first, cached
    // bridge as fallback), fkey/plkey straight off the loaded rows.
    const fProjectId = feature.value?.project_id
    const pkey = fProjectId
      ? project.projects.find((p) => p.id === fProjectId)?.key || (await projectKeyOf(fProjectId))
      : undefined
    if (pkey) router.push(`/projects/${pkey}/pipelines/${data.key}`)
    else router.back()
  } catch (e) {
    // 409 conflicts (e.g. a pipeline already running for the repo) show inline in the modal, which stays
    // open for re-picking/retrying; other errors are toasted uniformly by the http interceptor.
    if (e?.response?.status === 409) submitErr.value = errMsg(e)
  } finally {
    creating.value = false
  }
}

// Switching feature: refetch details + spec versions + system requirements + artifacts (plan pre-check; also prefetch
// the repo list), clearing downstream selections. A system-requirements fetch failure is treated as empty (degraded to legacy full selection).
watch(featureId, async (id) => {
  feature.value = null
  specVersions.value = []
  sysreqs.value = []
  specPick.value = ''
  repoId.value = null
  baseBranch.value = ''
  artifacts.value = {}
  if (!id) return
  loadingSpecs.value = true
  const needRepos = !repos.value.length
  if (needRepos) loadingRepos.value = true
  try {
    const [f, sp, rs, art, srq] = await Promise.all([
      api.get(`/features/${id}`),
      api.get(`/features/${id}/specs`),
      needRepos ? api.get('/repos', { _skipProject: true }) : Promise.resolve({ data: repos.value }),
      api.get(`/features/${id}/artifacts`),
      api.get(`/features/${id}/system-requirements`, { _silent: true }).catch(() => ({ data: [] as SysReqRow[] })),
    ])
    feature.value = f.data
    specVersions.value = sp.data || []
    sysreqs.value = srq.data || []
    if (needRepos) repos.value = rs.data || []
    artifacts.value = art.data || {}
    // Default selection: sharded feature → first shard group (frozen version if any, otherwise empty=auto);
    // legacy feature → newest frozen version, falling to the newest version if none frozen (badge warning + second confirmation).
    specPick.value = defaultSpecPick()
  } catch { /* the interceptor already toasted */ }
  finally {
    loadingSpecs.value = false
    loadingRepos.value = false
  }
})

// Default spec selection (encoded `${srId}:${version|''}`, see the specPick comment)
function defaultSpecPick(): string {
  const groups = wizardSpecGroups.value
  if (!groups.length) return ''
  const target = groups.find((g) => g.srId > 0) || groups[0]
  const frozen = target.versions.find((v) => v.frozen)
  if (target.srId > 0) return `${target.srId}:${frozen ? frozen.version : ''}`
  return `${target.srId}:${frozen?.version ?? target.versions[0]?.version ?? ''}`
}

onMounted(async () => {
  project.ensureLoaded() // picker facet options (cached store; failures degrade to no facet)
  const q = route.query.feature
  const qkey = (Array.isArray(q) ? q[0] : q) || ''
  await loadFeatures()
  // Entry query: /pipelines/new?feature=<feature KEY> — matched against the loaded feature
  // rows' keys; after preselecting it can still be changed in step 1.
  if (qkey) featureId.value = features.value.find((f) => f.key === qkey)?.id ?? null
})

// E2: features fetched independently (failure shows step 1's inline ErrorState, retryable on its own)
async function loadFeatures() {
  loadingFeatures.value = true
  featuresError.value = ''
  try {
    const { data } = await api.get('/features', { _silent: true, _skipProject: true })
    features.value = data || []
  } catch (e) {
    featuresError.value = errMsg(e)
  } finally {
    loadingFeatures.value = false
  }
}
</script>
