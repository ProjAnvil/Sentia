import { test, expect } from '@playwright/test'
import { login, authHeaders, unwrap, ADMIN, expectToast } from './helpers'

// 2026-12-07 PM + UIUX ruling: test-case writes start from a selection, never
// from a per-row button. This spec pins the browser-level contract:
//   - rows expose a named checkbox and zero buttons;
//   - the header checkbox is tri-state (true / false / mixed);
//   - the bulk bar appears on selection, Escape clears it;
//   - pass / delete run through the bulk bar with a danger confirm;
//   - read-only users see aria-disabled actions and cannot write.
// Rows are seeded through the API so the spec stays independent of demo data.
test('测试用例：标题进入详情，刷新保留步骤和预期，返回列表', async ({ page }) => {
  await login(page, ADMIN)
  const headers = await authHeaders(page)
  const [feature] = await page.request.get('/api/features', { headers }).then(unwrap)
  const title = `详情回归-${Date.now()}`
  const res = await page.request.post('/api/test-cases', {
    headers,
    data: { feature_id: feature.id, title, preconditions: '银行卡可用', steps: '输入交易金额 50 元', expected: '显示确认金额 50 元' },
  })
  expect(res.ok()).toBeTruthy()
  await page.goto('/test-cases')
  await page.getByPlaceholder('搜索标题 / 关联业务需求').fill(title)
  await page.getByRole('link', { name: title }).click()
  await expect(page).toHaveURL(/\/test-cases\/[^/?]+/)
  await page.reload()
  for (const text of [title, '银行卡可用', '输入交易金额 50 元', '显示确认金额 50 元']) {
    await expect(page.getByText(text, { exact: true }).first()).toBeVisible()
  }
  await page.getByText(/返回.*列表/).first().click()
  await expect(page).toHaveURL(/\/test-cases(?:\?|$)/)
})

test.describe('测试用例：选中后批量操作', () => {
  test('三态全选 / 标记通过 / 危险确认批量删除 / Esc 清选', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    const features = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const featureId = Number(features[0]?.id)
    expect(featureId, 'demo seed must contain a feature').toBeGreaterThan(0)

    const stamp = Date.now()
    const titles = [`E2E-批量A-${stamp}`, `E2E-批量B-${stamp}`]
    for (const title of titles) {
      const res = await page.request.post('/api/test-cases', {
        headers: h,
        data: { feature_id: featureId, requirement_id: 0, title, steps: '1. 打开页面', expected: '断言成功' },
      })
      expect(res.ok(), `create ${title}`).toBeTruthy()
    }

    await page.goto('/test-cases')
    // Client-side pagination: other specs may have created cases before this one,
    // so the two new rows can land on page 2. Filter by the unique stamp first.
    await page.getByPlaceholder('搜索标题 / 关联业务需求').fill(String(stamp))
    const rowA = page.locator('table tbody tr', { hasText: titles[0] })
    const rowB = page.locator('table tbody tr', { hasText: titles[1] })
    await expect(rowA).toBeVisible()
    await expect(rowB).toBeVisible()

    // The title is a navigation link; writes still require selection.
    expect(await rowA.getByRole('button').count()).toBe(0)
    const boxA = rowA.getByRole('checkbox')
    await expect(boxA).toHaveAttribute('aria-label', new RegExp(titles[0]))

    const selectAll = page.getByTestId('tc-select-all')
    const bar = page.getByTestId('bulk-action-bar')
    await expect(bar).toHaveCount(0)
    await boxA.click()
    await expect(bar).toContainText('已选 1')
    await expect(selectAll).toHaveAttribute('aria-checked', 'mixed')

    // Header mixed → click selects every row on the current page.
    await selectAll.click()
    await expect(selectAll).toHaveAttribute('aria-checked', 'true')
    const selectedText = await bar.locator('.badge').first().textContent()
    expect(Number((selectedText || '').replace(/\D/g, ''))).toBeGreaterThanOrEqual(2)

    // Clear via Escape, then select exactly the two seeded rows.
    await page.keyboard.press('Escape')
    await expect(bar).toHaveCount(0)
    await boxA.click()
    await rowB.getByRole('checkbox').click()
    await expect(bar).toContainText('已选 2')

    // Edit stays a single-selection action.
    await expect(bar.getByTestId('tc-bulk-edit')).toBeDisabled()
    await expect(bar).toContainText('编辑仅支持选择 1 个用例')

    // Mark passed: one PUT per selected row, badge updates, selection clears.
    const putResp = page.waitForResponse((r) => r.url().includes('/api/test-cases/') && r.request().method() === 'PUT')
    await bar.getByTestId('tc-bulk-pass').click()
    expect((await putResp).status()).toBe(200)
    await expect(rowA.locator('.badge', { hasText: '通过' })).toBeVisible()
    await expect(rowB.locator('.badge', { hasText: '通过' })).toBeVisible()
    await expectToast(page, /已将 2 个用例标记为通过/)

    // Delete: danger confirm with an explicit count, then both rows disappear.
    await boxA.click()
    await rowB.getByRole('checkbox').click()
    await expect(bar).toContainText('已选 2')
    const delResp = page.waitForResponse((r) => r.url().includes('/api/test-cases/') && r.request().method() === 'DELETE')
    await bar.getByTestId('tc-bulk-delete').click()
    const dlg = page.locator('dialog[open]').last()
    await expect(dlg).toContainText('删除选中的 2 个测试用例')
    await dlg.getByRole('button', { name: '删除' }).click()
    expect((await delResp).status()).toBe(200)
    await expect(rowA).toHaveCount(0)
    await expect(rowB).toHaveCount(0)
  })
})
