// Role boards use business stages; detailed status lives on the linked entity.
import { test, expect } from '@playwright/test'
import { login, PM, DEV, QA, authHeaders, unwrap } from './helpers'

test.describe('组内多角色看板（/kanban）', () => {
  test('PM 视角：按产品需求展示五个交付阶段，点击跳需求详情', async ({ page }) => {
    await login(page, PM)
    await page.goto('/kanban')

    // product group single view: no tabs, title shown directly.
    await expect(page.getByTestId('kanban-page')).toBeVisible()
    await expect(page.getByTestId('kanban-tab-dev')).toHaveCount(0)

    await expect(page.locator('section > header > span:first-child')).toHaveText(['未启动', '开发', '测试', '环境验收', '发布完成'])
    const card = page.getByTestId('kanban-col-development').locator('[data-testid^="kanban-card-F"]').first()
    await card.click()
    await expect(page).toHaveURL(/\/projects\/P\d+\/features\/F\d+/)
  })

  test('DEV 视角：用设计、开发、已完成归类；只看我的保留已指派卡', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/kanban')

    // the dev lead lands on the dev board by default and sees both dev+qa tabs (development also holds qa).
    await expect(page.getByTestId('kanban-tab-qa')).toBeVisible()

    await expect(page.locator('section > header > span:first-child')).toHaveText(['设计', '开发', '已完成'])
    const design = page.getByTestId('kanban-col-design')
    await expect(design.getByTestId('kanban-card-SR0001')).toBeVisible()
    await page.getByTestId('kanban-mine').check()
    await expect(page).toHaveURL(/\/kanban\?view=dev&mine=1/)
    await expect(design.getByTestId('kanban-card-SR0001')).toHaveCount(0)
    await expect(design.locator('[data-testid^="kanban-card-SR"]')).not.toHaveCount(0)
  })

  test('运维视角：从发布准备打开版本详情', async ({ page }) => {
    await login(page, { email: 'ops@jiade.demo', password: 'demo123' })
    await page.goto('/kanban')
    await expect(page.locator('section > header > span:first-child')).toHaveText(['发布准备', '待发布', '发布中', '已发布'])
    await page.getByTestId('kanban-col-preparing').getByRole('button').first().click()
    await expect(page).toHaveURL(/\/releases\?.*release=RL\d+/)
  })

  test('QA 视角：API 造 open 缺陷后落「待处理」列，卡片跳缺陷详情', async ({ page }) => {
    await login(page, QA)
    const headers = await authHeaders(page)

    // the defect is attached to the demo feature (anchor required); rerun tolerant: duplicate titles allowed, assert only presence in the column.
    const feats = await page.request.get('/api/features', { headers }).then(unwrap)
    expect(feats.length).toBeGreaterThan(0)
    const created = await page.request.post('/api/defects', {
      headers,
      data: {
        title: `kanban-e2e open 缺陷 ${Date.now()}`,
        severity: 'major',
        feature_id: feats[0].id,
        description: 'e2e seeded',
        preconditions: '-',
        steps: '-',
        expected: '-',
      },
    })
    expect(created.ok()).toBeTruthy()

    await page.goto('/kanban?view=qa')
    await expect(page.locator('section > header > span:first-child')).toHaveText(['待测试', '测试中', '待回归', '已通过'])
    await expect(page.getByTestId('kanban-col-passed').getByRole('button').first()).toContainText('通过')
    await page.getByRole('button', { name: '缺陷', exact: true }).click()
    await expect(page).toHaveURL(/defects=1/)
    const open = page.getByTestId('kanban-col-open')
    await expect(page.locator('section > header > span:first-child')).toHaveText(['待处理', '修复中', '待验证', '已关闭'])
    await expect(open).toBeVisible()
    await expect(open.locator('[data-testid^="kanban-card-DF"]')).not.toHaveCount(0)

    // card jump -> nested defect detail route.
    await open.locator('[data-testid^="kanban-card-DF"]').first().click()
    await expect(page).toHaveURL(/\/projects\/P\d+\/defects\/DF\d+/)
  })
})
