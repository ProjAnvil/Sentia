// entityKeys — human-key resolution and key-based URL builders (human-key frontend cutover).
// Backend detail endpoints stay numeric-id addressed, while every URL the UI produces must
// carry entity KEYS (P0001/F0007/RP0012…, internal/keys registry). This module owns the
// id→key bridges: one cached list fetch per entity kind per session, a projects bridge over
// the useProject option store, single-run key lookups, and async builders for the nested
// /projects/:pkey/... detail routes. All fetches are _silent + _skipProject — targets may
// live outside the globally selected project, and failures degrade to "unresolved" so
// callers decide between a no-op navigation and a keyword-only fallback.
import { api } from '../api/http'
import { useProject } from '../stores/project'

// ---------- list-backed kinds: id → row caches (one bare-list fetch per kind per session) ----------
export type KeyKind = 'repo' | 'database' | 'testcase' | 'release' | 'sprint' | 'defect' | 'pipeline'

interface KeyRow {
  id: number
  key?: string
  feature_id?: number
}

const LIST_URL: Record<Exclude<KeyKind, 'pipeline'>, string> = {
  repo: '/repos',
  database: '/databases',
  testcase: '/test-cases',
  release: '/releases',
  sprint: '/sprints',
  defect: '/defects',
}

const rowsCache = new Map<KeyKind, Map<number, KeyRow>>()
const rowsInflight = new Map<KeyKind, Promise<void>>()

// The pipelines list is cap-shaped (limit default 100 / max 500): 500 keeps key resolution
// viable for anything but ancient runs — beyond that window the key 404s, same honesty as a
// deleted row.
const PIPELINE_LIMIT = 500

async function loadKind(kind: KeyKind): Promise<void> {
  let rows: KeyRow[]
  if (kind === 'pipeline') {
    const { data } = await api.get('/pipelines', { params: { limit: PIPELINE_LIMIT }, _skipProject: true, _silent: true })
    rows = data?.pipelines || []
  } else {
    const { data } = await api.get(LIST_URL[kind], { _skipProject: true, _silent: true })
    rows = Array.isArray(data) ? data : []
  }
  const m = new Map<number, KeyRow>()
  for (const r of rows || []) if (r && Number.isFinite(Number(r.id))) m.set(Number(r.id), r as KeyRow)
  rowsCache.set(kind, m)
}

async function ensureRows(kind: KeyKind): Promise<Map<number, KeyRow>> {
  const cached = rowsCache.get(kind)
  if (cached) return cached
  let p = rowsInflight.get(kind)
  if (!p) {
    p = loadKind(kind).finally(() => rowsInflight.delete(kind))
    rowsInflight.set(kind, p)
  }
  try {
    await p
  } catch {
    // network/permission failure: nothing cached — the next call retries
  }
  return rowsCache.get(kind) ?? new Map()
}

export async function keyOf(kind: KeyKind, id: number): Promise<string | undefined> {
  const row = (await ensureRows(kind)).get(id)
  return row?.key ? String(row.key) : undefined
}

/** sync cache-only lookup (display fallbacks like Chat citations); undefined when not warmed */
export function cachedKeyOf(kind: KeyKind, id: number): string | undefined {
  const row = rowsCache.get(kind)?.get(id)
  return row?.key ? String(row.key) : undefined
}

/** display label: warmed key first, `#id` last (degraded paths only — the row is gone from every cache) */
export function cachedLabelOf(kind: KeyKind, id: number): string {
  return cachedKeyOf(kind, id) || `#${id}`
}

// ---------- workflow runs: single-run key lookups (the global /runs list projection carries no keys) ----------
const runKeyCache = new Map<number, string>()
const runInflight = new Map<number, Promise<void>>()

export async function runKeyOf(runId: number): Promise<string | undefined> {
  const hit = runKeyCache.get(runId)
  if (hit) return hit
  let p = runInflight.get(runId)
  if (!p) {
    p = (async () => {
      const { data } = await api.get(`/runs/${runId}`, { _silent: true })
      if (data?.key) runKeyCache.set(runId, String(data.key))
    })().finally(() => runInflight.delete(runId))
    runInflight.set(runId, p)
  }
  try {
    await p
  } catch {
    // unresolved: caller keeps its fallback
  }
  return runKeyCache.get(runId)
}

export function cachedRunKeyOf(runId: number): string | undefined {
  return runKeyCache.get(runId)
}

