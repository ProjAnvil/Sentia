// project owner ruling (2026-11-20): only owner (+sysadmin) can change project content/config; functional leads
// (product/development/testing/operations) are designations on member rows and go through the project overlay grant
// template:write. PM = demo project owner; DEV2 = member control with no designation. After lead assignment
// restore by clearing, to avoid polluting later specs (workers=1 serial).
import { test, expect } from '@playwright/test'
import { login, authHeaders, unwrap, PM, QA2, DEV2 } from './helpers'

async function demoProject(page: any): Promise<any> {
  const h = await authHeaders(page)
  const list = await page.request.get('/api/projects', { headers: h }).then(unwrap)
  const proj = (list as any[]).find((p) => p.name.includes('Jiade'))
  expect(proj, 'demo Jiade 项目应存在').toBeTruthy()
  return proj
}

// qa2 member row id comes from the project member table (owner can read; no dependency on the /users permission surface).
async function qa2ID(page: any, projectID: number): Promise<number> {
  const h = await authHeaders(page)
  const members = await page.request.get(`/api/projects/${projectID}/members`, { headers: h }).then(unwrap)
  const m = (members as any[]).find((x) => x.user?.email === 'qa2@jiade.demo')
  expect(m, 'qa2@jiade.demo 应是 demo 项目成员').toBeTruthy()
  return m.user_id
}

test.describe('项目 owner 与职能负责人', () => {
  test('owner 可改项目配置并可指派职能负责人；指派即时授予模板菜单，清空即收回', async ({ page }) => {
    await login(page, PM)
    const proj = await demoProject(page)
    const h = await authHeaders(page)

    // 1) Project content PUT: owner 200 (idempotent same-value write, leaves the demo world unchanged); member 403.
    const same = { name: proj.name, description: proj.description, group_name: proj.group_name }
    const putOk = await page.request.put(`/api/projects/${proj.id}`, { headers: h, data: same })
    expect(putOk.status()).toBe(200)

    // 2) Member dialog: the owner column exists; assign QA2 (member, no designation) as test lead.
    // inline buttons removed: select the project row -> "Members" in the bulk bar (2026-12-07 multi-select ruling).
    await page.goto('/materials/projects')
    const row = page.getByRole('row', { name: proj.name })
    await row.getByRole('checkbox').click()
    await page.getByTestId('proj-bulk-members').click()
    const dlg = page.getByRole('dialog')
    await expect(dlg).toBeVisible()
    await expect(dlg.getByRole('columnheader', { name: '负责人' })).toBeVisible() // 表头新列
    const qa2Lead = dlg.getByTestId(`proj-member-lead-${await qa2ID(page, proj.id)}`)
    await qa2Lead.selectOption('testing')
    await expect(dlg.getByText('已将 陈思远 设为 测试负责人')).toBeVisible()

    // 3) Assignment takes effect immediately: QA2 menu gains templates (implicit lead overlay).
    await login(page, QA2)
    const h2 = await authHeaders(page)
    const keys = await page.request.get('/api/menus', { headers: h2 }).then(unwrap).then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).toContain('templates')

    // 4) Restore: owner clears designation -> QA2 menu loses templates.
    await login(page, PM)
    await page.goto('/materials/projects')
    await row.getByRole('checkbox').click()
    await page.getByTestId('proj-bulk-members').click()
    await dlg.getByTestId(`proj-member-lead-${await qa2ID(page, proj.id)}`).selectOption('')
    await login(page, QA2)
    const h3 = await authHeaders(page)
    const keys2 = await page.request.get('/api/menus', { headers: h3 }).then(unwrap).then((ms: any[]) => ms.map((m) => m.key))
    expect(keys2).not.toContain('templates')
  })

  test('非 owner：项目编辑入口禁用、PUT 403；指派负责人接口 403', async ({ page }) => {
    await login(page, DEV2)
    const proj = await demoProject(page)
    const h = await authHeaders(page)

    await page.goto('/materials/projects')
    const row = page.getByRole('row', { name: proj.name })
    await row.getByRole('checkbox').click()
    // non-owner: the "Edit" in the bulk bar stays btn-disabled (DeniedButton denied semantics).
    await expect(page.getByTestId('proj-bulk-edit')).toHaveClass(/btn-disabled/)

    const put = await page.request.put(`/api/projects/${proj.id}`, {
      headers: h, data: { name: proj.name, description: proj.description, group_name: proj.group_name },
    })
    expect(put.status()).toBe(403)
    // interface assignment is also owner-only: member (no designation) gets 403.
    const lead = await page.request.put(`/api/projects/${proj.id}/members/1/lead`, {
      headers: h, data: { lead_group: 'development' },
    })
    expect(lead.status()).toBe(403)
  })
})
