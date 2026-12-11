import { test, expect, type Page } from '@playwright/test'
import fs from 'node:fs'
import { login, PM, DEV, QA2, tableRows, expectToast } from './helpers'

// top nav to /apis (sidebar IA 2026-11-19: API interface is a flat direct-link child of "metadata / design management")
async function gotoApis(page: Page) {
  await page.getByRole('link', { name: 'API 接口' }).click()
  await expect(page).toHaveURL(/\/apis$/)
}

test.describe('API 接口页', () => {
  test('搜索框输入过滤列表（防抖后行数变化，清空恢复）', async ({ page }) => {
    await login(page, PM)
    await gotoApis(page)

    // group view baseline: the demo first group (core-banking) has 3 interfaces
    const rows = tableRows(page)
    await expect(rows.first()).toBeVisible()
    const baseline = await rows.count()
    expect(baseline).toBeGreaterThanOrEqual(2)

    // type a keyword -> server-side cross-group search (300ms debounce + request), assert the result converges to the single matching row
    await page.getByPlaceholder('搜索名称 / 路径（全部分组）').fill('网关')
    await expect(page.getByText(/搜索「网关」共 \d+ 条/)).toBeVisible()
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toContainText('网关路由转发')
    // search mode has an extra group column and can jump back to the group view
    await expect(rows.first()).toContainText('payment')

    // clear the keyword -> return to the current group view immediately (no request, row count back to baseline)
    await page.getByPlaceholder('搜索名称 / 路径（全部分组）').fill('')
    await expect(page.getByText(/搜索「网关」共 \d+ 条/)).toHaveCount(0)
    await expect(rows).toHaveCount(baseline)
  })
})

