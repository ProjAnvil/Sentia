// Sidebar IA 新增覆盖（spec §2/§6/D4，2026-11-12）：
// 1) collapse rail：≥lg 点收起按钮 → aside w-16 图标态（tooltip/sr-only 文本）→ reload 持久 → Ctrl+B 展开；
// 2) 物料管理组可见性：dev（无 material:write）整组不渲染，project_admin 可见三子项链至 /materials/*；
//    S6 rider：padmin 走 /materials/projects 页面照常渲染（/api/groups 读门 OR 分支放行）；
// 3) 旧深链 /settings/repos → /materials/repos（路由级 redirect，页面照常渲染）；
// 4) rail 态 flyout（§14.1 升级，替代 P0「点组头展开全栏」）：hover 设计管理组图标 → 面板弹出
//    （API 接口/缓存设计 子项）→ 点击子项导航、面板收起；键盘 Tab 聚焦组图标（focus-within 弹出）
//    → Tab 进子项 → Enter 导航。
import { test, expect } from '@playwright/test'
import { login, PM, DEV, PADMIN } from './helpers'

test.describe('侧栏 collapse rail（≥lg，spec §6）', () => {
  test('收起→图标态→reload 持久→Ctrl+B 展开', async ({ page }) => {
    // Playwright 默认视口 1280×720 ≥ lg(64rem)，rail 生效；<lg 走抽屉另一套机制（§13）
    await login(page, PM)
    const aside = page.locator('aside')
    const nav = page.getByRole('navigation', { name: '主导航' })
    await expect(aside).toHaveClass(/\bw-56\b/)

    // 点收起按钮 → w-16 图标态：链接文本转 sr-only、tooltip data-tip 提供悬停名
    await page.getByRole('button', { name: '收起侧栏' }).click()
    await expect(aside).toHaveClass(/\bw-16\b/)
    const first = nav.locator('a').first()
    await expect(first).toHaveAttribute('data-tip', '版本规划')
    await expect(first.locator('span.sr-only')).toHaveText('版本规划')
    // 图标态仍可点：进 /sprints 后 active 项照常高亮
    await first.click()
    await expect(page).toHaveURL(/\/sprints$/)
    // localStorage 持久化（sentia_sidebar_collapsed）
    expect(await page.evaluate(() => localStorage.getItem('sentia_sidebar_collapsed'))).toBe('1')

    // reload 后保持 rail
    await page.reload()
    await expect(aside).toHaveClass(/\bw-16\b/)
    await expect(nav.locator('a').first()).toHaveAttribute('data-tip', '版本规划')

    // Ctrl+B 展开：w-56、文本回到可见 span、持久写回 '0'
    await page.keyboard.press('Control+b')
    await expect(aside).toHaveClass(/\bw-56\b/)
    await expect(nav.getByRole('link', { name: '版本规划', exact: true })).toBeVisible()
    expect(await page.evaluate(() => localStorage.getItem('sentia_sidebar_collapsed'))).toBe('0')
  })
})

test.describe('物料管理组可见性（spec D4：material:write → admin/project_admin）', () => {
  test('dev：整组不渲染', async ({ page }) => {
    await login(page, DEV)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await expect(nav.locator('summary', { hasText: '物料管理' })).toHaveCount(0)
    await expect(nav).not.toContainText('物料管理')
  })

  test('project_admin：组可见，三子项链至 /materials/*', async ({ page }) => {
    await login(page, PADMIN)
    const nav = page.getByRole('navigation', { name: '主导航' })
    // '/' 下无 active 物料子项 → 组初始收起，点开断言子项
    await nav.locator('summary', { hasText: '物料管理' }).click()
    await expect(nav.locator('a[href="/materials/projects"]')).toHaveText('项目管理')
    await expect(nav.locator('a[href="/materials/repos"]')).toHaveText('服务与代码库')
    await expect(nav.locator('a[href="/materials/databases"]')).toHaveText('数据库')
    // 子项可跳转
    await nav.locator('a[href="/materials/repos"]').click()
    await expect(page).toHaveURL(/\/materials\/repos$/)

    // S6 rider（S5 review）：/materials/projects 同时读 /api/projects+/api/groups（归属组下拉），
    // 读门 OR 分支放行 /api/groups 后 padmin 页面照常渲染（无 ErrorState/错误 toast，项目行可见）
    await page.goto('/materials/projects')
    await expect(page).toHaveURL(/\/materials\/projects$/)
    await expect(page.getByRole('cell', { name: 'Jiade 银行微缩系统' })).toBeVisible()
    await expect(page.locator('[role="alert"]')).toHaveCount(0)
  })
})

