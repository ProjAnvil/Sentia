// scale-readiness (2026-11-16 plan, Task 8) end-to-end flows over the landed T1-T7
// server-pagination work:
//   a. Repos page: debounced search promotes ?q= into the URL; a pager turn to page 2
//      syncs ?page=2 (waitForURL `**?q=*&page=2*`, plan D3 URL contract).
//   b. Attach flow via the RepoPicker (D4/T6): open the 挂靠 modal from the APIs group
//      sidebar, narrow the list with the picker's server search, checkbox-select a
//      visible row, watch the chip appear, save, and assert the persisted mapping plus
//      the success toast.
//   c. Defects page (D5/T7): status select mirrors ?status= into the URL and a filter
//      change while on a deep page resets to page 1 (Review Focus 2 regression).
//
// Data seeding rides the page.request API with authHeaders (house pattern): >=3 extra
// repos are registered so the picker list and the pager pages are real (24 repos ->
// two 20-row pages under the default page size; demo alone has 7). The shared backend
// is serial across spec files (workers:1), and every spec alphabetically after this
// one was checked to tolerate the seeded rows; repos are deleted in afterAll anyway.
import { test, expect, request as pwRequest, type Page } from '@playwright/test'
import fs from 'node:fs'
import { login, ADMIN, PM, DEV, QA, authHeaders, tableRows, expectToast } from './helpers'

const PORT = Number(process.env.SENTIA_E2E_PORT || 8399)
const BASE = `http://127.0.0.1:${PORT}`

// One shared local dir backs every seeded repo (registration links it per repo;
// auto-perception scans a one-file tree, cheap and terminal).
const REPO_DIR = '/tmp/sentia-scale-e2e-repos'
const REPO_COUNT = 24
const DEFECT_COUNT = 21

const pad2 = (i: number) => String(i).padStart(2, '0')

// Module state shared across the serial tests of this file + the afterAll cleanup.
const seededRepoIds: number[] = []
let adminToken = ''

// Register REPO_COUNT repos named scale-e2e-01..24 in the demo Jiade project.
// material:write gate -> ADMIN. Auto-perception fires async per repo and never blocks
// the POST response; scans only shuffle updated_at ordering, which no assertion below
// depends on (counts and totals only). Stale rows from an aborted earlier run are
// deleted first so a rerun always sees exactly REPO_COUNT seeded repos.
async function seedScaleRepos(page: Page) {
  if (seededRepoIds.length) return
  await login(page, ADMIN)
  const headers = await authHeaders(page)
  adminToken = headers.Authorization
  const stale = await page.request.get('/api/repos', { headers }).then((r) => r.json())
  for (const r of stale as { id: number; name: string }[]) {
    if (r.name.startsWith('scale-e2e-')) {
      await page.request.delete(`/api/repos/${r.id}`, { headers }).catch(() => {})
    }
  }
  fs.mkdirSync(REPO_DIR, { recursive: true })
  fs.writeFileSync(`${REPO_DIR}/main.go`, 'package main\n')
  // Pin the seed to the demo Jiade project (the one owning core-banking): projects[0]
  // is not stable across a full-suite run (earlier spec files create extra projects),
  // and a non-admin browsing user (PM below) only sees repos inside member projects.
  const projectId = (stale as { name: string; project_id: number }[]).find((r) => r.name === 'core-banking')?.project_id ?? 0
  for (let i = 1; i <= REPO_COUNT; i++) {
    const name = `scale-e2e-${pad2(i)}`
    const resp = await page.request.post('/api/repos', {
      headers,
      data: { project_id: projectId, name, url: REPO_DIR },
    })
    if (!resp.ok()) throw new Error(`seed POST /repos ${name} -> ${resp.status()}`)
    seededRepoIds.push((await resp.json()).id)
  }
}

test.describe.configure({ mode: 'serial' })

