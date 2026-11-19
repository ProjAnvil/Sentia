// Global spec/plan version list pages (sidebar IA 2026-11-19, 研发 module): one row per shard
// (latest version), microservice filter top-right, row click opens the DetailPanel version
// history. Demo data: the showcase feature (行内转账限额管理) carries 3 spec shards as
// frozen-v1 + draft-v2 (regenerate-at-gate history) + plan shards; the live feature
// (对公账户余额查询) has the same shape on core-banking.
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap } from './helpers'

test.describe('Spec/Plan 全局列表页（研发模块）', () => {
  test('侧栏入口 + 分片行（最新版本/冻结徽标）+ 微服务筛选收敛', async ({ page }) => {
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await nav.getByRole('link', { name: 'Spec 文档', exact: true }).click()
    await expect(page).toHaveURL(/\/specs$/)

    // showcase payment 分片行（按分片标题定位，created_at DESC 不保证组内行序）：v2 草稿 → 未冻结
    const row = page.locator('[data-testid^="shard-row-"]', { hasText: '转账限额校验' }).first()
    await expect(row).toBeVisible()
    await expect(row).toContainText('payment')
    await expect(row).toContainText('v2')
    await expect(row.locator('.badge.badge-ghost', { hasText: '未冻结' })).toBeVisible()

    // 微服务筛选（右上角下拉）收敛到 payment 的分片
    await page.locator('[data-testid="shard-repo-filter"]').selectOption({ label: 'payment' })
    const rows = page.locator('[data-testid^="shard-row-"]')
    await expect(rows.filter({ hasText: 'customer' })).toHaveCount(0)
    await expect(rows.filter({ hasText: 'payment' }).first()).toBeVisible()

    // 文本搜索：feature 标题
    await page.locator('[data-testid="shard-repo-filter"]').selectOption({ label: '全部微服务' })
    await page.locator('[data-testid="shard-search"]').fill('对公账户')
    await expect(rows.filter({ hasText: '对公账户余额查询' }).first()).toBeVisible()
    await expect(rows.filter({ hasText: '行内转账限额管理' })).toHaveCount(0)
  })

  test('行点击 → DetailPanel 版本历史（版本切换 + 全文）', async ({ page }) => {
    await login(page, PM)
    await page.goto('/specs')

    // The demo core-banking shard (later specs may add newer e2e fixtures on the same feature —
    // pin the row by feature title AND shard repo to stay order-independent)
    const row = page.locator('[data-testid^="shard-row-"]', { hasText: '对公账户余额查询' })
      .filter({ hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()
    await row.click()

    // 右侧 DetailPanel：标题带 feature/分片；版本下拉列出 v2/v1；正文为分片 spec 全文
    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()
    await expect(panel).toContainText('core-banking')
    const versions = page.locator('[data-testid="shard-version-select"]')
    await expect(versions).toBeVisible()
    await expect(versions.locator('option')).toHaveCount(2)
    await expect(page.locator('[data-testid="shard-content"]')).toContainText('# core-banking 分片：余额查询与缓存失效')

    // 切到 v1（冻结版）：内容同一分片的旧版本，标题含已冻结标记
    await versions.selectOption({ index: 1 })
    await expect(page.locator('[data-testid="shard-content"]')).toContainText('core:balance')
    await panel.getByRole('button', { name: '收起详情' }).click()
    await expect(panel).toHaveCount(0)
  })

  test('Plan 页：入口 + 分片行 + 无冻结列', async ({ page }) => {
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await nav.getByRole('link', { name: 'Plan 文档', exact: true }).click()
    await expect(page).toHaveURL(/\/plans$/)

    const row = page.locator('[data-testid^="shard-row-"]', { hasText: '行内转账限额管理' }).first()
    await expect(row).toBeVisible()
    // plans 无冻结态列（表头不含 冻结态）
    await expect(page.getByRole('columnheader', { name: '冻结态' })).toHaveCount(0)

    // API 形状：/plans 全局列表携带 feature key/title + 分片投影
    const h = await authHeaders(page)
    const list = await page.request.get('/api/plans', { headers: h }).then(unwrap)
    expect(Array.isArray(list)).toBeTruthy()
    const sample = list.find((p: any) => p.repo_name === 'payment')
    expect(sample?.feature_key).toMatch(/^F\d+/)
    expect(sample?.title).toBeTruthy()

    const payRow = page.locator('[data-testid^="shard-row-"]', { hasText: '转账限额校验' }).first()
    await payRow.click()
    await expect(page.locator('[data-testid="shard-content"]')).toContainText('# payment 分片计划')
  })
})
