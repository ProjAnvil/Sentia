<script setup lang="ts">
// Acceptance tab (C1/§9.4 f, batch3 task E step 6): the B7 acceptance report —
// structured matrix (default: system-requirement shards grouped by repo) + the
// requirement-entry summary + the entry-level legacy test-case section + inline
// B7 gate approval. Inject-based tab (FeatureDetailKey): requirements / sysreqs /
// artifacts / runs / nodes, permissions, sysreqGroups and reqAmbiguity ride the
// ctx; the matrix computeds moved in verbatim from the shell (only this tab's
// template referenced them). approve/reject refresh through the workflow layer's
// refreshAfterOp fast path (step 11 B7 fast-path return: one polling tick while
// live — no skeleton flash; the optional inject falls back to ctx.load() for
// isolated mounts without the layer, e.g. unit tests).
import { computed, inject } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { approveNode, rejectNode } from '../../../api/features'
import { toast, promptDialog } from '../../../ui/feedback'
import { testResultName } from '../../../ui/labels'
import { jumpEntity } from '../../../ui/jump'
import DeniedButton from '../../../ui/DeniedButton.vue'
import { FeatureDetailKey } from '../useFeatureDetail'
import { WorkflowRunsKey } from '../useWorkflowRuns'

const router = useRouter()
const { t } = useI18n()
const {
  requirements, sysreqs, artifacts, runs, nodes,
  canConfirm, confirmDeniedText, load, sysreqGroups, reqAmbiguity,
} = inject(FeatureDetailKey)!
const wf = inject(WorkflowRunsKey, null)
// B7 fast path (step 11): the workflow layer's refreshAfterOp ticks the polling
// cycle when live, else full-reloads — the shell's decide()/rerun() convention.
const refreshAfterOp = () => (wf ? wf.refreshAfterOp() : load())

// ---------- C1/§9.4 f: B7 acceptance matrix (computed frontend-side, same basis as the B7 engine) ----------
// With system requirements → the aggregation key becomes bySysReq: top-level rows = system requirements (grouped by repo, rendered via
// sysreqGroups + shardRows), plus a requirement-entry summary and the entry-level legacy test-case section; without system requirements
// it falls back to byReq for compatibility (matrix, unchanged behavior).
const allCases = computed<any[]>(() => artifacts.value.test_cases || [])
const matrixSharded = computed(() => sysreqs.value.length > 0)
function shardCases(srId: number): any[] {
  return allCases.value.filter((c: any) => Number(c.system_requirement_id) === srId)
}
// System-requirement rows within a repo group (system requirement × test case)
function shardRows(g: { items: any[] }) {
  return g.items.map((sr: any) => {
    const cases = shardCases(sr.id)
    return { sr, cases, hasFail: cases.some((c: any) => c.result === 'fail') }
  })
}
// Requirement-entry summary: entry → shard count / covered shard count
const reqSummary = computed(() =>
  requirements.value.map((r) => {
    const srs = sysreqs.value.filter((sr: any) => sr.requirement_id === r.id)
    const covered = srs.filter((sr: any) => shardCases(sr.id).length > 0).length
    return { req: r, total: srs.length, covered }
  }),
)
// Entry-level legacy test cases (migration-window leftovers not yet attached to shards), keeping the entry × test-case basis
const legacyMatrix = computed(() =>
  requirements.value
    .map((r) => {
      const cases = allCases.value.filter((c: any) => !Number(c.system_requirement_id) && c.requirement_id === r.id)
      return { req: r, cases, hasFail: cases.some((c: any) => c.result === 'fail') }
    })
    .filter((m) => m.cases.length),
)
// Legacy fallback matrix (when the feature has no system requirements)
const matrix = computed(() =>
  requirements.value.map((r) => {
    const cases = allCases.value.filter((c: any) => c.requirement_id === r.id)
    return { req: r, cases, hasFail: cases.some((c: any) => c.result === 'fail') }
  }),
)
const coveredCount = computed(() =>
  matrixSharded.value
    ? sysreqs.value.filter((sr: any) => shardCases(sr.id).length > 0).length
    : matrix.value.filter((m) => m.cases.length).length,
)
const uncoveredCount = computed(() =>
  matrixSharded.value ? sysreqs.value.length - coveredCount.value : matrix.value.length - coveredCount.value,
)
const resultCount = computed(() => {
  const all: any[] = artifacts.value.test_cases || []
  return {
    pass: all.filter((c) => c.result === 'pass').length,
    fail: all.filter((c) => c.result === 'fail').length,
    none: all.filter((c) => !c.result).length,
  }
})
// Runs with a B7 node in waiting_gate (the enable condition for approve/reject buttons)
const b7GateRun = computed(() =>
  runs.value.find((r) => (nodes.value[r.id] || []).some((n: any) => n.node_id === 'B7' && n.status === 'waiting_gate')) || null,
)

// Requirement trace label: entry title first, then the entry's BR key, #id only when the
// row is gone from the loaded list entirely.
function reqLabel(requirementId: number, title?: string): string {
  return title || requirements.value.find((r: any) => r.id === requirementId)?.key || `#${requirementId}`
}

