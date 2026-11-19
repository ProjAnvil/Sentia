import { test, expect, type Page } from '@playwright/test'
import fs from 'node:fs'
import { login, PM, DEV, QA2, tableRows, expectToast } from './helpers'

// 顶部导航到 /apis（sidebar IA 2026-11-19：API 接口为「元数据 · 设计管理」子块子项，平铺直链）
async function gotoApis(page: Page) {
  await page.getByRole('link', { name: 'API 接口' }).click()
  await expect(page).toHaveURL(/\/apis$/)
}

test.describe('API 接口页', () => {
  test('搜索框输入过滤列表（防抖后行数变化，清空恢复）', async ({ page }) => {
    await login(page, PM)
    await gotoApis(page)

    // 分组视图基线：demo 首分组（core-banking）3 条接口
    const rows = tableRows(page)
    await expect(rows.first()).toBeVisible()
    const baseline = await rows.count()
    expect(baseline).toBeGreaterThanOrEqual(2)

    // 输入关键词 → 服务端跨分组搜索（300ms 防抖 + 请求），断言结果收敛到唯一匹配行
    await page.getByPlaceholder('搜索名称 / 路径（全部分组）').fill('网关')
    await expect(page.getByText(/搜索「网关」共 \d+ 条/)).toBeVisible()
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toContainText('网关路由转发')
    // 搜索模式多出「分组」列，可跳回分组视图
    await expect(rows.first()).toContainText('payment')

    // 清空关键词 → 立即回到当前分组视图（不发请求、行数恢复基线）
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

    // search pins 查询余额 (core-banking · 账户): request=currency, response=balance+currency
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
    // (demo 13 + 2026-11-19 加厚批次 +1 → core-banking 组 4 条)
    await repoSel.selectOption({ label: 'core-banking' })
    await expect(box).toContainText('将导出该范围内 4 个接口')
    await box.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog[open]')).toHaveCount(0)
  })
})

