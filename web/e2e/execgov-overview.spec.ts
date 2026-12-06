// Execution Overview is a standalone flagship feature, not an operations page.
// This suite guards its navigation placement, dashboard payload, and table labels.
import { expect, test } from '@playwright/test'
import { ADMIN, authHeaders, login, unwrap } from './helpers'

test.describe('execution overview', () => {
  test('sits below Kanban and renders the health dashboard', async ({ page }) => {
    const pageErrors: string[] = []
    page.on('pageerror', (err) => pageErrors.push(String(err)))
    await login(page, ADMIN)

    const nav = page.getByRole('navigation', { name: '主导航' })
    const links = await nav.evaluate((el) =>
      Array.from(el.querySelectorAll('a')).map((a) => (a.textContent || '').trim()),
    )
    const kanban = links.indexOf('看板')
    const overview = links.indexOf('执行总览')
    const releases = links.indexOf('发布记录')
    expect(kanban, 'Kanban link is present').toBeGreaterThan(-1)
    expect(overview, 'Execution Overview link is present').toBeGreaterThan(-1)
    expect(overview).toBeGreaterThan(kanban)
    expect(releases).toBeGreaterThan(overview)

    const headers = await authHeaders(page)
    const data = await page.request.get('/api/execgov/runs', { headers }).then(unwrap)
    expect(data.stats, 'run list carries stats').toBeTruthy()
    expect(data.stats.outcomes, 'stats carry seven-day outcomes').toHaveLength(7)
    expect(data.stats.duration_trend, 'stats carry seven-day duration trend').toHaveLength(7)

    await nav.getByRole('link', { name: '执行总览', exact: true }).click()
    await expect(page).toHaveURL(/\/execgov\/runs$/)
    await expect(page.getByTestId('execgov-overview')).toBeVisible()
    await expect(page.getByTestId('execgov-dashboard')).toBeVisible()
    await expect(page.getByTestId('execgov-outcome-bar')).toHaveCount(7)
    await expect(page.getByTestId('execgov-duration-point')).toHaveCount(7)
    await expect(page.getByRole('columnheader', { name: '最后更新时间' })).toBeVisible()
    await expect(page.getByRole('columnheader', { name: '耗时' })).toBeVisible()
    expect(pageErrors, `uncaught page errors: ${pageErrors.join('\n')}`).toEqual([])
  })
})
