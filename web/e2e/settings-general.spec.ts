// 设置通用页 settings/general：embedding-settings.spec 只覆盖 Embedding 卡（E7-E12），
// 语言卡（界面语言 radio 切换即时生效+持久化）与设置子导航分组未被断言（缺口 G3）。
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

  test('同页 Embedding 卡与设置子导航在位（分组结构契约）', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/general')

    // Embedding 卡与语言卡同在 general 页（settings.general 分组归并后的结构契约）。
    await expect(page.getByTestId('embed-provider')).toBeVisible()
    // 设置子导航：通用项在位（其余子页的角色显隐由 navigation.spec 断言，不重复）。
    await expect(page.getByRole('link', { name: '通用' }).first()).toBeVisible()
  })
})
