import { test, expect, type Page } from '@playwright/test'
import { login, PM, authHeaders, tableRows, unwrap } from './helpers'

// 系统需求页（2026-11-20 概念统一）：系统需求即 spec 文档，行点击打开右侧 DetailPanel
// （版本历史 + 定稿动作，详见 docs.spec.ts）。本文件覆盖：空态引导、行渲染投影、
// FeatureDetail 执行 tab。造数用例清场与重跑安全沿用旧约定（字母序：本文件在
// docs/showcase/kanban/implementation 之后运行，清掉种子分片不影响它们）。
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

    // 研发流程组（2026-11-20）：业务需求之后是 系统需求 → 任务 → 测试用例
    await nav.getByRole('link', { name: '系统需求', exact: true }).click()
    await expect(page).toHaveURL(/\/system-requirements$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
    const flowTexts = await nav.locator('li:not([class*="menu-title"]) a').allInnerTexts()
    const flow = flowTexts.filter((t) =>
      ['版本规划', '业务需求', '系统需求', '任务', '测试用例', '发布记录'].includes(t))
    expect(flow).toEqual(['版本规划', '业务需求', '系统需求', '任务', '测试用例', '发布记录'])

    // demo 无系统需求 → 空态引导「在业务需求详情中拆分系统需求」+ 去业务需求入口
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

    // demo：feature「对公账户余额查询」（PM 为项目 owner，prd:write 过项目门）+ repo core-banking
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

    // 行渲染：标题 / 业务需求（feature 投影）/ 所属微服务 / 状态（未生成 → —）
    await page.goto('/system-requirements')
    const row = page.locator('table tbody tr', { hasText: title })
    await expect(row).toBeVisible()
    await expect(row).toContainText('对公账户余额查询')
    await expect(row).toContainText('core-banking')
    await expect(row).toContainText('—')

    // 行点击 → 右侧 DetailPanel（spec 文档浏览器，不再跳转功能页）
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