// 2026-11-18: microservice filter + row-click detail (Request/Response + JSON preview)
// + multi-select bulk delete.
// Ordering note: this suite MUST run before the entry-reorg/AC suites — those wipe every
// group and re-import the fixture (group-repo attachments and demo parameter trees are
// replaced), while this suite needs the pristine demo state (groups attached, APIs
// carrying parameters). Its own 2 deletions are harmless downstream: AC-B1 wipes anyway.
test.describe('APIs page · microservice filter / detail / bulk delete', () => {
  test('microservice filter: picking payment keeps only payment-attached groups; all restores', async ({ page }) => {
    await login(page, PM)
    await gotoApis(page)

    const aside = page.locator('aside.card')
    const before = await aside.locator('ul li').count()
    expect(before).toBeGreaterThanOrEqual(2)

    await page.locator('[data-testid="apis-repo-filter"]').selectOption({ label: 'payment' })
    // demo Knot groups are named after services (payment/core-banking/...); filtering to payment keeps only the payment group
    const lis = aside.locator('ul li')
    await expect.poll(() => lis.count()).toBeLessThan(before)
    const texts = (await lis.allInnerTexts()).join('\n')
    expect(texts).toContain('payment')
    expect(texts).not.toContain('core-banking')
    expect(texts).not.toContain('risk')

    await page.locator('[data-testid="apis-repo-filter"]').selectOption({ label: '全部微服务' })
    await expect.poll(() => lis.count()).toBe(before)
  })

  test('row-click detail: Request/Response parameters + sample JSON preview', async ({ page }) => {
    await login(page, PM)
    await gotoApis(page)

    // search pins query balance (core-banking / account): request=currency, response=balance+currency
    await page.getByPlaceholder('搜索名称 / 路径（全部分组）').fill('查询余额')
    const target = tableRows(page).filter({ hasText: '/api/v1/accounts/{id}/balance' })
    await expect(target).toHaveCount(1)
    await target.locator('[data-testid="api-open"]').click()

    // right slide-over sub-page (not a modal): title carries the API name, » collapses
    const panel = page.locator('[data-testid="detail-panel"]')
    await expect(panel).toBeVisible()
    await expect(panel).toContainText('查询余额') // 标题在子页面头部
    const body = panel.locator('[data-testid="detail-panel-body"]')
    await expect(body).toContainText('GET /api/v1/accounts/{id}/balance')
    // request parameter tree + sample JSON (highlighting is colored spans; textContent stays plain JSON)
    const req = body.locator('[data-testid="api-detail-request"]')
    await expect(req).toContainText('currency')
    await expect(req).toContainText('Request 请求参数')
    expect(req.locator('[data-testid="api-detail-json"] span.text-primary').first()).toBeVisible() // key highlight
    // Knot stores request parameters under a `body` root — the sample mirrors the tree as stored
    expect(JSON.parse(await req.locator('[data-testid="api-detail-json"]').textContent()!)).toEqual({ body: { currency: '' } })
    // response: two string fields, balance + currency
    const resp = body.locator('[data-testid="api-detail-response"]')
    await expect(resp).toContainText('balance')
    expect(JSON.parse(await resp.locator('[data-testid="api-detail-json"]').textContent()!)).toEqual({ body: { balance: '', currency: '' } })
    // URL sync (shareable-detail ruling 2026-11-20): ?api=<id> rides the address bar —
    // closing strips it, and a shared deep link reopens the same detail on arrival.
    await expect(page).toHaveURL(/\?api=\d+/)
    const sharedUrl = page.url()
    await page.locator('[data-testid="detail-panel-close"]').click()
    await expect(panel).toHaveCount(0)
    await expect(page).not.toHaveURL(/\?api=/)
    await page.goto(sharedUrl)
    await expect(panel).toBeVisible()
    await expect(panel).toContainText('查询余额')
    await page.locator('[data-testid="detail-panel-close"]').click()
  })

  test('bulk delete: check two rows → toolbar delete (2) → confirm → rows gone; no per-row delete', async ({ page }) => {
    await login(page, DEV) // entity:write; PM is read-only on this page
    await gotoApis(page)

    // rows no longer carry a delete entry (the group aside's delete is not a row action)
    await expect(tableRows(page).first().getByRole('button', { name: '删除', exact: true })).toHaveCount(0)

    // check the first two rows → the toolbar button count lights up
    const del = page.locator('[data-testid="apis-bulk-delete"]')
    await expect(del).toBeDisabled()
    const boxes = tableRows(page).locator('input[type="checkbox"]')
    await boxes.nth(0).check()
    await boxes.nth(1).check()
    await expect(del).toContainText('删除（2）')
    await expect(del).toBeEnabled()

    // danger confirm → both gone (the demo group has >=3 rows; remaining = baseline - 2)
    const before = await tableRows(page).count()
    await del.click()
    await page.locator('dialog.modal[open]').getByRole('button', { name: /删除|确定/ }).click()
    await expect(page.locator('.toast').filter({ hasText: '已删除 2 个接口' })).toBeVisible()
    await expect.poll(() => tableRows(page).count(), { message: 'bulk delete should remove exactly 2 rows' }).toBe(before - 2)
  })

  test('export: a single microservice scope (no second scope selector)', async ({ page }) => {
    await login(page, PM)
    await gotoApis(page)
    await page.getByRole('button', { name: '导出' }).click()

    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toBeVisible()
    // exactly one scope control: no radio group, no checked-APIs option
    await expect(box.locator('input[type="radio"]')).toHaveCount(0)
    const repoSel = box.locator('[data-testid="apis-export-repo"]')
    await expect(repoSel).toHaveValue('0')
    await expect(box).toContainText(/将导出该范围内 \d+ 个接口/)
    // picking core-banking narrows the count to that repo's attached-group APIs
    // (demo 13 + 2026-11-19 volume batch +1 -> core-banking group has 4 rows)
    await repoSel.selectOption({ label: 'core-banking' })
    await expect(box).toContainText('将导出该范围内 4 个接口')
    await box.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog[open]')).toHaveCount(0)
  })
})

