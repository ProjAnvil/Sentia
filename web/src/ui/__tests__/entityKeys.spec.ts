// entityKeys.spec.ts — human-key cutover boundary coverage for the id↔key bridge:
// route-param resolution (hit / wrong project / unknown key), URL builders (broken chain →
// null), cache-only fallbacks, retry-after-failure, and the store-vs-direct-fetch project
// rows path. api/http is module-mocked (param-aware list mocks); the real pinia store runs.
// entityKeys holds module-level caches, so each test re-imports it through vi.resetModules
// for isolation.
// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const apiGet = vi.fn()
vi.mock('../../api/http', () => ({
  api: { get: (...args: unknown[]) => apiGet(...args) },
  errMsg: vi.fn(),
}))

import { useProject, currentProjectId, currentProjectKey } from '../../stores/project'

async function fresh() {
  vi.resetModules()
  const m = await import('../entityKeys')
  const http = await import('../../api/http')
  ;(http.api.get as any) = apiGet
  return m
}

type Route = unknown | ((cfg: any) => unknown)

// Routes may be plain payloads or param-aware functions: list endpoints mock the server's
// project_id / feature filtering so the resolution logic sees realistic envelopes.
function serve(routes: Record<string, Route>) {
  apiGet.mockReset()
  apiGet.mockImplementation((url: string, cfg?: any) => {
    for (const k of Object.keys(routes)) {
      if (url === k || url.startsWith(k + '?') || url.startsWith(k + '/')) {
        const v = routes[k]
        const payload = typeof v === 'function' ? (v as (c: any) => unknown)(cfg) : v
        return payload instanceof Error ? Promise.reject(payload) : Promise.resolve({ data: payload })
      }
    }
    return Promise.resolve({ data: [] })
  })
}

const PROJECTS = [
  { id: 1, key: 'P0001', name: 'Jiade' },
  { id: 2, key: 'P0002', name: 'Other' },
]
const FEATURES = [
  { id: 7, key: 'F0007', project_id: 1 },
  { id: 8, key: 'F0008', project_id: 2 },
]

beforeEach(() => {
  setActivePinia(createPinia())
  localStorage.clear()
  currentProjectId.value = 0
  currentProjectKey.value = ''
})

describe('entityKeys — project resolution', () => {
  it('projectRows prefers the option store; the direct fetch is the fallback when the store stays empty', async () => {
    const m = await fresh()
    serve({ '/projects': new Error('store fetch failed') })
    // ensureLoaded swallows the failure → store empty → the fallback path issues its own GET
    expect(await m.projectRows()).toEqual([])
    serve({ '/projects': PROJECTS })
    const again = await m.projectRows()
    expect(again.map((p: any) => p.key)).toEqual(['P0001', 'P0002'])
    expect(await m.projectKeyOf(2)).toBe('P0002')
    expect(await m.projectByKey('P0001')).toMatchObject({ id: 1, key: 'P0001' })
    expect(await m.projectByKey('P9999')).toBeNull()
  })

  it('cachedProjectKeyOf reads the loaded store without fetching', async () => {
    const m = await fresh()
    // after resetModules the store entityKeys uses is the fresh-module instance — load THAT one
    const { useProject: useFreshProject } = await import('../../stores/project')
    serve({ '/projects': PROJECTS })
    await useFreshProject().ensureLoaded()
    expect(m.cachedProjectKeyOf(1)).toBe('P0001')
    expect(m.cachedProjectKeyOf(99)).toBeUndefined()
    expect(apiGet).toHaveBeenCalledTimes(1)
  })
})

describe('entityKeys — route-param resolution (404 semantics)', () => {
  it('resolveFeatureByKeys: hit resolves the numeric ref; wrong pkey and unknown fkey are null', async () => {
    const m = await fresh()
    serve({
      '/projects': PROJECTS,
      // server-side project filter: P0002's list carries only its own feature
      '/features': (cfg: any) => FEATURES.filter((f) => f.project_id === Number(cfg?.params?.project_id)),
    })
    expect(await m.resolveFeatureByKeys('P0001', 'F0007')).toMatchObject({ id: 7, key: 'F0007', project_id: 1 })
    // feature F0007 exists but lives under another project: the nested path must NOT resolve
    expect(await m.resolveFeatureByKeys('P0002', 'F0007')).toBeNull()
    expect(await m.resolveFeatureByKeys('P0001', 'F9999')).toBeNull()
    expect(await m.resolveFeatureByKeys('P9999', 'F0007')).toBeNull()
  })

  it('resolveDefectByKeys rides the project-filtered defect list; resolvePipelineByKeys verifies pkey through the feature chain', async () => {
    const m = await fresh()
    serve({
      '/projects': PROJECTS,
      '/defects': (cfg: any) => (Number(cfg?.params?.project_id) === 1 ? [{ id: 3, key: 'DF0003', feature_id: 7 }] : []),
      '/pipelines': { pipelines: [{ id: 4, key: 'PL0004', feature_id: 7 }] },
      '/features/7': { id: 7, key: 'F0007', project_id: 1 },
    })
    expect(await m.resolveDefectByKeys('P0001', 'DF0003')).toMatchObject({ id: 3, key: 'DF0003' })
    expect(await m.resolveDefectByKeys('P0002', 'DF0003')).toBeNull()
    expect(await m.resolvePipelineByKeys('P0001', 'PL0004')).toMatchObject({ id: 4, key: 'PL0004' })
    // pkey mismatch with the pipeline's feature chain → null even though the key exists
    expect(await m.resolvePipelineByKeys('P0002', 'PL0004')).toBeNull()
  })
})

