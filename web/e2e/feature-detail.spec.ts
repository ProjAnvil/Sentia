import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('功能详情', () => {
  test('无效 id：NotFoundState 出现且「返回功能列表」可用', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features/999999')

    // 后端 404 → useAsyncPage notFound → NotFoundState（role=alert）
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该功能' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该功能可能已被删除，或链接不正确。')

    // 返回列表：跳转 /features，列表页展示 demo 功能
    await notFound.getByRole('link', { name: '返回功能列表' }).click()
    await expect(page).toHaveURL(/\/features$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('业务需求')
    await expect(page.getByText('对公账户余额查询')).toBeVisible()
  })

  test('面包屑：功能链接可见、当前项 aria-current，点击回功能列表', async ({ page }) => {
    await login(page, PM)
    // 从功能列表进入 demo 功能详情（不硬编码 id，与 confirm-dialog.spec 同路径）
    await page.goto('/features')
    await page.getByRole('row', { name: /查看功能 #\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()

    // daisyUI breadcrumbs：首项「功能」链接 + 当前项 li（#id 标题）aria-current="page"
    const crumbs = page.locator('.breadcrumbs')
    await expect(crumbs.getByRole('link', { name: '业务需求', exact: true })).toBeVisible()
    await expect(crumbs.locator('li[aria-current="page"]')).toContainText(/对公账户余额查询/)

    await crumbs.getByRole('link', { name: '业务需求', exact: true }).click()
    await expect(page).toHaveURL(/\/features$/)
  })
})
