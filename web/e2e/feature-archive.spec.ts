import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap, featureUrlOf } from './helpers'

// 交付档案 tab（knowledge-archive spec §9/§10.3 期1 E1-E6 + 归档索引可达性）。
// 前置数据来自 demo seed（T5）：主 feature「对公账户余额查询」带两条 frozen_spec（NULL 组 +
// 一个分片）与一条 release_pkg，其中分片 frozen_spec 与 release_pkg 已入索引，NULL 组那条
// indexed_at=nil 即「待索引」行。版本号/标题一律从 API/DOM 实读（demo 钉 v1.0.0 与冻结 v1，
// 但断言不硬编码版本前缀）。选择器红线：只用 role / data-testid / §9 明示的 dialog.modal[open]。

// API 侧读某 feature 的归档列表（authHeaders：page.request 不共享 localStorage 的 Bearer）
async function apiRecords(page: import('@playwright/test').Page, featureId: number | string) {
  const resp = await page.request
    .get(`/api/features/${featureId}/records`, { headers: await authHeaders(page) })
    .then(unwrap)
  return resp.records as {
    id: number
    source_type: 'frozen_spec' | 'release_pkg'
    title: string
    created_at: string
    indexed_at: string | null
  }[]
}

// find-or-create 一个无归档 feature（E4/E6 空态；复用服务器重跑幂等）
async function ensureEmptyFeature(page: import('@playwright/test').Page, title: string) {
  const h = await authHeaders(page)
  const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
  const jiade = projects.find((p: any) => p.name === 'Jiade 银行微缩系统')
  const features = await page.request.get('/api/features', { headers: h }).then(unwrap)
  const list: any[] = Array.isArray(features) ? features : (features.features ?? [])
  const found = list.find((f: any) => f.title === title)
  if (found) return found.id as number
  const created = await page.request
    .post('/api/features', {
      headers: h,
      data: { title, description: 'e2e 交付档案空态专用（无冻结/无发布）', project_id: jiade?.id ?? 0 },
    })
    .then(unwrap)
  return created.id as number
}

// 从功能列表进入 demo 主 feature 详情，返回 featureId（对齐 feature-detail.spec 的定位模式）。
// human-key cutover: rows address features by key (F\d+) and the URL nests under the project.
async function openDemoFeature(page: import('@playwright/test').Page) {
  await page.goto('/features')
  await page.getByRole('row', { name: /查看功能 F\d+ 对公账户余额查询/ }).click()
  await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()
  const fkey = page.url().match(/\/features\/(F\d+)$/)![1]
  const h = await authHeaders(page)
  const list = await page.request.get('/api/features', { headers: h }).then(unwrap)
  return Number((Array.isArray(list) ? list : list.features ?? []).find((x: any) => x.key === fkey).id)
}

