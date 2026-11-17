<script setup lang="ts">
// Feature header card (batch3 task E step 10): the link-chain chips (project /
// sprint jump + iteration re-attach), the microservice declaration area
// (feature_repos declarations ∪ requirement_repos inference), the description
// panel, the impact surface and the action bar (start workflow / dispatch /
// upload PRD / status advancement) moved in verbatim from the shell. Injects
// the FeatureDetailKey ctx (feature/runs/artifacts/sprints/sprintPick,
// featureRepoIds/derivedRepos/repoNameOf, permissions, load()); the start
// button emits upward — the run launch belongs to the workflow layer
// (useWorkflowRuns, step 11), so the shell wires the handler. PrdModal /
// ImpactModal / DeclareModal children live here with their open states.
import { computed, inject, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import { updateFeature, advanceFeature } from '../../api/features'
import { toast, confirmDialog } from '../../ui/feedback'
import { jumpEntity } from '../../ui/jump'
import {
  featureStateName, featureStateBadgeClass, repoSourceName,
} from '../../ui/labels'
import DeniedButton from '../../ui/DeniedButton.vue'
import { FeatureDetailKey } from './useFeatureDetail'
import PrdModal from './modals/PrdModal.vue'
import ImpactModal from './modals/ImpactModal.vue'
import DeclareModal from './modals/DeclareModal.vue'
import PrdDocsCard from './PrdDocsCard.vue'

const emit = defineEmits<{ 'start-run': [] }>()
const router = useRouter()
const { t } = useI18n()
const {
  fid, feature, runs, artifacts, sprints, sprintPick,
  canWrite, deniedText, allRepos, featureRepoIds, derivedRepos, repoNameOf, load,
} = inject(FeatureDetailKey)!

// ---------- Status advancement (two-step): pick the target in the select first, button copy follows, then click and confirm via danger ----------
const advanceTo = ref('')
const advancing = ref(false)
const allStates = ['draft', 'specified', 'planned', 'in_test', 'accepted', 'released', 'archived']
const nextStates = computed(() => {
  if (!feature.value) return []
  return allStates.slice(allStates.indexOf(feature.value.state) + 1)
})
// No canWrite guards on advance/openDeclare: their only entries are the DeniedButtons
// below, which intercept a denied click with an explaining toast (disabled-semantics matrix).
// changeSprint keeps its guard — its entry is the sprint select (a native state disable).
async function advance() {
  const to = advanceTo.value
  if (!to) return
  const cur = feature.value?.state
  const ok = await confirmDialog(
    t('fd.advanceConfirmBody', { from: featureStateName(cur), to: featureStateName(to) }),
    t('fd.advanceConfirmTitle'),
    { tone: 'danger', confirmText: t('fd.advanceConfirmBtn') },
  )
  if (!ok) return
  advancing.value = true
  try {
    await advanceFeature(fid.value, to)
    advanceTo.value = ''
    toast(t('fd.advancedToast', { state: featureStateName(to) }), 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { advancing.value = false }
}

// ---------- Link chain: project/sprint chips + iteration re-attach (§4.5) ----------
// Iteration re-attach: PUT /features/:id is a full update (project_id/title/description/iteration_id),
// so the complete feature body must be sent to keep other fields from being zeroed. Reuses the confirm pattern (reversible action + consequence note).
async function changeSprint() {
  if (!canWrite.value) return
  const to = sprintPick.value
  // row lookup first (name, then key); the i18n label covers the "no sprint" option
  const row = sprints.value.find((s) => s.id === to)
  const name = to ? row?.name || row?.key || t('fd.sprintNone') : t('fd.sprintNone')
  const ok = await confirmDialog(t('fd.changeSprintConfirm', { title: feature.value?.title, name }), t('fd.reattachSprint'))
  if (!ok) {
    sprintPick.value = feature.value?.iteration_id || 0
    return
  }
  try {
    await updateFeature(fid.value, { ...feature.value, iteration_id: to })
    toast(t('fd.sprintUpdatedToast'), 'success')
    load()
  } catch (e) {
    toast(errMsg(e), 'error')
    sprintPick.value = feature.value?.iteration_id || 0
  }
}

// ---------- Microservice declaration area (§9.2): declarations ∪ inference union display ----------
const derivedRepoIds = computed(() => new Set(derivedRepos.value.keys()))

// Union: PRD-level declarations (feature_repos) first, then the remainder from entry inference; sorted by name for stable display
const microRepos = computed(() => {
  const declared = new Set(featureRepoIds.value)
  const out: { repo_id: number; repo_name: string; declared: boolean; derived: boolean }[] = []
  for (const id of declared) {
    out.push({ repo_id: id, repo_name: repoNameOf(id), declared: true, derived: derivedRepoIds.value.has(id) })
  }
  for (const id of derivedRepoIds.value) {
    if (!declared.has(id)) out.push({ repo_id: id, repo_name: repoNameOf(id), declared: false, derived: true })
  }
  return out.sort((a, b) => a.repo_name.localeCompare(b.repo_name))
})

const declareDlg = ref(false)
function openDeclare() {
  declareDlg.value = true
}

// ---------- PRD upload + impact surface (modals own their fetch/form state) ----------
const prdDlg = ref(false)
// fresh upload lands in the docs card without a full page reload (load() still refreshes the header)
const prdDocs = ref<InstanceType<typeof PrdDocsCard>>()
function onPrdSaved() {
  load()
  prdDocs.value?.reload?.()
}
const impactDlg = ref(false)
const impactRow = ref<{ type: string; id: number } | null>(null)
function showImpact(type: string, id: number) {
  impactRow.value = { type, id }
  impactDlg.value = true
}
</script>

<template>
  <div class="card bg-base-100 shadow-sm">
    <div class="card-body p-5">
      <div class="flex items-center gap-2 flex-wrap">
        <h3 class="text-lg font-bold"><span class="badge badge-ghost badge-sm font-mono align-middle">{{ feature.key }}</span> {{ feature.title }}</h3>
        <span class="badge" :class="featureStateBadgeClass(feature.state)">{{ featureStateName(feature.state) }}</span>
        <!-- Link-chain chips (§4.5/§9.6-4): project / sprint can jump via jump.ts -->
        <button
          class="badge badge-ghost badge-sm hover:badge-primary"
          :title="t('fd.viewProject')"
          @click="jumpEntity(router, 'project', feature.project_id, feature.project_name)"
        >{{ feature.project_name }}</button>
        <button
          v-if="feature.sprint_name"
          class="badge badge-ghost badge-sm hover:badge-primary"
          :title="t('fd.viewSprint')"
          @click="jumpEntity(router, 'sprint', feature.iteration_id, feature.sprint_name)"
        >{{ feature.sprint_name }}</button>
        <span v-else class="badge badge-ghost badge-sm text-base-content/40">{{ t('fd.noSprint') }}</span>
        <!-- Sprint re-attach (§4.5 gap closed): PUT /features/:id updates iteration_id -->
        <select
          v-model="sprintPick"
          class="select select-bordered select-xs w-36"
          :disabled="!canWrite"
          :title="canWrite ? t('fd.reattachSprint') : deniedText"
          :aria-label="t('fd.reattachSprint')"
          @change="changeSprint"
        >
          <option :value="0">{{ t('fd.sprintNone') }}</option>
          <option v-for="sp in sprints" :key="sp.id" :value="sp.id">{{ sp.name }}</option>
        </select>
        <button class="btn btn-xs btn-ghost ml-auto" @click="showImpact('feature', feature.id)">{{ t('fd.impact') }}</button>
      </div>
      <pre class="whitespace-pre-wrap text-sm bg-base-200 rounded p-3 mt-2 max-h-64 overflow-auto">{{ feature.description }}</pre>

      <!-- Microservice declaration area (§9.2): PRD-level feature_repos declarations ∪ entry-level requirement_repos inference -->
      <div class="flex items-start gap-2 mt-3 flex-wrap">
        <span class="text-xs text-base-content/50 mt-1.5 shrink-0" :title="t('fd.microTitle')">{{ t('fd.microservice') }}</span>
        <div class="flex flex-wrap gap-1.5 items-center">
          <span v-for="m in microRepos" :key="m.repo_id" class="flex items-center gap-1">
            <button
              class="badge badge-outline badge-sm hover:badge-primary"
              :title="t('fd.viewRepo', { name: m.repo_name })"
              @click="jumpEntity(router, 'repo', m.repo_id, m.repo_name)"
            >{{ m.repo_name }}</button>
            <span v-if="m.declared && m.derived" class="text-[10px] text-base-content/40">{{ repoSourceName('declared') }}+{{ repoSourceName('derived') }}</span>
            <span v-else class="text-[10px] text-base-content/40">{{ repoSourceName(m.declared ? 'declared' : 'derived') }}</span>
          </span>
          <span v-if="!microRepos.length" class="text-xs text-base-content/40 py-1">{{ t('fd.microEmpty') }}</span>
          <DeniedButton
            class="btn btn-xs btn-ghost"
            :denied="!canWrite"
            :denied-reason="deniedText"
            :title="canWrite ? t('fd.declareBtnTitle') : deniedText"
            @click="openDeclare"
          >{{ t('fd.declare') }}</DeniedButton>
        </div>
      </div>
      <div class="flex items-center gap-2 mt-3 flex-wrap">
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          :disabled="runs.some((r: any) => r.status === 'running' || r.status === 'waiting_gate')"
          @click="emit('start-run')"
        >{{ t('fd.startWorkflow') }}</DeniedButton>
        <button class="btn btn-primary btn-sm" :disabled="!artifacts.spec_frozen" :title="!artifacts.spec_frozen ? t('fd.specNotFrozen') : undefined" @click="router.push('/pipelines/new?feature=' + feature.key)">{{ t('fd.dispatch') }}</button>
        <DeniedButton class="btn btn-sm" :denied="!canWrite" :denied-reason="deniedText" @click="prdDlg = true">{{ t('fd.uploadPrd') }}</DeniedButton>
        <!-- Status advancement (two-step): pick the target in the select first, button copy follows, then click and confirm via danger -->
        <select v-model="advanceTo" class="select select-bordered select-sm w-44">
          <option value="">{{ t('fd.advancePlaceholder') }}</option>
          <option v-for="s in nextStates" :key="s" :value="s">{{ featureStateName(s) }}</option>
        </select>
        <DeniedButton class="btn btn-sm" :denied="!canWrite" :denied-reason="deniedText" :disabled="!advanceTo || advancing" @click="advance">
          <span v-if="advancing" class="loading loading-spinner loading-sm"></span>
          {{ advanceTo ? t('fd.advanceTo', { state: featureStateName(advanceTo) }) : t('fd.advance') }}
        </DeniedButton>
      </div>
    </div>
  </div>

  <!-- PRD documents (PRD multiformat spec §8): uploaded originals — status/transcription
       progress, preview, download, delete. Rides right under the header card (the upload
       button's home turf); renders nothing while the feature has no documents. saved on the
       upload modal also wakes this card so a fresh document shows up immediately. -->
  <PrdDocsCard ref="prdDocs" :feature-id="fid" />

  <!-- Upload PRD: useLongTask lives inside the modal (step 10); saved reloads the page -->
  <PrdModal :open="prdDlg" :feature-id="fid" @close="prdDlg = false" @saved="onPrdSaved" />

  <!-- Impact surface: the modal fetches on open (row = { type, id }); jumps go through jumpEntity -->
  <ImpactModal :open="impactDlg" :row="impactRow" @close="impactDlg = false" />

  <!-- Microservice declarations: checkbox drafts start from the PRD-level declarations -->
  <DeclareModal
    :open="declareDlg"
    :feature-id="fid"
    :all-repos="allRepos"
    :selected="featureRepoIds"
    :derived-ids="[...derivedRepoIds]"
    @close="declareDlg = false"
    @saved="load"
  />
</template>
