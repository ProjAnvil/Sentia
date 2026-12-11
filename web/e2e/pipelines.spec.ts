import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

// /pipelines global list merged into the system requirements page (2026-11-20: the running view was retired with the running-count column,
// The create entry now lives at /implementation/new; pipeline deep links stay at
// /projects/:pkey/pipelines/:plkey.
// demo seed does not create pipelines (POST /pipelines needs a finalized spec).
test.describe('执行流水线路由', () => {
  test('/pipelines 重定向 /system-requirements（文档页）', async ({ page }) => {
    await login(page, PM)
    await page.goto('/pipelines')

    await expect(page).toHaveURL(/\/system-requirements$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
    // four page states are healthy (DataTable rendered, not skeleton/error)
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

    // backend 404 -> useAsyncPage notFound -> NotFoundState (role=alert, same shape as FeatureDetail)
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该流水线' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该流水线可能已被删除，或链接不正确。')

    // back link points to /pipelines -> follows the redirect to the system requirements page (cold-open nested route carries the adopted project)
    await notFound.getByRole('link', { name: '返回流水线列表' }).click()
    await expect(page).toHaveURL(/\/system-requirements(\?project=P\d+)?$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
  })
})
