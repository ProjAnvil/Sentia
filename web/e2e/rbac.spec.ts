// RBAC v2（规格 2026-11-11-rbac-menus-project-scope + sidebar IA §3/D4）：菜单按角色显隐、
// 开发组 PRD/用例只读 403、非成员项目列表收敛为空。
// S1 起 projects/repos/databases 三菜单 required_action=material:write（scope=global）：
// 仅 admin/project_admin 组可见——owner/maintainer 项目叠加不再放行（D4 收窄，全局判定不吃叠加）。
import { test, expect } from '@playwright/test'
import { login, PM, DEV, ARCH, PADMIN, ADMIN, authHeaders } from './helpers'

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

  test('dev：不见系统级设置页，项目实体页在、物料三菜单不在', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then((r) => r.json())
    const keys = menus.map((m: any) => m.key)
    for (const k of ['llm', 'plugins', 'org', 'audit']) expect(keys).not.toContain(k)
    for (const k of ['features', 'templates']) expect(keys).toContain(k)
    // 物料域 material:write（spec D4）：dev 曾经 entity:write 可见 repos/projects，现收窄不可见
    for (const k of ['projects', 'repos', 'databases']) expect(keys).not.toContain(k)
    // 深链兜底：大模型设置不可见 → 重定向到第一个可见分区
    await page.goto('/settings/integrations')
    await page.waitForTimeout(600)
    expect(page.url()).not.toContain('/settings/integrations')
  })

  test('pm：业务区在、系统级设置不在、物料三菜单不在（D4 收窄）', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then((r) => r.json())
    const keys = menus.map((m: any) => m.key)
    expect(keys).not.toContain('llm')
    expect(keys).not.toContain('plugins')
    expect(keys).toContain('features')
    // pm 是 owner（叠加 org:write/entity:write）但物料菜单 scope=global 纯全局判定：
    // material:write 无叠加行 → 项目管理/服务与代码库/数据库三菜单不可见（S1 起）
    for (const k of ['projects', 'repos', 'databases']) expect(keys).not.toContain(k)
  })

  test('project_admin：物料三菜单可见（material:write 唯一非 admin 持有组）', async ({ page }) => {
    await login(page, PADMIN)
    const h = await authHeaders(page)
    const menus = await page.request.get('/api/menus', { headers: h }).then((r) => r.json())
    const keys = menus.map((m: any) => m.key)
    for (const k of ['projects', 'repos', 'databases']) expect(keys).toContain(k)
    // project_admin 无 feature:read → 研发流程/设计管理菜单均不可见（物料域专属角色）
    for (const k of ['features', 'sprints', 'apis']) expect(keys).not.toContain(k)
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
    expect(keys).not.toContain('repos') // S1 起 repos 为 material:write 全局判定，owner 叠加不再放行
    expect(keys).not.toContain('llm')
  })

  test('项目切换器在侧栏顶部可切换', async ({ page }) => {
    await login(page, PM)
    await page.goto('/')
    const aside = page.locator('aside')
    const switcher = aside.locator('[role="button"][aria-label="全局项目范围"]')
    await expect(switcher).toBeVisible()
    await switcher.click()
    await page.locator('aside .dropdown ul').getByText('Jiade 银行微缩系统').click()
    await expect(page).toHaveURL(/project=/)
  })

  // kb:write（kb-management spec §5，2026-11-13）：知识库管理权限码——全局矩阵仅 admin=true，
  // development 收窄为只读（owner/maintainer 项目叠加是后端 requireProject 语义，不进全局矩阵）。
  test('kb:write 矩阵行 dev=false admin=true；Org 矩阵页出现「管理知识库」动作标签', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)
    const matrix = await page.request.get('/api/matrix', { headers: h }).then((r) => r.json())
    const row = (role: string) => matrix.find((m: any) => m.role === role && m.action === 'kb:write')
    expect(row('development')?.allowed).toBe(false)
    expect(row('admin')?.allowed).toBe(true)

    // 动作标签（i18n action['kb:write']）在 Org 角色矩阵页展示：kb-management §5.4 第 4 步
    await login(page, ADMIN)
    await page.goto('/settings/org')
    await page.getByRole('button', { name: '角色 × 动作矩阵' }).click()
    const kbRow = page.locator('tr', { hasText: 'kb:write' })
    await expect(kbRow).toBeVisible()
    await expect(kbRow).toContainText('管理知识库')
  })
})
