import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, PM } from './helpers'

// 侧边栏菜单 → 期望 URL、顶栏标题、内容标识
// （sidebar IA 批次：研发流程组 + 设计管理折叠组 + 知识库 + 问答；菜单项改名以 i18n 渲染为准，
//   物料三页不在产品角色菜单中，由 pages.spec 直接访问覆盖）
const MENU: Array<{ name: string; url: RegExp; title: string; marker: string; markerByLabel?: boolean; group?: 'design' }> = [
  { name: '版本规划', url: /\/sprints/, title: '版本规划', marker: '新建迭代' },
  { name: '业务需求', url: /\/features$/, title: '业务需求', marker: '新建功能' },
  { name: '系统需求', url: /\/system-requirements$/, title: '系统需求', marker: 'SR 标题' },
  { name: '测试用例', url: /\/test-cases$/, title: '测试用例', marker: '新建用例' },
  { name: '缺陷管理', url: /\/defects$/, title: '缺陷管理', marker: '新建缺陷' },
  { name: '发布记录', url: /\/releases$/, title: '发布记录', marker: 'CI Webhook' },
  { name: '工作流', url: /\/workflows$/, title: '工作流', marker: '发起人' },
  { name: 'API 接口', url: /\/apis$/, title: 'API 接口', marker: '新建接口', group: 'design' },
  { name: '缓存设计', url: /\/design\/cache$/, title: '缓存设计', marker: '录入 Key 设计', group: 'design' },
  { name: '数据库设计', url: /\/design\/db$/, title: '数据库设计', marker: '新建数据库设计', group: 'design' },
  { name: '枚举设计', url: /\/design\/enum$/, title: '枚举设计', marker: '新建枚举设计', group: 'design' },
  { name: '知识库', url: /\/knowledge-base$/, title: '知识库', marker: '搜索知识库', markerByLabel: true },
  { name: '问答', url: /\/chat$/, title: '问答', marker: '新会话' },
]

test.describe('侧边栏导航', () => {
  test('逐项点击菜单：URL 与内容正确变化', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    let designExpanded = false
    for (const item of MENU) {
      // 设计管理为折叠组（details 手风琴），首次进入其子项前先展开
      if (item.group === 'design' && !designExpanded) {
        await page.locator('aside nav.menu summary', { hasText: '设计管理' }).click()
        designExpanded = true
      }
      await page.locator('aside nav.menu a', { hasText: item.name }).click()
      await expect(page).toHaveURL(item.url)
      await expect(page.locator('header span.font-semibold')).toHaveText(item.title)
      const markerLoc = item.markerByLabel
        ? page.getByLabel(item.marker)
        : page.getByText(item.marker, { exact: false }).first()
      await expect(markerLoc).toBeVisible()
      // 激活态高亮（sidebar IA 批次：daisyUI menu-active）
      await expect(page.locator('aside nav.menu a.menu-active')).toContainText(item.name)
    }
    await expectNoErrors(errors)
  })

  test('点击侧栏底部「设置」应进入设置页（通用分区）', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    // 设置入口在侧栏 footer（不在主导航 nav.menu 中）
    await page.locator('aside').getByRole('link', { name: '设置', exact: true }).click()
    await expect(page).toHaveURL(/\/settings\/general$/)
    // 设置分区导航（产品角色可见 通用/模板/环境探测）+ 通用分区内容（界面语言单选）
    await expect(page.getByRole('link', { name: '环境探测' })).toBeVisible()
    await expect(page.getByText('界面语言')).toBeVisible()
    await expect(page.getByRole('radio', { name: '中文' })).toBeVisible()
    await expectNoErrors(errors)
  })
})
