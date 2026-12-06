// ChatBot 对话本体（/chat）：此前仅 feature-archive.spec 借 POST /api/chat 断言过检索
// 路径，对话 UI（会话列表/发送/气泡渲染）无 e2e（缺口 G4）。e2e 环境未配 llm.base，
// StreamAsk 走 degraded 分支（检索片段 + citations），足够断言用户气泡与回复气泡的
// 渲染链路（feature-archive.spec 同一前提的先例）。重写批次（2026-11-19 daisyUI 化）追加
// 引用 badge → 检索 drawer → 记忆 tab 的链路断言。
import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('AI 助手对话（/chat）', () => {
  test('发送问题：用户气泡立即渲染，degraded 回复气泡随后出现', async ({ page }) => {
    await login(page, PM)
    await page.goto('/chat')

    // 会话侧栏与输入区在位。
    await expect(page.getByRole('button', { name: '新会话' })).toBeVisible()
    const box = page.locator('textarea[placeholder*="问点什么"]')
    await expect(box).toBeVisible()

    // 发送：用户气泡（chat-end + primary）先出现；degraded 检索回复（chat-start）随后落位。
    await box.fill('余额查询功能的 spec 是什么？')
    await page.getByRole('button', { name: '发送', exact: true }).click()

    const bubbles = page.locator('.chat-bubble')
    await expect(bubbles.filter({ hasText: '余额查询功能的 spec 是什么？' })).toBeVisible()
    await expect(bubbles.first()).not.toHaveClass(/skeleton/, { timeout: 10_000 })
    // 回复气泡非空：demo 检索路径至少回一段片段或引用。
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

    // degraded 回答必带 citations：badge「引用 N」（N≥1）出现在 assistant 气泡下。
    const badge = page.locator('[data-testid^="chat-cite-badge-"]').last()
    await expect(badge).toBeVisible({ timeout: 15_000 })
    const n = Number((await badge.innerText()).match(/\d+/)?.[0] || 0)
    expect(n).toBeGreaterThanOrEqual(1)

    // badge → 唯一的右面板打开在证据 ledger，且对应行被 aria-current 高亮。
    await badge.click()
    const drawer = page.getByTestId('chat-retrieval-drawer')
    await expect(drawer).toBeVisible()
    await expect(page.getByTestId('chat-evidence-ledger')).toBeVisible()
    await expect(drawer.getByTestId('chat-evidence-toggle')).toHaveAttribute('aria-pressed', 'true')
    await expect(drawer.getByTestId('citation-item')).toHaveCount(n)
    const highlighted = drawer.locator('[data-testid^="chat-evidence-row-"][aria-current="true"]')
    await expect(highlighted).toHaveCount(1)
    await expect(highlighted).toBeVisible()

    // 切到 OFF 才出现引用 / 影响面 / 会话记忆三 tab；记忆仍是空态文案。
    await drawer.getByTestId('chat-evidence-toggle').click()
    await expect(drawer.getByTestId('chat-evidence-toggle')).toHaveAttribute('aria-pressed', 'false')
    await expect(page.getByTestId('chat-evidence-ledger')).toHaveCount(0)
    await expect(drawer.getByRole('tab')).toHaveCount(3)
    await drawer.getByRole('tab', { name: /会话记忆/ }).click()
    await expect(drawer.getByText('会话摘要将在消息超过阈值后生成')).toBeVisible()

    // Esc 关 drawer；消息气泡数不受 drawer 开关影响。
    const bubbleCount = await page.locator('.chat-bubble').count()
    await page.keyboard.press('Escape')
    await expect(drawer).toBeHidden()
    await expect(page.locator('.chat-bubble')).toHaveCount(bubbleCount)
  })
})
