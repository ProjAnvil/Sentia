// 菜单可见性管理（sidebar IA §12/D11）：deny-only 覆盖表 + Org 第三 tab 勾选矩阵。
// 既有 rbac.spec 建立在空覆盖表上（spec §12「表空=现状 100% 兼容」）——本套件 afterEach 兜底 reset，
// 保证字典序靠后的 spec（perception/rbac/sidebar）始终看到默认状态（workers=1 串行）。
// 深链重定向断言走 settings 分区（Settings.vue 既有「不可见即重定向到首个可见分区」机制）；
// 主导航菜单隐藏后侧栏无该项即可——主页面深链照常渲染是 B2 既有政策（读浏览不受限）。
import { test, expect, type Page } from '@playwright/test'
import { login, ADMIN, DEV, DEV2, authHeaders, unwrap, wrappedErr } from './helpers'

async function resetOverlay(page: Page) {
  await login(page, ADMIN)
  const h = await authHeaders(page)
  await page.request.post('/api/menu-visibility/reset', { headers: h })
}

test.afterEach(async ({ browser }) => {
  // Safety net: the overlay is global state shared with later spec files — always wipe it.
  const ctx = await browser.newContext()
  const page = await ctx.newPage()
  await resetOverlay(page)
  await ctx.close()
})

test.describe('菜单可见性（deny-only overlay）', () => {
  test('空覆盖表：快照结构完整、dev 默认菜单不受影响（rbac 兼容前提）', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    const snap = await page.request.get('/api/menu-visibility', { headers: h }).then(unwrap)
    expect(snap.overrides).toEqual([])
    expect(snap.menus.map((m: any) => m.key)).toContain('features')
    // 角色列全集：builtin 组 + admin（与「角色 × 动作矩阵」同域，见 store.MenuVisibilityMatrix 注释）
    expect(snap.roles).toContain('development')
    expect(snap.roles).toContain('admin')
    expect(snap.derived.some((d: any) => d.role === 'development' && d.menu_key === 'features' && d.visible)).toBe(true)

    await login(page, DEV)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await expect(nav).toContainText('缺陷管理') // development 默认可见缺陷管理（feature:read）
    const dev = await authHeaders(page)
    const keys = await page.request
      .get('/api/menus', { headers: dev })
      .then(unwrap)
      .then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).toContain('defects')
    expect(keys).toContain('templates')
  })

  test('隐藏 development×defects+templates：重登后 /api/menus 不含、侧栏无项、深链重定向；取消恢复', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    const put1 = await page.request.put('/api/menu-visibility', {
      headers: h, data: { role: 'development', menu_key: 'defects', hidden: true },
    })
    const put2 = await page.request.put('/api/menu-visibility', {
      headers: h, data: { role: 'development', menu_key: 'templates', hidden: true },
    })
    expect(put1.ok()).toBeTruthy()
    expect(put2.ok()).toBeTruthy()

    // DEV2 = 普通 development 成员（无 lead 组）：hide 覆盖按组生效的对照用户——
    // DEV 本人持 development_lead，templates 经 lead 组仍可见（2026-11-20 模板管理批）。
    await login(page, DEV2)
    const dev = await authHeaders(page)
    const keys = await page.request
      .get('/api/menus', { headers: dev })
      .then(unwrap)
      .then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).not.toContain('defects')
    expect(keys).not.toContain('templates')
    // 侧栏主项消失（缺陷管理 = defects 的 zh 文案）
    const nav = page.getByRole('navigation', { name: '主导航' })
    await expect(nav).not.toContainText('缺陷管理')
    // 隐藏的 settings 分区深链不落不可见项：重定向到通用分区（2026-11-13 §C：general 无权限门槛恒为首项）
    await page.goto('/settings/templates')
    await expect(page).toHaveURL(/\/settings\/general$/)

    // 取消隐藏：DELETE 路径参数式 + PUT hidden=false 清除式，两条恢复路径都验证
    await login(page, ADMIN)
    const h2 = await authHeaders(page)
    expect((await page.request.delete('/api/menu-visibility/development/defects', { headers: h2 })).ok()).toBeTruthy()
    expect((await page.request.put('/api/menu-visibility', {
      headers: h2, data: { role: 'development', menu_key: 'templates', hidden: false },
    })).ok()).toBeTruthy()
    await login(page, DEV)
    const dev2 = await authHeaders(page)
    const keys2 = await page.request
      .get('/api/menus', { headers: dev2 })
      .then(unwrap)
      .then((ms: any[]) => ms.map((m) => m.key))
    expect(keys2).toContain('defects')
    expect(keys2).toContain('templates')
  })

  test('Org 第三 tab 勾选矩阵：逐 cell 即时保存、admin 列锁定、派生不可见 disabled', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/permissions')
    await page.getByRole('tab', { name: '菜单可见性' }).click()
    // 分组头行 + 菜单行渲染（spec §12 分组头 colspan 分隔行；2026-11-19 IA 组名）
    await expect(page.getByText('研发')).toBeVisible()
    await expect(page.getByText('元数据')).toBeVisible()

    // defects 行：admin 列（最后一列）勾选且锁定（is_admin 豁免）
    const defectsRow = page.locator('tr', { hasText: 'defects' })
    await expect(defectsRow).toBeVisible()
    const adminBox = defectsRow.locator('input[type="checkbox"]').last()
    await expect(adminBox).toBeChecked()
    await expect(adminBox).toBeDisabled()

    // llm 行（llm:write 全局判定 dev 不可见）：development 列派生不可见 → disabled
    //（repos 行 2026-11-19 只读可见裁决后 dev 已派生可见，不再作不可见样本）
    const llmRow = page.locator('tr', { hasText: 'llm' })
    await expect(llmRow.locator('input[type="checkbox"]').nth(1)).toBeDisabled()

    // development × defects 取消勾选 → PUT 即时落库（列序 product(0) development(1)…admin(last)）。
    // uncheck 在 change 处理器的异步 PUT 完成前即返回，轮询等待覆盖行出现。
    await defectsRow.locator('input[type="checkbox"]').nth(1).uncheck()
    const h = await authHeaders(page)
    await expect
      .poll(async () => {
        const snap = await page.request.get('/api/menu-visibility', { headers: h }).then(unwrap)
        return snap.overrides.some(
          (o: any) => o.role === 'development' && o.menu_key === 'defects' && o.hidden,
        )
      })
      .toBe(true)
  })

  test('恢复全部默认：POST reset 清空覆盖并恢复 dev 菜单', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    await page.request.put('/api/menu-visibility', { headers: h, data: { role: 'development', menu_key: 'features', hidden: true } })
    await page.request.put('/api/menu-visibility', { headers: h, data: { role: 'testing', menu_key: 'sprints', hidden: true } })
    const before = await page.request.get('/api/menu-visibility', { headers: h }).then(unwrap)
    expect(before.overrides.length).toBe(2)

    // 隐藏先行可见于 dev 侧栏（业务需求 = features 的 zh 文案）
    await login(page, DEV)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await expect(nav.getByRole('link', { name: '业务需求' })).toHaveCount(0)

    await login(page, ADMIN)
    const admin = await authHeaders(page)
    expect((await page.request.post('/api/menu-visibility/reset', { headers: admin })).ok()).toBeTruthy()
    const after = await page.request.get('/api/menu-visibility', { headers: admin }).then(unwrap)
    expect(after.overrides).toEqual([])

    await login(page, DEV)
    const dev = await authHeaders(page)
    const keys = await page.request
      .get('/api/menus', { headers: dev })
      .then(unwrap)
      .then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).toContain('features')
    // reset 后重登：侧栏 UI 同步恢复（链接可见且指向 /features）
    const link = nav.getByRole('link', { name: '业务需求' })
    await expect(link).toBeVisible()
    await expect(link).toHaveAttribute('href', '/features')
  })

  test('写路径防呆：admin 角色拒 400、未知菜单 404、非 matrix:write 403', async ({ page }) => {
    await login(page, DEV)
    const dev = await authHeaders(page)
    expect(
      (await page.request.put('/api/menu-visibility', {
        headers: dev, data: { role: 'development', menu_key: 'features', hidden: true },
      })).status(),
    ).toBe(403)
    expect(
      (await page.request.delete('/api/menu-visibility/development/features', { headers: dev })).status(),
    ).toBe(403)

    await login(page, ADMIN)
    const admin = await authHeaders(page)
    expect(
      (await page.request.put('/api/menu-visibility', {
        headers: admin, data: { role: 'admin', menu_key: 'org', hidden: true },
      })).status(),
    ).toBe(400)
    expect(
      (await page.request.put('/api/menu-visibility', {
        headers: admin, data: { role: 'development', menu_key: 'no-such', hidden: true },
      })).status(),
    ).toBe(404)
    // 被拒请求不得落库
    const snap = await page.request.get('/api/menu-visibility', { headers: admin }).then(unwrap)
    expect(snap.overrides).toEqual([])
  })
})

