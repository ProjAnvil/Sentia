// @vitest-environment jsdom
// auth.spec.ts: pins the fetchMe compensating redirect (Review Focus 1 / review
// I3) — an init-state session pulled in after a hard refresh must land on
// /first-login; a normal session must not redirect.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../../api/http', () => ({ api: { get: vi.fn(), post: vi.fn() }, errMsg: vi.fn(() => 'err') }))
vi.mock('../../router', () => ({
  default: { currentRoute: { value: { path: '/' } }, replace: vi.fn() },
}))

import { useAuth } from '../auth'
import { api } from '../../api/http'
import router from '../../router'

function meReturning(user: Record<string, unknown>) {
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) =>
    path === '/auth/me'
      ? Promise.resolve({ data: { user, groups: [], first_run: false } })
      : Promise.resolve({ data: [] }),
  )
}

beforeEach(() => {
  vi.clearAllMocks()
  setActivePinia(createPinia())
  localStorage.setItem('sentia_token', 'tok')
})

describe('auth store fetchMe redirect', () => {
  it('redirects an init-state session to /first-login', async () => {
    meReturning({ id: 1, name: 'Dev', credential_state: 'init' })
    const auth = useAuth()
    await auth.fetchMe()
    expect(router.replace).toHaveBeenCalledWith('/first-login')
  })

  it('does not redirect a normal session', async () => {
    meReturning({ id: 1, name: 'Admin', credential_state: 'normal' })
    const auth = useAuth()
    await auth.fetchMe()
    expect(router.replace).not.toHaveBeenCalled()
  })

  it('does not redirect when already on /first-login', async () => {
    meReturning({ id: 1, name: 'Dev', credential_state: 'init' })
    ;(router.currentRoute as any).value = { path: '/first-login' }
    const auth = useAuth()
    await auth.fetchMe()
    expect(router.replace).not.toHaveBeenCalled()
  })
})
