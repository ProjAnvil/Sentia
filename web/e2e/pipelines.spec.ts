import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

// /pipelines 全局列表已并入系统需求页（2026-11-20：执行中视图随「在跑数」列一并下线，
// The create entry now lives at /implementation/new; pipeline deep links stay at
// /projects/:pkey/pipelines/:plkey.
// demo seed 不创建流水线（POST /pipelines 需定稿 spec）。
test.describe('执行流水线路由', () => {
  test('/pipelines 重定向 /system-requirements（文档页）', async ({ page }) => {
    await login(page, PM)
    await page.goto('/pipelines')

    await expect(page).toHaveURL(/\/system-requirements$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
    // 页面四态正常（DataTable 渲染，非骨架/错误态）
    await expect(page.locator('table thead')).toContainText('标题')
  })

  test('implementation wizard keeps the new-run page reachable', async ({ page }) => {
    await login(page, PM)
    await page.goto('/implementation/new')
    await expect(page).toHaveURL(/\/implementation\/new$/)
    await expect(page.getByRole('heading', { name: '发起实现' })).toBeVisible()
  })

  test('无效流水线 id：NotFoundState 且「返回流水线列表」落系统需求页', async ({ page }) => {
    await login(page, PM)
    // human-key cutover: nested key route, unresolvable key = same 404 contract
    await page.goto('/projects/P0001/pipelines/PL999999')

    // 后端 404 → useAsyncPage notFound → NotFoundState（role=alert，与 FeatureDetail 同构）
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该流水线' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该流水线可能已被删除，或链接不正确。')

    // 返回链接指向 /pipelines → 随 redirect 落到系统需求页（冷开嵌套路由采纳的 project 随行）
    await notFound.getByRole('link', { name: '返回流水线列表' }).click()
    await expect(page).toHaveURL(/\/system-requirements(\?project=P\d+)?$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
  })
})
