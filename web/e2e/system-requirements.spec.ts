import { test, expect, type Page } from '@playwright/test'
import { login, PM, authHeaders, tableRows, unwrap } from './helpers'

// 系统需求页（sidebar IA spec §3/§5，S6）：全局 feature×repo 需求单元列表 + 执行中筛选视图。
// 交付档案 seed（knowledge-archive T5）为归档前置直写了一条分片（余额查询与缓存失效）——
// 首用例先清掉它再断言空态引导文案；第二用例经 API 造一条真实分片，覆盖行渲染/行点击跳转/
// 筛选行为/Feature 执行 tab（用例间串行，造数用例必须排在空态用例之后）。
// 单文件重跑安全（S6 review minor）：reuseExistingServer 复用存活后端时旧分片会残留——
// 造数标题带 Date.now 后缀避免 strict-mode 多行命中，且每个用例开头按前缀清掉历史残留。
const SR_PREFIX = 'e2e 余额查询分片'
// T5 demo seed 的归档前置分片（feature「对公账户余额查询」×core-banking）：与 e2e 造数无关，
// 删除只影响本页列表展示（knowledge_records 行已落库，归档 e2e 不依赖该分片行存续）。
// The showcase shards (feature 行内转账限额管理, the fully-completed chain) are dropped too —
// showcase.spec.ts runs before this file (sh < sy) and its panel assertions already consumed them.
const DEMO_ARCHIVE_SR = '余额查询与缓存失效'
const SHOWCASE_SRS = ['转账限额校验', '超限人工审核', '限额参数配置']
async function cleanupE2eShards(page: Page) {
  const h = await authHeaders(page)
  const list = (await page.request.get('/api/system-requirements', { headers: h }).then(unwrap)) as any[]
  for (const sr of Array.isArray(list) ? list : []) {
    if (String(sr.title || '').startsWith(SR_PREFIX) || sr.title === DEMO_ARCHIVE_SR || SHOWCASE_SRS.includes(sr.title)) {
      await page.request.delete(`/api/system-requirements/${sr.id}`, { headers: h })
    }
  }
}

test.describe('系统需求页', () => {
  test('侧栏菜单 → /system-requirements；demo 无数据空态引导', async ({ page }) => {
    await login(page, PM)
    await cleanupE2eShards(page)
    const nav = page.getByRole('navigation', { name: '主导航' })

    // 研发流程组新成员：业务需求之后、测试用例之前（spec §2 顺序）
    await nav.getByRole('link', { name: '系统需求', exact: true }).click()
    await expect(page).toHaveURL(/\/system-requirements$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('系统需求')
    const flowTexts = await nav.locator('li:not([class*="menu-title"]) a').allInnerTexts()
    const flow = flowTexts.filter((t) => ['版本规划', '业务需求', '系统需求', '测试用例', '发布记录'].includes(t))
    expect(flow).toEqual(['版本规划', '业务需求', '系统需求', '测试用例', '发布记录'])

    // demo 无系统需求 → spec §5 空态引导「在业务需求详情中拆分系统需求」+ 去业务需求入口
    await expect(tableRows(page)).toHaveCount(0)
    const empty = page.locator('table tbody td[colspan="6"]')
    await expect(empty).toContainText('还没有系统需求——在业务需求详情中拆分系统需求')
    await empty.getByRole('button', { name: '去业务需求' }).click()
    await expect(page).toHaveURL(/\/features$/)
  })

  test('API 造数：列表行渲染、执行中筛选、行点击 → FeatureDetail 系统需求 tab', async ({ page }) => {
    await login(page, PM)
    const h = await authHeaders(page)
    // 单文件重跑安全：Date.now 后缀保证标题唯一，避免同名多行触发 strict-mode
    const title = `${SR_PREFIX} ${Date.now()}`

    // demo：feature「对公账户余额查询」（PM 为项目 owner，prd:write 过项目门）+ repo core-banking
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const feature = feats.find((f: any) => f.title === '对公账户余额查询')
    expect(feature).toBeTruthy()
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    const created = await page.request
      .post(`/api/features/${feature.id}/system-requirements`, {
        headers: h,
        data: { repo_id: repo.id, title },
      })
      .then(unwrap)
    expect(created.id).toBeTruthy()

    // 全部视图：行带 Feature/Repo/SR 标题投影与计数字段
    await page.goto('/system-requirements')
    const row = page.locator('table tbody tr', { hasText: title })
    await expect(row).toBeVisible()
    await expect(row).toContainText('对公账户余额查询')
    await expect(row).toContainText('core-banking')
    await expect(row).toContainText('0') // spec 版本数 / 在跑数均为 0

    // 执行中筛选（view=executions）：无在跑 pipeline → 分片被过滤，走「当前过滤条件下」空态
    await page.getByTestId('sysreq-view').selectOption('executions')
    await expect(page).toHaveURL(/\/system-requirements\?view=executions$/)
    await expect(row).toHaveCount(0)
    await expect(page.locator('table tbody td[colspan="6"]')).toContainText('当前过滤条件下没有系统需求')
    // 切回全部：行恢复
    await page.getByTestId('sysreq-view').selectOption('all')
    await expect(row).toBeVisible()

    // 行点击 → /projects/:pkey/features/:fkey?tab=sysreq，FeatureDetail 预选「系统需求」tab（查询参数消费后移除）
    await row.click()
    await expect(page).toHaveURL(new RegExp(`/projects/P\\d+/features/F\\d+(\\?tab=sysreq)?$`))
    await expect(page.getByRole('tab', { name: '系统需求' })).toHaveAttribute('aria-selected', 'true')
  })

  test('FeatureDetail 执行 tab：空态文案 + 新建入口预选 feature', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('row', { name: /对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()

    // sidebar IA §4：新增「执行」tab（demo 无流水线 → 空态 + 新建入口）
    await page.getByRole('tab', { name: '执行' }).click()
    await expect(page.getByText(/该功能还没有执行流水线/)).toBeVisible()
    await expect(page.getByRole('button', { name: '新建流水线' }).first()).toBeVisible()

    // 新建入口带 ?feature=<feature key> 预选（PipelinesNew onMounted 消费该查询；project 同步随行）
    await page.getByRole('button', { name: '新建流水线' }).first().click()
    await expect(page).toHaveURL(/\/pipelines\/new\?feature=F\d+&project=P\d+$/)
  })
})