describe('entityKeys — URL builders', () => {
  it('featureUrl/defectUrl/pipelineUrl assemble the nested route; broken chains resolve null', async () => {
    const m = await fresh()
    serve({
      '/projects': PROJECTS,
      '/features/7': { id: 7, key: 'F0007', project_id: 1 },
      '/defects': [{ id: 3, key: 'DF0003', feature_id: 7 }],
      '/pipelines': { pipelines: [{ id: 4, key: 'PL0004', feature_id: 7 }] },
    })
    expect(await m.featureUrl(7, { tab: 'spec' })).toBe('/projects/P0001/features/F0007?tab=spec')
    expect(await m.defectUrl(3)).toBe('/projects/P0001/defects/DF0003')
    expect(await m.pipelineUrl(4)).toBe('/projects/P0001/pipelines/PL0004')
    // chains broken at each link → null (the caller decides the no-op), never a malformed URL
    expect(await m.defectUrl(99)).toBeNull()
    expect(await m.pipelineUrl(99)).toBeNull()
    // empty query values are dropped, not emitted as ?tab=
    expect(await m.featureUrl(7, { tab: '' })).toBe('/projects/P0001/features/F0007')
  })
})

describe('entityKeys — caches and fallbacks', () => {
  it('keyOf caches one list fetch per kind; a failed load retries on the next call', async () => {
    const m = await fresh()
    let fail = true
    apiGet.mockReset()
    apiGet.mockImplementation((url: string) => {
      if (url === '/test-cases') {
        if (fail) return Promise.reject(new Error('net down'))
        return Promise.resolve({ data: [{ id: 5, key: 'TC0005' }] })
      }
      return Promise.resolve({ data: [] })
    })
    expect(await m.keyOf('testcase', 5)).toBeUndefined()
    fail = false
    expect(await m.keyOf('testcase', 5)).toBe('TC0005')
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/test-cases')).toHaveLength(2)
    expect(m.cachedKeyOf('testcase', 5)).toBe('TC0005')
    expect(m.cachedLabelOf('testcase', 99)).toBe('#99') // never-warmed row degrades to #id
  })

  it('runKeyOf: one GET per run id, memoized; failures resolve undefined', async () => {
    const m = await fresh()
    serve({ '/runs': new Error('boom') })
    expect(await m.runKeyOf(11)).toBeUndefined()
    serve({ '/runs/11': { id: 11, key: 'WR0011' } })
    expect(await m.runKeyOf(11)).toBe('WR0011')
    expect(await m.runKeyOf(11)).toBe('WR0011') // memo hit: no third fetch
    expect(m.cachedRunKeyOf(11)).toBe('WR0011')
  })

  it('repoByKey resolves a human key against the cached bare /repos rows; unknown keys are 404 semantics', async () => {
    const m = await fresh()
    serve({
      '/repos': [
        { id: 42, key: 'RP0042', name: 'core', url: '/tmp/core' },
        { id: 43, key: 'RP0043', name: 'edge', url: '/tmp/edge' },
      ],
    })
    expect(await m.repoByKey('RP0042')).toMatchObject({ id: 42, key: 'RP0042', name: 'core' })
    expect(await m.repoByKey('RP0043')).toMatchObject({ id: 43 })
    expect(await m.repoByKey('RP9999')).toBeNull()
    // one list fetch backs all three lookups, and the fetch bypasses project scoping
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/repos')).toHaveLength(1)
    expect(apiGet.mock.calls.find(([u]: any[]) => u === '/repos')?.[1]).toMatchObject({ _skipProject: true, _silent: true })
  })

  it('featureRefOf memoizes; entityKeyOf maps jump types (feature-like/project/kind), cache-only variant never fetches', async () => {
    const m = await fresh()
    serve({
      '/projects': PROJECTS,
      '/features/7': { id: 7, key: 'F0007', project_id: 1 },
    })
    const ref = await m.featureRefOf(7)
    expect(ref).toMatchObject({ id: 7, key: 'F0007' })
    expect(m.cachedFeatureRefOf(7)).toMatchObject({ id: 7 })
    // api requirement rows resolve through the feature bridge too
    expect(await m.entityKeyOf('requirement', 7)).toBe('F0007')
    expect(await m.entityKeyOf('project', 1)).toBe('P0001')
    expect(await m.entityKeyOf('bogus', 1)).toBeUndefined()
    // cache-only: a repo id never warmed stays undefined (no fetch fired)
    const before = apiGet.mock.calls.length
    expect(m.cachedEntityKeyOf('repo', 42)).toBeUndefined()
    expect(apiGet.mock.calls.length).toBe(before)
  })
})
