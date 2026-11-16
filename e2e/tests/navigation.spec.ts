import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, PM } from './helpers'

// 侧边栏菜单 → 期望 URL、顶栏标题、内容标识
const MENU: Array<{ name: string; url: RegExp; title: string; marker: string }> = [
  { name: '仪表盘', url: /\/$/, title: '仪表盘', marker: '功能总数' },
  { name: '功能（Feature）', url: /\/features$/, title: '功能（Feature）', marker: '新建功能' },
  { name: '项目', url: /\/projects$/, title: '项目', marker: '新建项目' },
  { name: '代码库', url: /\/repos$/, title: '代码库', marker: '接入代码库' },
  { name: 'API 接口', url: /\/apis$/, title: 'API 接口', marker: '新建接口' },
  { name: '数据库', url: /\/databases$/, title: '数据库', marker: '注册数据库' },
  { name: '缓存设计', url: /\/design\/cache$/, title: '缓存设计', marker: '录入 Key 设计' },
  { name: '测试用例', url: /\/test-cases$/, title: '测试用例', marker: '新建用例' },
  { name: '生成模板', url: /\/templates$/, title: '生成模板', marker: '新建模板' },
  { name: '周期', url: /\/sprints$/, title: '周期', marker: '新建迭代' },
  { name: '发布记录', url: /\/releases$/, title: '发布记录', marker: 'CI Webhook' },
  { name: '机器环境', url: /\/probes$/, title: '机器环境', marker: '重新探测' },
  { name: '组织与权限', url: /\/org$/, title: '组织与权限', marker: '邀请人员' },
  { name: '审计日志', url: /\/audit$/, title: '审计日志', marker: '操作人' },
  { name: 'Chatbot', url: /\/chat$/, title: 'Chatbot', marker: '新会话' },
]

test.describe('侧边栏导航', () => {
  test('逐项点击菜单：URL 与内容正确变化', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    for (const item of MENU) {
      await page.locator('aside nav.menu a', { hasText: item.name }).click()
      await expect(page).toHaveURL(item.url)
      await expect(page.locator('header span.font-semibold')).toHaveText(item.title)
      await expect(page.getByText(item.marker, { exact: false }).first()).toBeVisible()
      // 激活态高亮
      await expect(page.locator('aside nav.menu a.active')).toContainText(item.name)
    }
    await expectNoErrors(errors)
  })

  test('点击「设置」菜单应进入设置页', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.locator('aside nav.menu a', { hasText: '设置' }).click()
    await expect(page).toHaveURL(/\/settings$/)
    await expect(page.getByRole('heading', { name: 'LLM 配置' })).toBeVisible()
    await expectNoErrors(errors)
  })
})
