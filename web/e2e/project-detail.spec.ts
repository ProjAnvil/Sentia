// 项目详情页 e2e（human-key cutover 新增路由 /projects/:pkey）：
// ① P0001（demo Jiade 项目）渲染：key 徽标/名称/stats/成员卡 + 入口链接；
// ② 入口链接落全局列表并自动携带 ?project=P0001（Layout 采纳路径里的 pkey）；
// ③ 不存在的 key → NotFoundState（与 FeatureDetail 同构 404 契约）。
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap } from './helpers'

test.describe('项目详情（/projects/:pkey）', () => {
  test('① Jiade 项目渲染：徽标/stats/成员 + 入口链接', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
    const jiade = projects.find((p: any) => p.name === 'Jiade 银行微缩系统')
    expect(jiade?.key).toBeTruthy()

    await page.goto(`/projects/${jiade.key}`)
    // 面包屑：项目管理 → 当前项（key + 名称）
    const crumbs = page.locator('.breadcrumbs')
    await expect(crumbs.getByRole('link', { name: '项目管理', exact: true })).toBeVisible()
    await expect(crumbs.locator('li[aria-current="page"]')).toContainText(jiade.key)
    await expect(crumbs.locator('li[aria-current="page"]')).toContainText('Jiade 银行微缩系统')
    // 头卡：key 徽标（可复制）+ 名称 + stats 三联
    await expect(page.locator('h3', { hasText: 'Jiade 银行微缩系统' })).toBeVisible()
    await expect(page.getByTitle(`复制编号 ${jiade.key}`)).toBeVisible()
    await expect(page.locator('.stat-title', { hasText: '业务需求数' })).toBeVisible()
    await expect(page.locator('.stat-title', { hasText: '代码库数' })).toBeVisible()
    await expect(page.locator('.stat-title', { hasText: '成员数' })).toBeVisible()
    // 成员卡渲染（demo 预置成员在列；role 徽标 owner/member）
    await expect(page.getByText('成员', { exact: true })).toBeVisible()
    // 入口链接组存在（scope #main：侧栏主导航也有同名链接）
    await expect(page.locator('#main').getByRole('link', { name: '业务需求', exact: true })).toBeVisible()
    await expect(page.locator('#main').getByRole('link', { name: '版本规划', exact: true })).toBeVisible()
  })

  test('② 入口链接落全局列表且 URL 携带 ?project=<key>', async ({ page }) => {
    await login(page, PM)
    await page.goto('/projects/P0001')
    await expect(page.locator('h3', { hasText: 'Jiade 银行微缩系统' })).toBeVisible()

    await page.locator('#main').getByRole('link', { name: '业务需求', exact: true }).click()
    await expect(page).toHaveURL(/\/features\?project=P\d+$/)
  })

  test('③ 不存在的 key：NotFoundState 且可返回列表', async ({ page }) => {
    await login(page, PM)
    await page.goto('/projects/P9999')
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该项目' })
    await expect(notFound).toBeVisible()
    await notFound.getByRole('link', { name: '返回项目列表' }).click()
    await expect(page).toHaveURL(/\/materials\/projects/)
  })
})
