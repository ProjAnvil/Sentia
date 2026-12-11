import { test, expect } from '@playwright/test'
import { login, PM, authHeaders, unwrap, featureUrlOf } from './helpers'

// delivery archive tab (knowledge-archive spec sections 9/10.3 phase 1 E1-E6 + archive index reachability).
// precondition data comes from the demo seed (T5): the main feature "corporate account balance query" has two final_spec rows (NULL group +
// one shard) and one release_pkg; the shard final_spec and release_pkg are already indexed, the NULL-group one
// indexed_at=nil is the "pending index" row. Version/title are always read from API/DOM (demo pins v1.0.0 and final v1,
// but the assertion does not hardcode the version prefix). Selector red line: use only role / data-testid / dialog.modal[open] named in section 9.

// API side reads the archive list of a feature (authHeaders: page.request does not share localStorage Bearer)
async function apiRecords(page: import('@playwright/test').Page, featureId: number | string) {
  const resp = await page.request
    .get(`/api/features/${featureId}/records`, { headers: await authHeaders(page) })
    .then(unwrap)
  return resp.records as {
    id: number
    source_type: 'final_spec' | 'release_pkg'
    title: string
    created_at: string
    indexed_at: string | null
  }[]
}

// find-or-create a feature with no archive (E4/E6 empty state; reuse-server rerun idempotent)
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
      data: { title, description: 'e2e 交付档案空态专用（无定稿/无发布）', project_id: jiade?.id ?? 0 },
    })
    .then(unwrap)
  return created.id as number
}

