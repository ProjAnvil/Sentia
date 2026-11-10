import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, expectToast, fillLegend, PM } from './helpers'

test.describe('权限与访问控制', () => {
  test('未登录访问内页重定向到登录页', async ({ page }) => {
    const errors = watchConsole(page)
    await page.goto('/features')
    await expect(page).toHaveURL(/\/login$/)
    await expect(page.getByRole('button', { name: '登录' })).toBeVisible()
    await expectNoErrors(errors)
  })

  test('未登录直接访问其他内页同样重定向', async ({ page }) => {
    await page.goto('/projects')
    await expect(page).toHaveURL(/\/login$/)
    await page.goto('/chat')
    await expect(page).toHaveURL(/\/login$/)
  })

  test('未登录调用 API 返回 401', async ({ page }) => {
    const resp = await page.request.get('http://localhost:8321/api/projects')
    expect(resp.status()).toBe(401)
    const body = await resp.json()
    expect(body.error).toContain('未登录')
  })

  test('RBAC：产品角色无 entity:write 权限，接入代码库被拒并提示', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/repos')
    await page.getByRole('button', { name: '接入代码库' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await expect(dlg).toBeVisible()
    await fillLegend(page, '名称', `E2E-无权限验证-${Date.now()}`)
    await fillLegend(page, '地址 / 本地路径', '/tmp')
    const respPromise = page.waitForResponse(
      (r) => r.url().includes('/api/repos') && r.request().method() === 'POST',
    )
    await dlg.getByRole('button', { name: '保存' }).click()
    const resp = await respPromise
    expect(resp.status()).toBe(403)
    await expectToast(page, /无权限/)
    await expectNoErrors(errors)
  })
})
