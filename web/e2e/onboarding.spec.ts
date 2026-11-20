import { test, expect, type Page } from '@playwright/test'
import { unwrap } from './helpers'

// Member onboarding mainline (spec §9 e2e 主线) against the COLD empty-db
// instance (webServer #2): wizard appears on first login → skip → provision by
// role → plaintext rows → member forced through /first-login → status flips.
// Selectors: data-testid + getByRole only (e2e red line).
const COLD = 'http://127.0.0.1:8400'
const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin' }
const MNEMONIC = /^[a-z]+(-[a-z]+){4}$/

test.use({ baseURL: COLD })

// State isolation without a fresh db: delete every non-admin member so
// first_run returns to true for the specs that run after (review M8 — runs
// in finally so a mid-test failure no longer cascades into later specs).
async function cleanupNonAdmins(page: Page) {
  const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
  if (!token) return
  const headers = { Authorization: `Bearer ${token}` }
  const list = await page.request.get(`${COLD}/api/users`, { headers })
  for (const u of (await unwrap(list)) as Array<{ id: number; is_admin: boolean }>) {
    if (!u.is_admin) await page.request.delete(`${COLD}/api/users/${u.id}`, { headers })
  }
}

async function loginRaw(page: Page, email: string, password: string) {
  await page.goto('/login')
  await page.getByPlaceholder('邮箱').fill(email)
  await page.getByPlaceholder('密码').fill(password)
  await page.getByRole('button', { name: '登录' }).click()
  // Wait until the SPA navigation settles (dashboard/onboard/first-login),
  // so subsequent goto() calls don't race the session being persisted.
  await page.waitForURL(/\/$|\/onboard|\/first-login/)
}

