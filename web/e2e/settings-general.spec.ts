// settings general page settings/general: embedding-settings.spec only covers the Embedding card (E7-E12),
// Settings sidebar keeps four gray categories and flat links, without subgroup labels.
// language switch assertions use dictionary values (i18n parity is guaranteed by vitest; e2e only pins user-visible behavior).
import { test, expect } from '@playwright/test'
import { login, ADMIN } from './helpers'

test.describe('设置 · 通用（settings/general）', () => {
  test('语言卡：radio 切 English 即时生效、刷新保持、切回中文恢复', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/general')

    // language card body and the two endonym options (endonyms are unchanged in any locale).
    await expect(page.getByText('界面语言')).toBeVisible()
    await expect(page.getByText('English', { exact: true })).toBeVisible()

    // switch to English: the same-page legend changes instantly (card does not reload), header follows, refresh keeps it.
    await page.getByText('English', { exact: true }).click()
    await expect(page.getByText('Interface Language')).toBeVisible()
    await expect(page.getByRole('banner').getByText('Settings')).toBeVisible()
    await page.reload()
    await expect(page.getByText('Interface Language')).toBeVisible()

    // switch back to Chinese: restored (no residue on the shared server; locale is in localStorage, this context is isolated).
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
