import { test, expect, type Page } from '@playwright/test'

// Member onboarding mainline (spec §9 e2e 主线) against the COLD empty-db
// instance (webServer #2): wizard appears on first login → skip → provision by
// role → plaintext rows → member forced through /first-login → status flips.
// Selectors: data-testid + getByRole only (e2e red line).
const COLD = 'http://127.0.0.1:8400'
const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin' }
const MNEMONIC = /^[a-z]+(-[a-z]+){4}$/

test.use({ baseURL: COLD })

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

    // Members page: credential column shows "awaiting setup" with a view affordance
    await page.getByTestId('preset-result-go-org').click()
    await expect(page.getByTestId('org-users-table')).toBeVisible()
    const devRow = page.locator('[data-testid="org-users-table"] tbody tr', { hasText: 'dev-member@cold.test' })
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

    // Admin view: the badge flips to ready and the plaintext endpoint is closed
    await page.reload()
    await expect(devRow.getByTestId(/^org-credential-status-\d+$/)).toHaveText('已就绪')
    const devId = await devRow.getByTestId(/^org-credential-status-\d+$/).getAttribute('data-testid')
    const id = devId!.split('-').pop()
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const resp = await page.request.get(`${COLD}/api/users/${id}/initial-password`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(resp.status()).toBe(404)
    expect((await resp.json()).code).toBe('USER_INITIAL_PASSWORD_UNAVAILABLE')
    await memberCtx.close()

    // Cleanup: delete the provisioned members so first_run returns to true for
    // the specs that run after this one (state isolation without a fresh db).
    const list = await page.request.get(`${COLD}/api/users`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    for (const u of (await list.json()) as Array<{ id: number; is_admin: boolean }>) {
      if (!u.is_admin) {
        await page.request.delete(`${COLD}/api/users/${u.id}`, {
          headers: { Authorization: `Bearer ${token}` },
        })
      }
    }
  })

  test('invite modal: autogen default creates and reveals the password once (review C1)', async ({ page }) => {
    await loginRaw(page, ADMIN.email, ADMIN.password)
    await expect(page.getByTestId('onboard-page')).toBeVisible()
    await page.getByTestId('onboard-skip').click()

    await page.goto('/settings/org')
    await expect(page.getByTestId('org-users-table')).toBeVisible()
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

    // Close, then clean up so first_run stays true for later specs
    await page.getByRole('button', { name: '确定' }).click()
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const list = await page.request.get(`${COLD}/api/users`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    for (const u of (await list.json()) as Array<{ id: number; is_admin: boolean }>) {
      if (!u.is_admin) {
        await page.request.delete(`${COLD}/api/users/${u.id}`, {
          headers: { Authorization: `Bearer ${token}` },
        })
      }
    }
  })

  test('deep link /onboard?step=preset survives a hard refresh after members exist (review I2a)', async ({ page }) => {
    // Two members exist → first_run is false; a hard refresh of the deep link
    // must still land on the wizard, not bounce to /.
    const adminLogin = await page.request.post(`${COLD}/api/auth/login`, {
      data: { email: ADMIN.email, password: ADMIN.password },
    })
    const { token } = await adminLogin.json()
    const created = await page.request.post(`${COLD}/api/users`, {
      headers: { Authorization: `Bearer ${token}` },
      data: { email: 'deep@cold.test', name: 'Deep', groups: ['testing'], is_admin: false, generate_password: true },
    })
    expect(created.status()).toBe(200)
    const { id } = await created.json()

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
