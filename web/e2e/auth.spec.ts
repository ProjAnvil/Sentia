import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('登录', () => {
  test('正确凭据登录成功并进入仪表盘', async ({ page }) => {
    await login(page, PM)
    // 侧栏底部用户行显示当前用户（S3 迁至 aside 底部区），侧栏主导航可见
    await expect(page.locator('aside')).toContainText(PM.name)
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

    // 错误 toast 出现，按后端错误码断言（spec §6.2，不断中文文案）
    await expect(page.locator('.toast [data-code="AUTH_INVALID_CREDENTIALS"]')).toBeVisible()
    // 停留在登录页，未写入 token
    await expect(page).toHaveURL(/\/login$/)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    expect(token).toBeNull()
  })
})

// 登录表单语义（review P1 2026-11-15，autofill-sign-in-form + 终审 I-2）：密码管理器/自动填充
// 依赖 label 关联 + autocomplete 令牌；标识框用 inputmode=email 提供移动键盘但不用 type=email
// 原生校验——系统不强制 email 格式（Org 建号仅 required、后端不校验），原生校验会锁死非邮箱账号。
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

    // 原生校验拦截 → 无请求无 toast；到达后端 → AUTH_INVALID_CREDENTIALS toast
    await expect(page.locator('.toast [data-code="AUTH_INVALID_CREDENTIALS"]')).toBeVisible()
    await expect(page).toHaveURL(/\/login$/)
  })
})
