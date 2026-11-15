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

    // <md 子导航：同一 settingsSections aria-label，横向滚动条（overflow-x-auto）而非左栏
    const subNav = page.getByRole('navigation', { name: '设置分区' })
    await expect(subNav).toBeVisible()
    await expect(subNav).toHaveClass(/overflow-x-auto/)
    const links = subNav.getByRole('link')
    await expect.poll(() => links.count(), { message: '子导航应渲染 ≥3 个分区链接' }).toBeGreaterThanOrEqual(3)
    for (let i = 0; i < 3; i++) await expect(links.nth(i)).toBeVisible()

    // 左栏 aside 在 <md 折叠（display:none → 不进入可达树）
    await expect(page.getByRole('navigation', { name: '设置分区' })).toHaveCount(1)

    // 页面不出现横向滚动（内容收敛在 375px 内）
    const scrollWidth = await page.evaluate(() => document.body.scrollWidth)
    expect(scrollWidth).toBeLessThanOrEqual(377)
  })

  test('Chat：<lg 会话栏折叠为顶部 select，切换会话消息区跟随', async ({ page }) => {
    // 造两个会话需要「新会话」入口——先在 lg 视口造数，再缩到 375 验证折叠态
    await page.setViewportSize({ width: 1284, height: 900 })
    await login(page, PM)
    await page.goto('/chat')

    const box = page.locator('textarea[placeholder*="问点什么"]')
    const send = page.getByRole('button', { name: '发送', exact: true })
    // 会话一（标题=首条消息截断 20 字）
    await box.fill('移动端冒烟第一条余额查询')
    await send.click()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第一条余额查询' })).toBeVisible()
    await page.getByRole('button', { name: '新会话' }).click()
    // 会话二
    await box.fill('移动端冒烟第二条支付回调')
    await send.click()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第二条支付回调' })).toBeVisible()

    // 缩到 375：侧栏折叠（新会话入口隐藏），顶部 select 出现且含两个会话
    await page.setViewportSize({ width: 375, height: 667 })
    await expect(page.getByRole('button', { name: '新会话' })).toBeHidden()
    const sel = page.getByRole('combobox', { name: '切换会话' })
    await expect(sel).toBeVisible()
    await expect.poll(() => sel.locator('option').count(), { message: 'select 应列出全部会话' }).toBeGreaterThanOrEqual(2)

    // 切回会话一：消息区跟随（用户气泡出现/对端消失）
    await sel.selectOption({ label: '移动端冒烟第一条余额查询' })
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第一条余额查询' })).toBeVisible()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第二条支付回调' })).toHaveCount(0)

    // 再切会话二：反向同样成立
    await sel.selectOption({ label: '移动端冒烟第二条支付回调' })
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第二条支付回调' })).toBeVisible()
    await expect(page.locator('.chat-end .chat-bubble').filter({ hasText: '移动端冒烟第一条余额查询' })).toHaveCount(0)
  })
})