// entry restructure (apis-entry): create interface / create group / import three entries + explicit group selection + import format badge
test.describe('API 接口页 · 入口重组', () => {
  test('顶部三入口可见（无权成员只读态照常渲染且保留 btn-disabled 守卫）', async ({ page }) => {
    // After the 2026-11-20 project-owner ruling PM = demo project owner (overlay grants entity:write); the read-only control switches to QA2 (member, no designation)
    await login(page, QA2)
    await gotoApis(page)

    const create = page.getByRole('button', { name: '新建接口' })
    const createGroup = page.getByRole('button', { name: '新建分组' })
    const importBtn = page.getByRole('button', { name: '导入' })
    await expect(create).toBeVisible()
    await expect(createGroup).toBeVisible()
    await expect(importBtn).toBeVisible()
    // canWrite guard semantics kept: PM (no entity:write) has three disabled buttons; export still follows in order
    await expect(create).toHaveClass(/btn-disabled/)
    await expect(createGroup).toHaveClass(/btn-disabled/)
    await expect(importBtn).toHaveClass(/btn-disabled/)
    await expect(page.getByRole('button', { name: '导出' })).toBeVisible()
  })

  test('新建接口不依赖选中分组：modal 显式选组 + 占位必选校验', async ({ page }) => {
    await login(page, DEV)
    await gotoApis(page)

    // the create-interface button is clickable with no group selected (no longer :disabled); choose a group explicitly in the modal
    await page.getByRole('button', { name: '新建接口' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toBeVisible()
    const groupSelect = box.locator('select').first() // 三个 select 中的第一个即「分组」
    await expect(groupSelect).toBeVisible()
    // the placeholder disabled option exists (same pattern as the defect feature), and the demo group is among the candidates
    const placeholder = groupSelect.locator('option', { hasText: '选择分组…' })
    await expect(placeholder).toBeDisabled()
    await expect(groupSelect.locator('option', { hasText: 'core-banking' })).toHaveCount(1)

    // validation failure must not send any write request: put the group back to the placeholder (users cannot click a disabled item, so clear it programmatically) and save directly
    const mutations: string[] = []
    page.on('request', (r) => {
      if (r.method() !== 'GET' && r.url().includes('/api/')) mutations.push(`${r.method()} ${r.url()}`)
    })
    await groupSelect.evaluate((el) => {
      ;(el as HTMLSelectElement).value = ''
      el.dispatchEvent(new Event('change', { bubbles: true }))
    })
    await box.getByRole('button', { name: '保存' }).click()

    // field-level error: role=alert inline hint + select-error styling (useForm required rule), modal stays in place
    await expect(box.locator('#err-groupId')).toBeVisible()
    await expect(box.locator('#err-groupId')).toHaveText('请选择分组')
    await expect(groupSelect).toHaveClass(/select-error/)
    await expect(groupSelect).toHaveAttribute('aria-invalid', 'true')
    expect(mutations).toEqual([])
    await expect(page.locator('dialog[open]')).toBeVisible()
  })

  test('新建分组：顶部入口直达建组弹窗，创建后左栏出现并选中', async ({ page }) => {
    await login(page, DEV)
    await gotoApis(page)

    // a top-level "New group" alongside the create API opens groupDlg directly (the small "New" in the left column keeps two entries)
    await page.getByRole('button', { name: '新建分组' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toContainText('新建分组')
    await box.getByPlaceholder('如：订单服务').fill('入口重组验证组')
    await box.getByRole('button', { name: '创建', exact: true }).click()

    // on create success: the new group appears in the left column and becomes selected (bg-primary/10); the empty-group guide points to the top-right entry
    const li = page.locator('aside ul li', { hasText: '入口重组验证组' })
    await expect(li).toBeVisible()
    await expect(li).toHaveClass(/bg-primary\/10/)
    await expect(page.getByText('该分组还没有接口，点击右上角「新建接口」添加')).toBeVisible()
  })

  test('导入弹窗：三种格式徽标 + 自动识别说明', async ({ page }) => {
    await login(page, DEV)
    await gotoApis(page)

    await page.getByRole('button', { name: '导入' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toBeVisible()
    // format rendered as badges (badge badge-ghost badge-sm) + short note
    await expect(box.getByText('OpenAPI 3.x', { exact: true })).toBeVisible()
    await expect(box.getByText('Postman v2.x', { exact: true })).toBeVisible()
    await expect(box.getByText('Knot JSON', { exact: true })).toBeVisible()
    await expect(box.getByText('上传 JSON 文件，格式自动识别')).toBeVisible()
    // the preview/import pair of buttons remains (preview = dryRun)
    await expect(box.getByRole('button', { name: '预览' })).toBeVisible()
    await expect(box.getByRole('button', { name: '导入', exact: true })).toBeVisible()
  })
})

// import wizard + zero-group empty state (apis-redesign 2026-11-13 section A): AC-B1/B2/B3.
// three cases run serially in order: B2 first runs the dryRun preview/confirm flow on demo data; B1 deletes all groups into the zero-group empty state
// verify both entries are reachable; B3 imports the full demo backup from the empty state (13 interfaces / 7 groups), which also verifies "import creates groups",
// and restores data to the API interface baseline 1[0-9] asserted by dashboard.spec (apis.spec runs first alphabetically; the whole run shares one backend).
test.describe('API 接口页 · 导入向导与空态', () => {
  // knot-json v1 export format (knot/backend/internal/services/import_knot.go: format=knot + version=1)
  const knotDoc = (groups: { name: string; apis: { name: string; method: string; endpoint: string }[] }[]) => ({
    format: 'knot', version: 1, exportedAt: '2026-11-13T00:00:00Z',
    groups: groups.map((g, gi) => ({
      name: g.name, order: gi,
      apis: g.apis.map((a, ai) => ({
        name: a.name, endpoint: a.endpoint, method: a.method, type: 'HTTP', order: ai, note: null,
        parameters: { request: [], response: [] },
      })),
    })),
  })

  // B2 preview case: 1 new group / 3 interfaces / 1 request param (CountNodes = request+response node count).
  // the third interface has an unknown type, so the backend emits a warnings line (unknown type ... normalized to "HTTP"),
  // used for a positive assertion that the Step 2 alert-warning list renders server text verbatim (untranslated).
  const previewFixture = {
    format: 'knot', version: 1, exportedAt: '2026-11-13T00:00:00Z',
    groups: [{
      name: 'e2e-preview-grp', order: 0,
      apis: [
        {
          name: 'e2e 预览接口A', endpoint: '/api/v1/e2e-preview-a', method: 'GET', type: 'HTTP', order: 0, note: null,
          parameters: { request: [{ name: 'q', type: 'string', required: true, description: '', children: [] }], response: [] },
        },
        { name: 'e2e 预览接口B', endpoint: '/api/v1/e2e-preview-b', method: 'POST', type: 'HTTP', order: 1, note: null, parameters: { request: [], response: [] } },
        { name: 'e2e 预览接口C', endpoint: '/api/v1/e2e-preview-c', method: 'GET', type: 'graphql', order: 2, note: null, parameters: { request: [], response: [] } },
      ],
    }],
  }

  // B3 restore case: replicates the 7 groups / 13 interfaces of internal/demo/demo.go (same order/name/method/path)
  const fullDemoFixture = knotDoc([
    {
      name: 'payment', apis: [
        { name: '网关路由转发', method: 'ANY', endpoint: '/api/v1/**' },
        { name: '创建支付单', method: 'POST', endpoint: '/api/v1/payments' },
        { name: '支付回调', method: 'POST', endpoint: '/api/v1/payments/callback' },
      ],
    },
    {
      name: 'core-banking', apis: [
        { name: '查询余额', method: 'GET', endpoint: '/api/v1/accounts/{id}/balance' },
        { name: '账户开户', method: 'POST', endpoint: '/api/v1/accounts' },
        { name: '冻结账户', method: 'POST', endpoint: '/api/v1/accounts/{id}/freeze' },
      ],
    },
    {
      name: 'loan', apis: [
        { name: '贷款申请', method: 'POST', endpoint: '/api/v1/loans' },
        { name: '贷款审批', method: 'POST', endpoint: '/api/v1/loans/{id}/approve' },
      ],
    },
    {
      name: 'risk', apis: [
        { name: '风控评分', method: 'POST', endpoint: '/api/v1/risk/score' },
        { name: '黑名单检查', method: 'POST', endpoint: '/api/v1/risk/blacklist' },
      ],
    },
    { name: 'reward', apis: [{ name: '积分发放', method: 'POST', endpoint: '/api/v1/notifications' }] },
    {
      name: 'customer', apis: [
        { name: '客户详情', method: 'GET', endpoint: '/api/v1/customers/{id}' },
        { name: 'KYC 提交', method: 'POST', endpoint: '/api/v1/customers/{id}/kyc' },
      ],
    },
    { name: 'wealth', apis: [] },
  ])

  test('AC-B2 dryRun 预览：格式徽标 + 四联计数 → 确认导入落库刷新', async ({ page }, testInfo) => {
    await login(page, DEV)
    await gotoApis(page)

    await page.getByRole('button', { name: '导入' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toBeVisible()

    // Step 1 (select file): two-step indicator + three format badges + two buttons (preview=dryRun / import=direct shortcut)
    await expect(box.getByText('选择文件')).toBeVisible()
    await expect(box.getByText('预览确认')).toBeVisible()
    await expect(box.getByRole('button', { name: '预览' })).toBeVisible()
    await expect(box.getByRole('button', { name: '导入', exact: true })).toBeVisible()

    const fixture = testInfo.outputPath('e2e-import-preview.json')
    fs.writeFileSync(fixture, JSON.stringify(previewFixture))
    await box.locator('input[type="file"]').setInputFiles(fixture)

    // preview -> Step 2: format badge knot-json + four stat counters (new groups / merged groups / imported interfaces / imported params)
    await box.getByRole('button', { name: '预览' }).click()
    await expect(box.locator('.badge', { hasText: 'knot-json' })).toBeVisible()
    const stat = (title: string) => box.locator('.stat', { hasText: title }).locator('.stat-value')
    await expect(stat('新建分组')).toHaveText('1')
    await expect(stat('合并分组')).toHaveText('0')
    await expect(stat('导入接口')).toHaveText('3')
    await expect(stat('导入参数')).toHaveText('1')
    // warnings is non-empty: the alert-warning list renders server text verbatim (not translated); the "does not block import" note is in the title row
    const warn = box.locator('.alert-warning')
    await expect(warn).toBeVisible()
    await expect(warn).toContainText('1 条警告')
    await expect(warn).toContainText('unknown type')

    // confirm import -> toast + modal closes + new group appears in the left column (list refresh)
    await box.getByRole('button', { name: '确认导入' }).click()
    await expectToast(page, '已导入 3 个接口')
    await expect(page.locator('dialog[open]')).toHaveCount(0)
    await expect(page.locator('main aside ul li', { hasText: 'e2e-preview-grp' })).toBeVisible()
  })

  test('AC-B1 零分组空态：双入口可达（导入文件可点开 modal，写守卫与常态一致）', async ({ page }) => {
    await login(page, DEV)
    await gotoApis(page)

    // delete all groups (inline delete -> confirmDialog OK; list refreshes after each deletion). Scope to the content area
    // group bar (main aside), to avoid hitting the Layout main nav aside ul li.
    const lis = page.locator('main aside ul li')
    while ((await lis.count()) > 0) {
      const before = await lis.count()
      const first = lis.first()
      await first.hover()
      await first.getByRole('button', { name: '删除', exact: true }).click()
      await page.locator('dialog.modal[open]', { hasText: '删除分组' }).getByRole('button', { name: '确定' }).click()
      await expect.poll(() => lis.count(), { message: '分组删除后左栏应少一行' }).toBe(before - 1)
    }

    // empty-state card (wireframe A-1): toolbar/aside not rendered; a note that import creates groups automatically; two equal entries
    await expect(page.getByText('还没有 API 分组')).toBeVisible()
    await expect(page.getByText(/导入会按文件内容自动创建分组/)).toBeVisible()
    await expect(page.locator('main aside')).toHaveCount(0)
    await expect(page.getByPlaceholder('搜索名称 / 路径（全部分组）')).toHaveCount(0)

    // entry one: New group -> the create-group dialog is reachable
    await page.getByRole('button', { name: '新建分组' }).click()
    const groupBox = page.locator('dialog[open] .modal-box')
    await expect(groupBox).toContainText('新建分组')
    await expect(groupBox.getByRole('button', { name: '创建', exact: true })).toBeVisible()
    await groupBox.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // entry two: Import file (empty-state specific name, no ambiguity with the toolbar "Import") -> the import wizard is reachable
    await page.getByRole('button', { name: '导入文件' }).click()
    const importBox = page.locator('dialog[open] .modal-box')
    await expect(importBox).toBeVisible()
    await expect(importBox.getByRole('button', { name: '预览' })).toBeVisible()
    await importBox.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // a member without permission (no entity:write) still gets both empty-state entries, disabled (write guard matches normal state)
    await login(page, QA2)
    await gotoApis(page)
    const create = page.getByRole('button', { name: '新建分组' })
    const importEntry = page.getByRole('button', { name: '导入文件' })
    await expect(create).toHaveClass(/btn-disabled/)
    await expect(importEntry).toHaveClass(/btn-disabled/)
  })

  test('AC-B3 分组非强制：零分组直接导入自动建组落库', async ({ page }, testInfo) => {
    // continues from the previous case: still in the zero-group empty state (same backend, serial)
    await login(page, DEV)
    await gotoApis(page)
    await expect(page.getByText('还没有 API 分组')).toBeVisible()

    // not blocked by "create a group first": importing a file in the empty state uses the direct shortcut (no preview step)
    await page.getByRole('button', { name: '导入文件' }).click()
    const box = page.locator('dialog[open] .modal-box')
    const fixture = testInfo.outputPath('e2e-import-full-demo.json')
    fs.writeFileSync(fixture, JSON.stringify(fullDemoFixture))
    await box.locator('input[type="file"]').setInputFiles(fixture)
    await box.getByRole('button', { name: '导入', exact: true }).click()

    // persistence: toast + modal closes + the group is auto-created by import (page-visible evidence of groupsCreated>0)
    await expectToast(page, '已导入 13 个接口')
    await expect(page.locator('dialog[open]')).toHaveCount(0)
    const aside = page.locator('main aside ul li')
    await expect(aside.filter({ hasText: 'core-banking' })).toBeVisible()
    await expect(aside.filter({ hasText: 'payment' })).toBeVisible()
    await expect(aside.filter({ hasText: 'customer' })).toBeVisible()
    // restore the data baseline for later specs: 13 interfaces / 7 groups (dashboard asserts API interfaces: 1[0-9])
    await expect(aside).toHaveCount(7)
    await expect(tableRows(page)).toHaveCount(3) // 首选分组 payment：网关路由转发 + 创建支付单 + 支付回调
  })
})

// select-all checkbox accessible name (review #16): the header checkbox was previously an unnamed checkbox for screen readers.
test('表头全选 checkbox 有可访问名', async ({ page }) => {
  await login(page, PM)
  await page.goto('/apis')
  await expect(page.getByRole('checkbox', { name: '全选' }).first()).toBeVisible()
})

// UIUX-H busy state: the edit entry first GET /knot/apis/:id for the param tree, then opens the dialog; previously there was no
// feedback (repeat clicks can send duplicate requests). Single-flight lock: after click the row button is disabled + spinner, released when the dialog opens.
test('编辑按钮 busy 态：慢 GET 下 disabled + spinner，完成后编辑弹窗打开', async ({ page }) => {
  await login(page, DEV)
  await gotoApis(page)

  // fulfill after a 500ms delay by forwarding the real response (route.fetch must forward; a bare fetch leaves the request hanging)
  await page.route(/\/api\/knot\/apis\/\d+$/, async (route) => {
    if (route.request().method() !== 'GET') {
      await route.continue()
      return
    }
    const resp = await route.fetch()
    await page.waitForTimeout(500)
    await route.fulfill({ response: resp })
  })

  const editBtn = tableRows(page).first().getByRole('button', { name: '编辑', exact: true })
  await editBtn.click()

  // inside the busy window: the button is truly disabled + spinner visible (double click locked)
  await expect(editBtn).toBeDisabled()
  await expect(editBtn.locator('.loading')).toBeVisible()

  // GET lands: the edit dialog opens (edit interface title)
  const box = page.locator('dialog[open] .modal-box')
  await expect(box).toContainText('编辑接口')
  await expect(editBtn).toBeEnabled()
})
