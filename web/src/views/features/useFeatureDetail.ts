// useFeatureDetail (batch3 task E step 2): the FeatureDetail shell's shared engine —
// the four-state page load (useAsyncPage + applyPage), the cross-tab shared refs
// (feature/runs/nodes/requirements/artifacts/specVersions/sysreqs/allRepos/sprints),
// RBAC permissions, the B1 tab registry, the spec shard-group view state, and the
// ?run= / ?tab=spec&sr= deep-link consumption (plan §6.3: the tab order and deep-link
// consumption permanently live at the shell layer). FeatureDetail.vue instantiates
// this once; the ctx is provided downstream via FeatureDetailKey (inject-based tabs)
// and feeds useWorkflowRuns (step 11), whose polling layer watches pageData directly.
import { computed, provide, reactive, ref, watch, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { groupSpecVersions, type SpecGroup } from '../../ui/specGroups'
import { rbacDeniedText } from '../../ui/labels'
import { resolveFeatureByKeys, cachedLabelOf } from '../../ui/entityKeys'
import { useAuth } from '../../stores/auth'
import {
  getFeature, listFeatureRuns, listRequirements, getArtifacts, listSpecVersions, listFeatureRepos,
  listFeatureSysreqs, listReposForLink, listSprints, getRunNodes,
} from '../../api/features'

// Tab order is contract-locked (feature-archive e2e E1 arrow-key assertions; the
// sidebar-IA §4 executions tab rides last). Tab labels render via tabLabel(tb):
// i18nKey wins; `name` is a non-rendered fallback kept in English.
export const TABS = [
  { key: 'spec', name: 'Spec' }, { key: 'sysreq', name: 'System Reqs', i18nKey: 'fd.tabSysreq' },
  { key: 'plan', name: 'Plan' }, { key: 'exploration', name: 'Exploration', i18nKey: 'fd.tabExploration' },
  { key: 'acceptance', name: 'Acceptance', i18nKey: 'fd.tabAcceptance' }, { key: 'cases', name: 'Cases', i18nKey: 'fd.tabCases' },
  { key: 'releases', name: 'Releases', i18nKey: 'fd.tabReleases' },
  // knowledge-archive spec §5: delivery archive tab — read-only frozen specs + release packages (T7 component, T8 modal)
  { key: 'records', name: 'Records', i18nKey: 'fd.tabRecords' },
  // sidebar IA §4: executions tab — this feature's agent pipelines (global list lives at /system-requirements)
  { key: 'exec', name: 'Exec', i18nKey: 'sysreq.execTab' },
]

export interface FeatureDetailCtx {
  /** numeric feature id — 0 until the (pkey, fkey) route params resolve (content renders only post-resolution); API calls keep the numeric id */
  fid: Ref<number>
  feature: Ref<any>
  runs: Ref<any[]>
  nodes: Ref<Record<number, any[]>>
  requirements: Ref<any[]>
  artifacts: Ref<any>
  specVersions: Ref<any[]>
  sysreqs: Ref<any[]>
  allRepos: Ref<any[]>
  sprints: Ref<any[]>
  canWrite: ComputedRef<boolean>
  canConfirm: ComputedRef<boolean>
  canTestCase: ComputedRef<boolean>
  deniedText: string
  confirmDeniedText: string
  caseDeniedText: string
  loading: Ref<boolean>
  error: Ref<any>
  notFound: Ref<boolean>
  load: () => Promise<void>
  tab: Ref<string>
  tabs: typeof TABS
  // Spec shard view state (§9.4): current group id + the landed version view; deep-link writable
  specGroupSR: Ref<number>
  specViewVer: Ref<number | null>
  specView: Ref<string>
  syncSpecView(): void
  /** increments on every syncSpecView landing — SpecTab watches it to reset its compare defaults (the former onSpecViewSynced hook, direct-connected since step 11) */
  specViewSyncTick: Ref<number>
  /** raw page payload — useWorkflowRuns watches it to reset diff baselines + sync polling after each applyPage (the former onApplied hook) */
  pageData: Ref<PagePayload | null>
  /** workflow run selection — written by the ?run= deep link consumption here and by useWorkflowRuns' menu/decisions */
  activeRun: Ref<number | null>
  /** ?run= scroll target, bound via ref="workflowCard" on the shell's grid wrapper */
  workflowCard: Ref<HTMLElement | undefined>
  /** sprint re-attach select v-model, written by applyPage — consumed by FeatureHeaderCard */
  sprintPick: Ref<number>
  /** PRD-level declared repo ids, written by applyPage — consumed by FeatureHeaderCard */
  featureRepoIds: Ref<number[]>
  /** spec shard grouping + the current group's version list — stays ctx-shared: the shell toolbar (group/version selects) and SpecTab both consume it */
  specGroups: ComputedRef<SpecGroup[]>
  groupVersions: ComputedRef<SpecGroup['versions']>
  /** the legacy full group is read-only in the shard era — consumed by the shell toolbar and SpecTab */
  legacyReadonly: ComputedRef<boolean>
  /** entry-level inferred repo map from B2 requirement_repos — consumed by FeatureHeaderCard (and repoNameOf below) */
  derivedRepos: ComputedRef<Map<number, string>>
  /** repo display name: current repo.name first, B2 snapshot name fallback — consumed by FeatureHeaderCard and sysreqGroups */
  repoNameOf: (id: number) => string
  /** system requirements grouped by repo, backend order preserved — stays ctx-shared: both SysreqTab and AcceptanceTab consume it */
  sysreqGroups: ComputedRef<{ repoId: number; repoName: string; items: any[] }[]>
  /** requirement-entry ambiguity lookup — stays ctx-shared: both SysreqTab and AcceptanceTab consume it */
  reqAmbiguity: (rid: number) => string
  /** draft-dirty registry of the KeepAlive-cached editors (spec/plan): each tab writes its key; the shell's route dirty guard and beforeunload aggregate it (template refs go null while a tab is deactivated, so refs can't carry this) */
  draftDirty: { spec: boolean; plan: boolean }
}

export const FeatureDetailKey: InjectionKey<FeatureDetailCtx> = Symbol('FeatureDetailCtx')

export interface PagePayload {
  f: any
  rs: any[]
  reqs: any[]
  art: any
  sv: any[]
  fr: { repoIds?: number[] } | null
  srs: any[]
  ars: any[]
  nodesMap: Record<number, any[]>
}

export function useFeatureDetail(): FeatureDetailCtx {
  const auth = useAuth()
  // RBAC v2 DR6: the PRD chain (entries/attach/spec/plan/shard) belongs to prd:write; the dual check covers status-advancement feature:write entries
  const canWrite = computed(() => auth.can('feature:write') && auth.can('prd:write'))
  const canConfirm = computed(() => auth.can('gate:confirm'))
  const canTestCase = computed(() => auth.can('testcase:write'))
  const deniedText = rbacDeniedText(['feature:write'])
  const confirmDeniedText = rbacDeniedText(['gate:confirm'])
  const caseDeniedText = rbacDeniedText(['testcase:write'])

  const route = useRoute()
  const router = useRouter()
  // Human-key cutover: the route addresses the feature by /projects/:pkey/features/:fkey;
  // fid is the numeric id resolved from those keys (entityKeys caches the mapping) — 0
  // while unresolved (content renders only post-resolution), set inside the page fetcher
  // before any dependent request runs.
  const fid = ref<number>(0)
  const feature = ref<any>(null)
  const runs = ref<any[]>([])
  const nodes = ref<Record<number, any[]>>({})
  const requirements = ref<any[]>([])
  const artifacts = ref<any>({})
  const specVersions = ref<any[]>([])
  const sysreqs = ref<any[]>([])
  const allRepos = ref<any[]>([])
  const sprints = ref<any[]>([])
  const tab = ref('spec')
  const tabs = TABS
  const activeRun = ref<number | null>(null)
  const workflowCard = ref<HTMLElement>()
  const sprintPick = ref(0)
  const featureRepoIds = ref<number[]>([])

  // ---------- Spec shard grouping (§9.4 b/§9.8: backend returns flat, frontend groups by system requirement) ----------
  // Current group: 0 = legacy full group; >0 = system-requirement shard id. version increments within a shard;
  // version lookups always happen within the group (version numbers may repeat across groups).
  const specGroupSR = ref(0)
  const specGroups = computed<SpecGroup[]>(() => groupSpecVersions(specVersions.value))
  const specGroup = computed(() => specGroups.value.find((g) => g.srId === specGroupSR.value) || null)
  const groupVersions = computed(() => specGroup.value?.versions || [])
  // The legacy full group is read-only (§9.4 a: existing NULL rows kept read-only); purely legacy features (no
  // shards) keep the original editing channel to avoid regression.
  const legacyReadonly = computed(() => specGroupSR.value === 0 && specGroups.value.some((g) => g.srId > 0))

  const specViewVer = ref<number | null>(null)
  const specView = ref('')
  // SpecTab watches this tick to reset its compare defaults (the former onSpecViewSynced
  // hook — a no-op while the tab is inactive since its diff state is local; under the
  // shell's KeepAlive the watch stays live, matching the pre-split behavior)
  const specViewSyncTick = ref(0)
  // Land the view on the current group's newest version and reset the compare base (shared by group switch / page reload)
  function syncSpecView() {
    const vs = groupVersions.value
    specViewVer.value = vs[0]?.version ?? null
    specView.value = vs[0]?.content ?? ''
    specViewSyncTick.value++
  }

  // ---------- Page four states (P0-1) ----------
  // Main request + dependent requests (runs/requirements/artifacts/specs) keep Promise.all semantics:
  // any failure puts the whole page into ErrorState, and one retry refetches everything. Route param changes auto-reload via skeleton.
  const { data: pageData, loading, error, notFound, reload: load } = useAsyncPage(async (): Promise<PagePayload> => {
    // Key resolution first: (pkey, fkey) → numeric id through the projects/features lists.
    // Unresolvable keys (deleted feature / wrong project in the path) are NotFound semantics.
    const ref = await resolveFeatureByKeys(String(route.params.pkey || ''), String(route.params.fkey || ''))
    if (!ref) throw Object.assign(new Error('feature key not found'), { response: { status: 404 } })
    fid.value = ref.id
    const id = ref.id
    // The link-chain trio is fetched together: feature_repos (declarations), system requirements, and all repos (name resolution and the declaration dropdown;
    // _skipProject: exempt from the global project switcher's filter, so cross-project PRDs can still see declarable microservices).
    // The two new endpoints are non-fatal (catch resolves to empty): a 404 on the feature itself still goes to NotFound, the link area degrades to empty,
    // never escalating new-endpoint errors into a whole-page failure.
    const [{ data: f }, { data: rs }, { data: reqs }, { data: art }, { data: sv }, { data: fr }, { data: srs }, { data: ars }] = await Promise.all([
      getFeature(id),
      listFeatureRuns(id),
      listRequirements(id),
      getArtifacts(id),
      listSpecVersions(id),
      listFeatureRepos(id).catch(() => ({ data: null as any })),
      listFeatureSysreqs(id).catch(() => ({ data: null as any })),
      listReposForLink(true),
    ])
    const nodesMap: Record<number, any[]> = {}
    for (const r of rs || []) {
      const { data } = await getRunNodes(r.id)
      nodesMap[r.id] = data || []
    }
    return { f, rs, reqs, art, sv, fr, srs, ars, nodesMap }
  }, { watchDeps: () => [route.params.pkey, route.params.fkey] })

  watch(pageData, (d) => { if (d) applyPage(d) })

  function applyPage(d: PagePayload) {
    feature.value = d.f
    runs.value = d.rs || []
    nodes.value = d.nodesMap || {}
    requirements.value = d.reqs || []
    artifacts.value = d.art
    specVersions.value = d.sv || []
    featureRepoIds.value = d.fr?.repoIds || []
    sysreqs.value = d.srs || []
    allRepos.value = d.ars || []
    sprintPick.value = d.f?.iteration_id || 0
    ensureSprints() // re-attach dropdown options (silent, all iterations)
    // Group validity: current group → first shard group → legacy group (the shard era focuses shards by default),
    // the view lands on that group's newest version; version increments within a shard, lookups always stay in-group.
    if (!specGroups.value.some((g) => g.srId === specGroupSR.value)) {
      specGroupSR.value = specGroups.value.find((g) => g.srId > 0)?.srId ?? specGroups.value[0]?.srId ?? 0
    }
    syncSpecView()
    if (!runs.value.some((r) => r.id === activeRun.value)) activeRun.value = runs.value[0]?.id ?? null
    consumePendingRun() // ?run= deep link (P1-7 / C3)
    consumePendingSpec() // ?tab=spec&sr= group deep link (§9.4)
  }

  // Re-attach dropdown options: all iterations (_skipProject, exempt from the global switcher's filter; the feature may not be in the currently selected project)
  async function ensureSprints() {
    if (sprints.value.length) return
    try {
      const { data } = await listSprints()
      sprints.value = data || []
    } catch { /* silent: dropdown options retry on next load, don't break the detail page */ }
  }

  // ---------- P1-7 / C3: ?run=<run KEY> deep-links to activeRun and scrolls to the Workflow card ----------
  // Record pending before the page finishes loading; consume it once applyPage has data (the query may arrive before the data).
  // Human-key cutover: the value is the run's WR key, matched against the loaded runs' keys.
  let pendingRunKey = ''
  watch(
    () => route.query.run,
    (q) => {
      const v = Array.isArray(q) ? q[0] : q
      pendingRunKey = typeof v === 'string' && v ? v : ''
      consumePendingRun()
    },
    { immediate: true },
  )

  function consumePendingRun() {
    if (!pendingRunKey) return
    const row = runs.value.find((r) => r.key === pendingRunKey)
    if (!row) return // data not ready; retry after applyPage
    activeRun.value = row.id
    pendingRunKey = ''
    workflowCard.value?.scrollIntoView({ block: 'start', behavior: 'smooth' })
    router.replace({ query: {} })
  }

  // ---------- System requirement → spec group deep link (§9.4: ?tab=spec&sr=<system-requirement KEY>) ----------
  // Entry via jumpEntity(router, 'spec', featureId, title, { sr: srKey }); same pattern as ?run=:
  // the query may arrive before the data; record pending first, consume after applyPage (other query keys preserved).
  // The SR key is resolved to the numeric shard id through the loaded sysreq rows.
  let pendingSpecSRKey = ''
  let pendingTab = ''
  watch(
    () => [route.query.tab, route.query.sr],
    ([t, s]) => {
      const tq = Array.isArray(t) ? t[0] : t
      const sq = Array.isArray(s) ? s[0] : s
      pendingTab = typeof tq === 'string' ? tq : ''
      pendingSpecSRKey = typeof sq === 'string' && sq ? sq : ''
      if (pageData.value) consumePendingSpec()
    },
    { immediate: true },
  )
  function consumePendingSpec() {
    if (!pageData.value) return
    if (pendingTab && tabs.some((x) => x.key === pendingTab)) tab.value = pendingTab
    if (pendingSpecSRKey) {
      const srId = Number(sysreqs.value.find((x) => x.key === pendingSpecSRKey)?.id) || 0
      // Switch only if the group exists (when spec hasn't generated shards yet, land on the default group instead of stalling navigation)
      if (srId > 0 && specGroups.value.some((g) => g.srId === srId)) specGroupSR.value = srId
      syncSpecView()
    }
    if (!pendingTab && !pendingSpecSRKey) return
    pendingTab = ''
    pendingSpecSRKey = ''
    const q = { ...route.query } as Record<string, any>
    delete q.tab
    delete q.sr
    router.replace({ query: q })
  }

  // ---------- Link-chain derived state (moved from the shell with step 6; future homes in the annotations) ----------
  // Entry-level inference source: requirements[].repos (B2 requirement_repos)
  const derivedRepos = computed(() => {
    const m = new Map<number, string>()
    for (const r of requirements.value) {
      for (const rr of r.repos || []) m.set(rr.repo_id, rr.repo_name)
    }
    return m
  })

  function repoNameOf(id: number): string {
    // Prefer the current repo.name (renames take effect immediately); the B2 snapshot name is only a fallback for deleted repos,
    // then the warmed repo key — the bare #id is the last-resort degraded label
    return allRepos.value.find((r) => r.id === id)?.name || derivedRepos.value.get(id) || cachedLabelOf('repo', id)
  }

  // System requirements grouped by repo (§9.3; backend return order preserved; no in-group sorting)
  const sysreqGroups = computed(() => {
    const groups: { repoId: number; repoName: string; items: any[] }[] = []
    const idx = new Map<number, number>()
    for (const sr of sysreqs.value) {
      const rid = sr.repo_id || 0
      if (!idx.has(rid)) {
        idx.set(rid, groups.length)
        groups.push({ repoId: rid, repoName: sr.repo_name || repoNameOf(rid), items: [] })
      }
      groups[idx.get(rid)!].items.push(sr)
    }
    return groups
  })

  function reqAmbiguity(rid: number): string {
    return requirements.value.find((r) => r.id === rid)?.ambiguity || ''
  }

  // Draft-dirty registry (step 12 KeepAlive follow-up): the cached editors mirror
  // their dirty state here because their template refs vanish while deactivated.
  const draftDirty = reactive({ spec: false, plan: false })

  const ctx: FeatureDetailCtx = {
    fid, feature, runs, nodes, requirements, artifacts, specVersions, sysreqs, allRepos, sprints,
    canWrite, canConfirm, canTestCase, deniedText, confirmDeniedText, caseDeniedText,
    loading, error, notFound, load,
    tab, tabs,
    specGroupSR, specViewVer, specView, syncSpecView, specViewSyncTick,
    pageData, activeRun, workflowCard, sprintPick, featureRepoIds,
    specGroups, groupVersions, legacyReadonly,
    derivedRepos, repoNameOf, sysreqGroups, reqAmbiguity,
    draftDirty,
  }
  provide(FeatureDetailKey, ctx)
  return ctx
}
