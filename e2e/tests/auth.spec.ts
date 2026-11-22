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
    // 侧边栏导航与用户区（sidebar IA 批次：用户区/退出移入侧栏 footer，菜单项 功能（Feature）→业务需求）
    await expect(page.locator('aside nav.menu')).toBeVisible()
    await expect(page.locator('aside nav.menu a', { hasText: '业务需求' })).toBeVisible()
    await expect(page.locator('header span.font-semibold')).toHaveText('仪表盘')
    await expect(page.locator('aside').getByText('退出')).toBeVisible()
    // 用户区显示当前用户名（PM demo 用户为林晓岚，zhcn 实名花名册批次）
    await expect(page.locator('aside').getByText('林晓岚')).toBeVisible()
    // LLM 徽标仅对可配置角色（llm:write，如 admin）显示，PM 无此徽标——admin 侧断言移至「退出登录」用例
    await expect(page.locator('header button', { hasText: 'LLM' })).toHaveCount(0)
    await expectNoErrors(errors)
  })

  test('退出登录：回到登录页且 token 清除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    // admin（llm:write）在 header 可见 LLM 状态徽标（降级容忍：success 或 warning 均可）
    await expect(page.locator('header button', { hasText: 'LLM' })).toBeVisible()
    // sidebar IA 批次：退出按钮从 header 移入侧栏 footer
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/auth/logout'))
    await page.getByRole('button', { name: '退出', exact: true }).click()
    await respPromise
    await expect(page).toHaveURL(/\/login$/)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeNull()
    await expectNoErrors(errors)
  })
})
