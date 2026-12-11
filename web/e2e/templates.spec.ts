import { test, expect } from '@playwright/test'
import { login, authHeaders, unwrap, expectToast, fillMdIn, DEV, DEV2 } from './helpers'

// template management (since the 2026-11-20 template management batch, permission=template:write): DEV(dev@) holds
// development_lead (minimal wiring in the demo seed); DEV2(dev2@) is a plain development member without the lead group
// members; the read-only visitor role no longer exists (deny-only menu: without template:write the whole page is invisible).

test.describe('模板版本化编辑', () => {
  test('改内容保存后版本号 +1，列表同时保留两个版本', async ({ page }) => {
    await login(page, DEV) // development_lead → template:write
    await page.goto('/settings/templates')

    // each run uses a unique template name (repeatable, no dependency on the demo built-in templates)
    const name = `e2e-模板-${Date.now()}`
    const v1Content = 'e2e 版本化测试 v1 内容'
    const v2Content = 'e2e 版本化测试 v2 内容（修改后）'

    // 1) Create template -> v1 (create is silent: dialog closes + the list gets a row as feedback, success-toast layering ruling)
    await page.getByRole('button', { name: '新建模板' }).click()
    const modal = page.locator('dialog[open]')
    await expect(modal).toContainText('新建模板')
    await modal.locator('fieldset:has(legend:text("名称")) input').fill(name)
    await fillMdIn(modal, v1Content, 'md-editor-tpl', page)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(modal).toHaveCount(0)

    const rowOf = (version: string) => page.locator(`table tbody tr:has-text("${name}") td:text-is("v${version}")`)
    await expect(rowOf('1')).toBeVisible()

    // 2) Edit: a versioning warning appears above the content (will generate v2)
    await page.locator(`table tbody tr:has-text("${name}")`).getByRole('button', { name: '编辑' }).click()
    await expect(modal).toContainText(`编辑模板 · ${name}`)
    await expect(modal).toContainText('修改内容保存后将生成新版本 v2')
    // content is filled from GET /templates/:id (snapshot before editing)
    await expect(modal.getByTestId('md-editor-tpl').locator('pre[contenteditable="true"]:visible')).toContainText(v1Content.slice(0, 40))

    // 3) Save edited content -> new version v2 + success toast distinguishes "new version"
    await fillMdIn(modal, v2Content, 'md-editor-tpl', page)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast').filter({ hasText: `已保存为新版本 v2` })).toBeVisible()
    await expect(modal).toHaveCount(0)

    // 4) The list holds both v1 / v2 rows (history kept for traceability)
    await expect(rowOf('1')).toBeVisible()
    await expect(rowOf('2')).toBeVisible()
    const rowsWithName = page.locator(`table tbody tr:has-text("${name}")`)
    await expect(rowsWithName).toHaveCount(2)
  })

  // S8: md editor, side-by-side live preview + variable list + diff against the previous version (save-as-new-version mechanism unchanged)
  test('md 编辑器：IR 即时渲染、变量 chips、与上一版 diff', async ({ page }) => {
    await login(page, DEV) // development_lead → template:write
    await page.goto('/settings/templates')

    const name = `e2e-md-${Date.now()}`
    const v1 = '# v1 标题\n\n- 需求 {{feature_title}}\n- 日期 {{date}}'
    const v2 = '# v2 标题（改）\n\n- 需求 {{feature_title}}'

    // 1) Create v1 (unified Vditor editor, instant IR render; create is silent; closing the dialog is the feedback)
    await page.getByRole('button', { name: '新建模板' }).click()
    const modal = page.locator('dialog[open]')
    await modal.locator('fieldset:has(legend:text("名称")) input').fill(name)
    await fillMdIn(modal, v1, 'md-editor-tpl', page)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(modal).toHaveCount(0)

    // 2) Edit: the unified editor mounts (instant IR render surface), content is filled back
    await page.locator(`table tbody tr:has-text("${name}")`).getByRole('button', { name: '编辑' }).click()
    await expect(modal).toContainText(`编辑模板 · ${name}`)
    const surface = modal.getByTestId('md-editor-tpl').locator('pre[contenteditable="true"]:visible')
    await expect(surface).toContainText('v1 标题')
    await expect(surface).toContainText('{{feature_title}}')

    // 3) Variable chips: extracted from current content in real time (feature_title / date)
    const chips = modal.locator('[aria-label="变量占位符"] .badge')
    await expect(chips).toHaveCount(2)
    await expect(chips.filter({ hasText: 'feature_title' })).toBeVisible()

    // 4) Type updated content: change the title -> the edit surface follows; fewer variables -> chips follow
    await fillMdIn(modal, v2, 'md-editor-tpl', page)
    await expect(surface).toContainText('v2 标题（改）')
    await expect(chips).toHaveCount(1)

    // 5) diff (collapsed details): the first version has no predecessor, so the baseline falls back to the snapshot at open (title row removed and added)
    await modal.locator('details summary').click()
    await expect(modal.getByText('与打开时内容对比（当前为首个版本）')).toBeVisible()
    const diffBox = modal.locator('div.font-mono.text-xs.leading-5')
    await expect(diffBox).toContainText('v1 标题')
    await expect(diffBox).toContainText('v2 标题')

    // 6) Save -> new version v2 (existing PUT versioning mechanism)
    await modal.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.toast').filter({ hasText: '已保存为新版本 v2' })).toBeVisible()
    await expect(modal).toHaveCount(0)
  })
})

