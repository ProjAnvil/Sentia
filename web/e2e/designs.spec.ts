// 设计物料 v2（Task 7）：枚举/数据库设计页——中文创建 + JSON 校验 + 切英文文案变化；
// AI 草稿（API seed）→ 确认 → 草稿 badge 消失/状态变 confirmed。
// 既有坑：page.request 不共享 localStorage 的 Bearer token，须 authHeaders 手工附加。
import { test, expect } from '@playwright/test'
import { login, DEV, authHeaders } from './helpers'

test.describe('设计页（枚举/库表）', () => {
  test('枚举设计：中文创建 → 列表可见（含 JSON 校验拦截）→ 切英文文案变化', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/enum-designs')

    // 侧栏菜单出现（menu_registry seed + 前端 MENU_PATHS 映射）
    await expect(page.locator('nav a', { hasText: '枚举设计' })).toBeVisible()

    const stamp = Date.now()
    const code = `E2EStatus${stamp}`
    await page.getByRole('button', { name: '新建枚举设计' }).click()
    const dlg = page.locator('dialog[open]')
    await expect(dlg).toBeVisible()

    // 必填 + 非法 JSON：保存被拦（JSON.parse 校验），弹窗不关
    await dlg.locator('input.input').first().fill(`账户状态-${stamp}`)
    await dlg.locator('input.input').nth(1).fill(code)
    await dlg.locator('textarea').nth(1).fill('{"ACTIVE": 1')
    await dlg.getByRole('button', { name: '保存' }).click()
    await expect(dlg.getByText('JSON 格式不正确')).toBeVisible()
    await expect(dlg).toBeVisible()

    // 改为合法 JSON → 保存成功 → 行可见，人工录入默认已确认
    await dlg.locator('textarea').nth(1).fill('{"ACTIVE": 1, "FROZEN": 2}')
    await dlg.getByRole('button', { name: '保存' }).click()
    await expect(dlg).toHaveCount(0)

    const row = page.locator('table tbody tr', { hasText: code })
    await expect(row).toBeVisible()
    await expect(row.locator('.badge', { hasText: '已确认' })).toBeVisible()

    // 切英文：菜单 + 页面文案即时变化（i18n 字典 zh/en 同键集）。
    // 语言选择迁入设置·通用分区（2026-11-13 §C）：radio 行 endonym 文案稳定，选中即生效；切完回到本页断言。
    await page.goto('/settings/general')
    await page.getByRole('radio', { name: 'English' }).check()
    await page.goto('/enum-designs')
    await expect(page.locator('nav a', { hasText: 'Enum Designs' })).toBeVisible()
    await expect(page.locator('nav a', { hasText: '枚举设计' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'New Enum Design' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: 'Confirmed' })).toBeVisible()
  })

  test('库表设计：AI 草稿（API seed）→ 确认 → 草稿 badge 消失/状态变 confirmed', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)

    // API 造草稿：POST 显式带 status=draft / source=ai（人工创建默认 confirmed/manual）
    const repos = await page.request.get('/api/repos', { headers }).then((r) => r.json())
    expect(repos.length).toBeGreaterThan(0)
    const stamp = Date.now()
    const resp = await page.request.post('/api/database-designs', {
      headers,
      data: {
        repo_id: repos[0].id,
        name: `e2e-库表草稿-${stamp}`,
        description: 'e2e seeded ai draft',
        tables_json: JSON.stringify({ users: { columns: ['id', 'name'] } }),
        status: 'draft',
        source: 'ai',
      },
    })
    expect(resp.ok()).toBeTruthy()
    const created = await resp.json()

    await page.goto('/database-designs')
    const row = page.locator('table tbody tr', { hasText: `e2e-库表草稿-${stamp}` })
    await expect(row).toBeVisible()
    // 草稿 badge + AI 生成来源 badge + 确认/拒绝操作组
    await expect(row.locator('.badge', { hasText: '草稿' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: 'AI 生成' })).toBeVisible()
    await expect(row.getByRole('button', { name: '确认', exact: true })).toBeVisible()

    await row.getByRole('button', { name: '确认', exact: true }).click()

    // 草稿 badge 消失、状态变已确认、确认/拒绝操作组消失（DEFINES 图谱边无可视 UI，以行 status 为准）
    await expect(row.locator('.badge', { hasText: '已确认' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: '草稿' })).toHaveCount(0)
    await expect(row.getByRole('button', { name: '确认', exact: true })).toHaveCount(0)
    await expect(row.getByRole('button', { name: '拒绝', exact: true })).toHaveCount(0)

    const after = await page.request.get('/api/database-designs', { headers }).then((r) => r.json())
    expect(after.find((d: any) => d.id === created.id)?.status).toBe('confirmed')
  })
})
