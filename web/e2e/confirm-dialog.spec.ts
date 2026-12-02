import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('危险确认弹窗（状态推进）', () => {
  test.beforeEach(async ({ page }) => {
    await login(page, PM)
    // 从功能列表进入 demo 功能详情（不硬编码 id）
    await page.goto('/features')
    await page.getByRole('row', { name: /查看业务需求 F\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()
  })

  async function openAdvanceDialog(page: import('@playwright/test').Page) {
    const select = page.locator('select.select-sm.w-44')
    const optionCount = await select.locator('option').count()
    // 状态机走完（released）后无目标状态可选：跳过（demo 数据为 draft，正常总有下一步）
    test.skip(optionCount <= 1, '功能状态已达终点，无可推进目标')
    await select.selectOption({ index: 1 }) // 第一个非占位选项
    await page.getByRole('button', { name: /推进到「/ }).click()
    const dialog = page.locator('dialog.modal[open]')
    await expect(dialog).toBeVisible()
    await expect(dialog).toContainText('状态只能向前推进，完成后无法回退')
    return dialog
  }

  test('打开后焦点在取消键，Esc 关闭且不执行动作', async ({ page }) => {
    // 监听推进请求（Esc/取消路径均不得发出）
    const posts: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/advance')) posts.push(r.url())
    })

    const dialog = await openAdvanceDialog(page)
    // 焦点默认落在「取消」（安全默认，回车不会误确认危险操作）
    await expect(dialog.getByRole('button', { name: '取消' })).toBeFocused()
    // 确认键是危险色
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

    // 取消路径
    let dialog = await openAdvanceDialog(page)
    await dialog.getByRole('button', { name: '取消' }).click()
    await expect(dialog).toHaveCount(0)
    expect(posts).toEqual([])

    // 确认路径：POST /features/:id/advance 发出 + 成功 toast
    dialog = await openAdvanceDialog(page)
    await dialog.getByRole('button', { name: '确认推进' }).click()
    await expect
      .poll(() => posts.length, { message: '确认后应发出 advance 请求' })
      .toBeGreaterThanOrEqual(1)
    await expect(page.locator('.toast').filter({ hasText: /已推进到「/ })).toBeVisible()
    await expect(dialog).toHaveCount(0)
  })
})