test.describe('scale-readiness: server pagination + RepoPicker attach', () => {
  test('repos: debounced search -> ?q= in URL, pager -> ?page=2', async ({ page }) => {
    await seedScaleRepos(page)
    await login(page, PM)
    await page.goto('/materials/repos')

    // Debounced keyword (300ms) promotes q server-side AND mirrors it into the URL.
    await page.getByLabel('搜索代码库').fill('scale-e2e')
    await page.waitForURL('**?q=scale-e2e*')

    // 24 seeded hits, none of the 7 demo repos: page 1 is a full 20-row page.
    await expect(page.getByText('第 1–20 条 / 共 24 条')).toBeVisible()

    // Pager turn to page 2: URL keeps q and gains page=2 (brief-prescribed pattern).
    await page.getByRole('button', { name: '下一页' }).click()
    await page.waitForURL('**?q=*&page=2*')
    await expect(page.getByText('第 21–24 条 / 共 24 条')).toBeVisible()
  })

  test('attach via RepoPicker: search narrows, checkbox -> chip, save persists', async ({ page }) => {
    await login(page, DEV)
    await page.goto('/apis')
    const headers = await authHeaders(page)

    // Target the first demo group row in the aside; its hover action cluster opens the
    // 挂靠 modal (now the RepoPicker, D4/T6). The group rows are the only li[role=button]
    // on the page (the Layout nav renders plain li), so the attribute selector is
    // unambiguous without touching style classes.
    const groupRow = page.locator('li[role="button"]').first()
    await expect(groupRow).toBeVisible()
    await groupRow.hover()
    await groupRow.getByRole('button', { name: '挂靠', exact: true }).click()

    const dlg = page.locator('dialog[open]')
    await expect(dlg).toBeVisible()
    await expect(dlg).toContainText('挂靠代码库')

    // Baseline: the picker lists the demo repos (server page 1 of the full list).
    const demoRow = dlg.getByLabel('customer')
    await expect(demoRow).toBeVisible()

    // Server-side search inside the picker: typing narrows the list to the seeded repos.
    await dlg.getByLabel('搜索代码库').fill('scale-e2e-07')
    await expect(demoRow).toHaveCount(0)
    const picked = dlg.getByLabel('scale-e2e-07')
    await expect(picked).toBeVisible()

    // Snapshot the current mapping (for the final assertion + restore-on-cleanup).
    const rid = seededRepoIds[6]
    const before = await page.request.get(`/api/repos/${rid}/groups`, { headers }).then((r) => r.json())
    const beforeIds: number[] = before.groupIds || []

    // Checkbox-select the visible row -> a chip appears with a remove control.
    await picked.check()
    await expect(dlg.getByRole('button', { name: '移除 scale-e2e-07' })).toBeVisible()

    // Save (platform hardening T5): the symmetric difference commits as ONE batch PUT
    // /repos/groups-batch (single transaction server-side), not per-repo PUTs.
    const putP = page.waitForResponse((r) => {
      if (r.request().method() !== 'PUT' || new URL(r.url()).pathname !== '/api/repos/groups-batch') return false
      const changes = (r.request().postDataJSON() as { changes?: { repo_id: number }[] })?.changes || []
      return changes.some((ch) => ch.repo_id === rid)
    })
    await dlg.getByRole('button', { name: '保存' }).click()
    expect((await putP).status()).toBe(200)
    await expectToast(page, '挂靠已保存，图谱将重建')
    await expect(dlg).toBeHidden()

    // Persisted state: exactly one group id was added for the picked repo.
    const after = await page.request.get(`/api/repos/${rid}/groups`, { headers }).then((r) => r.json())
    const added = ((after.groupIds || []) as number[]).filter((g) => !beforeIds.includes(g))
    expect(added).toHaveLength(1)

    // Restore the pre-test mapping so later spec files see untouched demo data.
    await page.request.put(`/api/repos/${rid}/groups`, { headers, data: { groupIds: beforeIds } })
  })

  test('defects: status filter -> ?status= in URL, deep page resets to 1', async ({ page }) => {
    await login(page, QA)
    const headers = await authHeaders(page)

    // Seed up to DEFECT_COUNT defects (demo plants none) so the default 20-row page
    // size yields page 2. Defects have no DELETE endpoint, so a rerun tops the list
    // back up instead of recreating it; ?q alone flips the envelope (T2 contract).
    const feats = await page.request.get('/api/features', { headers }).then((r) => r.json())
    expect(feats.length).toBeGreaterThan(0)
    const seeded = await page.request
      .get('/api/defects?q=scale-e2e', { headers })
      .then((r) => r.json())
    let rows = (seeded.items || []) as { id: number; status: string }[]
    for (let i = rows.length + 1; i <= DEFECT_COUNT; i++) {
      const resp = await page.request.post('/api/defects', {
        headers,
        data: { title: `scale-e2e 缺陷 ${pad2(i)}`, severity: 'minor', feature_id: feats[0].id },
      })
      if (!resp.ok()) throw new Error(`seed POST /defects #${i} -> ${resp.status()}`)
      rows.push(await resp.json())
    }
    const total = rows.length
    expect(total).toBeGreaterThanOrEqual(DEFECT_COUNT)

    // Walk open rows into in_progress until exactly three hold that status (a rerun
    // finds the previous run's three already there and transitions nothing).
    const open = rows.filter((d) => d.status === 'open')
    const already = rows.filter((d) => d.status === 'in_progress').length
    const wanted = Math.min(3 - already, open.length)
    for (const d of open.slice(0, wanted)) {
      const resp = await page.request.post(`/api/defects/${d.id}/transition`, {
        headers,
        data: { to: 'in_progress' },
      })
      if (!resp.ok()) throw new Error(`transition #${d.id} -> ${resp.status()}`)
    }
    const inProgressSeeded = already + wanted

    // The page shows the UNFILTERED scoped list: earlier spec files leave their own
    // defects behind, so both page totals are derived from the API (same scope as the
    // UI request) instead of assuming the seed count is the whole list.
    const all = (await page.request.get('/api/defects', { headers }).then((r) => r.json())) as {
      id: number
      status: string
      title: string
    }[]
    const totalAll = all.length
    const inProgressAll = all.filter((d) => d.status === 'in_progress').length
    expect(totalAll).toBeGreaterThanOrEqual(DEFECT_COUNT)

    await page.goto('/defects')
    await expect(tableRows(page).first()).toBeVisible()

    // Deep page first: page 2 carries the overflow rows in the URL.
    await page.getByRole('button', { name: '下一页' }).click()
    await page.waitForURL('**?page=2*')
    await expect(page.getByText(`第 21–${totalAll} 条 / 共 ${totalAll} 条`)).toBeVisible()

    // Filter change from a deep page: page resets to 1 (dropped from the URL, not
    // preserved as page=2), the status rides along, and the filtered single page shows
    // exactly the in_progress rows the API knows about.
    await page.getByLabel('状态筛选').selectOption({ label: '处理中' })
    await page.waitForURL(/\/defects\?status=in_progress$/)
    const rowsUi = tableRows(page)
    await expect(rowsUi).toHaveCount(inProgressAll)
    await expect(rowsUi.filter({ hasText: 'scale-e2e' })).toHaveCount(inProgressSeeded)
    if (inProgressAll <= 20) {
      // Single filtered page: no pager nav left to render.
      await expect(page.getByRole('navigation', { name: '分页' })).toBeHidden()
    }
    await expect(page.getByText(`第 1–${inProgressAll} 条 / 共 ${inProgressAll} 条`)).toBeVisible()
  })
})

// Best-effort repo cleanup that runs even when an individual test above failed:
// a standalone API context with the stashed admin token (localhost only, same as the
// page.request pattern). Defects have no DELETE endpoint and are left behind on
// purpose; every spec file sorting after this one was audited to be count-agnostic.
test.afterAll(async () => {
  if (!adminToken || !seededRepoIds.length) return
  const ctx = await pwRequest.newContext({ baseURL: BASE })
  try {
    for (const id of seededRepoIds) {
      await ctx.delete(`/api/repos/${id}`, { headers: { Authorization: adminToken } }).catch(() => {})
    }
  } finally {
    await ctx.dispose()
    fs.rmSync(REPO_DIR, { recursive: true, force: true })
  }
})
