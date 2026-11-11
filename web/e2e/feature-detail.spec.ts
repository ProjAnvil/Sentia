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
    await expect(page.locator('header span.font-semibold')).toHaveText('功能(Feature)')
    await expect(page.getByText('对公账户余额查询')).toBeVisible()
  })
})
