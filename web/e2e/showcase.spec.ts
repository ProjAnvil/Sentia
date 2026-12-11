// Showcase e2e (2026-11-18 ruling): the demo seeds a second feature, intra-bank transfer limit management, with a
// fully-completed workflow (all eight stages done, gates carrying decisions, every artifact
// present). Expanding the run: the horizontal stage bar is the navigation — click a dot to
// select a stage, its content renders in the panel below the bar; the current stage's
// approve/reject/retry actions sit in the action row under the bar.
// The filename deliberately sorts before system-requirements.spec.ts (sh < sy): that file's
// empty-state case wipes the showcase shards, so a full serial run must pass here first.
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap } from './helpers'

const SHOWCASE = '行内转账限额管理'

test.describe('fully-completed workflow showcase', () => {
  test('dot picks a stage: the content panel shows each stage concretely', async ({ page }) => {
    await login(page, PM)
    await page.goto('/workflows')

    const row = page.locator('[data-testid="wf-run-row"]', { hasText: SHOWCASE })
    await expect(row).toBeVisible()
    await expect(row).toContainText('已完成')
    await row.locator('[data-testid^="wf-toggle-"]').click()

    // all eight stages done (green dots)
    for (const id of ['B1', 'B2', 'B3', 'B4', 'B5', 'B6', 'B7', 'B8']) {
      await expect(row.locator(`[data-testid="wf-step-${id}"]`)).toHaveClass(/step-success/)
    }
    // a finished run has no current node → no action row; the panel defaults to the first stage
    await expect(row.locator('[data-testid="wf-stage-actions"]')).toHaveCount(0)

    const panel = row.locator('[data-testid="wf-stage-panel"]')
    async function pick(node: string) {
      await row.locator(`[data-testid="wf-step-${node}"]`).click()
      await expect(panel).toBeVisible()
      await expect(row.locator(`[data-testid="wf-step-${node}"]`)).toHaveAttribute('data-selected', 'true')
    }

    // B1 (requirements analysis): the entries table (title/ambiguity/assigned repos); finished run → read-only
    await pick('B1')
    await expect(panel).toContainText('需求分析')
    await expect(panel).toContainText('转账限额校验')
    await expect(panel).toContainText('限额参数配置')
    await expect(panel).toContainText('客户等级与核心客户系统的等级字段是否同源待确认') // ambiguity rides the entry
    await expect(panel).toContainText('只读')

    // B2 (system resolution): entry × microservice assignments
    await pick('B2')
    await expect(panel).toContainText('系统解析')
    await expect(panel).toContainText('payment')
    await expect(panel).toContainText('risk')
    await expect(panel).toContainText('customer')

    // B3 (code survey): the exploration report
    await pick('B3')
    await expect(panel).toContainText('代码探查')
    await expect(panel).toContainText('探索报告：行内转账限额管理')
    await expect(panel).toContainText('review_orders')

    // B4 (generate spec): three shards, each with its latest content
    await pick('B4')
    await expect(panel).toContainText('生成 spec')
    await expect(panel).toContainText('payment · 转账限额校验')
    await expect(panel).toContainText('risk · 超限人工审核')
    await expect(panel).toContainText('customer · 限额参数配置')
    await expect(panel).toContainText('transfer_limits')

    // B5 (generate plan): per-shard plans
    await pick('B5')
    await expect(panel).toContainText('生成 plan')
    await expect(panel).toContainText('Phase 1')

    // B6 (generate test cases): the case table with result badges
    await pick('B6')
    await expect(panel).toContainText('生成测试用例')
    await expect(panel).toContainText('单笔超限转人工')
    await expect(panel).toContainText('通过')

    // B7 (acceptance): the acceptance report
    await pick('B7')
    await expect(panel).toContainText('验收')
    await expect(panel).toContainText('验收报告：系统需求 × 用例矩阵')
    await expect(panel).toContainText('未覆盖系统需求数：0')

    // B8 (release docs): the archived release incl. rollback notes
    await pick('B8')
    await expect(panel).toContainText('发布文档填写')
    await expect(panel).toContainText('v1.1.0')
    await expect(panel).toContainText('回滚切面开关')
  })

  test('live demo run: expanding selects the current stage (B1 stop, editable); entries save', async ({ page }) => {
    await login(page, PM)
    await page.goto('/workflows')
    const row = page.locator('[data-testid="wf-run-row"]', { hasText: '对公账户余额查询' })
    await row.locator('[data-testid^="wf-toggle-"]').click()

    // the action row binds the current stage (B1 waiting): approve/reject/pause/assign visible
    const actions = row.locator('[data-testid="wf-stage-actions"]')
    await expect(actions).toBeVisible()
    await expect(actions).toContainText('当前阶段：需求分析')
    await expect(actions.getByRole('button', { name: '通过', exact: true })).toBeVisible()
    await expect(actions.getByRole('button', { name: '驳回', exact: true })).toBeVisible()

    // default panel = current stage B1; the run sits there → editable + edit entries
    const panel = row.locator('[data-testid="wf-stage-panel"]')
    await expect(panel).toBeVisible()
    await expect(panel).toContainText('需求分析')
    await expect(panel).toContainText('停留本阶段 · 可编辑')
    await expect(panel.getByRole('button', { name: '编辑', exact: true }).first()).toBeVisible()

    // edit the first entry: retitle and save (PUT /api/requirements/:id)
    await panel.getByRole('button', { name: '编辑', exact: true }).first().click()
    const titleInput = panel.locator('input[aria-label="需求条目标题"]')
    await expect(titleInput).toBeVisible()
    const original = await titleInput.inputValue()
    await titleInput.fill(original + '（e2e 修订）')
    await panel.locator('[data-testid="wf-req-save"]').click()
    await expect(page.locator('.toast').filter({ hasText: '需求条目已保存' })).toBeVisible()
    // the panel refetches and the new title shows
    await expect(panel).toContainText('（e2e 修订）')

    // restore the title, leaving clean demo data for later cases
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h, params: { page: 1, size: 50 } }).then(unwrap)
    const demo = feats.items.find((f: any) => f.title === '对公账户余额查询')
    const reqs = await page.request.get(`/api/features/${demo.id}/requirements`, { headers: h }).then(unwrap)
    const touched = reqs.find((r: any) => String(r.title).endsWith('（e2e 修订）'))
    if (touched) {
      const res = await page.request.put(`/api/requirements/${touched.id}`, {
        headers: h,
        data: { title: touched.title.replace('（e2e 修订）', ''), description: touched.description, ambiguity: touched.ambiguity || '' },
      })
      expect(res.ok(), `restore status ${res.status()}: ${await res.text()}`).toBeTruthy()
    }
  })
})
