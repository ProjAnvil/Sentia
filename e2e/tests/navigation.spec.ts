import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, PM } from './helpers'

// sidebar menu -> expected URL, header title, content marker
// (sidebar IA batch: development flow group + design management collapsed group + knowledge base + Q&A; menu rename follows i18n rendering,
//    the three material pages are not in the product role menu, so pages.spec covers them by direct access)
const MENU: Array<{ name: string; url: RegExp; title: string; marker: string; markerByLabel?: boolean }> = [
  { name: '版本规划', url: /\/sprints/, title: '版本规划', marker: '新建版本规划' },
  { name: '业务需求', url: /\/features$/, title: '业务需求', marker: '新建业务需求' },
  { name: '系统需求', url: /\/system-requirements$/, title: '系统需求', marker: '微服务筛选', markerByLabel: true },
  { name: '测试用例', url: /\/test-cases$/, title: '测试用例', marker: '新建用例' },
  { name: '缺陷管理', url: /\/defects$/, title: '缺陷管理', marker: '新建缺陷' },
  { name: '发布记录', url: /\/releases$/, title: '发布记录', marker: 'CI Webhook' },
  { name: '工作流', url: /\/workflows$/, title: '工作流', marker: '发起人' },
  { name: 'API 接口', url: /\/apis$/, title: 'API 接口', marker: '新建接口' },
  { name: '缓存设计', url: /\/design\/cache$/, title: '缓存设计', marker: '录入 Key 设计' },
  { name: '数据库设计', url: /\/design\/db$/, title: '数据库设计', marker: '新建数据库设计' },
  { name: '枚举设计', url: /\/design\/enum$/, title: '枚举设计', marker: '新建枚举设计' },
  { name: '知识库', url: /\/knowledge-base$/, title: '知识库', marker: '搜索知识库', markerByLabel: true },
  { name: '聊天', url: /\/chat$/, title: '聊天', marker: '新会话' },
]

test.describe('侧边栏导航', () => {
  test('逐项点击菜单：URL 与内容正确变化', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    // the metadata group (design management / material management items) has been flat since the docs-unification batch, no folding accordion
    for (const item of MENU) {
      await page.locator('aside nav.menu a', { hasText: item.name }).click()
      await expect(page).toHaveURL(item.url)
      await expect(page.locator('header span.font-semibold')).toHaveText(item.title)
      const markerLoc = item.markerByLabel
        ? page.getByLabel(item.marker)
        : page.getByText(item.marker, { exact: false }).first()
      await expect(markerLoc).toBeVisible()
      // Active-state highlight (sidebar IA batch: daisyUI menu-active)
      await expect(page.locator('aside nav.menu a.menu-active')).toContainText(item.name)
    }
    await expectNoErrors(errors)
  })

  test('点击侧栏底部「设置」应进入设置页（通用分区）', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    // settings entry is in the sidebar footer (not in the main nav nav.menu)
    await page.locator('aside').getByRole('link', { name: '设置', exact: true }).click()
    await expect(page).toHaveURL(/\/settings\/general$/)
    // settings section nav (product role sees general/templates/environment probes) + general section content (UI language radio)
    await expect(page.getByRole('link', { name: '环境探测' })).toBeVisible()
    await expect(page.getByText('界面语言')).toBeVisible()
    await expect(page.getByRole('radio', { name: '中文' })).toBeVisible()
    await expectNoErrors(errors)
  })
})
