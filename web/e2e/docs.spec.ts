// Docs pages (2026-11-20 concept unification): the system requirements page = the spec documents of every
// system requirement; the tasks page = the plan documents. One shared DocsView (DataTable +
// DetailPanel). Statuses are only in-review/final; humans flip reviewing->final via the finalize
// action. Demo world: showcase shards are final-v1 + reviewing-v2 (revision cycle), volume
// "done" features carry single final docs, the extension feature is mid-revision (spec
// reviewing, plan final after B5).
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap, fillMd } from './helpers'

test.describe('系统需求 / 任务 文档页（统一表格）', () => {
  test('系统需求页：列契约 + 状态徽标 + 微服务筛选 + 业务需求跳转', async ({ page }) => {
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await nav.getByRole('link', { name: '系统需求', exact: true }).click()
    await expect(page).toHaveURL(/\/system-requirements$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')

    // Column contract (2026-11-20 ruling): title/business requirement/service/status/updated -
    // no version-count, no running-count, no freeze column.
    for (const col of ['标题', '业务需求', '所属微服务', '状态', '更新时间']) {
      await expect(page.getByRole('columnheader', { name: col, exact: true })).toBeVisible()
    }
    await expect(page.getByRole('columnheader', { name: '冻结态' })).toHaveCount(0)
    await expect(page.getByRole('columnheader', { name: '分片版本数' })).toHaveCount(0)
    await expect(page.getByRole('columnheader', { name: '在跑数' })).toHaveCount(0)

    // Showcase shard: the reviewing draft v2 rides the finalized v1 -> in review
    const showRow = page.locator('table tbody tr', { hasText: '转账限额校验' }).first()
    await expect(showRow).toBeVisible()
    await expect(showRow).toContainText('行内转账限额管理')
    await expect(showRow.locator('.badge', { hasText: '评审中' })).toBeVisible()

    // Volume "done" feature: a single finalized doc -> final
    const doneRow = page.locator('table tbody tr', { hasText: '支付前置人工复核拦截' }).first()
    await expect(doneRow.locator('.badge', { hasText: '定稿' })).toBeVisible()

    // business requirement is a new-tab link into the feature page (2026-11-20 ruling #2)
    const popup = page.waitForEvent('popup')
    await showRow.getByRole('link', { name: /查看业务需求「行内转账限额管理」/ }).click()
    const featureTab = await popup
    await expect(featureTab).toHaveURL(/\/projects\/P\d+\/features\/F\d+$/)
    await expect(featureTab.getByRole('heading', { name: /行内转账限额管理/ })).toBeVisible()
    await featureTab.close()
    await expect(page).toHaveURL(/\/system-requirements$/)

    // Microservice filter (top-right) narrows to payment rows
    await page.goto('/system-requirements')
    await page.locator('[data-testid="shard-repo-filter"]').selectOption({ label: 'payment' })
    const rows = page.locator('table tbody tr')
    await expect(rows.filter({ hasText: 'risk' })).toHaveCount(0)
    await expect(rows.filter({ hasText: 'payment' }).first()).toBeVisible()

    // Text search by feature title
    await page.locator('[data-testid="shard-repo-filter"]').selectOption({ label: '全部微服务' })
    await page.getByPlaceholder(/搜索/).fill('对公账户')
    await expect(rows.filter({ hasText: '对公账户余额查询' }).first()).toBeVisible()
    await expect(rows.filter({ hasText: '行内转账限额管理' })).toHaveCount(0)
  })

  test('行点击 → DetailPanel 版本历史（版本切换 + 定稿徽标 + 全文）+ ?sr= 深链', async ({ page }) => {
    await login(page, PM)
    await page.goto('/system-requirements')

    // Demo core-banking shard: final v1 + reviewing v2
    const row = page.locator('table tbody tr', { hasText: '余额查询与缓存失效' })
      .filter({ hasText: 'core-banking' }).first()
    await expect(row).toBeVisible()
    await row.click()

    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()
    await expect(panel).toContainText('core-banking')
    const versions = page.locator('[data-testid="shard-version-select"]')
    await expect(versions.locator('option')).toHaveCount(2)
    // v2 (latest, selected first) is the reviewing revision draft
    await expect(page.locator('[data-testid="shard-content"]')).toContainText('# 系统需求规格：余额查询与缓存失效（core-banking）')
    await expect(panel.locator('.badge', { hasText: '评审中' })).toBeVisible()

    // Switch to v1: the finalized baseline
    await versions.selectOption({ index: 1 })
    await expect(page.locator('[data-testid="shard-content"]')).toContainText('core:balance')
    await expect(panel.locator('.badge', { hasText: '定稿' })).toBeVisible()

    // URL-shareable detail: closing drops ?sr=; ?sr=<key> reopens the panel
    await expect(page).toHaveURL(/[\?&]sr=/)
    await panel.getByRole('button', { name: '收起详情' }).click()
    await expect(panel).toHaveCount(0)
    await expect(page).not.toHaveURL(/[\?&]sr=/)
  })

  test('定稿动作：评审中 → 定稿（人工转换），保存新版本回到评审中', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const feature = feats.find((f: any) => f.title === '对公账户余额查询')
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    const title = `e2e 定稿流 ${Date.now()}`
    const created = await page.request
      .post(`/api/features/${feature.id}/system-requirements`, {
        headers: h,
        data: { repo_id: repo.id, title },
      })
      .then(unwrap)
    await page.request
      .put(`/api/features/${feature.id}/spec`, {
        headers: h,
        data: { system_requirement_id: created.id, content: '# e2e spec v1\n定稿流用例' },
      })
      .then(unwrap)

    // Row starts in review; the panel offers the human-only finalize action
    await page.goto('/system-requirements')
    const row = page.locator('table tbody tr', { hasText: title })
    await expect(row.locator('.badge', { hasText: '评审中' })).toBeVisible()
    await row.click()
    const panel = page.locator('[data-testid="detail-panel"]')
    await page.locator('[data-testid="doc-finalize-btn"]').click()
    await page.getByRole('button', { name: '确认定稿' }).click()
    await expect(panel.locator('.badge', { hasText: '定稿' })).toBeVisible()
    await panel.getByRole('button', { name: '收起详情' }).click()
    await expect(row.locator('.badge', { hasText: '定稿' })).toBeVisible()

    // Saving an edit lands a NEW reviewing version — the doc re-enters review
    await row.click()
    await page.locator('[data-testid="shard-edit-btn"]').click()
    await fillMd(page, '# e2e spec v2\n修订内容')
    await page.locator('[data-testid="shard-edit-save"]').click()
    await expect(panel.locator('.badge', { hasText: '评审中' })).toBeVisible()
    await expect(row.locator('.badge', { hasText: '评审中' })).toBeVisible()

    await page.request.delete(`/api/system-requirements/${created.id}`, { headers: h })
  })

  test('任务页：列契约（含系统需求列）+ plan 定稿徽标 + SR 跳转 + API 形状', async ({ page }) => {
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await nav.getByRole('link', { name: '任务', exact: true }).click()
    await expect(page).toHaveURL(/\/tasks$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('任务')

    for (const col of ['标题', '业务需求', '系统需求', '所属微服务', '状态', '更新时间']) {
      await expect(page.getByRole('columnheader', { name: col, exact: true })).toBeVisible()
    }

    // Showcase plans were finalized at B5 -> final
    const payRow = page.locator('table tbody tr', { hasText: '转账限额校验' })
      .filter({ hasText: 'payment' }).first()
    await expect(payRow.locator('.badge', { hasText: '定稿' })).toBeVisible()

    // system requirement cell links back to the spec page panel (?sr=)
    const srPopup = page.waitForEvent('popup')
    await payRow.getByRole('link', { name: /^在系统需求页打开 SR\d+/ }).click()
    const specTab = await srPopup
    await expect(specTab).toHaveURL(/\/system-requirements\?sr=SR\d+$/)
    await expect(specTab.getByTestId('detail-panel')).toBeVisible()
    await specTab.close()
    // Plan document detail: SDD-shaped content with phases
    await page.goto('/tasks')
    await payRow.click()
    await expect(page.locator('[data-testid="shard-content"]')).toContainText('# 实施方案：转账限额校验（payment）')
    await expect(page.locator('[data-testid="shard-content"]')).toContainText('Phase 1')

    // API shape: /tasks rows carry feature projections + doc status
    const h = await authHeaders(page)
    const list = await page.request.get('/api/tasks', { headers: h }).then(unwrap)
    expect(Array.isArray(list)).toBeTruthy()
    const sample = list.find((p: any) => p.repo_name === 'payment' && p.title === '转账限额校验')
    expect(sample?.feature_key).toMatch(/^F\d+/)
    expect(['reviewing', 'final']).toContain(sample?.latest_status)
  })
})
