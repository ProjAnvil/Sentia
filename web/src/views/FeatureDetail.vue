<template>
  <div>
    <!-- Four-state contract: skeleton / error (retry + go back) / not found (go back) / content -->
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('fd.loadFailed')">
      <button class="btn btn-sm btn-outline" @click="load">{{ t('sysreq.retry') }}</button>
      <button class="btn btn-sm" @click="router.push('/features')">{{ t('fd.backToList') }}</button>
    </ErrorState>
    <NotFoundState
      v-else-if="notFound"
      :title="t('fd.notFoundTitle')"
      :desc="t('fd.notFoundDesc')"
      :back-to="{ text: t('fd.backToList'), to: '/features' }"
    />

    <template v-else>
      <div class="breadcrumbs breadcrumbs-text-sm mb-3">
        <ul>
          <li><router-link to="/features">{{ t('menu.features') }}</router-link></li>
          <li class="opacity-60" aria-current="page"><span class="badge badge-ghost badge-sm font-mono">{{ feature.key }}</span> {{ feature.title }}</li>
        </ul>
      </div>
      <!-- Header card (batch3 task E step 10): link chain / microservice declaration /
           action bar (advance + sprint re-attach) live in FeatureHeaderCard.vue
           (inject-based); the PRD / impact / declare modals ride it. The start
           button emits upward — run launch belongs to the workflow layer. -->
      <FeatureHeaderCard @start-run="wf.start" />

      <div ref="workflowCard" class="grid xl:grid-cols-5 gap-4 mt-4">
        <!-- Workflow card (batch3 task E step 11): runs menu + node stepper live in
             WorkflowCard.vue (dual inject: page ctx + workflow layer); the ?run=
             deep-link scroll target is this grid wrapper (ref stays shell-level). -->
        <WorkflowCard />

        <!-- Requirements + artifacts -->
        <div class="xl:col-span-2 space-y-4">
          <!-- Requirements card (batch3 task E step 10 decision: stays in the shell —
               appendix labels it medium-coupled; after ReqModal/ReposModal extraction
               the residual block is a read-mostly table plus three thin open/delete
               handlers sharing allRepos/load with the shell wiring (the row buttons are
               DeniedButtons, so no permission guards ride the handlers), so a separate
               RequirementsCard would add an inject component + spec with no behavior
               gain). -->
          <div class="card bg-base-100 shadow-sm">
            <div class="card-body p-5">
              <h4 class="font-semibold mb-2">{{ t('fd.reqTitle') }}</h4>
              <table class="table table-zebra table-sm">
                <thead><tr><th>{{ t('fd.colTitle') }}</th><th>{{ t('fd.colAmbiguity') }}</th><th>{{ t('fd.colAttach') }}</th><th class="w-20">{{ t('fd.colCases') }}</th><th class="w-24"></th></tr></thead>
                <tbody>
                  <tr v-for="r in requirements" :key="r.id">
                    <td class="text-xs">{{ r.title }}</td>
                    <td class="text-warning text-xs max-w-20 truncate" :title="r.ambiguity">{{ r.ambiguity }}</td>
                    <td>
                      <span v-for="rr in r.repos || []" :key="rr.repo_id" class="badge badge-xs badge-outline mr-1">{{ rr.repo_name }}</span>
                    </td>
                    <td>{{ r.case_count }}</td>
                    <td class="whitespace-nowrap text-right">
                      <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" :title="canWrite ? t('fd.attachHint') : deniedText" @click="editRepos(r)">{{ t('fd.attach') }}</DeniedButton>
                      <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" @click="editReq(r)">{{ t('fd.edit') }}</DeniedButton>
                      <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="delReq(r)">{{ t('fd.del') }}</DeniedButton>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div class="card bg-base-100 shadow-sm">
            <div class="card-body p-5">
              <div class="flex items-center gap-2 mb-2 flex-wrap">
                <!-- B1: tabs role=tablist + arrow-key switching; UIUX-J mobile: overflow scrolls inside this box -->
                <div class="overflow-x-auto">
                  <div ref="tablistEl" role="tablist" class="tabs tabs-bordered" @keydown="onTablistKeydown">
                    <button
                      v-for="tb in tabs"
                      :key="tb.key"
                      role="tab"
                      class="tab"
                      :aria-selected="tab === tb.key"
                      :class="{ 'tab-active': tab === tb.key }"
                      @click="tab = tb.key"
                    >{{ tabLabel(tb) }}</button>
                  </div>
                </div>
                <div class="ml-auto flex items-center gap-1 flex-wrap">
                  <template v-if="tab === 'spec'">
                    <!-- §9.4/§9.8: the backend returns specs flat; the frontend groups them by system-requirement shard -->
                    <select
                      v-if="specGroups.length > 1"
                      v-model.number="specGroupSR"
                      class="select select-bordered select-xs w-52"
                      :title="t('fd.specGroupTitle')"
                      :aria-label="t('fd.specGroupAria')"
                      @change="onSpecGroupChange"
                    >
                      <option v-for="g in specGroups" :key="g.srId" :value="g.srId" :title="g.srId > 0 ? srKeyOf(g.srId) : undefined">{{ specGroupLabel(g) }}</option>
                    </select>
                    <select v-if="groupVersions.length > 1" v-model.number="specViewVer" class="select select-bordered select-xs w-28" @change="viewSpecVersion">
                      <option v-for="v in groupVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.frozen ? t('fd.frozenOpt') : '' }}</option>
                    </select>
                    <!-- A2: version-compare toggle (shown only with ≥2 versions in a group) -->
                    <button v-if="groupVersions.length > 1" class="btn btn-xs" :class="compareMode ? 'btn-primary' : ''" @click="toggleCompare">{{ compareMode ? t('fd.exitCompare') : t('fd.compare') }}</button>
                    <span v-if="legacyReadonly" class="text-xs text-base-content/40" :title="t('fd.legacyReadonlyTitle')">{{ t('fd.legacyReadonly') }}</span>
                    <button v-if="!compareMode && !legacyReadonly" class="btn btn-xs" @click="editSpec">{{ editingSpec ? t('common.cancel') : t('fd.edit') }}</button>
                    <button v-if="!compareMode && !legacyReadonly && editingSpec" class="btn btn-xs btn-primary" @click="saveSpec">{{ t('fd.saveNewVersion') }}</button>
                  </template>
                  <!-- System requirements tab toolbar (§9.3): default split + create -->
                  <template v-if="tab === 'sysreq'">
                    <DeniedButton
                      class="btn btn-xs"
                      :denied="!canWrite"
                      :denied-reason="deniedText"
                      :disabled="generating"
                      :title="canWrite ? t('fd.generateTitle') : deniedText"
                      @click="generateDefaults"
                    ><span v-if="generating" class="loading loading-spinner loading-xs"></span>{{ t('fd.generateDefaults') }}</DeniedButton>
                    <DeniedButton
                      class="btn btn-xs btn-primary"
                      :denied="!canWrite"
                      :denied-reason="deniedText"
                      @click="openSysreq()"
                    >{{ t('fd.sysreqNew') }}</DeniedButton>
                  </template>
                  <template v-if="tab === 'plan'">
                    <!-- §9.4 g: plans shard symmetrically — pick the shard to write when saving a new version (0 = legacy full) -->
                    <select
                      v-if="sysreqs.length"
                      v-model.number="planShardSR"
                      class="select select-bordered select-xs w-52"
                      :title="t('fd.planShardTitle')"
                      :aria-label="t('fd.planShardAria')"
                    >
                      <option :value="0">{{ t('label.shard.legacyGroup') }}{{ t('fd.planLegacyOpt') }}</option>
                      <option v-for="sr in sysreqs" :key="sr.id" :value="sr.id">{{ sr.repo_name }} · {{ sr.title }}</option>
                    </select>
                    <button class="btn btn-xs" @click="editPlan">{{ editingPlan ? t('common.cancel') : t('fd.edit') }}</button>
                    <button v-if="editingPlan" class="btn btn-xs btn-primary" @click="savePlan">{{ t('fd.saveNewVersion') }}</button>
                  </template>
                  <!-- C2: "new test case" on the cases tab header -->
                  <DeniedButton
                    v-if="tab === 'cases'"
                    class="btn btn-xs btn-primary"
                    :denied="!canTestCase"
                    :denied-reason="caseDeniedText"
                    @click="openCaseCreate"
                  >{{ t('tc.create') }}</DeniedButton>
                  <!-- sidebar IA §4: executions tab header — new pipeline preselects this feature (PipelinesNew ?feature=<key>) -->
                  <button
                    v-if="tab === 'exec'"
                    class="btn btn-xs btn-primary"
                    :title="t('fd.execNewTitle', { key: feature.key })"
                    @click="router.push(`/pipelines/new?feature=${feature.key}`)"
                  >{{ t('sysreq.execNew') }}</button>
                </div>
              </div>

              <!-- Spec tab (batch3 task E step 9): compare mode / edit draft / version view
                   + the spec-frozen badge live in tabs/SpecTab.vue (inject-based; it consumes
                   the ctx's specGroupSR/specViewVer/specView — deep-link consumption stays in
                   useFeatureDetail); the toolbar entries above forward through the tab ref. -->
              <!-- Plan tab (batch3 task E step 8): view/edit + the B5 shard badge list
                   live in tabs/PlanTab.vue (inject-based; planShards reads ctx.runs/nodes);
                   the toolbar entries above forward through the tab ref. -->
              <!-- KeepAlive (batch3 task E step 12, E3 regression fix): spec/plan editing
                   drafts survive tab switches again — both tabs are v-if-unmounted siblings
                   without it and every switch dropped the draft. Neither tab polls (the
                   workflow layer owns polling; ExecTab deliberately stays outside this
                   wrapper to keep its mount/unmount polling lifecycle), so caching is safe;
                   deactivated tabs keep their template refs, which the route dirty guard
                   and the beforeunload aggregation below read. -->
              <KeepAlive>
                <SpecTab v-if="tab === 'spec'" ref="specTabRef" />
                <PlanTab v-else-if="tab === 'plan'" ref="planTabRef" />
              </KeepAlive>
              <!-- Exploration tab (batch3 task E step 4): read-only B3 artifact view —
                   inject-based component; the template block moved in verbatim. -->
              <ExplorationTab v-if="tab === 'exploration'" />

              <!-- Acceptance tab (C1/§9.4 f, batch3 task E step 6): the B7 report matrix +
                   inline gate approval live in tabs/AcceptanceTab.vue (inject-based); the
                   template block and the matrix computeds moved in verbatim. -->
              <AcceptanceTab v-else-if="tab === 'acceptance'" />

              <!-- System requirements tab (§9.3, batch3 task E step 7): repo-grouped system-requirement
                   rows + the spec-version chips + the SysreqModal child live in tabs/SysreqTab.vue
                   (inject-based); the toolbar entries above forward through the tab ref. -->
              <SysreqTab v-if="tab === 'sysreq'" ref="sysreqTabRef" />

                <!-- Cases tab (C2, batch3 task E step 4): rows + inline result select +
                     the TestCaseDialog child live in tabs/CasesTab.vue (inject-based);
                     saved → ctx.load(). The toolbar create entry stays here and
                     forwards through the tab ref (mounted exactly when the button shows). -->
                <CasesTab v-if="tab === 'cases'" ref="casesTabRef" />
              <!-- Releases tab (batch3 task E step 5): props-style tab (appendix §4) —
                   rows + the ReleaseModal child + the danger-confirmed archive action
                   live in tabs/ReleasesTab.vue; archiving is a two-way prop (spinner id),
                   reload refetches the page payload. -->
              <ReleasesTab v-if="tab === 'releases'" v-model:archiving="archiving" :releases="artifacts.releases" :can-write="canWrite" :denied-text="deniedText" :can-confirm="canConfirm" :confirm-denied-text="confirmDeniedText" @reload="load" />

              <!-- Delivery archive (knowledge-archive spec §5): self-contained T7 tab (own fetch/state);
                   card open(record) → the T8 detail modal below -->
              <ArchiveTab v-else-if="tab === 'records'" :feature-id="fid" @open="openArchiveRecord" />

              <!-- Executions tab (sidebar IA §4): self-contained step-3 component (own fetch +
                   5s polling; the polling lifecycle rides this v-if mount/unmount, :key=fid
                   remount covers the feature-switch reset). The create entry emits upward —
                   the shell keeps routing to /pipelines/new?feature=<feature key>. -->
              <ExecTab v-if="tab === 'exec'" :key="String(fid)" :feature-id="fid" @open-create="router.push(`/pipelines/new?feature=${feature.key}`)" />
            </div>
          </div>
        </div>
      </div>
    </template>

    <!-- Requirement entry editing + B2 attach adjustment (batch3 task E step 10):
         the two AppModal bodies moved into modals/ReqModal.vue / modals/ReposModal.vue
         (§4 modal contract); the Requirements table below keeps driving them. -->
    <ReqModal :open="reqDlg" :feature-id="fid" :row="reqRow" @close="reqDlg = false" @saved="load" />
    <ReposModal :open="repoDlg" :feature-id="fid" :row="currentReq" :all-repos="allRepos" @close="repoDlg = false" @saved="load" />

    <!-- Delivery-archive record detail (knowledge-archive T8): lazy content, featureId-keyed cache -->
    <ArchiveRecordModal :open="archiveDlg" :feature-id="fid" :record="archiveRecord" @close="archiveDlg = false" />
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { onBeforeRouteLeave, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../api/http'
import { deleteRequirement, listReposForLink } from '../api/features'
import { toast, confirmDialog } from '../ui/feedback'
import { useDirtyConfirm } from '../ui/useDirtyConfirm'
import DeniedButton from '../ui/DeniedButton.vue'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import ArchiveTab from './features/ArchiveTab.vue'
import ArchiveRecordModal from './features/ArchiveRecordModal.vue'
import FeatureHeaderCard from './features/FeatureHeaderCard.vue'
import WorkflowCard from './features/WorkflowCard.vue'
import ReqModal from './features/modals/ReqModal.vue'
import ReposModal from './features/modals/ReposModal.vue'
import ExecTab from './features/tabs/ExecTab.vue'
import ExplorationTab from './features/tabs/ExplorationTab.vue'
import CasesTab from './features/tabs/CasesTab.vue'
import ReleasesTab from './features/tabs/ReleasesTab.vue'
import AcceptanceTab from './features/tabs/AcceptanceTab.vue'
import SysreqTab from './features/tabs/SysreqTab.vue'
import PlanTab from './features/tabs/PlanTab.vue'
import SpecTab from './features/tabs/SpecTab.vue'
import { useFeatureDetail } from './features/useFeatureDetail'
import { useWorkflowRuns } from './features/useWorkflowRuns'
import type { FeatureRecord } from './features/types'
import { specGroupLabel } from '../ui/specGroups'

const router = useRouter()
const { t } = useI18n()
// Shell engine (batch3 task E step 2): page load + applyPage, shared refs, permissions,
// tab registry, spec group view and deep-link consumption live in useFeatureDetail;
// the workflow polling/action layer (step 11) rides on top and provides itself
// downstream (WorkflowCard + AcceptanceTab's B7 fast path) via WorkflowRunsKey.
const ctx = useFeatureDetail()
const {
  fid, feature, requirements, artifacts, sysreqs, allRepos,
  canWrite, canConfirm, canTestCase, deniedText, confirmDeniedText, caseDeniedText,
  loading, error, notFound, load,
  tab, tabs, specGroupSR, specViewVer,
  workflowCard,
  specGroups, groupVersions, legacyReadonly,
} = ctx
const wf = useWorkflowRuns(ctx)
// SR shorthand display (human-key cutover): resolve a spec group's shard id to the system
// requirement's KEY through the loaded sysreq rows; the SR<id> fallback only covers a shard
// whose sysreq row has since been deleted (no key source remains — padded fabrication would
// invent a key that may not match the issued one).
const srKeyOf = (srId: number) => sysreqs.value.find((s: any) => s.id === srId)?.key || `SR${srId}`
// Tab label: legacy tabs keep their zh baseline; the S6 tab carries an i18n key (zh+en dictionaries).
function tabLabel(tb: { key: string; name: string; i18nKey?: string }): string {
  return tb.i18nKey ? t(tb.i18nKey) : tb.name
}

// Spec / plan tab state (batch3 task E steps 8-9): the editing drafts + dirty
// guards, the compare state and the save actions live in tabs/SpecTab.vue /
// tabs/PlanTab.vue (inject-based); the tab-toolbar entries stay here and forward
// through the tab refs (CasesTab openCreate precedent — each tab is mounted
// exactly when its toolbar shows), with editingSpec/editingPlan proxied out for
// button state and planShardSR proxying the shard select's v-model.
const specTabRef = ref<InstanceType<typeof SpecTab>>()
const compareMode = computed(() => specTabRef.value?.compareMode ?? false)
const editingSpec = computed(() => specTabRef.value?.editingSpec ?? false)
function onSpecGroupChange() { specTabRef.value?.onSpecGroupChange() }
function viewSpecVersion() { specTabRef.value?.viewSpecVersion() }
function toggleCompare() { specTabRef.value?.toggleCompare() }
function editSpec() { specTabRef.value?.editSpec() }
function saveSpec() { specTabRef.value?.saveSpec() }
const planTabRef = ref<InstanceType<typeof PlanTab>>()
const planShardSR = computed({
  get: () => planTabRef.value?.planShardSR ?? 0,
  set: (v: number) => { if (planTabRef.value) planTabRef.value.planShardSR = v },
})
const editingPlan = computed(() => planTabRef.value?.editingPlan ?? false)
function editPlan() { planTabRef.value?.editPlan() }
function savePlan() { planTabRef.value?.savePlan() }
// Route-level dirty guard (UIUX-G closeout) + beforeunload (batch3 task E step 12,
// B-segment leftover): both aggregate the KeepAlive-cached editors through the
// ctx's draftDirty registry — template refs go null while a tab is deactivated,
// but its cached draft still needs guarding (pre-split the drafts were shell
// state, so this restores exactly that coverage; same common.discard* copy the
// in-tab guards use, one dialog on leave).
const anyDirty = computed(() => ctx.draftDirty.spec || ctx.draftDirty.plan)
const dirtyGuard = useDirtyConfirm({ isDirty: () => anyDirty.value })
onBeforeRouteLeave(async () => {
  if (!(await dirtyGuard.confirmDiscard())) return false
})
function onBeforeUnload(e: BeforeUnloadEvent) {
  if (!anyDirty.value) return
  e.preventDefault()
  e.returnValue = ''
}
window.addEventListener('beforeunload', onBeforeUnload)
onUnmounted(() => window.removeEventListener('beforeunload', onBeforeUnload))

// Requirement-entry modals (batch3 task E step 10): the AppModal bodies live in
// modals/ReqModal.vue / modals/ReposModal.vue; the shell keeps the open states
// and the lazy allRepos fallback fetch (the ctx cache feeds both dropdowns).
const reqDlg = ref(false)
const reqRow = ref<any>(null)
const repoDlg = ref(false)
const currentReq = ref<any>(null)
// Releases tab (step 5): the archive spinner id — a two-way prop of tabs/ReleasesTab
const archiving = ref<number | null>(null)

// C2: test-case dialog + result select live in tabs/CasesTab.vue (step 4); the
// toolbar create entry forwards through the tab ref (mounted exactly when the button shows).
const casesTabRef = ref<InstanceType<typeof CasesTab>>()

// knowledge-archive T8: delivery-archive record modal (lazy full content + per-record cache;
// Esc/backdrop/close all flip archiveDlg via the modal's close emit)
const archiveDlg = ref(false)
const archiveRecord = ref<FeatureRecord | null>(null)
function openArchiveRecord(r: FeatureRecord) {
  archiveRecord.value = r
  archiveDlg.value = true
}

// Executions tab state (sidebar IA §4) lives in tabs/ExecTab.vue (step 3): self-fetch +
// 5s polling keyed on mount; the shell only routes its openCreate entry.

// System-requirements tab (batch3 task E step 7): rows, the SysreqModal child and the create/edit/
// delete/generate-defaults actions live in tabs/SysreqTab.vue (inject-based). The toolbar entries
// stay here and forward through the tab ref (CasesTab openCreate precedent — mounted exactly when
// the buttons show), with `generating` proxied out for the toolbar spinner.
const sysreqTabRef = ref<InstanceType<typeof SysreqTab>>()
function openSysreq() { sysreqTabRef.value?.openCreate() }
function generateDefaults() { sysreqTabRef.value?.generateDefaults() }
const generating = computed(() => sysreqTabRef.value?.generating ?? false)

const tablistEl = ref<HTMLElement>()

// ---------- B1: tabs arrow-key switching ----------
function onTablistKeydown(e: KeyboardEvent) {
  if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
  e.preventDefault()
  const btns = Array.from(tablistEl.value?.querySelectorAll<HTMLButtonElement>('button[role="tab"]:not([disabled])') || [])
  if (!btns.length) return
  const idx = btns.indexOf(document.activeElement as HTMLButtonElement)
  const next = e.key === 'ArrowRight' ? (idx + 1 + btns.length) % btns.length : (idx - 1 + btns.length) % btns.length
  btns[next]?.focus()
  btns[next]?.click()
}

// Spec compare/edit actions live in tabs/SpecTab.vue (step 9); the toolbar forwards through specTabRef.

// ---------- C2: test-case create/edit ----------
function openCaseCreate() {
  casesTabRef.value?.openCreate()
}

// Workflow polling + actions, status advancement, PRD upload, the impact surface
// and the microservice-declaration modal moved into useWorkflowRuns / WorkflowCard /
// FeatureHeaderCard + their modals (batch3 task E steps 10-11).

// ---------- Requirement entries ----------
// No canWrite guards: every entry above is a DeniedButton, which intercepts a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
function editReq(r: any) {
  reqRow.value = r
  reqDlg.value = true
}
async function delReq(r: any) {
  if (!(await confirmDialog(t('fd.delReqConfirm', { title: r.title }), undefined, { tone: 'danger' }))) return
  try {
    await deleteRequirement(r.id)
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function editRepos(r: any) {
  try {
    // lazy allRepos fallback: applyPage normally fills the ctx cache (both attach and
    // declare dropdowns read it); the modal drafts picks from the row on open
    if (!allRepos.value.length) {
      const { data } = await listReposForLink()
      allRepos.value = data
    }
    currentReq.value = r
    repoDlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}

// Spec/plan editing + system-requirement create/edit/delete/generate-defaults live in
// tabs/SpecTab.vue / tabs/PlanTab.vue / tabs/SysreqTab.vue (steps 7-9); the toolbars
// forward through the tab refs. Deep-link consumption (?run= / ?tab=spec&sr=) stays
// in useFeatureDetail (plan §6.3: permanently shell-level).
</script>
