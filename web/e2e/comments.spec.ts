// Forum-style comment threads (2026-11-20): every doc detail carries a reply thread —
// business requirement detail bottom section + the DocsView DetailPanel (spec/plan docs, distinct threads).
// Demo seeds: showcase feature carries 2 replies; the main spec doc 1; payment plan 1.
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap } from './helpers'

test.describe('文档评论区（论坛式）', () => {
  test('业务需求详情：种子回帖渲染（markdown 正文）+ 回帖发布', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('row', { name: /行内转账限额管理/ }).click()
    await expect(page.getByRole('heading', { name: /行内转账限额管理/ })).toBeVisible()

    // discussion section at the page bottom renders the seeded thread (oldest first)
    const thread = page.getByTestId('comment-thread')
    await thread.scrollIntoViewIfNeeded()
    await expect(thread).toBeVisible()
    const items = thread.locator('[data-testid^="comment-item-"]')
    await expect(items).toHaveCount(2)
    await expect(items.first()).toContainText('林晓岚')
    await expect(items.first()).toContainText('绿色通道只上浮单笔限额')

    // Post a reply: composer textarea + send → the new floor lands in the thread
    const body = `e2e 回帖 ${Date.now()}`
    await thread.getByTestId('comment-input').fill(body)
    await thread.getByTestId('comment-send').click()
    await expect(items).toHaveCount(3)
    await expect(items.last()).toContainText(body)
    await expect(items.last()).toContainText('林晓岚')
  })

  test('系统需求文档详情：面板内评论区 + 图片附件上传与回显', async ({ page }) => {
    await login(page, PM)
    await page.goto('/system-requirements')
    const row = page.locator('table tbody tr', { hasText: '余额查询与缓存失效' })
      .filter({ hasText: 'core-banking' }).first()
    await row.click()
    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()

    // The spec doc's own thread (1 seeded reply from the architect)
    const thread = panel.getByTestId('comment-thread')
    await expect(thread.locator('[data-testid^="comment-item-"]')).toHaveCount(1)
    await expect(thread).toContainText('沈立群')

    // Upload one image attachment with the reply
    await thread.getByTestId('comment-input').fill('附件回帖：评审截图')
    const chooser = page.waitForEvent('filechooser')
    await thread.getByTestId('comment-attach').click()
    const fc = await chooser
    await fc.setFiles({ name: 'review.png', mimeType: 'image/png', buffer: Buffer.from('%PNG-e2e-attachment') })
    await thread.getByTestId('comment-send').click()
    await expect(thread.locator('[data-testid^="comment-item-"]')).toHaveCount(2)
    const last = thread.locator('[data-testid^="comment-item-"]').last()
    await expect(last).toContainText('附件回帖')
    await expect(last.locator('img')).toHaveCount(1)
  })

  test('任务文档详情：plan 线程与 spec 线程相互独立', async ({ page }) => {
    await login(page, PM)
    await page.goto('/tasks')
    const payRow = page.locator('table tbody tr', { hasText: '转账限额校验' })
      .filter({ hasText: 'payment' }).first()
    await payRow.click()
    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()

    const thread = panel.getByTestId('comment-thread')
    await expect(thread.locator('[data-testid^="comment-item-"]')).toHaveCount(1)
    await expect(thread).toContainText('周明远')
    // the spec thread's content does not leak into the plan thread
    await expect(thread).not.toContainText('TTL 抖动')
  })

  test('作者编辑回帖：正文更新 + 已编辑标记', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const feature = feats.find((f: any) => f.title === '行内转账限额管理')
    const posted = await page.request
      .post(`/api/comments/feature/${feature.id}`, {
        headers: h,
        multipart: { body: '待编辑的回帖' },
      })
      .then(unwrap)
    expect(posted?.id).toBeTruthy()

    await page.goto('/features')
    await page.getByRole('row', { name: /行内转账限额管理/ }).click()
    const thread = page.getByTestId('comment-thread')
    const item = thread.locator(`[data-testid="comment-item-${posted.id}"]`)
    await item.getByTestId(`comment-edit-${posted.id}`).click()
    await item.locator('textarea').fill('编辑后的回帖正文')
    await item.getByTestId(`comment-edit-save-${posted.id}`).click()
    await expect(item).toContainText('编辑后的回帖正文')
    await expect(item).toContainText('已编辑')
  })
})
