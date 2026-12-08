// 项目 owner 裁决（2026-11-20）：项目内容/配置仅 owner(+sysadmin) 可改；职能负责人
// （product/development/testing/operations）是成员行上的 designation，走项目 overlay 授
// template:write。PM=demo 项目 owner；DEV2=无 designation 的 member 对照。负责人指派后
// 恢复清空，避免污染后续 spec（workers=1 串行）。
import { test, expect } from '@playwright/test'
import { login, authHeaders, unwrap, PM, QA2, DEV2 } from './helpers'

async function demoProject(page: any): Promise<any> {
  const h = await authHeaders(page)
  const list = await page.request.get('/api/projects', { headers: h }).then(unwrap)
  const proj = (list as any[]).find((p) => p.name.includes('Jiade'))
  expect(proj, 'demo Jiade 项目应存在').toBeTruthy()
  return proj
}

// qa2 的成员行 id 走项目成员表（owner 可读；不依赖 /users 的权限面）。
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

    // 1) 项目内容 PUT：owner 200（同值幂等写，不改演示世界）；member 403。
    const same = { name: proj.name, description: proj.description, group_name: proj.group_name }
    const putOk = await page.request.put(`/api/projects/${proj.id}`, { headers: h, data: same })
    expect(putOk.status()).toBe(200)

    // 2) 成员弹窗：负责人列存在；把 QA2（member、无 designation）指派为 测试负责人。
    // 行内按钮已移除：勾选项目行 → 批量栏「成员」（2026-12-07 多选交互裁决）。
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

    // 3) 指派即时生效：QA2 的菜单出现 templates（implicit lead overlay）。
    await login(page, QA2)
    const h2 = await authHeaders(page)
    const keys = await page.request.get('/api/menus', { headers: h2 }).then(unwrap).then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).toContain('templates')

    // 4) 恢复：owner 清空 designation → QA2 菜单收回 templates。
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
    // 非 owner：批量栏的「编辑」保持 btn-disabled（DeniedButton denied 语义）。
    await expect(page.getByTestId('proj-bulk-edit')).toHaveClass(/btn-disabled/)

    const put = await page.request.put(`/api/projects/${proj.id}`, {
      headers: h, data: { name: proj.name, description: proj.description, group_name: proj.group_name },
    })
    expect(put.status()).toBe(403)
    // 指派接口同样 owner-only：member（无 designation）403。
    const lead = await page.request.put(`/api/projects/${proj.id}/members/1/lead`, {
      headers: h, data: { lead_group: 'development' },
    })
    expect(lead.status()).toBe(403)
  })
})
