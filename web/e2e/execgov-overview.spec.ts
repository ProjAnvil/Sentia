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
    // AI design perception is a governed runtime execution, filterable by its own kind.
    await expect(page.locator('[data-testid="execgov-filter-kind"] option[value="perception.run"]')).toHaveCount(1)
    expect(pageErrors, `uncaught page errors: ${pageErrors.join('\n')}`).toEqual([])
  })

  test('an AI perception dispatch becomes a governed perception.run execution', async ({ page }) => {
    await login(page, ADMIN)
    const headers = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers }).then(unwrap)
    expect(repos.length).toBeGreaterThan(0)

    // Dispatch one real perception task. Other specs may already hold the
    // re-entry guard on some repos, so try the next one on 409.
    let taskId = 0
    for (const repo of repos) {
      const res = await page.request.post(`/api/repos/${repo.id}/perceive`, {
        headers,
        data: { kinds: ['enum'] },
      })
      if (res.status() === 202) {
        taskId = Number((await unwrap(res)).task_id)
        break
      }
    }
    expect(taskId, 'at least one repo must accept a perception dispatch').toBeGreaterThan(0)

    // The consumer wraps the claimed task into one governed run. No LLM is
    // configured in the plain e2e instance, so it terminates fast — but a live
    // run is equally valid here.
    let run: any = null
    await expect.poll(async () => {
      const data = await page.request.get('/api/execgov/runs?kind=perception.run', { headers }).then(unwrap)
      run = (data.runs || []).find((r: any) => String(r.ref_id) === String(taskId))
      return Boolean(run)
    }, { message: 'perception task must appear in the governed run list', timeout: 20_000 }).toBe(true)

    expect(run.kind).toBe('perception.run')
    expect(['running', 'success', 'failed']).toContain(run.status)
    const meta = JSON.parse(run.metadata_json)
    expect(meta.kinds).toContain('enum')
    expect(meta.repo_id).toBeTruthy()

    // And it is filterable / visible in the overview UI.
    await page.goto('/execgov/runs')
    await expect(page.getByTestId('execgov-overview')).toBeVisible()
    await page.getByTestId('execgov-filter-kind').selectOption('perception.run')
    await expect(page.getByTestId('execgov-run-row').first()).toContainText('perception.run')
  })
})
