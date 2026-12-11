import { test, expect } from '@playwright/test'
import { watchConsole, login, expectNoErrors, expectToast, fillLegend, confirmDialog, PM, ADMIN } from './helpers'

test.describe('交互：项目（产品角色）', () => {
  test('新建项目 → 列表新增 → 编辑 → 删除确认流程', async ({ page }) => {
    const errors = watchConsole(page)
    // [Product bug annotation] the backend moved project CRUD to material:write (sidebar IA section 3/D4, admin/project_admin),
    // but the frontend Projects.vue still allows "New project" via feature:write; a product role can open the form, submit, and get 403.
    // this FE/BE permission matrix mismatch is recorded in the report; the case follows the current legal path: run the CRUD flow as an admin (has material:write).
    await login(page, ADMIN)
    await page.goto('/projects')

    // create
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

    // edit (dialog opens prefilled; cancel does not save)
    const row = page.locator('tbody tr', { hasText: name })
    await row.getByRole('button', { name: '编辑' }).click()
    const editDlg = page.locator('dialog[open] .modal-box')
    await expect(editDlg.getByText('编辑项目', { exact: true })).toBeVisible()
    await expect(editDlg.locator('input').first()).toHaveValue(name)
    await editDlg.getByRole('button', { name: '取消' }).click()

    // delete: cancel first (row stays), then confirm (row disappears)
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

test.describe('交互：业务需求与业务需求详情（产品角色）', () => {
  test('新建业务需求 → 跳转详情页；列表行点击进入详情', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')

    const title = `E2E-业务需求-${Date.now()}`
    // 2026-11-21 ruling: the list has a single "New business requirement" entry -> full page /features/new (manual entry / PRD upload tabs)
    await page.getByRole('button', { name: '新建业务需求' }).click()
    await expect(page).toHaveURL(/\/features\/new$/)
    await expect(page.getByRole('heading', { name: '新建业务需求' })).toBeVisible()
    await fillLegend(page, '标题', title, 'body')
    await fillLegend(page, 'PRD 描述', '作为测试，我希望验证创建流程', 'body')
    const respPromise = page.waitForResponse((r) => r.url().includes('/api/features') && r.request().method() === 'POST')
    await page.getByRole('button', { name: '创建', exact: true }).click()
    const resp = await respPromise
    expect(resp.status()).toBe(200)
    const created = (await resp.json()).data
    // on create success, jump to the detail page (key batch: no toast, URL uses a human-readable key)
    await expect(page).toHaveURL(new RegExp(`/features/${created.key}$`))
    await expect(page.locator('h3', { hasText: title })).toBeVisible()
    await expect(page.locator('.badge', { hasText: '草稿' })).toBeVisible()

    // back to the list and click a row to enter the detail
    await page.goto('/features')
    await page.locator('tbody tr', { hasText: title }).click()
    await expect(page).toHaveURL(new RegExp(`/features/${created.key}$`))
    await expectNoErrors(errors)
  })

  test('业务需求详情：Spec 编辑保存新版本、Plan 页签、影响面弹窗、手动推进状态', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    await page.locator('tbody tr', { hasText: '对公账户余额查询' }).first().click()
    await expect(page).toHaveURL(/\/features\/F\d+$/)

    // Spec tab: the demo feature spec is a sharded system requirement spec (v2 in review + v1 final, two versions)
    const artCard = page.locator('.card', { has: page.locator('.tabs') })
    await expect(artCard.getByText('余额查询与缓存失效')).toBeVisible()
    const specSel = artCard.locator('select').first()
    await expect(specSel.locator('option', { hasText: 'v1（定稿）' })).toBeAttached()

    // Plan tab switch + edit save (Vditor editor: click the body, then keyboard input triggers input -> v-model)
    await artCard.locator('button.tab', { hasText: 'Plan' }).click()
    await artCard.getByRole('button', { name: '编辑', exact: true }).click()
    const planText = `E2E plan 版本 ${Date.now()}`
    await artCard.locator('.vditor-wysiwyg [contenteditable="true"]').click()
    await page.keyboard.type(planText)
    const planResp = page.waitForResponse((r) => r.url().includes('/plan') && r.request().method() === 'PUT')
    await artCard.getByRole('button', { name: '保存新版本' }).click()
    expect((await planResp).status()).toBe(200)
    await expectToast(page, /Plan v\d+ 已保存/)
    await expect(artCard.locator('pre')).toContainText(planText)

    // cases / exploration report / release record tabs can be switched
    for (const tab of ['探索报告', '用例', '发布单']) {
      await artCard.locator('button.tab', { hasText: tab }).click()
    }

    // impact dialog
    await page.getByRole('button', { name: '影响面' }).click()
    const impactDlg = page.locator('dialog[open] .modal-box')
    await expect(impactDlg.getByText(/影响面 ·/)).toBeVisible()
    await expect(impactDlg.locator('thead')).toContainText('跳数')
    await impactDlg.getByRole('button', { name: '关闭' }).click()

    // requirement item: open the edit dialog then cancel
    const reqCard = page.locator('.card', { hasText: '需求条目' })
    await reqCard.getByRole('button', { name: '编辑' }).first().click()
    await expect(page.locator('dialog[open] .modal-box').getByText('编辑需求条目')).toBeVisible()
    await page.locator('dialog[open] .modal-box').getByRole('button', { name: '取消' }).click()

    // advance state manually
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

  test('发起工作流：新建业务需求 → /workflows 选择后启动 → 运行出现在列表', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    const title = `E2E-运行-${Date.now()}`
    await page.getByRole('button', { name: '新建业务需求' }).click()
    await expect(page).toHaveURL(/\/features\/new$/)
    await fillLegend(page, '标题', title, 'body')
    await page.getByRole('button', { name: '创建', exact: true }).click()
    await expect(page).toHaveURL(/\/features\/F\d+$/)

    // since 2026-11-18 the launch entry is unified at /workflows (choose a business requirement in the start-workflow dialog)
    await page.goto('/workflows')
    await page.getByRole('button', { name: '发起工作流' }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    const optVal = await dlg.locator('option', { hasText: title }).first().getAttribute('value')
    await dlg.locator('select').selectOption(optVal!)
    const runResp = page.waitForResponse((r) => r.url().includes('/runs') && r.request().method() === 'POST')
    await dlg.getByRole('button', { name: '发起', exact: true }).click()
    expect((await runResp).status()).toBe(200)
    await expectToast(page, /工作流已发起/)
    // the run list shows a new WR row (business requirement title at row start + Run WR#### marker)
    await expect(page.locator('div,td,li', { hasText: new RegExp(`E2E-运行-.*Run WR\\d+`) }).first()).toBeVisible()
    await expectNoErrors(errors)
  })

  test('上传 PRD 开工：未选文件时提示并阻止提交', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('button', { name: '新建业务需求' }).click()
    await expect(page).toHaveURL(/\/features\/new$/)
    // PRD upload start-work tab (same page as manual entry, 2026-11-21 merge ruling)
    await page.getByRole('tab', { name: '上传 PRD 开工' }).click()
    await expect(page.getByText('解析 PRD → 创建业务需求')).toBeVisible()
    await page.getByRole('button', { name: '开工' }).click()
    await expectToast(page, /请选择文件或填写链接/)
    // no create request was sent
    await page.getByRole('button', { name: '取消' }).click()
    await expect(page).toHaveURL(/\/features(\?.*)?$/)
    await expectNoErrors(errors)
  })

  test('上传 PRD 文档：docx 解析入库 → 列表/预览 → 删除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/features')
    // a dedicated business requirement carries this upload (PRD multiformat spec section 7 e2e)
    const title = `E2E-PRD-${Date.now()}`
    await page.getByRole('button', { name: '新建业务需求' }).click()
    await expect(page).toHaveURL(/\/features\/new$/)
    await fillLegend(page, '标题', title, 'body')
    await page.getByRole('button', { name: '创建', exact: true }).click()
    await expect(page).toHaveURL(/\/features\/F\d+$/)

    await page.getByRole('button', { name: '上传 PRD', exact: true }).click()
    const dlg = page.locator('dialog[open] .modal-box')
    await dlg.locator('input[type=file]').setInputFiles('tests/fixtures/prd-sample.docx')
    await dlg.getByRole('button', { name: '解析并写入' }).click()
    await expectToast(page, /PRD 已解析/)

    // document list: filename + ready state + stats (1 table)
    await expect(page.getByText('PRD 文档').first()).toBeVisible()
    const row = page.locator('tbody tr', { hasText: 'prd-sample.docx' })
    await expect(row).toBeVisible()
    await expect(row.locator('.badge', { hasText: '已就绪' })).toBeVisible()
    await expect(row.getByText(/1 表/)).toBeVisible()

    // preview: docx renders body and tables (docx-preview lazily loaded chunk)
    await row.getByRole('button', { name: '预览', exact: true }).click()
    const preview = page.locator('dialog[open] .modal-box')
    await expect(preview.getByText('E2E登录模块')).toBeVisible()
    await expect(preview.getByText('phone')).toBeVisible()
    await preview.getByRole('button', { name: '关闭' }).click()

    // delete: DOM confirm (confirm delete) -> row disappears
    await row.getByRole('button', { name: '删除', exact: true }).click()
    await page.getByRole('button', { name: '确认删除' }).click()
    await expect(row).toHaveCount(0)
    await expectNoErrors(errors)
  })
})

test.describe('交互：周期（产品角色）', () => {
  test('新建版本规划 → 列表新增 → 删除', async ({ page }) => {
    const errors = watchConsole(page)
    await login(page, PM)
    await page.goto('/sprints')
    const name = `E2E-版本规划-${Date.now()}`
    await page.getByRole('button', { name: '新建版本规划' }).click()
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
