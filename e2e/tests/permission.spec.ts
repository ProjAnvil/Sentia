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
    // 信封批次：错误体为 {code, message, data, request_id}，无旧 body.error 字段
    const body = await resp.json()
    expect(body.code).toBe('AUTH_UNAUTHENTICATED')
    expect(body.message).toBeTruthy()
  })

  test('RBAC：测试角色无 entity:write 权限，接入代码库被拒并提示', async ({ page }) => {
    const errors = watchConsole(page)
    // 2026-11-20 起 PM 是演示项目的 owner（项目级物料配置放开），改用 QA（member，全局矩阵 entity:write=false）
    await login(page, QA)
    await page.goto('/repos')
    // RBAC 拒绝表达批次：无权限按钮改为 aria-disabled 但可点击（DeniedButton），点击弹「需要权限」警告 toast，不再打开表单
    await page.getByRole('button', { name: '接入代码库' }).click({ force: true })
    // 物料页写入权限自 sidebar IA §3/D4 起为 material:write（zh 词典暂无该动作显示名，回退原始动作码）
    await expectToast(page, /需要「material:write」权限/)
    // 不弹出新建表单（被拦截在前端）
    await expect(page.locator('dialog[open] .modal-box')).toHaveCount(0)
    // 后端同样必须拒绝（双保险：直接 API 调用返回 403）
    const token = await page.evaluate(() => localStorage.getItem('sentia_token'))
    const resp = await page.request.post('http://localhost:8321/api/repos', {
      headers: { Authorization: `Bearer ${token}` },
      data: { name: `E2E-无权限验证-${Date.now()}`, url: '/tmp' },
    })
    expect(resp.status()).toBe(403)
    await expectNoErrors(errors)
  })
})
