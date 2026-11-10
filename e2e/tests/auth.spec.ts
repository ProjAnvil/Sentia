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
    // 侧边栏导航与顶栏用户区
    await expect(page.locator('aside nav.menu')).toBeVisible()
    await expect(page.locator('aside nav.menu a', { hasText: '功能（Feature）' })).toBeVisible()
    await expect(page.locator('header span.font-semibold')).toHaveText('仪表盘')
    await expect(page.locator('header').getByText('退出')).toBeVisible()
    // 降级容忍：LLM 未配置徽标（success 或 warning 均可）
    await expect(page.locator('header .badge').first()).toBeVisible()
    await expectNoErrors(errors)
  })

  test('退出登录：回到登录页且 token 清除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/auth/logout'))
    await page.locator('header').getByText('退出').click()
    await respPromise
    await expect(page).toHaveURL(/\/login$/)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeNull()
    await expectNoErrors(errors)
  })
})
