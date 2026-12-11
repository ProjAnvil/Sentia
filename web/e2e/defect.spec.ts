// defect management e2e (sidebar IA spec section 11), eight cases:
// 1 UI create -> list row appears with correct severity/status badge copy and color;
// 2 full flow open->in_progress->fixed->verified: button group per state + status history appended one by one;
// 3 deep link with nonexistent id -> NotFoundState;
// 4 no defect:write (product group): the create button is btn-disabled and API 403 data-code=PERM_DENIED;
// 5 the sidebar development flow group contains the defect management menu and can navigate;
// 6 feature required client validation (create dialog): submit with placeholder empty -> inline error and no request (UI surface of section 14.5 after feature delete cascade);
// 7 edit dialog: prefilled linked feature, required validation (clear title) blocks without PUT, after correction PUT exactly once and saves;
// 8 wont_fix terminal state: non-admin has no reject-and-reopen entry (server mirror 403); is_admin opens reopen and returns to open.
import { test, expect } from '@playwright/test'
import { login, PM, QA, ADMIN, authHeaders, expectToast, unwrap, defectUrlOf } from './helpers'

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
    // Severity badge: text "major" + badge-warning (spec section 11 color map)
    const severity = row.locator('.badge').filter({ hasText: '严重' })
    await expect(severity).toBeVisible()
    await expect(severity).toHaveClass(/badge-warning/)
    // Status badge: text "open" + ghost styling (server sets open on create)
    const status = row.locator('.badge').filter({ hasText: '待处理' })
    await expect(status).toBeVisible()
    await expect(status).not.toHaveClass(/badge-(info|warning|error|success|neutral)/)
  })

  test('② 完整流转：逐态按钮组 + 状态历史追加', async ({ page }) => {
    await login(page, QA)
    const h = await authHeaders(page)
    // API setup (UI create covered by ①): link the demo feature so the defect rides the project scope
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    expect(feats.length).toBeGreaterThan(0)
    const created = await page.request
      .post('/api/defects', { headers: h, data: { title: '支付回调签名校验偶发失败', severity: 'blocker', feature_id: feats[0].id } })
      .then(unwrap)
    expect(created.id).toBeTruthy()
    await page.goto(await defectUrlOf(page, h, created.id))
    await expect(page.getByRole('heading', { name: /支付回调签名校验偶发失败/ })).toBeVisible()

    const history = page.locator('ul.text-sm li')
    // Header card is the first .card; scoping keeps the status badge distinct from history badges
    const headerBadges = page.locator('.card').first().locator('.badge')

    // open: [Start work] only (plus the wont-fix ghost action)
    await expect(headerBadges.filter({ hasText: '待处理' })).toBeVisible()
    await expect(page.getByRole('button', { name: '开始处理' })).toBeVisible()
    await expect(page.getByRole('button', { name: '标记修复' })).toHaveCount(0)

    // open → in_progress
    await page.getByRole('button', { name: '开始处理' }).click()
    await expect(headerBadges.filter({ hasText: '处理中' })).toBeVisible()
    await expect(page.getByRole('button', { name: '标记修复' })).toBeVisible()
    await expect(page.getByRole('button', { name: '开始处理' })).toHaveCount(0)
    await expect(history).toHaveCount(1)
    await expect(history.first()).toContainText('吴倩文')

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
    await expect(history.last()).toContainText('吴倩文')
  })

  test('③ 深链不存在 id：NotFoundState 出现且可返回列表', async ({ page }) => {
    await login(page, QA)
    await page.goto('/projects/P0001/defects/DF999999')

    const notFound = page.getByRole('alert').filter({ hasText: '找不到该缺陷' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该缺陷可能已被删除，或链接不正确。')

    await notFound.getByRole('link', { name: '返回缺陷列表' }).click()
    // the project adopted on cold open of a nested route is carried along
    await expect(page).toHaveURL(/\/defects\?project=P\d+$/)
  })

  test('④ PM（无 defect:write）：新建按钮禁用 + API 403 PERM_DENIED', async ({ page }) => {
    await login(page, PM)
    await page.goto('/defects')

    // the product group has no defect:write (S9 seed: testing/development/admin) -> denied button pattern
    // (three disable semantics restored): aria-disabled + btn-disabled visual + denied tooltip; on activation
    // the toast explains and sends no request (click semantics are covered by the aria-disabled case in rbac.spec).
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

  test('⑥ feature 必选（创建）：占位留空提交 → 行内错误且不发请求', async ({ page }) => {
    await login(page, QA)
    await page.goto('/defects')

    // validation failure must not send any write request (T2 fix-round: the client surface of feature_id>0)
    const mutations: string[] = []
    page.on('request', (r) => {
      if (r.method() !== 'GET' && r.url().includes('/api/')) mutations.push(`${r.method()} ${r.url()}`)
    })

    await page.getByRole('button', { name: '新建缺陷' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await box.locator('input').first().fill('必选校验用缺陷')
    await box.locator('select').first().selectOption('major')
    // Feature select stays on the disabled placeholder (value=0) before submitting.
    await box.getByRole('button', { name: '创建', exact: true }).click()

    // field-level error: role=alert inline hint + select-error styling (useForm min:1 rule)
    await expect(box.locator('#err-d-feature')).toBeVisible()
    await expect(box.locator('#err-d-feature')).toHaveText('请选择关联业务需求')
    await expect(box.locator('select').nth(1)).toHaveClass(/select-error/)
    await expect(box.locator('select').nth(1)).toHaveAttribute('aria-invalid', 'true')
    // the modal stays for correction and no create request was sent (1 already covers the successful path after choosing)
    expect(mutations).toEqual([])
    await expect(page.locator('dialog[open]')).toBeVisible()
  })

  test('⑦ 编辑对话框：必选校验拦截不发 PUT；预置正确、修正后保存成功', async ({ page }) => {
    await login(page, QA)
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const created = await page.request
      .post('/api/defects', { headers: h, data: { title: '编辑校验用缺陷', severity: 'minor', feature_id: feats[0].id } })
      .then(unwrap)
    expect(created.id).toBeTruthy()

    const puts: string[] = []
    page.on('request', (r) => {
      if (r.method() === 'PUT' && r.url().includes(`/api/defects/${created.id}`)) puts.push(r.url())
    })

    await page.goto(await defectUrlOf(page, h, created.id))
    await page.getByRole('button', { name: '编辑' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toContainText('编辑缺陷')
    // preset assertion: title filled back; feature select stays on the linked feature (placeholder is a disabled option, users cannot clear it;
    // the clear-to-placeholder path only leaves orphans (feature_id=0); the API already refuses creation, so the required guard is covered by a reachable path in 6)
    await expect(box.locator('input').first()).toHaveValue('编辑校验用缺陷')
    const featureSel = box.locator('select').nth(1)
    await expect(featureSel).toHaveValue(String(feats[0].id))

    // clear the title (required) and submit -> inline error + no PUT (same useForm rule pipeline as feature)
    await box.locator('input').first().fill('')
    await box.getByRole('button', { name: '保存', exact: true }).click()
    await expect(box.locator('#err-dd-title')).toBeVisible()
    await expect(box.locator('#err-dd-title')).toHaveText('请输入标题')
    expect(puts).toEqual([])

    // fill back and save -> validation passes, PUT exactly once, save toast, modal closes, detail title updates
    await box.locator('input').first().fill('编辑校验用缺陷（已修正）')
    await box.getByRole('button', { name: '保存', exact: true }).click()
    await expectToast(page, '缺陷已保存')
    await expect(page.locator('dialog[open]')).toHaveCount(0)
    expect(puts.length).toBe(1)
    await expect(page.getByRole('heading', { name: /编辑校验用缺陷（已修正）/ })).toBeVisible()
  })

  test('⑧ wont_fix 终态：非 admin 无重开入口（API 403）；admin 打回重开回 open', async ({ page }) => {
    await login(page, QA)
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const created = await page.request
      .post('/api/defects', { headers: h, data: { title: '历史遗留不再修复', severity: 'minor', feature_id: feats[0].id } })
      .then(unwrap)
    await page.goto(await defectUrlOf(page, h, created.id))

    // the open state already has a wont-fix ghost action (any non-terminal state can be closed)
    await page.getByRole('button', { name: '不予修复' }).click()
    const history = page.locator('ul.text-sm li')
    const headerBadges = page.locator('.card').first().locator('.badge')
    await expect(headerBadges.filter({ hasText: '不予修复' })).toBeVisible()
    await expect(history).toHaveCount(1)

    // wont_fix terminal state: the button group is empty; the reopen entry is shown only by the is_admin mirror (section 11), so QA cannot see it
    await expect(page.getByRole('button', { name: '打回重开' })).toHaveCount(0)
    // the server mirrors the same decision: a direct transition still returns 403 PERM_DENIED (same guard rail as 4)
    const res = await page.request.post(`/api/defects/${created.id}/transition`, { headers: h, data: { to: 'open' } })
    expect(res.status()).toBe(403)
    expect((await res.json()).code).toBe('PERM_DENIED')

    // system administrator (is_admin, created on first boot): the reopen button appears -> click to return to open, history appended
    await login(page, ADMIN)
    await page.goto(await defectUrlOf(page, h, created.id))
    await page.getByRole('button', { name: '打回重开' }).click()
    await expect(headerBadges.filter({ hasText: '待处理' })).toBeVisible()
    await expect(history).toHaveCount(2)
    await expect(history.last()).toContainText('不予修复')
    await expect(history.last()).toContainText('待处理')
    await expect(history.last()).toContainText('系统管理员')
    // after returning to open, the normal button group is restored (start work visible, flow closed)
    await expect(page.getByRole('button', { name: '开始处理' })).toBeVisible()
  })
})
