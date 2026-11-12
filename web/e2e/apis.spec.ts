import { test, expect } from '@playwright/test'
import { login, PM, tableRows } from './helpers'

test.describe('API 接口页', () => {
  test('搜索框输入过滤列表（防抖后行数变化，清空恢复）', async ({ page }) => {
    await login(page, PM)
    // sidebar IA：API 接口为「设计管理」手风琴子项——先展开分组再点子链接
    await page.getByRole('navigation', { name: '主导航' }).locator('summary', { hasText: '设计管理' }).click()
    await page.getByRole('link', { name: 'API 接口' }).click()
    await expect(page).toHaveURL(/\/apis$/)

    // 分组视图基线：demo 首分组（core-banking）3 条接口
    const rows = tableRows(page)
    await expect(rows.first()).toBeVisible()
    const baseline = await rows.count()
    expect(baseline).toBeGreaterThanOrEqual(2)

    // 输入关键词 → 服务端跨分组搜索（300ms 防抖 + 请求），断言结果收敛到唯一匹配行
    await page.getByPlaceholder('搜索名称 / 路径（全部分组）').fill('网关')
    await expect(page.getByText(/搜索「网关」共 \d+ 条/)).toBeVisible()
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toContainText('网关路由转发')
    // 搜索模式多出「分组」列，可跳回分组视图
    await expect(rows.first()).toContainText('payment')

    // 清空关键词 → 立即回到当前分组视图（不发请求、行数恢复基线）
    await page.getByPlaceholder('搜索名称 / 路径（全部分组）').fill('')
    await expect(page.getByText(/搜索「网关」共 \d+ 条/)).toHaveCount(0)
    await expect(rows).toHaveCount(baseline)
  })
})
