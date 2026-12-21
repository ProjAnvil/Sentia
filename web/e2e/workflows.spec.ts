// Workflows page e2e: menu row visible and navigable (feature:read, every dev role; padmin has none),
// four-state list rendering (demo seeds a run waiting at the B1 gate), the waiting filter, and the
// row-click expanded detail (horizontal stage bar; 2026-11-18 ruling: no Bx codes, no group badges,
// no fork, no reject-target dropdown — gates are approve/reject(back one stage)/retry only, the
// workflow launch entry lives on this page), the my-group badge (QA in testing hits the B6 gate),
// and ADMIN assigning to QA → QA sees "assigned to me".
// the testing-gate scenario is built by ADMIN API cascade (feature + a real uploaded PRD document (multipart md, input to B1 parsing)
// + run + approve gate by gate up to B6 waiting), same technique as the fd-denied-expression case in rbac.spec; finally deletes the feature for cascade cleanup.
import { test, expect } from '@playwright/test'
import { login, QA, PADMIN, ADMIN, PM, authHeaders, expectToast, unwrap } from './helpers'
import { approveGatesUntil, deleteFeatureWithRetry } from './support/api'

// The Demo seed example run stops at the B1 gate (product group); data source for list rendering and the "not my group" negative assertion
const DEMO_FEATURE = '对公账户余额查询'