// 入口重组（apis-entry）：新建接口 / 新建分组 / 导入三入口 + 分组显式选择 + 导入格式徽标
test.describe('API 接口页 · 入口重组', () => {
  test('顶部三入口可见（无权成员只读态照常渲染且保留 btn-disabled 守卫）', async ({ page }) => {
    // 2026-11-20 项目owner裁决后 PM=demo 项目 owner（overlay 授 entity:write）——只读对照换成 QA2（member、无 designation）
    await login(page, QA2)
    await gotoApis(page)

    const create = page.getByRole('button', { name: '新建接口' })
    const createGroup = page.getByRole('button', { name: '新建分组' })
    const importBtn = page.getByRole('button', { name: '导入' })
    await expect(create).toBeVisible()
    await expect(createGroup).toBeVisible()
    await expect(importBtn).toBeVisible()
    // canWrite 守卫语义保留：PM（无 entity:write）三入口 btn-disabled；导出仍随后顺排
    await expect(create).toHaveClass(/btn-disabled/)
    await expect(createGroup).toHaveClass(/btn-disabled/)
    await expect(importBtn).toHaveClass(/btn-disabled/)
    await expect(page.getByRole('button', { name: '导出' })).toBeVisible()
  })

  test('新建接口不依赖选中分组：modal 显式选组 + 占位必选校验', async ({ page }) => {
    await login(page, DEV)
    await gotoApis(page)

    // 新建接口按钮无选中组也可点（不再 :disabled），modal 内显式选择分组
    await page.getByRole('button', { name: '新建接口' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toBeVisible()
    const groupSelect = box.locator('select').first() // 三个 select 中的第一个即「分组」
    await expect(groupSelect).toBeVisible()
    // 占位 disabled option 存在（同缺陷 feature 模式），且 demo 分组在候选中
    const placeholder = groupSelect.locator('option', { hasText: '选择分组…' })
    await expect(placeholder).toBeDisabled()
    await expect(groupSelect.locator('option', { hasText: 'core-banking' })).toHaveCount(1)

    // 校验失败不得发出任何写请求：把分组停回占位（用户无法点禁用项，程序置空模拟）后直接保存
    const mutations: string[] = []
    page.on('request', (r) => {
      if (r.method() !== 'GET' && r.url().includes('/api/')) mutations.push(`${r.method()} ${r.url()}`)
    })
    await groupSelect.evaluate((el) => {
      ;(el as HTMLSelectElement).value = ''
      el.dispatchEvent(new Event('change', { bubbles: true }))
    })
    await box.getByRole('button', { name: '保存' }).click()

    // 字段级错误：role=alert 行内提示 + select-error 样式（useForm required 规则），模态留在原位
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

    // 与新建接口平级的顶部「新建分组」直达 groupDlg（左栏小「新建」保留双入口）
    await page.getByRole('button', { name: '新建分组' }).click()
    const box = page.locator('dialog[open] .modal-box')
    await expect(box).toContainText('新建分组')
    await box.getByPlaceholder('如：订单服务').fill('入口重组验证组')
    await box.getByRole('button', { name: '创建', exact: true }).click()

    // 创建成功：左栏出现新分组并成为选中态（bg-primary/10），空分组引导文案指向右上角入口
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
    // 格式徽标化（badge badge-ghost badge-sm）+ 短说明
    await expect(box.getByText('OpenAPI 3.x', { exact: true })).toBeVisible()
    await expect(box.getByText('Postman v2.x', { exact: true })).toBeVisible()
    await expect(box.getByText('Knot JSON', { exact: true })).toBeVisible()
    await expect(box.getByText('上传 JSON 文件，格式自动识别')).toBeVisible()
    // 预览/导入双按钮仍在（预览= dryRun）
    await expect(box.getByRole('button', { name: '预览' })).toBeVisible()
    await expect(box.getByRole('button', { name: '导入', exact: true })).toBeVisible()
  })
})

// 导入向导 + 零分组空态（apis-redesign 2026-11-13 §A）：AC-B1/B2/B3。
// 三个用例按序串行：B2 先在 demo 数据上走 dryRun 预览确认流；B1 删光分组进入零分组空态
// 验证双入口可达；B3 从空态直接导入全量 demo 备份（13 接口/7 分组）——既验证「导入自动建组」，
// 又把数据还原到 dashboard.spec 断言的 API 接口：1[0-9] 基线（apis.spec 按字母序最先跑，全 run 共享后端）。
test.describe('API 接口页 · 导入向导与空态', () => {
  // knot-json v1 导出格式（knot/backend/internal/services/import_knot.go：format=knot + version=1）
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

  // B2 预览用例：1 个新分组 / 3 个接口 / 1 个请求参数（CountNodes = request+response 节点数）。
  // 第三个接口带未知 type，后端会产出一条 warnings 原文（unknown type … normalized to "HTTP"），
  // 用于正向断言 Step2 的 alert-warning 警告列表按服务端原文渲染（不翻译）。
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

  // B3 还原用例：复刻 internal/demo/demo.go 的 7 分组 13 接口（顺序/名称/方法/路径一致）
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

    // Step1（选择文件）：两步指示 + 三格式徽标 + 双按钮（预览=dryRun / 导入=直提快捷路径）
    await expect(box.getByText('选择文件')).toBeVisible()
    await expect(box.getByText('预览确认')).toBeVisible()
    await expect(box.getByRole('button', { name: '预览' })).toBeVisible()
    await expect(box.getByRole('button', { name: '导入', exact: true })).toBeVisible()

    const fixture = testInfo.outputPath('e2e-import-preview.json')
    fs.writeFileSync(fixture, JSON.stringify(previewFixture))
    await box.locator('input[type="file"]').setInputFiles(fixture)

    // 预览 → Step2：识别格式徽标 knot-json + stats 四联计数（新建分组/合并分组/导入接口/导入参数）
    await box.getByRole('button', { name: '预览' }).click()
    await expect(box.locator('.badge', { hasText: 'knot-json' })).toBeVisible()
    const stat = (title: string) => box.locator('.stat', { hasText: title }).locator('.stat-value')
    await expect(stat('新建分组')).toHaveText('1')
    await expect(stat('合并分组')).toHaveText('0')
    await expect(stat('导入接口')).toHaveText('3')
    await expect(stat('导入参数')).toHaveText('1')
    // warnings 非空：alert-warning 列表按服务端原文渲染（不翻译），「不影响导入」说明在标题行
    const warn = box.locator('.alert-warning')
    await expect(warn).toBeVisible()
    await expect(warn).toContainText('1 条警告')
    await expect(warn).toContainText('unknown type')

    // 确认导入 → toast + modal 关闭 + 左栏新分组出现（列表刷新）
    await box.getByRole('button', { name: '确认导入' }).click()
    await expectToast(page, '已导入 3 个接口')
    await expect(page.locator('dialog[open]')).toHaveCount(0)
    await expect(page.locator('main aside ul li', { hasText: 'e2e-preview-grp' })).toBeVisible()
  })

  test('AC-B1 零分组空态：双入口可达（导入文件可点开 modal，写守卫与常态一致）', async ({ page }) => {
    await login(page, DEV)
    await gotoApis(page)

    // 删光全部分组（行内删除 → confirmDialog 确定；每删一个列表刷新）。定位收敛到内容区
    // 分组栏（main aside），避免命中 Layout 主导航的 aside ul li。
    const lis = page.locator('main aside ul li')
    while ((await lis.count()) > 0) {
      const before = await lis.count()
      const first = lis.first()
      await first.hover()
      await first.getByRole('button', { name: '删除', exact: true }).click()
      await page.locator('dialog.modal[open]', { hasText: '删除分组' }).getByRole('button', { name: '确定' }).click()
      await expect.poll(() => lis.count(), { message: '分组删除后左栏应少一行' }).toBe(before - 1)
    }

    // 空态卡（线框 A-1）：工具栏/aside 不渲染；导入会自动建组的说明文案；双入口平级
    await expect(page.getByText('还没有 API 分组')).toBeVisible()
    await expect(page.getByText(/导入会按文件内容自动创建分组/)).toBeVisible()
    await expect(page.locator('main aside')).toHaveCount(0)
    await expect(page.getByPlaceholder('搜索名称 / 路径（全部分组）')).toHaveCount(0)

    // 入口一：新建分组 → 建组弹窗可达
    await page.getByRole('button', { name: '新建分组' }).click()
    const groupBox = page.locator('dialog[open] .modal-box')
    await expect(groupBox).toContainText('新建分组')
    await expect(groupBox.getByRole('button', { name: '创建', exact: true })).toBeVisible()
    await groupBox.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // 入口二：导入文件（空态专用名，不与工具栏「导入」歧义）→ 导入向导可达
    await page.getByRole('button', { name: '导入文件' }).click()
    const importBox = page.locator('dialog[open] .modal-box')
    await expect(importBox).toBeVisible()
    await expect(importBox.getByRole('button', { name: '预览' })).toBeVisible()
    await importBox.getByRole('button', { name: '取消' }).click()
    await expect(page.locator('dialog[open]')).toHaveCount(0)

    // 无权成员（无 entity:write）空态双入口照常渲染且 btn-disabled（写守卫与常态一致）
    await login(page, QA2)
    await gotoApis(page)
    const create = page.getByRole('button', { name: '新建分组' })
    const importEntry = page.getByRole('button', { name: '导入文件' })
    await expect(create).toHaveClass(/btn-disabled/)
    await expect(importEntry).toHaveClass(/btn-disabled/)
  })

  test('AC-B3 分组非强制：零分组直接导入自动建组落库', async ({ page }, testInfo) => {
    // 承接上一用例：当前仍是零分组空态（同一后端串行）
    await login(page, DEV)
    await gotoApis(page)
    await expect(page.getByText('还没有 API 分组')).toBeVisible()

    // 不被「先建分组」阻断：空态导入文件 → 直提导入（快捷路径，不经预览步）
    await page.getByRole('button', { name: '导入文件' }).click()
    const box = page.locator('dialog[open] .modal-box')
    const fixture = testInfo.outputPath('e2e-import-full-demo.json')
    fs.writeFileSync(fixture, JSON.stringify(fullDemoFixture))
    await box.locator('input[type="file"]').setInputFiles(fixture)
    await box.getByRole('button', { name: '导入', exact: true }).click()

    // 落库：toast + modal 关闭 + 分组由导入自动创建（groupsCreated>0 的页面可见证据）
    await expectToast(page, '已导入 13 个接口')
    await expect(page.locator('dialog[open]')).toHaveCount(0)
    const aside = page.locator('main aside ul li')
    await expect(aside.filter({ hasText: 'core-banking' })).toBeVisible()
    await expect(aside.filter({ hasText: 'payment' })).toBeVisible()
    await expect(aside.filter({ hasText: 'customer' })).toBeVisible()
    // 还原后续 spec 的数据基线：13 接口 / 7 分组（dashboard 断言 API 接口：1[0-9]）
    await expect(aside).toHaveCount(7)
    await expect(tableRows(page)).toHaveCount(3) // 首选分组 payment：网关路由转发 + 创建支付单 + 支付回调
  })
})

