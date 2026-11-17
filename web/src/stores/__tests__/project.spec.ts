// project.spec.ts — human-key cutover boundary coverage of the global project store:
// cold-start init (?project=<key> beats localStorage; legacy numeric values are treated as
// absent), the localStorage id↔key mapping cache (malformed rows filtered), key→id
// re-resolution on option load (stale keys fall back to all-projects), setProject without
// loaded options, and setProjectByKey on a cold cache.
// The store runs a one-shot init IIFE at import; tests that target init re-import the
// module through vi.resetModules after seeding localStorage.
// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const apiGet = vi.fn()
vi.mock('../../api/http', () => ({
  api: { get: (...args: unknown[]) => apiGet(...args) },
}))

async function fresh() {
  vi.resetModules()
  const m = await import('../project')
  const http = await import('../../api/http')
  ;(http.api.get as any) = apiGet
  return m
}

const PROJECTS = [
  { id: 1, key: 'P0001', name: 'Jiade' },
  { id: 2, key: 'P0002', name: 'Other' },
]

function serveProjects(rows: unknown = PROJECTS) {
  apiGet.mockReset()
  apiGet.mockImplementation(() => Promise.resolve({ data: rows }))
}

beforeEach(() => {
  setActivePinia(createPinia())
  localStorage.clear()
  apiGet.mockReset()
})

describe('project store — cold-start init', () => {
  it('a saved key resolves its numeric id synchronously through the mapping cache', async () => {
    localStorage.setItem('sentia_project', 'P0002')
    localStorage.setItem('sentia_projects_cache', JSON.stringify(PROJECTS))
    const m = await fresh()
    expect(m.currentProjectKey.value).toBe('P0002')
    expect(m.currentProjectId.value).toBe(2)
  })

  it('legacy numeric persistence is treated as absent (all projects), never a phantom scope', async () => {
    localStorage.setItem('sentia_project', '3') // pre-cutover format
    const m = await fresh()
    expect(m.currentProjectKey.value).toBe('')
    expect(m.currentProjectId.value).toBe(0)
    expect(localStorage.getItem('sentia_project')).toBe('3') // untouched garbage, not rewritten
  })

  it('a saved key with an empty cache sets the key only; the id resolves once options load', async () => {
    localStorage.setItem('sentia_project', 'P0001')
    const m = await fresh()
    expect(m.currentProjectKey.value).toBe('P0001')
    expect(m.currentProjectId.value).toBe(0) // unknown until the option list lands
    serveProjects()
    await m.useProject().ensureLoaded()
    expect(m.currentProjectId.value).toBe(1)
  })
})

describe('project store — key→id re-resolution', () => {
  it('ensureLoaded drops a stale key (deleted project) back to all-projects and clears persistence', async () => {
    const m = await fresh()
    m.useProject().setProjectByKey('P0009') // not in the option list nor cache
    serveProjects()
    await m.useProject().ensureLoaded()
    expect(m.currentProjectKey.value).toBe('')
    expect(m.currentProjectId.value).toBe(0)
    expect(localStorage.getItem('sentia_project')).toBeNull()
  })

  it('malformed cache rows are filtered (bad JSON / non-key shapes never resolve an id)', async () => {
    localStorage.setItem('sentia_project', 'P0002')
    localStorage.setItem('sentia_projects_cache', JSON.stringify([
      { id: 'x', key: 'P0002' }, // non-numeric id
      { id: 2, key: '2' }, // legacy numeric key shape
    ]))
    const m = await fresh()
    expect(m.currentProjectKey.value).toBe('P0002')
    expect(m.currentProjectId.value).toBe(0) // no trustworthy mapping → unscoped until load
  })
})

describe('project store — selection writers', () => {
  it('setProject persists the KEY once options are loaded; without options the write is deferred', async () => {
    const m = await fresh()
    const store = m.useProject()
    // options not loaded yet: the numeric selection holds, nothing bogus persisted
    store.setProject(1)
    expect(m.currentProjectId.value).toBe(1)
    expect(m.currentProjectKey.value).toBe('')
    expect(localStorage.getItem('sentia_project')).toBeNull()
    // options land: re-select resolves and persists the key
    serveProjects()
    await store.ensureLoaded()
    store.setProject(1)
    expect(m.currentProjectKey.value).toBe('P0001')
    expect(localStorage.getItem('sentia_project')).toBe('P0001')
    // 0 = all projects: clears both shapes
    store.setProject(0)
    expect(m.currentProjectId.value).toBe(0)
    expect(localStorage.getItem('sentia_project')).toBeNull()
  })

  it('setProjectByKey rejects non-key shapes outright', async () => {
    const m = await fresh()
    const store = m.useProject()
    store.setProjectByKey('3')
    store.setProjectByKey('')
    store.setProjectByKey('p0001') // lowercase: not the canonical issued shape
    expect(m.currentProjectKey.value).toBe('')
    expect(m.currentProjectId.value).toBe(0)
  })
})
