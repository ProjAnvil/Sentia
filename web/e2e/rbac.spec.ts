// RBAC v2（规格 2026-11-11-rbac-menus-project-scope + sidebar IA §3/D4）：菜单按角色显隐、
// 开发组 PRD/用例只读 403、非成员项目列表收敛为空。
// S1 起 projects/repos/databases 三菜单 required_action=material:write（scope=global）：
// 仅 admin/project_admin 组可见——owner/maintainer 项目叠加不再放行（D4 收窄，全局判定不吃叠加）。
import { test, expect } from '@playwright/test'
import { login, PM, DEV, ARCH, PADMIN, ADMIN, authHeaders, expectToast } from './helpers'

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
    await page.getByRole('tab', { name: '角色 × 动作矩阵' }).click()
    const kbRow = page.locator('tr', { hasText: 'kb:write' })
    await expect(kbRow).toBeVisible()
    await expect(kbRow).toContainText('管理知识库')
  })

  // 禁用三语义归位（UIUX 模式债 C+D，docs/specs/2026-11-15-rbac-denied-expression-matrix.md）：
  // 权限拒绝 ≠ 状态禁用。PM（product 组，entity:write=false，无 repos 菜单行）深链
  // /materials/repos 时写按钮必须 aria-disabled（WAI-ARIA：可聚焦可激活，作者解释原因）+
  // 保留 btn-disabled 视觉；指针与键盘 Enter 激活都给 rbacDeniedText 警告 toast，且不发写请求。
  // 此前只有 class 灰化 + handler 静默 return：触屏零反馈、键盘 Enter 无反应。
  test('pm：/materials/repos 写按钮 aria-disabled，指针/键盘激活均 toast 警告且零写请求', async ({ page }) => {
    await login(page, PM)

    // 写请求围栏：记录测试期间页面发出的全部 mutating 请求（期望为零——GET 只读不受限）
    const writes: string[] = []
    page.on('request', (r) => {
      if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(r.method())) writes.push(`${r.method()} ${r.url()}`)
    })

    await page.goto('/materials/repos')
    const add = page.getByRole('button', { name: '接入代码库' }).first()
    await expect(add).toBeVisible()

    // 语义断言：aria-disabled=true（WAI-ARIA：可聚焦可激活），btn-disabled 视觉保留。
    // 注：Playwright 的 toBeDisabled 会把 aria-disabled=true 也判为 disabled，故不使用它。
    await expect(add).toHaveAttribute('aria-disabled', 'true')
    await expect(add).toHaveClass(/btn-disabled/)

    // 指针激活：警告 toast（rbacDeniedText zh 文案含「权限」），新建弹窗不打开。
    // force：Playwright 把 aria-disabled=true 一律判为 not enabled（actionability 门禁），
    // 而 WAI-ARIA 该模式要求按钮保持可激活——toast 出现即证明 hit-test 与 handler 都走通。
    await add.click({ force: true })
    await expectToast(page, /权限/)
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // 关闭该 toast，为键盘路径清场（避免 dedup 合并掩盖；页面可能同时有扫描 adopt 提示，
    // 限定到「权限」文案的那一条）
    await page.locator('[role="status"]').filter({ hasText: /权限/ }).getByRole('button', { name: '关闭' }).click()
    await expect(page.locator('[role="status"]').filter({ hasText: /权限/ })).toHaveCount(0)

    // 键盘路径：aria-disabled 保持可聚焦，Tab 到位后 Enter 同样解释而非静默
    for (let i = 0; i < 30 && !(await add.evaluate((el) => el === document.activeElement)); i++) {
      await page.keyboard.press('Tab')
    }
    await expect(add).toBeFocused()
    await page.keyboard.press('Enter')
    await expectToast(page, /权限/)

    await page.waitForTimeout(300)
    expect(writes).toEqual([])
  })
})
