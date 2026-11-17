import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('workflow 暂停 / 恢复', () => {
  test('暂停 waiting_gate 的 run 后可恢复（三重呈现：按钮/徽标/警示条）', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('row', { name: /查看功能 F\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()
    await expect(page.getByText('Workflow 运行')).toBeVisible()
    // 先等 run 列表渲染完成，再判定是否存在可暂停的活跃 run（run 列表按 key 展示 WR\d+）
    await expect(page.getByText(/^WR\d+$/).first()).toBeVisible()

    const pauseBtn = page.getByRole('button', { name: '暂停', exact: true })
    if (!(await pauseBtn.count())) {
      test.skip(true, 'demo 数据中无可暂停的活跃 run（running/waiting_gate）')
    }

    // 暂停：toast + 状态徽标 + 面板警示条 + 恢复按钮出现
    await pauseBtn.click()
    await expect(page.locator('.toast').filter({ hasText: /已暂停，可随时恢复/ })).toBeVisible()
    await expect(page.getByRole('button', { name: '恢复', exact: true })).toBeVisible()
    await expect(pauseBtn).toHaveCount(0)
    await expect(page.getByText(/已手动暂停：节点进度保留/)).toBeVisible()

    // 恢复：回到 waiting_gate，暂停按钮回归，警示条消失
    await page.getByRole('button', { name: '恢复', exact: true }).click()
    await expect(page.locator('.toast').filter({ hasText: /已恢复，从断点继续/ })).toBeVisible()
    await expect(pauseBtn).toBeVisible()
    await expect(page.getByText(/已手动暂停：节点进度保留/)).toHaveCount(0)
  })
})