// ---------- features: id → {key, project_id} (GET /features/:id carries both) ----------
export interface FeatureRef {
  id: number
  key: string
  project_id: number
}

const featureRefById = new Map<number, FeatureRef>()
const featureInflight = new Map<number, Promise<void>>()

async function loadFeatureRef(featureId: number): Promise<void> {
  const { data } = await api.get(`/features/${featureId}`, { _silent: true })
  if (data?.key) {
    featureRefById.set(featureId, { id: Number(data.id), key: String(data.key), project_id: Number(data.project_id) })
  }
}

export async function featureRefOf(featureId: number): Promise<FeatureRef | null> {
  const hit = featureRefById.get(featureId)
  if (hit) return hit
  let p = featureInflight.get(featureId)
  if (!p) {
    p = loadFeatureRef(featureId).finally(() => featureInflight.delete(featureId))
    featureInflight.set(featureId, p)
  }
  try {
    await p
  } catch {
    // unresolved → null
  }
  return featureRefById.get(featureId) ?? null
}

export function cachedFeatureRefOf(featureId: number): FeatureRef | null {
  return featureRefById.get(featureId) ?? null
}

// ---------- projects: the useProject option store is the primary source (id+key+name) ----------
export interface ProjectRow {
  id: number
  key: string
  name: string
  group_name?: string
}

let projectsFallback: ProjectRow[] | null = null

export async function projectRows(): Promise<ProjectRow[]> {
  const store = useProject()
  await store.ensureLoaded()
  if (store.projects.length) return store.projects
  // store fetch failed (silent degrade): one direct fallback so navigation still works
  if (projectsFallback) return projectsFallback
  try {
    const { data } = await api.get('/projects', { _silent: true })
    projectsFallback = (Array.isArray(data) ? data : []).map(
      (p: any) => ({ id: Number(p.id), key: String(p.key || ''), name: String(p.name || ''), group_name: p.group_name }),
    )
    return projectsFallback
  } catch {
    return []
  }
}

export async function projectKeyOf(projectId: number): Promise<string | undefined> {
  const hit = (await projectRows()).find((p) => p.id === projectId)
  return hit?.key || undefined
}

export function cachedProjectKeyOf(projectId: number): string | undefined {
  try {
    const hit = useProject().projects.find((p) => p.id === projectId)
    return hit?.key || undefined
  } catch {
    return undefined // no active pinia (defensive): treat as unresolved
  }
}

export async function projectByKey(pkey: string): Promise<ProjectRow | null> {
  return (await projectRows()).find((p) => p.key === pkey) ?? null
}

// ---------- repo detail route: `/materials/repos/:key` → list row ----------
// The bare /repos response is an array of full repo rows (name/url/counts/key),
// fetched with _skipProject so a repo outside the selected project still resolves.
export interface RepoRef { id: number; key: string; [field: string]: any }

/** Resolve a repo human key to its list row. null = unresolvable (404 semantics). */
export async function repoByKey(key: string): Promise<RepoRef | null> {
  const rows = await ensureRows('repo')
  for (const row of rows.values()) {
    if (String(row?.key || '') === key) return row as RepoRef
  }
  return null
}

// ---------- route-param resolution: (pkey, entityKey) → numeric ref ----------
const featureByKeys = new Map<string, FeatureRef>()

/** `/projects/:pkey/features/:fkey` → numeric feature ref; null = unresolvable (404 semantics) */
export async function resolveFeatureByKeys(pkey: string, fkey: string): Promise<FeatureRef | null> {
  const memoKey = `${pkey}/${fkey}`
  const memo = featureByKeys.get(memoKey)
  if (memo) return memo
  const proj = await projectByKey(pkey)
  if (!proj) return null
  const { data } = await api.get('/features', { params: { project_id: proj.id }, _skipProject: true, _silent: true })
  const row = (Array.isArray(data) ? data : []).find((r: any) => String(r?.key || '') === fkey)
  if (!row) return null
  const ref: FeatureRef = { id: Number(row.id), key: fkey, project_id: Number(row.project_id) }
  featureRefById.set(ref.id, ref)
  featureByKeys.set(memoKey, ref)
  return ref
}

export interface DefectRef {
  id: number
  key: string
  feature_id: number
}

