<script setup lang="ts">
// Plan tab (§9.4 g, batch3 task E step 8): plan document view/edit — inject-based
// tab (FeatureDetailKey): artifacts / sysreqs / runs / nodes, permissions and
// load() ride the ctx. editingPlan / planDraft / the useDirtyConfirm discard
// guard, the save-target shard state (planShardSR) and the B5 shard version list
// (planShards — read from the latest B5 node's OutputJSON.plans) moved in
// verbatim from the shell; the tab-toolbar entries stay in the shell and forward
// through the exposed ref (CasesTab openCreate precedent), with planShardSR
// proxied for the shard select's v-model and editingPlan for button state.
// confirmDiscard is exposed for the shell's route-level dirty guard (UIUX-G).
import { computed, inject, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { savePlan as savePlanApi } from '../../../api/features'
import { toast } from '../../../ui/feedback'
import { useDirtyConfirm } from '../../../ui/useDirtyConfirm'
import MarkdownEditor from '../../../ui/MarkdownEditor.vue'
import { FeatureDetailKey } from '../useFeatureDetail'

const { t } = useI18n()
const ctx = inject(FeatureDetailKey)!
const { fid, artifacts, sysreqs, runs, nodes, canWrite, load } = ctx

// Edit state
const editingPlan = ref(false)
const planDraft = ref('')
// UIUX-G dirty-guard baseline: captured when editing starts; the draft is dirty
// when it drifted from its baseline. Cancel goes through the discard confirm
// instead of silently dropping the draft. The dirty flag also mirrors into the
// ctx's draftDirty registry (step 12): the shell's route guard and beforeunload
// aggregate there because template refs go null while this tab is KeepAlive-
// deactivated (the cached draft still needs guarding).
const planDraftBase = ref('')
const isDirty = computed(() => editingPlan.value && planDraft.value !== planDraftBase.value)
const planDirty = useDirtyConfirm({ isDirty: () => isDirty.value })
watch(isDirty, (v) => { ctx.draftDirty.plan = v }, { immediate: true })

// plan shard: target shard for saves (plans hang on system-requirement shards only) + the B5
// shard version list (read-only display)
const planShardSR = ref(0)
// Default the save target to the first shard once sysreqs load (the select offers shards only).
watch(sysreqs, (srs) => {
  if (planShardSR.value > 0 && srs.some((s: any) => s.id === planShardSR.value)) return
  planShardSR.value = srs[0]?.id ?? 0
}, { immediate: true })
const planShards = computed<any[]>(() => {
  for (const r of runs.value) {
    for (const n of nodes.value[r.id] || []) {
      if (n.node_id !== 'B5' || !n.output_json) continue
      try {
        const out = JSON.parse(n.output_json)
        if (Array.isArray(out.plans) && out.plans.length) return out.plans
      } catch { /* silently ignore invalid JSON */ }
    }
  }
  return []
})
function planShardLabel(p: any): string {
  const srId = Number(p?.system_requirement_id) || 0
  const sr = sysreqs.value.find((s: any) => s.id === srId)
  // The shard's identity renders through its loaded sysreq row (which also carries the SR
  // key when the title is blank); SR<id> only when the row is gone entirely — a padded id
  // would fabricate a key that may not match the issued one.
  const name = sr ? `${sr.repo_name} · ${sr.title}` : `SR${srId}`
  return t('fd.planShardLabel', { name, version: p?.plan_version ?? '?' })
}

async function editPlan() {
  if (!canWrite.value) return
  if (!editingPlan.value) {
    planDraft.value = artifacts.value.plan || ''
    planDraftBase.value = planDraft.value
    editingPlan.value = true
    return
  }
  if (!(await planDirty.confirmDiscard())) return // cancel with unsaved edits (UIUX-G)
  editingPlan.value = false
}
async function savePlan() {
  if (planShardSR.value <= 0) { toast(t('fd.planShardRequired'), 'error'); return }
  try {
    const { data } = await savePlanApi(fid.value, { content: planDraft.value, system_requirement_id: planShardSR.value })
    toast(t('fd.planSavedToast', { version: data.version }), 'success')
    editingPlan.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

defineExpose({ planShardSR, editingPlan, editPlan, savePlan, confirmDiscard: planDirty.confirmDiscard })
</script>

<template>
  <!-- §9.4 g: B5 shard plan version list (reads the latest B5 node's OutputJSON.plans;
       the backend has no standalone plan-version endpoint, this is a read-only view of shard version numbers) -->
  <div v-if="planShards.length" class="flex flex-wrap gap-1.5 mb-2">
    <span
      v-for="p in planShards"
      :key="p.system_requirement_id"
      class="badge badge-xs badge-ghost font-mono"
      :title="planShardLabel(p)"
    >{{ planShardLabel(p) }}</span>
  </div>
  <!-- Plan draft editor (ruling #4): the unified Vditor markdown editor — its input events
       drive planDraft, so the dirty guard keeps working unchanged. docType/docId wire the
       save-target SR's asset folder (image upload/paste → relative refs, docs-assets ruling);
       planShardSR=0 (no shard) keeps the plain editor without the upload affordance -->
  <MarkdownEditor v-if="editingPlan" v-model="planDraft" doc-type="plan" :doc-id="planShardSR" min-height="320px" testid="md-editor-plan" />
  <pre v-else class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ artifacts.plan || t('fd.none') }}</pre>
</template>
