// Sidebar IA (2026-11-19 ruling) coverage:
// 1) collapse rail: >=lg click collapse -> aside w-16 icon state (tooltip/sr-only text) -> reload persists -> Ctrl+B expands;
//    flagship area (Q&A/workflow) pinned to top, first link is Q&A;
// 2) metadata module visibility: dev (no material:write) is read-only visible via feature:read (three material sub-block links +
//    design sub-block); project_admin also sees the three child links to /materials/* via the material:write OR branch;
//    S6 rider: padmin renders /materials/projects normally (the /api/groups read-gate OR branch allows it);
// 3) legacy deep link /settings/repos -> /materials/repos (route-level redirect, page renders normally);
// 4) rail-state flyout (section 14.1 shape reused, one metadata group with two sub-blocks): hover the metadata icon -> panel opens
//    (children of the design/material sub-blocks) -> click a child to navigate and collapse the panel; keyboard Tab focuses the group icon (focus-within popup)
//    -> Tab into a child -> Enter navigates.
import { test, expect } from '@playwright/test'
import { login, PM, DEV, PADMIN } from './helpers'

test.describe('侧栏 collapse rail（≥lg，spec §6）', () => {
  test('收起→图标态→reload 持久→Ctrl+B 展开（旗舰区置顶）', async ({ page }) => {
    // Playwright default viewport 1280x720 >= lg(64rem), so the rail applies; <lg uses the drawer mechanism (section 13)
    await login(page, PM)
    const nav = page.getByRole('navigation', { name: '主导航' })
    // The chat page adds its own <aside>; scope the rail assertion to the layout
    // sidebar that actually owns the main navigation.
    const aside = nav.locator('xpath=ancestor::aside').first()
    await expect(aside).toHaveClass(/\bw-56\b/)

    // Collapse to the icon rail: link text becomes sr-only and data-tip supplies the hover name.
    // The flagship chat link is first, ahead of the five modules.
    await page.getByRole('button', { name: '收起侧栏' }).click()
    await expect(aside).toHaveClass(/\bw-16\b/)
    const first = nav.locator('a').first()
    await expect(first).toHaveAttribute('data-tip', '聊天')
    await expect(first.locator('span.sr-only')).toHaveText('聊天')
    // the icon state is still clickable: enter /chat as usual
    await first.click()
    await expect(page).toHaveURL(/\/chat$/)
    // localStorage persistence (sentia_sidebar_collapsed)
    expect(await page.evaluate(() => localStorage.getItem('sentia_sidebar_collapsed'))).toBe('1')

    // rail state persists after reload
    await page.reload()
    await expect(aside).toHaveClass(/\bw-16\b/)
    await expect(nav.locator('a').first()).toHaveAttribute('data-tip', '聊天')

    // Ctrl+B expands: w-56, text returns to a visible span, persists as 0
    await page.keyboard.press('Control+b')
    await expect(aside).toHaveClass(/\bw-56\b/)
    await expect(nav.getByRole('link', { name: '聊天', exact: true })).toBeVisible()
    expect(await page.evaluate(() => localStorage.getItem('sentia_sidebar_collapsed'))).toBe('0')
  })
})

test.describe('元数据模块可见性（2026-11-19 只读可见裁决）', () => {
  test('dev（无 material:write）：物料子块只读可见', async ({ page }) => {
    await login(page, DEV)
    const nav = page.getByRole('navigation', { name: '主导航' })
    // metadata group header + material management sub-block header + three material links all render (feature:read read-only visible)
    await expect(nav).toContainText('元数据')
    await expect(nav).toContainText('物料管理')
    await expect(nav.locator('a[href="/materials/repos"]')).toHaveText('服务与代码库')
    await expect(nav.locator('a[href="/materials/databases"]')).toHaveText('数据库')
    // the design sub-block is visible for the same group
    await expect(nav.locator('a[href="/apis"]')).toHaveText('API 接口')
    // child items can be opened (read-only page + top read-only hint bar)
    await nav.locator('a[href="/materials/repos"]').click()
    await expect(page).toHaveURL(/\/materials\/repos$/)
    await expect(page.locator('[data-testid="readonly-banner"]')).toBeVisible()
  })

  test('project_admin：material:write OR 分支可见，三子项链至 /materials/*', async ({ page }) => {
    await login(page, PADMIN)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await expect(nav.locator('a[href="/materials/projects"]')).toHaveText('项目管理')
    await expect(nav.locator('a[href="/materials/repos"]')).toHaveText('服务与代码库')
    await expect(nav.locator('a[href="/materials/databases"]')).toHaveText('数据库')

    // S6 rider (S5 review): /materials/projects also reads /api/projects + /api/groups (owning-group dropdown),
    // the read-gate OR branch allows /api/groups, so the padmin page renders normally (no ErrorState / error toast, project rows visible)
    await nav.locator('a[href="/materials/projects"]').click()
    await expect(page).toHaveURL(/\/materials\/projects$/)
    await expect(page.getByRole('cell', { name: 'Jiade 银行微缩系统', exact: true })).toBeVisible()
    await expect(page.locator('[role="alert"]')).toHaveCount(0)
    // padmin holds material:write -> no read-only hint bar
    await expect(page.locator('[data-testid="readonly-banner"]')).toHaveCount(0)
  })
})

