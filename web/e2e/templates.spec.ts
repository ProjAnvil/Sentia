import { test, expect } from '@playwright/test'
import { login, DEV, PM } from './helpers'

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

  // S8: md 编辑器——左右分栏实时预览 + 变量清单 + 与上一版 diff（保存即新版本机制不变）
  test('md 编辑器：分栏实时预览、变量 chips、与上一版 diff', async ({ page }) => {
    await login(page, DEV) // entity:write（开发组）
    await page.goto('/settings/templates')

    const name = `e2e-md-${Date.now()}`
    const v1 = '# v1 标题\n\n- 需求 {{feature_title}}\n- 日期 {{date}}'
    const v2 = '# v2 标题（改）\n\n- 需求 {{feature_title}}'

    // 1) 新建 v1（md + 变量占位符）
    await page.getByRole('button', { name: '新建模板' }).click()
    const modal = page.locator('dialog[open]')
    await modal.locator('fieldset:has(legend:text("名称")) input').fill(name)
    await modal.locator('fieldset:has-text("内容") textarea').fill(v1)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast').filter({ hasText: '模板已创建' })).toBeVisible()

    // 2) 编辑：左右分栏（源码 / 实时预览），预览渲染出 md 标题与变量高亮
    await page.locator(`table tbody tr:has-text("${name}")`).getByRole('button', { name: '编辑' }).click()
    await expect(modal).toContainText(`编辑模板 · ${name}`)
    await expect(modal.getByText('Markdown 源码')).toBeVisible()
    await expect(modal.getByText('实时预览').first()).toBeVisible()
    await expect(modal.locator('.md-body h1')).toHaveText('v1 标题')
    await expect(modal.locator('.md-body li')).toHaveCount(2)

    // 3) 变量清单 chips：从当前内容实时提取（feature_title / date）
    const chips = modal.locator('[aria-label="变量占位符"] .badge')
    await expect(chips).toHaveCount(2)
    await expect(chips.filter({ hasText: 'feature_title' })).toBeVisible()

    // 4) 输入实时更新预览：改标题 → 预览 h1 跟随；变量减少 → chips 跟随
    await modal.locator('fieldset:has-text("内容") textarea').fill(v2)
    await expect(modal.locator('.md-body h1')).toHaveText('v2 标题（改）')
    await expect(chips).toHaveCount(1)

    // 5) diff：编辑首版无上一版 → 基线回退为打开时快照（标题行一删一增）
    await modal.getByRole('button', { name: '对比上一版' }).click()
    await expect(modal.getByText('与打开时内容对比（当前为首个版本）')).toBeVisible()
    const diffBox = modal.locator('div.font-mono.text-xs.leading-5')
    await expect(diffBox).toContainText('v1 标题')
    await expect(diffBox).toContainText('v2 标题（改）')

    // 6) 保存 → 新版本 v2（现有 PUT 版本化机制）
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast').filter({ hasText: '已保存为新版本 v2' })).toBeVisible()
    await expect(modal).toHaveCount(0)

    // 7) 再编辑 v2：diff 基线切换为上一版本 v1
    await page
      .locator(`table tbody tr:has-text("${name}")`)
      .filter({ has: page.locator('td:text-is("v2")') })
      .getByRole('button', { name: '编辑' })
      .click()
    await expect(modal).toContainText(`编辑模板 · ${name}`)
    await modal.getByRole('button', { name: '对比上一版' }).click()
    await expect(modal.getByText('与上一版本 v1 对比')).toBeVisible()
    await expect(diffBox).toContainText('v1 标题')
    await modal.getByRole('button', { name: '取消' }).click()
  })

  // S8: 只读角色（PM 无 entity:write）仅预览——渲染 md、无 textarea、写入口禁用
  test('只读角色仅预览：md 渲染、无编辑入口', async ({ page }) => {
    await login(page, PM) // 产品组：entity:write ✗
    await page.goto('/settings/templates')

    // 写入口禁用（新建 / 编辑）
    await expect(page.getByRole('button', { name: '新建模板' })).toHaveClass(/btn-disabled/)
    const specRow = page.locator('table tbody tr:has-text("Spec Default")').first()
    await expect(specRow.getByRole('button', { name: '编辑' })).toHaveClass(/btn-disabled/)

    // 预览：渲染 md（种子 Spec Default 以 # Feature Specification 开头）+ 变量高亮，模态内无 textarea
    await specRow.getByRole('button', { name: '预览' }).click()
    const modal = page.locator('dialog[open]')
    await expect(modal).toContainText('模板预览')
    await expect(modal.locator('.md-body h1')).toContainText('Feature Specification')
    await expect(modal.locator('.md-body .badge').filter({ hasText: 'feature_title' })).toBeVisible()
    await expect(modal.locator('textarea')).toHaveCount(0)
    await modal.getByRole('button', { name: '关闭' }).click()
    await expect(modal).toHaveCount(0)
  })
})
