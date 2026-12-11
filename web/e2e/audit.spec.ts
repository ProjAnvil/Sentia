import { test, expect } from '@playwright/test'
import { login, ARCH, PM, tableRows } from './helpers'

test.describe('审计日志', () => {
  test.beforeEach(async ({ page }) => {
    await login(page, ARCH)
    await page.goto('/settings/audit')
    // this test own login produces >=1 auth.login record
    await expect(tableRows(page).first()).toBeVisible()
  })

  test('操作人 / 动作类型 / 时间范围三筛选联动', async ({ page }) => {
    const rows = tableRows(page)

    // 1) Operator filter: filter by the current case login (arch); must contain its own auth.login record
    const userSelect = page.getByLabel('操作人')
    await userSelect.selectOption(ARCH.name)
    await expect(rows.first()).toContainText(ARCH.name)
    const visible = await rows.count()
    expect(visible).toBeGreaterThan(0)
    // linkage: all rows on the current page belong to the chosen operator
    for (let i = 0; i < visible; i++) {
      await expect(rows.nth(i).locator('td:nth-child(3)')).toHaveText(ARCH.name)
    }

    // 2) Action type filter: combined with the operator filter, only arch auth.login remains
    await page.getByLabel('动作类型').selectOption('auth.login')
    await expect(rows.first()).toContainText('auth.login')
    for (let i = 0; i < (await rows.count()); i++) {
      await expect(rows.nth(i).locator('code')).toHaveText('auth.login')
    }

    // 3) Time range (platform hardening T5: quick chips replace the dropdown, now a server-side since window):
    //    All data is from today, so the today chip does not empty the list (filter compatibility, not over-filtering), and the request carries since
    const sinceP = page.waitForResponse(
      (r) =>
        r.request().method() === 'GET' &&
        new URL(r.url()).pathname === '/api/audit' &&
        new URL(r.url()).searchParams.has('since'),
    )
    const todayChip = page.getByRole('group', { name: '时间范围' }).getByRole('button', { name: '今天' })
    await todayChip.click()
    await expect(todayChip).toHaveAttribute('aria-pressed', 'true')
    expect((await sinceP).status()).toBe(200)
    await expect(rows.first()).toBeVisible()
  })

  test('叠加筛选无结果 → 空态呈现 + 一键清除恢复', async ({ page }) => {
    const rows = tableRows(page)
    const before = await rows.count()
    expect(before).toBeGreaterThan(0)

    // search an impossible keyword (DataTable debounced local filter) -> empty state (custom empty slot)
    await page.locator('input[type="search"]').fill('zzz-e2e-no-match')
    await expect(page.getByText('没有符合当前筛选条件的记录')).toBeVisible()
    await expect(rows).toHaveCount(0)

    // clear filters: one click back to the full set
    await page.getByRole('button', { name: '清除筛选' }).click()
    await expect(page.getByText('没有符合当前筛选条件的记录')).toHaveCount(0)
    await expect(rows).toHaveCount(before)
  })

  test('「加载更早」：demo 审计不足一批（<300）→ 触达末尾后按钮禁用并提示已加载全部', async ({ page }) => {
    const button = page.getByRole('button', { name: '加载更早的记录' })
    await expect(button).toBeEnabled()

    // demo audit row count is far below one 300-row page -> the keyset request returns empty -> reachedEnd
    await button.click()
    await expect(page.getByRole('button', { name: '已加载全部记录' })).toBeDisabled()
    // the loaded-count hint appears with the content
    await expect(page.getByText(/筛选作用于已加载的 \d+ 条/)).toBeVisible()
  })
})
