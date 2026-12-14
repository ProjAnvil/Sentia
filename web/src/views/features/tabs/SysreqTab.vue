<script setup lang="ts">
// System requirements tab (§9.3, batch3 task E step 7): microservice-level
// requirement units grouped by repo — input to B4 shard generation. Inject-based
// tab (FeatureDetailKey): sysreqs / requirements / specVersions / allRepos,
// permissions and the shared sysreqGroups / reqAmbiguity ride the ctx
// (AcceptanceTab reads the grouping too, so both stay ctx-shared). The rows,
// spec-version chips, empty-state policy and the SysreqModal child moved in
// verbatim from the shell; create/edit/delete/generate-defaults actions live
// here — the tab-toolbar entries stay in the shell and forward through the
// exposed ref (CasesTab openCreate precedent), with `generating` riding along
// for the toolbar spinner.
import { computed, inject, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { deleteSysreq, generateDefaultSysreqs } from '../../../api/features'
import { toast, confirmDialog } from '../../../ui/feedback'
import { jumpEntity } from '../../../ui/jump'
import { requirementLayerName } from '../../../ui/labels'
import DeniedButton from '../../../ui/DeniedButton.vue'
import { FeatureDetailKey } from '../useFeatureDetail'
import SysreqModal from '../modals/SysreqModal.vue'
import SysreqDelivery from '../SysreqDelivery.vue'

const router = useRouter()
const { t } = useI18n()
const {
  fid, feature, sysreqs, requirements, specVersions, allRepos,
  canWrite, canDeliver, deniedText, load, sysreqGroups, reqAmbiguity,
} = inject(FeatureDetailKey)!

// ---------- System-requirement entities (§9.3) ----------
const sysreqDlg = ref(false)
const sysreqRow = ref<any>(null)
const generating = ref(false)

// System requirement → that shard's latest spec version row (for sysreq tab chips / matrix display)
const shardSpecMap = computed(() => {
  const m = new Map<number, any>()
  for (const v of specVersions.value) {
    const srId = Number(v.system_requirement_id) || 0
    if (srId <= 0) continue
    const cur = m.get(srId)
    if (!cur || v.version > cur.version) m.set(srId, v)
  }
  return m
})

// Requirement trace label: entry title first, then the entry's BR key (loaded rows carry
// keys), #id only when the row is gone from the loaded list entirely.
function reqLabel(requirementId: number, title?: string): string {
  return title || requirements.value.find((r: any) => r.id === requirementId)?.key || `#${requirementId}`
}

// Default-split availability judged by whether the requirement entry (B2 requirement_repos) already has attachments
const hasRequirementRepos = computed(() => requirements.value.some((r) => (r.repos || []).length))

// No canWrite guards: every entry (row buttons here + the shell toolbar pair, both
// DeniedButtons) intercepts a denied click with an explaining toast before these
// handlers can run (disabled-semantics matrix). generateDefaults keeps its state guard.
function openSysreq(sr?: any) {
  sysreqRow.value = sr || null
  sysreqDlg.value = true
}

async function delSysreq(sr: any) {
  if (!(await confirmDialog(t('fd.delSysreqConfirm', { title: sr.title }), t('fd.delSysreqTitle'), { tone: 'danger' }))) return
  try {
    await deleteSysreq(sr.id)
    toast(t('fd.deletedToast'), 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// One-click default split (§9.3): requirement × repo expanded 1:1 to fill gaps, idempotent; has confirmation (generating entities is a write)
async function generateDefaults() {
  if (generating.value) return
  const ok = await confirmDialog(
    t('fd.generateConfirmBody'),
    t('fd.generateConfirmTitle'),
  )
  if (!ok) return
  generating.value = true
  try {
    // Endpoint spelling follows the backend's actual route (the /generate-defaults subpath, not the spec's colon form)
    const { data } = await generateDefaultSysreqs(fid.value)
    toast(data?.created != null ? t('fd.generatedToast', { n: data.created }) : t('fd.generatedFallbackToast'), 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { generating.value = false }
}

defineExpose({ openCreate: openSysreq, generateDefaults, generating })
</script>

<template>
  <!-- System requirements tab (§9.3): microservice-level requirement units grouped by repo; input to B4 shard generation -->
  <div>
    <div class="flex flex-wrap gap-1.5 mb-3 text-xs">
      <span class="badge badge-sm badge-ghost">{{ requirementLayerName('system') }} {{ sysreqs.length }}</span>
      <span class="badge badge-sm badge-ghost">{{ t('fd.statRepos', { n: sysreqGroups.length }) }}</span>
    </div>
    <div class="overflow-x-auto max-h-80 overflow-y-auto rounded border border-base-200">
      <div v-for="g in sysreqGroups" :key="g.repoId" class="p-3 border-b border-base-200 last:border-b-0">
        <div class="flex items-center gap-2 mb-2">
          <button
            class="link link-hover text-xs font-semibold"
            :title="t('fd.viewRepo', { name: g.repoName })"
            @click="jumpEntity(router, 'repo', g.repoId, g.repoName)"
          >{{ g.repoName }}</button>
          <span class="badge badge-xs badge-ghost">{{ t('fd.countN', { n: g.items.length }) }}</span>
        </div>
        <table class="table table-sm">
          <thead><tr><th>{{ t('fd.colTitle') }}</th><th class="w-44">{{ t('fd.colTrace') }}</th><th>{{ t('fd.colDesc') }}</th><th class="w-24"></th></tr></thead>
          <tbody>
            <tr v-for="sr in g.items" :key="sr.id">
              <td class="text-xs">
                {{ sr.title }}
                <!-- §9.4: chip of this system requirement's latest spec version; click jumps to the Spec tab's matching group.
                     Chip tone = the doc's status: final → outline, reviewing → warning -->
                <button
                  v-if="shardSpecMap.get(sr.id)"
                  class="badge badge-xs font-mono ml-1 hover:badge-primary"
                  :class="shardSpecMap.get(sr.id)!.status === 'final' ? 'badge-outline' : 'badge-warning'"
                  :title="t('fd.shardSpecTitle', { version: shardSpecMap.get(sr.id)!.version, state: shardSpecMap.get(sr.id)!.status === 'final' ? t('fd.specFinalParen') : t('fd.specReviewingParen') })"
                  @click="jumpEntity(router, 'spec', Number(fid), sr.title, { sr: String(sr.key) })"
                >spec v{{ shardSpecMap.get(sr.id)!.version }}</button>
              </td>
              <td class="text-xs">
                <template v-if="sr.requirement_id">
                  {{ reqLabel(sr.requirement_id, sr.requirement_title) }}
                  <span v-if="reqAmbiguity(sr.requirement_id)" class="text-warning" :title="t('fd.ambiguityTitle', { text: reqAmbiguity(sr.requirement_id) })">⚠</span>
                </template>
                <span v-else class="text-base-content/40">{{ t('fd.technicalReq') }}</span>
              </td>
              <td class="text-xs max-w-48 truncate" :title="sr.description">{{ sr.description || '—' }}</td>
              <td class="text-right whitespace-nowrap">
                <SysreqDelivery :row="sr" :state="feature?.state" :allowed="canDeliver" @delivered="load" />
                <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" @click="openSysreq(sr)">{{ t('fd.edit') }}</DeniedButton>
                <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="delSysreq(sr)">{{ t('fd.del') }}</DeniedButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <!-- Empty-state policy (§8.5/§9.8): empty attach = nothing to generate; guide back to B2, no silent heuristic filling -->
    <p v-if="!sysreqGroups.length" class="text-sm text-base-content/40 py-6 text-center">
      {{ t('fd.sysreqEmptyPrefix') }}
      <!-- Two disable semantics stay split: no attached repos is a state condition (native
           :disabled + its own hint title); lacking feature:write is permission denial (denied). -->
      <DeniedButton
        class="btn btn-xs btn-ghost text-primary"
        :denied="!canWrite"
        :denied-reason="deniedText"
        :disabled="!hasRequirementRepos"
        :title="!hasRequirementRepos ? t('fd.noReqReposTitle') : (!canWrite ? deniedText : undefined)"
        @click="generateDefaults"
      >{{ t('fd.generateDefaultsShort') }}</DeniedButton>
      <span v-if="!hasRequirementRepos" class="block mt-1 text-xs">{{ t('fd.noReqRepos') }}</span>
    </p>
    <SysreqModal
      :open="sysreqDlg"
      :feature-id="fid"
      :row="sysreqRow"
      :all-repos="allRepos"
      :requirements="requirements"
      :feature-title="feature?.title"
      @close="sysreqDlg = false"
      @saved="load"
    />
  </div>
</template>
