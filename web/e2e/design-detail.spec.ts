import { test, expect, type Page } from '@playwright/test'
import { login, DEV, authHeaders, unwrap } from './helpers'

// Unified design detail (/design/:kind/:designId): every design owns a DS key and a
// three-state lifecycle status. These specs cover all four kinds plus the sidebar
// active-menu mapping. Read-only assertions only — the shared e2e backend must not be
// mutated by a detail-page visit.
async function registryRows(page: Page, headers: Record<string, string>, kind: string) {
  const resp = await page.request.get(`/api/design/registry?kind=${kind}`, { headers })
  expect(resp.ok()).toBeTruthy()
  const rows = (await unwrap(resp)) as {
    design_id: string
    kind: string
    ref_id: number
    status: string
  }[]
  expect(rows.length).toBeGreaterThan(0)
  return rows
}

// The API list specs delete APIs, and a design-registry row outlives its source row
// (the detail page renders a tombstone). Pick a DS id whose underlying API still
// exists so the parameter-content assertions stay meaningful under parallel runs.
async function liveApiRow(page: Page, headers: Record<string, string>) {
  const rows = await registryRows(page, headers, 'api')
  for (const row of rows) {
    const resp = await page.request.get(`/api/knot/apis/${row.ref_id}`, { headers })
    if (resp.ok()) return row
  }
  throw new Error('no api design with a live source row')
}

test.describe('Unified design detail (all four kinds)', () => {
  test('db: a list row click opens a detail page with an editable SQL DDL editor', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const rows = await registryRows(page, headers, 'db')

    await page.goto('/design/db')
    // The whole row is the navigation target — no dedicated detail link or button.
    await expect(page.locator('[data-testid="design-detail-link"]')).toHaveCount(0)
    await expect(page.locator('[data-testid="design-id-link"]')).toHaveCount(0)
    const firstRow = page.locator('tbody tr[data-testid="design-row"]').first()
    await expect(firstRow).toBeVisible()
    const cell = firstRow.locator('[data-testid="design-id-cell"]')
    const dsId = (await cell.textContent())!.trim()
    expect(dsId).toMatch(/^DS\d+$/)
    expect(rows.some((r) => r.design_id === dsId)).toBeTruthy()

    await cell.click()
    await expect(page).toHaveURL(new RegExp(`/design/db/${dsId}$`))
    await expect(page.locator('[data-testid="design-id"]')).toHaveText(dsId)
    await expect(page.getByText('设计状态', { exact: true })).toBeVisible()
    // The detail page is a version-iteration page: one design, many versions.
    await expect(page.getByRole('heading', { name: '版本迭代' })).toBeVisible()
    await expect(page.locator('[data-testid="design-version-table"]')).toBeVisible()
    await expect(page.locator('[data-testid="design-new-version"]')).toBeVisible()

    // SQL DDL replaces the JSON blob as the primary DB view; the JSON stays as a
    // collapsed read-only snapshot.
    await expect(page.getByText('SQL DDL', { exact: true })).toBeVisible()
    await expect(page.getByText('原始表结构 JSON（只读）')).toBeVisible()
    const editor = page.locator('[data-testid="code-editor"]')
    await expect(editor).toBeVisible({ timeout: 30_000 })
    await expect(editor.locator('.monaco-editor')).toBeVisible({ timeout: 30_000 })
    // The editor must honour its 28rem height: flex-1 on an auto-height parent
    // used to collapse it to a flat strip with no readable content.
    const box = await editor.boundingBox()
    expect(box?.height ?? 0, 'SQL editor must render at its declared height').toBeGreaterThan(300)
    // Same for the collapsed raw-JSON snapshot once expanded.
    await page.getByText('原始表结构 JSON（只读）').click()
    const rawBox = await page.locator('details pre').first().boundingBox()
    expect(rawBox?.height ?? 0, 'raw JSON must not render as a flat strip').toBeGreaterThanOrEqual(120)
  })

  test('enum: detail renders values as a KV table, not a JSON editor', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const row = (await registryRows(page, headers, 'enum'))[0]
    await page.goto(`/design/enum/${row.design_id}`)
    await expect(page.locator('[data-testid="design-id"]')).toHaveText(row.design_id)
    await expect(page.getByText('枚举取值', { exact: true })).toBeVisible()
    await expect(page.getByRole('columnheader', { name: '键', exact: true })).toBeVisible()
    await expect(page.getByRole('columnheader', { name: '值', exact: true })).toBeVisible()
    const table = page.locator('[data-testid="enum-values-table"]')
    const pairs = await table.locator('tbody tr').evaluateAll((rows) =>
      rows.map((r) => [...r.querySelectorAll('td')].map((td) => td.textContent?.trim() ?? '')),
    )
    expect(pairs.length).toBeGreaterThan(0)
    expect(pairs.every((p) => p.length === 2 && p[0].length > 0)).toBeTruthy()
    await expect(page.locator('[data-testid="code-editor"]')).toHaveCount(0)
    await expect(page.getByText('枚举值 JSON', { exact: true })).toHaveCount(0)
  })

  test('cache: detail renders the structured cache fields', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const row = (await registryRows(page, headers, 'cache'))[0]
    await page.goto(`/design/cache/${row.design_id}`)
    await expect(page.locator('[data-testid="design-id"]')).toHaveText(row.design_id)
    await expect(page.getByText('缓存设计字段', { exact: true })).toBeVisible()
    await expect(page.getByText('值结构', { exact: true })).toBeVisible()
    await expect(page.getByText('使用场景', { exact: true })).toBeVisible()
  })

  test('api: detail renders the shared API parameter content', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const row = await liveApiRow(page, headers)
    await page.goto(`/design/api/${row.design_id}`)
    await expect(page.locator('[data-testid="design-id"]')).toHaveText(row.design_id)
    await expect(page.getByText('接口参数与示例', { exact: true })).toBeVisible()
    await expect(page.locator('[data-testid="api-detail-request"]')).toBeVisible()
    await expect(page.locator('[data-testid="api-detail-response"]')).toBeVisible()
  })

  test('api: detail route highlights the owning /apis menu item', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const row = await liveApiRow(page, headers)
    await page.goto(`/design/api/${row.design_id}`)
    const active = page.locator('aside nav.menu a.menu-active')
    await expect(active).toHaveCount(1)
    await expect(active).toContainText('API 接口')
  })
})
