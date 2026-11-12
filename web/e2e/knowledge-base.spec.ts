import { test, expect } from '@playwright/test'
import { login, ADMIN, DEV, authHeaders } from './helpers'

// 知识库页（sidebar IA spec §2/§5，S7 + §14.10 升级）：repo 分组四件套浏览 + md 渲染 + 跨库搜索。
// demo seed 不写 kb_docs（感知索引用户手动触发）——首用例断言空态引导 + 侧栏位置；
// 第二用例以 DEV（entity:write）POST /repos/:id/kb 造出真实四件套后深链进入，
// 覆盖左 repo 列表/active 态/kind tabs/md 渲染（sense.KBDocs 的 `#/##` 标题成 h1/h2）；
// 第三用例再造一个库验证跨库搜索过滤/命中计数/首个匹配 kind 自动选中/空结果清除恢复
// （用例间串行，造数用例必须排在空态用例之后）。
test.describe('知识库页', () => {
  test('侧栏入口位于设计管理与物料管理之间；demo 无数据 → 空态引导去代码库', async ({ page }) => {
    // 位置断言需要同时见 设计管理+物料管理 两组——唯 admin（PM 无物料组、padmin 无 feature:read）
    await login(page, ADMIN)
    const nav = page.getByRole('navigation', { name: '主导航' })

    // spec §2：知识库是设计管理手风琴与物料管理手风琴之间的独立顶层项（main.kb 桶）
    const kbLink = nav.getByRole('link', { name: '知识库', exact: true })
    await expect(kbLink).toBeVisible()
    const order = await nav.evaluate((el) =>
      // 直接子 li 的首行文本：分组标题/手风琴父级取其名，普通项即链接名
      Array.from(el.children).map((li) => (li.textContent || '').trim().split('\n')[0] || ''),
    )
    const designIdx = order.findIndex((t) => t.includes('设计管理'))
    const kbIdx = order.findIndex((t) => t === '知识库')
    const materialsIdx = order.findIndex((t) => t.includes('物料管理'))
    expect(kbIdx).toBeGreaterThan(designIdx)
    expect(materialsIdx).toBeGreaterThan(kbIdx)

    // 点击进入：URL/顶栏标题
    await kbLink.click()
    await expect(page).toHaveURL(/\/knowledge-base$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('知识库')

    // 空态断言走「无 repo 的独立项目」深链 ?project=（Layout 采纳项目上下文 → GET /kb?project_id=
    // 返回空聚合）：demo 默认项目可能已被造数用例/复用服务器写入 kb_docs，孤立项目保证确定性，
    // 同时覆盖聚合端点的 project 过滤路径
    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then((r) => r.json())
    let proj = projects.find((p: any) => p.name === 'kb-empty-e2e')
    if (!proj) {
      proj = await page.request
        .post('/api/projects', { headers: h, data: { name: 'kb-empty-e2e', description: 'e2e 知识库空态' } })
        .then((r) => r.json())
    }
    await page.goto(`/knowledge-base?project=${proj.id}`)
    // spec §5 空态引导「对代码库执行感知索引」+ 去代码库入口
    const empty = page.locator('.card-body', { hasText: '还没有知识库文档' })
    await expect(empty).toBeVisible()
    await expect(empty).toContainText('感知索引')
    await empty.getByRole('button', { name: '去代码库' }).click()
    await expect(page).toHaveURL(/\/materials\/repos/)
  })

  test('DEV 造数：repo 列表/active 态/四件套 tabs/md 渲染 + 深链直达', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)

    // POST /repos/:id/kb（handleGenKB，entity:write）对 demo 的 core-banking 跑一次感知索引，
    // 落库 README/SUMMARY/ARCHITECTURE/FILE_INDEX 四件套（sense.KBDocs 规则生成，确定性）
    const repos = await page.request.get('/api/repos', { headers: h }).then((r) => r.json())
    const repo = repos.find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()
    const gen = await page.request.post(`/api/repos/${repo.id}/kb`, { headers: h }).then((r) => r.json())
    const kinds = (gen as any[]).map((d) => d.kind).sort()
    expect(kinds).toEqual(['ARCHITECTURE', 'FILE_INDEX', 'README', 'SUMMARY'])

    // 深链直达 /knowledge-base：左列表含 core-banking；默认选中第一项
    await page.goto('/knowledge-base')
    const list = page.getByRole('navigation', { name: '代码库列表' })
    const item = list.locator('button', { hasText: 'core-banking' })
    await expect(item).toBeVisible()
    await expect(list.locator('button.menu-active').first()).toBeVisible()

    // 选中 core-banking：四件套 kind tabs + README 经 markdown.ts 渲染
    // （§14.10：`# core-banking` → h1、`## 语言构成` → h2，sense.KBDocs 输出确定性）
    await item.click()
    const tabs = page.getByRole('tablist', { name: '文档类型' }).getByRole('tab')
    await expect(tabs).toHaveText(['README', 'SUMMARY', 'ARCHITECTURE', 'FILE_INDEX'])
    const body = page.locator('.md-body')
    await expect(body.locator('h1', { hasText: 'core-banking' })).toBeVisible()
    await expect(body.locator('h2', { hasText: '语言构成' })).toBeVisible()

    // 切 FILE_INDEX tab：内容随 tab 切换（`- \`main.go\`…` 列表项 → li + inline code）
    await page.getByRole('tab', { name: 'FILE_INDEX' }).click()
    await expect(page.getByRole('tab', { name: 'FILE_INDEX' })).toHaveAttribute('aria-selected', 'true')
    await expect(body.locator('li', { hasText: 'main.go' })).toBeVisible()
  })

  test('跨库搜索：过滤 repo 列表/命中计数/kind 自动选中 + 空结果清除恢复', async ({ page }) => {
    await login(page, DEV)
    const h = await authHeaders(page)

    // 第二用例已对 core-banking 造数；这里再对 payment 跑感知索引，列表 ≥2 项才可验证过滤
    const repos = await page.request.get('/api/repos', { headers: h }).then((r) => r.json())
    const payment = repos.find((r: any) => r.name === 'payment')
    expect(payment).toBeTruthy()
    await page.request.post(`/api/repos/${payment.id}/kb`, { headers: h })

    await page.goto('/knowledge-base')
    const list = page.getByRole('navigation', { name: '代码库列表' })
    await expect(list.locator('button', { hasText: 'core-banking' })).toBeVisible()
    await expect(list.locator('button', { hasText: 'payment' })).toBeVisible()

    // 按 repo 名过滤（name/content includes，防抖 300ms）：列表只剩 payment 且自动选中，命中计数 1/2
    const box = page.getByRole('searchbox', { name: '搜索知识库' })
    await box.fill('payment')
    await expect(list.locator('button')).toHaveCount(1)
    await expect(list.locator('button', { hasText: 'payment' })).toHaveClass(/menu-active/)
    await expect(page.getByText('命中 1 / 2 个代码库')).toBeVisible()

    // 内容命中跨库：`# 文件索引` 是每个 FILE_INDEX 文档的标题——两库都在列表，
    // 且当前 repo 自动跳到首个匹配 kind（FILE_INDEX tab 选中）
    await box.fill('文件索引')
    await expect(list.locator('button')).toHaveCount(2)
    await expect(page.getByRole('tab', { name: 'FILE_INDEX' })).toHaveAttribute('aria-selected', 'true')

    // 无命中词：空结果态 + 清除按钮恢复全列表
    await box.fill('zzz-no-hit')
    const empty = page.locator('.card-body', { hasText: '没有匹配的知识库内容' })
    await expect(empty).toBeVisible()
    await empty.getByRole('button', { name: '清除搜索' }).click()
    await expect(list.locator('button')).toHaveCount(2)
    await expect(list.locator('button', { hasText: 'core-banking' })).toBeVisible()
  })
})
