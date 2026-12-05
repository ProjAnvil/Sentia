// RBAC v2（规格 2026-11-11-rbac-menus-project-scope + sidebar IA §3/D4）：菜单按角色显隐、
// 开发组 PRD/用例只读 403、非成员项目列表收敛为空。
// S1 起 projects/repos/databases 三菜单 required_action=material:write（scope=global）：
// 仅 admin/project_admin 组可见——owner/maintainer 项目叠加不再放行（D4 收窄，全局判定不吃叠加）。
import { test, expect } from '@playwright/test'
import { login, PM, DEV, ARCH, PADMIN, ADMIN, QA, QA2, authHeaders, expectToast, unwrap, featureUrlOf } from './helpers'
import { approveGatesUntil, deleteFeatureWithRetry, setMatrixPermission } from './support/api'

// A poll asserting `writes.length === 0` resolves on its first sample, so it
// cannot observe a mutating request that fires after a denied interaction.
// Watch for a real window instead, checking throughout that nothing slipped in.
const ZERO_WRITE_WINDOW_MS = 1_000

async function expectNoWrites(writes: string[], message: string): Promise<void> {
  const deadline = Date.now() + ZERO_WRITE_WINDOW_MS
  while (Date.now() < deadline) {
    expect(writes, message).toEqual([])
    await new Promise<void>((resolve) => setTimeout(resolve, 50))
  }
  expect(writes, message).toEqual([])
}

