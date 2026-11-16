// @vitest-environment jsdom
// designRedirects.spec.ts — PH-T3 review fix: the legacy design-page redirects (platform
// hardening §3 rename) must carry the query string over. Deep links like
// /redis-keys?project=3&focus=7 feed consumers that read the query ONCE at mount time
// (Layout's project switcher adoption and the RedisKeys focus/keyword locate). Actual
// vue-router 4 semantics: a redirect DOES inherit the original query and hash when the
// target does not specify its own — the function form in router.ts pins that carry-over
// explicitly (to.query) instead of relying on the implicit inheritance, which is what
// these specs pin. Drives the REAL router instance (the guard passes with a token:
// decideNav falls through for a not-yet-loaded session).
import { describe, expect, it, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import router from '../router'

beforeEach(() => {
  setActivePinia(createPinia()) // the global beforeEach guard calls useAuth()
  localStorage.setItem('sentia_token', 'tok')
})

describe('legacy design-route redirects preserve query', () => {
  // [legacy URL with query, canonical path, expected query]
  const cases: Array<[string, string, Record<string, string>]> = [
    ['/redis-keys?project=3&focus=7', '/design/cache', { project: '3', focus: '7' }],
    ['/enum-designs?project=3&keyword=E2EStatus', '/design/enum', { project: '3', keyword: 'E2EStatus' }],
    ['/database-designs?focus=9&keyword=core', '/design/db', { focus: '9', keyword: 'core' }],
  ]

  it.each(cases)('%s → %s with query intact', async (from, toPath, query) => {
    await router.push(from)
    const route = router.currentRoute.value
    expect(route.path).toBe(toPath)
    expect(route.query).toEqual(query)
  })
})
