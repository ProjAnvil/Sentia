import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, PM, ADMIN } from './helpers'

test.describe('登录流程', () => {
  test('登录页加载：标题、表单、登录按钮可见', async ({ page }) => {
    const errors = watchConsole(page)
    await page.goto('/login')
    await expect(page.getByRole('heading', { name: 'Sentia' })).toBeVisible()
    await expect(page.getByPlaceholder('邮箱')).toBeVisible()
    await expect(page.getByPlaceholder('密码')).toBeVisible()
    await expect(page.getByRole('button', { name: '登录' })).toBeVisible()
    await expect(page.getByText('默认管理员：admin@sentia.local / sentia-admin')).toBeVisible()
    await expectNoErrors(errors)
  })

  test('错误密码：提示“邮箱或密码错误”，停留登录页', async ({ page }) => {
    const errors = watchConsole(page)
    await page.goto('/login')
    await page.getByPlaceholder('邮箱').fill(PM.email)
    await page.getByPlaceholder('密码').fill('wrong-password')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/auth/login'))
    await page.getByRole('button', { name: '登录' }).click()
    const resp = await respPromise
    expect(resp.status()).toBe(401)
    await expect(page.locator('.toast .alert').last()).toContainText('邮箱或密码错误')
    await expect(page).toHaveURL(/\/login$/)
    await expectNoErrors(errors)
  })

  test('正确账号：登录成功跳转仪表盘，出现侧边栏与用户区', async ({ page }) => {
    const errors = watchConsole(page)
    await page.goto('/login')
    await page.getByPlaceholder('邮箱').fill(PM.email)
    await page.getByPlaceholder('密码').fill(PM.password)
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/auth/login'))
    await page.getByRole('button', { name: '登录' }).click()
    const resp = await respPromise
    expect(resp.status()).toBe(200)
    await expect(page).toHaveURL(/\/$/)
    // sidebar nav and user area (sidebar IA batch: user area / logout moved into sidebar footer; menu item Feature -> Business requirement)
    await expect(page.locator('aside nav.menu')).toBeVisible()
    await expect(page.locator('aside nav.menu a', { hasText: '业务需求' })).toBeVisible()
    await expect(page.locator('header span.font-semibold')).toHaveText('仪表盘')
    await expect(page.locator('aside').getByText('退出')).toBeVisible()
    // the user area shows the current user name (PM demo user is Lin Xiaolan, zhcn real-name roster batch)
    await expect(page.locator('aside').getByText('林晓岚')).toBeVisible()
    // The LLM badge is shown only to configurable roles (llm:write, e.g. admin); PM has no badge; the admin-side assertion moves to the logout case
    await expect(page.locator('header button', { hasText: 'LLM' })).toHaveCount(0)
    await expectNoErrors(errors)
  })

  test('退出登录：回到登录页且 token 清除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    // admin (llm:write) sees the LLM status badge in the header (degradation tolerant: success or warning both pass)
    await expect(page.locator('header button', { hasText: 'LLM' })).toBeVisible()
    // sidebar IA batch: the logout button moved from the header into the sidebar footer
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/auth/logout'))
    await page.getByRole('button', { name: '退出', exact: true }).click()
    await respPromise
    await expect(page).toHaveURL(/\/login$/)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeNull()
    await expectNoErrors(errors)
  })
})