/** `/projects/:pkey/defects/:dkey` → numeric defect ref (the project's defect list filtered by key) */
export async function resolveDefectByKeys(pkey: string, dkey: string): Promise<DefectRef | null> {
  const proj = await projectByKey(pkey)
  if (!proj) return null
  const { data } = await api.get('/defects', { params: { project_id: proj.id }, _skipProject: true, _silent: true })
  const row = (Array.isArray(data) ? data : []).find((r: any) => String(r?.key || '') === dkey)
  if (!row) return null
  return { id: Number(row.id), key: dkey, feature_id: Number(row.feature_id) }
}

export interface PipelineRef {
  id: number
  key: string
  feature_id: number
}

/**
 * `/projects/:pkey/pipelines/:plkey` → numeric pipeline ref. The pipeline list carries no
 * project dimension, so the project is verified through the pipeline's feature: a pkey that
 * does not match the feature's project is unresolvable (404 semantics), keeping the nested
 * path honest.
 */
export async function resolvePipelineByKeys(pkey: string, plkey: string): Promise<PipelineRef | null> {
  const byKey = [...(await ensureRows('pipeline')).values()].find((r) => String(r.key || '') === plkey)
  if (!byKey) return null
  const fref = await featureRefOf(Number(byKey.feature_id))
  if (!fref) return null
  const realPkey = await projectKeyOf(fref.project_id)
  if (!realPkey || realPkey !== pkey) return null
  return { id: Number(byKey.id), key: plkey, feature_id: Number(byKey.feature_id) }
}

// ---------- URL builders (all key-shaped; null = unresolved, caller decides the fallback) ----------
function withQuery(path: string, query?: Record<string, string>): string {
  if (!query) return path
  const qs = Object.entries(query)
    .filter(([, v]) => v !== undefined && v !== '')
    .map(([k, v]) => `${k}=${encodeURIComponent(v)}`)
    .join('&')
  return qs ? `${path}?${qs}` : path
}

export async function featureUrl(featureId: number, query?: Record<string, string>): Promise<string | null> {
  const ref = await featureRefOf(featureId)
  if (!ref) return null
  const pkey = await projectKeyOf(ref.project_id)
  if (!pkey) return null
  return withQuery(`/projects/${pkey}/features/${ref.key}`, query)
}

export async function defectUrl(defectId: number, query?: Record<string, string>): Promise<string | null> {
  const row = (await ensureRows('defect')).get(defectId)
  if (!row?.key || !row.feature_id) return null
  const fref = await featureRefOf(Number(row.feature_id))
  if (!fref) return null
  const pkey = await projectKeyOf(fref.project_id)
  if (!pkey) return null
  return withQuery(`/projects/${pkey}/defects/${row.key}`, query)
}

export async function pipelineUrl(pipelineId: number, query?: Record<string, string>): Promise<string | null> {
  const row = (await ensureRows('pipeline')).get(pipelineId)
  if (!row?.key || !row.feature_id) return null
  const fref = await featureRefOf(Number(row.feature_id))
  if (!fref) return null
  const pkey = await projectKeyOf(fref.project_id)
  if (!pkey) return null
  return withQuery(`/projects/${pkey}/pipelines/${row.key}`, query)
}

// ---------- jump/graph entity types → kind mapping (Chat citations, impact surface display) ----------
const TYPE_KIND: Record<string, KeyKind> = {
  repo: 'repo',
  database: 'database',
  testcase: 'testcase',
  release: 'release',
  sprint: 'sprint',
  defect: 'defect',
  pipeline: 'pipeline',
}

const FEATURE_LIKE = new Set(['feature', 'requirement', 'exploration', 'acceptance'])

/** async entity key by jump type ('feature'/'project' included; api/redis_key have none) */
export async function entityKeyOf(type: string, id: number): Promise<string | undefined> {
  if (FEATURE_LIKE.has(type)) return (await featureRefOf(id))?.key
  if (type === 'project') return projectKeyOf(id)
  const kind = TYPE_KIND[type]
  return kind ? keyOf(kind, id) : undefined
}

/** sync cache-only variant — display fallbacks that must not fetch */
export function cachedEntityKeyOf(type: string, id: number): string | undefined {
  if (FEATURE_LIKE.has(type)) return cachedFeatureRefOf(id)?.key
  if (type === 'project') return cachedProjectKeyOf(id)
  const kind = TYPE_KIND[type]
  return kind ? cachedKeyOf(kind, id) : undefined
}
