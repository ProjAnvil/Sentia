// ChatBot conversation body (/chat): previously only feature-archive.spec asserted retrieval via POST /api/chat
// path; the conversation UI (session list / send / bubble rendering) has no e2e (gap G4). The e2e environment has no llm.base,
// StreamAsk takes the degraded branch (retrieved fragments + citations), enough to assert the user bubble and reply bubble
// rendering chain (precedent of the same precondition in feature-archive.spec). The rewrite batch (2026-11-19 daisyUI) added
// chain assertion: citation badge -> retrieval drawer -> memory tab.
import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('AI 助手对话（/chat）', () => {
  test('发送问题：用户气泡立即渲染，degraded 回复气泡随后出现', async ({ page }) => {
    await login(page, PM)
    await page.goto('/chat')

    // the session sidebar and input area are present.
    await expect(page.getByRole('button', { name: '新会话' })).toBeVisible()
    const box = page.locator('textarea[placeholder*="问点什么"]')
    await expect(box).toBeVisible()

    // send: the user bubble (chat-end + primary) appears first; the degraded retrieval reply (chat-start) lands afterwards.
    await box.fill('余额查询功能的 spec 是什么？')
    await page.getByRole('button', { name: '发送', exact: true }).click()

    const bubbles = page.locator('.chat-bubble')
    await expect(bubbles.filter({ hasText: '余额查询功能的 spec 是什么？' })).toBeVisible()
    await expect(bubbles.first()).not.toHaveClass(/skeleton/, { timeout: 10_000 })
    // reply bubble is non-empty: the demo retrieval path returns at least one fragment or citation.
    await expect
      .poll(async () => page.locator('.chat-start .chat-bubble').allInnerTexts().then((ts) => ts.join('').trim().length), {
        timeout: 15_000,
        message: 'degraded 回复气泡应渲染非空内容',
      })
      .toBeGreaterThan(0)
  })

  test('引用 badge 打开证据 ledger 并高亮；关闭证据后三 tab 可达，Esc 关闭', async ({ page }) => {
    await login(page, PM)
    await page.goto('/chat')
    const box = page.locator('textarea[placeholder*="问点什么"]')
    await box.fill('余额查询功能的 spec 是什么？')
    await page.getByRole('button', { name: '发送', exact: true }).click()

    // degraded answers must carry citations: a "citations N" badge (N>=1) appears under the assistant bubble.
    const badge = page.locator('[data-testid^="chat-cite-badge-"]').last()
    await expect(badge).toBeVisible({ timeout: 15_000 })
    const n = Number((await badge.innerText()).match(/\d+/)?.[0] || 0)
    expect(n).toBeGreaterThanOrEqual(1)

    // badge -> the only right panel opens on the evidence ledger, and the matching row is highlighted with aria-current.
    await badge.click()
    const drawer = page.getByTestId('chat-retrieval-drawer')
    await expect(drawer).toBeVisible()
    await expect(page.getByTestId('chat-evidence-ledger')).toBeVisible()
    await expect(drawer.getByTestId('chat-evidence-toggle')).toHaveAttribute('aria-pressed', 'true')
    await expect(drawer.getByTestId('citation-item')).toHaveCount(n)
    const highlighted = drawer.locator('[data-testid^="chat-evidence-row-"][aria-current="true"]')
    await expect(highlighted).toHaveCount(1)
    await expect(highlighted).toBeVisible()

    // only when switched to OFF do the citations / impact / session memory tabs appear; memory still shows the empty-state copy.
    await drawer.getByTestId('chat-evidence-toggle').click()
    await expect(drawer.getByTestId('chat-evidence-toggle')).toHaveAttribute('aria-pressed', 'false')
    await expect(page.getByTestId('chat-evidence-ledger')).toHaveCount(0)
    await expect(drawer.getByRole('tab')).toHaveCount(3)
    await drawer.getByRole('tab', { name: /会话记忆/ }).click()
    await expect(drawer.getByText('会话摘要将在消息超过阈值后生成')).toBeVisible()

    // Esc closes the drawer; the message bubble count is unaffected by drawer toggling.
    const bubbleCount = await page.locator('.chat-bubble').count()
    await page.keyboard.press('Escape')
    await expect(drawer).toBeHidden()
    await expect(page.locator('.chat-bubble')).toHaveCount(bubbleCount)
  })
})