test('旧深链 /settings/repos 重定向 /materials/repos（sidebar IA §3）', async ({ page }) => {
  await login(page, PM)
  await page.goto('/settings/repos')
  await expect(page).toHaveURL(/\/materials\/repos$/)
  // 页面照常渲染（demo 预置 wealth 等桩库；读路径不限 material:write）
  await expect(page.getByRole('cell', { name: 'wealth' }).first()).toBeVisible()
})

test.describe('rail 态手风琴 flyout（spec §14.1：hover/focus 弹出子菜单面板）', () => {
  test('hover 设计管理图标 → 面板弹出子项 → 点击导航并收起', async ({ page }) => {
    await login(page, PM)
    const aside = page.locator('aside')
    await page.getByRole('button', { name: '收起侧栏' }).click()
    await expect(aside).toHaveClass(/\bw-16\b/)

    // rail 态组图标渲染为 dropdown 触发器（sr-only 文本命名），面板初始隐藏
    const trigger = page.getByRole('button', { name: '设计管理' })
    const panel = page.getByRole('navigation', { name: '主导航' }).locator('.dropdown-content')
    await expect(trigger).toBeVisible()
    await expect(panel).toBeHidden()

    // hover → 纯 CSS(:hover) 弹出：子项可见，且侧栏保持 w-16（不再退出 rail 展开全栏）
    await trigger.hover()
    await expect(panel).toBeVisible()
    await expect(panel.getByRole('link', { name: 'API 接口' })).toBeVisible()
    await expect(panel.getByRole('link', { name: '缓存设计' })).toBeVisible()
    await expect(aside).toHaveClass(/\bw-16\b/)

    // 点击子项 → 导航 /design/cache（platform hardening §3 改名后）；点击处理即 blur（focus-within 收起），鼠标移开 :hover 解除 → 面板收起
    await panel.getByRole('link', { name: '缓存设计' }).click()
    await expect(page).toHaveURL(/\/design\/cache$/)
    await page.mouse.move(1, 1)
    await expect(panel).toBeHidden()
  })

  test('键盘：聚焦组图标 → focus-within 弹出 → Tab 进子项 → Enter 导航', async ({ page }) => {
    await login(page, PM)
    await page.getByRole('button', { name: '收起侧栏' }).click()
    await expect(page.locator('aside')).toHaveClass(/\bw-16\b/)

    // 真实 Tab 序列推进到组触发器（保证 :focus-visible——daisyUI 对非 focus-visible 的聚焦不弹面板；
    // 逐个 Tab 并探测 activeElement，避免对菜单项数量的脆弱计数）
    const trigger = page.getByRole('button', { name: '设计管理' })
    const panel = page.getByRole('navigation', { name: '主导航' }).locator('.dropdown-content')
    for (let i = 0; i < 15 && !(await trigger.evaluate((el) => el === document.activeElement)); i++) {
      await page.keyboard.press('Tab')
    }
    await expect(trigger).toBeFocused()

    // :focus-within → 面板弹出；Tab 进入首个子项（DOM 序紧跟触发器）
    await expect(panel).toBeVisible()
    await page.keyboard.press('Tab')
    const child = panel.getByRole('link', { name: 'API 接口' })
    await expect(child).toBeFocused()

    // Enter → 导航 /apis；点击处理 blur 掉焦点 → 无 hover 时面板随即收起
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/apis$/)
    await expect(panel).toBeHidden()
  })
})
