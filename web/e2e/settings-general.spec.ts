// 设置通用页 settings/general：embedding-settings.spec 只覆盖 Embedding 卡（E7-E12），
// Settings sidebar keeps four gray categories and flat links, without subgroup labels.
// 语言切换断言走词典值（i18n parity 已由 vitest 保证，e2e 只锚定用户可见行为）。
import { test, expect } from '@playwright/test'
import { login, ADMIN } from './helpers'

test.describe('设置 · 通用（settings/general）', () => {
  test('语言卡：radio 切 English 即时生效、刷新保持、切回中文恢复', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/general')

    // 语言卡本体与两个端语选项（endonym 在任何 locale 下不变）。
    await expect(page.getByText('界面语言')).toBeVisible()
    await expect(page.getByText('English', { exact: true })).toBeVisible()

    // 切 English：同页 legend 即时变英文（卡片不重载），顶栏跟随，刷新保持。
    await page.getByText('English', { exact: true }).click()
    await expect(page.getByText('Interface Language')).toBeVisible()
    await expect(page.getByRole('banner').getByText('Settings')).toBeVisible()
    await page.reload()
    await expect(page.getByText('Interface Language')).toBeVisible()

    // 切回中文：恢复（对共享 server 无残留——locale 存 localStorage，本 context 独立）。
    await page.getByText('中文', { exact: true }).click()
    await expect(page.getByText('界面语言')).toBeVisible()
  })

  test('通用分区只保留语言与数据目录，Embedding/索引维护已迁出（IA 契约）', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/general')

    await expect(page.getByText('界面语言')).toBeVisible()
    await expect(page.getByText('数据目录', { exact: true })).toBeVisible()
    await expect(page.getByTestId('embed-provider')).toHaveCount(0)
    await expect(page.getByTestId('sense-interval')).toHaveCount(0)

    // Settings sidebar: four categories and flat links, no indented subgroup labels.
    const nav = page.getByRole('navigation', { name: '设置分区' })
    for (const label of ['AI 设置', '功能设置', '系统']) {
      await expect(nav.getByText(label, { exact: true })).toBeVisible()
    }
    for (const label of ['大模型设置', '插件中心', '模板', '知识库设置', '索引维护']) {
      await expect(nav.getByRole('link', { name: label, exact: true })).toBeVisible()
    }
    await expect(nav.locator('ul.pl-3.border-l')).toHaveCount(0)
    await expect(nav.getByText('自我维护', { exact: true })).toHaveCount(0)
  })
})
