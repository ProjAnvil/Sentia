import { test, expect, type Page } from '@playwright/test'
import { login, PM, authHeaders, tableRows, unwrap } from './helpers'

// system requirements page (2026-11-20 concept unification): system requirements are spec documents; clicking a row opens the right-side DetailPanel
// (version history + finalize action, see docs.spec.ts). This file covers: empty-state guide, row render projection,
// FeatureDetail execution tab. Fixture cleanup and rerun safety follow the old convention (alphabetical order: this file runs after
// docs/showcase/kanban/implementation, so clearing seeded shards does not affect them).
async function cleanupE2eShards(page: Page) {
  const h = await authHeaders(page)
  const list = (await page.request.get('/api/system-requirements', { headers: h }).then(unwrap)) as any[]
  for (const sr of Array.isArray(list) ? list : []) {
    await page.request.delete(`/api/system-requirements/${sr.id}`, { headers: h })
  }
}

test.describe('系统需求页', () => {
  test('侧栏菜单 → /system-requirements；demo 无数据空态引导', async ({ page }) => {
    await login(page, PM)
    await cleanupE2eShards(page)
    const nav = page.getByRole('navigation', { name: '主导航' })

    // development flow group (2026-11-20): after business requirements come system requirements -> tasks -> test cases
    await nav.getByRole('link', { name: '系统需求', exact: true }).click()
    await expect(page).toHaveURL(/\/system-requirements$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
    const flowTexts = await nav.locator('li:not([class*="menu-title"]) a').allInnerTexts()
    const flow = flowTexts.filter((t) =>
      ['版本规划', '业务需求', '系统需求', '任务', '测试用例', '发布记录'].includes(t))
    expect(flow).toEqual(['版本规划', '业务需求', '系统需求', '任务', '测试用例', '发布记录'])

    // demo has no system requirements -> empty-state guide "split system requirements in the business requirement detail" + an entry to business requirements
    await expect(tableRows(page)).toHaveCount(0)
    const empty = page.locator('table tbody td[colspan="5"]')
    await expect(empty).toContainText('还没有系统需求——在业务需求详情中拆分系统需求')
    await empty.getByRole('button', { name: '去业务需求' }).click()
    await expect(page).toHaveURL(/\/features$/)
  })

  test('API 造数：列表行渲染（投影 + 未生成状态）+ 行点击 → DetailPanel', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const title = `e2e 系统需求行 ${Date.now()}`

    // demo: feature "corporate account balance query" (PM is the project owner, prd:write passes the project gate) + repo core-banking
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const feature = feats.find((f: any) => f.title === '对公账户余额查询')
    expect(feature).toBeTruthy()
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    const created = await page.request
      .post(`/api/features/${feature.id}/system-requirements`, {
        headers: h,
        data: { repo_id: repo.id, title },
      })
      .then(unwrap)
    expect(created.id).toBeTruthy()

    // row render: title / business requirement (feature projection) / service / status (not generated -> dash)
    await page.goto('/system-requirements')
    const row = page.locator('table tbody tr', { hasText: title })
    await expect(row).toBeVisible()
    await expect(row).toContainText('对公账户余额查询')
    await expect(row).toContainText('core-banking')
    await expect(row).toContainText('—')

    // row click -> right-side DetailPanel (spec document browser, no jump to the feature page)
    await row.click()
    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()
    await expect(panel).toContainText(title)
    await expect(panel).toContainText('core-banking')
    await panel.getByRole('button', { name: '收起详情' }).click()

    await page.request.delete(`/api/system-requirements/${created.id}`, { headers: h })
  })

  test('FeatureDetail 执行 tab：空态文案 + 新建入口预选 feature', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('row', { name: /对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()

    // Execution tab: empty state plus the dispatch entry (the create route moved to the wizard).
    await page.getByRole('tab', { name: '执行' }).click()
    await expect(page.getByText(/该业务需求还没有执行流水线/)).toBeVisible()
    await expect(page.getByRole('button', { name: '新建流水线' }).first()).toBeVisible()

    // The entry preselects the feature by key; Layout appends the adopted project key.
    await page.getByRole('button', { name: '新建流水线' }).first().click()
    await expect(page).toHaveURL(/\/implementation\/new\?feature=F\d+&project=P\d+$/)
  })
})
