<script setup lang="ts">
// Spec tab (A2/§9.4, batch3 task E step 9): spec document view/edit + version
// compare — inject-based tab (FeatureDetailKey). The shard-group view state stays
// in the ctx (deep-link consumption permanently lives in useFeatureDetail: the
// ?tab=spec&sr= query writes specGroupSR and calls syncSpecView before this tab
// ever mounts); SpecTab only consumes specGroupSR / specViewVer / specView /
// groupVersions. The editing draft + useDirtyConfirm guard, the compare-mode
// base/target state and the diff computeds moved in verbatim from the shell; the
// tab-toolbar entries (group/version selects, compare/edit/save) stay in the shell
// and forward through the exposed ref (CasesTab openCreate precedent). The
// compare-default reset connects to the ctx's specViewSyncTick directly (step 11:
// the former onSpecViewSynced hook died); confirmDiscard is exposed for the
// shell's route-level dirty guard (UIUX-G).
import { computed, inject, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { saveSpec as saveSpecApi } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import { useDirtyConfirm } from '../../../ui/useDirtyConfirm'
import DiffView from '../../../ui/DiffView.vue'
import MarkdownEditor from '../../../ui/MarkdownEditor.vue'
import { lineDiff, diffCollapsed } from '../../../ui/diff'
import { FeatureDetailKey } from '../useFeatureDetail'

const { t } = useI18n()
const ctx = inject(FeatureDetailKey)!
const { fid, artifacts, canWrite, load, specGroupSR, specViewVer, specView, groupVersions, syncSpecView, specViewSyncTick } = ctx

// Edit state
const editingSpec = ref(false)
const specDraft = ref('')
// UIUX-G dirty-guard baseline: captured when editing starts; the draft is dirty
// when it drifted from its baseline. Cancel goes through the discard confirm
// instead of silently dropping the draft. The dirty flag also mirrors into the
// ctx's draftDirty registry (step 12): the shell's route guard and beforeunload
// aggregate there because template refs go null while this tab is KeepAlive-
// deactivated (the cached draft still needs guarding).
const specDraftBase = ref('')
const isDirty = computed(() => editingSpec.value && specDraft.value !== specDraftBase.value)
const specDirty = useDirtyConfirm({ isDirty: () => isDirty.value })
watch(isDirty, (v) => { ctx.draftDirty.spec = v }, { immediate: true })

// A2: spec compare mode (base=second-newest, target=newest)
const compareMode = ref(false)
const diffBase = ref<number | null>(null)
const diffTarget = ref<number | null>(null)

// ---------- A2: spec version compare (in-group basis) ----------
function specContentOf(v: number | null): string {
  return groupVersions.value.find((x) => x.version === v)?.content ?? ''
}
// syncSpecView lives in the ctx (useFeatureDetail); the compare-base reset rides its
// onSpecViewSynced hook, forwarded in through the exposed ref below
async function onSpecGroupChange() {
  // The draft belongs to the original group; switching groups cancels editing —
  // through the discard guard while dirty (UIUX-G: never drop silently).
  if (!(await specDirty.confirmDiscard())) return
  editingSpec.value = false
  syncSpecView()
}
function resetDiffDefaults() {
  // defaults: base=second-newest, target=newest (in-group)
  diffTarget.value = groupVersions.value[0]?.version ?? null
  diffBase.value = groupVersions.value[1]?.version ?? diffTarget.value
}
async function toggleCompare() {
  if (!compareMode.value && !(await specDirty.confirmDiscard())) return // entering compare cancels a dirty draft (UIUX-G)
  compareMode.value = !compareMode.value
  if (compareMode.value) {
    resetDiffDefaults()
    editingSpec.value = false
  }
}
function swapDiff() {
  const b = diffBase.value
  diffBase.value = diffTarget.value
  diffTarget.value = b
}
const diffLines = computed(() => {
  if (!compareMode.value || diffBase.value == null || diffTarget.value == null) return []
  return lineDiff(specContentOf(diffBase.value), specContentOf(diffTarget.value))
})
const diffCollapsedHint = computed(() => {
  if (!compareMode.value || diffBase.value == null || diffTarget.value == null) return false
  return diffCollapsed(specContentOf(diffBase.value), specContentOf(diffTarget.value))
})

async function editSpec() {
  if (!canWrite.value) return
  if (!editingSpec.value) {
    // The draft starts from the currently viewed version (group's newest / selected version)
    specDraft.value = specView.value || artifacts.value.spec || ''
    specDraftBase.value = specDraft.value
    editingSpec.value = true
    return
  }
  if (!(await specDirty.confirmDiscard())) return // cancel with unsaved edits (UIUX-G)
  editingSpec.value = false
}
async function saveSpec() {
  if (specGroupSR.value <= 0) { toast(t('fd.specShardRequired'), 'error'); return }
  try {
    const { data } = await saveSpecApi(fid.value, { content: specDraft.value, system_requirement_id: specGroupSR.value })
    toast(t('fd.specSavedToast', { version: data.version }), 'success')
    editingSpec.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
function viewSpecVersion() {
  const v = groupVersions.value.find((x) => x.version === specViewVer.value)
  if (v) specView.value = v.content
}

// Compare-default reset on every syncSpecView landing (group switch / reload /
// deep link) — direct tick watch instead of the former shell-forwarded hook. A
// plain (non-immediate) watch: on a fresh mount the defaults only matter once
// compare is entered, and toggleCompare resets them anyway.
watch(specViewSyncTick, () => resetDiffDefaults())

defineExpose({
  compareMode, editingSpec,
  onSpecGroupChange, viewSpecVersion, toggleCompare, editSpec, saveSpec,
  confirmDiscard: specDirty.confirmDiscard,
})
</script>

<template>
  <!-- A2: spec compare mode (base→target + ⇄ swap + DiffView), in-group version compare -->
  <template v-if="compareMode">
    <div class="flex items-center gap-2 flex-wrap text-xs">
      <select v-model.number="diffBase" class="select select-bordered select-xs w-28" :aria-label="t('fd.diffBaseAria')">
        <option v-for="v in groupVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.status === 'final' ? t('fd.finalOpt') : '' }}</option>
      </select>
      <span>→</span>
      <select v-model.number="diffTarget" class="select select-bordered select-xs w-28" :aria-label="t('fd.diffTargetAria')">
        <option v-for="v in groupVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.status === 'final' ? t('fd.finalOpt') : '' }}</option>
      </select>
      <button class="btn btn-xs btn-ghost" :title="t('fd.swapTitle')" @click="swapDiff">{{ t('fd.swap') }}</button>
    </div>
    <p v-if="diffCollapsedHint" class="text-xs text-base-content/50 mt-1">{{ t('fd.diffCollapsedHint') }}</p>
    <div class="transition-all duration-200 ease-out mt-2">
      <DiffView :lines="diffLines" :empty-text="t('common.diffEmpty')" />
    </div>
  </template>
  <!-- Spec draft editor (ruling #4): the unified Vditor markdown editor — its input events
       drive specDraft, so the dirty guard above keeps working unchanged. docType/docId wire
       the group SR's asset folder (image upload/paste → relative refs, docs-assets ruling);
       specGroupSR=0 (no shard) keeps the plain editor without the upload affordance -->
  <MarkdownEditor v-else-if="editingSpec" v-model="specDraft" doc-type="spec" :doc-id="specGroupSR" min-height="320px" testid="md-editor-spec" />
  <pre v-else class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ specView }}</pre>
  <!-- Two doc statuses (docs-unification 2026-11-20): the feature-level badge reflects the
       artifacts' latest spec status — final gets the badge, reviewing stays unbadged -->
  <span v-if="artifacts.spec_status === 'final'" class="badge badge-sm badge-info ml-2">{{ t('fd.specFinalBadge') }}</span>
</template>
