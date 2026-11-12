import { test, expect, type Page } from '@playwright/test'
import { login, PM, DEV, tableRows } from './helpers'

// 顶部导航到 /apis（sidebar IA：API 接口为「设计管理」手风琴子项）
async function gotoApis(page: Page) {
  await page.getByRole('navigation', { name: '主导航' }).locator('summary', { hasText: '设计管理' }).click()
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

// 入口重组（apis-entry）：新建接口 / 新建分组 / 导入三入口 + 分组显式选择 + 导入格式徽标
test.describe('API 接口页 · 入口重组', () => {
  test('顶部三入口可见（PM 只读态照常渲染且保留 btn-disabled 守卫）', async ({ page }) => {
    await login(page, PM)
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
      el.value = ''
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