// 全选 checkbox 可访问名（review #16）：表头 checkbox 此前对读屏器是无名复选框。
test('表头全选 checkbox 有可访问名', async ({ page }) => {
  await login(page, PM)
  await page.goto('/apis')
  await expect(page.getByRole('checkbox', { name: '全选' }).first()).toBeVisible()
})

// UIUX-H busy 态：编辑入口先 GET /knot/apis/:id 拉参数树再开弹窗——慢响应下此前无任何
// 反馈（可连点重复发请求）。单飞锁：点击后该行按钮 disabled + spinner，弹窗打开即释放。
test('编辑按钮 busy 态：慢 GET 下 disabled + spinner，完成后编辑弹窗打开', async ({ page }) => {
  await login(page, DEV)
  await gotoApis(page)

  // 延迟 500ms 后 fulfill 转交真实响应（route.fetch 必须转交——裸 fetch 会让请求永久挂起）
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

  // busy 窗口内：按钮真 disabled + spinner 可见（连点被锁死）
  await expect(editBtn).toBeDisabled()
  await expect(editBtn.locator('.loading')).toBeVisible()

  // GET 落地：编辑弹窗打开（编辑接口标题）
  const box = page.locator('dialog[open] .modal-box')
  await expect(box).toContainText('编辑接口')
  await expect(editBtn).toBeEnabled()
})
