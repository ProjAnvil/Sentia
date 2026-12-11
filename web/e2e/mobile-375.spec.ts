// UIUX-J mobile minimal set (2026-11-15): 375px smoke checks for the two
// structural collapses — Settings' aside becomes a horizontal sub-nav strip
// and Chat's session sidebar becomes a select. FeatureDetail's tabs overflow
// is pure CSS (overflow-x-auto wrapper) and carries no behavior to assert.
import { test, expect } from '@playwright/test'
import { login, ADMIN, PM } from './helpers'

test.use({ viewport: { width: 375, height: 667 } })

test.describe('移动端 375px 冒烟', () => {
  test('Settings：子导航以横向条渲染（≥3 链接可见、无页面级横向滚动）', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/settings/general')

    // <md subnav: same settingsSections aria-label, horizontal scrolling (overflow-x-auto) instead of a left column
    const subNav = page.getByRole('navigation', { name: '设置分区' })
    await expect(subNav).toBeVisible()
    await expect(subNav).toHaveClass(/overflow-x-auto/)
    const links = subNav.getByRole('link')
    await expect.poll(() => links.count(), { message: '子导航应渲染 ≥3 个分区链接' }).toBeGreaterThanOrEqual(3)
    for (let i = 0; i < 3; i++) await expect(links.nth(i)).toBeVisible()

    // the left aside collapses at <md (display:none -> not in the accessibility tree)
    await expect(page.getByRole('navigation', { name: '设置分区' })).toHaveCount(1)

    // the page has no horizontal scrolling (content fits within 375px)
    const scrollWidth = await page.evaluate(() => document.body.scrollWidth)
    expect(scrollWidth).toBeLessThanOrEqual(377)
  })

  test('Chat：<lg 会话栏折叠为顶部 select，切换会话消息区跟随', async ({ page }) => {
    // creating two sessions needs the "New session" entry; create fixtures at the lg viewport first, then shrink to 375 to check the collapsed state
    await page.setViewportSize({ width: 1284, height: 900 })
    await login(page, PM)
    await page.goto('/chat')

    const box = page.locator('textarea[placeholder*="问点什么"]')
    const send = page.getByRole('button', { name: '发送', exact: true })
    // session one (title = first message truncated to 20 chars)
    await box.fill('移动端冒烟第一条余额查询')
    await send.click()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第一条余额查询' })).toBeVisible()
    await page.getByRole('button', { name: '新会话' }).click()
    // session two
    await box.fill('移动端冒烟第二条支付回调')
    await send.click()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第二条支付回调' })).toBeVisible()

    // shrink to 375: sidebar collapses (new-session entry hidden), a top select appears with two sessions
    await page.setViewportSize({ width: 375, height: 667 })
    await expect(page.getByRole('button', { name: '新会话' })).toBeHidden()
    const sel = page.getByRole('combobox', { name: '切换会话' })
    await expect(sel).toBeVisible()
    await expect.poll(() => sel.locator('option').count(), { message: 'select 应列出全部会话' }).toBeGreaterThanOrEqual(2)

    // switch back to session one: the message area follows (user bubble appears / peer disappears)
    await sel.selectOption({ label: '移动端冒烟第一条余额查询' })
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第一条余额查询' })).toBeVisible()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第二条支付回调' })).toHaveCount(0)

    // switch to session two again: the inverse also holds
    await sel.selectOption({ label: '移动端冒烟第二条支付回调' })
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第二条支付回调' })).toBeVisible()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第一条余额查询' })).toHaveCount(0)
  })
})
