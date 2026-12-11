// design material v2 (Task 7): enum/database design pages; Chinese create + JSON validation + English copy change on switch;
// database design changed to "multi-select + one confirm/reject": draft rows no longer have per-row buttons; bulk confirm uses
// /designs/confirm-batch; batch reject runs serial per-item reject.
// known pitfall: page.request does not share the localStorage Bearer token, so authHeaders must be attached manually.
import { test, expect } from '@playwright/test'
import { login, DEV, authHeaders, unwrap } from './helpers'

test.describe('设计页（枚举/库表）', () => {
  test('枚举设计：中文创建 → 列表可见（含 JSON 校验拦截）→ 切英文文案变化', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/design/enum')

    // sidebar menu appears (menu_registry seed + frontend MENU_PATHS mapping)
    await expect(page.locator('nav a', { hasText: '枚举设计' })).toBeVisible()

    const stamp = Date.now()
    const code = `E2EStatus${stamp}`
    await page.getByRole('button', { name: '新建枚举设计' }).click()
    const dlg = page.locator('dialog[open]')
    await expect(dlg).toBeVisible()

    // required + invalid JSON: save is blocked (JSON.parse validation), dialog stays open
    await dlg.locator('input.input').first().fill(`账户状态-${stamp}`)
    await dlg.locator('input.input').nth(1).fill(code)
    await dlg.locator('textarea').nth(1).fill('{"ACTIVE": 1')
    await dlg.getByRole('button', { name: '保存' }).click()
    await expect(dlg.getByText('JSON 格式不正确')).toBeVisible()
    await expect(dlg).toBeVisible()

    // change to valid JSON -> save succeeds -> row visible; manual entry is confirmed by default
    await dlg.locator('textarea').nth(1).fill('{"ACTIVE": 1, "FROZEN": 2}')
    await dlg.getByRole('button', { name: '保存' }).click()
    await expect(dlg).toHaveCount(0)

    const row = page.locator('table tbody tr', { hasText: code })
    await expect(row).toBeVisible()
    await expect(row.locator('.badge', { hasText: '已确认' })).toBeVisible()

    // switch to English: menus + page copy change instantly (i18n dictionary zh/en share the same key set).
    // language selection moved into settings / general (2026-11-13 section C): radio row endonym copy is stable and takes effect on selection; return to this page to assert.
    await page.goto('/settings/general')
    await page.getByRole('radio', { name: 'English' }).check()
    await page.goto('/design/enum')
    await expect(page.locator('nav a', { hasText: 'Enum Designs' })).toBeVisible()
    await expect(page.locator('nav a', { hasText: '枚举设计' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'New Enum Design' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: 'Confirmed' })).toBeVisible()
  })

  test('库表设计：AI 草稿 → 勾选 → 批量确认 → 状态变已确认', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)

    // API creates a draft: POST explicitly carries status=draft / source=ai (manual creation defaults to confirmed/manual)
    const repos = await page.request.get('/api/repos', { headers }).then(unwrap)
    expect(repos.length).toBeGreaterThan(0)
    const stamp = Date.now()
    const resp = await page.request.post('/api/design/db', {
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
    const created = await unwrap(resp)

    await page.goto('/design/db')
    const row = page.locator('table tbody tr', { hasText: `e2e-库表草稿-${stamp}` })
    await expect(row).toBeVisible()
    // Overview drops the two low-value columns; status keeps both badges on one line.
    await expect(page.getByRole('columnheader', { name: '说明', exact: true })).toHaveCount(0)
    await expect(page.getByRole('columnheader', { name: '表结构', exact: true })).toHaveCount(0)
    await expect(row.locator('.badge', { hasText: '草稿' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: 'AI 生成' })).toBeVisible()
    const badgeTops = await row.locator('td').nth(5).locator('.badge').evaluateAll(
      (els) => els.map((el) => Math.round(el.getBoundingClientRect().top)),
    )
    expect(new Set(badgeTops).size).toBe(1)
    // per-row confirm/reject removed; both actions moved to the bulk action bar
    await expect(row.getByRole('button', { name: '确认', exact: true })).toHaveCount(0)
    await expect(row.getByRole('button', { name: '拒绝', exact: true })).toHaveCount(0)

    await row.locator('input[type="checkbox"]').check()
    const bar = page.locator('[data-testid="bulk-action-bar"]')
    await expect(bar).toBeVisible()
    await expect(bar).toContainText('已选 1')
    await bar.locator('[data-testid="db-bulk-confirm"]').click()

    // the draft badge disappears and state becomes confirmed (DEFINES graph edges have no visible UI, so use the row status)
    await expect(row.locator('.badge', { hasText: '已确认' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: '草稿' })).toHaveCount(0)
    const confirmedTops = await row.locator('td').nth(5).locator('.badge').evaluateAll(
      (els) => els.map((el) => Math.round(el.getBoundingClientRect().top)),
    )
    expect(new Set(confirmedTops).size).toBe(1)
    const after = await page.request.get('/api/design/db', { headers }).then(unwrap)
    expect(after.find((d: any) => d.id === created.id)?.status).toBe('confirmed')
  })

  test('库表设计：勾选草稿 → 批量拒绝（危险确认）→ 行与底层记录消失', async ({ page }) => {
    await login(page, DEV)
    const headers = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers }).then(unwrap)
    const stamp = Date.now()
    const name = `e2e-库表拒绝-${stamp}`
    const resp = await page.request.post('/api/design/db', {
      headers,
      data: {
        repo_id: repos[0].id,
        name,
        description: 'e2e seeded ai draft',
        tables_json: '{}',
        status: 'draft',
        source: 'ai',
      },
    })
    expect(resp.ok()).toBeTruthy()
    const created = await unwrap(resp)

    await page.goto('/design/db')
    const row = page.locator('table tbody tr', { hasText: name })
    await expect(row).toBeVisible()
    await row.locator('input[type="checkbox"]').check()
    const bar = page.locator('[data-testid="bulk-action-bar"]')
    await bar.locator('[data-testid="db-bulk-reject"]').click()

    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toBeVisible()
    await expect(dlg).toContainText('批量拒绝设计')
    await dlg.getByRole('button', { name: '拒绝', exact: true }).click()

    await expect(row).toHaveCount(0)
    const after = await page.request.get('/api/design/db', { headers }).then(unwrap)
    expect(after.find((d: any) => d.id === created.id)).toBeUndefined()
  })
})
