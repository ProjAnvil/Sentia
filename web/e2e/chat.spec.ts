// ChatBot 对话本体（/chat）：此前仅 feature-archive.spec 借 POST /api/chat 断言过检索
// 路径，对话 UI（会话列表/发送/气泡渲染）无 e2e（缺口 G4）。e2e 环境未配 llm.base，
// StreamAsk 走 degraded 分支（检索片段 + citations），足够断言用户气泡与回复气泡的
// 渲染链路（feature-archive.spec 同一前提的先例）。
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
})
