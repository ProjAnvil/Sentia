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
