import { test, expect, type Page } from '@playwright/test'

// API contract for the member-onboarding credential endpoints (spec §6.2/§7.3,
// root-suite layer): generate_password response shape, credential_state
// propagation on login/me, the init-waive / normal-require rule on
// me/credentials, view-endpoint permissions and post-reset closure.
// Runs against the long-lived dev server (demo data); state is created and
// cleaned up per test via uniquely-emailed users.
import { ADMIN, PM } from './helpers'

const MNEMONIC = /^[a-z]+(-[a-z]+){4}$/

async function tokenViaUi(page: Page, email: string, password: string): Promise<string> {
  await page.goto('/login')
  await page.getByPlaceholder('邮箱').fill(email)
  await page.getByPlaceholder('密码').fill(password)
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page.locator('header span.font-semibold')).toBeVisible()
  return page.evaluate(() => localStorage.getItem('sentia_token') || '')
}

test.describe('onboarding credential API', () => {
  test('generate_password creates an init member whose plaintext is view-once', async ({ page }) => {
    const token = await tokenViaUi(page, ADMIN.email, ADMIN.password)
    const auth = { Authorization: `Bearer ${token}` }
    const email = `api-provision-${Date.now()}@test.local`
    let userId = 0

    try {
      const created = await page.request.post('/api/users', {
        headers: auth,
        data: { email, name: 'API Dev', groups: ['development'], is_admin: false, generate_password: true },
      })
      expect(created.status()).toBe(200)
      // Envelope batch (2026-11-17): entity payload is under .data
      const body = (await created.json()).data
      expect(body.initial_password).toMatch(MNEMONIC)
      expect(body.credential_state).toBe('init')
      userId = body.id

      // The audited view endpoint returns the same plaintext while init
      const view = await page.request.get(`/api/users/${userId}/initial-password`, { headers: auth })
      expect(view.status()).toBe(200)
      expect((await view.json()).data.password).toBe(body.initial_password)

      // Review M9: every plaintext view leaves an audit trail (spec §6.2/§6.5)
      const audit = await page.request.get(`/api/audit?entity_type=user&entity_id=${userId}`, { headers: auth })
      expect(audit.status()).toBe(200)
      const entries = ((await audit.json()).data || []) as Array<{ action: string }>
      expect(entries.some((e) => e.action === 'user.initial_password.view')).toBe(true)

      // Non-admin without org:write is denied
      const pmToken = await tokenViaUi(page, PM.email, PM.password)
      const denied = await page.request.get(`/api/users/${userId}/initial-password`, {
        headers: { Authorization: `Bearer ${pmToken}` },
      })
      expect(denied.status()).toBe(403)

      // The member logs in: init state is carried on the session user
      const login = await page.request.post('/api/auth/login', { data: { email, password: body.initial_password } })
      expect(login.status()).toBe(200)
      const loginBody = (await login.json()).data
      expect(loginBody.user.credential_state).toBe('init')

      // Init state waives the old password on self-setup
      const self = await page.request.post('/api/users/me/credentials', {
        headers: { Authorization: `Bearer ${loginBody.token}` },
        data: { name: 'API Dev Renamed', new_password: 'SelfSetPass1' },
      })
      expect(self.status()).toBe(200)

      // New password verifies; state is normal; the plaintext is closed
      const relogin = await page.request.post('/api/auth/login', { data: { email, password: 'SelfSetPass1' } })
      expect(relogin.status()).toBe(200)
      const member = (await relogin.json()).data
      expect(member.user.credential_state).toBe('normal')

      const closed = await page.request.get(`/api/users/${userId}/initial-password`, { headers: auth })
      expect(closed.status()).toBe(404)
      expect((await closed.json()).code).toBe('USER_INITIAL_PASSWORD_UNAVAILABLE')

      // Normal state requires the old password for further self-changes
      const noOld = await page.request.post('/api/users/me/credentials', {
        headers: { Authorization: `Bearer ${member.token}` },
        data: { name: 'API Dev Renamed', new_password: 'AnotherPass1' },
      })
      expect(noOld.status()).toBe(401)
      expect((await noOld.json()).code).toBe('AUTH_INVALID_CREDENTIALS')
    } finally {
      if (userId) await page.request.delete(`/api/users/${userId}`, { headers: auth })
    }
  })

  test('manual weak passwords are rejected with USER_PASSWORD_TOO_WEAK', async ({ page }) => {
    const token = await tokenViaUi(page, ADMIN.email, ADMIN.password)
    const resp = await page.request.post('/api/users', {
      headers: { Authorization: `Bearer ${token}` },
      data: { email: `api-weak-${Date.now()}@test.local`, name: 'Weak', groups: ['testing'], is_admin: false, password: 'weak' },
    })
    expect(resp.status()).toBe(400)
    expect((await resp.json()).code).toBe('USER_PASSWORD_TOO_WEAK')
  })

  test('admin reset reissues an initial password (state back to init)', async ({ page }) => {
    const token = await tokenViaUi(page, ADMIN.email, ADMIN.password)
    const auth = { Authorization: `Bearer ${token}` }
    const email = `api-reset-${Date.now()}@test.local`

    const created = await page.request.post('/api/users', {
      headers: auth,
      data: { email, name: 'Reset QA', groups: ['testing'], is_admin: false, generate_password: true },
    })
    const user = (await created.json()).data
    try {
      const reset = await page.request.post(`/api/users/${user.id}/password`, {
        headers: auth,
        data: { generate_password: true },
      })
      expect(reset.status()).toBe(200)
      const resetBody = (await reset.json()).data
      expect(resetBody.initial_password).toMatch(MNEMONIC)
      expect(resetBody.initial_password).not.toBe(user.initial_password)

      const view = await page.request.get(`/api/users/${user.id}/initial-password`, { headers: auth })
      expect((await view.json()).data.password).toBe(resetBody.initial_password)
    } finally {
      await page.request.delete(`/api/users/${user.id}`, { headers: auth })
    }
  })
})
