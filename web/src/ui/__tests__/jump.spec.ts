// jump.ts — unified entity → route-target mapping (task 6).
// Router is injected, so a vi.fn() double suffices; no vue-router runtime needed.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import type { Router } from 'vue-router'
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
  })

  it('feature-like types go to /features/:id', () => {
    for (const type of ['feature', 'requirement', 'exploration', 'acceptance']) {
      push.mockClear()
      jumpEntity(router, type, 7)
      expect(push).toHaveBeenCalledWith('/features/7')
    }
  })

  it('spec jumps to the feature detail spec tab, merging extra queries', () => {
    jumpEntity(router, 'spec', 7, undefined, { sr: '12' })
    expect(push).toHaveBeenCalledWith({
      path: '/features/7',
      query: { tab: 'spec', sr: '12' },
    })
    jumpEntity(router, 'spec', 8)
    expect(push).toHaveBeenCalledWith({ path: '/features/8', query: { tab: 'spec' } })
  })

  it('repo/database/redis_key/testcase/release/sprint/project carry focus + keyword', () => {
    const cases: Array<[string, string]> = [
      ['repo', '/materials/repos'],
      ['database', '/materials/databases'],
      ['redis_key', '/design/cache'],
      ['testcase', '/test-cases'],
      ['release', '/releases'],
      ['sprint', '/sprints'],
      ['project', '/materials/projects'],
    ]
    for (const [type, path] of cases) {
      push.mockClear()
      jumpEntity(router, type, 42, 'named')
      expect(push).toHaveBeenCalledWith({
        path,
        query: { focus: '42', keyword: 'named' },
      })
    }
  })

  it('keyword falls back to String(id) when no name is given', () => {
    jumpEntity(router, 'repo', 42)
    expect(push).toHaveBeenCalledWith({
      path: '/materials/repos',
      query: { focus: '42', keyword: '42' },
    })
  })

  it('api jumps to /apis with keyword only (no focus)', () => {
    jumpEntity(router, 'api', 9, 'getUser')
    expect(push).toHaveBeenCalledWith({ path: '/apis', query: { keyword: 'getUser' } })
    jumpEntity(router, 'api', 9)
    expect(push).toHaveBeenCalledWith({ path: '/apis', query: { keyword: '9' } })
  })

  it('unknown types are a no-op', () => {
    jumpEntity(router, 'bogus', 1, 'x')
    expect(push).not.toHaveBeenCalled()
  })
})