test.describe('RBAC v2', () => {
  test('dev：PRD 上传与用例编辑 403（prd:write/testcase:write=false）', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    expect(feats.length).toBeGreaterThan(0)
    const fid = feats[0].id
    const prd = await page.request.post(`/api/features/${fid}/prd`, { headers: h, data: { url: 'https://example.com/x.md' } })
    expect(prd.status()).toBe(403)
    const tc = await page.request.put('/api/test-cases/1', { headers: h, data: { title: 'x' } })
    expect(tc.status()).toBe(403)
  })

  test('dev：不见系统级设置页，项目实体页在、物料三菜单只读可见', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then(unwrap)
    const keys = menus.map((m: any) => m.key)
    for (const k of ['llm', 'plugins', 'org', 'audit']) expect(keys).not.toContain(k)
    for (const k of ['features', 'templates']) expect(keys).toContain(k)
    // 只读可见裁决（2026-11-19）：物料三菜单挂 feature:read——dev 可见（页面写门槛仍 material:write）
    for (const k of ['projects', 'repos', 'databases']) expect(keys).toContain(k)
    // 深链兜底：大模型设置不可见 → 重定向到第一个可见分区
    await page.goto('/settings/integrations')
    await page.waitForURL((url) => !url.pathname.includes('/settings/integrations'), { timeout: 10_000 })
    expect(page.url()).not.toContain('/settings/integrations')
  })

  test('pm：业务区在、系统级设置不在、物料三菜单只读可见', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then(unwrap)
    const keys = menus.map((m: any) => m.key)
    expect(keys).not.toContain('llm')
    expect(keys).not.toContain('plugins')
    expect(keys).toContain('features')
    // 只读可见裁决（2026-11-19）：pm 经 feature:read 见物料三菜单（页面写门槛仍 material:write）
    for (const k of ['projects', 'repos', 'databases']) expect(keys).toContain(k)
  })

  test('project_admin：物料三菜单可见（material:write 唯一非 admin 持有组）', async ({ page }) => {
    await login(page, PADMIN)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then(unwrap)
    const keys = menus.map((m: any) => m.key)
    for (const k of ['projects', 'repos', 'databases']) expect(keys).toContain(k)
    // project_admin 无 feature:read → 研发流程/设计管理菜单均不可见（物料域专属角色）
    for (const k of ['features', 'sprints', 'apis']) expect(keys).not.toContain(k)
  })

  test('arch：非成员项目列表收敛为空、菜单含审计不含大模型', async ({ page }) => {
    await login(page, ARCH)
    const h = await authHeaders(page)
    const other = await page.request.get('/api/features?project_id=99999', { headers: h }).then(unwrap)
    expect(other).toEqual([])
    const mine = await page.request.get('/api/features', { headers: h }).then(unwrap)
    expect(mine.length).toBeGreaterThan(0)
    const menus = await page.request.get('/api/menus', { headers: h }).then(unwrap)
    const keys = menus.map((m: any) => m.key)
    expect(keys).toContain('audit') // 架构全局 audit:read
    expect(keys).toContain('repos') // 只读可见（2026-11-19 裁决）：arch 经 feature:read 见物料菜单
    expect(keys).not.toContain('llm')
  })

  test('项目切换器在侧栏顶部可切换', async ({ page }) => {
    await login(page, PM)
    await page.goto('/')
    const aside = page.locator('aside')
    const switcher = aside.locator('[role="button"][aria-label="全局项目范围"]')
    await expect(switcher).toBeVisible()
    await switcher.click()
    await page.locator('aside .dropdown ul').getByText('Jiade 银行微缩系统').click()
    await expect(page).toHaveURL(/project=/)
  })

  // kb:write（kb-management spec §5，2026-11-13）：知识库管理权限码——全局矩阵仅 admin=true，
  // development 收窄为只读（owner/maintainer 项目叠加是后端 requireProject 语义，不进全局矩阵）。
  test('kb:write 矩阵行 dev=false admin=true；角色权限页显示「管理知识库」且不暴露动作码', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)
    const matrix = await page.request.get('/api/matrix', { headers: h }).then(unwrap)
    const row = (role: string) => matrix.find((m: any) => m.role === role && m.action === 'kb:write')
    expect(row('development')?.allowed).toBe(false)
    expect(row('admin')?.allowed).toBe(true)

    // Product-facing permission name is visible on the role permissions page; raw codes stay API-only.
    await login(page, ADMIN)
    await page.goto('/settings/permissions')
    await page.getByRole('tab', { name: '角色权限' }).click()
    const kbRow = page.locator('[data-testid="permission-row"]', { hasText: '管理知识库' })
    await expect(kbRow).toBeVisible()
    await expect(page.getByRole('tabpanel')).not.toContainText('kb:write')
  })

  // 禁用三语义归位（UIUX 模式债 C+D，docs/specs/2026-11-15-rbac-denied-expression-matrix.md）：
  // 权限拒绝 ≠ 状态禁用。QA2（testing 组、普通成员：无 material:write/kb:add，无 repos 菜单行）深链
  // /materials/repos 时写按钮必须 aria-disabled（WAI-ARIA：可聚焦可激活，作者解释原因）+
  // 保留 btn-disabled 视觉；指针与键盘 Enter 激活都给 rbacDeniedText 警告 toast，且不发写请求。
  // 此前只有 class 灰化 + handler 静默 return：触屏零反馈、键盘 Enter 无反应。
  test('plain member：/materials/repos 写按钮 aria-disabled，指针/键盘激活均 toast 警告且零写请求', async ({ page }) => {
    await login(page, QA2)

    // 写请求围栏：记录测试期间页面发出的全部 mutating 请求（期望为零——GET 只读不受限）
    const writes: string[] = []
    page.on('request', (r) => {
      if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(r.method())) writes.push(`${r.method()} ${r.url()}`)
    })

    await page.goto('/materials/repos')
    const add = page.getByRole('button', { name: '接入代码库' }).first()
    await expect(add).toBeVisible()

    // 语义断言：aria-disabled=true（WAI-ARIA：可聚焦可激活），btn-disabled 视觉保留。
    // 注：Playwright 的 toBeDisabled 会把 aria-disabled=true 也判为 disabled，故不使用它。
    await expect(add).toHaveAttribute('aria-disabled', 'true')
    await expect(add).toHaveClass(/btn-disabled/)

    // 指针激活：警告 toast（rbacDeniedText zh 文案含「权限」），新建弹窗不打开。
    // force：Playwright 把 aria-disabled=true 一律判为 not enabled（actionability 门禁），
    // 而 WAI-ARIA 该模式要求按钮保持可激活——toast 出现即证明 hit-test 与 handler 都走通。
    await add.click({ force: true })
    await expectToast(page, /权限/)
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // 关闭该 toast，为键盘路径清场（避免 dedup 合并掩盖；页面可能同时有扫描 adopt 提示，
    // 限定到「权限」文案的那一条；.toast-item 避开页面级只读横幅的 role=alert）
    await page.locator('.toast-item').filter({ hasText: /权限/ }).getByRole('button', { name: '关闭' }).click()
    await expect(page.locator('.toast-item').filter({ hasText: /权限/ })).toHaveCount(0)

    // 键盘路径：aria-disabled 保持可聚焦，Tab 到位后 Enter 同样解释而非静默
    for (let i = 0; i < 30 && !(await add.evaluate((el) => el === document.activeElement)); i++) {
      await page.keyboard.press('Tab')
    }
    await expect(add).toBeFocused()
    await page.keyboard.press('Enter')
    await expectToast(page, /权限/)

    // Zero-write window: a denied interaction must never reach the API, even
    // after deferred UI work has had a chance to run.
    await expectNoWrites(writes, 'denied interaction should issue no mutating requests')
  })

  // 禁用三语义 · FeatureDetail 家族（batch3 终审 I-1+I-2，ee328e8 随拆分迁移的欠账）：
  // 拆分（E1-E4）后旧模式（btn-disabled class + handler 静默 return）残留在 7 个新文件里，
  // 且发布单归档按钮完全无权限表达。角色选型（对照 D 矩阵 + A7 读侧中间件）：gate:confirm 在
  // 全局矩阵里被每个可读 feature 的角色持有，唯一无此行的 project_admin 又被「每个 GET 需
  // feature:read」挡在页面外——故由 ADMIN 临时把 testing 组的 gate:confirm 行翻为 false，
  // QA 即同时满足 canWrite=false（prd:write=false，FD 双检）与 canConfirm=false 且页面可读。
  // 抽 3 个代表点位钉住 aria-disabled 语义：header 状态推进（canWrite）、工作流 gate 审批
  // （canConfirm）、发布单归档（I-2：后端 POST /releases/:id/archive 的权限码是 gate:confirm
  // → 对齐 ctx.canConfirm，不是 canWrite）。
  test('qa：功能详情家族写按钮 aria-disabled（推进/gate 审批/发布单归档），激活 toast 且零写请求', async ({ page }) => {
    test.setTimeout(180_000)
    let adminH: Record<string, string> | undefined
    let fid: number | undefined
    let matrixFlipped = false
    let passed = false

    // ---- 造数（ADMIN API）：专用 feature，工作流推进到 B8——留下一个等待中的 gate（gate 按钮）
    // 和一条 draft 发布单（归档按钮只在 draft 行渲染）。无 LLM 时引擎按规则降级（D6），ConfirmGate
    // 同步 Resume，逐 gate 审批是确定性的；admin 走 gateRoleAllowed 的 is_admin 直通。
    await login(page, ADMIN)
    const headers: Record<string, string> = await authHeaders(page)
    adminH = headers
    try {
      const projects = await page.request.get('/api/projects', { headers }).then(unwrap)
      const jiade = projects.find((p: any) => p.name === 'Jiade 银行微缩系统')
      const created = await page.request
        .post('/api/features', {
          headers,
          data: { title: 'fd-denied-expression-e2e', description: 'rbac e2e：FD 家族禁用三语义断言专用', project_id: jiade?.id ?? 0 },
        })
        .then(unwrap)
      fid = Number(created.id)
      expect(Number.isFinite(fid), 'created feature should have a numeric id').toBeTruthy()
      const runResult: { run_id?: number } = await page.request
        .post(`/api/features/${String(fid)}/runs`, { headers, data: {} })
        .then(unwrap)
      const runId = Number(runResult.run_id)
      expect(Number.isFinite(runId), 'created run should have a numeric id').toBeTruthy()
      // Node-state polling replaces a fixed-count GET/approve loop. An approve
      // timeout is accepted only when the gate status proves advancement.
      await approveGatesUntil(page, headers, runId, 'B8', 'rbac e2e')
      const rels: any[] = await page.request
        .get('/api/releases', { headers, params: { feature_id: String(fid) } })
        .then(unwrap)
      expect(rels.some((r) => r.status === 'draft')).toBe(true)
      // 矩阵翻转（matrix:write=admin）：testing.gate:confirm=false —— finally 里用同一 admin 头恢复
      matrixFlipped = true
      await setMatrixPermission(page, headers, 'testing', 'gate:confirm', false)

      // ---- 断言面（QA 深链进详情页；写请求围栏记录期间的一切 mutating 请求）
      await login(page, QA)
      const writes: string[] = []
      page.on('request', (r) => {
        if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(r.method())) writes.push(`${r.method()} ${r.url()}`)
      })
      // 关闭「权限」类 toast 清场（FeedbackHost 对同文案去重合并，逐点位激活间需关闭）
      async function closeDeniedToasts() {
        const denied = page.locator('[role="status"]').filter({ hasText: /权限/ })
        for (let i = 0; i < await denied.count(); i++) {
          await denied.nth(i).getByRole('button', { name: '关闭' }).click()
        }
        await expect(denied).toHaveCount(0)
      }

      // Spot 1: workflow gate approval (the expanded row's action row on /workflows, canConfirm=false)
      // — aria-disabled + btn-disabled. Since the 2026-11-18 ruling gate actions live only on
      // /workflows; the dedicated run's B8 gate is waiting.
      await page.goto('/workflows')
      const qaRunRow = page.locator('[data-testid="wf-run-row"]', { hasText: 'fd-denied-expression-e2e' })
      await expect(qaRunRow).toBeVisible()
      await qaRunRow.locator('[data-testid^="wf-toggle-"]').click()
      const gateActions = qaRunRow.locator('[data-testid="wf-stage-actions"]')
      const approve = gateActions.getByRole('button', { name: '通过', exact: true })
      const reject = gateActions.getByRole('button', { name: '驳回', exact: true })
      await expect(approve).toBeVisible()
      await expect(approve).toHaveAttribute('aria-disabled', 'true')
      await expect(approve).toHaveClass(/btn-disabled/)
      await expect(reject).toHaveAttribute('aria-disabled', 'true')
      // aria-disabled 保持可聚焦：Enter 激活得到原因 toast（rbacDeniedText 含权限码名），非静默
      await approve.focus()
      await page.keyboard.press('Enter')
      await expectToast(page, /需要「审批 gate」权限/)
      await closeDeniedToasts()

      // Spot 2 precondition: open the feature page (human-key cutover: nested key route)
      const hQa = await authHeaders(page)
      await page.goto(await featureUrlOf(page, hQa, Number(fid)))

      // 点位 2：header 状态推进（FeatureHeaderCard，canWrite=false）。先选目标解除状态禁用
      // （native :disabled 是状态语义，权限拒绝不得混入），再断言纯权限层表达
      // (count() does not auto-wait — with spot 1 moved to /workflows the page render needs an explicit wait)
      const advanceSel = page.locator('select.select-sm.w-44')
      await expect(advanceSel).toBeVisible()
      const optionCount = await advanceSel.locator('option').count()
      test.skip(optionCount <= 1, 'feature status is already terminal; no advance target available')
      await advanceSel.selectOption({ index: 1 })
      const advance = page.getByRole('button', { name: /推进到「/ })
      await expect(advance).toHaveAttribute('aria-disabled', 'true')
      await expect(advance).toHaveClass(/btn-disabled/)
      await advance.focus()
      await page.keyboard.press('Enter')
      await expectToast(page, /需要「编辑业务需求与流程」权限/)
      await expect(page.locator('dialog.modal[open]')).toHaveCount(0) // 危险确认弹窗不得打开
      await closeDeniedToasts()

      // 点位 3：发布单归档（ReleasesTab，I-2：后端 gate=gate:confirm）。危险确认弹窗是归档的
      // 唯一前置——被拒用户连弹窗都不应打开（此前只读用户点开会一路走到 POST → 403）
      await page.getByRole('tab', { name: '发布单' }).click()
      const archive = page.getByRole('button', { name: '归档', exact: true })
      await expect(archive).toBeVisible()
      await expect(archive).toHaveAttribute('aria-disabled', 'true')
      await expect(archive).toHaveClass(/btn-disabled/)
      await archive.focus()
      await page.keyboard.press('Enter')
      await expectToast(page, /需要「审批 gate」权限/)
      await expect(page.locator('dialog.modal[open]')).toHaveCount(0)
      // 同族顺带钉住：发布单编辑（canWrite）也是 aria-disabled 表达（限定在含归档按钮的
      // draft 行内——需求条目表里还有同名「编辑」按钮，避免 strict mode 冲突）
      const draftRow = page.locator('div.mb-3').filter({ has: page.getByRole('button', { name: '归档', exact: true }) })
      await expect(draftRow.getByRole('button', { name: '编辑', exact: true })).toHaveAttribute('aria-disabled', 'true')

      // Zero-write window: the denied buttons must never reach the API, even
      // after deferred UI work has had a chance to run.
      await expectNoWrites(writes, 'denied interactions should issue no mutating requests')
      passed = true
    } finally {
      // Cleanup shared backend state with the same admin headers. Both steps are
      // idempotent and verified; attempt both even if one of them fails.
      const cleanupErrors: unknown[] = []
      if (matrixFlipped && adminH) {
        try {
          await setMatrixPermission(page, adminH, 'testing', 'gate:confirm', true)
        } catch (error) {
          cleanupErrors.push(error)
        }
      }
      if (fid !== undefined && adminH) {
        try {
          await deleteFeatureWithRetry(page, adminH, fid)
        } catch (error) {
          cleanupErrors.push(error)
        }
      }
      for (const error of cleanupErrors) console.warn(`RBAC cleanup error: ${String(error)}`)
      if (passed && cleanupErrors.length > 0) throw cleanupErrors[0]
    }
  })
})
