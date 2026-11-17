// 工作流页面 e2e（2026-11-15）：菜单行可见并可导航（feature:read 全角色；padmin 无此行）、
// 四态列表渲染（demo 预置 B1 gate 等待中的 run）、待确认过滤器、行内 RunChain 展开
// （B1→B8 八步 + 当前 gate 高亮）、我的组标记（QA∈testing 命中 B6 gate）、
// ADMIN 指派给 QA（选人弹层仅列归属组成员）→ QA 视角「指派给我」，feature 名深链带 ?run=。
// testing-gate 场景由 ADMIN API 级联造数（feature + run + 逐 gate 审批至 B6 等待），
// 手法与 rbac.spec 的 fd-denied-expression 用例一致；finally 里删除 feature 级联清理。
import { test, expect } from '@playwright/test'
import { login, QA, PADMIN, ADMIN, authHeaders, expectToast, unwrap } from './helpers'

// Demo seed 的示例 run 停在 B1 gate（product 组）——列表渲染与「非我组」负向断言的数据源
const DEMO_FEATURE = '对公账户余额查询'

test.describe('工作流页面', () => {
  test('QA：菜单行可见并导航；列表渲染 demo 等待 run；过滤器收窄；padmin 菜单无此行', async ({ page }) => {
    await login(page, QA)
    // 菜单行（main.flow，feature:read → 全研发角色可见）点击进入 /workflows
    await page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name: '工作流' }).click()
    await expect(page).toHaveURL(/\/workflows$/)

    // demo 预置 run：B1 gate 等待中——行内状态徽标 / 发起人 / 当前节点 + 归属组
    const demoRow = page.locator('[data-testid="wf-run-row"]', { hasText: DEMO_FEATURE })
    await expect(demoRow).toBeVisible()
    await expect(demoRow).toContainText('等待审批')
    await expect(demoRow).toContainText('demo') // created_by
    await expect(demoRow).toContainText('B1')
    await expect(demoRow).toContainText('产品') // groupName(B1 gate_role=product)
    // B1 gate 归属 product 组，QA（testing）不得出现我的组标记
    await expect(demoRow.locator('[data-testid="wf-my-group"]')).toHaveCount(0)

    // 待确认过滤器：demo run 命中，且过滤后每一行都是等待审批（不受其他用例残留 run 影响）
    await page.locator('[data-testid="wf-filter"]').selectOption('waiting')
    const waitingRows = page.locator('[data-testid="wf-run-row"]')
    await expect(waitingRows.filter({ hasText: DEMO_FEATURE })).toBeVisible()
    for (let i = 0; i < (await waitingRows.count()); i++) {
      await expect(waitingRows.nth(i)).toContainText('等待审批')
    }

    // 菜单 RBAC（Review Focus 4）：padmin 无 feature:read → 注册表无 workflows 行
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then(unwrap)
    expect(menus.map((m: any) => m.key)).toContain('workflows')
    await login(page, PADMIN)
    const ph = await authHeaders(page)
    const padminMenus = await page.request.get('/api/menus', { headers: ph }).then(unwrap)
    expect(padminMenus.map((m: any) => m.key)).not.toContain('workflows')
  })

  test('ADMIN 指派 testing gate 给 QA → QA 视角「待我组确认 + 指派给我」；RunChain 八步；深链 ?run=', async ({ page }) => {
    // ---- 造数（ADMIN API）：专用 feature，工作流推进到 B6 gate（testing 组）等待中
    await login(page, ADMIN)
    const adminH = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: adminH }).then(unwrap)
    const jiade = projects.find((p: any) => p.name === 'Jiade 银行微缩系统')
    const created = await page.request
      .post('/api/features', {
        headers: adminH,
        data: { title: 'workflows-page-e2e', description: 'workflows 页面 e2e：B6 gate 指派断言专用', project_id: jiade?.id ?? 0 },
      })
      .then(unwrap)
    const fid = created.id
    try {
      const { run_id: runId } = await page.request
        .post(`/api/features/${fid}/runs`, { headers: adminH, data: {} })
        .then(unwrap)
      // 逐个审批 B1..B5（admin 走 gateRoleAllowed 直通），停在 B6（testing gate）等待中
      for (let i = 0; i < 8; i++) {
        const nodes: any[] = await page.request.get(`/api/runs/${runId}/nodes`, { headers: adminH }).then(unwrap)
        const gate = nodes.find((n) => n.status === 'waiting_gate')
        if (!gate || gate.node_id === 'B6') break
        const res = await page.request
          .post(`/api/runs/${runId}/nodes/${gate.node_id}/approve`, { headers: adminH, data: { comment: 'workflows e2e' } })
        expect(res.ok(), `gate ${gate.node_id} approve`).toBeTruthy()
      }

      // ---- ADMIN 视角：行渲染 + RunChain 展开（八步、当前 gate 高亮）+ 指派
      await page.goto('/workflows')
      const row = page.locator('[data-testid="wf-run-row"]', { hasText: 'workflows-page-e2e' })
      await expect(row).toContainText('B6')
      await expect(row).toContainText('测试') // groupName(B6 gate_role=testing)

      // 展开：B1→B8 八步静态链，B6 为当前 gate（高亮 + 当前标记）
      await row.locator(`[data-testid="wf-toggle-${runId}"]`).click()
      await expect(row.locator('[data-testid="wf-step-B6"]')).toHaveAttribute('data-current', 'true')
      await expect(row.locator('[data-testid="wf-step-B6"]')).toContainText('当前')
      for (const id of ['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7', 'B8']) {
        await expect(row.locator(`[data-testid="wf-step-${id}"]`)).toBeVisible()
      }
      // B1..B5 已完成（glyph 类），B6 等待审批
      for (const id of ['B1', 'B2', 'B3', 'B4', 'B5']) {
        await expect(row.locator(`[data-testid="wf-step-${id}"]`)).toHaveClass(/step-success/)
      }
      await expect(row.locator('[data-testid="wf-step-B6"]')).toHaveClass(/step-warning/)

      // 指派：选人弹层仅列 testing 组成员（QA 测试工程师）→ 确认 → toast + 行内指派标记
      await row.locator('[data-testid="wf-assign-btn"]').click()
      const select = page.locator('[data-testid="wf-assign-select"]')
      await expect(select).toBeVisible()
      const options = select.locator('option')
      expect(await options.allTextContents()).toEqual(['测试工程师（qa@jiade.demo）'])
      await select.selectOption({ label: '测试工程师（qa@jiade.demo）' })
      await page.locator('[data-testid="wf-assign-confirm"]').click()
      await expectToast(page, '已指派给 测试工程师')
      await expect(
        page.locator('[data-testid="wf-run-row"]', { hasText: 'workflows-page-e2e' }).locator('[data-testid="wf-assign-btn"]'),
      ).toBeVisible() // reload 后行仍在（指派标记在下一断言的 QA 视角核验）

      // ---- QA 视角：待我组确认（testing 命中 B6 gate）+ 指派给我 + 深链 ?run=
      await login(page, QA)
      await page.goto('/workflows')
      const qaRow = page.locator('[data-testid="wf-run-row"]', { hasText: 'workflows-page-e2e' })
      await expect(qaRow).toBeVisible()
      await expect(qaRow.locator('[data-testid="wf-my-group"]')).toBeVisible()
      await expect(qaRow.locator('[data-testid="wf-assigned-me"]')).toBeVisible()
      await expect(qaRow).toContainText('指派给 测试工程师')

      // feature 名深链：进入 FeatureDetail（?run=<run key> 被消费后清 URL，选中对应 run 并滚到工作流卡）
      const runs = await page.request.get(`/api/features/${fid}/runs`, { headers: adminH }).then(unwrap)
      const runKey = runs.find((r: any) => r.id === runId)?.key
      expect(runKey).toBeTruthy()
      await qaRow.locator('[data-testid="wf-feature-link"]').click()
      await expect(page).toHaveURL(new RegExp(`/projects/P\\d+/features/F\\d+(\\?|$)`))
      await expect(page.locator('ul.menu a', { hasText: runKey })).toHaveClass(/active/)
    } finally {
      // 级联清理（rbac.spec 同款）：删除专用 feature，留给后续用例干净的 demo 数据
      await page.request
        .delete(`/api/features/${fid}`, { headers: adminH })
        .then((r) => expect(r.ok()).toBeTruthy())
    }
  })
})
