// 缺陷管理 e2e（sidebar IA spec §11）八例：
// ① UI 创建 → 列表行出现且严重度/状态 badge 文案+配色正确；
// ② 完整流转 open→in_progress→fixed→verified：逐态按钮组 + 状态历史逐条追加；
// ③ 深链不存在 id → NotFoundState；
// ④ 无 defect:write（product 组）：新建按钮 btn-disabled 且 API 403 data-code=PERM_DENIED；
// ⑤ sidebar 研发流程组含「缺陷管理」菜单并可跳转；
// ⑥ feature 必选客户端校验（创建对话框）：留空占位提交 → 行内错误且不发请求（feature 删除级联后的 §14.5 UI 面）；
// ⑦ 编辑对话框：预置已关联 feature、必选校验（清空标题）拦截不发 PUT、修正后 PUT 恰好一次保存成功；
// ⑧ wont_fix 终态：非 admin 无「打回重开」入口（服务端镜像 403）；is_admin 打开重开并回 open。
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
    // 冷开嵌套路由采纳的 project 随行携带
    await expect(page).toHaveURL(/\/defects\?project=P\d+$/)
  })

  test('④ PM（无 defect:write）：新建按钮禁用 + API 403 PERM_DENIED', async ({ page }) => {
    await login(page, PM)
    await page.goto('/defects')

    // product 组无 defect:write（S9 seed：testing/development/admin）→ denied 按钮范式
    // （禁用三语义归位）：aria-disabled + btn-disabled 视觉 + denied tooltip，激活时
    // toast 解释且不发请求（点击语义由 rbac.spec 的 aria-disabled 用例覆盖）。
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

    // 校验失败不得发出任何写请求（T2 fix-round：feature_id>0 的客户端面）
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

    // 字段级错误：role=alert 行内提示 + select-error 样式（useForm min:1 规则）
    await expect(box.locator('#err-d-feature')).toBeVisible()
    await expect(box.locator('#err-d-feature')).toHaveText('请选择关联业务需求')
    await expect(box.locator('select').nth(1)).toHaveClass(/select-error/)
    await expect(box.locator('select').nth(1)).toHaveAttribute('aria-invalid', 'true')
    // 模态留在原位可修正，且未发出任何创建请求（① 已覆盖选好后的成功路径）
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
    // 预置断言：标题回填；feature select 停在已关联功能（占位为禁用 option，用户无法清空——
    // 清空回占位的路径仅遗留孤儿（feature_id=0），API 已拒造，故必选拦截在 ⑥ 用可达路径覆盖）
    await expect(box.locator('input').first()).toHaveValue('编辑校验用缺陷')
    const featureSel = box.locator('select').nth(1)
    await expect(featureSel).toHaveValue(String(feats[0].id))

    // 清空标题（必选）提交 → 行内错误 + 不发 PUT（与 feature 同一 useForm 规则管线）
    await box.locator('input').first().fill('')
    await box.getByRole('button', { name: '保存', exact: true }).click()
    await expect(box.locator('#err-dd-title')).toBeVisible()
    await expect(box.locator('#err-dd-title')).toHaveText('请输入标题')
    expect(puts).toEqual([])

    // 回填保存 → 校验通过，PUT 恰好一次、保存 toast、模态关闭、详情标题更新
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

    // open 态即有「不予修复」ghost 动作（非终态均可关闭）
    await page.getByRole('button', { name: '不予修复' }).click()
    const history = page.locator('ul.text-sm li')
    const headerBadges = page.locator('.card').first().locator('.badge')
    await expect(headerBadges.filter({ hasText: '不予修复' })).toBeVisible()
    await expect(history).toHaveCount(1)

    // wont_fix 终态：按钮组为空——重开入口仅 is_admin 镜像显示（§11），QA 不可见
    await expect(page.getByRole('button', { name: '打回重开' })).toHaveCount(0)
    // 服务端镜像同一决策：直连 transition 依旧 403 PERM_DENIED（与 ④ 同款防呆）
    const res = await page.request.post(`/api/defects/${created.id}/transition`, { headers: h, data: { to: 'open' } })
    expect(res.status()).toBe(403)
    expect((await res.json()).code).toBe('PERM_DENIED')

    // 系统管理员（is_admin，首启创建）：重开按钮出现 → 点击回 open、历史追加
    await login(page, ADMIN)
    await page.goto(await defectUrlOf(page, h, created.id))
    await page.getByRole('button', { name: '打回重开' }).click()
    await expect(headerBadges.filter({ hasText: '待处理' })).toBeVisible()
    await expect(history).toHaveCount(2)
    await expect(history.last()).toContainText('不予修复')
    await expect(history.last()).toContainText('待处理')
    await expect(history.last()).toContainText('系统管理员')
    // 回到 open 后常规按钮组恢复（开始处理可见，流转闭环）
    await expect(page.getByRole('button', { name: '开始处理' })).toBeVisible()
  })
})
