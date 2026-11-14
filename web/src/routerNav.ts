// Pure route-guard decision table (member onboarding spec UI §1).
// Kept free of pinia/router imports so the guard logic is unit-testable.
//
// Priority: no token -> /login  >  credential_state=init -> /first-login
// > first_run && !dismissed -> /onboard  >  target route.
// credentialState null means "session user not loaded yet" (fresh reload):
// the guard falls through and the auth store's fetchMe applies the
// compensating redirect once the state arrives.
export interface NavContext {
  token: string | null
  credentialState: string | null
  firstRun: boolean
  onboardDismissed: boolean
}

/** Escape routes shared by both interceptors (their own pages + login). */
const INIT_ESCAPES = ['/first-login', '/login']
const ONBOARD_ESCAPES = ['/onboard', '/first-login', '/login']

export function decideNav(toPath: string, ctx: NavContext): string | true {
  if (!ctx.token && toPath !== '/login') return '/login'
  if (ctx.token && ctx.credentialState === 'init' && !INIT_ESCAPES.includes(toPath)) {
    return '/first-login'
  }
  if (
    ctx.token &&
    ctx.firstRun &&
    !ctx.onboardDismissed &&
    !ONBOARD_ESCAPES.includes(toPath)
  ) {
    return '/onboard'
  }
  return true
}

/** localStorage flag written by "maybe later"; re-read per navigation (UI spec §2.1). */
export const ONBOARD_DISMISSED_KEY = 'sentia_onboard_dismissed'

export function onboardDismissed(): boolean {
  return localStorage.getItem(ONBOARD_DISMISSED_KEY) === '1'
}

export function dismissOnboard(): void {
  localStorage.setItem(ONBOARD_DISMISSED_KEY, '1')
}
