// Implementation page (dev module) + defect lifecycle (2026-11-19 batch):
// The runs list replaced the per-shard start modal; DEV can open the /implementation/new
// dispatch wizard, while QA (no entity:write) gets a permission explanation instead.
// Defect: QA registers → assigns the developer → developer rejects with a mandatory reason → the
// reason surfaces on the row + detail → reopen → collaboration comment with an image attachment
// (multipart upload), author edit flips the edited marker.
import { test, expect } from '@playwright/test'
import { login, QA, DEV, authHeaders, unwrap, expectToast } from './helpers'

test.describe('实现页（研发模块）', () => {
  test('DEV dispatch entry opens the wizard; QA gets a permission explanation', async ({ page }) => {
    await login(page, DEV)
    const nav = page.getByRole('navigation', { name: '主导航' })
    await nav.getByRole('link', { name: '实现', exact: true }).click()
    await expect(page).toHaveURL(/\/implementation$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('实现')

    // The per-shard start modal was replaced by the project-agnostic dispatch wizard.
    const create = page.getByRole('button', { name: '发起实现' }).first()
    await expect(create).toBeEnabled()
    await expect(create).not.toHaveAttribute('aria-disabled', 'true')
    await create.click()
    await expect(page).toHaveURL(/\/implementation\/new$/)
    await expect(page.getByRole('heading', { name: '发起实现' })).toBeVisible()

    // QA has no entity:write: the entry stays focusable but explains the denial.
    await login(page, QA)
    await page.goto('/implementation')
    const denied = page.getByRole('button', { name: '发起实现' }).first()
    await expect(denied).toHaveAttribute('aria-disabled', 'true')
    await denied.focus()
    await page.keyboard.press('Enter')
    await expectToast(page, '需要「管理物料配置」权限')
  })
})

test.describe('缺陷生命周期（指派/拒绝/协作）', () => {
  test('QA 登记 → 指派开发 → 开发拒绝(必填理由) → 重开 → 评论+图片 → 编辑留痕', async ({ page }) => {
    // ---- fixture: QA registers a defect through the API
    await login(page, QA)
    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
    const jiade = projects.find((p: any) => p.name === 'Jiade 银行微缩系统')
    const features = await page.request.get('/api/features', { headers: h, params: { project_id: jiade.id } }).then(unwrap)
    const feat = (Array.isArray(features) ? features : features.items)[0]
    const created = await page.request.post('/api/defects', {
      headers: h,
      data: {
        title: `lifecycle-e2e-${Date.now()}`, severity: 'major', feature_id: feat.id,
        description: 'e2e 生命周期：指派-拒绝-协作', steps: '打开页面', expected: '正常',
      },
    }).then(unwrap)
    const fid = created.id

    try {
      // ---- detail: assign the developer (development-group picker)
      await page.goto(`/projects/${jiade.key}/defects/${created.key}`)
      await page.locator('[data-testid="defect-assign-btn"]').click()
      const select = page.locator('[data-testid="defect-assign-select"]')
      await expect(select).toBeVisible()
      await select.selectOption({ label: '周明远（dev@jiade.demo）' })
      await page.locator('[data-testid="defect-assign-confirm"]').click()
      await expectToast(page, '已指派给 周明远')
      await expect(page.locator('span[title="被指派人"]')).toContainText('周明远')

      // ---- reject requires a reason: empty keeps confirm disabled, filled succeeds (DEV)
      await login(page, DEV)
      await page.goto(`/projects/${jiade.key}/defects/${created.key}`)
      await page.locator('[data-testid="defect-reject-btn"]').click()
      const reason = page.locator('[data-testid="defect-reject-reason-input"]')
      await expect(reason).toBeVisible()
      await expect(page.locator('[data-testid="defect-reject-confirm"]')).toBeDisabled()
      await reason.fill('无法复现：请补充触发环境与账号角色')
      await page.locator('[data-testid="defect-reject-confirm"]').click()
      await expectToast(page, '缺陷已拒绝')
      // rejected badge + the persisted reason alert
      await expect(page.locator('[data-testid="defect-reject-reason"]')).toContainText('无法复现')
      await expect(page.getByText('已拒绝').first()).toBeVisible()

      // ---- registrant handles the rejection (rejected → open, back in QA's hands)
      await login(page, QA)
      await page.goto(`/projects/${jiade.key}/defects/${created.key}`)
      await page.getByRole('button', { name: '打回重开' }).click()
      await expectToast(page, '已流转到「待处理」')

      // ---- collaboration: comment with an image attachment (multipart) + author edit
      const input = page.locator('[data-testid="defect-comment-input"]')
      await input.fill('补充环境：预发环境 + 柜员账号。截图如下')
      const png = Buffer.from(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
        'base64',
      )
      await page.locator('input[type="file"][accept="image/*"]').setInputFiles({ name: 'shot.png', mimeType: 'image/png', buffer: png })
      await page.locator('[data-testid="defect-comment-send"]').click()
      await expectToast(page, '评论已发送')
      const comment = page.locator('[data-testid^="defect-comment-"]').first()
      await expect(comment).toContainText('补充环境')
      await expect(comment.locator('img[alt="shot.png"]')).toBeVisible()

      // author edit: hover reveals the edit button, save flips the edited marker
      await comment.hover()
      await comment.getByRole('button', { name: '编辑' }).click()
      await comment.locator('textarea').fill('补充环境：预发环境 + 柜员账号（已更新）')
      await comment.getByRole('button', { name: '保存' }).click()
      await expectToast(page, '评论已更新')
      await expect(page.locator('[data-testid^="defect-comment-"]').first()).toContainText('已更新')
      await expect(page.locator('[data-testid^="defect-comment-"]').first().getByText('已编辑')).toBeVisible()
    } finally {
      // No defect-delete endpoint exists (traceability): close the fixture as wont_fix instead
      await page.request
        .post(`/api/defects/${fid}/transition`, { headers: h, data: { to: 'wont_fix' } })
        .catch(() => {})
    }
  })
})