test.describe('模板管理（template:write 收口 + superpowers 开关）', () => {
  test('lead：策略开关默认开、降级 banner、种类筛选、切换落库并恢复', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/settings/templates')

    // strategy bar: spec/plan default to superpowers (on)
    await expect(page.getByTestId('templates-super-toggle-spec')).toBeChecked()
    await expect(page.getByTestId('templates-super-toggle-plan')).toBeChecked()
    await expect(page.getByTestId('templates-fallback-banner')).toBeVisible()

    // kind filter: the requirement extraction template (new kind in this batch) can filter out Requirement Default
    await page.getByTestId('templates-kind-filter').selectOption('requirement')
    const rows = page.locator('table tbody tr:has(td:nth-child(2))')
    await expect(rows.filter({ hasText: 'Requirement Default' })).toBeVisible()
    await expect(rows.filter({ hasText: 'Spec Default' })).toHaveCount(0)

    // degradation semantics are carried by the page-top banner (inline badge merged into banner, text noise reduction 2026-11-20)
    await page.getByTestId('templates-kind-filter').selectOption('spec')
    await expect(page.getByTestId('templates-fallback-banner')).toBeVisible()

    // turn off the spec switch: toast + state persisted (API read) + restore (later suites depend on it being on by default)
    await page.getByTestId('templates-super-toggle-spec').uncheck()
    await expectToast(page, '生成方式已更新')
    await expect(page.getByTestId('templates-super-toggle-spec')).not.toBeChecked()
    const h = await authHeaders(page)
    const engines = await page.request.get('/api/templates/engines', { headers: h }).then(unwrap)
    expect(engines.spec).toBe('template')
    expect(engines.plan).toBe('superpowers')
    await page.request.put('/api/templates/engines', { headers: h, data: { spec: 'superpowers' } })
  })

  test('普通成员（无 lead 组）：菜单不含 templates、写接口 403、深链重定向', async ({ page }) => {
    await login(page, DEV2)
    const h = await authHeaders(page)
    const keys = await page.request.get('/api/menus', { headers: h }).then(unwrap).then((ms: any[]) => ms.map((m) => m.key))
    expect(keys).not.toContain('templates')
    const put = await page.request.put('/api/templates/engines', { headers: h, data: { spec: 'template' } })
    expect(put.status()).toBe(403)
    const post = await page.request.post('/api/templates', { headers: h, data: { name: 'x', kind: 'spec', content: '# x' } })
    expect(post.status()).toBe(403)
    // settings deep links never land on a hidden section: redirect to general (2026-11-13 section C)
    await page.goto('/settings/templates')
    await expect(page).toHaveURL(/\/settings\/general$/)
  })
})
