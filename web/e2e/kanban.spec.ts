// in-group multi-role board (/kanban, 2026-11-19-kanban-group-board spec): three-view column rendering,
// card jump, mine-only, group-visible tabs. Demo seed precondition: the feature "corporate account balance query" has
// run stops at the B1 gate (B1 parsing produces requirement items); SR has a finalized spec, no plan / no pipeline,
// no defect seed; the QA case first creates an open defect via API, then asserts it lands in the column.
import { test, expect } from '@playwright/test'
import { login, PM, DEV, QA, authHeaders, unwrap } from './helpers'

test.describe('组内多角色看板（/kanban）', () => {
  test('PM 视角：默认落 pm 板，B1 列有卡，点击卡片跳 feature 详情', async ({ page }) => {
    await login(page, PM)
    await page.goto('/kanban')

    // product group single view: no tabs, title shown directly.
    await expect(page.getByTestId('kanban-page')).toBeVisible()
    await expect(page.getByTestId('kanban-tab-dev')).toHaveCount(0)

    // demo run stops at the B1 gate: the B1 column has at least one BR card.
    const b1 = page.getByTestId('kanban-col-B1')
    await expect(b1).toBeVisible()
    await expect(b1.locator('[data-testid^="kanban-card-BR"]')).not.toHaveCount(0)

    // card click -> feature detail at the nested key route.
    const card = b1.locator('[data-testid^="kanban-card-BR"]').first()
    await card.click()
    await expect(page).toHaveURL(/\/projects\/P\d+\/features\/F\d+/)
  })

  test('DEV 视角：plan 列承载 demo 指派分片；「只看我的」滤掉未指派卡并回写 URL', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/kanban')

    // the dev lead lands on the dev board by default and sees both dev+qa tabs (development also holds qa).
    await expect(page.getByTestId('kanban-tab-qa')).toBeVisible()

    // demo has two shard types: balance-query shard (final spec, no plan, unclaimed) -> spec column;
    // three showcase shards (spec+plan, assigned to the dev lead) -> plan column.
    const specCol = page.getByTestId('kanban-col-spec')
    await expect(specCol).toBeVisible()
    await expect(specCol.locator('[data-testid^="kanban-card-SR"]')).not.toHaveCount(0)
    const planCol = page.getByTestId('kanban-col-plan')
    await expect(planCol.locator('[data-testid^="kanban-card-SR"]')).not.toHaveCount(0)

    // check "mine only": the unclaimed spec column empties, the plan column assigned to self remains, and ?mine=1 is written back.
    await page.getByTestId('kanban-mine').check()
    await expect(page).toHaveURL(/\/kanban\?view=dev&mine=1/)
    await expect(specCol.locator('[data-testid^="kanban-card-SR"]')).toHaveCount(0)
    await expect(planCol.locator('[data-testid^="kanban-card-SR"]')).not.toHaveCount(0)
  })

  test('QA 视角：API 造 open 缺陷后落「待处理」列，卡片跳缺陷详情', async ({ page }) => {
    await login(page, QA)
    const headers = await authHeaders(page)

    // the defect is attached to the demo feature (anchor required); rerun tolerant: duplicate titles allowed, assert only presence in the column.
    const feats = await page.request.get('/api/features', { headers }).then(unwrap)
    expect(feats.length).toBeGreaterThan(0)
    const created = await page.request.post('/api/defects', {
      headers,
      data: {
        title: `kanban-e2e open 缺陷 ${Date.now()}`,
        severity: 'major',
        feature_id: feats[0].id,
        description: 'e2e seeded',
        preconditions: '-',
        steps: '-',
        expected: '-',
      },
    })
    expect(created.ok()).toBeTruthy()

    await page.goto('/kanban?view=qa')
    const open = page.getByTestId('kanban-col-open')
    await expect(open).toBeVisible()
    await expect(open.locator('[data-testid^="kanban-card-DF"]')).not.toHaveCount(0)

    // card jump -> nested defect detail route.
    await open.locator('[data-testid^="kanban-card-DF"]').first().click()
    await expect(page).toHaveURL(/\/projects\/P\d+\/defects\/DF\d+/)
  })
})
