// S4.2 RED contract: the KB client must be a thin typed layer over the shared
// api instance from http.ts. Every call below asserts the exact path, HTTP
// method and payload so envelope handling is never bypassed with raw axios.
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}))

vi.mock('./http', () => ({ api: mocks }))

import {
  addKBBase,
  createKBBase,
  discoverKBs,
  getKBStatus,
  listSCVRepos,
  materializeKB,
  rebuildKB,
  removeKBBase,
  setKBSchedule,
  syncKB,
  verifyKB,
} from './kb'

beforeEach(() => {
  vi.clearAllMocks()
  mocks.get.mockResolvedValue({ data: { ok: true } })
  mocks.post.mockResolvedValue({ data: { ok: true } })
  mocks.put.mockResolvedValue({ data: { ok: true } })
  mocks.delete.mockResolvedValue({ data: { ok: true } })
})

describe('KB api client', () => {
  it('discovery uses GET /kb/discover without a project query', async () => {
    await discoverKBs()
    expect(mocks.get, 'discoverKBs must call api.get').toHaveBeenCalledTimes(1)
    expect(mocks.get.mock.calls[0]).toEqual(['/kb/discover'])
  })

  it('SCV discovery uses GET /repos/scv', async () => {
    await listSCVRepos()
    expect(mocks.get.mock.calls[0]).toEqual(['/repos/scv'])
  })

  it('adding a KB POSTs the full base payload', async () => {
    await addKBBase({ project_id: 7, name: 'design', root: '/data/kb', origin: 'manual' })
    expect(mocks.post.mock.calls[0]).toEqual([
      '/kb/bases',
      { project_id: 7, name: 'design', root: '/data/kb', origin: 'manual' },
    ])
  })

  it('standalone creation POSTs only project and name', async () => {
    await createKBBase(9, 'Safe Docs')
    expect(mocks.post.mock.calls[0]).toEqual([
      '/kb/bases/create',
      { project_id: 9, name: 'Safe Docs' },
    ])
  })

  it('removing a KB DELETEs the id-encoded path', async () => {
    await removeKBBase(12)
    expect(mocks.delete.mock.calls[0]).toEqual(['/kb/bases/12'])
  })

  it('rebuild POSTs both project_id and kb_id', async () => {
    await rebuildKB(7, 42)
    expect(mocks.post.mock.calls[0]).toEqual(['/kb/rebuild', { project_id: 7, kb_id: 42 }])
  })

  it('status GETs with the project_id query', async () => {
    await getKBStatus(7)
    expect(mocks.get.mock.calls[0]).toEqual(['/kb/status', { params: { project_id: 7 } }])
  })

  it('sync POSTs the project_id', async () => {
    await syncKB(7)
    expect(mocks.post.mock.calls[0]).toEqual(['/kb/sync', { project_id: 7 }])
  })

  it('schedule PUTs the project_id and minutes', async () => {
    await setKBSchedule(7, 15)
    expect(mocks.put.mock.calls[0]).toEqual(['/kb/schedule', { project_id: 7, minutes: 15 }])
  })

  it('verify POSTs the project_id', async () => {
    await verifyKB(7)
    expect(mocks.post.mock.calls[0]).toEqual(['/kb/verify', { project_id: 7 }])
  })

  it('materialize POSTs the project_id', async () => {
    await materializeKB(7)
    expect(mocks.post.mock.calls[0]).toEqual(['/kb/materialize', { project_id: 7 }])
  })
})
