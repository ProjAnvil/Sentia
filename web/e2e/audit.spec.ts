import { test, expect } from '@playwright/test'
import { login, ARCH, PM, tableRows } from './helpers'

test.describe('审计日志', () => {
  test.beforeEach(async ({ page }) => {
    await login(page, ARCH)
    await page.goto('/settings/audit')
    // 本测试自身登录即产生 ≥1 条 auth.login 记录
    await expect(tableRows(page).first()).toBeVisible()
  })

  test('操作人 / 动作类型 / 时间范围三筛选联动', async ({ page }) => {
    const rows = tableRows(page)

    // 1) 操作人筛选：以本用例登录者（arch）过滤 → 必有自己的 auth.login 记录
    const userSelect = page.getByLabel('操作人')
    await userSelect.selectOption(ARCH.name)
    await expect(rows.first()).toContainText(ARCH.name)
    const visible = await rows.count()
    expect(visible).toBeGreaterThan(0)
    // 联动：当前页所有行都属于所选操作人
    for (let i = 0; i < visible; i++) {
      await expect(rows.nth(i).locator('td:nth-child(3)')).toHaveText(ARCH.name)
    }

    // 2) 动作类型筛选：与操作人叠加，只留下 arch 的 auth.login
    await page.getByLabel('动作类型').selectOption('auth.login')
    await expect(rows.first()).toContainText('auth.login')
    for (let i = 0; i < (await rows.count()); i++) {
      await expect(rows.nth(i).locator('code')).toHaveText('auth.login')
    }

    // 3) 时间范围（platform hardening T5：快捷片替换下拉，改为服务端 since 窗口）：
    //    全部数据均为当天 → 「今天」不排空（筛选兼容而非误杀），且请求带 since
    const sinceP = page.waitForResponse(
      (r) =>
        r.request().method() === 'GET' &&
        new URL(r.url()).pathname === '/api/audit' &&
        new URL(r.url()).searchParams.has('since'),
    )
    const todayChip = page.getByRole('group', { name: '时间范围' }).getByRole('button', { name: '今天' })
    await todayChip.click()
    await expect(todayChip).toHaveAttribute('aria-pressed', 'true')
    expect((await sinceP).status()).toBe(200)
    await expect(rows.first()).toBeVisible()
  })

  test('叠加筛选无结果 → 空态呈现 + 一键清除恢复', async ({ page }) => {
    const rows = tableRows(page)
    const before = await rows.count()
    expect(before).toBeGreaterThan(0)

    // 搜索一个不可能命中关键词（DataTable 防抖本地过滤）→ 空态（自定义 empty slot）
    await page.locator('input[type="search"]').fill('zzz-e2e-no-match')
    await expect(page.getByText('没有符合当前筛选条件的记录')).toBeVisible()
    await expect(rows).toHaveCount(0)

    // 清除筛选：一键回到全量
    await page.getByRole('button', { name: '清除筛选' }).click()
    await expect(page.getByText('没有符合当前筛选条件的记录')).toHaveCount(0)
    await expect(rows).toHaveCount(before)
  })

  test('「加载更早」：demo 审计不足一批（<300）→ 触达末尾后按钮禁用并提示已加载全部', async ({ page }) => {
    const button = page.getByRole('button', { name: '加载更早的记录' })
    await expect(button).toBeEnabled()

    // demo 数据审计条数远小于一批 300 条 → keyset 请求返回空 → reachedEnd
    await button.click()
    await expect(page.getByRole('button', { name: '已加载全部记录' })).toBeDisabled()
    // 已加载数量提示随内容呈现
    await expect(page.getByText(/筛选作用于已加载的 \d+ 条/)).toBeVisible()
  })
})
