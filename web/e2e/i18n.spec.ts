// i18n (spec 2026-11-11-i18n): the full suite guarantees zh-CN default does not regress; this file verifies
// switching to EN takes effect immediately, persists, and the menu translates properly on the English DB baseline.
// language selection moved into settings / general (2026-11-13 section C): radio row location; endonym copy "Chinese/English"
// does not change with locale; the accessible name of getByRole("radio") is a stable anchor (no data-testid convention unchanged).
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap } from './helpers'

test('切 English：菜单/顶栏即时变英文，刷新保持', async ({ page }) => {
  await login(page, PM)
  await page.goto('/settings/general')
  await page.getByRole('radio', { name: 'English' }).check()
  // sidebar menu switches to English (menu_registry key dictionary); since S6 the pipelines menu row is disabled and the system requirements row is live
  // (the main nav aria-label is in the dictionary layout.mainNav and changes with locale, so locate via the stable aside nav)
  await expect(page.locator('aside nav a', { hasText: 'Features' })).toBeVisible()
  await expect(page.locator('aside nav a', { hasText: 'System Requirements' })).toBeVisible()
  await expect(page.locator('aside nav a').filter({ hasText: /^Tasks$/ })).toBeVisible()
  await expect(page.locator('aside nav a', { hasText: '执行流水线' })).toHaveCount(0)
  // settings section subnav also switches to English (menu.general=General, 2026-11-13 section C)
  await expect(
    page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name: 'General', exact: true }),
  ).toBeVisible()
  // refresh keeps it (localStorage sentia_lang persistence, radio selection follows locale)
  await page.reload()
  await expect(page.locator('aside nav a', { hasText: 'Features' })).toBeVisible()
  await expect(page.getByRole('radio', { name: 'English' })).toBeChecked()
  // switch back to Chinese (since S3 the zh name for features is "business requirement")
  await page.getByRole('radio', { name: '中文' }).check()
  await expect(page.locator('aside nav a', { hasText: '业务需求' })).toBeVisible()
  await expect(
    page.getByRole('navigation', { name: '设置分区' }).getByRole('link', { name: '通用', exact: true }),
  ).toBeVisible()
})

test('DB 英文基准：menu label 为英文、组名为英文键', async ({ page }) => {
  await login(page, PM)
  // page.request does not share the localStorage Bearer token, so authHeaders must be attached manually
  const menus = await page.request.get('/api/menus', { headers: await authHeaders(page) }).then(unwrap)
  const llm = menus.find((m: any) => m.key === 'features')
  expect(llm.label).toBe('Features')
})

// P1 acceptance (plan Task 6): after switching to en, spot-check the page body copy of three pages (Dashboard / Repos / Defects);
// proof of full-page English beyond the P0 framework layer (menu/header); assertion values match the en-US dictionary verbatim.
test('EN 整页抽查：Dashboard / Repos / Defects 页面本体文案为英文', async ({ page }) => {
  await login(page, PM)
  await page.goto('/settings/general')
  await page.getByRole('radio', { name: 'English' }).check()

  // Dashboard: process-measurement block title (dash.processTitle) + north-star metric row (dash.releasedCount)
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Process Metrics' })).toBeVisible()
  await expect(page.getByText(/Released features: \d+/)).toBeVisible()

  // Repos: toolbar scan/import button (repo.scanBtn) + table column headers (repo.colName)
  await page.goto('/repos')
  await expect(page.getByRole('button', { name: 'Scan & Import' })).toBeVisible()
  await expect(page.getByRole('columnheader', { name: 'Name', exact: true })).toBeVisible()

  // Defects: create button (defect.create) + search placeholder (defect.searchPh; since D5 it is title-only server-side q)
  await page.goto('/defects')
  await expect(page.getByRole('button', { name: 'New Defect' })).toBeVisible()
  await expect(page.getByPlaceholder('Search title')).toBeVisible()

  // switch back to Chinese: the default experience is unaffected by P1 (defect.create zh baseline)
  await page.goto('/settings/general')
  await page.getByRole('radio', { name: '中文' }).check()
  await page.goto('/defects')
  await expect(page.getByRole('button', { name: '新建缺陷' })).toBeVisible()
})
