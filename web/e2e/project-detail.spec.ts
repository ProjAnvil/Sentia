// project detail page e2e (human-key cutover added route /projects/:pkey):
// 1 P0001 (demo Jiade project) render: key badge/name/stats/member cards + entry links;
// 2 the entry link lands on the global list and automatically carries ?project=P0001 (pkey in the Layout adoption path);
// 3 a nonexistent key -> NotFoundState (same 404 contract shape as FeatureDetail).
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
    // breadcrumbs: project management -> current item (key + name)
    const crumbs = page.locator('.breadcrumbs')
    await expect(crumbs.getByRole('link', { name: '项目管理', exact: true })).toBeVisible()
    await expect(crumbs.locator('li[aria-current="page"]')).toContainText(jiade.key)
    await expect(crumbs.locator('li[aria-current="page"]')).toContainText('Jiade 银行微缩系统')
    // header card: key badge (copyable) + name + three stats
    await expect(page.locator('h3', { hasText: 'Jiade 银行微缩系统' })).toBeVisible()
    await expect(page.getByTitle(`复制编号 ${jiade.key}`)).toBeVisible()
    await expect(page.locator('.stat-title', { hasText: '业务需求数' })).toBeVisible()
    await expect(page.locator('.stat-title', { hasText: '代码库数' })).toBeVisible()
    await expect(page.locator('.stat-title', { hasText: '成员数' })).toBeVisible()
    // member cards render (demo preset members listed; role badges owner/member)
    await expect(page.getByText('成员', { exact: true })).toBeVisible()
    // the entry link group exists (scope #main: the sidebar main nav has links with the same name)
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
