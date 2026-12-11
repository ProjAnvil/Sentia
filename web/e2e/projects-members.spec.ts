// material domain body (/materials/projects project and member management): sidebar.spec only asserted material group visibility
// and legacy deep-link redirects; the Projects page (list / create validation / member dialog) was never covered by e2e (gap G2).
// fixtures are created via API (ADMIN holds material:write); DELETE cleanup at the end.
import { test, expect, type Page } from '@playwright/test'
import { login, ADMIN, authHeaders, unwrap, wrappedErr } from './helpers'

// createProjectViaApi creates a project and returns JSON (id kept for cleanup).
async function createProjectViaApi(page: Page, headers: Record<string, string>, name: string) {
  const resp = await page.request.post('/api/projects', { headers, data: { name, description: 'projects-members e2e fixture' } })
  expect(resp.status(), 'POST /projects 应为 200').toBe(200)
  return unwrap(resp)
}

test.describe('项目管理（物料域 /materials/projects）', () => {
  test('新建弹窗空提交：名称字段级错误且不发请求', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/materials/projects')

    let posted = false
    page.on('request', (r) => {
      if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/projects') posted = true
    })
    await page.getByRole('button', { name: '新建项目' }).first().click()
    const dlg = page.getByRole('dialog')
    await expect(dlg).toBeVisible()
    await dlg.getByRole('button', { name: '保存' }).click()

    await expect(dlg.getByRole('alert').filter({ hasText: '请输入名称' })).toBeVisible()
    expect(posted, '校验失败不得发出 POST /api/projects').toBe(false)
  })

  test('成员弹窗：表头与空态；API 造项目后列表行可见', async ({ page }) => {
    await login(page, ADMIN)
    const headers = await authHeaders(page)
    const name = `proj-members-e2e-${Date.now() % 100000}`
    // create fixtures before entering the page: the list fetches on mount, so create via API before goto to assert rows.
    const proj = await createProjectViaApi(page, headers, name)
    await page.goto('/materials/projects')

    let passed = false
    try {
      await expect(page.getByRole('cell', { name, exact: true })).toBeVisible()
      // Member dialog: the creator is the project owner (2026-11-20 ruling: creator auto-owner); the ADMIN-created project
      // shows the system administrator (project owner) in the member table, plus the add-member area. No inline buttons;
      // Select the row first, then open the member dialog from the bulk action bar (2026-12-07 multi-select interaction ruling).
      const row = page.getByRole('row', { name })
      await row.getByRole('checkbox').click()
      await page.getByTestId('proj-bulk-members').click()
      const dlg = page.getByRole('dialog')
      await expect(dlg).toBeVisible()
      const adminRow = dlg.getByRole('row', { name: /系统管理员/ })
      await expect(adminRow).toBeVisible()
      // creator auto-owner (2026-11-20 ruling): the first member row of an ADMIN-created project has role = owner
      await expect(adminRow.locator('select').first()).toHaveValue('owner')
      await expect(dlg.getByText('添加成员')).toBeVisible()
      await dlg.getByRole('button', { name: '关闭' }).click()
      passed = true
    } finally {
      const del = await page.request.delete(`/api/projects/${proj.id}`, { headers })
      if (passed && !del.ok()) throw new Error(`清理 DELETE /projects/${proj.id} -> ${del.status()}`)
    }
  })
})

// four-state contract (review #2 2026-11-15): a failed list GET was previously rendered as the "no projects yet" empty-state guide;
// misleads errors into empty data. Now failures must go to ErrorState (retryable); the empty-state guide appears only in the data state.
test.describe('项目列表四态', () => {
  test('列表加载失败显示错误态而非空态引导', async ({ page }) => {
    await login(page, ADMIN)
    await page.route('**/api/projects', async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify(wrappedErr('INTERNAL', 'mock list failure')) })
      } else {
        /// bare route.fetch() never fulfills — always hand the response back
        await route.fulfill({ response: await route.fetch() })
      }
    })
    await page.goto('/materials/projects')

    await expect(page.getByText('加载失败')).toBeVisible()
    await expect(page.getByRole('button', { name: '重试' })).toBeVisible()
    await expect(page.getByText('还没有项目')).toHaveCount(0)
  })
})
