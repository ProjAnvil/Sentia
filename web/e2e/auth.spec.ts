import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('登录', () => {
  test('正确凭据登录成功并进入仪表盘', async ({ page }) => {
    await login(page, PM)
    // 顶栏显示当前用户，侧栏主导航可见
    await expect(page.locator('header')).toContainText(PM.name)
    await expect(page.getByRole('navigation', { name: '主导航' })).toBeVisible()
    // token 已写入（后续 API 请求的凭据来源）
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeTruthy()
  })

  test('错误凭据报错且不进入应用', async ({ page }) => {
    await page.goto('/login')
    await page.getByPlaceholder('邮箱').fill(PM.email)
    await page.getByPlaceholder('密码').fill('wrong-password')
    await page.getByRole('button', { name: '登录' }).click()

    // 错误 toast（role=alert）出现，文案来自后端 401
    await expect(page.getByRole('alert').filter({ hasText: '邮箱或密码错误' })).toBeVisible()
    // 停留在登录页，未写入 token
    await expect(page).toHaveURL(/\/login$/)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeNull()
  })
})
