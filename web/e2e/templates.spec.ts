import { test, expect } from '@playwright/test'
import { login, authHeaders, unwrap, expectToast, fillMdIn, DEV, DEV2 } from './helpers'

// 模板管理（2026-11-20 模板管理批起 permission=template:write）：DEV(dev@) 持
// development_lead（demo 种子最小布线），DEV2(dev2@) 是无 lead 组的普通 development
// 成员——只读访客角色已不存在（deny-only 菜单：无 template:write 即整页不可见）。

test.describe('模板版本化编辑', () => {
  test('改内容保存后版本号 +1，列表同时保留两个版本', async ({ page }) => {
    await login(page, DEV) // development_lead → template:write
    await page.goto('/settings/templates')

    // 每次运行用唯一模板名（可重复执行，不依赖 demo 原有模板）
    const name = `e2e-模板-${Date.now()}`
    const v1Content = 'e2e 版本化测试 v1 内容'
    const v2Content = 'e2e 版本化测试 v2 内容（修改后）'

    // 1) 新建模板 → v1（创建成功静默：弹窗关闭 + 列表落行即反馈，success-toast 分层口径）
    await page.getByRole('button', { name: '新建模板' }).click()
    const modal = page.locator('dialog[open]')
    await expect(modal).toContainText('新建模板')
    await modal.locator('fieldset:has(legend:text("名称")) input').fill(name)
    await fillMdIn(modal, v1Content, 'md-editor-tpl', page)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(modal).toHaveCount(0)

    const rowOf = (version: string) => page.locator(`table tbody tr:has-text("${name}") td:text-is("v${version}")`)
    await expect(rowOf('1')).toBeVisible()

    // 2) 编辑：内容上方出现版本化警示（将生成 v2）
    await page.locator(`table tbody tr:has-text("${name}")`).getByRole('button', { name: '编辑' }).click()
    await expect(modal).toContainText(`编辑模板 · ${name}`)
    await expect(modal).toContainText('修改内容保存后将生成新版本 v2')
    // 内容回填自 GET /templates/:id（编辑前快照）
    await expect(modal.getByTestId('md-editor-tpl').locator('pre[contenteditable="true"]:visible')).toContainText(v1Content.slice(0, 40))

    // 3) 修改内容保存 → 新版本 v2 + 成功 toast 区分「新版本」
    await fillMdIn(modal, v2Content, 'md-editor-tpl', page)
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
  test('md 编辑器：IR 即时渲染、变量 chips、与上一版 diff', async ({ page }) => {
    await login(page, DEV) // development_lead → template:write
    await page.goto('/settings/templates')

    const name = `e2e-md-${Date.now()}`
    const v1 = '# v1 标题\n\n- 需求 {{feature_title}}\n- 日期 {{date}}'
    const v2 = '# v2 标题（改）\n\n- 需求 {{feature_title}}'

    // 1) 新建 v1（统一 Vditor 编辑器，IR 即时渲染；创建成功静默——弹窗关闭即反馈）
    await page.getByRole('button', { name: '新建模板' }).click()
    const modal = page.locator('dialog[open]')
    await modal.locator('fieldset:has(legend:text("名称")) input').fill(name)
    await fillMdIn(modal, v1, 'md-editor-tpl', page)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(modal).toHaveCount(0)

    // 2) 编辑：统一编辑器挂载（IR 即时渲染面），内容回填
    await page.locator(`table tbody tr:has-text("${name}")`).getByRole('button', { name: '编辑' }).click()
    await expect(modal).toContainText(`编辑模板 · ${name}`)
    const surface = modal.getByTestId('md-editor-tpl').locator('pre[contenteditable="true"]:visible')
    await expect(surface).toContainText('v1 标题')
    await expect(surface).toContainText('{{feature_title}}')

    // 3) 变量清单 chips：从当前内容实时提取（feature_title / date）
    const chips = modal.locator('[aria-label="变量占位符"] .badge')
    await expect(chips).toHaveCount(2)
    await expect(chips.filter({ hasText: 'feature_title' })).toBeVisible()

    // 4) 键入更新内容：改标题 → 编辑面跟随；变量减少 → chips 跟随
    await fillMdIn(modal, v2, 'md-editor-tpl', page)
    await expect(surface).toContainText('v2 标题（改）')
    await expect(chips).toHaveCount(1)

    // 5) diff（折叠 details）：编辑首版无上一版 → 基线回退为打开时快照（标题行一删一增）
    await modal.locator('details summary').click()
    await expect(modal.getByText('与打开时内容对比（当前为首个版本）')).toBeVisible()
    const diffBox = modal.locator('div.font-mono.text-xs.leading-5')
    await expect(diffBox).toContainText('v1 标题')
    await expect(diffBox).toContainText('v2 标题')

    // 6) 保存 → 新版本 v2（现有 PUT 版本化机制）
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast').filter({ hasText: '已保存为新版本 v2' })).toBeVisible()
    await expect(modal).toHaveCount(0)
  })
})

test.describe('模板管理（template:write 收口 + superpowers 开关）', () => {
  test('lead：策略开关默认开、降级 banner、种类筛选、切换落库并恢复', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/settings/templates')

    // 策略条：spec/plan 默认 superpowers（开）
    await expect(page.getByTestId('templates-super-toggle-spec')).toBeChecked()
    await expect(page.getByTestId('templates-super-toggle-plan')).toBeChecked()
    await expect(page.getByTestId('templates-fallback-banner')).toBeVisible()

    // 种类筛选：需求提炼模板（本批新 kind）可筛出 Requirement Default
    await page.getByTestId('templates-kind-filter').selectOption('requirement')
    const rows = page.locator('table tbody tr:has(td:nth-child(2))')
    await expect(rows.filter({ hasText: 'Requirement Default' })).toBeVisible()
    await expect(rows.filter({ hasText: 'Spec Default' })).toHaveCount(0)

    // 降级语义由页首 banner 承载（行内徽标已并入 banner，文字降噪 2026-11-20）
    await page.getByTestId('templates-kind-filter').selectOption('spec')
    await expect(page.getByTestId('templates-fallback-banner')).toBeVisible()

    // 关闭 spec 开关：toast + 状态落库（API 读取）+ 恢复（后续套件依赖默认开）
    await page.getByTestId('templates-super-toggle-spec').uncheck()
    await expectToast(page, '生成方式已更新')
    await expect(page.getByTestId('templates-super-toggle-spec')).not.toBeChecked()
    const h = await authHeaders(page)
    const engines = await page.request.get('/api/templates/engines', { headers: h }).then(unwrap)
    expect(engines.spec).toBe('template')
    expect(engines.plan).toBe('superpowers')
    await page.request.put('/api/templates/engines', { headers: h, data: { spec: 'superpowers' } })
  })

  test('普通成员（无 lead 组）：菜单不含 templates、写接口 403、深链重定向', async ({ page }) => {
    await login(page, DEV2)
    const h = await authHeaders(page)
    const keys = await page.request.get('/api/menus', { headers: h }).then(unwrap).then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).not.toContain('templates')
    const put = await page.request.put('/api/templates/engines', { headers: h, data: { spec: 'template' } })
    expect(put.status()).toBe(403)
    const post = await page.request.post('/api/templates', { headers: h, data: { name: 'x', kind: 'spec', content: '# x' } })
    expect(post.status()).toBe(403)
    // 设置区深链不落不可见分区：重定向到通用分区（2026-11-13 §C）
    await page.goto('/settings/templates')
    await expect(page).toHaveURL(/\/settings\/general$/)
  })
})