test.describe('交付档案 tab', () => {
  test('E1 tab 存在可切换 + 方向键可达（tablist 契约）', async ({ page }) => {
    await login(page, PM)
    await openDemoFeature(page)

    // spec §3.2：位于发布单之后；点击后 aria-selected=true（B1 tablist 契约内建，新 tab 自动继承）
    const tab = page.getByRole('tab', { name: '交付档案' })
    await expect(tab).toBeVisible()
    await tab.click()
    await expect(tab).toHaveAttribute('aria-selected', 'true')
    // 面板挂载：demo 造数两张卡片出现（骨架退场）
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(2)

    // 方向键：ArrowLeft 落到「发布单」（聚焦 + 选中），ArrowRight 回「交付档案」
    await page.keyboard.press('ArrowLeft')
    const releases = page.getByRole('tab', { name: '发布单' })
    await expect(releases).toBeFocused()
    await expect(releases).toHaveAttribute('aria-selected', 'true')
    await expect(tab).toHaveAttribute('aria-selected', 'false')
    await page.keyboard.press('ArrowRight')
    await expect(tab).toBeFocused()
    await expect(tab).toHaveAttribute('aria-selected', 'true')
  })

  test('E2 归档列表：卡片 testid/类型徽标/倒序 + chips 过滤', async ({ page }) => {
    await login(page, PM)
    const fid = await openDemoFeature(page)
    const records = await apiRecords(page, fid)
    // demo 造数契约：一条 frozen_spec（直插，待索引）+ 一条 release_pkg（已入索引）
    expect(records).toHaveLength(2)
    expect(records.filter((r) => r.source_type === 'frozen_spec')).toHaveLength(1)
    expect(records.filter((r) => r.source_type === 'release_pkg')).toHaveLength(1)
    expect(records.filter((r) => r.indexed_at === null)).toHaveLength(1)

    await page.getByRole('tab', { name: '交付档案' }).click()

    // 倒序 = 服务端 created_at DESC,id DESC —— DOM testid 序列与 API 序列逐一对应（§5.1 单一时间轴）
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(2)
    const domIds = await page
      .locator('[data-testid^="archive-record-"]')
      .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.testid!.slice('archive-record-'.length)))
    expect(domIds).toEqual(records.map((r) => String(r.id)))

    // 类型徽标（文案单源 ui/labels.ts）与标题：从 API 实读，不硬编码版本号
    for (const r of records) {
      const card = page.getByTestId(`archive-record-${r.id}`)
      await expect(card).toBeVisible()
      const badge = r.source_type === 'release_pkg' ? '发布包' : 'spec 冻结'
      await expect(card.getByText(badge, { exact: true })).toBeVisible()
      await expect(card).toContainText(r.title)
    }

    // chips 过滤（§5.1：全部/spec 冻结/发布包，纯客户端）
    await page.getByTestId('archive-filter-release_pkg').click()
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(1)
    await page.getByTestId('archive-filter-frozen_spec').click()
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(1)
    await page.getByTestId('archive-filter-all').click()
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(2)
  })

  test('E3 详情全文：只读 pre + 详情区仅关闭按钮（#M5）', async ({ page }) => {
    await login(page, PM)
    const fid = await openDemoFeature(page)
    const records = await apiRecords(page, fid)
    const rel = records.find((r) => r.source_type === 'release_pkg')!
    // 详情全文从 API 实读再对 DOM 断言（勿硬编码版本/标题）
    const detail = await page.request
      .get(`/api/features/${fid}/records/${rel.id}`, { headers: await authHeaders(page) })
      .then(unwrap)

    await page.getByRole('tab', { name: '交付档案' }).click()
    await page.getByTestId(`archive-record-${rel.id}`).click()

    // spec §9 #4：dialog.modal[open] + heading 含记录 title；正文 pre 只读（§9 #5）
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toBeVisible()
    await expect(dlg.getByRole('heading')).toContainText(rel.title)
    const pre = dlg.getByTestId('archive-record-content')
    await expect(pre).toBeVisible()
    await expect(pre).toContainText((detail.content as string).slice(0, 30))

    // 只读硬保证：modal 内除关闭（fd.close）与 backdrop 原生 close 外无任何按钮，无输入控件
    await expect(dlg.getByRole('button').filter({ hasNotText: /^(关闭|close)$/ })).toHaveCount(0)
    await expect(dlg.getByRole('button', { name: '关闭', exact: true })).toBeVisible()
    await expect(dlg.locator('input, select, textarea')).toHaveCount(0)

    // 关闭退出
    await dlg.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.locator('dialog.modal[open]')).toHaveCount(0)
  })

  test('E4 空态：无归档 feature 显示 archive-empty 引导文案', async ({ page }) => {
    await login(page, PM)
    const fid = await ensureEmptyFeature(page, 'archive-empty-e2e')
    const h0 = await authHeaders(page)
    await page.goto(await featureUrlOf(page, h0, fid))
    await page.getByRole('tab', { name: '交付档案' }).click()

    // spec §9 #3 + US-4：empty/emptyHint 两键各成句；无卡片、无残留骨架
    const empty = page.getByTestId('archive-empty')
    await expect(empty).toBeVisible()
    await expect(empty).toContainText('暂无归档记录')
    await expect(empty).toContainText('spec 冻结（B4）与发布（B8）后将自动归档')
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(0)
    await expect(page.getByTestId('archive-skeleton')).toHaveCount(0)
  })

  test('E5 索引徽标：待索引 warning 可见，已入索引带悬浮时间', async ({ page }) => {
    await login(page, PM)
    const fid = await openDemoFeature(page)
    const records = await apiRecords(page, fid)
    const pending = records.find((r) => r.indexed_at === null)!
    const indexed = records.find((r) => r.indexed_at !== null)!

    await page.getByRole('tab', { name: '交付档案' }).click()

    // spec §9 #6：卡片内 getByText('待索引')（文案唯一）；已入索引 title 悬浮 indexed_at（§5.2）
    const pendingCard = page.getByTestId(`archive-record-${pending.id}`)
    await expect(pendingCard.getByText('待索引')).toBeVisible()
    const indexedCard = page.getByTestId(`archive-record-${indexed.id}`)
    await expect(indexedCard.getByText('已入索引')).toBeVisible()
    await expect(indexedCard.getByText('已入索引')).toHaveAttribute('title', indexed.indexed_at)
  })

  test('E6 切 en：tab 名 Delivery Archive + 空态英文', async ({ page }) => {
    await login(page, PM)
    const fid = await ensureEmptyFeature(page, 'archive-empty-en-e2e')
    const h0 = await authHeaders(page)

    // 语言切换入口在 /settings/general（radio 定位模式对齐 i18n.spec）
    await page.goto('/settings/general')
    await page.getByRole('radio', { name: 'English' }).check()

    await page.goto(await featureUrlOf(page, h0, fid))
    const tab = page.getByRole('tab', { name: 'Delivery Archive' })
    await expect(tab).toBeVisible()
    await tab.click()
    await expect(tab).toHaveAttribute('aria-selected', 'true')

    // §8 en-US 词典：empty/emptyHint 英文
    const empty = page.getByTestId('archive-empty')
    await expect(empty).toBeVisible()
    await expect(empty).toContainText('No archive records yet')
    await expect(empty).toContainText('Freeze a spec (B4) or publish (B8) and records will appear here')
  })

  test('归档索引可达性：chatbot 检索路径命中 archive 分片（degraded 片段含引用）', async ({ page }) => {
    await login(page, PM)

    // 无 chat e2e 先例：走 POST /api/chat（chatbot 同一条检索路径 Store.Search → citations）。
    // demo 未配 llm.base → StreamAsk 走 degraded 分支：直接返回检索片段 + citations（chatbot.go
    // degradedFragmentAnswer），恰好把「归档行已入 vec0 索引、可被检索」变成确定性断言面。
    // 查询词取 demo 分片 frozen_spec 独有词（ledger_entries/复式记账，全库唯一），避免与
    // feature PRD 等已索引实体抢 top-k。
    const res = await page.request.post('/api/chat', {
      headers: await authHeaders(page),
      data: { message: 'ledger_entries 复式记账 余额快照' },
    })
    expect(res.ok()).toBeTruthy()
    const body = await res.text()
    const events = body
      .trim()
      .split('\n\n')
      .map((block) => ({ ev: /^event: (.+)$/m.exec(block)?.[1], raw: /^data: (.+)$/m.exec(block)?.[1] }))
      .filter((e) => e.ev && e.raw)
    const done = events.find((e) => e.ev === 'done')
    expect(done).toBeTruthy()
    const ans = JSON.parse(done!.raw!) as {
      text: string
      degraded: boolean
      citations: { entity_type: string; title: string; excerpt: string }[]
    }
    expect(ans.degraded).toBe(true)
    const archived = ans.citations.filter((c) => c.entity_type === 'archive')
    // 归档行可被 chatbot 检索路径搜到：title 即 knowledge_records.title（含 feature 名 + spec 冻结）
    expect(archived.length).toBeGreaterThan(0)
    expect(archived.some((c) => c.title.includes('spec 冻结') && c.title.includes('对公账户余额查询'))).toBe(true)
    expect(ans.text).toContain('【archive】')
  })
})
