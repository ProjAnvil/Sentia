// Sidebar IA 新增覆盖（spec §2/§6/D4，2026-11-12）：
// 1) collapse rail：≥lg 点收起按钮 → aside w-16 图标态（tooltip/sr-only 文本）→ reload 持久 → Ctrl+B 展开；
// 2) 物料管理组可见性：dev（无 material:write）整组不渲染，project_admin 可见三子项链至 /materials/*；
//    S6 rider：padmin 走 /materials/projects 页面照常渲染（/api/groups 读门 OR 分支放行）；
// 3) 旧深链 /settings/repos → /materials/repos（路由级 redirect，页面照常渲染）。
// 注意：rail 态手风琴无 hover flyout（P0 简化：点组头直接展开全侧栏），不做 flyout 断言。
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
