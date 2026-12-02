// 侧栏导航（sidebar IA 2026-11-19：旗舰区 + 产品/研发/测试/运维/元数据 五模块平铺，元数据双子块）。
// 保形断言：nav aria-label 主导航 / header span.font-semibold 标题 / <lg 抽屉（开合+路由收起+同路由收起）/ label[for=nav-drawer]。
import { test, expect } from '@playwright/test'
import { login, PM, DEV, collectPageErrors } from './helpers'

test.describe('侧栏导航', () => {
  test('分组结构：旗舰区置顶（问答/工作流）+ 五模块标签 + 元数据双子块', async ({ page }) => {
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })

    // S4 更名（menu_registry seed + 前端 menuLabel 字典）：迭代→版本规划、功能→业务需求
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
    // 分组标签 li.menu-title（非链接）：五模块 + 元数据（rail 无 sr-only 的可见态）
    const titles = await nav.locator('li.menu-title').allInnerTexts()
    for (const want of ['产品', '研发', '测试', '运维', '元数据']) expect(titles.join('\n')).toContain(want)
    // 元数据双子块头（设计管理/物料管理，非 summary 手风琴——2026-11-19 平铺）
    await expect(nav.locator('[data-testid="nav-sub-design"]')).toBeVisible()
    await expect(nav.locator('[data-testid="nav-sub-materials"]')).toBeVisible()
    // D2：dashboard 菜单下线——主导航不再有「仪表盘」链接（'/' 页面与标题保留）
    await expect(nav.getByRole('link', { name: '仪表盘' })).toHaveCount(0)
  })

  test('主页面跳转 URL/标题正确且无未捕获页面错误', async ({ page }) => {
    const pageErrors = collectPageErrors(page)
    await login(page, PM)
    const headerTitle = page.locator('header span.font-semibold')
    const nav = page.getByRole('navigation', { name: '主导航' })

    // "Sprint" is now labeled "version planning"; the demo seed names the row "版本规划 1".
    await nav.getByRole('link', { name: '版本规划', exact: true }).click()
    await expect(page).toHaveURL(/\/sprints$/)
    await expect(headerTitle).toHaveText('版本规划')
    await expect(page.getByText('版本规划 1')).toBeVisible()

    // 业务需求（原「功能」更名）
    await nav.getByRole('link', { name: '业务需求', exact: true }).click()
    await expect(page).toHaveURL(/\/features$/)
    await expect(headerTitle).toHaveText('业务需求')

    // 元数据·设计管理子块：平铺直链（无手风琴开合）→ API 接口子页
    await nav.getByRole('link', { name: 'API 接口', exact: true }).click()
    await expect(page).toHaveURL(/\/apis$/)
    await expect(headerTitle).toHaveText('API 接口')
    await expect(page.getByPlaceholder('搜索名称 / 路径（全部分组）')).toBeVisible()

    // D2：dashboard 菜单删除后主页入口=logo（aria-label「Sentia 首页」）——点击回 '/'
    await page.getByRole('link', { name: 'Sentia 首页' }).click()
    await expect(page).toHaveURL(/\/$/)
    await expect(headerTitle).toHaveText('仪表盘')

    // 设置入口在侧栏底部区（D6）：默认落点=通用分区（2026-11-13 §C：general 无权限门槛恒为第一项）
    await page.getByRole('link', { name: '设置', exact: true }).click()
    await expect(page).toHaveURL(/\/settings\/general$/)
    await expect(headerTitle).toHaveText('设置')

    expect(pageErrors, `未捕获的页面错误: ${pageErrors.join('\n')}`).toEqual([])
  })

  test('设置子导航按角色显隐（RBAC v2）', async ({ page }) => {
    const pageErrors = collectPageErrors(page)
    await login(page, DEV)
    // dev：项目实体页可见（模板），系统级页（大模型）深链被重定向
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
    // 离开首页：使点击首个菜单链接（版本规划）成为一次真实路由跳转
    await page.goto('/features')
    await expect(page).toHaveURL(/\/features/)

    const nav = page.getByRole('navigation', { name: '主导航' })
    // <lg 抽屉收起：主导航不可见
    await expect(nav).toBeHidden()
    // 点顶栏 ☰ 打开抽屉 → 主导航可见
    await page.locator('header label[for="nav-drawer"]').click()
    await expect(nav).toBeVisible()
    // 点首个菜单链接（版本规划，dashboard 菜单已下线）→ 抽屉自动收起（导航回不可见）且路由已切换
    await nav.getByRole('link', { name: '版本规划', exact: true }).click()
    await expect(nav).toBeHidden()
    await expect(page).toHaveURL(/\/sprints$/)

    // 同路由点击也收起：已在 /sprints 再点「版本规划」，route.fullPath 不变、watch 不触发，
    // 收起只能来自 router-link 上的 @click="drawerOpen = false"（daisyUI 改造修复波新增）
    await page.locator('header label[for="nav-drawer"]').click()
    await expect(nav).toBeVisible()
    await nav.getByRole('link', { name: '版本规划', exact: true }).click()
    await expect(nav).toBeHidden()
    await expect(page).toHaveURL(/\/sprints$/)
  })
})

// 路由 404 兜底（review P1 2026-11-15）：未知地址此前白屏（router 无 catch-all）。
test.describe('路由 404 兜底', () => {
  test('已登录：未知地址渲染 404 页并保留侧栏导航', async ({ page }) => {
    await login(page, PM)
    await page.goto('/no-such-page')
    await expect(page.getByText('页面不存在')).toBeVisible()
    // 渲染在 Layout 内：主导航仍在
    await expect(page.getByRole('navigation', { name: '主导航' })).toBeVisible()
  })

  test('未登录：未知地址被守卫送回 /login', async ({ page }) => {
    await page.goto('/no-such-page')
    await expect(page).toHaveURL(/\/login$/)
  })
})
