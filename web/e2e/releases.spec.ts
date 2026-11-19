// 发布单详情可分享（2026-11-20 裁决）：列表无「查看」按钮——版本号即入口，右侧
// DetailPanel 承载详情，?release=<key> 同步地址栏；分享链接直达同一发布单。
import { test, expect } from '@playwright/test'
import { login, ADMIN } from './helpers'

test.describe('发布单列表与可分享详情', () => {
  test('版本号打开右侧详情面板，?release= 同步且分享链接直达', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/releases')

    // 行内已无「查看」按钮；版本号按钮即详情入口
    const firstRow = page.locator('table tbody tr:has(td:nth-child(2))').first()
    await expect(page.getByRole('button', { name: '查看', exact: true })).toHaveCount(0)
    await firstRow.locator('[data-testid^="rel-open-"]').click()

    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()
    const body = page.locator('[data-testid="release-detail-body"]')
    await expect(body).toBeVisible()
    // 发布说明渲染 + 功能交叉链接（嵌套 key 路由）
    await expect(body).toContainText('发布说明')
    // 功能交叉链接指向嵌套 key 路由（首行为最新发布单，feature 名不固定→按 href 断言）
    await expect(body.locator(`a[href^='/projects/P']`)).toBeVisible()

    // 地址栏携带 ?release=RL…；复制链接 → 关面板（参数清除）→ 直达重开
    await expect(page).toHaveURL(/\?release=/)
    const sharedUrl = page.url()
    await page.locator('[data-testid="detail-panel-close"]').click()
    await expect(panel).toHaveCount(0)
    await expect(page).not.toHaveURL(/\?release=/)
    await page.goto(sharedUrl)
    await expect(panel).toBeVisible()
    await expect(body).toBeVisible()
    await page.locator('[data-testid="detail-panel-close"]').click()
  })
})
