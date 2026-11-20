import { test, expect } from '@playwright/test'
import { login, ADMIN, DEV, DEV2, authHeaders, expectToast, unwrap, fillMd } from './helpers'

// 知识库页（sidebar IA 2026-11-19：元数据·物料管理子块内）：repo 分组四件套浏览 + md 渲染 + 跨库搜索。
// demo seed 走生产感知管道预置全库四件套——空态断言用孤立项目深链（?project=）；
// 第二用例以 DEV（Jiade 项目 maintainer 叠加 kb:write）POST /repos/:id/kb 再生成真实四件套后深链进入，
// 覆盖左 repo 列表/active 态/kind tabs/md 渲染（sense.KBDocs 的 `#/##` 标题成 h1/h2）；
// 第三用例再造一个库验证跨库搜索过滤/命中计数/首个匹配 kind 自动选中/空结果清除恢复
// （用例间串行，造数用例必须排在空态用例之后）。
test.describe('知识库页', () => {
  test('侧栏入口位于元数据·物料管理子块（服务与代码库之后）；孤立项目 → 空态引导去代码库', async ({ page }) => {
    await login(page, ADMIN)
    const nav = page.getByRole('navigation', { name: '主导航' })

    // 2026-11-19 IA：知识库挂 元数据 模块的物料管理子块（repo 生成的知识 = 物料域），
    // 排在 服务与代码库/数据库 之后；设计管理子块在前
    const kbLink = nav.getByRole('link', { name: '知识库', exact: true })
    await expect(kbLink).toBeVisible()
    const texts = await nav.evaluate((el) => Array.from(el.querySelectorAll('a')).map((a) => (a.textContent || '').trim()))
    const designIdx = texts.findIndex((t) => t === 'API 接口')
    const reposIdx = texts.findIndex((t) => t === '服务与代码库')
    const kbIdx = texts.findIndex((t) => t === '知识库')
    expect(designIdx).toBeGreaterThanOrEqual(0)
    expect(kbIdx).toBeGreaterThan(reposIdx)

    // 点击进入：URL/顶栏标题
    await kbLink.click()
    await expect(page).toHaveURL(/\/knowledge-base$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('知识库')

    // 空态断言走「无 repo 的独立项目」深链 ?project=（Layout 采纳项目上下文 → GET /kb?project_id=
    // 返回空聚合）：demo 默认项目可能已被造数用例/复用服务器写入 kb_docs，孤立项目保证确定性，
    // 同时覆盖聚合端点的 project 过滤路径
    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
    let proj = projects.find((p: any) => p.name === 'kb-empty-e2e')
    if (!proj) {
      proj = await page.request
        .post('/api/projects', { headers: h, data: { name: 'kb-empty-e2e', description: 'e2e 知识库空态' } })
        .then(unwrap)
    }
    // human-key cutover: ?project= carries the project key
    await page.goto(`/knowledge-base?project=${proj.key}`)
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

    // POST /repos/:id/kb（handleGenKB，kb:write）对 demo 的 core-banking 跑一次感知索引，
    // 落库 README/SUMMARY/ARCHITECTURE/FILE_INDEX 四件套（sense.KBDocs 规则生成，确定性）。
    // 守卫已从 entity:write 收窄为 kb:write（kb-management spec §5）：development 全局 false，
    // 但 demo 的 dev 是 Jiade 项目 maintainer——项目叠加放行（全局矩阵不体现，见文末 kb:write 用例）
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    expect(repo).toBeTruthy()
    const gen = await page.request.post(`/api/repos/${repo.id}/kb`, { headers: h }).then(unwrap)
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

    // 第二用例已对 core-banking 造数；这里再对 payment 跑感知索引，确保两库均有四件套
    // （demo seed 亦已为全部 7 库预置感知知识库，故列表基线与命中数一律运行时取值，不断言具体数字）
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const payment = repos.find((r: any) => r.name === 'payment')
    expect(payment).toBeTruthy()
    await page.request.post(`/api/repos/${payment.id}/kb`, { headers: h })

    await page.goto('/knowledge-base')
    const list = page.getByRole('navigation', { name: '代码库列表' })
    await expect(list.locator('button', { hasText: 'core-banking' })).toBeVisible()
    await expect(list.locator('button', { hasText: 'payment' })).toBeVisible()
    const total = await list.locator('button').count()

    // 按 repo 名/内容过滤（includes，防抖 300ms）：列表收窄（'payment' 会连带内容提及
    // payment 的库，如 customer/core-banking 的桩注释），首个命中自动选中，计数 matched/total。
    // menu-active 断言先等待防抖过滤落定（结果数组在防抖窗内暂为空），计数在其后读取
    const box = page.getByRole('searchbox', { name: '搜索知识库' })
    await box.fill('payment')
    const hits = list.locator('button')
    await expect(hits.first()).toHaveClass(/menu-active/)
    const matched = await hits.count()
    expect(matched).toBeGreaterThan(0)
    expect(matched).toBeLessThan(total)
    await expect(page.getByText(`命中 ${matched} / ${total} 个代码库`)).toBeVisible()

    // 内容命中跨库：`# 文件索引` 是每个 FILE_INDEX 文档的标题——全部库都在列表，
    // 且当前 repo 自动跳到首个匹配 kind（FILE_INDEX tab 选中）
    await box.fill('文件索引')
    await expect(list.locator('button')).toHaveCount(total)
    await expect(page.getByRole('tab', { name: 'FILE_INDEX' })).toHaveAttribute('aria-selected', 'true')

    // 无命中词：空结果态 + 清除按钮恢复全列表
    await box.fill('zzz-no-hit')
    const empty = page.locator('.card-body', { hasText: '没有匹配的知识库内容' })
    await expect(empty).toBeVisible()
    await empty.getByRole('button', { name: '清除搜索' }).click()
    await expect(list.locator('button')).toHaveCount(total)
    await expect(list.locator('button', { hasText: 'core-banking' })).toBeVisible()
  })

  // ---------- KB 管理化（kb-management spec §6.1，2026-11-13）：ADMIN（全局 kb:write）管理流 ----------
  // 造数依赖前两用例（core-banking/payment 已有四件套），串行追加在其后。
  // 项目分组：demo 的 7 个 repo 全挂「Jiade 银行微缩系统」——全部项目视图出现非 button 分组头，
  // 不扰本文件既有 button 计数断言。

  test('ADMIN 管理流：全部项目视图项目分组头；编辑 README 保存 → toast + 内容更新 + dirty 切 tab 确认', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/knowledge-base')
    const list = page.getByRole('navigation', { name: '代码库列表' })

    // 项目分组头：li.menu-title（非 button，button 计数仍是 repo 数），单项目视图不渲染（后续用例覆盖）
    await expect(list.locator('li.menu-title')).toHaveText(['Jiade 银行微缩系统'])

    // 页内项目选择器：读写全局 useProject（切换后 ?project= 写回由 Layout 完成）
    const scope = page.getByRole('combobox', { name: '项目范围' })
    await expect(scope).toBeVisible()
    await expect(scope).toHaveValue('0')

    // 选中 core-banking（README 默认激活）→ 进入编辑：textarea 就地替换 .md-body
    await list.locator('button', { hasText: 'core-banking' }).click()
    await page.getByRole('button', { name: '编辑', exact: true }).click()
    const editor = page.getByTestId('md-editor-kb').locator('pre[contenteditable="true"]:visible')
    await expect(editor).toBeVisible()
    await expect(page.locator('.md-body')).toHaveCount(0)

    // dirty 才可保存：真 :disabled（状态语义——dirty/saving 是瞬态，非权限拒绝；禁用三语义归位）
    const saveBtn = page.getByRole('button', { name: '保存', exact: true })
    await expect(saveBtn).toBeDisabled()
    const original = (await editor.textContent()) || ''
    await fillMd(page, `${original}\n\n# e2e-edit-marker`, 'md-editor-kb')
    await expect(saveBtn).toBeEnabled()

    // dirty 下切 tab → confirmDialog；取消留在编辑态（内容不丢）
    await page.getByRole('tab', { name: 'SUMMARY' }).click()
    const dirtyDlg = page.locator('dialog.modal[open]')
    await expect(dirtyDlg).toContainText('未保存')
    await dirtyDlg.getByRole('button', { name: '取消' }).click()
    await expect(editor).toContainText('e2e-edit-marker')

    // 保存 → PUT → 成功 toast + 回渲染态 + 内容更新
    await saveBtn.click()
    await expectToast(page, '已保存 README 文档')
    await expect(page.locator('.md-body')).toBeVisible()
    await expect(page.locator('.md-body')).toContainText('e2e-edit-marker')
  })

  test('ADMIN 补建缺失 kind：删除 SUMMARY 后出现「补建」入口 → 保存后四件套补齐', async ({ page }) => {
    await login(page, ADMIN)
    const h = await authHeaders(page)

    // 造缺失：API 删除 SUMMARY（DELETE /repos/:id/kb/:kind → 200 {ok:true}）
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    const del = await page.request.delete(`/api/repos/${repo.id}/kb/SUMMARY`, { headers: h })
    expect(del.status()).toBe(200)

    await page.goto('/knowledge-base')
    await page.getByRole('navigation', { name: '代码库列表' }).locator('button', { hasText: 'core-banking' }).click()
    // tabs 缺 SUMMARY（回退剩余首个 kind README）；缺失 kind 补建入口出现
    const tabs = page.getByRole('tablist', { name: '文档类型' }).getByRole('tab')
    await expect(tabs).toHaveText(['README', 'ARCHITECTURE', 'FILE_INDEX'])
    await expect(page.getByRole('tab', { name: 'README' })).toHaveAttribute('aria-selected', 'true')
    const chip = page.getByRole('button', { name: '补建 SUMMARY' })
    await expect(chip).toBeVisible()

    // 补建：空 textarea 起草 → 保存（PUT upsert）→ tab 补齐且激活 + 渲染
    await chip.click()
    const editor = page.getByTestId('md-editor-kb').locator('pre[contenteditable="true"]:visible')
    await expect(editor).toBeVisible()
    await fillMd(page, '# e2e-created-summary', 'md-editor-kb')
    await page.getByRole('button', { name: '保存', exact: true }).click()
    await expectToast(page, '已保存 SUMMARY 文档')
    await expect(tabs).toHaveText(['README', 'SUMMARY', 'ARCHITECTURE', 'FILE_INDEX'])
    await expect(page.getByRole('tab', { name: 'SUMMARY' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('.md-body')).toContainText('e2e-created-summary')
  })

  test('ADMIN 删除当前 kind：确认含 repo/kind/恢复说明 → toast → tabs 回退剩余首个', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/knowledge-base')
    await page.getByRole('navigation', { name: '代码库列表' }).locator('button', { hasText: 'core-banking' }).click()

    // 激活待删 kind（ARCHITECTURE）：删除后应回退到剩余首个 kind（README）
    await page.getByRole('tab', { name: 'ARCHITECTURE' }).click()
    await page.getByRole('button', { name: '删除', exact: true }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toContainText('core-banking')
    await expect(dlg).toContainText('ARCHITECTURE')
    await expect(dlg).toContainText('重新生成才能恢复')
    await dlg.getByRole('button', { name: '删除', exact: true }).click()

    await expectToast(page, '已删除 ARCHITECTURE 文档')
    const tabs = page.getByRole('tablist', { name: '文档类型' }).getByRole('tab')
    await expect(tabs).toHaveText(['README', 'SUMMARY', 'FILE_INDEX'])
    await expect(page.getByRole('tab', { name: 'README' })).toHaveAttribute('aria-selected', 'true')
  })

  test('ADMIN 重新生成：确认明示覆盖手动编辑；取消不发请求；确认后 spinner/禁用并刷新文档', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/knowledge-base')
    await page.getByRole('navigation', { name: '代码库列表' }).locator('button', { hasText: 'core-banking' }).click()

    // 此前用例留下的 README 手工编辑（e2e-edit-marker）是「覆盖手动编辑」文案的实证语境
    await page.getByRole('button', { name: '重新生成', exact: true }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toContainText('core-banking')
    await expect(dlg).toContainText('包括手动编辑过的内容')

    // 取消路径：不发出 POST
    let fired = false
    page.on('request', (r) => {
      if (r.method() === 'POST' && /\/api\/repos\/\d+\/kb$/.test(r.url())) fired = true
    })
    await dlg.getByRole('button', { name: '取消' }).click()
    await page.waitForTimeout(400)
    expect(fired).toBe(false)

    // 确认路径：延迟 POST 响应让 loading 态可观测（按钮 spinner+禁用整簇）
    await page.route('**/api/repos/*/kb', async (route) => {
      if (route.request().method() === 'POST') await page.waitForTimeout(800)
      await route.continue()
    })
    await page.getByRole('button', { name: '重新生成', exact: true }).click()
    await dlg.getByRole('button', { name: '重新生成', exact: true }).click()
    await expect(page.getByRole('button', { name: /生成中/ })).toBeVisible()
    await expect(page.getByRole('button', { name: '删除', exact: true })).toBeDisabled()

    // 完成：toast + 文档刷新（手工编辑被机器产物覆盖）
    await expectToast(page, '已重新生成 core-banking 的文档')
    await expect(page.getByRole('tablist', { name: '文档类型' }).getByRole('tab')).toHaveText([
      'README', 'SUMMARY', 'ARCHITECTURE', 'FILE_INDEX',
    ])
    await expect(page.locator('.md-body')).toBeVisible()
    await expect(page.locator('.md-body')).not.toContainText('e2e-edit-marker')
  })

  test('DEV2 只读（member 无 overlay）：管理按钮渲染但 denied（aria-disabled+视觉）；FILE_INDEX 无编辑入口', async ({ page }) => {
    // 2026-11-20 项目owner裁决后 DEV=maintainer（overlay 授 kb:write）——只读对照换成 DEV2（member、无 designation）
    await login(page, DEV2)
    await page.goto('/knowledge-base')

    // 单项目视图（?project= 深链）：平铺无分组头
    const h = await authHeaders(page)
    const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
    const jiade = projects.find((p: any) => p.name === 'Jiade 银行微缩系统')
    await page.goto(`/knowledge-base?project=${jiade.key}`)
    const list = page.getByRole('navigation', { name: '代码库列表' })
    await expect(list.locator('li.menu-title')).toHaveCount(0)
    await list.locator('button', { hasText: 'core-banking' }).click()

    // 管理簇存在但 denied：aria-disabled + btn-disabled 视觉 + denied tooltip（rbacDeniedText(['kb:write'])；
    // 禁用三语义归位——权限拒绝可聚焦可激活，激活给 warning toast，与 rbac.spec 的 PM/repos 范式一致）
    const edit = page.getByRole('button', { name: '编辑', exact: true })
    const del = page.getByRole('button', { name: '删除', exact: true })
    const regen = page.getByRole('button', { name: '重新生成', exact: true })
    for (const btn of [edit, del, regen]) {
      await expect(btn).toBeVisible()
      await expect(btn).toHaveAttribute('aria-disabled', 'true')
      await expect(btn).toHaveClass(/btn-disabled/)
    }
    await expect(edit).toHaveAttribute('title', '需要「管理知识库」权限，可联系管理员')
    // 激活解释而非静默：点击 denied 按钮出 warning toast，无请求发出
    let fired = false
    page.on('request', (r) => {
      if (r.method() !== 'GET') fired = true
    })
    await edit.click({ force: true })
    await expectToast(page, /权限/)
    await page.waitForTimeout(300)
    expect(fired).toBe(false)

    // D-KB1：FILE_INDEX 是机器产物——只读之外也无手工编辑入口（删除/重生成保留）
    await page.getByRole('tab', { name: 'FILE_INDEX' }).click()
    await expect(page.getByRole('button', { name: '编辑', exact: true })).toHaveCount(0)
    await expect(del).toBeVisible()
    await expect(regen).toBeVisible()
  })

  // ---------- UIUX-G closeout (2026-11-15): route-level dirty guard ----------
  // In-page guards (tab/repo/project switches) existed; leaving the page via the
  // sidebar dropped the draft silently. The guard now lives at the route level
  // (onBeforeRouteLeave) so every navigation path asks first.
  async function openDirtyEditor(page: import('@playwright/test').Page) {
    await login(page, ADMIN)
    await page.goto('/knowledge-base')
    await page.getByRole('navigation', { name: '代码库列表' }).locator('button', { hasText: 'core-banking' }).click()
    await page.getByRole('button', { name: '编辑', exact: true }).click()
    await fillMd(page, '# e2e-dirty-route-leave-marker', 'md-editor-kb')
  }

  test('dirty 编辑经侧栏离开：确认弹窗 → 取消留在 /knowledge-base 且草稿保留', async ({ page }) => {
    await openDirtyEditor(page)

    // 侧栏点击其他页 → 路由离开被守卫拦下：confirmDialog 出现
    await page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name: '业务需求', exact: true }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toContainText('未保存')

    // 取消：URL 留在 /knowledge-base，编辑态与草稿值原样保留
    await dlg.getByRole('button', { name: '取消' }).click()
    await expect(page).toHaveURL(/\/knowledge-base$/)
    await expect(page.getByTestId('md-editor-kb').locator('pre[contenteditable="true"]:visible')).toContainText('e2e-dirty-route-leave-marker')
  })

  test('dirty 编辑经侧栏离开：确认 → 放弃草稿并离开 /knowledge-base', async ({ page }) => {
    await openDirtyEditor(page)

    await page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name: '业务需求', exact: true }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toContainText('未保存')

    // 确认放弃：导航放行 → URL 离开知识库
    await dlg.getByRole('button', { name: '确定' }).click()
    await expect(page).toHaveURL(/\/features$/)
  })
})
