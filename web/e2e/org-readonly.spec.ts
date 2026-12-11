// org structure as a standalone menu (2026-11-21 ruling): /org left Settings and became the third sub-block of the sidebar metadata group,
// the menu row RequiredAction=material:write hits exactly admin + project_admin (seed matrix).
// this suite pins the read-only experience of padmin (material:write, no feature:read, no org:write):
//    menu visible, page tree readable, no member left column / no write controls / read-only badge, write API 403;
//    and compare with dev (neither group) whose menu is hidden, and admin whose menu is visible and writable.
// contract reminder: page.request does not share the localStorage Bearer token; attach authHeaders manually.
import { test, expect } from '@playwright/test'
import { login, PADMIN, DEV, ADMIN, authHeaders } from './helpers'

test.describe('组织架构独立菜单：可见性与只读态', () => {
  test('padmin：侧栏元数据组可见「组织架构」第三子块；/org 树可读、只读徽标、无成员栏', async ({ page }) => {
    await login(page, PADMIN)
    const nav = page.getByRole('navigation', { name: '主导航' })

    // the org entry sits in its own indented list beside design management / material management (nav-sub-org),
    // NOT inside either block's list
    const orgBlock = nav.getByTestId('nav-sub-org')
    await expect(orgBlock).toBeVisible()
    await expect(orgBlock.getByRole('link', { name: '组织架构' })).toHaveAttribute('href', '/org')
    await expect(nav.getByTestId('nav-sub-design')).not.toContainText('组织架构')
    await expect(nav.getByTestId('nav-sub-materials')).not.toContainText('组织架构')

    await page.goto('/org')
    // tree renders (embedded members ride with_members=1) …
    await expect(page.getByTestId('org-tree-pane')).toBeVisible()
    await expect(page.getByRole('tree', { name: '组织架构' })).toBeVisible()
    // … with the read-only badge, no members pane, and no write affordances
    await expect(page.getByTestId('org-readonly-badge')).toBeVisible()
    await expect(page.getByTestId('org-members-pane')).toHaveCount(0)
    await expect(page.getByTestId('org-new-root')).toHaveAttribute('aria-disabled', 'true')
    await expect(page.locator('[data-testid^="org-node-menu-"]')).toHaveCount(0)
    await expect(page.locator('[data-testid^="org-node-add-"]')).toHaveCount(0)
    // lead checkboxes stay visible but disabled with the denied title (explain, don't hide state)
    const lead = page.locator('input[data-testid^="org-lead-"]').first()
    if (await lead.count()) {
      await expect(lead).toBeDisabled()
      await expect(lead).toHaveAttribute('title', /管理人员/)
    }

    // settings kept only the matrix/menuvis pair (matrix:write) — invisible to padmin
    await page.goto('/settings/general')
    await expect(page.getByRole('navigation', { name: '设置分区' })).not.toContainText('角色与权限')
  })

  test('padmin API：GET /org/tree 走 material:write 白名单 200；写仍 403；/users 403（无左栏数据源）', async ({ page }) => {
    await login(page, PADMIN)
    const h = await authHeaders(page)
    expect((await page.request.get('/api/org/tree', { headers: h })).status()).toBe(200)
    expect(
      (await page.request.post('/api/org/nodes', {
        headers: h,
        data: { name: 'padmin-forbidden', parent_id: 0, type: 'department' },
      })).status(),
    ).toBe(403)
    expect((await page.request.get('/api/users', { headers: h })).status()).toBe(403)
  })

  test('对照：dev 看不到组织架构菜单；admin 看得到且带写控件', async ({ page }) => {
    await login(page, DEV)
    await expect(page.getByRole('navigation', { name: '主导航' })).not.toContainText('组织架构')

    await login(page, ADMIN)
    await expect(page.getByRole('navigation', { name: '主导航' }).getByTestId('nav-sub-org')).toBeVisible()
    await page.goto('/org')
    await expect(page.getByTestId('org-members-pane')).toBeVisible()
    await expect(page.getByTestId('org-readonly-badge')).toHaveCount(0)
    await expect(page.getByTestId('org-new-root')).not.toHaveAttribute('aria-disabled', 'true')
  })
})
