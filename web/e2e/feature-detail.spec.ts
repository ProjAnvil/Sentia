import { test, expect, type Page } from '@playwright/test'
import { login, PM, authHeaders, unwrap, featureUrlOf, fillMd } from './helpers'

// Spec tab e2e seeding (batch3 task E step 9): a fresh shard + two spec versions are
// planted through the API (POST system-requirements + PUT /spec with system_requirement_id).
// Spec version rows have no DELETE endpoint, so rerun safety rides on Date.now-unique titles
// (group labels snapshot the SR title; stale groups from earlier runs never collide) plus a
// prefix-based SR cleanup mirroring system-requirements.spec.ts.
const SPEC_E2E_PREFIX = 'e2e 对比分片'
async function cleanupE2eSpecShards(page: Page) {
  const h = await authHeaders(page)
  const list = (await page.request.get('/api/system-requirements', { headers: h }).then(unwrap)) as any[]
  for (const sr of Array.isArray(list) ? list : []) {
    if (String(sr.title || '').startsWith(SPEC_E2E_PREFIX)) {
      await page.request.delete(`/api/system-requirements/${sr.id}`, { headers: h })
    }
  }
}

test.describe('功能详情', () => {
  test('无效 id：NotFoundState 出现且「返回业务需求列表」可用', async ({ page }) => {
    await login(page, PM)
    // human-key cutover: nested key route; an unresolvable fkey is the same 404 contract
    await page.goto('/projects/P0001/features/F999999')

    // backend 404 -> useAsyncPage notFound -> NotFoundState (role=alert)
    const notFound = page.getByRole('alert').filter({ hasText: '找不到该业务需求' })
    await expect(notFound).toBeVisible()
    await expect(notFound).toContainText('该业务需求可能已被删除，或链接不正确。')

    // back to list: jump to /features (cold-open nested route already adopted project, so the list URL carries it), list page shows the demo feature
    await notFound.getByRole('link', { name: '返回业务需求列表' }).click()
    await expect(page).toHaveURL(/\/features\?project=P\d+$/)
    await expect(page.locator('header span.font-semibold')).toHaveText('业务需求')
    await expect(page.getByText('对公账户余额查询')).toBeVisible()
  })

  test('面包屑：功能链接可见、当前项 aria-current，点击回功能列表', async ({ page }) => {
    await login(page, PM)
    // enter the demo feature detail from the feature list (no hardcoded id, same path as confirm-dialog.spec)
    await page.goto('/features')
    await page.getByRole('row', { name: /查看业务需求 F\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()

    // daisyUI breadcrumbs: first item is the feature link + current item li (#id title) with aria-current="page"
    const crumbs = page.locator('.breadcrumbs')
    await expect(crumbs.getByRole('link', { name: '业务需求', exact: true })).toBeVisible()
    await expect(crumbs.locator('li[aria-current="page"]')).toContainText(/对公账户余额查询/)

    await crumbs.getByRole('link', { name: '业务需求', exact: true }).click()
    // the list page URL syncs ?project=<key> (hundred-repo scale P0: URL remembers the current project)
    await expect(page).toHaveURL(/\/features\?project=P\d+$/)
  })

  // UIUX-G closeout (2026-11-15): route-level dirty guard — in-page tab switches
  // already asked; leaving the page via the sidebar dropped the spec draft silently.
  test('spec 草稿 dirty 经侧栏离开：确认弹窗拦截导航', async ({ page }) => {
    await login(page, PM)
    await page.goto('/features')
    await page.getByRole('row', { name: /查看业务需求 F\d+ 对公账户余额查询/ }).click()
    await expect(page.getByRole('heading', { name: /对公账户余额查询/ })).toBeVisible()

    // spec tab (default): the only shard group is the default group (spec attaches only to system requirement shards), edit entry visible directly
    // enter edit and change the draft (edit button on the tablist toolbar, distinct from the requirement row edit)
    const toolbar = page.getByRole('tablist').locator('../..') // tablist → overflow 盒 → 工具条
    await toolbar.getByRole('button', { name: '编辑', exact: true }).click()
    await fillMd(page, '# e2e-fd-dirty-route-leave-marker', 'md-editor-spec')

    // leaving via the sidebar -> confirmDialog; cancel stays on the feature detail with the draft intact
    await page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name: '业务需求', exact: true }).click()
    const dlg = page.locator('dialog.modal[open]')
    await expect(dlg).toContainText('未保存')
    await dlg.getByRole('button', { name: '取消' }).click()
    await expect(page).toHaveURL(/\/projects\/P\d+\/features\/F\d+$/)
    await expect(page.getByTestId('md-editor-spec').locator('pre[contenteditable="true"]:visible')).toContainText('e2e-fd-dirty-route-leave-marker')
  })

  // Step-9 split coverage (§9.4 shard groups + A2 compare): the group/version selects
  // and the compare entry live in the shell toolbar; SpecTab owns the compare UI.
  test('spec 分组切换 + 版本对比：SR 组选择 → 版本下拉/对比可见，compare 渲染 diff；系统需求组直接可编辑', async ({ page }) => {
    await login(page, PM)
    await cleanupE2eSpecShards(page)
    const h = await authHeaders(page)
    const title = `${SPEC_E2E_PREFIX} ${Date.now()}`

    // demo: feature "corporate account balance query" + repo core-banking (system-requirements.spec seeding pattern)
    const feats = await page.request.get('/api/features', { headers: h }).then(unwrap)
    const feature = feats.find((f: any) => f.title === '对公账户余额查询')
    expect(feature).toBeTruthy()
    const repos = await page.request.get('/api/repos', { headers: h }).then(unwrap)
    const repo = repos.find((r: any) => r.name === 'core-banking')
    const sr = await page.request
      .post(`/api/features/${feature.id}/system-requirements`, { headers: h, data: { repo_id: repo.id, title } })
      .then(unwrap)
    expect(sr.id).toBeTruthy()
    // two versions inside the shard (PUT /spec carries system_requirement_id)
    await page.request.put(`/api/features/${feature.id}/spec`, {
      headers: h,
      data: { content: `# ${title}\n\nline SAME\nline OLD`, system_requirement_id: sr.id },
    })
    await page.request.put(`/api/features/${feature.id}/spec`, {
      headers: h,
      data: { content: `# ${title}\n\nline SAME\nline NEW`, system_requirement_id: sr.id },
    })

    try {
      // spec tab is the default; land on the seeded shard group (§9.4 label: repo · SR title)
      await page.goto(await featureUrlOf(page, h, feature.id))
      const groupSel = page.getByRole('combobox', { name: 'spec 分组（系统需求）' })
      await expect(groupSel).toBeVisible()
      await groupSel.selectOption({ label: `core-banking · ${title}` })

      // ≥2 versions in the group → the version select + compare entry appear
      const versionSel = page.locator('select.w-28').first()
      await expect(versionSel).toBeVisible()
      await expect(versionSel.locator('option')).toHaveCount(2)

      // A2 compare: base=second-newest(v1), target=newest(v2); DiffView renders the line diff
      await page.getByRole('button', { name: '对比', exact: true }).click()
      await expect(page.getByRole('combobox', { name: '对比基准版本' })).toHaveValue('1')
      await expect(page.getByRole('combobox', { name: '对比目标版本' })).toHaveValue('2')
      await expect(page.getByRole('button', { name: '⇄ 交换' })).toBeVisible()
      await expect(page.locator('.text-error').filter({ hasText: 'line OLD' })).toBeVisible()
      await expect(page.locator('.text-success').filter({ hasText: 'line NEW' })).toBeVisible()

      // exit compare first (compareMode also hides the edit entry): specs hang on shards
      // only, so the shard group is directly editable (no read-only whole-doc group)
      // (scope to the tab toolbar; the requirements table has its own edit buttons)
      await page.getByRole('button', { name: '退出对比', exact: true }).click()
      const toolbar = page.getByRole('tablist').locator('../..') // tablist → overflow box → toolbar
      await expect(toolbar.getByRole('button', { name: '编辑', exact: true })).toBeVisible()
    } finally {
      // drop the seeded SR so the later system-requirements.spec empty-state assertion
      // still sees a clean global list (spec version rows carry no DELETE endpoint)
      await page.request.delete(`/api/system-requirements/${sr.id}`, { headers: h })
    }
  })
})
