import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('登录', () => {
  test('正确凭据登录成功并进入仪表盘', async ({ page }) => {
    await login(page, PM)
    // the sidebar footer user row shows the current user (S3 moved to aside footer), main nav visible
    await expect(page.locator('aside')).toContainText(PM.name)
    await expect(page.getByRole('navigation', { name: '主导航' })).toBeVisible()
    // token written (credential source for later API requests)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeTruthy()
  })

  test('错误凭据报错且不进入应用', async ({ page }) => {
    await page.goto('/login')
    await page.getByPlaceholder('邮箱').fill(PM.email)
    await page.getByPlaceholder('密码').fill('wrong-password')
    await page.getByRole('button', { name: '登录' }).click()

    // an error toast appears; assert by the backend error code (spec section 6.2, do not assert Chinese copy)
    await expect(page.locator('.toast [data-code="AUTH_INVALID_CREDENTIALS"]')).toBeVisible()
    // stays on the login page, no token written
    await expect(page).toHaveURL(/\/login$/)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeNull()
  })
})

// login form semantics (review P1 2026-11-15, autofill-sign-in-form + final review I-2): password manager / autofill
// relies on label association + autocomplete tokens; the identifier field uses inputmode=email for a mobile keyboard but not type=email
// native validation; the system does not force email format (Org create user only requires it, backend does not validate), native validation would lock out non-email accounts.
test.describe('登录表单语义', () => {
  test('label 关联 + autocomplete 令牌 + email 键盘', async ({ page }) => {
    await page.goto('/login')

    const email = page.locator('#login-email')
    await expect(email).toHaveAttribute('inputmode', 'email')
    await expect(email).toHaveAttribute('autocomplete', 'username')
    await expect(email).toHaveAttribute('required', '')
    await expect(page.locator('label[for="login-email"]')).toBeVisible()

    const pw = page.locator('#login-password')
    await expect(pw).toHaveAttribute('autocomplete', 'current-password')
    await expect(pw).toHaveAttribute('required', '')
    await expect(page.locator('label[for="login-password"]')).toBeVisible()
  })

  test('非邮箱格式的账号标识可提交并到达后端（不被原生校验拦截）', async ({ page }) => {
    await page.goto('/login')
    await page.locator('#login-email').fill('not-an-email')
    await page.locator('#login-password').fill('whatever')
    await page.getByRole('button', { name: '登录' }).click()

    // native validation blocks -> no request, no toast; reaching the backend -> AUTH_INVALID_CREDENTIALS toast
    await expect(page.locator('.toast [data-code="AUTH_INVALID_CREDENTIALS"]')).toBeVisible()
    await expect(page).toHaveURL(/\/login$/)
  })
})
