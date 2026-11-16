// @vitest-environment jsdom
// useGroupAttach.spec.ts — platform hardening T5: the group-attach write-back
// switches from one PUT per repo to the single-transaction batch endpoint
// PUT /repos/groups-batch {changes:[{repo_id,group_ids}]}. The symmetric
// difference that decides WHICH repos change is untouched (P1-2 §A1 semantics);
// only the transport collapses. Ordered-log guards:
//   - saveGroupAttach: ONE GET /repo-groups + ONE batch PUT, change order kept
//     (detach in mapping order first, then attach in pick order), other groups'
//     links never appear in the payload;
//   - failure is all-or-nothing client-side too: one PUT attempt, no retry fan-out;
//   - attachNewGroup: the per-repo GET+PUT loop becomes ONE mapping fetch + ONE
//     batch PUT appending the new gid to each picked repo's current groups.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises } from '@vue/test-utils'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn(), patch: vi.fn() },
  errMsg: vi.fn(),
}))

import { api } from '../../api/http'
import { saveGroupAttach, attachNewGroup } from '../useGroupAttach'

const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

let repoGroups: { repo_id: number; group_id: number }[] = []
let callLog: string[] = []
let putShouldFail = false

beforeEach(() => {
  vi.clearAllMocks()
  repoGroups = [
    { repo_id: 2, group_id: 7 }, // attached to the edited group G7
    { repo_id: 3, group_id: 9 }, // ANOTHER group's link — must never appear in a change
  ]
  callLog = []
  putShouldFail = false
  apiGet.mockImplementation((url: string) => {
    callLog.push(`GET ${url}`)
    if (url === '/repo-groups') return Promise.resolve({ data: repoGroups })
    return Promise.resolve({ data: { groupIds: [] } })
  })
  apiPut.mockImplementation((url: string, body: any) => {
    callLog.push(`PUT ${url} ${JSON.stringify(body)}`)
    return putShouldFail ? Promise.reject(new Error('boom')) : Promise.resolve({ data: {} })
  })
})

describe('saveGroupAttach — single batch PUT (platform hardening T5)', () => {
  it('symmetric difference becomes ONE batch call; order: detach (mapping order) then attach (pick order)', async () => {
    const progress: [number, number][] = []
    const res = await saveGroupAttach(7, [1, 5], { onProgress: (done, total) => progress.push([done, total]) })
    await flushPromises()
    expect(res).toEqual({ ok: true, done: 3 })
    expect(callLog).toEqual([
      'GET /repo-groups',
      'PUT /repos/groups-batch {"changes":[{"repo_id":2,"group_ids":[]},{"repo_id":1,"group_ids":[7]},{"repo_id":5,"group_ids":[7]}]}',
    ])
    expect(progress).toEqual([[0, 3], [3, 3]])
  })

  it('no affected repos: zero PUTs, ok with done=0', async () => {
    const res = await saveGroupAttach(7, [2]) // current attach == selection
    expect(res).toEqual({ ok: true, done: 0 })
    expect(callLog).toEqual(['GET /repo-groups'])
  })

  it('failure is all-or-nothing: ONE PUT attempt, {ok:false, done:0}, no per-repo fallback', async () => {
    putShouldFail = true
    const res = await saveGroupAttach(7, [1])
    expect(res).toEqual({ ok: false, done: 0 })
    expect(callLog).toEqual([
      'GET /repo-groups',
      'PUT /repos/groups-batch {"changes":[{"repo_id":2,"group_ids":[]},{"repo_id":1,"group_ids":[7]}]}',
    ])
  })
})

describe('attachNewGroup — mapping fetch + ONE batch PUT', () => {
  // A NEW group has no attachments yet, so the fixture's G7 links belong to other
  // groups' state; the new gid here is 42.
  it('appends the new gid to each picked repo (other groups kept); returns the written count', async () => {
    const n = await attachNewGroup(42, [1, 2, 3])
    expect(n).toBe(3)
    expect(callLog).toEqual([
      'GET /repo-groups',
      'PUT /repos/groups-batch {"changes":[{"repo_id":1,"group_ids":[42]},{"repo_id":2,"group_ids":[7,42]},{"repo_id":3,"group_ids":[9,42]}]}',
    ])
  })

  it('an already-attached repo still gets its idempotent full write-back (per-repo parity)', async () => {
    repoGroups.push({ repo_id: 1, group_id: 42 }) // raced attach already landed
    const n = await attachNewGroup(42, [1])
    expect(n).toBe(1)
    expect(callLog).toEqual([
      'GET /repo-groups',
      'PUT /repos/groups-batch {"changes":[{"repo_id":1,"group_ids":[42]}]}',
    ])
  })

  it('empty pick list writes nothing', async () => {
    const n = await attachNewGroup(42, [])
    expect(n).toBe(0)
    expect(callLog).toEqual(['GET /repo-groups'])
  })

  it('mapping fetch or PUT failure returns null (caller keeps its retry UX)', async () => {
    putShouldFail = true
    expect(await attachNewGroup(42, [1])).toBeNull()
    putShouldFail = false
    apiGet.mockRejectedValueOnce(new Error('net'))
    expect(await attachNewGroup(42, [1])).toBeNull()
  })
})
