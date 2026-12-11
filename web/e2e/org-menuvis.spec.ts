// menu visibility management (sidebar IA section 12/D11): deny-only overlay table + Org third tab checkbox matrix.
// existing rbac.spec is built on an empty overlay table (spec section 12 "empty table = 100% current behavior"); this suite uses an afterEach reset fallback,
// ensure specs later in alphabetical order (perception/rbac/sidebar) always see the default state (workers=1 serial).
// deep-link redirect assertions go through settings sections (Settings.vue already has "redirect to first visible section if invisible");
// once the main nav menu item is hidden, the sidebar does not need it; a deep link to the main page still renders, which is the existing B2 policy (read browsing is unrestricted).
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
    // role column universe: builtin groups + admin (same domain as the role x action matrix, see store.MenuVisibilityMatrix comment)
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

    // DEV2 is a plain development member (no lead group): the control user for group-scoped hide overrides;
    // DEV holds development_lead, so templates stay visible through the lead group (2026-11-20 template management batch).
    await login(page, DEV2)
    const dev = await authHeaders(page)
    const keys = await page.request
      .get('/api/menus', { headers: dev })
      .then(unwrap)
      .then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).not.toContain('defects')
    expect(keys).not.toContain('templates')
    // the sidebar main item disappears (defect management = the zh copy for defects)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await expect(nav).not.toContainText('缺陷管理')
    // deep links to hidden settings sections never land on invisible items: redirect to general (2026-11-13 section C: general has no gate and is always first)
    await page.goto('/settings/templates')
    await expect(page).toHaveURL(/\/settings\/general$/)

    // cancel hide: DELETE path-parameter form + PUT hidden=false clear form; both restore paths are verified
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
    // group header row + menu rows render (spec section 12 group header colspan separator; 2026-11-19 IA group names)
    await expect(page.getByText('研发')).toBeVisible()
    await expect(page.getByText('元数据')).toBeVisible()

    // defects row: the admin column (last column) is checked and locked (is_admin exemption)
    const defectsRow = page.locator('tr', { hasText: '缺陷管理' })
    await expect(defectsRow).toBeVisible()
    const adminBox = defectsRow.locator('input[type="checkbox"]').last()
    await expect(adminBox).toBeChecked()
    await expect(adminBox).toBeDisabled()

    // llm row (llm:write is judged globally, so dev cannot see it): the development column derives as hidden -> disabled
    // (after the 2026-11-19 read-only visibility ruling, the repos row derives as visible for dev, so it is no longer an invisible sample)
    const llmRow = page.locator('tr', { hasText: '大模型设置' })
    await expect(llmRow.locator('input[type="checkbox"]').nth(1)).toBeDisabled()

    // development x defects unchecked -> PUT persists immediately (column order product(0) development(1)...admin(last)).
    // uncheck returns before the change handler async PUT completes, so poll until the overlay row appears.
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

    // the hide first becomes visible in the dev sidebar (business requirement = zh copy for features)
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
    // after reset, log in again: the sidebar UI is restored (links visible and pointing to /features)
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
    // a rejected request must not be persisted
    const snap = await page.request.get('/api/menu-visibility', { headers: admin }).then(unwrap)
    expect(snap.overrides).toEqual([])
  })
})

// four-state contract + ARIA tabs (review #2/#15 2026-11-15; the org tab was reworked into a two-column tree on 2026-11-20,
// member list becomes the left-column inline error state): a failed GET /users previously rendered an empty table; tabs were bare buttons with no
// tablist semantics (Plugins.vue on the same page already uses the role=tab pattern).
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
    await expect(tablist.getByRole('tab', { name: '角色权限' })).toHaveAttribute('aria-selected', 'true')
    await expect(tablist.getByRole('tab', { name: '菜单可见性' })).toHaveAttribute('aria-selected', 'false')
  })
})

// Roving tabindex focus (final review I-1): ArrowRight must MOVE FOCUS to the newly
// active tab (APG tabs pattern) — not just flip aria-selected with focus stranded on a
// tabindex=-1 button.
test('方向键切换 tab 后焦点跟随移动', async ({ page }) => {
  await login(page, ADMIN)
  await page.goto('/settings/permissions')

  const matrixTab = page.getByRole('tab', { name: '角色权限' })
  await matrixTab.focus()
  await page.keyboard.press('ArrowRight')
  const menuVisTab = page.getByRole('tab', { name: '菜单可见性' })
  await expect(menuVisTab).toHaveAttribute('aria-selected', 'true')
  await expect(menuVisTab).toBeFocused()
})
