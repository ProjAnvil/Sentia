import { test, expect } from '@playwright/test'
import { login, PM, ARCH, tableRows } from './helpers'

test.describe('DataTable 分页', () => {
  test('审计列表翻页断言行变化；页大小切换生效', async ({ page, context }) => {
    // 数据准备：demo 审计初始只有零星登录记录，补足 >20 条（每 2 条保证翻页有第二页数据）
    // 走真实后端：对已有用户 pm 用错误密码登录 → 每次记一条 auth.login.failed 审计
    for (let i = 0; i < 25; i++) {
      const resp = await context.request.post('/api/auth/login', {
        data: { email: PM.email, password: `wrong-${i}` },
      })
      expect(resp.status()).toBe(401)
    }

    // 审计页需 audit:read：product 组为 false（RBAC 矩阵），深链会被重定向到
    // 首个可见分区；用 architect（audit:read ✓）登录查看审计列表。造数仍打 PM 账号。
    await login(page, ARCH)
    await page.goto('/settings/audit')
    const rows = tableRows(page)
    await expect(rows.first()).toBeVisible()
    const total = await rows.count()
    expect(total).toBeGreaterThan(20) // 数据准备后必然跨页

    // 默认 50 条/页：统计文案给出总量；单页装下全部（≤50）→ 分页按钮不渲染。
    // 共享后端的审计行数随整套件累积（每次 UI 登录都记一条 auth.login），>50 时
    // 走分页分支——两分支断言同一 DataTable 契约，不依赖套件级行数边界。
    const pager = page.getByRole('navigation', { name: '分页' })
    const stat = page.getByText(/第 1–\d+ 条 \/ 共 \d+ 条/)
    await expect(stat).toBeVisible()
    const statText = (await stat.textContent()) || ''
    const totalCount = Number((statText.match(/共 (\d+) 条/) || [])[1])
    expect(totalCount).toBeGreaterThanOrEqual(total)
    if (totalCount > 50) {
      await expect(pager).toBeVisible()
      await expect(stat).toHaveText(`第 1–50 条 / 共 ${totalCount} 条`)
    } else {
      await expect(pager).toHaveCount(0)
      await expect(stat).toHaveText(`第 1–${totalCount} 条 / 共 ${totalCount} 条`)
    }

    // 切换为 20 条/页 → 出现分页导航，翻到第 2 页后首行 ID 变化
    await page.getByLabel('每页条数').selectOption('20')
    await expect(pager).toBeVisible()
    const firstRowIdPage1 = await rows.first().locator('td:nth-child(1)').textContent()

    await page.getByRole('button', { name: '下一页' }).click()
    await expect(page.getByText(/第 21–\d+ 条 \/ 共 \d+ 条/)).toBeVisible()
    const firstRowIdPage2 = await rows.first().locator('td:nth-child(1)').textContent()
    expect(firstRowIdPage2, '翻页后首行应为更早的记录（ID 更小）').not.toEqual(firstRowIdPage1)

    // 上一页回到第 1 页，首行 ID 复原
    await page.getByRole('button', { name: '上一页' }).click()
    await expect(rows.first().locator('td:nth-child(1)')).toHaveText(firstRowIdPage1!)
  })
})
