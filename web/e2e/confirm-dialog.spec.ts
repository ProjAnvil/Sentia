import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('危险确认弹窗（状态推进）', () => {
  test.beforeEach(async ({ page }) => {
    await login(page, PM)
    // enter the demo feature detail from the feature list (no hardcoded id)
    await page.goto('/features')
    await page.getByRole('row', { name: /查看业务需求 F\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()
  })

  async function openAdvanceDialog(page: import('@playwright/test').Page) {
    const select = page.locator('select.select-sm.w-44')
    const optionCount = await select.locator('option').count()
    // state machine finished (released), so no target state is selectable: skip (demo data is draft, normally there is always a next step)
    test.skip(optionCount <= 1, '功能状态已达终点，无可推进目标')
    await select.selectOption({ index: 1 }) // 第一个非占位选项
    await page.getByRole('button', { name: /推进到「/ }).click()
    const dialog = page.locator('dialog.modal[open]')
    await expect(dialog).toBeVisible()
    await expect(dialog).toContainText('状态只能向前推进，完成后无法回退')
    return dialog
  }

  test('打开后焦点在取消键，Esc 关闭且不执行动作', async ({ page }) => {
    // watch advance requests (Esc / cancel paths must not send any)
    const posts: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/advance')) posts.push(r.url())
    })

    const dialog = await openAdvanceDialog(page)
    // focus defaults to Cancel (safe default; Enter does not accidentally confirm a dangerous action)
    await expect(dialog.getByRole('button', { name: '取消' })).toBeFocused()
    // the confirm key uses the danger tone
    await expect(dialog.getByRole('button', { name: '确认推进' })).toHaveClass(/btn-error/)

    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    expect(posts).toEqual([])
  })

  test('点击取消关闭且不执行；确认后动作执行', async ({ page }) => {
    const posts: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/advance')) posts.push(r.url())
    })

    // cancel path
    let dialog = await openAdvanceDialog(page)
    await dialog.getByRole('button', { name: '取消' }).click()
    await expect(dialog).toHaveCount(0)
    expect(posts).toEqual([])

    // confirm path: POST /features/:id/advance is sent + success toast
    dialog = await openAdvanceDialog(page)
    await dialog.getByRole('button', { name: '确认推进' }).click()
    await expect
      .poll(() => posts.length, { message: '确认后应发出 advance 请求' })
      .toBeGreaterThanOrEqual(1)
    await expect(page.locator('.toast').filter({ hasText: /已推进到「/ })).toBeVisible()
    await expect(dialog).toHaveCount(0)
  })
})