// enter the demo main feature detail from the feature list and return featureId (matches the location pattern of feature-detail.spec).
// human-key cutover: rows address features by key (F\d+) and the URL nests under the project.
async function openDemoFeature(page: import('@playwright/test').Page) {
  await page.goto('/features')
  await page.getByRole('row', { name: /查看业务需求 F\d+ 对公账户余额查询/ }).click()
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

    // spec section 3.2: placed after the release record; clicking sets aria-selected=true (built into the B1 tablist contract, new tabs inherit it)
    const tab = page.getByRole('tab', { name: '交付档案' })
    await expect(tab).toBeVisible()
    await tab.click()
    await expect(tab).toHaveAttribute('aria-selected', 'true')
    // panel mounts: the two demo fixture cards appear (skeleton gone)
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(2)

    // arrow keys: ArrowLeft lands on "Release records" (focus + selected), ArrowRight returns to "Delivery archive"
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
    // demo fixture contract: one final_spec (inserted directly, pending index) + one release_pkg (already indexed)
    expect(records).toHaveLength(2)
    expect(records.filter((r) => r.source_type === 'final_spec')).toHaveLength(1)
    expect(records.filter((r) => r.source_type === 'release_pkg')).toHaveLength(1)
    expect(records.filter((r) => r.indexed_at === null)).toHaveLength(1)

    await page.getByRole('tab', { name: '交付档案' }).click()

    // descending = server created_at DESC,id DESC; DOM testid sequence maps one-to-one with the API sequence (section 5.1 single timeline)
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(2)
    const domIds = await page
      .locator('[data-testid^="archive-record-"]')
      .evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.testid!.slice('archive-record-'.length)))
    expect(domIds).toEqual(records.map((r) => String(r.id)))

    // type badge (single source of copy in ui/labels.ts) and title: read from the API, do not hardcode the version
    for (const r of records) {
      const card = page.getByTestId(`archive-record-${r.id}`)
      await expect(card).toBeVisible()
      const badge = r.source_type === 'release_pkg' ? '发布包' : 'spec 定稿'
      await expect(card.getByText(badge, { exact: true })).toBeVisible()
      await expect(card).toContainText(r.title)
    }

    // chips filter (section 5.1: all/final-spec/release-package, client-side only)
    await page.getByTestId('archive-filter-release_pkg').click()
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(1)
    await page.getByTestId('archive-filter-final_spec').click()
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(1)
    await page.getByTestId('archive-filter-all').click()
    await expect(page.locator('[data-testid^="archive-record-"]')).toHaveCount(2)
  })

  test('E3 详情全文：只读 pre + 详情区仅关闭按钮（#M5）', async ({ page }) => {
    await login(page, PM)
    const fid = await openDemoFeature(page)
    const records = await apiRecords(page, fid)
    const rel = records.find((r) => r.source_type === 'release_pkg')!
    // read the full detail from the API then assert against the DOM (do not hardcode version/title)
    const detail = await page.request
      .get(`/api/features/${fid}/records/${rel.id}`, { headers: await authHeaders(page) })
      .then(unwrap)

    await page.getByRole('tab', { name: '交付档案' }).click()
    await page.getByTestId(`archive-record-${rel.id}`).click()

    // spec section 9 #4: dialog.modal[open] + heading contains the record title; body pre is read-only (section 9 #5)
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toBeVisible()
    await expect(dlg.getByRole('heading')).toContainText(rel.title)
    const pre = dlg.getByTestId('archive-record-content')
    await expect(pre).toBeVisible()
    await expect(pre).toContainText((detail.content as string).slice(0, 30))

    // read-only hard guarantee: the modal has no buttons except close (fd.close) and native backdrop close, and no input controls
    await expect(dlg.getByRole('button').filter({ hasNotText: /^(关闭|close)$/ })).toHaveCount(0)
    await expect(dlg.getByRole('button', { name: '关闭', exact: true })).toBeVisible()
    await expect(dlg.locator('input, select, textarea')).toHaveCount(0)

    // close to exit
    await dlg.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.locator('dialog.modal[open]')).toHaveCount(0)
  })

  test('E4 空态：无归档 feature 显示 archive-empty 引导文案', async ({ page }) => {
    await login(page, PM)
    const fid = await ensureEmptyFeature(page, 'archive-empty-e2e')
    const h0 = await authHeaders(page)
    await page.goto(await featureUrlOf(page, h0, fid))
    await page.getByRole('tab', { name: '交付档案' }).click()

    // spec section 9 #3 + US-4: empty/emptyHint are two separate keys as sentences; no cards, no leftover skeleton
    const empty = page.getByTestId('archive-empty')
    await expect(empty).toBeVisible()
    await expect(empty).toContainText('暂无归档记录')
    await expect(empty).toContainText('spec 定稿（B4）与发布（B8）后将自动归档')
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

    // spec section 9 #6: getByText("pending index") inside the card (unique copy); indexed title hovers indexed_at (section 5.2)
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

    // language switch entry is at /settings/general (radio location pattern matches i18n.spec)
    await page.goto('/settings/general')
    await page.getByRole('radio', { name: 'English' }).check()

    await page.goto(await featureUrlOf(page, h0, fid))
    const tab = page.getByRole('tab', { name: 'Delivery Archive' })
    await expect(tab).toBeVisible()
    await tab.click()
    await expect(tab).toHaveAttribute('aria-selected', 'true')

    // section 8 en-US dictionary: empty/emptyHint are English
    const empty = page.getByTestId('archive-empty')
    await expect(empty).toBeVisible()
    await expect(empty).toContainText('No archive records yet')
    await expect(empty).toContainText('Finalize a spec (B4) or publish (B8) and records will appear here')
  })

  test('归档索引可达性：chatbot 检索路径命中 archive 分片（degraded 片段含引用）', async ({ page }) => {
    await login(page, PM)

    // no chat e2e precedent: use POST /api/chat (chatbot uses the same retrieval path Store.Search -> citations).
    // demo has no llm.base configured -> StreamAsk takes the degraded branch: returns retrieved fragments + citations directly (chatbot.go
    // degradedFragmentAnswer), turning "archive row is indexed in vec0 and retrievable" into a deterministic assertion surface.
    // the query term is unique to the demo shard final_spec (ledger_entries / double-entry, unique in the DB), to avoid
    // feature PRD and other indexed entities compete for top-k.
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
    // the archive row is reachable through the chatbot retrieval path: title is knowledge_records.title (feature name + final spec)
    expect(archived.length).toBeGreaterThan(0)
    expect(archived.some((c) => c.title.includes('spec 定稿') && c.title.includes('对公账户余额查询'))).toBe(true)
    expect(ans.text).toContain('【archive】')
  })
})
