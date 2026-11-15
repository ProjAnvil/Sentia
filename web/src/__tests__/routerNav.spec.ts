// routerNav.spec.ts: pure decision table for the route guard
// (onboarding spec UI §1 — priority: no-token > init > first-run-onboard).
import { describe, expect, it } from 'vitest'
import { decideNav, type NavContext } from '../routerNav'

const base: NavContext = {
  token: 't',
  credentialState: 'normal',
  firstRun: false,
  onboardDismissed: false,
}

describe('decideNav', () => {
  it('sends anonymous visitors to /login', () => {
    expect(decideNav('/features', { ...base, token: null })).toBe('/login')
  })

  it('lets anonymous visitors stay on /login', () => {
    expect(decideNav('/login', { ...base, token: null })).toBe(true)
  })

  it('forces init-state users onto /first-login from anywhere else', () => {
    const ctx = { ...base, credentialState: 'init' }
    expect(decideNav('/', ctx)).toBe('/first-login')
    expect(decideNav('/settings/org', ctx)).toBe('/first-login')
  })

  it('lets init-state users stay on /first-login and /login', () => {
    const ctx = { ...base, credentialState: 'init' }
    expect(decideNav('/first-login', ctx)).toBe(true)
    expect(decideNav('/login', ctx)).toBe(true)
  })

  it('first_run redirects to /onboard until dismissed', () => {
    const ctx = { ...base, firstRun: true }
    expect(decideNav('/', ctx)).toBe('/onboard')
    expect(decideNav('/onboard', ctx)).toBe(true)
  })

  it('dismissed first_run does not redirect', () => {
    expect(decideNav('/', { ...base, firstRun: true, onboardDismissed: true })).toBe(true)
  })

  it('init state outranks first_run', () => {
    expect(decideNav('/', { ...base, credentialState: 'init', firstRun: true })).toBe('/first-login')
  })

  it('onboard step is reachable from first-login guard escape routes', () => {
    const ctx = { ...base, firstRun: true }
    expect(decideNav('/first-login', ctx)).toBe(true)
    expect(decideNav('/login', ctx)).toBe(true)
  })

  it('unknown credential state (not yet loaded) falls through', () => {
    expect(decideNav('/features', { ...base, credentialState: null, firstRun: false })).toBe(true)
  })
})

// Stale-chunk detection (review final I-1): after a deploy swaps the asset set, lazy-route
// imports fail with browser-native messages AND vite's preload wrapper message — the CSS
// variant is the most common one here because every view SFC ships styles.
import { isStaleChunkError } from '../routerNav'

describe('isStaleChunkError', () => {
  it.each([
    'Failed to fetch dynamically imported module: https://x/app/assets/FeatureDetail-old.js',
    'Importing a module script failed.',
    'Unable to preload CSS for /assets/FeatureDetail-old.css',
    'error loading dynamically imported module',
  ])('matches stale-chunk message: %s', (msg) => {
    expect(isStaleChunkError(msg)).toBe(true)
  })

  it('does not match ordinary errors', () => {
    expect(isStaleChunkError('Network Error')).toBe(false)
    expect(isStaleChunkError('Request failed with status code 500')).toBe(false)
    expect(isStaleChunkError('')).toBe(false)
  })
})

// Stale-chunk reload loop guard (batch-1 final M-4): a persistently broken deployment
// must not make onError reload forever — budget of 3 per sessionStorage lifetime,
// then the fallback stops (the page shows whatever error it can).
import { bumpStaleReloadCount, STALE_RELOAD_LIMIT } from '../routerNav'

describe('stale reload budget', () => {
  it('increments and reports remaining budget', () => {
    const store = new Map<string, string>()
    const s = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    }
    expect(bumpStaleReloadCount(s)).toBe(1)
    expect(bumpStaleReloadCount(s)).toBe(2)
    expect(bumpStaleReloadCount(s)).toBe(3)
    expect(bumpStaleReloadCount(s)).toBe(4) // over budget — caller checks against LIMIT
    expect(STALE_RELOAD_LIMIT).toBe(3)
  })
})
