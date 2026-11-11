// RBAC v2（规格 2026-11-11-rbac-menus-project-scope）：菜单按角色显隐、
// 开发组 PRD/用例只读 403、非成员项目列表收敛为空。
import { test, expect } from '@playwright/test'
import { login, PM, DEV, ARCH, authHeaders } from './helpers'

test.describe('RBAC v2', () => {
  test('dev：PRD 上传与用例编辑 403（prd:write/testcase:write=false）', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h }).then((r) => r.json())
    expect(feats.length).toBeGreaterThan(0)
    const fid = feats[0].id
    const prd = await page.request.post(`/api/features/${fid}/prd`, { headers: h, data: { url: 'https://example.com/x.md' } })
    expect(prd.status()).toBe(403)
    const tc = await page.request.put('/api/test-cases/1', { headers: h, data: { title: 'x' } })
    expect(tc.status()).toBe(403)
  })

  test('dev：不见系统级设置页，项目实体页在', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then((r) => r.json())
    const keys = menus.map((m: any) => m.key)
    for (const k of ['llm', 'plugins', 'org', 'audit']) expect(keys).not.toContain(k)
    for (const k of ['features', 'repos', 'templates', 'projects']) expect(keys).toContain(k)
    // 深链兜底：大模型设置不可见 → 重定向到第一个可见分区
    await page.goto('/settings/integrations')
    await page.waitForTimeout(600)
    expect(page.url()).not.toContain('/settings/integrations')
  })

  test('pm：业务区在、系统级设置不在', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then((r) => r.json())
    const keys = menus.map((m: any) => m.key)
    expect(keys).not.toContain('llm')
    expect(keys).not.toContain('plugins')
    expect(keys).toContain('features')
    // pm 是 owner（叠加 org:write）→ 项目管理（本项目成员）可见
    expect(keys).toContain('projects')
  })

  test('arch：非成员项目列表收敛为空、菜单含审计不含大模型', async ({ page }) => {
    await login(page, ARCH)
    const h = await authHeaders(page)
    const other = await page.request.get('/api/features?project_id=99999', { headers: h }).then((r) => r.json())
    expect(other).toEqual([])
    const mine = await page.request.get('/api/features', { headers: h }).then((r) => r.json())
    expect(mine.length).toBeGreaterThan(0)
    const menus = await page.request.get('/api/menus', { headers: h }).then((r) => r.json())
    const keys = menus.map((m: any) => m.key)
    expect(keys).toContain('audit') // 架构全局 audit:read
    expect(keys).toContain('repos') // owner 叠加 entity:write
    expect(keys).not.toContain('llm')
  })

  test('项目切换器在顶栏右侧可切换', async ({ page }) => {
    await login(page, PM)
    await page.goto('/')
    const header = page.locator('header')
    const switcher = header.locator('[role="button"][aria-label="全局项目范围"]')
    await expect(switcher).toBeVisible()
    await switcher.click()
    await page.locator('header .dropdown ul').getByText('Jiade 银行微缩系统').click()
    await expect(page).toHaveURL(/project=/)
  })
})
