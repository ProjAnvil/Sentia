// RBAC v2 (spec 2026-11-11-rbac-menus-project-scope + sidebar IA section 3/D4): menus show/hide by role,
// the development group gets 403 for PRD/case read-only; the non-member project list converges to empty.
// since S1 the projects/repos/databases menus have required_action=material:write (scope=global):
// visible only to admin/project_admin groups; owner/maintainer project overlay no longer allows it (D4 narrowing, global judgment ignores overlay).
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
    // read-only visibility ruling (2026-11-19): the three material menus are gated by feature:read, so dev sees them (page write gate is still material:write)
    for (const k of ['projects', 'repos', 'databases']) expect(keys).toContain(k)
    // deep-link fallback: LLM settings is not visible, so redirect to the first visible section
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
    // read-only visibility ruling (2026-11-19): pm sees the three material menus via feature:read (page write gate is still material:write)
    for (const k of ['projects', 'repos', 'databases']) expect(keys).toContain(k)
  })

  test('project_admin：物料三菜单可见（material:write 唯一非 admin 持有组）', async ({ page }) => {
    await login(page, PADMIN)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then(unwrap)
    const keys = menus.map((m: any) => m.key)
    for (const k of ['projects', 'repos', 'databases']) expect(keys).toContain(k)
    // project_admin has no feature:read -> development flow / design management menus are hidden (material-domain-only role)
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

  // kb:write (kb-management spec section 5, 2026-11-13): knowledge-base management permission code; the global matrix has only admin=true,
  // development narrowed to read-only (owner/maintainer project overlay is a backend requireProject semantic, not part of the global matrix).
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

  // three disable semantics restored (UIUX pattern debt C+D, docs/specs/2026-11-15-rbac-denied-expression-matrix.md):
  // permission denial is not state disabling. QA2 (testing group, plain member: no material:write/kb:add, no repos menu row) deep-link
  // on /materials/repos write buttons must be aria-disabled (WAI-ARIA: focusable and activatable, author explains the reason) +
  // keep the btn-disabled visual; pointer and keyboard Enter activation both give an rbacDeniedText warning toast and send no write request.
  // previously only a greyed class + silent handler return: zero touch feedback, no keyboard Enter response.
  test('plain member：/materials/repos 写按钮 aria-disabled，指针/键盘激活均 toast 警告且零写请求', async ({ page }) => {
    await login(page, QA2)

    // write request fence: record every mutating request from the page during the test (expect zero; GET reads are unrestricted)
    const writes: string[] = []
    page.on('request', (r) => {
      if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(r.method())) writes.push(`${r.method()} ${r.url()}`)
    })

    await page.goto('/materials/repos')
    const add = page.getByRole('button', { name: '接入代码库' }).first()
    await expect(add).toBeVisible()

    // semantic assertion: aria-disabled=true (WAI-ARIA: focusable and activatable), btn-disabled visual retained.
    // Note: Playwright toBeDisabled treats aria-disabled=true as disabled too, so do not use it.
    await expect(add).toHaveAttribute('aria-disabled', 'true')
    await expect(add).toHaveClass(/btn-disabled/)

    // pointer activation: warning toast (rbacDeniedText zh copy contains the permission word), the create dialog does not open.
    // force: Playwright treats aria-disabled=true as not enabled (actionability gate),
    // WAI-ARIA requires the button to stay activatable in that pattern; the toast proves both hit-test and handler ran.
    await add.click({ force: true })
    await expectToast(page, /权限/)
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // close that toast to clear the keyboard path (avoid dedup merging hiding it; the page may also show a scan adopt hint,
    // limit to the one with the permission copy; .toast-item avoids the page-level read-only banner role=alert)
    await page.locator('.toast-item').filter({ hasText: /权限/ }).getByRole('button', { name: '关闭' }).click()
    await expect(page.locator('.toast-item').filter({ hasText: /权限/ })).toHaveCount(0)

    // keyboard path: aria-disabled stays focusable; after Tab reaches it, Enter explains instead of staying silent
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

  // three disable semantics / FeatureDetail family (batch3 final review I-1+I-2, debt carried over by ee328e8 split):
  // after the split (E1-E4) the old pattern (btn-disabled class + silent handler return) remained in 7 new files,
  // and the release record archive button has no permission expression at all. Role choice (see D matrix + A7 read-side middleware): gate:confirm is in
  // in the global matrix it is held by every role with readable feature, and the only role without the row, project_admin, is blocked by "every GET needs
  // feature:read" blocks at the page level, so ADMIN temporarily flips the testing group gate:confirm row to false,
  // QA satisfies both canWrite=false (prd:write=false, FD double check) and canConfirm=false, while the page is readable.
  // pick 3 representative points to pin aria-disabled semantics: header state advance (canWrite), workflow gate approval
  // (canConfirm), release record archive (I-2: backend POST /releases/:id/archive uses permission code gate:confirm
  // -> aligns with ctx.canConfirm, not canWrite).
  test('qa：功能详情家族写按钮 aria-disabled（推进/gate 审批/发布单归档），激活 toast 且零写请求', async ({ page }) => {
    test.setTimeout(180_000)
    let adminH: Record<string, string> | undefined
    let fid: number | undefined
    let matrixFlipped = false
    let passed = false

    // ---- Fixture setup (ADMIN API): dedicated feature, workflow advanced to B8 to leave one pending gate (gate button)
    // and one draft release record (the archive button renders only on draft rows). Without an LLM the engine degrades by rules (D6), ConfirmGate
    // synchronously resume; approving gate by gate is deterministic; admin passes straight through gateRoleAllowed is_admin.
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
      // Matrix flip (matrix:write=admin): testing.gate:confirm=false; restore with the same admin header in finally
      matrixFlipped = true
      await setMatrixPermission(page, headers, 'testing', 'gate:confirm', false)

      // ---- Assertion surface (QA deep-links into the detail page; the write fence records every mutating request during the run)
      await login(page, QA)
      const writes: string[] = []
      page.on('request', (r) => {
        if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(r.method())) writes.push(`${r.method()} ${r.url()}`)
      })
      // Close permission toasts between checks (FeedbackHost merges identical text; close before activating each point)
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
      // aria-disabled stays focusable: Enter activates a reason toast (rbacDeniedText contains the permission code name), not silent
      await approve.focus()
      await page.keyboard.press('Enter')
      await expectToast(page, /需要「审批 gate」权限/)
      await closeDeniedToasts()

      // Spot 2 precondition: open the feature page (human-key cutover: nested key route)
      const hQa = await authHeaders(page)
      // An accepted feature cannot be manually advanced into production.
      const features = await page.request.get('/api/features', { headers: hQa }).then(unwrap)
      const draft = features.find((f: { state: string }) => f.state === 'draft')
      await page.goto(await featureUrlOf(page, hQa, draft.id))

      // Point 2: header state advance (FeatureHeaderCard, canWrite=false). Select a target first to lift the state disable
      // (native :disabled is a state semantic; permission denial must not mix in), then assert the pure permission-layer expression
      // (count() does not auto-wait — with spot 1 moved to /workflows the page render needs an explicit wait)
      const advanceSel = page.locator('select.select-sm.w-44')
      await expect(advanceSel).toBeVisible()
      expect(await advanceSel.locator('option').count()).toBeGreaterThan(1)
      await advanceSel.selectOption({ index: 1 })
      const advance = page.getByRole('button', { name: /推进到「/ })
      await expect(advance).toHaveAttribute('aria-disabled', 'true')
      await expect(advance).toHaveClass(/btn-disabled/)
      await advance.focus()
      await page.keyboard.press('Enter')
      await expectToast(page, /需要「编辑业务需求与流程」权限/)
      await expect(page.locator('dialog.modal[open]')).toHaveCount(0) // 危险确认弹窗不得打开
      await closeDeniedToasts()

      // Point 3: release record archive (ReleasesTab, I-2: backend gate=gate:confirm). The danger confirm dialog is part of the archive
      // Single precondition: a rejected user should not even open the dialog (previously a read-only user reached POST -> 403)
      await page.goto(await featureUrlOf(page, hQa, Number(fid)))
      await page.getByRole('tab', { name: '发布单' }).click()
      const archive = page.getByRole('button', { name: '归档', exact: true })
      await expect(archive).toBeVisible()
      await expect(archive).toHaveAttribute('aria-disabled', 'true')
      await expect(archive).toHaveClass(/btn-disabled/)
      await archive.focus()
      await page.keyboard.press('Enter')
      await expectToast(page, /需要「审批 gate」权限/)
      await expect(page.locator('dialog.modal[open]')).toHaveCount(0)
      // Also pin the same family: release record edit (canWrite) uses aria-disabled too (limited to the region with the archive
      // draft inline; the requirement item table also has an edit button with the same name, so avoid strict-mode conflicts)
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
