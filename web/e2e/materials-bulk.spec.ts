// 2026-12-07 interaction ruling: Projects and Databases drive every write from a
// selection, never from a per-row button. This spec pins the browser contract:
//   - rows expose only a checkbox (zero action buttons);
//   - the header checkbox is tri-state and Escape clears the selection;
//   - single-selection actions are disabled when more than one row is selected;
//   - delete runs through the bulk bar with one danger confirm.
// Fixtures are created and cleaned through the API, so the spec is independent
// of demo data. Playwright check() on a controlled checkbox reports "did not
// change its state", so every selection uses click().
import { test, expect } from '@playwright/test'
import { login, authHeaders, unwrap, ADMIN, expectToast } from './helpers'

test.describe('项目管理：选中后批量操作', () => {
  test('行内无写按钮 / 三态全选 / 单选门禁 / Esc 清选 / 批量删除', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    const stamp = Date.now()
    const names = [`E2E-项目A-${stamp}`, `E2E-项目B-${stamp}`]
    const ids: number[] = []
    for (const name of names) {
      const res = await page.request.post('/api/projects', {
        headers: h, data: { name, description: 'materials-bulk e2e fixture' },
      })
      expect(res.ok(), `create ${name}`).toBeTruthy()
      ids.push((await unwrap(res)).id)
    }

    try {
      await page.goto('/materials/projects')
      const rowA = page.getByRole('row', { name: names[0] })
      const rowB = page.getByRole('row', { name: names[1] })
      await expect(rowA).toBeVisible()
      await expect(rowB).toBeVisible()

      // The actions column is gone: no per-row edit / members / delete buttons.
      await expect(rowA.getByRole('button', { name: '编辑' })).toHaveCount(0)
      await expect(rowA.getByRole('button', { name: '成员' })).toHaveCount(0)
      await expect(rowA.getByRole('button', { name: '删除' })).toHaveCount(0)

      const bar = page.getByTestId('bulk-action-bar')
      await expect(bar).toHaveCount(0)
      await rowA.getByRole('checkbox').click()
      await expect(bar).toContainText('已选 1')
      await expect(page.getByTestId('proj-bulk-edit')).toBeEnabled()
      await expect(page.getByTestId('proj-bulk-members')).toBeEnabled()
      await expect(page.getByTestId('proj-bulk-delete')).toBeEnabled()

      // Header mixed -> click selects every row on the page.
      const selectAll = page.getByTestId('proj-select-all')
      await expect(selectAll).toHaveAttribute('aria-checked', 'mixed')
      await selectAll.click()
      await expect(selectAll).toHaveAttribute('aria-checked', 'true')

      // Edit / members are single-selection only.
      await expect(page.getByTestId('proj-bulk-edit')).toBeDisabled()
      await expect(page.getByTestId('proj-bulk-members')).toBeDisabled()
      await expect(bar).toContainText('该操作仅支持选择 1 项')

      // Escape clears the selection (no dialog owns the key press).
      await page.keyboard.press('Escape')
      await expect(bar).toHaveCount(0)

      // Bulk delete the two fixtures with one danger confirm.
      await rowA.getByRole('checkbox').click()
      await rowB.getByRole('checkbox').click()
      await expect(bar).toContainText('已选 2')
      await page.getByTestId('proj-bulk-delete').click()
      const dlg = page.locator('dialog[open]').last()
      await expect(dlg).toContainText('删除选中的 2 项？')
      await dlg.getByRole('button', { name: '删除' }).click()
      await expect(rowA).toHaveCount(0)
      await expect(rowB).toHaveCount(0)
      await expectToast(page, /已完成 2 项/)
      ids.length = 0
    } finally {
      for (const id of ids) await page.request.delete(`/api/projects/${id}`, { headers: h })
    }
  })
})

test.describe('数据库：选中后批量操作', () => {
  test('行内零按钮 / 三态全选 / 单选门禁 / 批量删除', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repoId = Number((repos as any[])[0]?.id)
    expect(repoId, 'demo seed must contain a repo').toBeGreaterThan(0)

    const stamp = Date.now()
    const names = [`E2E-DB-A-${stamp}`, `E2E-DB-B-${stamp}`]
    const ids: number[] = []
    for (const name of names) {
      const res = await page.request.post('/api/databases', {
        headers: h,
        data: { repo_id: repoId, name, db_type: 'sqlite', dsn: ':memory:' },
      })
      expect(res.ok(), `create ${name}`).toBeTruthy()
      ids.push((await unwrap(res)).id)
    }

    try {
      await page.goto('/materials/databases')
      // Other specs may have added rows; filter by the unique stamp first.
      await page.getByPlaceholder('搜索名称 / 代码库 / 类型').fill(String(stamp))
      const rowA = page.locator('table tbody tr', { hasText: names[0] })
      const rowB = page.locator('table tbody tr', { hasText: names[1] })
      await expect(rowA).toBeVisible()
      await expect(rowB).toBeVisible()

      // Rows carry no action buttons at all; the only control is the checkbox.
      expect(await rowA.getByRole('button').count()).toBe(0)

      const bar = page.getByTestId('bulk-action-bar')
      await expect(bar).toHaveCount(0)
      await rowA.getByRole('checkbox').click()
      await expect(bar).toContainText('已选 1')
      await expect(page.getByTestId('db-bulk-snapshot')).toBeEnabled()
      await expect(page.getByTestId('db-bulk-diffs')).toBeEnabled()
      await expect(page.getByTestId('db-bulk-snaps')).toBeEnabled()
      await expect(page.getByTestId('db-bulk-delete')).toBeEnabled()

      const selectAll = page.getByTestId('db-select-all')
      await expect(selectAll).toHaveAttribute('aria-checked', 'mixed')

      // History dialogs are single-selection only.
      await rowB.getByRole('checkbox').click()
      await expect(bar).toContainText('已选 2')
      await expect(page.getByTestId('db-bulk-diffs')).toBeDisabled()
      await expect(page.getByTestId('db-bulk-snaps')).toBeDisabled()
      await expect(bar).toContainText('该操作仅支持选择 1 项')

      // Escape clears, then bulk delete both fixtures in one confirm.
      await page.keyboard.press('Escape')
      await expect(bar).toHaveCount(0)
      await rowA.getByRole('checkbox').click()
      await rowB.getByRole('checkbox').click()
      await expect(bar).toContainText('已选 2')
      await page.getByTestId('db-bulk-delete').click()
      const dlg = page.locator('dialog[open]').last()
      await expect(dlg).toContainText('删除选中的 2 项？')
      await dlg.getByRole('button', { name: '删除' }).click()
      await expect(rowA).toHaveCount(0)
      await expect(rowB).toHaveCount(0)
      await expectToast(page, /已完成 2 项/)
      ids.length = 0
    } finally {
      for (const id of ids) await page.request.delete(`/api/databases/${id}`, { headers: h })
    }
  })
})
