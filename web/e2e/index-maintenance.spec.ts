import { expect, test } from '@playwright/test'
import { ADMIN, authHeaders, login, unwrap } from './helpers'

// Product IA 2026-12-06: "periodic perception" is now Index Maintenance under
// System → Self Maintenance. The stored key stays repo.senseIntervalMinutes.
async function readInterval(page: import('@playwright/test').Page): Promise<string> {
  const rows = await page.request.get('/api/settings', { headers: await authHeaders(page) }).then(unwrap)
  return (rows as any[]).find((s) => s.key === 'repo.senseIntervalMinutes')?.value || ''
}

test.describe('索引维护（settings/index-maintenance）', () => {
  test('菜单位于系统 → 自我维护，页面保存 repo.senseIntervalMinutes', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/general')

    const nav = page.getByRole('navigation', { name: '设置分区' })
    const system = nav.getByText('系统', { exact: true })
    await expect(system).toBeVisible()
    await expect(nav.getByRole('link', { name: '索引维护' })).toBeVisible()

    await nav.getByRole('link', { name: '索引维护' }).click()
    await expect(page).toHaveURL(/\/settings\/index-maintenance$/)
    await expect(page.getByRole('group', { name: '索引维护' })).toBeVisible()
    await expect(page.getByLabel('索引维护间隔（分钟）')).toBeVisible()

    const headers = await authHeaders(page)
    const original = await readInterval(page)
    try {
      await page.getByLabel('索引维护间隔（分钟）').fill('15')
      await page.getByTestId('sense-save').click()
      await expect(page.locator('.toast-item').filter({ hasText: '已保存' })).toBeVisible()
      await expect.poll(() => readInterval(page)).toBe('15')
    } finally {
      await page.request.put('/api/settings', {
        headers,
        data: { key: 'repo.senseIntervalMinutes', value: original || '0' },
      })
    }
  })
})
