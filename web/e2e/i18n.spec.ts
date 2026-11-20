// i18n（规格 2026-11-11-i18n）：zh-CN 默认不回归由全量套件保证；本文件验证
// EN 切换即时生效、持久化、DB 英文基准下菜单正常翻译。
// 语言切换迁入设置·通用分区（2026-11-13 §C）：radio 行定位——endonym 文案「中文/English」
// 不随 locale 变化，getByRole('radio') 的可访问名即稳定锚点（无 data-testid 约定不变）。
import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap } from './helpers'

test('切 English：菜单/顶栏即时变英文，刷新保持', async ({ page }) => {
  await login(page, PM)
  await page.goto('/settings/general')
  await page.getByRole('radio', { name: 'English' }).check()
  // 侧栏菜单变英文（menu_registry key 字典）；S6 起 pipelines 菜单行停用，系统需求行上线
  // （主导航 aria-label 已入词典 layout.mainNav——随 locale 变化，定位改用稳定的 aside nav）
  await expect(page.locator('aside nav a', { hasText: 'Features' })).toBeVisible()
  await expect(page.locator('aside nav a', { hasText: 'System Requirements' })).toBeVisible()
  await expect(page.locator('aside nav a').filter({ hasText: /^Tasks$/ })).toBeVisible()
  await expect(page.locator('aside nav a', { hasText: '执行流水线' })).toHaveCount(0)
  // 设置分区子导航同步变英文（menu.general=General，2026-11-13 §C）
  await expect(
    page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name: 'General', exact: true }),
  ).toBeVisible()
  // 刷新保持（localStorage('sentia_lang') 持久化，radio 选中态随 locale 恢复）
  await page.reload()
  await expect(page.locator('aside nav a', { hasText: 'Features' })).toBeVisible()
  await expect(page.getByRole('radio', { name: 'English' })).toBeChecked()
  // 切回中文（S3 起 features zh 名为「业务需求」）
  await page.getByRole('radio', { name: '中文' }).check()
  await expect(page.locator('aside nav a', { hasText: '业务需求' })).toBeVisible()
  await expect(
    page.getByRole('navigation', { name: '设置分区' }).getByRole('link', { name: '通用', exact: true }),
  ).toBeVisible()
})

test('DB 英文基准：menu label 为英文、组名为英文键', async ({ page }) => {
  await login(page, PM)
  // page.request 不共享 localStorage 的 Bearer token，须 authHeaders 手工附加
  const menus = await page.request.get('/api/menus', { headers: await authHeaders(page) }).then(unwrap)
  const llm = menus.find((m: any) => m.key === 'features')
  expect(llm.label).toBe('Features')
})

// P1 验收（plan Task 6）：切 en 后抽查三个页面（Dashboard / Repos / Defects）的页面本体文案——
// 超出 P0 框架层（菜单/顶栏）的业务页整页英文达成证明；断言值与 en-US 词典逐字一致。
test('EN 整页抽查：Dashboard / Repos / Defects 页面本体文案为英文', async ({ page }) => {
  await login(page, PM)
  await page.goto('/settings/general')
  await page.getByRole('radio', { name: 'English' }).check()

  // Dashboard：过程度量区块标题（dash.processTitle）+ 北极星指标行（dash.releasedCount）
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Process Metrics' })).toBeVisible()
  await expect(page.getByText(/Released features: \d+/)).toBeVisible()

  // Repos：工具栏扫描导入按钮（repo.scanBtn）+ 表格列头（repo.colName）
  await page.goto('/repos')
  await expect(page.getByRole('button', { name: 'Scan & Import' })).toBeVisible()
  await expect(page.getByRole('columnheader', { name: 'Name', exact: true })).toBeVisible()

  // Defects：新建按钮（defect.create）+ 搜索 placeholder（defect.searchPh，D5 起为标题-only 服务端 q）
  await page.goto('/defects')
  await expect(page.getByRole('button', { name: 'New Defect' })).toBeVisible()
  await expect(page.getByPlaceholder('Search title')).toBeVisible()

  // 切回中文：默认体验不受 P1 影响（defect.create zh 基线）
  await page.goto('/settings/general')
  await page.getByRole('radio', { name: '中文' }).check()
  await page.goto('/defects')
  await expect(page.getByRole('button', { name: '新建缺陷' })).toBeVisible()
})