// No canConfirm guards below: both entries are DeniedButtons, which intercept a denied
// click with an explaining toast first (disabled-semantics matrix); the !run clause stays
// because the native :disabled rides b7GateRun alone (state, not permission).
async function approveB7() {
  const run = b7GateRun.value
  if (!run) return
  try {
    // Gate "approve" skips confirmation: the button itself is the explicit approval action (same as the existing decide() convention)
    await approveNode(run.id, 'B7', t('fd.gateApproveComment'))
    toast(t('fd.b7ApprovedToast'), 'success')
    refreshAfterOp()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function rejectB7() {
  const run = b7GateRun.value
  if (!run) return
  const value = await promptDialog(t('fd.rejectLabel'), t('fd.rejectB7PromptTitle'), '', true)
  if (value === null) return
  try {
    await rejectNode(run.id, 'B7', { comment: value, reject_target: 'B6' })
    toast(t('fd.b7RejectedToast'), 'success')
    refreshAfterOp()
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>

<template>
  <!-- C1/§9.4 f: B7 acceptance report = structured matrix (default) + AI conclusion (collapsible).
       With system requirements → top-level rows = system requirements (grouped by repo) + requirement-entry summary +
       the entry-level legacy test-case section; without, falls back to the requirement-entry matrix (same basis as the B7 engine). -->
  <div class="transition-all duration-200 ease-out">
    <!-- Stats bar -->
    <div class="flex flex-wrap gap-1.5 mb-3 text-xs">
      <span class="badge badge-sm badge-ghost">{{ matrixSharded ? t('fd.statReqSharded', { n: sysreqs.length }) : t('fd.statReqLegacy', { n: requirements.length }) }}</span>
      <span class="badge badge-sm badge-success">{{ t('fd.statCovered', { n: coveredCount }) }}</span>
      <span class="badge badge-sm" :class="uncoveredCount ? 'badge-warning' : 'badge-ghost'">{{ t('fd.statUncovered', { n: uncoveredCount }) }}</span>
      <span class="badge badge-sm badge-success">{{ t('fd.statPass', { n: resultCount.pass }) }}</span>
      <span class="badge badge-sm" :class="resultCount.fail ? 'badge-error' : 'badge-ghost'">{{ t('fd.statFail', { n: resultCount.fail }) }}</span>
      <span class="badge badge-sm badge-ghost">{{ t('fd.statNone', { n: resultCount.none }) }}</span>
    </div>
    <p v-if="!requirements.length && !sysreqs.length" class="text-sm text-base-content/40 py-6 text-center">{{ t('fd.acceptNoReq') }}</p>
    <!-- Shard matrix: top-level rows = system requirements, grouped by repo -->
    <div v-else-if="matrixSharded" class="overflow-x-auto max-h-80 overflow-y-auto rounded border border-base-200">
      <div v-for="g in sysreqGroups" :key="g.repoId" class="p-2 border-b border-base-200 last:border-b-0">
        <div class="flex items-center gap-2 mb-1">
          <button
            class="link link-hover text-xs font-semibold"
            :title="t('fd.viewRepo', { name: g.repoName })"
            @click="jumpEntity(router, 'repo', g.repoId, g.repoName)"
          >{{ g.repoName }}</button>
          <span class="badge badge-xs badge-ghost">{{ t('fd.countN', { n: g.items.length }) }}</span>
        </div>
        <table class="table table-sm">
          <thead><tr><th>{{ t('fd.colSysreq') }}</th><th>{{ t('fd.colCasesResult') }}</th><th class="w-20">{{ t('fd.colCoverage') }}</th></tr></thead>
          <tbody>
            <tr
              v-for="m in shardRows(g)"
              :key="m.sr.id"
              :class="m.cases.length ? (m.hasFail ? 'bg-error/5' : '') : 'bg-warning/10'"
            >
              <td class="text-xs align-top">
                {{ m.sr.title }}
                <span v-if="m.sr.requirement_id" class="text-base-content/40" :title="t('fd.traceTitle', { title: reqLabel(m.sr.requirement_id, m.sr.requirement_title) })">（{{ reqLabel(m.sr.requirement_id, m.sr.requirement_title) }}）</span>
                <span v-if="reqAmbiguity(m.sr.requirement_id)" class="text-warning" :title="t('fd.ambiguityTitle', { text: reqAmbiguity(m.sr.requirement_id) })">⚠</span>
              </td>
              <td class="align-top">
                <span v-if="!m.cases.length" class="text-xs text-base-content/40">{{ t('fd.noCases') }}</span>
                <div v-else class="flex flex-wrap gap-1">
                  <span
                    v-for="c in m.cases"
                    :key="c.id"
                    class="badge badge-sm"
                    :class="c.result === 'pass' ? 'badge-success' : c.result === 'fail' ? 'badge-error' : 'badge-ghost'"
                    :title="c.env_runtime || t('fd.envUnmarked')"
                  >{{ c.title }} · {{ testResultName(c.result) }}</span>
                </div>
              </td>
              <td class="align-top">
                <span v-if="m.cases.length" class="badge badge-sm badge-success">{{ t('fd.covered') }}</span>
                <span v-else class="badge badge-sm badge-warning">{{ t('fd.uncovered') }}</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <!-- Matrix (legacy fallback): requirements × test_cases computed frontend-side -->
    <div v-else class="overflow-x-auto max-h-80 overflow-y-auto rounded border border-base-200">
      <table class="table table-sm">
        <thead><tr><th>{{ t('fd.colReq') }}</th><th>{{ t('fd.colCasesResult') }}</th><th class="w-20">{{ t('fd.colCoverage') }}</th></tr></thead>
        <tbody>
          <tr
            v-for="m in matrix"
            :key="m.req.id"
            :class="m.cases.length ? (m.hasFail ? 'bg-error/5' : '') : 'bg-warning/10'"
          >
            <td class="text-xs align-top">
              {{ m.req.title }}
              <span v-if="m.req.ambiguity" class="text-warning" :title="m.req.ambiguity">⚠</span>
            </td>
            <td class="align-top">
              <span v-if="!m.cases.length" class="text-xs text-base-content/40">{{ t('fd.noCases') }}</span>
              <div v-else class="flex flex-wrap gap-1">
                <span
                  v-for="c in m.cases"
                  :key="c.id"
                  class="badge badge-sm"
                  :class="c.result === 'pass' ? 'badge-success' : c.result === 'fail' ? 'badge-error' : 'badge-ghost'"
                  :title="c.env_runtime || t('fd.envUnmarked')"
                >{{ c.title }} · {{ testResultName(c.result) }}</span>
              </div>
            </td>
            <td class="align-top">
              <span v-if="m.cases.length" class="badge badge-sm badge-success">{{ t('fd.covered') }}</span>
              <span v-else class="badge badge-sm badge-warning">{{ t('fd.uncovered') }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <!-- Requirement-entry summary (one level up from shards) + entry-level legacy test-case section -->
    <template v-if="matrixSharded">
      <div class="mt-3">
        <h5 class="text-xs font-semibold mb-1">{{ t('fd.reqSummaryTitle') }}</h5>
        <ul class="text-xs space-y-1">
          <li v-for="s in reqSummary" :key="s.req.id" class="flex items-center gap-1 flex-wrap">
            <span>{{ s.req.title }}</span>
            <span v-if="s.req.ambiguity" class="text-warning" :title="s.req.ambiguity">⚠</span>
            <span class="text-base-content/50">：{{ s.total ? t('fd.reqSummaryLine', { total: s.total, covered: s.covered }) : t('fd.reqSummaryNone') }}</span>
          </li>
          <li v-if="!reqSummary.length" class="text-base-content/40">{{ t('fd.acceptNoReqParen') }}</li>
        </ul>
      </div>
      <div v-if="legacyMatrix.length" class="mt-3">
        <h5 class="text-xs font-semibold mb-1">{{ t('fd.legacyCasesTitle') }}</h5>
        <table class="table table-sm">
          <tbody>
            <tr v-for="m in legacyMatrix" :key="m.req.id" :class="m.hasFail ? 'bg-error/5' : ''">
              <td class="text-xs w-40 align-top">{{ m.req.title }}</td>
              <td class="align-top">
                <div class="flex flex-wrap gap-1">
                  <span
                    v-for="c in m.cases"
                    :key="c.id"
                    class="badge badge-sm"
                    :class="c.result === 'pass' ? 'badge-success' : c.result === 'fail' ? 'badge-error' : 'badge-ghost'"
                    :title="c.env_runtime || t('fd.envUnmarked')"
                  >{{ c.title }} · {{ testResultName(c.result) }}</span>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
    <!-- Inline gate approval: accept / reject back to B6 -->
    <div class="flex items-center justify-between mt-3 flex-wrap gap-2">
      <DeniedButton
        class="btn btn-error btn-outline btn-sm"
        :denied="!canConfirm"
        :denied-reason="confirmDeniedText"
        :disabled="!b7GateRun"
        :title="!canConfirm ? confirmDeniedText : (!b7GateRun ? t('fd.b7NotWaiting') : t('fd.rejectB7Title'))"
        @click="rejectB7"
      >{{ t('fd.rejectB7Btn') }}</DeniedButton>
      <DeniedButton
        class="btn btn-success btn-sm"
        :denied="!canConfirm"
        :denied-reason="confirmDeniedText"
        :disabled="!b7GateRun"
        :title="!canConfirm ? confirmDeniedText : (!b7GateRun ? t('fd.b7NotWaiting') : undefined)"
        @click="approveB7"
      >{{ t('fd.approveB7Btn') }}</DeniedButton>
    </div>
    <!-- AI conclusions and risks (collapsible, hidden when absent; no markdown rendering, zero deps) -->
    <details v-if="artifacts.acceptance" class="collapse collapse-arrow bg-base-200 rounded mt-3">
      <summary class="collapse-title text-sm font-medium py-2">{{ t('fd.aiSummaryTitle') }}</summary>
      <div class="collapse-content">
        <pre class="text-xs whitespace-pre-wrap">{{ artifacts.acceptance }}</pre>
      </div>
    </details>
  </div>
</template>
