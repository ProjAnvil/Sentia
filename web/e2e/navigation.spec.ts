import { test, expect } from '@playwright/test'
import { login, PM, DEV, collectPageErrors } from './helpers'

test.describe('侧栏导航', () => {
  test('主页面跳转 URL/标题正确且无未捕获页面错误', async ({ page }) => {
    const pageErrors = collectPageErrors(page)
    await login(page, PM)
    const headerTitle = page.locator('header span.font-semibold')

    // APIs（顶级菜单）
    await page.getByRole('link', { name: 'API 接口', exact: true }).click()
    await expect(page).toHaveURL(/\/apis$/)
    await expect(headerTitle).toHaveText('API 接口')
    await expect(page.getByPlaceholder('搜索名称 / 路径（全部分组）')).toBeVisible()

    // 迭代（顶级菜单）——demo 预置「迭代 1」
    await page.getByRole('link', { name: '迭代', exact: true }).click()
    await expect(page).toHaveURL(/\/sprints$/)
    await expect(headerTitle).toHaveText('迭代')
    await expect(page.getByText('迭代 1')).toBeVisible()

    // 设置分区（RBAC v2：pm=owner 叠加 entity:write/org:write → 首个可见分区=服务与代码库）
    await page.getByRole('link', { name: '设置', exact: true }).click()
    await expect(page).toHaveURL(/\/settings\/repos$/)
    await expect(headerTitle).toHaveText('设置')
    // 首个可见分区 = 服务与代码库：断言 repo 表渲染（demo 预置 wealth 等桩库）
    await expect(page.getByRole('cell', { name: 'wealth' }).first()).toBeVisible()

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
    // 离开首页：使点击首个菜单链接（仪表盘）成为一次真实路由跳转
    await page.goto('/features')
    await expect(page).toHaveURL(/\/features/)

    const nav = page.getByRole('navigation', { name: '主导航' })
    // <lg 抽屉收起：主导航不可见
    await expect(nav).toBeHidden()
    // 点顶栏 ☰ 打开抽屉 → 主导航可见
    await page.locator('header label[for="nav-drawer"]').click()
    await expect(nav).toBeVisible()
    // 点首个菜单链接（仪表盘）→ 抽屉自动收起（导航回不可见）且路由已切换
    await nav.locator('a').first().click()
    await expect(nav).toBeHidden()
    await expect(page).toHaveURL('/')

    // 同路由点击也收起：已在 '/' 再点「仪表盘」，route.fullPath 不变、watch 不触发，
    // 收起只能来自 router-link 上的 @click="drawerOpen = false"（daisyUI 改造修复波新增）
    await page.locator('header label[for="nav-drawer"]').click()
    await expect(nav).toBeVisible()
    await nav.locator('a').first().click()
    await expect(nav).toBeHidden()
    await expect(page).toHaveURL('/')
  })
})
