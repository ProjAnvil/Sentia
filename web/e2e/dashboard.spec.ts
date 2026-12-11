import { test, expect } from '@playwright/test'
import { login, PM, DEV, authHeaders, unwrap } from './helpers'

test.describe('仪表盘', () => {
  test('首载骨架 → 数据渲染过渡，统计卡展示非零数据', async ({ page }) => {
    // slow down the /stats/dashboard response so the initial skeleton is deterministically observable (assertions still use expect auto-wait)
    await page.route('**/api/stats/dashboard', async (route) => {
      await page.waitForTimeout(500)
      await route.continue()
    })
    await login(page, PM) // login 后跳转 '/'，仪表盘进入 loading 态
    await expect(page.getByLabel('正在加载，请稍候').first()).toBeVisible()

    // S4 rename: "feature" is displayed as "business requirement" in the stat card label.
    // Read the authoritative stats: earlier specs may delete API groups, so a hard-coded
    // count would depend on suite order.
    const stats = await page.request
      .get('/api/stats/dashboard', { headers: await authHeaders(page) })
      .then(unwrap)
    // The API is authoritative for the expected value, but the comparison is
    // only meaningful when the seeded project actually has entities.
    expect(Number(stats.feature_total), 'the dashboard has a non-zero requirement total').toBeGreaterThan(0)
    const totalCard = page.locator('.stat:has(.stat-title:text-is("业务需求总数"))')
    await expect(totalCard.locator('.stat-value')).toHaveText(String(stats.feature_total))
    await expect(page.getByLabel('正在加载，请稍候')).toHaveCount(0)

    await expect(page.getByText(`API 接口：${stats.api_count}`)).toBeVisible()
    await expect(page.getByText(`代码库：${stats.repo_count}`)).toBeVisible()
  })

  test('待我确认的审批：demo 的 B1 gate（产品组）对 pm 可见', async ({ page }) => {
    await login(page, PM)
    // The demo feature "corporate account balance query" has a run stopped at the B1 gate with gate_role=product, so pm has exactly 1 todo
    const card = page.locator('.card:has-text("待我确认的审批")')
    await expect(card).toBeVisible()
    await expect(card).toContainText('待我确认的审批（1）')
    await expect(card.getByRole('button', { name: '对公账户余额查询' })).toBeVisible()
    // 2026-11-18 ruling: gate decisions live on /workflows — pending rows route there (waiting queue first)
    await card.getByRole('button', { name: '去处理' }).click()
    await expect(page).toHaveURL(/\/workflows$/)
    const row = page.locator('[data-testid="wf-run-row"]', { hasText: '对公账户余额查询' })
    await expect(row).toBeVisible()
    await expect(row.locator('[data-testid="wf-my-group"]')).toBeVisible()
  })

  test('待我确认的审批：非 gate 角色用户（dev/开发组）不渲染', async ({ page }) => {
    await login(page, DEV)
    await expect(page.getByText(/待我确认的审批/)).toHaveCount(0)
  })
})
