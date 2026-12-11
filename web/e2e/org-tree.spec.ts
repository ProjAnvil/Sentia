// org management tab rework (2026-11-20): two-column drag tree e2e. Mainline:
//    create A->B->C and refresh persistence; deleting B gets a rejection toast; "Add to" attaches the same user to A and C;
//    drag-attach toast carries "Undo"; two leads checked + legend; search filter; detach keeps the other identity;
//    a user without permission cannot see the tab and gets API 403.
// contract reminder: page.request does not share the localStorage Bearer token; attach authHeaders manually;
// selectors use only data-testid / role / text (no style classes); toast assertions use expectToast(.toast-item).
// backend /api/org/* was developed in parallel: this suite follows the contract (GET/POST/PUT/DELETE /org/**).
import { test, expect, type Page } from '@playwright/test'
import { login, ADMIN, DEV, authHeaders, unwrap, expectToast } from './helpers'

// Node rows are div[data-testid="org-node-<id>"] — the id rides the attribute.
const nodeRow = (page: Page, name: string) =>
  page.locator('div[data-testid^="org-node-"]', { hasText: name })
const nodeIdOf = async (row: ReturnType<Page['locator']>) =>
  (await row.getAttribute('data-testid'))!.split('-').pop()

async function createChild(page: Page, parentRow: ReturnType<Page['locator']>, name: string) {
  await parentRow.getByRole('button', { name: '加子级' }).click()
  await page.getByTestId('org-create-name').fill(name)
  await page.getByTestId('org-create-save').click()
  await expectToast(page, /节点已创建/)
  const row = nodeRow(page, name)
  await expect(row).toBeVisible()
  return row
}

async function createRoot(page: Page, name: string) {
  await page.getByTestId('org-new-root').click()
  await page.getByTestId('org-create-name').fill(name)
  await page.getByTestId('org-create-save').click()
  await expectToast(page, /节点已创建/)
  const row = nodeRow(page, name)
  await expect(row).toBeVisible()
  return row
}

// Org nodes are global shared state on the demo instance — wipe the whole tree after
// every test (children first; ORG_NODE_HAS_CHILDREN would reject a top-down sweep).
test.afterEach(async ({ browser }) => {
  const ctx = await browser.newContext()
  const page = await ctx.newPage()
  try {
    await login(page, ADMIN)
    const h = await authHeaders(page)
    const tree = await page.request.get('/api/org/tree', { headers: h }).then(unwrap).catch(() => [])
    const rm = async (nodes: any[]) => {
      for (const n of nodes || []) {
        await rm(n.children || [])
        await page.request.delete(`/api/org/nodes/${n.id}`, { headers: h })
      }
    }
    await rm(tree as any[])
  } finally {
    await ctx.close()
  }
})

