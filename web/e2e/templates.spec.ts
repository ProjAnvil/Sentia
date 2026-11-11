import { test, expect } from '@playwright/test'
import { login, DEV } from './helpers'

test.describe('模板版本化编辑', () => {
  test('改内容保存后版本号 +1，列表同时保留两个版本', async ({ page }) => {
    await login(page, DEV) // entity:write（开发组）
    await page.goto('/settings/templates')

    // 每次运行用唯一模板名（可重复执行，不依赖 demo 原有模板）
    const name = `e2e-模板-${Date.now()}`
    const v1Content = 'e2e 版本化测试 v1 内容'
    const v2Content = 'e2e 版本化测试 v2 内容（修改后）'

    // 1) 新建模板 → v1
    await page.getByRole('button', { name: '新建模板' }).click()
    const modal = page.locator('dialog[open]')
    await expect(modal).toContainText('新建模板')
    await modal.locator('fieldset:has(legend:text("名称")) input').fill(name)
    await modal.locator('fieldset:has-text("内容") textarea').fill(v1Content)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast').filter({ hasText: '模板已创建' })).toBeVisible()
    await expect(modal).toHaveCount(0)

    const rowOf = (version: string) => page.locator(`table tbody tr:has-text("${name}") td:text-is("v${version}")`)
    await expect(rowOf('1')).toBeVisible()

    // 2) 编辑：内容上方出现版本化警示（将生成 v2）
    await page.locator(`table tbody tr:has-text("${name}")`).getByRole('button', { name: '编辑' }).click()
    await expect(modal).toContainText(`编辑模板 · ${name}`)
    await expect(modal).toContainText('修改内容保存后将生成新版本 v2')
    // 内容回填自 GET /templates/:id（编辑前快照）
    await expect(modal.locator('fieldset:has-text("内容") textarea')).toHaveValue(v1Content)

    // 3) 修改内容保存 → 新版本 v2 + 成功 toast 区分「新版本」
    await modal.locator('fieldset:has-text("内容") textarea').fill(v2Content)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast').filter({ hasText: `已保存为新版本 v2` })).toBeVisible()
    await expect(modal).toHaveCount(0)

    // 4) 列表同时含 v1 / v2 两行（历史版本保留可回溯）
    await expect(rowOf('1')).toBeVisible()
    await expect(rowOf('2')).toBeVisible()
    const rowsWithName = page.locator(`table tbody tr:has-text("${name}")`)
    await expect(rowsWithName).toHaveCount(2)
  })
})
