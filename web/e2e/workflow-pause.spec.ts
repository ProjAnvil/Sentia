import { test, expect } from '@playwright/test'
import { login, PM } from './helpers'

test.describe('workflow 暂停 / 恢复', () => {
  test('expanded row on /workflows pauses a waiting_gate run and resumes (button + row badge)', async ({ page }) => {
    await login(page, PM)
    await page.goto('/workflows')

    // demo run parks at the B1 gate (waiting_gate) — expanding the row surfaces pause in the action row
    const row = page.locator('[data-testid="wf-run-row"]', { hasText: '对公账户余额查询' })
    await expect(row).toBeVisible()
    await row.locator('[data-testid^="wf-toggle-"]').click()
    // count() does not auto-wait — wait for the action row (it renders once the node fetch lands)
    await expect(row.locator('[data-testid="wf-stage-actions"]')).toBeVisible()

    const pauseBtn = row.getByRole('button', { name: '暂停', exact: true })
    if (!(await pauseBtn.count())) {
      test.skip(true, 'demo 数据中无可暂停的活跃 run（running/waiting_gate）')
    }

    // pause: toast + row status badge + the resume button appears
    await pauseBtn.click()
    await expect(page.locator('.toast').filter({ hasText: /已暂停/ })).toBeVisible()
    await expect(row.getByRole('button', { name: '继续', exact: true })).toBeVisible()
    await expect(pauseBtn).toHaveCount(0)
    await expect(row).toContainText('已暂停')

    // resume: back to waiting_gate, the pause button returns
    await row.getByRole('button', { name: '继续', exact: true }).click()
    await expect(page.locator('.toast').filter({ hasText: /已继续/ })).toBeVisible()
    await expect(row.getByRole('button', { name: '暂停', exact: true })).toBeVisible()
    await expect(row).toContainText('等待审批')
  })
})