test.describe('组织管理：双栏拖拽树', () => {
  test('建 A→B→C：刷新后持久化；折叠/展开自管（aria-expanded）', async ({ page }) => {
    const tag = Math.random().toString(36).slice(2, 6)
    await login(page, ADMIN)
    await page.goto('/org')

    const a = await createRoot(page, `A${tag}`)
    const b = await createChild(page, a, `B${tag}`)
    await createChild(page, b, `C${tag}`)

    // collapse B: C hides, the toggle flips aria-expanded (expand state is per-mount)
    const bToggle = b.getByTestId(/^org-node-toggle-\d+$/)
    await expect(bToggle).toHaveAttribute('aria-expanded', 'true')
    await bToggle.click()
    await expect(nodeRow(page, `C${tag}`)).toBeHidden()
    await expect(bToggle).toHaveAttribute('aria-expanded', 'false')
    await bToggle.click()
    await expect(nodeRow(page, `C${tag}`)).toBeVisible()

    // reload: all three nodes persist server-side (fresh mount re-expands)
    await page.reload()
    await expect(nodeRow(page, `A${tag}`)).toBeVisible()
    await expect(nodeRow(page, `B${tag}`)).toBeVisible()
    await expect(nodeRow(page, `C${tag}`)).toBeVisible()
  })

  test('删含子节点的 B：confirm 后被拒，ORG_NODE_HAS_CHILDREN toast', async ({ page }) => {
    const tag = Math.random().toString(36).slice(2, 6)
    await login(page, ADMIN)
    await page.goto('/org')

    const a = await createRoot(page, `A${tag}`)
    const b = await createChild(page, a, `B${tag}`)
    await createChild(page, b, `C${tag}`)

    // rename/move/delete collapsed into the ⋮ dropdown (2026-11-21 tree polish)
    await b.getByTestId(/^org-node-menu-\d+$/).click()
    await b.getByRole('button', { name: '删除' }).click()
    await page.getByRole('dialog').getByRole('button', { name: '确定' }).click()
    // err dictionary zh copy for ORG_NODE_HAS_CHILDREN rides the interceptor toast
    await expectToast(page, /子节点/)
    await expect(nodeRow(page, `B${tag}`)).toBeVisible()
  })

  test('「添加到」挂同一用户到 A 和 C；解挂 A 后保留 C 身份', async ({ page }) => {
    const tag = Math.random().toString(36).slice(2, 6)
    await login(page, ADMIN)
    await page.goto('/org')

    const a = await createRoot(page, `A${tag}`)
    const b = await createChild(page, a, `B${tag}`)
    const c = await createChild(page, b, `C${tag}`)
    const aId = await nodeIdOf(a)
    const cId = await nodeIdOf(c)

    // demo fixture member (dev@jiade.demo) — attach the SAME user to A and then C.
    // Badge counts are RELATIVE: the one-time seed backfill already attached the
    // demo users to the six builtin-group nodes, so the absolute start varies.
    // Item clicks address the EXACT testid — every row renders its own (hidden)
    // dropdown, so a prefix+text locator is a strict-mode violation.
    const userRow = page.locator('div[data-testid^="org-user-row-"]', { hasText: '周明远' })
    await expect(userRow).toBeVisible()
    const uid = (await userRow.getAttribute('data-testid'))!.split('-').pop()
    const badge = userRow.locator('[data-testid^="org-attach-badge-"]')
    const start = Number(await badge.textContent())

    await userRow.locator('[data-testid^="org-user-addto-"]').click()
    await page.getByTestId(`org-addto-item-${uid}-${aId}`).click()
    await expectToast(page, /归属/)
    await expect(badge).toHaveText(String(start + 1))

    await userRow.locator('[data-testid^="org-user-addto-"]').click()
    await page.getByTestId(`org-addto-item-${uid}-${cId}`).click()
    await expectToast(page, /归属/)
    await expect(badge).toHaveText(String(start + 2))

    // member rows appear under both nodes (default-expanded tree) — exact testids: the
    // unified indent container nests C's subtree inside A's, prefix+text is ambiguous
    const aMembers = page.locator(`[data-testid="org-subtree-${aId}"]`)
    const cMembers = page.locator(`[data-testid="org-subtree-${cId}"]`)
    await expect(page.getByTestId(`org-member-${aId}-${uid}`)).toBeVisible()
    await expect(page.getByTestId(`org-member-${cId}-${uid}`)).toBeVisible()

    // detach from A: the [x] unbind keeps the C membership (another identity). Exact testid;
    // the unified indent container nests C's subtree inside A's, so prefix+text locators
    // would match both of Zhou Mingyuan member rows.
    const rowInA = page.getByTestId(`org-member-${aId}-${uid}`)
    await rowInA.hover()
    await rowInA.getByRole('button').click()
    await expectToast(page, /移出/)
    await expect(rowInA).toHaveCount(0)
    await expect(page.getByTestId(`org-member-${cId}-${uid}`)).toBeVisible()
    await expect(badge).toHaveText(String(start + 1))
  })

  test('拖拽挂靠：toast 带撤销；两个负责人勾选 + 图例', async ({ page }) => {
    const tag = Math.random().toString(36).slice(2, 6)
    await login(page, ADMIN)
    await page.goto('/org')

    const a = await createRoot(page, `A${tag}`)
    const aId = await nodeIdOf(a)

    // fixed legend at the tree header explains checkbox/badge = node leads
    const legend = page.getByTestId('org-lead-legend')
    await expect(legend).toBeVisible()
    await expect(legend).toContainText('负责人')
    await expect(legend).toContainText('多个')

    // HTML5 drag: QA member onto node A; the success toast carries a 10s undo action
    const qaRow = page.locator('div[data-testid^="org-user-row-"]', { hasText: '吴倩文' })
    await expect(qaRow).toBeVisible()
    await qaRow.dragTo(a)
    await expectToast(page, /归属/)
    await expect(page.locator('.toast-item').getByRole('button', { name: '撤销' })).toBeVisible()

    // attach DEV too (dropdown path) so two distinct members sit under A —
    // exact-testid click: prefix locators hit every row's hidden dropdown (strict mode)
    const devRow = page.locator('div[data-testid^="org-user-row-"]', { hasText: '周明远' })
    const devUid = (await devRow.getAttribute('data-testid'))!.split('-').pop()
    await devRow.locator('[data-testid^="org-user-addto-"]').click()
    await page.getByTestId(`org-addto-item-${devUid}-${aId}`).click()
    await expectToast(page, /归属/)

    // node row counters: members 2, leads 0 → tick both lead checkboxes
    await expect(page.getByTestId(`org-node-members-${aId}`)).toContainText('2')
    const aMembers = page.locator(`[data-testid="org-subtree-${aId}"]`)
    await aMembers.locator('div[data-testid^="org-member-"]', { hasText: '吴倩文' }).locator('input[type="checkbox"]').check()
    await aMembers.locator('div[data-testid^="org-member-"]', { hasText: '周明远' }).locator('input[type="checkbox"]').check()

    // both members show the lead badge; the node's lead counter reaches 2
    await expect(aMembers.locator('div[data-testid^="org-member-"]', { hasText: '吴倩文' }).getByText('负责人')).toBeVisible()
    await expect(aMembers.locator('div[data-testid^="org-member-"]', { hasText: '周明远' }).getByText('负责人')).toBeVisible()
    // merged count badge reaches "2 · 2★" (members · leads, 2026-11-21)
    await expect(page.getByTestId(`org-node-members-${aId}`)).toHaveText(/2\s*·\s*2★/)
  })

  test('搜索过滤：输入即调 /api/users?search=，清空恢复全量', async ({ page }) => {
    await login(page, ADMIN)
    await page.goto('/org')

    const rows = page.locator('div[data-testid^="org-user-row-"]')
    await expect(rows.nth(0)).toBeVisible()
    const full = await rows.count()

    const [searchReq] = await Promise.all([
      page.waitForRequest((r) => r.method() === 'GET' && /\/api\/users\?search=/.test(r.url())),
      page.getByTestId('org-member-search').fill('周明远'),
    ])
    expect(searchReq.url()).toContain('search=')
    await expect(rows).toHaveCount(1)
    await expect(rows.nth(0)).toContainText('周明远')

    // clearing refetches without params (server contract: no-param behavior unchanged)
    const [plainReq] = await Promise.all([
      page.waitForRequest((r) => r.method() === 'GET' && r.url().includes('/api/users') && !r.url().includes('search=')),
      page.getByTestId('org-member-search').fill(''),
    ])
    expect(plainReq.url()).not.toContain('search')
    await expect(rows.nth(0)).toBeVisible()
    expect(await rows.count()).toBe(full)
  })

  test('无权限用户：侧栏无「组织架构」、设置无「角色与权限」、深链重定向；树可读、写 403', async ({ page }) => {
    await login(page, DEV) // development holds neither org:write nor material:write
    await page.goto('/settings/general')

    // org menu row RequiredAction=material:write (2026-11-21 ruling) — dev lacks it, no sidebar entry
    await expect(page.getByRole('navigation', { name: '主导航' })).not.toContainText('组织架构')
    // roles and permissions (matrix:write, admin-only) stayed in Settings; dev cannot see it either
    await expect(page.getByRole('navigation', { name: '设置分区' })).not.toContainText('角色与权限')

    // deep link to an invisible section redirects to the first visible one
    await page.goto('/settings/permissions')
    await expect(page).toHaveURL(/\/settings\/general$/)

    // Read policy (org-chart spec ADR-4): the tree is readable to any feature:read
    // member (like the kanban/matrix metadata) — only writes take org:write.
    const h = await authHeaders(page)
    expect((await page.request.get('/api/org/tree', { headers: h })).status()).toBe(200)
    expect(
      (await page.request.post('/api/org/nodes', {
        headers: h,
        data: { name: 'forbidden', parent_id: 0, type: 'department' },
      })).status(),
    ).toBe(403)
  })
})
