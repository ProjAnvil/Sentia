import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, expectToast, fillLegend, confirmDialog, ADMIN } from './helpers'
import * as path from 'path'

const REPO_ROOT = path.resolve(__dirname, '../..')
const SQLITE_PATH = path.resolve(__dirname, '../tmp-e2e/test.db')

test.describe('交互：代码库（管理员）', () => {
  // 2026-12-07: f20b13b removed the per-row More menu (files/KB/edit/delete) in
  // favour of selection → bulk bar, and added a repo detail deep link. This case
  // now pins that contract instead of waiting for buttons that no longer exist.
  test('接入代码库 → 搜索定位 → 选择 → 批量栏 → 详情深链', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    await page.goto('/repos')

    const name = `E2E-代码库-${Date.now()}`
    await page.getByRole('button', { name: '接入代码库' }).click()
    const dlg = page.locator('dialog[open] .modal-box').first()
    await expect(dlg.getByRole('heading', { name: '接入代码库' })).toBeVisible()
    await fillLegend(page, '名称', name)
    await fillLegend(page, '地址 / 本地路径', REPO_ROOT)
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/repos') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '保存' }).click()
    expect((await respPromise).status()).toBe(200)

    // Server pagination: the new row is not on page 1. Search by name to land on it.
    await page.getByRole('searchbox', { name: '搜索代码库' }).fill(name)
    const row = page.locator('tbody tr', { hasText: name })
    await expect(row).toBeVisible()
    expect(await row.getByRole('button', { name: /编辑|删除|更多操作|文件|KB/ }).count()).toBe(0)

    await row.getByRole('checkbox').click()
    const bar = page.getByTestId('bulk-action-bar')
    await expect(bar).toContainText('已选 1')
    await expect(bar.getByRole('button', { name: '感知索引' })).toBeEnabled()
    await page.keyboard.press('Escape')
    await expect(bar).toHaveCount(0)

    await row.getByRole('link', { name: new RegExp(`打开 ${name} 详情`) }).click()
    await expect(page).toHaveURL(/\/materials\/repos\/RP\d+/)
    await expectNoErrors(errors)
  })
})

test.describe('交互：API 接口（管理员）', () => {
  test('建分组 → 新建接口 → 列表新增；编辑弹窗预填；导出 OpenAPI 下载', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    // 直接 GET /apis 会命中已知服务端缺陷（401 JSON），改走客户端导航。
    // 元数据组（设计管理子项）自 docs-unification 批次起平铺，直接点击
    await page.goto('/')
    await page.locator('aside nav.menu a', { hasText: 'API 接口' }).click()
    await expect(page).toHaveURL(/\/apis$/)

    // e2e 库跨运行共享，Knot 分组名唯一（knot_groups.name UNIQUE），用随机后缀避免重跑冲突
    const suffix = Date.now()
    const group = `E2E-分组-${suffix}`
    const name = `E2E-接口-${suffix}`

    // 新建分组（左侧分组列表「新建」→ GroupModal，页脚按钮「创建」）
    await page.locator('main aside').first().getByRole('button', { name: '新建' }).click()
    await page.locator('dialog[open] .modal-box input').first().fill(group)
    const groupResp = page.waitForResponse((r) => r.url().endsWith('/api/knot/groups') && r.request().method() === 'POST')
    await page.locator('dialog[open] .modal-box').getByRole('button', { name: '创建', exact: true }).click()
    expect((await groupResp).status()).toBe(200)
    // 建组后自动选中，右侧表格出现空组引导
    await expect(page.locator('main aside').first().getByText(group)).toBeVisible()
    await expect(page.getByText('该分组还没有接口')).toBeVisible()

    // 新建接口（当前分组预选，填名称与路径即可）
    await page.getByRole('button', { name: '新建接口' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, '名称', name)
    await fillLegend(page, '路径', `/api/e2e/${suffix}`)
    const respPromise = page.waitForResponse((r) => r.url().endsWith('/api/knot/apis') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '保存' }).click()
    expect((await respPromise).status()).toBe(200)
    await expect(page.locator('tbody tr', { hasText: name })).toBeVisible()

    // 编辑弹窗预填（Knot PATCH 不支持改分组，分组为只读展示）
    const row = page.locator('tbody tr', { hasText: name })
    await row.getByRole('button', { name: '编辑' }).click()
    await expect(page.locator('dialog[open] .modal-box').getByText('编辑接口', { exact: true })).toBeVisible()
    const nameField = page
      .locator('dialog[open] .modal-box fieldset', { has: page.locator('legend', { hasText: '名称' }) })
      .first()
      .locator('input')
    await expect(nameField).toHaveValue(name)
    await page.locator('dialog[open] .modal-box').getByRole('button', { name: '取消' }).click()

    // 勾选接口后导出 OpenAPI，blob 下载文件名来自 Content-Disposition
    // （导出弹窗自 11-18 批起有范围+格式两个 select，按「格式」分组定位）
    await row.locator('input[type=checkbox]').check()
    await expect(page.getByRole('button', { name: '导出', exact: true })).toBeEnabled()
    await page.getByRole('button', { name: '导出', exact: true }).click()
    const expDlg = page.locator('dialog[open] .modal-box')
    await expDlg.getByRole('group', { name: '格式' }).getByRole('combobox').selectOption('openapi')
    const dlPromise = page.waitForEvent('download')
    await expDlg.getByRole('button', { name: '下载' }).click()
    expect((await dlPromise).suggestedFilename()).toMatch(/^openapi-\d+\.json$/)
    await expectNoErrors(errors)
  })
})