// 四态契约 + ARIA tabs（review #2/#15 2026-11-15；组织 tab 2026-11-20 重做为双栏树后
// 成员列表变为左栏内联错误态）：users GET 失败此前渲染成空表格；tabs 是裸 button 无
// tablist 语义（Plugins.vue 同页已是 role=tab 范式）。
test.describe('组织架构页四态与 Permissions ARIA tabs', () => {
  test('members 左栏 GET 失败显示错误态而非空列表', async ({ page }) => {
    await login(page, ADMIN)
    await page.route('**/api/users', async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify(wrappedErr('INTERNAL', 'mock users failure')) })
      } else {
        /// bare route.fetch() never fulfills — always hand the response back
        await route.fulfill({ response: await route.fetch() })
      }
    })
    await page.goto('/org')

    const pane = page.getByTestId('org-members-pane')
    await expect(pane.getByText('加载失败')).toBeVisible()
    await expect(pane.getByRole('button', { name: '重试' })).toBeVisible()
    await expect(page.locator('[data-testid^="org-user-row-"]')).toHaveCount(0)
  })

  test('tabs 暴露 tablist/tab/aria-selected 语义', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/permissions')

    const tablist = page.getByRole('tablist')
    await expect(tablist).toBeVisible()
    await expect(tablist.getByRole('tab')).toHaveCount(2)
    await expect(tablist.getByRole('tab', { name: '角色 × 动作矩阵' })).toHaveAttribute('aria-selected', 'true')
    await expect(tablist.getByRole('tab', { name: '菜单可见性' })).toHaveAttribute('aria-selected', 'false')
  })
})

// Roving tabindex focus (final review I-1): ArrowRight must MOVE FOCUS to the newly
// active tab (APG tabs pattern) — not just flip aria-selected with focus stranded on a
// tabindex=-1 button.
test('方向键切换 tab 后焦点跟随移动', async ({ page }) => {
  await login(page, ADMIN)
  await page.goto('/settings/permissions')

  const matrixTab = page.getByRole('tab', { name: '角色 × 动作矩阵' })
  await matrixTab.focus()
  await page.keyboard.press('ArrowRight')
  const menuVisTab = page.getByRole('tab', { name: '菜单可见性' })
  await expect(menuVisTab).toHaveAttribute('aria-selected', 'true')
  await expect(menuVisTab).toBeFocused()
})
