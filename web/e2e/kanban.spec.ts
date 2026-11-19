// 组内多角色看板（/kanban，2026-11-19-kanban-group-board spec）：三视角列渲染、
// 卡片跳转、只看我的、组可见 tabs。demo 种子前提：feature「对公账户余额查询」的
// run 停在 B1 gate（B1 解析产出需求条目），SR 分片带冻结 spec、无 plan/无 pipeline，
// 无缺陷种子——QA 用例先经 API 造一条 open 缺陷再断言落列。
import { test, expect } from '@playwright/test'
import { login, PM, DEV, QA, authHeaders, unwrap } from './helpers'

test.describe('组内多角色看板（/kanban）', () => {
  test('PM 视角：默认落 pm 板，B1 列有卡，点击卡片跳 feature 详情', async ({ page }) => {
    await login(page, PM)
    await page.goto('/kanban')

    // 产品组单视角：无 tabs，标题直出。
    await expect(page.getByTestId('kanban-page')).toBeVisible()
    await expect(page.getByTestId('kanban-tab-dev')).toHaveCount(0)

    // demo run 停在 B1 gate：B1 列至少一张 BR 卡。
    const b1 = page.getByTestId('kanban-col-B1')
    await expect(b1).toBeVisible()
    await expect(b1.locator('[data-testid^="kanban-card-BR"]')).not.toHaveCount(0)

    // 卡片点击 → 嵌套 key 路由的 feature 详情。
    const card = b1.locator('[data-testid^="kanban-card-BR"]').first()
    await card.click()
    await expect(page).toHaveURL(/\/projects\/P\d+\/features\/F\d+/)
  })

  test('DEV 视角：plan 列承载 demo 指派分片；「只看我的」滤掉未指派卡并回写 URL', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/kanban')

    // 开发组长默认落 dev 板，且可见 dev+qa 两个 tab（development 同持 qa）。
    await expect(page.getByTestId('kanban-tab-qa')).toBeVisible()

    // demo 两种分片：余额查询分片（冻结 spec、无 plan、无人认领）→ spec 列；
    // 三块 showcase 分片（spec+plan、指派给开发组长）→ plan 列。
    const specCol = page.getByTestId('kanban-col-spec')
    await expect(specCol).toBeVisible()
    await expect(specCol.locator('[data-testid^="kanban-card-SR"]')).not.toHaveCount(0)
    const planCol = page.getByTestId('kanban-col-plan')
    await expect(planCol.locator('[data-testid^="kanban-card-SR"]')).not.toHaveCount(0)

    // 勾选「只看我的」：无人认领的 spec 列清空，指派给自己的 plan 列保留 + ?mine=1 回写。
    await page.getByTestId('kanban-mine').check()
    await expect(page).toHaveURL(/\/kanban\?view=dev&mine=1/)
    await expect(specCol.locator('[data-testid^="kanban-card-SR"]')).toHaveCount(0)
    await expect(planCol.locator('[data-testid^="kanban-card-SR"]')).not.toHaveCount(0)
  })

  test('QA 视角：API 造 open 缺陷后落「待处理」列，卡片跳缺陷详情', async ({ page }) => {
    await login(page, QA)
    const headers = await authHeaders(page)

    // 缺陷挂在 demo feature 上（锚点必填）；重复执行容忍：同名缺陷可多条，断言只看列内存在。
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

    // 卡片跳转 → 嵌套缺陷详情路由。
    await open.locator('[data-testid^="kanban-card-DF"]').first().click()
    await expect(page).toHaveURL(/\/projects\/P\d+\/defects\/DF\d+/)
  })
})