test.describe('交互：数据库（管理员）', () => {
  test('注册 SQLite 数据库 → 生成快照 → 快照历史弹窗', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    await page.goto('/databases')

    const name = `E2E-数据库-${Date.now()}`
    await page.getByRole('button', { name: '注册数据库' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    // 显式选择第一个代码库：对话框无预选，repo_id 为空时创建成功但列表不显示（应用缺陷，见报告）
    await dlg.locator('select').first().selectOption({ index: 0 })
    await fillLegend(page, '名称', name)
    await fillLegend(page, 'DSN', SQLITE_PATH)
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/databases') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '注册' }).click()
    expect((await respPromise).status()).toBe(200)
    const row = page.locator('tbody tr', { hasText: name })
    await expect(row).toBeVisible()

    // 生成快照（信封批次：实体在 .data）
    const snapResp = page.waitForResponse((r) => r.url().includes('/snapshot') && r.request().method() === 'POST')
    await row.getByRole('button', { name: '生成快照' }).click()
    const snapBody = (await (await snapResp).json()).data
    expect(snapBody.version).toBeGreaterThanOrEqual(1)
    await expectToast(page, new RegExp(`快照 v${snapBody.version} 已生成`))
    // 列表“最新快照”列随快照更新（原“列不更新”缺陷已在后续批次修复，此处回归断言）
    await expect(row).toContainText(`v${snapBody.version}`)

    // 快照历史与 Diff 历史弹窗
    const snapsResp = page.waitForResponse((r) => r.url().includes('/snapshots'))
    await row.getByRole('button', { name: '快照历史' }).click()
    await expect(page.locator('dialog[open] .modal-box').getByText('快照历史', { exact: true })).toBeVisible()
    expect((await snapsResp).status()).toBe(200)
    await page.locator('dialog[open] .modal-box').getByRole('button', { name: '关闭' }).click()
    const diffsResp = page.waitForResponse((r) => r.url().includes('/diffs'))
    await row.getByRole('button', { name: 'Diff 历史' }).click()
    await expect(page.locator('dialog[open] .modal-box').getByText('Diff 历史', { exact: true })).toBeVisible()
    expect((await diffsResp).status()).toBe(200)
    await page.locator('dialog[open] .modal-box').getByRole('button', { name: '关闭' }).click()

    // 删除确认取消：行保留
    await row.getByRole('button', { name: '删除' }).click()
    await confirmDialog(page, false)
    await expect(row).toBeVisible()
    await expectNoErrors(errors)
  })
})

test.describe('交互：缓存设计（管理员）', () => {
  test('录入 Key 设计 → 列表新增 → 删除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    // cache-design page renamed /redis-keys → /design/cache (platform hardening §3, path deleted with no redirect)
    await page.goto('/design/cache')
    const pattern = `e2e:key:${Date.now()}`
    await page.getByRole('button', { name: '录入 Key 设计' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, 'Key 模式', pattern)
    await fillLegend(page, 'TTL', '300s')
    await fillLegend(page, 'Value 结构', 'string')
    await fillLegend(page, '序列化', 'json')
    await fillLegend(page, '使用场景', '端到端测试')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/design/cache') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '保存' }).click()
    expect((await respPromise).status()).toBe(200)
    const row = page.locator('tbody tr', { hasText: pattern })
    await expect(row).toBeVisible()

    const delResp = page.waitForResponse((r) => r.url().includes('/api/design/cache/') && r.request().method() === 'DELETE')
    await row.getByRole('button', { name: '删除' }).click()
    // designs 批次：删除确认按钮文案为「删除」（tone danger 自定义 confirmText），非默认「确定」
    await page.locator('dialog[open]').last().getByRole('button', { name: '删除' }).click()
    expect((await delResp).status()).toBe(200)
    await expect(row).toHaveCount(0)
    await expectNoErrors(errors)
  })
})

test.describe('交互：测试用例（管理员）', () => {
  test('新建用例（挂演示功能）→ 标记通过 → 删除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    await page.goto('/test-cases')
    const title = `E2E-用例-${Date.now()}`
    // 空列表引导里也有一个「新建用例」按钮，取工具栏那个（DOM 首个）
    await page.getByRole('button', { name: '新建用例' }).first().click()
    const dlg = page.locator('dialog[open] .modal-box')
    // C2 批次：Feature 改为必选下拉（禁用占位「选择 Feature…」在 index 0，取第一个真实功能）
    await dlg.locator('select').first().selectOption({ index: 1 })
    await fillLegend(page, '标题', title)
    await fillLegend(page, '步骤', '1. 打开页面 2. 断言元素')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/test-cases') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '创建', exact: true }).click()
    expect((await respPromise).status()).toBe(200)
    const row = page.locator('tbody tr', { hasText: title })
    await expect(row).toBeVisible()

    // 2026-12-07 ruling: rows have no action buttons. Select the row, then act
    // from the bulk bar.
    expect(await row.getByRole('button').count()).toBe(0)
    const bar = page.getByTestId('bulk-action-bar')
    const putResp = page.waitForResponse((r) => r.url().includes('/api/test-cases/') && r.request().method() === 'PUT')
    await row.getByRole('checkbox').click()
    await expect(bar).toContainText('已选 1')
    await bar.getByRole('button', { name: '标记通过' }).click()
    expect((await putResp).status()).toBe(200)
    await expect(row.locator('.badge', { hasText: '通过' })).toBeVisible()

    // Delete: successful rows are removed from the selection, so select again.
    // The danger confirm uses "删除" as its confirm button label.
    const delResp = page.waitForResponse((r) => r.url().includes('/api/test-cases/') && r.request().method() === 'DELETE')
    await row.getByRole('checkbox').click()
    await bar.getByRole('button', { name: '删除' }).click()
    const confirmDlg = page.locator('dialog[open]').last()
    await expect(confirmDlg).toContainText('删除选中的 1 个测试用例')
    await confirmDlg.getByRole('button', { name: '删除' }).click()
    expect((await delResp).status()).toBe(200)
    await expect(row).toHaveCount(0)
    await expectNoErrors(errors)
  })
})

