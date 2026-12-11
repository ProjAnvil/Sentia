import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, expectToast, PM, QA } from './helpers'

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

  test('未登录调用 API 返回 401（信封 code）', async ({ page }) => {
    const resp = await page.request.get('http://localhost:8321/api/projects')
    expect(resp.status()).toBe(401)
    // envelope batch: error body is {code, message, data, request_id}, no legacy body.error field
    const body = await resp.json()
    expect(body.code).toBe('AUTH_UNAUTHENTICATED')
    expect(body.message).toBeTruthy()
  })

  test('RBAC：测试角色无 entity:write 权限，接入代码库被拒并提示', async ({ page }) => {
    const errors = watchConsole(page)
    // Since 2026-11-20 PM is the owner of the demo project (project-level material config opened up); use QA instead (member, global matrix entity:write=false)
    await login(page, QA)
    await page.goto('/repos')
    // RBAC denial expression batch: buttons without permission become aria-disabled but clickable (DeniedButton); clicking shows a "permission required" warning toast instead of opening the form
    await page.getByRole('button', { name: '接入代码库' }).click({ force: true })
    // since sidebar IA section 3/D4 the material page write permission is material:write (the zh dictionary has no display name for this action, so it falls back to the raw action code)
    await expectToast(page, /需要「material:write」权限/)
    // no create form opens (blocked in the frontend)
    await expect(page.locator('dialog[open] .modal-box')).toHaveCount(0)
    // the backend must also reject (double protection: a direct API call returns 403)
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const resp = await page.request.post('http://localhost:8321/api/repos', {
      headers: { Authorization: `Bearer ${token}` },
      data: { name: `E2E-无权限验证-${Date.now()}`, url: '/tmp' },
    })
    expect(resp.status()).toBe(403)
    await expectNoErrors(errors)
  })
})
