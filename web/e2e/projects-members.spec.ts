// 物料域本体（/materials/projects 项目与成员管理）：sidebar.spec 只断言了物料组可见性
// 与旧深链重定向，Projects 页（列表/新建校验/成员弹窗）从未被 e2e 覆盖（缺口 G2）。
// 造数走 API 建项目（ADMIN 持 material:write），末尾 DELETE 清理。
import { test, expect, type Page } from '@playwright/test'
import { login, ADMIN, authHeaders, unwrap, wrappedErr } from './helpers'

// createProjectViaApi 建一个项目并返回 JSON（清理用 id）。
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
    // 先造数再进页：列表在挂载时拉取，API 建完再 goto 才能断言行。
    const proj = await createProjectViaApi(page, headers, name)
    await page.goto('/materials/projects')

    let passed = false
    try {
      await expect(page.getByRole('cell', { name, exact: true })).toBeVisible()
      // 成员弹窗：创建者即项目负责人（2026-11-20 裁决：creator auto-owner）——ADMIN 造的项目
      // 成员表里可见系统管理员（项目负责人），添加成员区存在。行内不再有按钮，
      // 先勾选该行再从批量操作栏打开成员弹窗（2026-12-07 多选交互裁决）。
      const row = page.getByRole('row', { name })
      await row.getByRole('checkbox').click()
      await page.getByTestId('proj-bulk-members').click()
      const dlg = page.getByRole('dialog')
      await expect(dlg).toBeVisible()
      const adminRow = dlg.getByRole('row', { name: /系统管理员/ })
      await expect(adminRow).toBeVisible()
      // creator auto-owner（2026-11-20 裁决）：ADMIN 造的项目首行成员角色 = owner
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

// 四态契约（review #2 2026-11-15）：列表 GET 失败此前被渲染成「还没有项目」空态引导——
// 把错误误导为空数据。现在失败必须走 ErrorState（可重试），空态引导只在数据态出现。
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