test.describe('交互：生成模板（管理员）', () => {
  test('新建模板 → 列表新增 → 预览弹窗', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, ADMIN)
    await page.goto('/templates')
    const name = `E2E-模板-${Date.now()}`
    const content = `## E2E 模板\n变量: {{feature}}`
    await page.getByRole('button', { name: '新建模板' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, '名称', name)
    await fillLegend(page, '内容', content)
    await dlg.locator('label', { hasText: '设为默认' }).locator('input').check()
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/templates') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '保存' }).click()
    expect((await respPromise).status()).toBe(200)
    const row = page.locator('tbody tr', { hasText: name })
    await expect(row).toBeVisible()
    await expect(row.locator('.badge', { hasText: '默认' })).toBeVisible()

    await row.getByRole('button', { name: '预览' }).click()
    const pvDlg = page.locator('dialog[open] .modal-box')
    await expect(pvDlg.getByText('模板预览', { exact: true })).toBeVisible()
    // S8 批次：预览为 Markdown 渲染（.md-body），{{feature}} 占位符渲染为行内 code
    await expect(pvDlg.locator('.md-body code')).toHaveText('feature')
    await expect(pvDlg.locator('.md-body')).toContainText('变量:')
    await pvDlg.getByRole('button', { name: '关闭' }).click()
    await expectNoErrors(errors)
  })
})