test.describe('member onboarding cold start', () => {
  test('admin first login lands on /onboard; skip defers to members page', async ({ page }) => {
    await loginRaw(page, ADMIN.email, ADMIN.password)
    await expect(page.getByTestId('onboard-page')).toBeVisible()
    await expect(page).toHaveURL(/\/onboard$/)

    await page.getByTestId('onboard-skip').click()
    await expect(page).toHaveURL(/\/$/)
  })

  test('preset flow: provision, plaintext rows, summary, member first-login, badge flip', async ({ page, browser }) => {
    await loginRaw(page, ADMIN.email, ADMIN.password)
    await expect(page.getByTestId('onboard-page')).toBeVisible()

    try {
      // Enter the preset branch
      await page.getByTestId('onboard-option-preset-cta').click()
      await expect(page.getByTestId('preset-grid')).toBeVisible()

      // Provision a developer (card carries development + architect)
      await page.getByTestId('preset-email-input-development').fill('dev-member@cold.test')
      await page.getByTestId('preset-provision-development').click()
      const row0 = page.getByTestId('preset-created-row-0')
      await expect(row0).toBeVisible()
      await expect(page.getByTestId('preset-password-0')).toHaveText(MNEMONIC)
      const devPassword = await page.getByTestId('preset-password-0').textContent()
      expect(devPassword).toBeTruthy()

      // Provision a QA member too, then finish to the summary
      await page.getByTestId('preset-email-input-testing').fill('qa-member@cold.test')
      await page.getByTestId('preset-provision-testing').click()
      await expect(page.getByTestId('preset-created-row-1')).toBeVisible()
      await page.getByTestId('preset-finish').click()

      await expect(page.getByTestId('preset-result')).toBeVisible()
      await expect(page.getByTestId('preset-result-row-0')).toBeVisible()
      await expect(page.getByTestId('preset-result-row-1')).toBeVisible()
      await expect(page.getByTestId('preset-result-password-0')).toHaveText(MNEMONIC)

      // Members pane (2026-11-20 org redo): the init-state member row carries the
      // warning credential chip with a one-time view affordance
      await page.getByTestId('preset-result-go-org').click()
      await expect(page.getByTestId('org-members-pane')).toBeVisible()
      const devRow = page.locator('[data-testid^="org-user-row-"]', { hasText: 'dev-member@cold.test' })
      await expect(devRow.getByTestId(/^org-credential-status-\d+$/)).toHaveText('待首次设置')

      // The member signs in on a separate browser context (own localStorage) and
      // is forced to /first-login
      const memberCtx = await browser.newContext({ baseURL: COLD })
      const memberPage = await memberCtx.newPage()
      await loginRaw(memberPage, 'dev-member@cold.test', devPassword!)
      await expect(memberPage).toHaveURL(/\/first-login$/)
      await expect(memberPage.getByTestId('firstlogin-page')).toBeVisible()

      // Complete setup: new name + own password (old password waived in init state)
      await memberPage.getByTestId('firstlogin-name-input').fill('Cold Dev')
      await memberPage.getByTestId('firstlogin-password-input').fill('BrandNewPass1')
      await memberPage.getByTestId('firstlogin-confirm-input').fill('BrandNewPass1')
      await memberPage.getByTestId('firstlogin-submit').click()
      await expect(memberPage).toHaveURL(/\/$/)
      await memberCtx.close()

      // Admin view: the chip disappears once the state leaves init, and the
      // plaintext endpoint is closed (the pane renders the chip for init only)
      await page.reload()
      await expect(page.getByTestId('org-members-pane')).toBeVisible()
      const devRowAfter = page.locator('[data-testid^="org-user-row-"]', { hasText: 'dev-member@cold.test' })
      await expect(devRowAfter.getByTestId(/^org-credential-status-\d+$/)).toHaveCount(0)
      const rowId = await devRowAfter.getAttribute('data-testid')
      const id = rowId!.split('-').pop()
      const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
      const resp = await page.request.get(`${COLD}/api/users/${id}/initial-password`, {
        headers: { Authorization: `Bearer ${token}` },
      })
      expect(resp.status()).toBe(404)
      expect((await resp.json()).code).toBe('USER_INITIAL_PASSWORD_UNAVAILABLE')
    } finally {
      await cleanupNonAdmins(page)
    }
  })

  test('invite modal: autogen default creates and reveals the password once (review C1)', async ({ page }) => {
    await loginRaw(page, ADMIN.email, ADMIN.password)
    await expect(page.getByTestId('onboard-page')).toBeVisible()
    await page.getByTestId('onboard-skip').click()

    try {
      await page.goto('/settings/org')
      await expect(page.getByTestId('org-members-pane')).toBeVisible()
      await page.getByRole('button', { name: '邀请人员' }).click()
      await expect(page.getByTestId('org-invite-modal')).toBeVisible()
      // Autogen is the default; no manual password input is rendered
      await expect(page.getByTestId('org-invite-manual-input')).toBeHidden()

      await page.getByTestId('org-invite-email-input').fill('invitee@cold.test')
      await page.getByTestId('org-invite-name-input').fill('Invitee')
      await page.getByTestId('org-invite-create').click()

      const created = page.getByTestId('org-invite-created')
      await expect(created).toBeVisible()
      await expect(page.getByTestId('org-invite-created-password')).toHaveText(MNEMONIC)

      // Close the reveal panel
      await page.getByRole('button', { name: '确定' }).click()
    } finally {
      await cleanupNonAdmins(page)
    }
  })

  test('deep link /onboard?step=preset survives a hard refresh after members exist (review I2a)', async ({ page }) => {
    // Two members exist → first_run is false; a hard refresh of the deep link
    // must still land on the wizard, not bounce to /.
    const adminLogin = await page.request.post(`${COLD}/api/auth/login`, {
      data: { email: ADMIN.email, password: ADMIN.password },
    })
    const { token } = await unwrap(adminLogin)
    const created = await page.request.post(`${COLD}/api/users`, {
      headers: { Authorization: `Bearer ${token}` },
      data: { email: 'deep@cold.test', name: 'Deep', groups: ['testing'], is_admin: false, generate_password: true },
    })
    expect(created.status()).toBe(200)
    const { id } = await unwrap(created)

    try {
      await loginRaw(page, ADMIN.email, ADMIN.password)
      await page.goto('/onboard?step=preset')
      await expect(page.getByTestId('onboard-page')).toBeVisible()
      await expect(page.getByTestId('preset-grid')).toBeVisible()
    } finally {
      await page.request.delete(`${COLD}/api/users/${id}`, {
        headers: { Authorization: `Bearer ${token}` },
      })
    }
  })

  test('manual branch routes to the members page', async ({ page }) => {
    await loginRaw(page, ADMIN.email, ADMIN.password)
    await expect(page.getByTestId('onboard-page')).toBeVisible()
    await page.getByTestId('onboard-option-manual-cta').click()
    await expect(page).toHaveURL(/\/settings\/org$/)
  })
})
