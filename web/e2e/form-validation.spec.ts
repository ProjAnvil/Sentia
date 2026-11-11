import { test, expect } from '@playwright/test'
import { login, DEV } from './helpers'

test.describe('表单校验（useForm 字段级）', () => {
  test('新建接口空提交：字段级错误出现、不发请求、焦点落在首个错误字段', async ({ page }) => {
    await login(page, DEV) // entity:write 才能打开新建弹窗
    await page.goto('/apis')

    // 监听提交类请求（校验失败不得发出）
    const mutations: string[] = []
    page.on('request', (r) => {
      if (r.method() !== 'GET' && r.url().includes('/api/')) mutations.push(`${r.method()} ${r.url()}`)
    })

    await page.getByRole('button', { name: '新建接口' }).click()
    const modal = page.locator('dialog[open]')
    await expect(modal).toBeVisible()
    await expect(modal).toContainText('新建接口')

    // 名称/路径留空直接保存（submit-on-demand：按钮不禁用，点击后校验）
    await modal.getByRole('button', { name: '保存' }).click()

    // 字段级错误（role=alert + aria-describedby 挂接）
    await expect(modal.locator('#err-name')).toBeVisible()
    await expect(modal.locator('#err-name')).toHaveText('名称必填')
    await expect(modal.locator('#err-endpoint')).toBeVisible()
    await expect(modal.locator('#err-endpoint')).toHaveText('路径必填')
    // aria-invalid 正确标注
    await expect(modal.locator('input[aria-invalid="true"]')).toHaveCount(2)

    // 焦点移到第一个错误字段（名称），便于直接修正
    await expect(modal.locator('input[aria-invalid="true"]').first()).toBeFocused()

    // 未发出任何写请求，弹窗保持打开可修正
    expect(mutations).toEqual([])
    await expect(modal).toBeVisible()

    // 修正后错误随输入清除（实时重校验）
    await modal.getByPlaceholder('创建订单').fill('e2e 接口')
    await expect(modal.locator('#err-name')).toHaveCount(0)
  })
})
