// 缺陷管理 e2e（sidebar IA spec §11）五例：
// ① UI 创建 → 列表行出现且严重度/状态 badge 文案+配色正确；
// ② 完整流转 open→in_progress→fixed→verified：逐态按钮组 + 状态历史逐条追加；
// ③ 深链不存在 id → NotFoundState；
// ④ 无 defect:write（product 组）：新建按钮 btn-disabled 且 API 403 data-code=PERM_DENIED；
// ⑤ sidebar 研发流程组含「缺陷管理」菜单并可跳转。
import { test, expect } from '@playwright/test'
import { login, PM, QA, authHeaders } from './helpers'

test.describe('缺陷管理', () => {
  test('① 创建缺陷：列表行 badge 断言（严重度/状态）', async ({ page }) => {
    await login(page, QA)
    await page.goto('/defects')

    await page.getByRole('button', { name: '新建缺陷' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toBeVisible()
    await box.locator('input').first().fill('登录页在弱网下偶发白屏')
    // Selects in the modal: severity / feature / repo — link the demo feature so the
    // project-scoped list (feature → project join) shows the row for the member user
    await box.locator('select').first().selectOption('major')
    await box.locator('select').nth(1).selectOption({ index: 1 })
    await box.getByRole('button', { name: '创建', exact: true }).click()

    const row = page.getByRole('row', { name: /登录页在弱网下偶发白屏/ })
    await expect(row).toBeVisible()
    // Severity badge: text 严重 + badge-warning (spec §11 color map)
    const severity = row.locator('.badge').filter({ hasText: '严重' })
    await expect(severity).toBeVisible()
    await expect(severity).toHaveClass(/badge-warning/)
    // Status badge: text 待处理 + ghost styling (server-set open on create)
    const status = row.locator('.badge').filter({ hasText: '待处理' })
    await expect(status).toBeVisible()
    await expect(status).not.toHaveClass(/badge-(info|warning|error|success|neutral)/)
  })

  test('② 完整流转：逐态按钮组 + 状态历史追加', async ({ page }) => {
    await login(page, QA)
    const h = await authHeaders(page)
    // API setup (UI create covered by ①): link the demo feature so the defect rides the project scope
    const feats = await page.request.get('/api/features', { headers: h }).then((r) => r.json())
    expect(feats.length).toBeGreaterThan(0)
    const created = await page.request
      .post('/api/defects', { headers: h, data: { title: '支付回调签名校验偶发失败', severity: 'blocker', feature_id: feats[0].id } })
      .then((r) => r.json())
    expect(created.id).toBeTruthy()
    await page.goto(`/defects/${created.id}`)
    await expect(page.getByRole('heading', { name: /支付回调签名校验偶发失败/ })).toBeVisible()

    const history = page.locator('ul.text-sm li')
    // Header card is the first .card; scoping keeps the status badge distinct from history badges
    const headerBadges = page.locator('.card').first().locator('.badge')

    // open: [开始处理] only (plus 不予修复 ghost action)
    await expect(headerBadges.filter({ hasText: '待处理' })).toBeVisible()
    await expect(page.getByRole('button', { name: '开始处理' })).toBeVisible()
    await expect(page.getByRole('button', { name: '标记修复' })).toHaveCount(0)

    // open → in_progress
    await page.getByRole('button', { name: '开始处理' }).click()
    await expect(headerBadges.filter({ hasText: '处理中' })).toBeVisible()
    await expect(page.getByRole('button', { name: '标记修复' })).toBeVisible()
    await expect(page.getByRole('button', { name: '开始处理' })).toHaveCount(0)
    await expect(history).toHaveCount(1)
    await expect(history.first()).toContainText('测试工程师')

    // in_progress → fixed
    await page.getByRole('button', { name: '标记修复' }).click()
    await expect(headerBadges.filter({ hasText: '已修复' })).toBeVisible()
    await expect(page.getByRole('button', { name: '验证通过' })).toBeVisible()
    await expect(page.getByRole('button', { name: '打回重开' })).toBeVisible()
    await expect(history).toHaveCount(2)

    // fixed → verified (happy path end)
    await page.getByRole('button', { name: '验证通过' }).click()
    await expect(headerBadges.filter({ hasText: '已验证' })).toBeVisible()
    await expect(page.getByRole('button', { name: '验证通过' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: '不予修复' })).toBeVisible()
    await expect(history).toHaveCount(3)
    // Last event: fixed → verified, performed by the tester
    await expect(history.last()).toContainText('已修复')
    await expect(history.last()).toContainText('已验证')
    await expect(history.last()).toContainText('测试工程师')
  })

  test('③ 深链不存在 id：NotFoundState 出现且可返回列表', async ({ page }) => {
    await login(page, QA)
    await page.goto('/defects/999999')

    const notFound = page.getByRole('alert').filter({ hasText: '找不到该缺陷' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该缺陷可能已被删除，或链接不正确。')

    await notFound.getByRole('link', { name: '返回缺陷列表' }).click()
    await expect(page).toHaveURL(/\/defects$/)
  })

  test('④ PM（无 defect:write）：新建按钮禁用 + API 403 PERM_DENIED', async ({ page }) => {
    await login(page, PM)
    await page.goto('/defects')

    // product 组无 defect:write（S9 seed：testing/development/admin）→ btn-disabled + denied tooltip.
    // daisyUI btn-disabled sets pointer-events:none, so the button is unclickable at the CSS level
    // (the openCreate guard is defense-in-depth on top).
    const btn = page.getByRole('button', { name: '新建缺陷' })
    await expect(btn).toHaveClass(/btn-disabled/)
    await expect(btn).toHaveAttribute('title', /管理缺陷/)
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // Server side matches the affordance: direct POST is rejected with PERM_DENIED
    const h = await authHeaders(page)
    const res = await page.request.post('/api/defects', {
      headers: h,
      data: { title: '越权尝试', severity: 'minor' },
    })
    expect(res.status()).toBe(403)
    expect((await res.json()).code).toBe('PERM_DENIED')
  })

  test('⑤ sidebar 研发流程组含「缺陷管理」并可跳转', async ({ page }) => {
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })
    const link = nav.getByRole('link', { name: '缺陷管理' })
    await expect(link).toBeVisible()
    await expect(link).toHaveAttribute('href', '/defects')
    await link.click()
    await expect(page).toHaveURL(/\/defects$/)
    // Layout header title derives from the nav item (menu.defects)
    await expect(page.locator('header span.font-semibold')).toHaveText('缺陷管理')
  })
})
