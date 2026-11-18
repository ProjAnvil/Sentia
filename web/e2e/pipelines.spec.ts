import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

// sidebar IA §4（2026-11-12）：/pipelines 全局列表迁移至 /system-requirements?view=executions——
// 路由 redirect，旧地址/书签照常可达；/pipelines/new 与 /pipelines/:id 保留真实路由
// （FeatureDetail 执行 tab 的新建入口与流水线深链）。
// demo seed 不创建流水线（POST /pipelines 需冻结 spec），执行视图数据断言见 system-requirements.spec。
test.describe('执行流水线路由（sidebar IA §4）', () => {
  test('/pipelines 重定向 /system-requirements?view=executions，执行中视图默认选中', async ({ page }) => {
    await login(page, PM)
    await page.goto('/pipelines')

    await expect(page).toHaveURL(/\/system-requirements\?view=executions$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
    // 重定向携带的 view=executions 预选「执行中」筛选（服务端只留在跑分片）
    await expect(page.getByTestId('sysreq-view')).toHaveValue('executions')
    // 页面四态正常（DataTable 渲染，非骨架/错误态）
    await expect(page.locator('table thead')).toContainText('SR 标题')
  })

  test('/pipelines/new 保留：新建页照常渲染', async ({ page }) => {
    await login(page, PM)
    await page.goto('/pipelines/new')
    await expect(page).toHaveURL(/\/pipelines\/new$/)
    await expect(page.getByRole('heading', { name: '新建执行流水线' })).toBeVisible()
  })

  test('无效流水线 id：NotFoundState 且「返回流水线列表」落执行视图', async ({ page }) => {
    await login(page, PM)
    // human-key cutover: nested key route, unresolvable key = same 404 contract
    await page.goto('/projects/P0001/pipelines/PL999999')

    // 后端 404 → useAsyncPage notFound → NotFoundState（role=alert，与 FeatureDetail 同构）
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该流水线' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该流水线可能已被删除，或链接不正确。')

    // 返回链接指向 /pipelines → 随 redirect 落到系统需求·执行中视图（冷开嵌套路由采纳的 project 随行）
    await notFound.getByRole('link', { name: '返回流水线列表' }).click()
    await expect(page).toHaveURL(/\/system-requirements\?view=executions&project=P\d+$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
  })
})
