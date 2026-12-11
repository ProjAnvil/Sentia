// release record detail is shareable (2026-11-20 ruling): the list has no View button; the version number is the entry, right side
// DetailPanel carries the detail; ?release=<key> syncs the address bar; a shared link opens the same release record.
import { test, expect } from '@playwright/test'
import { login, ADMIN } from './helpers'

test.describe('发布单列表与可分享详情', () => {
  test('版本号打开右侧详情面板，?release= 同步且分享链接直达', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/releases')

    // the row no longer has a View button; the version button is the detail entry
    const firstRow = page.locator('table tbody tr:has(td:nth-child(2))').first()
    await expect(page.getByRole('button', { name: '查看', exact: true })).toHaveCount(0)
    await firstRow.locator('[data-testid^="rel-open-"]').click()

    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()
    const body = page.locator('[data-testid="release-detail-body"]')
    await expect(body).toBeVisible()
    // release notes render + feature cross-links (nested key routes)
    await expect(body).toContainText('发布说明')
    // feature cross-links point to nested key routes (first row is the latest release; feature name is not fixed, so assert by href)
    await expect(body.locator(`a[href^='/projects/P']`)).toBeVisible()

    // address bar carries ?release=RL...; copy link -> close panel (param cleared) -> reopen directly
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
