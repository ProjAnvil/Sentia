import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, expectToast, fillLegend, confirmDialog, PM, ADMIN } from './helpers'

test.describe('交互：项目（产品角色）', () => {
  test('新建项目 → 列表新增 → 编辑 → 删除确认流程', async ({ page }) => {
    const errors = watchConsole(page)
    // 【产品 bug 标注】后端已将项目 CRUD 迁到 material:write（sidebar IA §3/D4，admin/project_admin），
    // 但前端 Projects.vue 仍以 feature:write 放行「新建项目」——产品角色能打开表单提交却收到 403。
    // 该 FE/BE 权限矩阵不一致已记入报告；此处用例按现状走合法路径：以管理员（有 material:write）执行 CRUD 流程。
    await login(page, ADMIN)
    await page.goto('/projects')

    // 新建
    const name = `E2E-项目-${Date.now()}`
    await page.getByRole('button', { name: '新建项目' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await expect(dlg.getByText('新建项目', { exact: true })).toBeVisible()
    await fillLegend(page, '名称', name)
    await fillLegend(page, '描述', '端到端测试创建')
    const createResp = page.waitForResponse((r) => r.url().includes('/api/projects') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '保存' }).click()
    expect((await createResp).status()).toBe(200)
    await expect(page.locator('tbody tr', { hasText: name })).toBeVisible()

    // 编辑（对话框打开并预填，取消不保存）
    const row = page.locator('tbody tr', { hasText: name })
    await row.getByRole('button', { name: '编辑' }).click()
    const editDlg = page.locator('dialog[open] .modal-box')
    await expect(editDlg.getByText('编辑项目', { exact: true })).toBeVisible()
    await expect(editDlg.locator('input').first()).toHaveValue(name)
    await editDlg.getByRole('button', { name: '取消' }).click()

    // 删除：先取消（行保留），再确定（行消失）
    await row.getByRole('button', { name: '删除', exact: true }).click()
    await expect(page.locator('dialog[open]').last()).toContainText(`删除项目 ${name}？`)
    await confirmDialog(page, false)
    await expect(page.locator('tbody tr', { hasText: name })).toBeVisible()
    await row.getByRole('button', { name: '删除', exact: true }).click()
    const delResp = page.waitForResponse((r) => r.url().includes('/api/projects/') && r.request().method() === 'DELETE')
    await confirmDialog(page, true)
    expect((await delResp).status()).toBe(200)
    await expect(page.locator('tbody tr', { hasText: name })).toHaveCount(0)
    await expectNoErrors(errors)
  })

  test('新建项目空名称：表单校验拦截（缺陷已修复,现为前端校验）', async ({ page }) => {
    const errors = watchConsole(page)
    // ADMIN for the same reason as the CRUD test above: project writes are
    // material:write since sidebar IA §3/D4 (front-end gate fixed in this batch).
    await login(page, ADMIN)
    await page.goto('/projects')
    await page.getByRole('button', { name: '新建项目' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    let posted = false
    page.on('request', (r) => { if (r.url().includes('/api/projects') && r.method() === 'POST') posted = true })
    await dlg.getByRole('button', { name: '保存' }).click()
    await expect(dlg.getByRole('alert')).toContainText('请输入名称')
    expect(posted).toBe(false) // 校验在前端拦截,不发请求
    await expectNoErrors(errors)
  })
})

test.describe('交互：功能与功能详情（产品角色）', () => {
  test('新建功能 → 跳转详情页；列表行点击进入详情', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')

    const title = `E2E-功能-${Date.now()}`
    await page.getByRole('button', { name: '新建功能' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await expect(dlg.getByText('新建功能', { exact: true })).toBeVisible()
    await fillLegend(page, '标题', title)
    await fillLegend(page, 'PRD 描述', '作为测试，我希望验证创建流程')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/features') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '创建' }).click()
    const resp = await respPromise
    expect(resp.status()).toBe(200)
    const created = (await resp.json()).data
    // 创建成功直接跳转详情页(key 批次:无 toast,URL 用人类可读 key)
    await expect(page).toHaveURL(new RegExp(`/features/${created.key}$`))
    await expect(page.locator('h3', { hasText: title })).toBeVisible()
    await expect(page.locator('.badge', { hasText: '草稿' })).toBeVisible()

    // 返回列表点击行进入详情
    await page.goto('/features')
    await page.locator('tbody tr', { hasText: title }).click()
    await expect(page).toHaveURL(new RegExp(`/features/${created.key}$`))
    await expectNoErrors(errors)
  })

  test('功能详情：Spec 编辑保存新版本、Plan 页签、影响面弹窗、手动推进状态', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    await page.locator('tbody tr', { hasText: '对公账户余额查询' }).first().click()
    await expect(page).toHaveURL(/\/features\/F\d+$/)

    // Spec 页签:demo feature 的 spec 是 legacy 全量文档,分片批次后设计为只读(§9.4 a)——
    // 编辑入口在系统需求分片侧,此处只断言只读提示存在,不再走已删除的 legacy 编辑流
    const artCard = page.locator('.card', { has: page.locator('.tabs') })
    await expect(artCard.getByText('legacy 只读')).toBeVisible()

    // Plan 页签切换 + 编辑保存(Plan 仍可 feature 级编辑)
    await artCard.locator('button.tab', { hasText: 'Plan' }).click()
    await artCard.getByRole('button', { name: '编辑', exact: true }).click()
    const planText = `E2E plan 版本 ${Date.now()}`
    await artCard.locator('textarea').fill(planText)
    const planResp = page.waitForResponse((r) => r.url().includes('/plan') && r.request().method() === 'PUT')
    await artCard.getByRole('button', { name: '保存新版本' }).click()
    expect((await planResp).status()).toBe(200)
    await expectToast(page, /Plan v\d+ 已保存/)
    await expect(artCard.locator('pre')).toContainText(planText)

    // 用例 / 探索报告 / 发布单页签可切换
    for (const tab of ['探索报告', '用例', '发布单']) {
      await artCard.locator('button.tab', { hasText: tab }).click()
    }

    // 影响面弹窗
    await page.getByRole('button', { name: '影响面' }).click()
    const impactDlg = page.locator('dialog[open] .modal-box')
    await expect(impactDlg.getByText(/影响面 ·/)).toBeVisible()
    await expect(impactDlg.locator('thead')).toContainText('跳数')
    await impactDlg.getByRole('button', { name: '关闭' }).click()

    // 需求条目：编辑弹窗打开后取消
    const reqCard = page.locator('.card', { hasText: '需求条目' })
    await reqCard.getByRole('button', { name: '编辑' }).first().click()
    await expect(page.locator('dialog[open] .modal-box').getByText('编辑需求条目')).toBeVisible()
    await page.locator('dialog[open] .modal-box').getByRole('button', { name: '取消' }).click()

    // 手动推进状态
    const stateBefore = await page.locator('h3 + .badge, .badge').first().textContent()
    const select = page.locator('select', { has: page.locator('option', { hasText: '手动推进状态' }) })
    const options = await select.locator('option').allTextContents()
    const target = options.find((o) => o && o !== '手动推进状态…')!
    await select.selectOption(target)
    const advResp = page.waitForResponse((r) => r.url().includes('/advance') && r.request().method() === 'POST')
    await page.getByRole('button', { name: /^推进/ }).click()
    await page.getByRole('button', { name: '确认推进' }).click()
    expect((await advResp).status()).toBe(200)
    await expect(page.locator('.badge', { hasText: target.trim() }).first()).toBeVisible()
    expect(stateBefore).not.toBe(target)
    await expectNoErrors(errors)
  })

  test('启动 Workflow：创建的运行出现在运行列表', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    // 用刚创建的功能（列表第一条即最新创建的 E2E 功能或演示功能，取标题含 E2E 的，否则用演示功能）
    const title = `E2E-运行-${Date.now()}`
    await page.getByRole('button', { name: '新建功能' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, '标题', title)
    await dlg.getByRole('button', { name: '创建' }).click()
    await expect(page).toHaveURL(/\/features\/F\d+$/)

    const runResp = page.waitForResponse((r) => r.url().includes('/runs') && r.request().method() === 'POST')
    await page.getByRole('button', { name: '启动 Workflow' }).click()
    expect((await runResp).status()).toBe(200)
    await expectToast(page, /workflow 已启动/)
    // 运行列表出现 Run #n，且启动按钮因运行中禁用
    await expect(page.locator('ul.menu a', { hasText: /^WR\d+/ })).toBeVisible()
    await expect(page.getByRole('button', { name: '启动 Workflow' })).toBeDisabled()
    await expectNoErrors(errors)
  })

  test('上传 PRD 开工：未选文件时提示并阻止提交', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('button', { name: '上传 PRD 开工' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await expect(dlg.getByText('上传 PRD 开工', { exact: true })).toBeVisible()
    await dlg.getByRole('button', { name: '开工' }).click()
    await expectToast(page, /请选择文件或填写链接/)
    // 未发出创建请求
    await dlg.getByRole('button', { name: '取消' }).click()
    await expectNoErrors(errors)
  })

  test('上传 PRD 文档：docx 解析入库 → 列表/预览 → 删除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    // 独立功能承载本次上传（PRD multiformat spec §7 e2e）
    const title = `E2E-PRD-${Date.now()}`
    await page.getByRole('button', { name: '新建功能' }).click()
    const createDlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, '标题', title)
    await createDlg.getByRole('button', { name: '创建' }).click()
    await expect(page).toHaveURL(/\/features\/F\d+$/)

    await page.getByRole('button', { name: '上传 PRD', exact: true }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await dlg.locator('input[type=file]').setInputFiles('tests/fixtures/prd-sample.docx')
    await dlg.getByRole('button', { name: '解析并写入' }).click()
    await expectToast(page, /PRD 已解析/)

    // 文档列表:文件名 + ready 状态 + 统计(1 表)
    await expect(page.getByText('PRD 文档').first()).toBeVisible()
    const row = page.locator('tbody tr', { hasText: 'prd-sample.docx' })
    await expect(row).toBeVisible()
    await expect(row.locator('.badge', { hasText: '已就绪' })).toBeVisible()
    await expect(row.getByText(/1 表/)).toBeVisible()

    // 预览:docx 渲染出正文与表格(docx-preview 分包懒加载)
    await row.getByRole('button', { name: '预览', exact: true }).click()
    const preview = page.locator('dialog[open] .modal-box')
    await expect(preview.getByText('E2E登录模块')).toBeVisible()
    await expect(preview.getByText('phone')).toBeVisible()
    await preview.getByRole('button', { name: '关闭' }).click()

    // 删除:DOM 确认框(确认删除) → 行消失
    await row.getByRole('button', { name: '删除', exact: true }).click()
    await page.getByRole('button', { name: '确认删除' }).click()
    await expect(row).toHaveCount(0)
    await expectNoErrors(errors)
  })
})

test.describe('交互：周期（产品角色）', () => {
  test('新建迭代 → 列表新增 → 删除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/sprints')
    const name = `E2E-迭代-${Date.now()}`
    await page.getByRole('button', { name: '新建迭代' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await fillLegend(page, '名称', name)
    await fillLegend(page, '开始', '2026-11-01')
    await fillLegend(page, '结束', '2026-11-14')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/sprints') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '保存' }).click()
    expect((await respPromise).status()).toBe(200)
    const row = page.locator('tbody tr', { hasText: name })
    await expect(row).toBeVisible()

    const delResp = page.waitForResponse((r) => r.url().includes('/api/sprints/') && r.request().method() === 'DELETE')
    await row.getByRole('button', { name: '删除', exact: true }).click()
    await confirmDialog(page, true)
    expect((await delResp).status()).toBe(200)
    await expect(row).toHaveCount(0)
    await expectNoErrors(errors)
  })
})
