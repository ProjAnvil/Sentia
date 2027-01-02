<script setup lang="ts">
// Acceptance tab (C1/§9.4 f, batch3 task E step 6): the B7 acceptance report —
// structured matrix (default: system-requirement shards grouped by repo) + the
// requirement-entry summary. Inject-based tab (FeatureDetailKey): requirements /
// sysreqs / artifacts, sysreqGroups and reqAmbiguity ride the ctx; the matrix
// computeds moved in verbatim from the shell. B7 gate decisions live on /workflows
// (2026-11-18 ruling) — this tab is read-only reporting.
import { computed, inject } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { testResultName } from '../../../ui/labels'
import { jumpEntity } from '../../../ui/jump'
import { FeatureDetailKey } from '../useFeatureDetail'

const router = useRouter()
const { t } = useI18n()
const {
  requirements, sysreqs, artifacts,
  sysreqGroups, reqAmbiguity,
} = inject(FeatureDetailKey)!

// ---------- C1/§9.4 f: B7 acceptance matrix (computed frontend-side, same basis as the B7 engine) ----------
// The aggregation key is bySysReq: top-level rows = system requirements (grouped by repo, rendered via
// sysreqGroups + shardRows), plus a requirement-entry summary.
const allCases = computed<any[]>(() => artifacts.value.test_cases || [])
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
const coveredCount = computed(() => sysreqs.value.filter((sr: any) => shardCases(sr.id).length > 0).length)
const uncoveredCount = computed(() => sysreqs.value.length - coveredCount.value)
const resultCount = computed(() => {
  const all: any[] = artifacts.value.test_cases || []
  return {
    pass: all.filter((c) => c.result === 'pass').length,
    fail: all.filter((c) => c.result === 'fail').length,
    none: all.filter((c) => !c.result).length,
  }
})

// Requirement trace label: entry title first, then the entry's BR key, #id only when the
// row is gone from the loaded list entirely.
function reqLabel(requirementId: number, title?: string): string {
  return title || requirements.value.find((r: any) => r.id === requirementId)?.key || `#${requirementId}`
}
</script>

<template>
  <!-- C1/§9.4 f: B7 acceptance report = structured matrix + AI conclusion (collapsible).
       Top-level rows = system requirements (grouped by repo) + requirement-entry summary. -->
  <div class="transition-all duration-200 ease-out">
    <!-- Stats bar -->
    <div class="flex flex-wrap gap-2 mb-3 text-xs">
      <span class="badge badge-sm badge-ghost">{{ t('fd.statReqSharded', { n: sysreqs.length }) }}</span>
      <span class="badge badge-sm badge-success">{{ t('fd.statCovered', { n: coveredCount }) }}</span>
      <span class="badge badge-sm" :class="uncoveredCount ? 'badge-warning' : 'badge-ghost'">{{ t('fd.statUncovered', { n: uncoveredCount }) }}</span>
      <span class="badge badge-sm badge-success">{{ t('fd.statPass', { n: resultCount.pass }) }}</span>
      <span class="badge badge-sm" :class="resultCount.fail ? 'badge-error' : 'badge-ghost'">{{ t('fd.statFail', { n: resultCount.fail }) }}</span>
      <span class="badge badge-sm badge-ghost">{{ t('fd.statNone', { n: resultCount.none }) }}</span>
    </div>
    <p v-if="!sysreqs.length" class="text-sm text-base-content/40 py-6 text-center">{{ t('fd.acceptNoReq') }}</p>
    <!-- Shard matrix: top-level rows = system requirements, grouped by repo -->
    <div v-else class="overflow-x-auto max-h-80 overflow-y-auto rounded border border-base-200">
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
                <div v-else class="flex flex-wrap gap-2">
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
    <!-- Requirement-entry summary (one level up from shards) -->
    <div class="mt-3">
      <h5 class="text-sm font-semibold mb-2">{{ t('fd.reqSummaryTitle') }}</h5>
      <ul class="flex flex-col text-xs gap-2">
        <li v-for="s in reqSummary" :key="s.req.id" class="flex items-center gap-2 flex-wrap">
          <span>{{ s.req.title }}</span>
          <span v-if="s.req.ambiguity" class="text-warning" :title="s.req.ambiguity">⚠</span>
          <span class="text-base-content/50">：{{ s.total ? t('fd.reqSummaryLine', { total: s.total, covered: s.covered }) : t('fd.reqSummaryNone') }}</span>
        </li>
        <li v-if="!reqSummary.length" class="text-base-content/40">{{ t('fd.acceptNoReqParen') }}</li>
      </ul>
    </div>
    <!-- B7 gate decisions live on /workflows (2026-11-18 ruling): no inline approve/reject here. -->
    <!-- AI conclusions and risks (collapsible, hidden when absent; no markdown rendering, zero deps) -->
    <details v-if="artifacts.acceptance" class="collapse collapse-arrow bg-base-200 rounded mt-3">
      <summary class="collapse-title text-sm font-medium py-2">{{ t('fd.aiSummaryTitle') }}</summary>
      <div class="collapse-content">
        <pre class="text-xs whitespace-pre-wrap">{{ artifacts.acceptance }}</pre>
      </div>
    </details>
  </div>
</template>
