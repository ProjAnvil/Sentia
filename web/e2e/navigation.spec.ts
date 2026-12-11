// sidebar navigation (sidebar IA 2026-11-19: flagship area + product/dev/test/ops/metadata five flat modules, metadata has two sub-blocks).
// shape assertions: nav aria-label main nav / header span.font-semibold title / <lg drawer (open+close+route collapse+same-route collapse) / label[for=nav-drawer].
import { test, expect } from '@playwright/test'
import { login, PM, DEV, collectPageErrors } from './helpers'

test.describe('侧栏导航', () => {
  test('分组结构：旗舰区置顶（问答/工作流）+ 五模块标签 + 元数据双子块', async ({ page }) => {
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })

    // S4 rename (menu_registry seed + frontend menuLabel dictionary): sprint -> version planning, feature -> business requirement
    await expect(nav.getByRole('link', { name: '版本规划', exact: true })).toBeVisible()
    await expect(nav.getByRole('link', { name: '业务需求', exact: true })).toBeVisible()
    await expect(nav.getByRole('link', { name: '迭代', exact: true })).toHaveCount(0)

    // Flagship links come first (chat, workflows), then the five modules and metadata sub-blocks.
    const texts = await nav.evaluate((el) => Array.from(el.querySelectorAll('a')).map((a) => (a.textContent || '').trim()))
    expect(texts[0]).toBe('聊天')
    expect(texts[1]).toBe('工作流')
    for (const want of ['版本规划', '业务需求', '系统需求', '任务', '测试用例', '缺陷管理', '发布记录', 'API 接口', '服务与代码库', '知识库']) {
      expect(texts).toContain(want)
    }
    // group labels li.menu-title (not links): five modules + metadata (visible state of rail without sr-only)
    const titles = await nav.locator('li.menu-title').allInnerTexts()
    for (const want of ['产品', '研发', '测试', '运维', '元数据']) expect(titles.join('\n')).toContain(want)
    // metadata two-block headers (design management / material management, not a summary accordion; 2026-11-19 flat layout)
    await expect(nav.locator('[data-testid="nav-sub-design"]')).toBeVisible()
    await expect(nav.locator('[data-testid="nav-sub-materials"]')).toBeVisible()
    // D2: dashboard menu retired; the main nav no longer has a dashboard link (the / page and title remain)
    await expect(nav.getByRole('link', { name: '仪表盘' })).toHaveCount(0)
  })

  test('主页面跳转 URL/标题正确且无未捕获页面错误', async ({ page }) => {
    const pageErrors = collectPageErrors(page)
    await login(page, PM)
    const headerTitle = page.locator('header span.font-semibold')
    const nav = page.getByRole('navigation', { name: '主导航' })

    // "Sprint" is now labeled "version planning"; the demo seed names the row "version planning 1".
    await nav.getByRole('link', { name: '版本规划', exact: true }).click()
    await expect(page).toHaveURL(/\/sprints$/)
    await expect(headerTitle).toHaveText('版本规划')
    await expect(page.getByText('版本规划 1')).toBeVisible()

    // business requirements (renamed from "features")
    await nav.getByRole('link', { name: '业务需求', exact: true }).click()
    await expect(page).toHaveURL(/\/features$/)
    await expect(headerTitle).toHaveText('业务需求')

    // metadata / design management sub-block: flat direct links (no accordion) -> API interface subpage
    await nav.getByRole('link', { name: 'API 接口', exact: true }).click()
    await expect(page).toHaveURL(/\/apis$/)
    await expect(headerTitle).toHaveText('API 接口')
    await expect(page.getByPlaceholder('搜索名称 / 路径（全部分组）')).toBeVisible()

    // D2: after removing the dashboard menu, the home entry is the logo (aria-label "Sentia home"); clicking returns to /
    await page.getByRole('link', { name: 'Sentia 首页' }).click()
    await expect(page).toHaveURL(/\/$/)
    await expect(headerTitle).toHaveText('仪表盘')

    // settings entry is in the sidebar footer area (D6): default landing is the general section (2026-11-13 section C: general has no permission gate and is always first)
    await page.getByRole('link', { name: '设置', exact: true }).click()
    await expect(page).toHaveURL(/\/settings\/general$/)
    await expect(headerTitle).toHaveText('设置')

    expect(pageErrors, `未捕获的页面错误: ${pageErrors.join('\n')}`).toEqual([])
  })

  test('设置子导航按角色显隐（RBAC v2）', async ({ page }) => {
    const pageErrors = collectPageErrors(page)
    await login(page, DEV)
    // dev: project entity pages are visible (templates), system-level pages (LLM) deep links are redirected
    await page.goto('/settings/templates')
    await expect(page.getByRole('button', { name: '新建模板' })).toBeVisible()
    await expect(page.getByRole('cell', { name: 'Spec Default' }).first()).toBeVisible()
    await page.goto('/settings/integrations')
    await page.waitForTimeout(500)
    expect(page.url()).not.toContain('/settings/integrations')
    expect(pageErrors, `未捕获的页面错误: ${pageErrors.join('\n')}`).toEqual([])
  })

  test('受保护路由未登录跳转登录页', async ({ page }) => {
    await page.goto('/apis')
    await expect(page).toHaveURL(/\/login$/)
    await expect(page.getByPlaceholder('邮箱')).toBeVisible()
  })

  test('移动端（375×812）抽屉导航开合与路由自动收起', async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await login(page, PM)
    // leave the home page: make clicking the first menu link (version planning) a real route transition
    await page.goto('/features')
    await expect(page).toHaveURL(/\/features/)

    const nav = page.getByRole('navigation', { name: '主导航' })
    // <lg drawer collapses: the main nav is hidden
    await expect(nav).toBeHidden()
    // click the top bar hamburger to open the drawer -> main nav visible
    await page.locator('header label[for="nav-drawer"]').click()
    await expect(nav).toBeVisible()
    // click the first menu link (version planning; dashboard menu retired) -> drawer auto-collapses (nav hidden again) and the route changed
    await nav.getByRole('link', { name: '版本规划', exact: true }).click()
    await expect(nav).toBeHidden()
    await expect(page).toHaveURL(/\/sprints$/)

    // clicking the same route also collapses: on /sprints, click "version planning" again; route.fullPath is unchanged so watch does not fire,
    // collapsing can only come from @click="drawerOpen = false" on the router-link (added by the daisyUI fix wave)
    await page.locator('header label[for="nav-drawer"]').click()
    await expect(nav).toBeVisible()
    await nav.getByRole('link', { name: '版本规划', exact: true }).click()
    await expect(nav).toBeHidden()
    await expect(page).toHaveURL(/\/sprints$/)
  })
})

// route 404 fallback (review P1 2026-11-15): unknown addresses previously showed a blank screen (router had no catch-all).
test.describe('路由 404 兜底', () => {
  test('已登录：未知地址渲染 404 页并保留侧栏导航', async ({ page }) => {
    await login(page, PM)
    await page.goto('/no-such-page')
    await expect(page.getByText('页面不存在')).toBeVisible()
    // rendered inside Layout: the main nav is still present
    await expect(page.getByRole('navigation', { name: '主导航' })).toBeVisible()
  })

  test('未登录：未知地址被守卫送回 /login', async ({ page }) => {
    await page.goto('/no-such-page')
    await expect(page).toHaveURL(/\/login$/)
  })
})