test('旧深链 /settings/repos 重定向 /materials/repos（sidebar IA §3）', async ({ page }) => {
  await login(page, PM)
  await page.goto('/settings/repos')
  await expect(page).toHaveURL(/\/materials\/repos$/)
  // the page renders normally (demo seeds stub repos such as wealth; the read path is not limited by material:write)
  await expect(page.getByRole('cell', { name: 'wealth' }).first()).toBeVisible()
})

test.describe('rail 态元数据 flyout（§14.1 形状：hover/focus 弹出双子块面板）', () => {
  test('hover 元数据图标 → 面板弹出双子块子项 → 点击导航并收起', async ({ page }) => {
    await login(page, PM)
    const aside = page.locator('aside')
    await page.getByRole('button', { name: '收起侧栏' }).click()
    await expect(aside).toHaveClass(/\bw-16\b/)

    // in rail state, group icons render as dropdown triggers (named by sr-only text), panel hidden initially
    const trigger = page.getByRole('button', { name: '元数据' })
    const panel = page.getByRole('navigation', { name: '主导航' }).locator('.dropdown-content')
    await expect(trigger).toBeVisible()
    await expect(panel).toBeHidden()

    // hover -> pure CSS(:hover) popup: the two sub-block children are visible and the sidebar stays w-16
    await trigger.hover()
    await expect(panel).toBeVisible()
    await expect(panel.getByRole('link', { name: 'API 接口' })).toBeVisible()
    await expect(panel.getByRole('link', { name: '缓存设计' })).toBeVisible()
    await expect(panel.getByRole('link', { name: '服务与代码库' })).toBeVisible()
    await expect(aside).toHaveClass(/\bw-16\b/)

    // click a child -> navigate to /design/cache; moving the mouse away removes :hover -> panel collapses
    await panel.getByRole('link', { name: '缓存设计' }).click()
    await expect(page).toHaveURL(/\/design\/cache$/)
    await page.mouse.move(1, 1)
    await expect(panel).toBeHidden()
  })

  test('键盘：聚焦组图标 → focus-within 弹出 → Tab 进子项 → Enter 导航', async ({ page }) => {
    await login(page, PM)
    await page.getByRole('button', { name: '收起侧栏' }).click()
    await expect(page.locator('aside')).toHaveClass(/\bw-16\b/)

    // real Tab sequence advances to the group trigger (guarantees :focus-visible; daisyUI does not open the panel for non-focus-visible focus;
    // Tab through each item and probe activeElement, to avoid a fragile count of menu items)
    const trigger = page.getByRole('button', { name: '元数据' })
    const panel = page.getByRole('navigation', { name: '主导航' }).locator('.dropdown-content')
    for (let i = 0; i < 15 && !(await trigger.evaluate((el) => el === document.activeElement)); i++) {
      await page.keyboard.press('Tab')
    }
    await expect(trigger).toBeFocused()

    // :focus-within -> panel opens; Tab enters the first child (DOM order follows the trigger)
    await expect(panel).toBeVisible()
    await page.keyboard.press('Tab')
    const child = panel.getByRole('link', { name: 'API 接口' })
    await expect(child).toBeFocused()

    // Enter -> navigate to /apis; the click handler blurs focus -> the panel collapses when there is no hover
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/apis$/)
    await expect(panel).toBeHidden()
  })
})