test.describe('工作流页面', () => {
  test('QA: menu row navigates; list renders the demo waiting run; filter narrows; padmin has no row', async ({ page }) => {
    await login(page, QA)
    // menu row (main.flow, feature:read -> visible to all development roles) clicks into /workflows
    await page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name: '工作流', exact: true }).click()
    await expect(page).toHaveURL(/\/workflows$/)

    // demo run: waiting at the B1 gate — row badges / initiator / current stage (title only, no Bx code, no group badge)
    const demoRow = page.locator('[data-testid="wf-run-row"]', { hasText: DEMO_FEATURE })
    await expect(demoRow).toBeVisible()
    await expect(demoRow).toContainText('等待审批')
    await expect(demoRow).toContainText('demo') // created_by
    await expect(demoRow).toContainText('需求分析') // current stage title
    await expect(demoRow).not.toContainText('B1 需求分析')
    await expect(demoRow.locator('.badge.badge-ghost')).not.toContainText(['产品', '测试', '架构', '运维'])
    // the B1 gate belongs to product; QA (testing) must not carry the my-group badge
    await expect(demoRow.locator('[data-testid="wf-my-group"]')).toHaveCount(0)

    // waiting filter: the demo run matches and every filtered row waits at a gate
    await page.locator('[data-testid="wf-filter"]').selectOption('waiting')
    const waitingRows = page.locator('[data-testid="wf-run-row"]')
    await expect(waitingRows.filter({ hasText: DEMO_FEATURE })).toBeVisible()
    for (let i = 0; i < (await waitingRows.count()); i++) {
      await expect(waitingRows.nth(i)).toContainText('等待审批')
    }

    // menu RBAC (review focus 4): padmin lacks feature:read → no workflows row in the registry
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then(unwrap)
    expect(menus.map((m: any) => m.key)).toContain('workflows')
    await login(page, PADMIN)
    const ph = await authHeaders(page)
    const padminMenus = await page.request.get('/api/menus', { headers: ph }).then(unwrap)
    expect(padminMenus.map((m: any) => m.key)).not.toContain('workflows')
  })

  test('row click expands: the stage bar (no codes) navigates + action row (approve/reject/pause); launch entry', async ({ page }) => {
    await login(page, PM)
    await page.goto('/workflows')
    const demoRow = page.locator('[data-testid="wf-run-row"]', { hasText: DEMO_FEATURE })

    // row-header click expands (no separate expand button)
    await demoRow.locator('[data-testid^="wf-toggle-"]').click()
    // stage bar: all eight stages render readable titles, no Bx code text
    for (const id of ['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7', 'B8']) {
      await expect(demoRow.locator(`[data-testid="wf-step-${id}"]`)).toBeVisible()
    }
    await expect(demoRow.locator('[data-testid="wf-step-B1"]')).not.toContainText('B1')
    // action row binds the current stage (B1 waiting): approve/reject/pause/assign + the
    // gate fork entry; no reject-target select (fork UI is the branch chooser now).
    const actions = demoRow.locator('[data-testid="wf-stage-actions"]')
    await expect(actions).toContainText('当前阶段：需求分析')
    await expect(actions.getByRole('button', { name: '通过', exact: true })).toBeVisible()
    await expect(actions.getByRole('button', { name: '驳回', exact: true })).toBeVisible()
    await expect(demoRow.locator('[data-testid="wf-fork-btn"]')).toBeVisible()
    await expect(demoRow.locator('select')).toHaveCount(0)
    // the content panel defaults to the current stage (B1)
    const panel = demoRow.locator('[data-testid="wf-stage-panel"]')
    await expect(panel).toContainText('需求分析')
    // B1 panel shape: product documents + AI key points; NO microservice attribution column
    await expect(panel).toContainText('产品文档')
    await expect(panel).toContainText('AI 要点提炼')
    await expect(panel).not.toContainText('归属微服务')
    // the workflow launch entry sits in the page header
    await expect(page.locator('[data-testid="wf-start-btn"]')).toBeVisible()
  })

  test('ADMIN assigns the testing gate to QA → QA sees my-group + assigned-to-me; B1 dot opens the read-only panel', async ({ page }) => {
    test.setTimeout(180_000)
    let adminH: Record<string, string> | undefined
    let fid: number | undefined
    let passed = false

    // ---- fixture (ADMIN API): a dedicated feature with a REAL uploaded PRD document (the
    // pipeline input of record — B1 parses the doc's markdown, not the description), whose
    // workflow is driven to the B6 (testing) gate
    const PRD_MD = '# 代发工资明细导出\n支持按月导出代发明细 CSV 文件\n大额代发（单笔 ≥ 100 万元）需运营复核？\n'
    await login(page, ADMIN)
    const headers: Record<string, string> = await authHeaders(page)
    adminH = headers
    try {
      const projects = await page.request.get('/api/projects', { headers }).then(unwrap)
      const jiade = projects.find((p: any) => p.name === 'Jiade 银行微缩系统')
      const created = await page.request
        .post('/api/features', {
          headers,
          data: { title: 'workflows-page-e2e', description: 'workflows 页面 e2e：上传文档走 B1 解析，run 推进到 B6 gate 断言指派', project_id: jiade?.id ?? 0 },
        })
        .then(unwrap)
      fid = Number(created.id)
      expect(Number.isFinite(fid), 'created feature should have a numeric id').toBeTruthy()
      // upload the PRD (multipart file channel; md has no images → status ready in the response)
      const prdDoc = await page.request
        .post(`/api/features/${String(fid)}/prd`, {
          headers,
          multipart: { file: { name: 'payroll-export-prd.md', mimeType: 'text/markdown', buffer: Buffer.from(PRD_MD) } },
        })
        .then(unwrap)
      expect(prdDoc.status).toBe('ready')
      const runResult: { run_id?: number } = await page.request
        .post(`/api/features/${String(fid)}/runs`, { headers, data: {} })
        .then(unwrap)
      const runId = Number(runResult.run_id)
      expect(Number.isFinite(runId), 'created run should have a numeric id').toBeTruthy()
      // Node-state polling parks the run at B6. A timed-out approve is accepted
      // only when node states confirm the workflow moved past the prior gate.
      await approveGatesUntil(page, headers, runId, 'B6', 'workflows e2e')

      // ---- ADMIN view: row renders + expand (stage bar, B6 current) + assign
      await page.goto('/workflows')
      const row = page.locator('[data-testid="wf-run-row"]', { hasText: 'workflows-page-e2e' })
      await expect(row).toContainText('生成测试用例') // current stage = B6 title

      await row.locator(`[data-testid="wf-toggle-${runId}"]`).click()
      await expect(row.locator('[data-testid="wf-step-B6"]')).toHaveAttribute('data-current', 'true')
      for (const id of ['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7', 'B8']) {
        await expect(row.locator(`[data-testid="wf-step-${id}"]`)).toBeVisible()
      }
      // B1..B5 done (glyph classes), B6 waiting; the action row binds the current stage
      for (const id of ['B1', 'B2', 'B3', 'B4', 'B5']) {
        await expect(row.locator(`[data-testid="wf-step-${id}"]`)).toHaveClass(/step-success/)
      }
      await expect(row.locator('[data-testid="wf-step-B6"]')).toHaveClass(/step-warning/)
      const actions = row.locator('[data-testid="wf-stage-actions"]')
      await expect(actions).toContainText('当前阶段：生成测试用例')
      await expect(actions.getByRole('button', { name: '通过', exact: true })).toBeVisible()

      // assign: the picker lists only testing-group members (QA engineer + the volume-batch
      // second tester, 2026-11-19 fixture) → confirm → toast
      await row.locator('[data-testid="wf-assign-btn"]').click()
      const select = page.locator('[data-testid="wf-assign-select"]')
      await expect(select).toBeVisible()
      const options = select.locator('option')
      expect(await options.allTextContents()).toEqual(['吴倩文（qa@jiade.demo）', '陈思远（qa2@jiade.demo）'])
      await select.selectOption({ label: '吴倩文（qa@jiade.demo）' })
      await page.locator('[data-testid="wf-assign-confirm"]').click()
      await expectToast(page, '已指派给 吴倩文')

      // ---- QA view: my-group badge (testing owns the B6 gate) + assigned-to-me
      await login(page, QA)
      await page.goto('/workflows')
      const qaRow = page.locator('[data-testid="wf-run-row"]', { hasText: 'workflows-page-e2e' })
      await expect(qaRow).toBeVisible()
      await expect(qaRow.locator('[data-testid="wf-my-group"]')).toBeVisible()
      await expect(qaRow.locator('[data-testid="wf-assigned-me"]')).toBeVisible()
      await expect(qaRow).toContainText('吴倩文') // avatar + name (the assigneeBadge text form is gone)

      // dot navigation: clicking the B1 (requirements analysis) dot shows the uploaded
      // document plus the entries B1 distilled FROM it; the run sits at B6 (not B1) → read-only.
      await qaRow.locator('[data-testid^="wf-toggle-"]').click()
      await qaRow.locator('[data-testid="wf-step-B1"]').click()
      const panel = qaRow.locator('[data-testid="wf-stage-panel"]')
      await expect(panel).toBeVisible()
      await expect(panel).toContainText('需求分析')
      await expect(panel).toContainText('只读')
      // documents section: the uploaded PRD row; clicking its name expands the parsed content
      await expect(panel.locator('[data-testid^="wf-prd-"]', { hasText: 'payroll-export-prd.md' })).toBeVisible()
      await panel.locator('[data-testid^="wf-prd-"]', { hasText: 'payroll-export-prd.md' }).locator('button').click()
      await expect(panel.locator('[data-testid^="wf-prd-parsed-"]')).toContainText('# 代发工资明细导出')
      // key points: entries distilled from the doc (heading → entry title, body → description,
      // the question mark → the ambiguity badge)
      await expect(panel.locator('[data-testid="wf-keypoints-section"]')).toBeVisible()
      await expect(panel).toContainText('代发工资明细导出')
      await expect(panel).toContainText('支持按月导出代发明细 CSV 文件')
      await expect(panel).toContainText('歧义')
      // B1 stays attribution-free (that mapping is B2's output)
      await expect(panel).not.toContainText('归属微服务')

      // B2 (system resolution) dot: the same entries now carry the owning-microservice column
      await qaRow.locator('[data-testid="wf-step-B2"]').click()
      await expect(panel).toContainText('系统解析')
      await expect(panel).toContainText('归属微服务')
      passed = true
    } finally {
      // Cascade cleanup: drop the dedicated feature with retry and post-delete
      // verification. A failure here must not mask the original assertion.
      if (fid !== undefined && adminH) {
        try {
          await deleteFeatureWithRetry(page, adminH, fid)
        } catch (error) {
          if (passed) throw error
          console.warn(`workflows fixture cleanup failed after test failure: ${String(error)}`)
        }
      }
    }
  })
})
