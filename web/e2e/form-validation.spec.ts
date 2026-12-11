import { test, expect } from '@playwright/test'
import { login, DEV } from './helpers'

test.describe('表单校验（useForm 字段级）', () => {
  test('新建接口空提交：字段级错误出现、不发请求、焦点落在首个错误字段', async ({ page }) => {
    await login(page, DEV) // entity:write 才能打开新建弹窗
    await page.goto('/apis')

    // watch submit-type requests (validation failure must not send any)
    const mutations: string[] = []
    page.on('request', (r) => {
      if (r.method() !== 'GET' && r.url().includes('/api/')) mutations.push(`${r.method()} ${r.url()}`)
    })

    await page.getByRole('button', { name: '新建接口' }).click()
    const modal = page.locator('dialog[open]')
    await expect(modal).toBeVisible()
    await expect(modal).toContainText('新建接口')

    // save with name/path empty (submit-on-demand: the button is not disabled, validation runs on click)
    await modal.getByRole('button', { name: '保存' }).click()

    // field-level error (role=alert + aria-describedby wiring)
    await expect(modal.locator('#err-name')).toBeVisible()
    await expect(modal.locator('#err-name')).toHaveText('名称必填')
    await expect(modal.locator('#err-endpoint')).toBeVisible()
    await expect(modal.locator('#err-endpoint')).toHaveText('路径必填')
    // aria-invalid is marked correctly
    await expect(modal.locator('input[aria-invalid="true"]')).toHaveCount(2)

    // focus moves to the first error field (name) for direct correction
    await expect(modal.locator('input[aria-invalid="true"]').first()).toBeFocused()

    // no write request was sent; the dialog stays open for correction
    expect(mutations).toEqual([])
    await expect(modal).toBeVisible()

    // after correction the error clears with input (live revalidation)
    await modal.getByPlaceholder('创建订单').fill('e2e 接口')
    await expect(modal.locator('#err-name')).toHaveCount(0)
  })
})
