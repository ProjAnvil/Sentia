// jump.ts — unified entity → route-target mapping (human-key cutover).
// Router is injected, so a vi.fn() double suffices; entityKeys' async id→key bridges are
// module-mocked — jump.spec owns the resolved keys, no network involved.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import type { Router } from 'vue-router'

const featureUrlMock = vi.fn()
const keyOfMock = vi.fn()
const projectKeyOfMock = vi.fn()

vi.mock('../entityKeys', () => ({
  featureUrl: (...args: unknown[]) => featureUrlMock(...args),
  keyOf: (...args: unknown[]) => keyOfMock(...args),
  projectKeyOf: (...args: unknown[]) => projectKeyOfMock(...args),
}))

import { jumpEntity } from '../jump'

function makeRouter() {
  const push = vi.fn()
  return { router: { push } as unknown as Router, push }
}

describe('jumpEntity', () => {
  let push: ReturnType<typeof vi.fn>
  let router: Router
  beforeEach(() => {
    ;({ router, push } = makeRouter())
    featureUrlMock.mockReset().mockResolvedValue(null)
    keyOfMock.mockReset().mockResolvedValue(undefined)
    projectKeyOfMock.mockReset().mockResolvedValue(undefined)
  })

  it('feature-like types go through featureUrl (nested key route)', async () => {
    featureUrlMock.mockResolvedValue('/projects/P0002/features/F0007')
    for (const type of ['feature', 'requirement', 'exploration', 'acceptance']) {
      push.mockClear()
      await jumpEntity(router, type, 7)
      expect(featureUrlMock).toHaveBeenCalledWith(7)
      expect(push).toHaveBeenCalledWith('/projects/P0002/features/F0007')
    }
  })

  it('unresolvable feature (featureUrl null) is a no-op navigation', async () => {
    await jumpEntity(router, 'feature', 7)
    expect(push).not.toHaveBeenCalled()
  })

  it('spec jumps pass the tab + extra query (sr = system-requirement KEY) through featureUrl', async () => {
    featureUrlMock.mockResolvedValue('/projects/P0002/features/F0007?tab=spec&sr=SR0012')
    await jumpEntity(router, 'spec', 7, undefined, { sr: 'SR0012' })
    expect(featureUrlMock).toHaveBeenCalledWith(7, { tab: 'spec', sr: 'SR0012' })
    expect(push).toHaveBeenCalledWith('/projects/P0002/features/F0007?tab=spec&sr=SR0012')
  })

  it('database/testcase/release/sprint carry ?focus=<key> + keyword', async () => {
    const cases: Array<[string, string]> = [
      ['database', '/materials/databases'],
      ['testcase', '/test-cases'],
      ['release', '/releases'],
      ['sprint', '/sprints'],
    ]
    for (const [type, path] of cases) {
      push.mockClear()
      keyOfMock.mockResolvedValue('K0042')
      await jumpEntity(router, type, 42, 'named')
      expect(push).toHaveBeenCalledWith({ path, query: { focus: 'K0042', keyword: 'named' } })
    }
  })

  it('repo jumps to the detail page by human key, with no keyword', async () => {
    keyOfMock.mockResolvedValue('RP0042')
    await jumpEntity(router, 'repo', 42, 'named')
    expect(push).toHaveBeenCalledWith('/materials/repos/RP0042')
  })

  it('project focuses /materials/projects by key', async () => {
    projectKeyOfMock.mockResolvedValue('P0009')
    await jumpEntity(router, 'project', 9, 'proj')
    expect(push).toHaveBeenCalledWith({ path: '/materials/projects', query: { focus: 'P0009', keyword: 'proj' } })
  })

  it('redis_key keeps the numeric focus (no human key — outside the key registry)', async () => {
    await jumpEntity(router, 'redis_key', 42, 'sess:user')
    expect(push).toHaveBeenCalledWith({ path: '/design/cache', query: { focus: '42', keyword: 'sess:user' } })
  })

  it('unresolved repo key degrades to focus-only list navigation (no keyword prefill)', async () => {
    await jumpEntity(router, 'repo', 42, 'named')
    expect(push).toHaveBeenCalledWith({ path: '/materials/repos', query: { focus: '42' } })
    push.mockClear()
    await jumpEntity(router, 'repo', 42)
    expect(push).toHaveBeenCalledWith({ path: '/materials/repos', query: { focus: '42' } })
  })

  it('api jumps to /apis with keyword only (no focus)', async () => {
    await jumpEntity(router, 'api', 9, 'getUser')
    expect(push).toHaveBeenCalledWith({ path: '/apis', query: { keyword: 'getUser' } })
  })

  it('unknown types are a no-op', async () => {
    await jumpEntity(router, 'bogus', 1, 'x')
    expect(push).not.toHaveBeenCalled()
  })
})
