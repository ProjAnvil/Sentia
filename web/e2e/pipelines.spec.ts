import { test, expect } from '@playwright/test'
import { login, PM, tableRows } from './helpers'

// demo seed（internal/demo/demo.go）只预置 feature + workflow run（停在 B1 gate），
// 不创建任何流水线 → 列表恒为空态、统计卡数值恒为 0（POST /pipelines 需冻结 spec，
// demo 数据走不到，故详情页面包屑无数据可进，见 e2e-backfill 报告）。
test.describe('执行流水线', () => {
  test('统计卡：运行中/等审核/今日失败/今日完成四张，数值为纯数字', async ({ page }) => {
    await login(page, PM)
    await page.getByRole('link', { name: '执行流水线', exact: true }).click()
    await expect(page).toHaveURL(/\/pipelines$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('执行流水线')

    // daisyUI stat 卡（Dashboard.vue 同构）：四个 title 各一张，stat-value 恒为数字
    for (const title of ['运行中', '等审核', '今日失败', '今日完成']) {
      const card = page.locator(`.stat:has(.stat-title:text-is("${title}"))`)
      await expect(card).toBeVisible()
      await expect(card.locator('.stat-value')).toHaveText(/^\d+$/)
    }
  })

  test('demo 无流水线：空态文案原样渲染，空态「新建流水线」跳新建页', async ({ page }) => {
    await login(page, PM)
    await page.goto('/pipelines')

    // 无数据行（tableRows 排除空态跨列行），#empty slot（sourceTotal=0 分支）文案原样
    await expect(tableRows(page)).toHaveCount(0)
    const empty = page.locator('table tbody td[colspan="5"]')
    await expect(empty).toContainText(
      '还没有执行流水线——执行流水线把功能的定稿 spec 派发给 Agent，自动完成编码、测试与报告，再人工审核合入。',
    )
    await expect(empty.getByRole('button', { name: '新建流水线' })).toBeVisible()

    // 空态按钮与 toolbar 按钮同效：进入 /pipelines/new
    await empty.getByRole('button', { name: '新建流水线' }).click()
    await expect(page).toHaveURL(/\/pipelines\/new$/)
  })

  test('无效流水线 id：NotFoundState 且「返回流水线列表」回列表', async ({ page }) => {
    await login(page, PM)
    await page.goto('/pipelines/999999')

    // 后端 404 → useAsyncPage notFound → NotFoundState（role=alert，与 FeatureDetail 同构）
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该流水线' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该流水线可能已被删除，或链接不正确。')

    await notFound.getByRole('link', { name: '返回流水线列表' }).click()
    await expect(page).toHaveURL(/\/pipelines$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('执行流水线')
  })
})
