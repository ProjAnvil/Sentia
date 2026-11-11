import { test, expect } from '@playwright/test'
import { login, PM, collectPageErrors } from './helpers'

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

    // 设置分区（redirect → 平台集成）
    await page.getByRole('link', { name: '设置', exact: true }).click()
    await expect(page).toHaveURL(/\/settings\/integrations$/)
    await expect(headerTitle).toHaveText('设置')

    // 设置子导航：审计日志
    await page.getByRole('link', { name: '审计日志' }).click()
    await expect(page).toHaveURL(/\/settings\/audit$/)
    await expect(page.getByRole('button', { name: '加载更早的记录' })).toBeVisible()

    // 设置子导航：生成配置（模板）——demo 默认模板可见
    await page.getByRole('link', { name: '生成配置' }).click()
    await expect(page).toHaveURL(/\/settings\/templates$/)
    await expect(page.getByRole('button', { name: '新建模板' })).toBeVisible()
    // 注：每次 serve 启动会把默认模板升级一个版本（sdd_marker 判断的既有行为），
    // 「spec-默认」存在多行版本，用 .first() 定位
    await expect(page.getByRole('cell', { name: 'spec-默认' }).first()).toBeVisible()

    expect(pageErrors, `未捕获的页面错误: ${pageErrors.join('\n')}`).toEqual([])
  })

  test('受保护路由未登录跳转登录页', async ({ page }) => {
    await page.goto('/apis')
    await expect(page).toHaveURL(/\/login$/)
    await expect(page.getByPlaceholder('邮箱')).toBeVisible()
  })
})
